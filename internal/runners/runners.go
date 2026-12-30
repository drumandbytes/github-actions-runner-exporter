// Package runners builds the runner status summary, on a much shorter TTL than orgstats.
package runners

import (
	"context"
	"fmt"
	"strings"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

type Runner struct {
	Repo string // empty for an org-level runner
	Name string
	OS   string
	Up   bool
	Busy bool
}

type Summary struct {
	Runners []Runner
}

// Client is the subset of *github.Client this package calls; tests fake it.
type Client interface {
	Runners(ctx context.Context) ([]github.Runner, error)
	RepoRunners(ctx context.Context, repo string) ([]github.Runner, error)
}

// Build lists the org's runners plus those registered to each of repos. Any
// failed read fails the poll: a partial list would make runners vanish, and an
// offline one could go unnoticed.
func Build(ctx context.Context, client Client, repos []string) (Summary, error) {
	var s Summary
	add := func(repo string, rs []github.Runner) {
		for _, r := range rs {
			s.Runners = append(s.Runners, Runner{
				Repo: repo,
				Name: r.Name,
				OS:   r.OS,
				Up:   r.Status == "online",
				Busy: r.Busy,
			})
		}
	}
	rs, err := client.Runners(ctx)
	if err != nil {
		return Summary{}, err
	}
	add("", rs)

	// a repo listed twice would register the same series twice
	seen := map[string]bool{}
	for _, repo := range repos {
		if seen[strings.ToLower(repo)] {
			continue
		}
		seen[strings.ToLower(repo)] = true
		rs, err := client.RepoRunners(ctx, repo)
		if err != nil {
			return Summary{}, fmt.Errorf("runners of repo %s: %w", repo, err)
		}
		add(repo, rs)
	}
	return s, nil
}
