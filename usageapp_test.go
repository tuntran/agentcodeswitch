package main

import (
	"testing"
	"time"

	"github.com/tuntran/agentcodeswitch/internal/usage"
)

// A report cached before the TTL elapsed is served; one cached before it is not.
// The stale half is the bug this guards: a window left open overnight kept
// answering with the day it was started on.
func TestUsageCacheExpires(t *testing.T) {
	c := newUsageCache()
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	c.put("com", usage.Report{Source: "com"})

	now = now.Add(usageCacheTTL - time.Second)
	if got, ok := c.get("com"); !ok || got.Source != "com" {
		t.Fatalf("within TTL: got %+v hit=%v, want the cached report", got, ok)
	}

	now = now.Add(2 * time.Second)
	if _, ok := c.get("com"); ok {
		t.Fatal("past TTL: got a hit, want a miss")
	}
}
