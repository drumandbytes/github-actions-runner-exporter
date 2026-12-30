package github

import "time"

// Runner is the subset of GitHub's self-hosted runner object we use.
type Runner struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	OS     string  `json:"os"`
	Status string  `json:"status"` // "online" | "offline"
	Busy   bool    `json:"busy"`
	Labels []Label `json:"labels"`
}

type Label struct {
	Name string `json:"name"`
	Type string `json:"type"` // "read-only" | "custom"
}

type listRunnersResponse struct {
	TotalCount int      `json:"total_count"`
	Runners    []Runner `json:"runners"`
}

// Repo is the subset of GitHub's repository object this exporter needs.
type Repo struct {
	Name     string `json:"name"`
	Private  bool   `json:"private"`
	Archived bool   `json:"archived"`
	Fork     bool   `json:"fork"`
}

// Workflow is a repo's workflow definition (not a run of it).
type Workflow struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`  // e.g. ".github/workflows/ci.yml"
	State string `json:"state"` // "active" | "disabled_manually" | "disabled_inactivity" | ...
}

type listWorkflowsResponse struct {
	TotalCount int        `json:"total_count"`
	Workflows  []Workflow `json:"workflows"`
}

// WorkflowRun is the subset of a workflow run we use.
type WorkflowRun struct {
	ID         int64     `json:"id"`
	WorkflowID int64     `json:"workflow_id"`
	Name       string    `json:"name"` // the workflow's name, not the run-name title
	RunAttempt int       `json:"run_attempt"`
	Status     string    `json:"status"`     // "completed" | "in_progress" | ...
	Conclusion string    `json:"conclusion"` // "success" | "failure" | ... (empty until completed)
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	HTMLURL    string    `json:"html_url"`
}

type listWorkflowRunsResponse struct {
	TotalCount   int           `json:"total_count"`
	WorkflowRuns []WorkflowRun `json:"workflow_runs"`
}

// Job is the subset of a workflow job we use. Zero times mean GitHub sent null.
type Job struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Conclusion      string    `json:"conclusion"`
	CreatedAt       time.Time `json:"created_at"`
	StartedAt       time.Time `json:"started_at"`
	CompletedAt     time.Time `json:"completed_at"`
	RunnerName      string    `json:"runner_name"`
	RunnerGroupName string    `json:"runner_group_name"`
	Labels          []string  `json:"labels"` // runs-on labels
}

type listJobsResponse struct {
	TotalCount int   `json:"total_count"`
	Jobs       []Job `json:"jobs"`
}

// DependabotAlert is the subset of a Dependabot alert this exporter needs.
type DependabotAlert struct {
	State            string `json:"state"` // "open" | "fixed" | "dismissed" | "auto_dismissed"
	SecurityAdvisory struct {
		Severity string `json:"severity"` // "low" | "medium" | "high" | "critical"
	} `json:"security_advisory"`
}

// RateLimit is the "core" API budget, from X-RateLimit-* response headers.
type RateLimit struct {
	Limit     int
	Remaining int
}

// RepoInfo is the adoption-relevant subset of GET /repos/{owner}/{repo}.
type RepoInfo struct {
	Stars            int `json:"stargazers_count"`
	Forks            int `json:"forks_count"`
	Watchers         int `json:"subscribers_count"`
	OpenIssuesAndPRs int `json:"open_issues_count"` // GitHub counts PRs as issues here
}

type Release struct {
	TagName    string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []ReleaseAsset `json:"assets"`
}

type ReleaseAsset struct {
	Name          string `json:"name"`
	DownloadCount int64  `json:"download_count"` // cumulative
}

// TrafficDay is one day of views or clones (UTC).
type TrafficDay struct {
	Timestamp time.Time `json:"timestamp"`
	Count     int       `json:"count"`
	Uniques   int       `json:"uniques"`
}

type trafficResponse struct {
	Views  []TrafficDay `json:"views"`
	Clones []TrafficDay `json:"clones"`
}

type Referrer struct {
	Referrer string `json:"referrer"`
	Count    int    `json:"count"`
	Uniques  int    `json:"uniques"`
}

type PopularPath struct {
	Path    string `json:"path"`
	Count   int    `json:"count"`
	Uniques int    `json:"uniques"`
}

// UsageItem is one line of the billing usage report: one day, repo and SKU.
type UsageItem struct {
	Product        string  `json:"product"` // "actions", "packages", ...
	SKU            string  `json:"sku"`     // e.g. "Actions Linux", "Actions storage"
	Quantity       float64 `json:"quantity"`
	UnitType       string  `json:"unitType"` // e.g. "Minutes", "GigabyteHours"
	GrossAmount    float64 `json:"grossAmount"`
	NetAmount      float64 `json:"netAmount"` // after discounts, included minutes among them
	RepositoryName string  `json:"repositoryName"`
}

type billingUsageResponse struct {
	UsageItems []UsageItem `json:"usageItems"`
}
