// Command github-actions-runner-exporter exposes an organization's
// GitHub Actions self-hosted runner status plus repo/CI/PR/Dependabot
// health as Prometheus metrics.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/drumandbytes/github-actions-runner-exporter/internal/adoption"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/billing"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/collector"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/config"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/fetch"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/github"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/orgstats"
	"github.com/drumandbytes/github-actions-runner-exporter/internal/runners"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.FromEnv()
	if err != nil {
		log.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	client := github.NewClient(cfg.GitHubOrg, cfg.GitHubToken, cfg.RequestTimeout)

	runnerFetcher := fetch.New(func(ctx context.Context) (runners.Summary, error) {
		return runners.Build(ctx, client)
	}, cfg.RunnerCacheTTL, cfg.RunnerCacheMaxStale, log)

	feed := orgstats.NewFeed()
	orgFetcher := fetch.New(func(ctx context.Context) (orgstats.Summary, error) {
		return orgstats.Build(ctx, client, feed, log)
	}, cfg.OrgCacheTTL, cfg.OrgCacheMaxStale, log)

	registry := prometheus.NewRegistry()
	registry.MustRegister(collector.NewAPIRequests(client.RequestCounts))
	registry.MustRegister(collector.New(cfg.GitHubOrg, runnerFetcher, orgFetcher, client.RateLimits, cfg.RunnerCacheTTL, cfg.RunnerCacheMaxStale, cfg.OrgCacheTTL, cfg.OrgCacheMaxStale), feed)

	if len(cfg.AdoptionRepos) > 0 {
		adoptionFetcher := fetch.New(func(ctx context.Context) (adoption.Summary, error) {
			return adoption.Build(ctx, client, cfg.AdoptionRepos, log)
		}, cfg.AdoptionCacheTTL, cfg.AdoptionCacheMaxStale, log)
		registry.MustRegister(collector.NewAdoption(adoptionFetcher, cfg.AdoptionCacheTTL, cfg.AdoptionCacheMaxStale))
	}

	if cfg.Billing {
		billingFetcher := fetch.New(func(ctx context.Context) (billing.Summary, error) {
			return billing.Build(ctx, client, time.Now())
		}, cfg.BillingCacheTTL, cfg.BillingCacheMaxStale, log)
		registry.MustRegister(collector.NewBilling(billingFetcher, cfg.BillingIncludedMinutes, cfg.BillingCacheTTL, cfg.BillingCacheMaxStale))
	}

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	log.Info("listening", "addr", cfg.ListenAddr)
	if err := http.ListenAndServe(cfg.ListenAddr, mux); err != nil { //nolint:gosec // homelab-internal, timeouts not critical
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
