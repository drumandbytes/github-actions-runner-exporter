// Package adoption gathers public adoption stats (stars, release downloads)
// and repo traffic for a short list of repos, on a slow TTL. Traffic is a
// rolling 14-day window on GitHub's side, so Prometheus keeps the history.
package adoption

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

type AssetDownloads struct {
	Tag   string
	Asset string
	Count int64
}

type Day struct {
	Date    string // YYYY-MM-DD, UTC
	Count   int
	Uniques int
}

type Hits struct {
	Name    string // referrer host or content path
	Count   int
	Uniques int
}

type RepoStats struct {
	Name string

	Stars, Forks, Watchers int

	OpenIssues   int
	OpenIssuesOK bool // false: the PR count to subtract couldn't be read

	Downloads []AssetDownloads

	// Traffic* are empty and TrafficOK is false when any traffic read
	// failed, usually because the token lacks push access.
	TrafficOK bool
	Views     []Day
	Clones    []Day
	Referrers []Hits
	Paths     []Hits
}

type Summary struct {
	Repos []RepoStats
}

// Client is the subset of *github.Client this package calls; tests fake it.
type Client interface {
	Repos(ctx context.Context) ([]github.Repo, error)
	RepoInfo(ctx context.Context, repo string) (github.RepoInfo, error)
	OpenPRCount(ctx context.Context, repo string) (int, error)
	Releases(ctx context.Context, repo string) ([]github.Release, error)
	TrafficViews(ctx context.Context, repo string) ([]github.TrafficDay, error)
	TrafficClones(ctx context.Context, repo string) ([]github.TrafficDay, error)
	TrafficReferrers(ctx context.Context, repo string) ([]github.Referrer, error)
	TrafficPaths(ctx context.Context, repo string) ([]github.PopularPath, error)
}

// AllPublic, as an entry in the repo list, stands for every public, non-archived, non-fork repo of
// the org, looked up on each poll so new repos appear without a config change.
const AllPublic = "public"

// resolve expands AllPublic and drops duplicates; other entries are repo names.
func resolve(ctx context.Context, client Client, repos []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, name := range repos {
		if !strings.EqualFold(name, AllPublic) {
			add(name)
			continue
		}
		all, err := client.Repos(ctx)
		if err != nil {
			return nil, err
		}
		var public []string
		for _, r := range all {
			if !r.Private && !r.Archived && !r.Fork {
				public = append(public, r.Name)
			}
		}
		sort.Strings(public)
		for _, n := range public {
			add(n)
		}
	}
	return out, nil
}

// Build skips repos that return 404 and fails when every repo does. Any other
// failure to read a repo's info or releases fails the poll, so the cached data
// stays up instead of the repo dropping out for a whole interval.
func Build(ctx context.Context, client Client, repos []string, log *slog.Logger) (Summary, error) {
	var s Summary
	repos, err := resolve(ctx, client, repos)
	if err != nil {
		return Summary{}, err
	}
	var skipped error
	for _, name := range repos {
		info, err := client.RepoInfo(ctx, name)
		if errors.Is(err, github.ErrNotFound) {
			log.Warn("skipping adoption repo", "repo", name, "error", err)
			skipped = err
			continue
		}
		if err != nil {
			return Summary{}, err
		}
		releases, err := client.Releases(ctx, name)
		if err != nil {
			return Summary{}, err
		}

		r := RepoStats{
			Name: name, Stars: info.Stars, Forks: info.Forks, Watchers: info.Watchers,
		}
		if prs, err := client.OpenPRCount(ctx, name); err != nil {
			log.Warn("reading open PRs failed", "repo", name, "error", err)
		} else {
			r.OpenIssues, r.OpenIssuesOK = info.OpenIssuesAndPRs-prs, true
		}
		for _, rel := range releases {
			if rel.Draft {
				continue
			}
			for _, a := range rel.Assets {
				r.Downloads = append(r.Downloads, AssetDownloads{Tag: rel.TagName, Asset: a.Name, Count: a.DownloadCount})
			}
		}

		views, vErr := client.TrafficViews(ctx, name)
		clones, cErr := client.TrafficClones(ctx, name)
		refs, rErr := client.TrafficReferrers(ctx, name)
		paths, pErr := client.TrafficPaths(ctx, name)
		if err := errors.Join(vErr, cErr, rErr, pErr); err != nil {
			log.Warn("reading traffic failed", "repo", name, "error", err)
		} else {
			r.TrafficOK = true
			r.Views, r.Clones = days(views), days(clones)
			for _, x := range refs {
				r.Referrers = append(r.Referrers, Hits{x.Referrer, x.Count, x.Uniques})
			}
			for _, x := range paths {
				r.Paths = append(r.Paths, Hits{x.Path, x.Count, x.Uniques})
			}
		}
		s.Repos = append(s.Repos, r)
	}
	if len(s.Repos) == 0 && skipped != nil {
		return Summary{}, skipped
	}
	return s, nil
}

func days(in []github.TrafficDay) []Day {
	out := make([]Day, 0, len(in))
	for _, d := range in {
		out = append(out, Day{d.Timestamp.UTC().Format("2006-01-02"), d.Count, d.Uniques})
	}
	return out
}
