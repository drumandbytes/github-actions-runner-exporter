package orgstats

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

const (
	// ponytail: a run still in progress after this long (stuck, or waiting on
	// a deployment approval) stops pinning the watermark and is never counted.
	maxWatermarkLag = 24 * time.Hour
	// longer than maxWatermarkLag, so a run is forgotten only once no
	// watermark can list it again
	seenTTL = 48 * time.Hour
)

// 5s..1h: CI jobs on this org's runners take seconds to tens of minutes.
var jobBuckets = []float64{5, 10, 30, 60, 120, 180, 300, 600, 900, 1200, 1800, 3600}

type runKey struct {
	id      int64
	attempt int
}

type repoState struct {
	// runs created at or after this are listed on the next poll
	watermark time.Time
	// latest completed run per workflow ID
	last map[int64]WorkflowCI
	// workflow IDs whose latest run has been looked up
	seeded map[int64]bool
}

// Feed polls each repo's runs created since a per-repo watermark and records
// every finished job once into histograms. History lives in Prometheus; the
// feed only remembers enough to not double-count. A restart starts from "now".
// Poll isn't safe for concurrent use; Fetcher runs one build at a time.
type Feed struct {
	now   func() time.Time
	start time.Time

	repos    map[string]*repoState
	seenRuns map[runKey]time.Time
	seenJobs map[int64]time.Time

	queue *prometheus.HistogramVec
	run   *prometheus.HistogramVec
	runs  *prometheus.CounterVec
}

func NewFeed() *Feed { return newFeed(time.Now) }

func newFeed(now func() time.Time) *Feed {
	// job_name, not job: Prometheus owns `job` (the scrape job) and would
	// rename ours to exported_job
	jobLabels := []string{"repo", "workflow", "job_name", "runner", "runner_label", "conclusion"}
	return &Feed{
		now:      now,
		start:    now(),
		repos:    map[string]*repoState{},
		seenRuns: map[runKey]time.Time{},
		seenJobs: map[int64]time.Time{},
		queue: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "github_job_queue_seconds",
			Help:    "Time a job waited for a runner (created to started), recorded once per finished job.",
			Buckets: jobBuckets,
		}, jobLabels),
		run: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "github_job_run_seconds",
			Help:    "Time a job ran on its runner (started to completed), recorded once per finished job.",
			Buckets: jobBuckets,
		}, jobLabels),
		runs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "github_workflow_runs_total",
			Help: "Completed workflow runs, counted once per run attempt.",
		}, []string{"repo", "workflow", "conclusion"}),
	}
}

func (f *Feed) Describe(ch chan<- *prometheus.Desc) {
	f.queue.Describe(ch)
	f.run.Describe(ch)
	f.runs.Describe(ch)
}

func (f *Feed) Collect(ch chan<- prometheus.Metric) {
	f.queue.Collect(ch)
	f.run.Collect(ch)
	f.runs.Collect(ch)
}

// Poll records the repo's newly finished runs and returns the latest completed
// run of each active workflow. The result is valid even with an error: whatever
// failed is retried on the next poll.
func (f *Feed) Poll(ctx context.Context, client Client, repo string, active []github.Workflow) ([]WorkflowCI, error) {
	now := f.now()
	f.prune(now)

	st, ok := f.repos[repo]
	if !ok {
		st = &repoState{watermark: f.start, last: map[int64]WorkflowCI{}, seeded: map[int64]bool{}}
		f.repos[repo] = st
	}
	seedErr := st.seed(ctx, client, repo, active, now)
	names := workflowNames(active)
	advanceErr := f.advance(ctx, client, repo, st, names, now)

	out := make([]WorkflowCI, 0, len(active))
	for _, wf := range active {
		ci := st.last[wf.ID]
		ci.Name = names[wf.ID]
		out = append(out, ci)
	}
	return out, errors.Join(seedErr, advanceErr)
}

// workflowNames maps workflow ID to the `workflow` label value. GitHub lets
// two workflow files in a repo declare the same name (both "CI"), and the CI
// metrics label only by repo+workflow: identical values would collide into
// duplicate series and fail the whole gather, and would mix the two
// workflows' job histograms and run counter. So when active workflows share
// a name, each gets its filename appended ("CI (ci-a.yml)"); unique names
// stay as they are. A generated name that would still collide (another
// workflow is literally named "CI (ci-a.yml)", or the API sent no path)
// falls back to appending the workflow ID until it's distinct.
func workflowNames(active []github.Workflow) map[int64]string {
	counts := make(map[string]int, len(active))
	for _, wf := range active {
		counts[wf.Name]++
	}
	names := make(map[int64]string, len(active))
	taken := make(map[string]bool, len(active))
	for _, wf := range active {
		if counts[wf.Name] == 1 {
			names[wf.ID] = wf.Name
			taken[wf.Name] = true
		}
	}
	for _, wf := range active {
		if counts[wf.Name] == 1 {
			continue
		}
		suffix := path.Base(wf.Path)
		if suffix == "." || suffix == "/" {
			suffix = fmt.Sprint(wf.ID)
		}
		name := fmt.Sprintf("%s (%s)", wf.Name, suffix)
		for taken[name] {
			name = fmt.Sprintf("%s (%d)", name, wf.ID)
		}
		names[wf.ID] = name
		taken[name] = true
	}
	return names
}

// seed looks up each workflow's latest run once, so the last-run snapshot is
// populated before anything new finishes. Records nothing: history before
// startup isn't replayed. A failed lookup is retried on the next poll.
func (st *repoState) seed(ctx context.Context, client Client, repo string, active []github.Workflow, now time.Time) error {
	var errs []error
	for _, wf := range active {
		if _, known := st.last[wf.ID]; known || st.seeded[wf.ID] {
			continue
		}
		run, ok, err := client.LatestRunForWorkflow(ctx, repo, wf.ID)
		if err != nil {
			errs = append(errs, fmt.Errorf("latest run of %q: %w", wf.Name, err))
			continue
		}
		st.seeded[wf.ID] = true
		switch {
		case !ok:
		case run.Status == "completed":
			st.last[wf.ID] = workflowCI(run)
		default:
			// in flight: reach back so it's recorded when it finishes
			if t := maxTime(run.CreatedAt, now.Add(-maxWatermarkLag)); t.Before(st.watermark) {
				st.watermark = t
			}
		}
	}
	return errors.Join(errs...)
}

// names maps workflow ID to the workflow's own name. A run's name can't be
// used for the label: Dependabot's runs carry a per-run title there
// ("npm_and_yarn in / - Update #123"), a new series each run.
func (f *Feed) advance(ctx context.Context, client Client, repo string, st *repoState, names map[int64]string, now time.Time) error {
	runs, err := client.RunsCreatedSince(ctx, repo, st.watermark)
	if err != nil {
		return err
	}

	var errs []error
	// pinned: oldest run still to be processed; newest: latest run listed
	var pinned, newest time.Time
	pin := func(t time.Time) {
		if pinned.IsZero() || t.Before(pinned) {
			pinned = t
		}
	}
	for _, r := range runs {
		if r.CreatedAt.After(newest) {
			newest = r.CreatedAt
		}
		if r.Status != "completed" {
			pin(r.CreatedAt)
			continue
		}
		key := runKey{r.ID, r.RunAttempt}
		if _, seen := f.seenRuns[key]; seen {
			continue
		}
		// finished before startup: the previous process may have counted it
		if r.UpdatedAt.After(f.start) {
			jobs, err := client.RunJobs(ctx, repo, r.ID)
			if err != nil {
				errs = append(errs, err)
				pin(r.CreatedAt)
				continue
			}
			workflow := names[r.WorkflowID]
			if workflow == "" {
				workflow = r.Name // workflow disabled or deleted since
			}
			f.observe(repo, workflow, jobs, now)
			f.runs.WithLabelValues(repo, workflow, r.Conclusion).Inc()
		}
		f.seenRuns[key] = now
		if prev, ok := st.last[r.WorkflowID]; !ok || r.UpdatedAt.After(prev.LastRunAt) {
			st.last[r.WorkflowID] = workflowCI(r)
		}
	}

	switch {
	case !pinned.IsZero():
		st.watermark = maxTime(pinned, now.Add(-maxWatermarkLag))
	case !newest.IsZero():
		// inclusive: runs created in the same second are re-listed and deduped
		st.watermark = newest
	}
	return errors.Join(errs...)
}

func (f *Feed) observe(repo, workflow string, jobs []github.Job, now time.Time) {
	for _, j := range jobs {
		// skipped never queued or ran; no runner means cancelled before pickup
		if j.Conclusion == "skipped" || j.RunnerName == "" {
			continue
		}
		// a re-run carries its untouched jobs over under the same ID
		if _, seen := f.seenJobs[j.ID]; seen {
			continue
		}
		f.seenJobs[j.ID] = now

		labels := []string{repo, workflow, j.Name, runnerName(j), runnerLabel(j.Labels), j.Conclusion}
		if !j.CreatedAt.IsZero() && !j.StartedAt.Before(j.CreatedAt) {
			f.queue.WithLabelValues(labels...).Observe(j.StartedAt.Sub(j.CreatedAt).Seconds())
		}
		if !j.StartedAt.IsZero() && !j.CompletedAt.Before(j.StartedAt) {
			f.run.WithLabelValues(labels...).Observe(j.CompletedAt.Sub(j.StartedAt).Seconds())
		}
	}
}

func (f *Feed) prune(now time.Time) {
	for k, t := range f.seenRuns {
		if now.Sub(t) > seenTTL {
			delete(f.seenRuns, k)
		}
	}
	for k, t := range f.seenJobs {
		if now.Sub(t) > seenTTL {
			delete(f.seenJobs, k)
		}
	}
}

// runnerName collapses GitHub-hosted runners: their names are unique per job.
func runnerName(j github.Job) string {
	if j.RunnerGroupName == "GitHub Actions" {
		return "github-hosted"
	}
	return j.RunnerName
}

// runnerLabel is the job's runs-on labels minus the generic "self-hosted",
// e.g. "oracle-arm64": what tells runner pools apart.
func runnerLabel(labels []string) string {
	l := slices.DeleteFunc(slices.Clone(labels), func(s string) bool { return s == "self-hosted" })
	slices.Sort(l)
	return strings.Join(l, ",")
}

func workflowCI(r github.WorkflowRun) WorkflowCI {
	return WorkflowCI{
		HasRun:             true,
		LastConclusion:     r.Conclusion,
		LastRunAt:          r.UpdatedAt,
		LastRunDurationSec: r.UpdatedAt.Sub(r.CreatedAt).Seconds(),
		LastRunURL:         r.HTMLURL,
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
