package orgstats

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

var t0 = time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)

type fakeClient struct {
	latest    map[int64]github.WorkflowRun
	runs      []github.WorkflowRun
	jobs      map[int64][]github.Job
	jobsErr   error
	reposErr  error
	latestErr error
	statsErr  error

	sinces   []time.Time
	jobCalls int
}

func (c *fakeClient) Repos(context.Context) ([]github.Repo, error) {
	return []github.Repo{{Name: "repo"}, {Name: "old", Archived: true}}, c.reposErr
}
func (c *fakeClient) OpenPRCount(context.Context, string) (int, error) {
	return 4, c.statsErr
}
func (c *fakeClient) Workflows(context.Context, string) ([]github.Workflow, error) {
	return []github.Workflow{{ID: 10, Name: "CI", State: "active"}, {ID: 11, Name: "Old", State: "disabled_manually"}}, nil
}
func (c *fakeClient) DependabotAlerts(context.Context, string) ([]github.DependabotAlert, error) {
	return nil, c.statsErr
}
func (c *fakeClient) LatestRunForWorkflow(_ context.Context, _ string, id int64) (github.WorkflowRun, bool, error) {
	r, ok := c.latest[id]
	return r, ok && c.latestErr == nil, c.latestErr
}
func (c *fakeClient) RunsCreatedSince(_ context.Context, _ string, since time.Time) ([]github.WorkflowRun, error) {
	c.sinces = append(c.sinces, since)
	var out []github.WorkflowRun
	for _, r := range c.runs {
		if !r.CreatedAt.Before(since) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (c *fakeClient) RunJobs(_ context.Context, _ string, id int64) ([]github.Job, error) {
	c.jobCalls++
	return c.jobs[id], c.jobsErr
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func run(id int64, attempt int, status string, created time.Time) github.WorkflowRun {
	return github.WorkflowRun{ID: id, WorkflowID: 10, Name: "CI", RunAttempt: attempt, Status: status,
		Conclusion: map[bool]string{true: "success"}[status == "completed"], CreatedAt: created, UpdatedAt: created.Add(5 * time.Minute)}
}

// job queued 2 min, ran 3 min
func job(id int64, created time.Time) github.Job {
	return github.Job{ID: id, Name: "build", Conclusion: "success", RunnerName: "gha-arm-1",
		Labels: []string{"self-hosted", "oracle-arm64"}, CreatedAt: created,
		StartedAt: created.Add(2 * time.Minute), CompletedAt: created.Add(5 * time.Minute)}
}

var ciActive = []github.Workflow{{ID: 10, Name: "CI", State: "active"}}

func TestBootstrapSeedsLastRunWithoutObserving(t *testing.T) {
	c := &fakeClient{latest: map[int64]github.WorkflowRun{10: run(1, 1, "completed", t0.Add(-time.Hour))}}
	c.runs = []github.WorkflowRun{c.latest[10]}
	f := newFeed((&clock{t0}).now)

	got, _ := f.Poll(context.Background(), c, "repo", ciActive)
	if len(got) != 1 || !got[0].HasRun || got[0].Name != "CI" || got[0].LastRunDurationSec != 300 {
		t.Fatalf("last runs = %+v", got)
	}
	if !c.sinces[0].Equal(t0) {
		t.Fatalf("first watermark = %v, want start %v (no replay)", c.sinces[0], t0)
	}
	if n := testutil.CollectAndCount(f); n != 0 || c.jobCalls != 0 {
		t.Fatalf("bootstrap recorded %d series, %d jobs calls", n, c.jobCalls)
	}
}

func TestBootstrapReachesBackForInFlightRun(t *testing.T) {
	inflight := run(1, 1, "in_progress", t0.Add(-10*time.Minute))
	c := &fakeClient{latest: map[int64]github.WorkflowRun{10: inflight}, runs: []github.WorkflowRun{inflight},
		jobs: map[int64][]github.Job{1: {job(100, t0.Add(-10*time.Minute))}}}
	clk := &clock{t0}
	f := newFeed(clk.now)

	if got, _ := f.Poll(context.Background(), c, "repo", ciActive); got[0].HasRun {
		t.Fatalf("in-flight run reported as last run: %+v", got)
	}
	c.runs[0].Status, c.runs[0].Conclusion, c.runs[0].UpdatedAt = "completed", "success", t0.Add(time.Minute)
	clk.t = t0.Add(5 * time.Minute)
	if got, _ := f.Poll(context.Background(), c, "repo", ciActive); !got[0].HasRun {
		t.Fatal("completed run not picked up")
	}
	if n := testutil.ToFloat64(f.runs.WithLabelValues("repo", "CI", "success")); n != 1 {
		t.Fatalf("runs_total = %v", n)
	}
}

func TestFailedSeedIsRetried(t *testing.T) {
	c := &fakeClient{latest: map[int64]github.WorkflowRun{10: run(1, 1, "completed", t0.Add(-time.Hour))}, latestErr: errors.New("502")}
	f := newFeed((&clock{t0}).now)

	if got, err := f.Poll(context.Background(), c, "repo", ciActive); err == nil || got[0].HasRun {
		t.Fatalf("got %+v, %v; want an error and no last run", got, err)
	}
	c.latestErr = nil
	if got, err := f.Poll(context.Background(), c, "repo", ciActive); err != nil || !got[0].HasRun {
		t.Fatalf("got %+v, %v; want the last run", got, err)
	}
}

func TestWatermark(t *testing.T) {
	clk := &clock{t0}
	c := &fakeClient{jobs: map[int64][]github.Job{}}
	f := newFeed(clk.now)
	poll := func() time.Time {
		_, _ = f.Poll(context.Background(), c, "repo", ciActive)
		return c.sinces[len(c.sinces)-1]
	}

	poll()
	slow := run(1, 1, "in_progress", t0.Add(time.Minute))
	fast := run(2, 1, "completed", t0.Add(2*time.Minute))
	c.runs = []github.WorkflowRun{slow, fast}
	clk.t = t0.Add(10 * time.Minute)
	poll()
	if w := poll(); !w.Equal(slow.CreatedAt) {
		t.Fatalf("watermark = %v, want pinned at in-progress run %v", w, slow.CreatedAt)
	}

	c.runs[0].Status, c.runs[0].Conclusion = "completed", "success"
	c.runs[0].UpdatedAt = t0.Add(20 * time.Minute)
	poll()
	if w := poll(); !w.Equal(fast.CreatedAt) {
		t.Fatalf("watermark = %v, want newest run %v", w, fast.CreatedAt)
	}
	if n := testutil.ToFloat64(f.runs.WithLabelValues("repo", "CI", "success")); n != 2 {
		t.Fatalf("runs_total = %v, want both runs once", n)
	}

	// a stuck run pins at most maxWatermarkLag back
	c.runs = append(c.runs, run(3, 1, "waiting", t0.Add(3*time.Minute)))
	clk.t = t0.Add(48 * time.Hour)
	poll()
	if w := poll(); !w.Equal(clk.t.Add(-maxWatermarkLag)) {
		t.Fatalf("watermark = %v, want clamped to %v", w, clk.t.Add(-maxWatermarkLag))
	}
}

func TestJobsErrorIsRetried(t *testing.T) {
	clk := &clock{t0}
	r := run(1, 1, "completed", t0.Add(time.Minute))
	c := &fakeClient{runs: []github.WorkflowRun{r}, jobs: map[int64][]github.Job{1: {job(100, r.CreatedAt)}}, jobsErr: errors.New("502")}
	f := newFeed(clk.now)

	_, _ = f.Poll(context.Background(), c, "repo", ciActive)
	c.jobsErr = nil
	_, _ = f.Poll(context.Background(), c, "repo", ciActive)
	if !c.sinces[1].Equal(r.CreatedAt) || c.jobCalls != 2 {
		t.Fatalf("watermark %v, %d jobs calls: failed run not retried", c.sinces[1], c.jobCalls)
	}
	if n := testutil.CollectAndCount(f, "github_job_run_seconds"); n != 1 {
		t.Fatalf("run series = %d", n)
	}
}

func TestDedupe(t *testing.T) {
	clk := &clock{t0}
	r := run(1, 1, "completed", t0.Add(time.Minute))
	c := &fakeClient{runs: []github.WorkflowRun{r}, jobs: map[int64][]github.Job{1: {job(100, r.CreatedAt), job(101, r.CreatedAt)}}}
	f := newFeed(clk.now)

	for range 3 { // overlapping polls re-list the same run
		_, _ = f.Poll(context.Background(), c, "repo", ciActive)
	}
	if c.jobCalls != 1 {
		t.Fatalf("jobs calls = %d, want 1", c.jobCalls)
	}

	// re-run failed jobs: attempt 2 carries job 100 over, re-runs 101 as 102
	c.runs[0].RunAttempt = 2
	c.runs[0].UpdatedAt = t0.Add(time.Hour)
	c.jobs[1] = []github.Job{job(100, r.CreatedAt), job(102, r.CreatedAt)}
	_, _ = f.Poll(context.Background(), c, "repo", ciActive)

	if n := testutil.ToFloat64(f.runs.WithLabelValues("repo", "CI", "success")); n != 2 {
		t.Fatalf("runs_total = %v, want one per attempt", n)
	}
	want := `
# HELP github_job_run_seconds Time a job ran on its runner (started to completed), recorded once per finished job.
# TYPE github_job_run_seconds histogram
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="5"} 0
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="10"} 0
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="30"} 0
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="60"} 0
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="120"} 0
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="180"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="300"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="600"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="900"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="1200"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="1800"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="3600"} 3
github_job_run_seconds_bucket{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI",le="+Inf"} 3
github_job_run_seconds_sum{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI"} 540
github_job_run_seconds_count{conclusion="success",job_name="build",repo="repo",runner="gha-arm-1",runner_label="oracle-arm64",workflow="CI"} 3
`
	if err := testutil.CollectAndCompare(f, strings.NewReader(want), "github_job_run_seconds"); err != nil {
		t.Fatal(err)
	}
}

func TestObserveLabels(t *testing.T) {
	clk := &clock{t0}
	r := run(1, 1, "completed", t0.Add(time.Minute))
	hosted := job(1, r.CreatedAt)
	hosted.RunnerName, hosted.RunnerGroupName, hosted.Labels = "GitHub Actions 1000123", "GitHub Actions", []string{"ubuntu-latest"}
	skipped := job(2, r.CreatedAt)
	skipped.Conclusion = "skipped"
	unassigned := job(3, r.CreatedAt)
	unassigned.Conclusion, unassigned.RunnerName = "cancelled", ""
	c := &fakeClient{runs: []github.WorkflowRun{r}, jobs: map[int64][]github.Job{1: {hosted, skipped, unassigned}}}
	f := newFeed(clk.now)

	_, _ = f.Poll(context.Background(), c, "repo", ciActive)
	if n := testutil.CollectAndCount(f, "github_job_queue_seconds"); n != 1 {
		t.Fatalf("queue series = %d, want only the hosted job", n)
	}
	// creating a missing label set would add a second series
	f.queue.WithLabelValues("repo", "CI", "build", "github-hosted", "ubuntu-latest", "success")
	if n := testutil.CollectAndCount(f, "github_job_queue_seconds"); n != 1 {
		t.Fatal("hosted job not recorded as runner=github-hosted")
	}
}

func TestBuild(t *testing.T) {
	c := &fakeClient{latest: map[int64]github.WorkflowRun{10: run(1, 1, "completed", t0.Add(-time.Hour))}, statsErr: errors.New("403")}
	s, err := Build(context.Background(), c, newFeed((&clock{t0}).now), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	// archived repo dropped, disabled workflow dropped, per-repo errors not fatal
	if len(s.Repos) != 1 || len(s.Repos[0].Workflows) != 1 || !s.Repos[0].Workflows[0].HasRun {
		t.Fatalf("summary = %+v", s)
	}
	if s.Repos[0].OpenPRsOK || s.Repos[0].DependabotOK {
		t.Fatalf("failed reads reported as real values: %+v", s.Repos[0])
	}

	c.reposErr = errors.New("401")
	if _, err := Build(context.Background(), c, NewFeed(), slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("Repos error not propagated")
	}
}

func TestWorkflowLabelFromWorkflowList(t *testing.T) {
	r := run(1, 1, "completed", t0.Add(time.Minute))
	r.Name = "npm_and_yarn in / - Update #123" // Dependabot's per-run title
	c := &fakeClient{runs: []github.WorkflowRun{r}, jobs: map[int64][]github.Job{1: {job(100, r.CreatedAt)}}}
	f := newFeed((&clock{t0}).now)

	_, _ = f.Poll(context.Background(), c, "repo", []github.Workflow{{ID: 10, Name: "Dependabot Updates", State: "active"}})
	if n := testutil.ToFloat64(f.runs.WithLabelValues("repo", "Dependabot Updates", "success")); n != 1 {
		t.Fatalf("runs_total{workflow=\"Dependabot Updates\"} = %v, want 1", n)
	}
	if n := testutil.CollectAndCount(f, "github_workflow_runs_total"); n != 1 {
		t.Fatalf("%d runs_total series, want only the workflow-named one", n)
	}
}

// GitHub allows two workflow files in one repo to declare the same name
// (both "CI"). The CI metrics label only by repo+workflow, so identical
// values would collide into duplicate series and fail the whole gather.
// Poll must tell them apart by filename, keep both visible (a failure in
// one must not hide behind a later pass in the other), and land their jobs
// in separate histogram series. Unique names stay as they are.
func TestSameNamedWorkflowsDisambiguatedByFilename(t *testing.T) {
	active := []github.Workflow{
		{ID: 10, Name: "CI", Path: ".github/workflows/ci-a.yml", State: "active"},
		{ID: 11, Name: "CI", Path: ".github/workflows/ci-b.yml", State: "active"},
		{ID: 12, Name: "Release", Path: ".github/workflows/release.yml", State: "active"},
	}
	mkRun := func(id, workflowID int64, conclusion string) github.WorkflowRun {
		r := run(id, 1, "completed", t0.Add(time.Minute))
		r.WorkflowID, r.Conclusion = workflowID, conclusion
		return r
	}
	c := &fakeClient{
		runs: []github.WorkflowRun{
			mkRun(1, 10, "failure"),
			mkRun(2, 11, "success"),
			mkRun(3, 12, "success"),
		},
		jobs: map[int64][]github.Job{
			1: {job(100, t0.Add(time.Minute))},
			2: {job(101, t0.Add(time.Minute))},
			3: {job(102, t0.Add(time.Minute))},
		},
	}
	f := newFeed((&clock{t0}).now)

	got, err := f.Poll(context.Background(), c, "repo", active)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ name, conclusion string }{
		{"CI (ci-a.yml)", "failure"},
		{"CI (ci-b.yml)", "success"},
		{"Release", "success"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d workflows, want %d: %+v", len(got), len(want), got)
	}
	seen := map[string]bool{}
	for i, w := range want {
		if got[i].Name != w.name || !got[i].HasRun || got[i].LastConclusion != w.conclusion {
			t.Fatalf("workflow %d = %+v, want name %q conclusion %q", i, got[i], w.name, w.conclusion)
		}
		if seen[got[i].Name] {
			t.Fatalf("duplicate workflow name %q would collide in the CI metrics", got[i].Name)
		}
		seen[got[i].Name] = true
	}

	// same job_name/runner/labels for all three, so three series in each
	// histogram means the workflow label alone keeps them apart
	for _, metric := range []string{"github_job_queue_seconds", "github_job_run_seconds"} {
		if n := testutil.CollectAndCount(f, metric); n != 3 {
			t.Fatalf("%s series = %d, want 3 separate workflow series", metric, n)
		}
	}
	if n := testutil.CollectAndCount(f, "github_workflow_runs_total"); n != 3 {
		t.Fatalf("runs_total series = %d, want 3", n)
	}
	for _, w := range want {
		if n := testutil.ToFloat64(f.runs.WithLabelValues("repo", w.name, w.conclusion)); n != 1 {
			t.Fatalf("runs_total{workflow=%q,conclusion=%q} = %v, want 1", w.name, w.conclusion, n)
		}
	}
}

// The filename suffix itself can collide with a workflow literally named
// "CI (ci-a.yml)", and a missing path gives no filename to append; either
// way the resolved names must stay distinct.
func TestWorkflowNamesAvoidCollisions(t *testing.T) {
	names := workflowNames([]github.Workflow{
		{ID: 10, Name: "CI", Path: ".github/workflows/ci-a.yml"},
		{ID: 11, Name: "CI", Path: ".github/workflows/ci-b.yml"},
		{ID: 12, Name: "CI (ci-a.yml)", Path: ".github/workflows/other.yml"},
		{ID: 13, Name: "Build"},
		{ID: 14, Name: "Build"},
	})
	want := map[int64]string{
		10: "CI (ci-a.yml) (10)",
		11: "CI (ci-b.yml)",
		12: "CI (ci-a.yml)",
		13: "Build (13)",
		14: "Build (14)",
	}
	seen := map[string]bool{}
	for id, w := range want {
		if names[id] != w {
			t.Fatalf("workflow %d name = %q, want %q", id, names[id], w)
		}
		if seen[names[id]] {
			t.Fatalf("duplicate resolved name %q", names[id])
		}
		seen[names[id]] = true
	}
}
