package adoption

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

var discard = slog.New(slog.DiscardHandler)

type fake struct {
	trafficErr error
	repos      []github.Repo
	infoErr    map[string]error
	prErr      error
}

func (f fake) Repos(context.Context) ([]github.Repo, error) { return f.repos, nil }

func (f fake) RepoInfo(_ context.Context, repo string) (github.RepoInfo, error) {
	return github.RepoInfo{Stars: 5, Forks: 1, Watchers: 2, OpenIssuesAndPRs: 4}, f.infoErr[repo]
}
func (f fake) OpenPRCount(context.Context, string) (int, error) { return 3, f.prErr }
func (fake) Releases(context.Context, string) ([]github.Release, error) {
	return []github.Release{
		{TagName: "v1", Assets: []github.ReleaseAsset{{Name: "a.tgz", DownloadCount: 7}}},
		{TagName: "v2", Draft: true, Assets: []github.ReleaseAsset{{Name: "b.tgz", DownloadCount: 1}}},
	}, nil
}
func (f fake) TrafficViews(context.Context, string) ([]github.TrafficDay, error) {
	return []github.TrafficDay{{Timestamp: time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC), Count: 9, Uniques: 4}}, f.trafficErr
}
func (fake) TrafficClones(context.Context, string) ([]github.TrafficDay, error) { return nil, nil }
func (fake) TrafficReferrers(context.Context, string) ([]github.Referrer, error) {
	return []github.Referrer{{Referrer: "google.com", Count: 3, Uniques: 2}}, nil
}
func (fake) TrafficPaths(context.Context, string) ([]github.PopularPath, error) { return nil, nil }

func TestBuild(t *testing.T) {
	s, err := Build(context.Background(), fake{}, []string{"delistd"}, discard)
	if err != nil {
		t.Fatal(err)
	}
	r := s.Repos[0]
	if !r.OpenIssuesOK || r.OpenIssues != 1 || r.Stars != 5 {
		t.Fatalf("stats = %+v", r)
	}
	if len(r.Downloads) != 1 || r.Downloads[0].Tag != "v1" {
		t.Fatalf("drafts must be skipped: %+v", r.Downloads)
	}
	if !r.TrafficOK || r.Views[0].Date != "2026-11-13" || r.Referrers[0].Name != "google.com" {
		t.Fatalf("traffic = %+v", r)
	}
}

func TestBuildTrafficForbidden(t *testing.T) {
	s, err := Build(context.Background(), fake{trafficErr: errors.New("HTTP 403")}, []string{"delistd"}, discard)
	if err != nil {
		t.Fatal(err)
	}
	if s.Repos[0].TrafficOK || s.Repos[0].Stars != 5 {
		t.Fatalf("%+v", s.Repos[0])
	}
}

func TestAllPublicExpandsToPublicNonArchivedNonForkRepos(t *testing.T) {
	f := fake{repos: []github.Repo{
		{Name: "zeta"},
		{Name: "alpha"},
		{Name: "secret", Private: true},
		{Name: "old", Archived: true},
		{Name: "someone-elses", Fork: true},
	}}
	got, err := resolve(context.Background(), f, []string{"public"})
	if err != nil || !reflect.DeepEqual(got, []string{"alpha", "zeta"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestAllPublicMixesWithNamesWithoutDuplicates(t *testing.T) {
	f := fake{repos: []github.Repo{{Name: "alpha"}, {Name: "delistd"}}}
	got, err := resolve(context.Background(), f, []string{"delistd", "PUBLIC"})
	if err != nil || !reflect.DeepEqual(got, []string{"delistd", "alpha"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestBuildWithAllPublicCoversEachRepo(t *testing.T) {
	f := fake{repos: []github.Repo{{Name: "a"}, {Name: "b"}}}
	s, err := Build(context.Background(), f, []string{"public"}, discard)
	if err != nil || len(s.Repos) != 2 || s.Repos[1].Name != "b" {
		t.Fatalf("%+v, %v", s.Repos, err)
	}
}

func TestBuildSkipsOnlyMissingRepos(t *testing.T) {
	ctx, names := context.Background(), []string{"gone", "ok"}
	gone := map[string]error{"gone": github.ErrNotFound}

	s, err := Build(ctx, fake{infoErr: gone}, names, discard)
	if err != nil || len(s.Repos) != 1 || s.Repos[0].Name != "ok" {
		t.Fatalf("one 404: %+v, %v", s.Repos, err)
	}
	if _, err := Build(ctx, fake{infoErr: gone}, names[:1], discard); err == nil {
		t.Fatal("every repo missing should fail the poll")
	}
	if _, err := Build(ctx, fake{infoErr: map[string]error{"gone": errors.New("HTTP 502")}}, names, discard); err == nil {
		t.Fatal("a 502 should fail the poll so cached data stays up")
	}
}

func TestBuildOpenIssuesNeedPRCount(t *testing.T) {
	s, err := Build(context.Background(), fake{prErr: errors.New("HTTP 403")}, []string{"a"}, discard)
	if err != nil || s.Repos[0].OpenIssuesOK {
		t.Fatalf("%+v, %v; want open issues marked unreadable", s.Repos, err)
	}
}
