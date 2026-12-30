package config

import (
	"strings"
	"testing"
	"time"
)

func TestDurations(t *testing.T) {
	t.Setenv("GITHUB_ORG", "org")
	t.Setenv("GITHUB_TOKEN", "token")
	t.Setenv("ORG_CACHE_TTL", "10m")
	if c, err := FromEnv(); err != nil || c.OrgCacheTTL != 10*time.Minute || c.RunnerCacheTTL != 15*time.Second {
		t.Fatalf("%+v, %v", c, err)
	}

	for _, bad := range []string{"300", "0s", "-5m"} {
		t.Setenv("ORG_CACHE_TTL", bad)
		if _, err := FromEnv(); err == nil || !strings.Contains(err.Error(), "ORG_CACHE_TTL") {
			t.Errorf("ORG_CACHE_TTL=%s: err = %v", bad, err)
		}
	}
}

func TestBilling(t *testing.T) {
	t.Setenv("GITHUB_ORG", "org")
	t.Setenv("GITHUB_TOKEN", "token")
	if c, err := FromEnv(); err != nil || c.Billing || c.BillingIncludedMinutes != 0 {
		t.Fatalf("%+v, %v", c, err)
	}
	t.Setenv("GITHUB_BILLING", "true")
	t.Setenv("GITHUB_BILLING_INCLUDED_MINUTES", "2000")
	if c, err := FromEnv(); err != nil || !c.Billing || c.BillingIncludedMinutes != 2000 {
		t.Fatalf("%+v, %v", c, err)
	}
	for key, bad := range map[string]string{"GITHUB_BILLING": "yep", "GITHUB_BILLING_INCLUDED_MINUTES": "-1"} {
		t.Setenv(key, bad)
		if _, err := FromEnv(); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%s: err = %v", key, bad, err)
		}
		t.Setenv(key, "")
	}
}
