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
