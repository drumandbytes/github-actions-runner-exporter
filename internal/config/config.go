// Package config reads env vars only; it runs as a container.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	GitHubOrg      string
	GitHubToken    string
	ListenAddr     string
	RequestTimeout time.Duration

	// runner status is real-time: short poll interval
	RunnerCacheTTL      time.Duration
	RunnerCacheMaxStale time.Duration

	// ~4 API calls per repo per refresh: long interval to stay inside the rate limit
	OrgCacheTTL      time.Duration
	OrgCacheMaxStale time.Duration

	// repos (names within GITHUB_ORG) to track adoption for; empty disables it
	AdoptionRepos         []string
	AdoptionCacheTTL      time.Duration
	AdoptionCacheMaxStale time.Duration

	// Actions billing usage, off by default: it needs an extra token permission
	Billing                bool
	BillingIncludedMinutes int // 0: no quota gauge
	BillingCacheTTL        time.Duration
	BillingCacheMaxStale   time.Duration
}

func FromEnv() (Config, error) {
	var errs []error
	duration := func(key string, def time.Duration) time.Duration {
		d, err := envDuration(key, def)
		errs = append(errs, err)
		return d
	}
	c := Config{
		GitHubOrg:      os.Getenv("GITHUB_ORG"),
		GitHubToken:    os.Getenv("GITHUB_TOKEN"),
		ListenAddr:     envString("LISTEN_ADDR", ":9222"),
		RequestTimeout: duration("GITHUB_REQUEST_TIMEOUT", 10*time.Second),

		RunnerCacheTTL:      duration("RUNNER_CACHE_TTL", 15*time.Second),
		RunnerCacheMaxStale: duration("RUNNER_CACHE_MAX_STALE", 5*time.Minute),

		OrgCacheTTL:      duration("ORG_CACHE_TTL", 5*time.Minute),
		OrgCacheMaxStale: duration("ORG_CACHE_MAX_STALE", 30*time.Minute),

		AdoptionRepos:         splitList(os.Getenv("ADOPTION_REPOS")),
		AdoptionCacheTTL:      duration("ADOPTION_CACHE_TTL", time.Hour),
		AdoptionCacheMaxStale: duration("ADOPTION_CACHE_MAX_STALE", 3*time.Hour),

		BillingCacheTTL:      duration("BILLING_CACHE_TTL", time.Hour),
		BillingCacheMaxStale: duration("BILLING_CACHE_MAX_STALE", 3*time.Hour),
	}
	if v := os.Getenv("GITHUB_BILLING"); v != "" {
		on, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("GITHUB_BILLING: %q is not true or false", v))
		}
		c.Billing = on
	}
	if v := os.Getenv("GITHUB_BILLING_INCLUDED_MINUTES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("GITHUB_BILLING_INCLUDED_MINUTES: %q is not a positive whole number", v))
		}
		c.BillingIncludedMinutes = n
	}

	if c.GitHubOrg == "" {
		return Config{}, fmt.Errorf("GITHUB_ORG is required")
	}
	if c.GitHubToken == "" {
		return Config{}, fmt.Errorf("GITHUB_TOKEN is required")
	}
	return c, errors.Join(errs...)
}

func envString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: %q is not a positive duration like 30s or 5m", key, v)
	}
	return d, nil
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
