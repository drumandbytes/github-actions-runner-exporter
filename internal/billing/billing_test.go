package billing

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

type fake struct {
	items []github.UsageItem
	err   error
	asked *string
}

func (f fake) Repos(context.Context) ([]github.Repo, error) {
	return []github.Repo{{Name: "app", Private: true}, {Name: "site"}}, nil
}

func (f fake) BillingUsage(_ context.Context, year int, month time.Month) ([]github.UsageItem, error) {
	if f.asked != nil {
		*f.asked = time.Date(year, month, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	}
	return f.items, f.err
}

func TestBuildSumsActionsUsagePerRepoAndSKU(t *testing.T) {
	line := func(product, sku, unit, repo string, q, gross, net float64) github.UsageItem {
		return github.UsageItem{Product: product, SKU: sku, UnitType: unit, RepositoryName: repo, Quantity: q, GrossAmount: gross, NetAmount: net}
	}
	var asked string
	f := fake{asked: &asked, items: []github.UsageItem{
		line("actions", "Actions Linux", "Minutes", "app", 10, 1, 0),
		line("actions", "Actions Linux", "Minutes", "app", 5, 0.5, 0.25),
		line("actions", "Actions storage", "GigabyteHours", "app", 3, 0.5, 0),
		line("actions", "Actions Linux", "Minutes", "site", 7, 0.5, 0),
		line("actions", "Actions Linux", "Minutes", "gone", 1, 0, 0),
		line("copilot", "Copilot", "Requests", "app", 99, 9, 9),
	}}
	// 1 Nov 00:30 +01:00 is still October in UTC
	got, err := Build(context.Background(), f, time.Date(2026, 11, 1, 0, 30, 0, 0, time.FixedZone("", 3600)))
	if err != nil {
		t.Fatal(err)
	}
	if asked != "2026-10" {
		t.Fatalf("asked for %s", asked)
	}
	want := []Usage{
		{Repo: "app", Visibility: "private", SKU: "Actions Linux", Minutes: 15, HasMinutes: true, GrossAmount: 1.5, NetAmount: 0.25},
		{Repo: "app", Visibility: "private", SKU: "Actions storage", GrossAmount: 0.5},
		{Repo: "gone", Visibility: "unknown", SKU: "Actions Linux", Minutes: 1, HasMinutes: true},
		{Repo: "site", Visibility: "public", SKU: "Actions Linux", Minutes: 7, HasMinutes: true, GrossAmount: 0.5},
	}
	if !reflect.DeepEqual(got.Usage, want) {
		t.Fatalf("usage = %+v", got.Usage)
	}
}

func TestBuildNamesTheMissingPermission(t *testing.T) {
	_, err := Build(context.Background(), fake{err: github.ErrNotFound}, time.Now())
	if !errors.Is(err, github.ErrNotFound) || !strings.Contains(err.Error(), "Administration") {
		t.Fatalf("err = %v", err)
	}
}
