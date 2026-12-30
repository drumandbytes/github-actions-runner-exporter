// Package billing sums the current month's GitHub Actions usage per repo and
// SKU, on a slow TTL.
package billing

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
)

type Usage struct {
	Repo       string
	Visibility string // "public", "private", or "unknown" (e.g. deleted repo)
	SKU        string

	Minutes     float64
	HasMinutes  bool // false for SKUs billed in another unit, such as storage
	GrossAmount float64
	NetAmount   float64
}

type Summary struct {
	Usage []Usage
}

// Client is the subset of *github.Client this package calls; tests fake it.
type Client interface {
	Repos(ctx context.Context) ([]github.Repo, error)
	BillingUsage(ctx context.Context, year int, month time.Month) ([]github.UsageItem, error)
}

// Build reads the usage of now's month (UTC, as GitHub bills). Repo visibility
// matters because public repos' standard runner minutes are free: they are in
// the report but don't draw on the plan's included minutes. So a failed repo
// listing fails the poll instead of mislabelling.
func Build(ctx context.Context, client Client, now time.Time) (Summary, error) {
	now = now.UTC()
	items, err := client.BillingUsage(ctx, now.Year(), now.Month())
	if err != nil {
		return Summary{}, fmt.Errorf("billing usage (needs the organization permission Administration: read): %w", err)
	}
	repos, err := client.Repos(ctx)
	if err != nil {
		return Summary{}, err
	}
	visibility := map[string]string{}
	for _, r := range repos {
		v := "public"
		if r.Private {
			v = "private"
		}
		visibility[r.Name] = v
	}

	sums := map[[2]string]*Usage{}
	for _, it := range items {
		if !strings.EqualFold(it.Product, "actions") {
			continue
		}
		key := [2]string{it.RepositoryName, it.SKU}
		u := sums[key]
		if u == nil {
			v, ok := visibility[it.RepositoryName]
			if !ok {
				v = "unknown"
			}
			u = &Usage{Repo: it.RepositoryName, Visibility: v, SKU: it.SKU}
			sums[key] = u
		}
		if strings.EqualFold(it.UnitType, "minutes") {
			u.Minutes += it.Quantity
			u.HasMinutes = true
		}
		u.GrossAmount += it.GrossAmount
		u.NetAmount += it.NetAmount
	}

	var s Summary
	for _, u := range sums {
		s.Usage = append(s.Usage, *u)
	}
	sort.Slice(s.Usage, func(i, j int) bool {
		a, b := s.Usage[i], s.Usage[j]
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		return a.SKU < b.SKU
	})
	return s, nil
}
