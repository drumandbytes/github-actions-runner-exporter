// Package github is a minimal client for the GitHub endpoints this exporter uses.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const apiBase = "https://api.github.com"

// ErrNotFound is a 404: the repo is gone, or the token can't see it.
var ErrNotFound = errors.New("not found")

func statusError(url string, status int) error {
	if status == http.StatusNotFound {
		return fmt.Errorf("%s returned HTTP 404: %w", url, ErrNotFound)
	}
	return fmt.Errorf("%s returned HTTP %d", url, status)
}

type Client struct {
	baseURL    string // apiBase; tests point it at httptest
	now        func() time.Time
	org        string
	token      string
	httpClient *http.Client

	mu sync.Mutex // both pollers share the client
	// core budgets by reset time: GitHub counts per region, so one token has
	// more than one window at once, depending on which region serves an endpoint
	budgets map[int64]RateLimit

	// each URL's last 200 response, so the next request can be conditional (see request)
	cache map[string]cachedResponse

	fresh, notModified atomic.Int64 // requests that cost rate limit vs answered 304
}

// RequestCounts is how many requests came back as a full 200 (counted against the rate limit) and
// how many as a 304 answered from the cache (not counted).
func (c *Client) RequestCounts() (fresh, notModified int64) {
	return c.fresh.Load(), c.notModified.Load()
}

// cachedResponse is what a conditional request needs to answer 304 locally.
type cachedResponse struct {
	etag string
	link string
	body []byte
	used time.Time
}

const (
	// a page this large is passed through uncached rather than held in memory
	maxCachedBody = 2 << 20
	// The run feed keeps moving to new URLs, so old ones must expire.
	// Keep above the slowest poll (adoption, 1h), or it never gets a 304.
	cacheIdleTTL = 2 * time.Hour
)

func NewClient(org, token string, timeout time.Duration) *Client {
	return &Client{
		baseURL:    apiBase,
		now:        time.Now,
		org:        org,
		token:      token,
		httpClient: &http.Client{Timeout: timeout},
	}
}

// request is a GET with conditional caching: GitHub does not count a 304 against the rate limit, so
// the slow-changing lists (repos, workflows, alerts, PR counts) cost almost nothing once seen. The
// same URL asked twice by two collectors is also free the second time. A 304 comes back to callers
// as the cached 200, Link header included, so nothing above this function knows the difference.
func (c *Client) request(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	c.mu.Lock()
	cached, have := c.cache[url]
	if have {
		cached.used = c.now()
		c.cache[url] = cached
	}
	c.mu.Unlock()
	if have {
		req.Header.Set("If-None-Match", cached.etag)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting %s: %w", url, err)
	}
	c.recordRateLimit(resp.Header)
	if resp.StatusCode == http.StatusNotModified {
		c.notModified.Add(1)
	} else {
		c.fresh.Add(1)
	}

	switch {
	case resp.StatusCode == http.StatusNotModified && have:
		_ = resp.Body.Close()
		resp.StatusCode, resp.Status = http.StatusOK, "200 OK"
		resp.Body = io.NopCloser(bytes.NewReader(cached.body))
		resp.Header.Set("Link", cached.link)
	case resp.StatusCode == http.StatusOK && resp.Header.Get("ETag") != "":
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxCachedBody+1))
		if err != nil {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("reading %s: %w", url, err)
		}
		if len(body) > maxCachedBody {
			resp.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
			break
		}
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		c.mu.Lock()
		if c.cache == nil {
			c.cache = map[string]cachedResponse{}
		}
		now := c.now()
		maps.DeleteFunc(c.cache, func(_ string, v cachedResponse) bool { return now.Sub(v.used) > cacheIdleTTL })
		c.cache[url] = cachedResponse{etag: resp.Header.Get("ETag"), link: resp.Header.Get("Link"), body: body, used: now}
		c.mu.Unlock()
	}
	return resp, nil
}

// recordRateLimit keeps the core budget from a response's headers. GET
// /rate_limit can't be trusted for this: it reports used=0 for our tokens
// while these headers show the real count.
func (c *Client) recordRateLimit(h http.Header) {
	if r := h.Get("X-RateLimit-Resource"); r != "" && r != "core" {
		return
	}
	limit, lErr := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	remaining, rErr := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, sErr := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if lErr != nil || rErr != nil || sErr != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.budgets == nil {
		c.budgets = map[int64]RateLimit{}
	}
	// within one window, the lowest count seen is the latest
	if b, ok := c.budgets[reset]; !ok || remaining < b.Remaining {
		c.budgets[reset] = RateLimit{Limit: limit, Remaining: remaining}
	}
}

func (c *Client) get(ctx context.Context, url string, out interface{}) error {
	_, err := c.getPage(ctx, url, out)
	return err
}

var nextPageRegexp = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// getPage decodes one page into out and returns the Link header's "next" URL, "" on the last page.
func (c *Client) getPage(ctx context.Context, url string, out interface{}) (next string, err error) {
	resp, err := c.request(ctx, url)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", statusError(url, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return "", fmt.Errorf("decoding response from %s: %w", url, err)
	}
	if m := nextPageRegexp.FindStringSubmatch(resp.Header.Get("Link")); m != nil {
		return m[1], nil
	}
	return "", nil
}

// Runners returns the org's self-hosted runners, following pagination.
func (c *Client) Runners(ctx context.Context) ([]Runner, error) {
	next := fmt.Sprintf("%s/orgs/%s/actions/runners?per_page=100", c.baseURL, c.org)
	var runners []Runner
	for next != "" {
		var out listRunnersResponse
		var err error
		if next, err = c.getPage(ctx, next, &out); err != nil {
			return nil, err
		}
		runners = append(runners, out.Runners...)
	}
	return runners, nil
}

// Repos returns the org's repos, forks included (see Repo.Fork), following pagination.
func (c *Client) Repos(ctx context.Context) ([]Repo, error) {
	next := fmt.Sprintf("%s/orgs/%s/repos?per_page=100&type=all", c.baseURL, c.org)
	var repos []Repo
	for next != "" {
		var out []Repo
		var err error
		if next, err = c.getPage(ctx, next, &out); err != nil {
			return nil, err
		}
		repos = append(repos, out...)
	}
	return repos, nil
}

// Workflows returns a repo's workflow definitions, following pagination.
func (c *Client) Workflows(ctx context.Context, repo string) ([]Workflow, error) {
	next := fmt.Sprintf("%s/repos/%s/%s/actions/workflows?per_page=100", c.baseURL, c.org, repo)
	var workflows []Workflow
	for next != "" {
		var out listWorkflowsResponse
		var err error
		if next, err = c.getPage(ctx, next, &out); err != nil {
			return nil, err
		}
		workflows = append(workflows, out.Workflows...)
	}
	return workflows, nil
}

// LatestRunForWorkflow returns one workflow's most recent run, ok=false if it
// never ran. Per workflow, so a failing Validate can't hide behind a later
// green Build in the same repo.
func (c *Client) LatestRunForWorkflow(ctx context.Context, repo string, workflowID int64) (run WorkflowRun, ok bool, err error) {
	var out listWorkflowRunsResponse
	url := fmt.Sprintf("%s/repos/%s/%s/actions/workflows/%d/runs?per_page=1", c.baseURL, c.org, repo, workflowID)
	if err := c.get(ctx, url, &out); err != nil {
		return WorkflowRun{}, false, err
	}
	if len(out.WorkflowRuns) == 0 {
		return WorkflowRun{}, false, nil
	}
	return out.WorkflowRuns[0], true, nil
}

// RunsCreatedSince returns every run (any status) created at or after since,
// following pagination. Not filtered to completed: a long run created before
// a faster later one must stay visible until it finishes.
func (c *Client) RunsCreatedSince(ctx context.Context, repo string, since time.Time) ([]WorkflowRun, error) {
	next := fmt.Sprintf("%s/repos/%s/%s/actions/runs?per_page=100&created=%s",
		c.baseURL, c.org, repo, url.QueryEscape(">="+since.UTC().Format(time.RFC3339)))
	var runs []WorkflowRun
	for next != "" {
		var out listWorkflowRunsResponse
		var err error
		if next, err = c.getPage(ctx, next, &out); err != nil {
			return nil, err
		}
		runs = append(runs, out.WorkflowRuns...)
	}
	return runs, nil
}

// RunJobs returns the jobs of a run's latest attempt, following pagination.
func (c *Client) RunJobs(ctx context.Context, repo string, runID int64) ([]Job, error) {
	next := fmt.Sprintf("%s/repos/%s/%s/actions/runs/%d/jobs?per_page=100", c.baseURL, c.org, repo, runID)
	var jobs []Job
	for next != "" {
		var out listJobsResponse
		var err error
		if next, err = c.getPage(ctx, next, &out); err != nil {
			return nil, err
		}
		jobs = append(jobs, out.Jobs...)
	}
	return jobs, nil
}

var lastPageRegexp = regexp.MustCompile(`[?&]page=(\d+)>;\s*rel="last"`)

// OpenPRCount reads the count off the Link header's "last" page of a
// per_page=1 request; with no "last" rel it's the page length.
func (c *Client) OpenPRCount(ctx context.Context, repo string) (int, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/pulls?state=open&per_page=1", c.baseURL, c.org, repo)
	resp, err := c.request(ctx, url)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return 0, statusError(url, resp.StatusCode)
	}

	if m := lastPageRegexp.FindStringSubmatch(resp.Header.Get("Link")); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, fmt.Errorf("parsing last page number from Link header: %w", err)
		}
		return n, nil
	}

	var page []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return 0, fmt.Errorf("decoding response from %s: %w", url, err)
	}
	return len(page), nil
}

// DependabotAlerts returns a repo's open alerts. Capped at 100; undercounts past that.
func (c *Client) DependabotAlerts(ctx context.Context, repo string) ([]DependabotAlert, error) {
	var out []DependabotAlert
	url := fmt.Sprintf("%s/repos/%s/%s/dependabot/alerts?state=open&per_page=100", c.baseURL, c.org, repo)
	if err := c.get(ctx, url, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RateLimits returns every core window that hasn't reset yet, by reset time.
func (c *Client) RateLimits() map[time.Time]RateLimit {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now().Unix()
	out := map[time.Time]RateLimit{}
	for reset, b := range c.budgets {
		if reset <= now {
			delete(c.budgets, reset)
			continue
		}
		out[time.Unix(reset, 0).UTC()] = b
	}
	return out
}

// RepoInfo returns stars, forks, watchers and the open issue+PR count.
func (c *Client) RepoInfo(ctx context.Context, repo string) (RepoInfo, error) {
	var out RepoInfo
	err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s", c.baseURL, c.org, repo), &out)
	return out, err
}

// Releases returns a repo's published releases with their assets, following pagination.
func (c *Client) Releases(ctx context.Context, repo string) ([]Release, error) {
	next := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=100", c.baseURL, c.org, repo)
	var releases []Release
	for next != "" {
		var out []Release
		var err error
		if next, err = c.getPage(ctx, next, &out); err != nil {
			return nil, err
		}
		releases = append(releases, out...)
	}
	return releases, nil
}

// TrafficViews returns the last 14 days of page views, one entry per UTC day.
// Needs push access to the repo.
func (c *Client) TrafficViews(ctx context.Context, repo string) ([]TrafficDay, error) {
	var out trafficResponse
	err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s/traffic/views?per=day", c.baseURL, c.org, repo), &out)
	return out.Views, err
}

// TrafficClones returns the last 14 days of git clones, one entry per UTC day.
func (c *Client) TrafficClones(ctx context.Context, repo string) ([]TrafficDay, error) {
	var out trafficResponse
	err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s/traffic/clones?per=day", c.baseURL, c.org, repo), &out)
	return out.Clones, err
}

// TrafficReferrers returns the top 10 referrers of the last 14 days.
func (c *Client) TrafficReferrers(ctx context.Context, repo string) ([]Referrer, error) {
	var out []Referrer
	err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s/traffic/popular/referrers", c.baseURL, c.org, repo), &out)
	return out, err
}

// TrafficPaths returns the top 10 content paths of the last 14 days.
func (c *Client) TrafficPaths(ctx context.Context, repo string) ([]PopularPath, error) {
	var out []PopularPath
	err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s/traffic/popular/paths", c.baseURL, c.org, repo), &out)
	return out, err
}

// BillingUsage returns the org's usage lines for one month. Needs the
// organization permission Administration (read).
func (c *Client) BillingUsage(ctx context.Context, year int, month time.Month) ([]UsageItem, error) {
	var out billingUsageResponse
	url := fmt.Sprintf("%s/organizations/%s/settings/billing/usage?year=%d&month=%d", c.baseURL, c.org, year, month)
	if err := c.get(ctx, url, &out); err != nil {
		return nil, err
	}
	return out.UsageItems, nil
}
