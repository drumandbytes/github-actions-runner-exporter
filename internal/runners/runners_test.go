package runners

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

type fake struct {
	org   []github.Runner
	repos map[string][]github.Runner
}

func (f fake) Runners(context.Context) ([]github.Runner, error) { return f.org, nil }

func (f fake) RepoRunners(_ context.Context, repo string) ([]github.Runner, error) {
	rs, ok := f.repos[repo]
	if !ok {
		return nil, github.ErrNotFound
	}
	return rs, nil
}

func TestBuildMergesOrgAndRepoRunners(t *testing.T) {
	f := fake{
		org:   []github.Runner{{Name: "shared", OS: "Linux", Status: "online"}},
		repos: map[string][]github.Runner{"app": {{Name: "shared", OS: "Linux", Status: "offline", Busy: true}}},
	}
	got, err := Build(context.Background(), f, []string{"app", "App"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Runner{
		{Name: "shared", OS: "Linux", Up: true},
		{Repo: "app", Name: "shared", OS: "Linux", Busy: true},
	}
	if !reflect.DeepEqual(got.Runners, want) {
		t.Fatalf("runners = %+v", got.Runners)
	}
}

func TestBuildFailsWhenARepoCannotBeRead(t *testing.T) {
	if _, err := Build(context.Background(), fake{}, []string{"missing"}); !errors.Is(err, github.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}
