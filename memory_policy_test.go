package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// Intent: verify configureMemoryPolicy sets defaultGoMemLimit only when
// GOMEMLIMIT is unset, and idleReclaimer debounces reclaim callbacks
// (YOR-146 phase 2).
func TestMemoryPolicyDefaultsAndOverride(t *testing.T) {
	var applied int64
	ok := configureMemoryPolicy(func(string) string { return "" }, func(n int64) int64 {
		applied = n
		return n
	})
	if !ok {
		t.Fatalf("expected default memory limit to be applied when GOMEMLIMIT is unset")
	}
	if applied != defaultGoMemLimit {
		t.Fatalf("applied limit = %d, want %d", applied, defaultGoMemLimit)
	}

	applied = 0
	ok = configureMemoryPolicy(func(string) string { return "256MiB" }, func(n int64) int64 {
		applied = n
		return n
	})
	if ok || applied != 0 {
		t.Fatalf("expected explicit GOMEMLIMIT to be preserved, ok=%v applied=%d", ok, applied)
	}
}

func TestMemoryPolicyIdleReclaimerDebounces(t *testing.T) {
	var calls atomic.Int32
	r := newIdleReclaimer(30*time.Millisecond, func() {
		calls.Add(1)
	})
	r.Schedule()
	r.Schedule()
	r.Schedule()
	time.Sleep(80 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected debounced reclaim to fire once, got %d", got)
	}
}
