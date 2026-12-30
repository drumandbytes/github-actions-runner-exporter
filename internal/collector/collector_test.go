package collector

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/fetch"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/orgstats"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/runners"
)

func fetcher[T any](t *testing.T, v T) *fetch.Fetcher[T] {
	t.Helper()
	f := fetch.New(func(context.Context) (T, error) { return v, nil }, time.Hour, time.Hour, slog.New(slog.DiscardHandler))
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if _, err := f.Get(); err == nil {
			return f
		}
	}
	t.Fatal("first build didn't finish")
	return nil
}

func TestFailedReadsAreAbsentNotZero(t *testing.T) {
	org := fetcher(t, orgstats.Summary{Repos: []orgstats.RepoStats{
		{Name: "failed", Visibility: "public"},
		{Name: "ok", Visibility: "public", OpenPRsOK: true, DependabotOK: true},
	}})
	c := New("org", fetcher(t, runners.Summary{}), org, func() map[time.Time]github.RateLimit { return nil },
		time.Hour, time.Hour, time.Hour, time.Hour)
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)

	want := `
# HELP github_repo_dependabot_ok Whether the repo's Dependabot alerts could be read (1); 0 if Dependabot is off, the token lacks access or the request failed. Polled every 1h0m0s - not real-time by design, see internal/orgstats.
# TYPE github_repo_dependabot_ok gauge
github_repo_dependabot_ok{repo="failed"} 0
github_repo_dependabot_ok{repo="ok"} 1
# HELP github_repo_open_prs Number of open pull requests. Absent if the count can't be read. Polled every 1h0m0s - not real-time by design, see internal/orgstats.
# TYPE github_repo_open_prs gauge
github_repo_open_prs{repo="ok"} 0
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "github_repo_open_prs", "github_repo_dependabot_ok"); err != nil {
		t.Fatal(err)
	}
}

func TestRunnersCarryTheirRepo(t *testing.T) {
	rs := fetcher(t, runners.Summary{Runners: []runners.Runner{
		{Name: "a", OS: "Linux", Up: true},
		{Repo: "app", Name: "a", OS: "Linux"},
	}})
	c := New("org", rs, fetcher(t, orgstats.Summary{}), func() map[time.Time]github.RateLimit { return nil },
		time.Hour, time.Hour, time.Hour, time.Hour)
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)

	want := `
# HELP github_runner_up Whether the self-hosted runner is registered and online (1) or offline (0). repo is empty for org-level runners. Polled every 1h0m0s.
# TYPE github_runner_up gauge
github_runner_up{os="Linux",repo="",runner="a"} 1
github_runner_up{os="Linux",repo="app",runner="a"} 0
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "github_runner_up"); err != nil {
		t.Fatal(err)
	}
}
