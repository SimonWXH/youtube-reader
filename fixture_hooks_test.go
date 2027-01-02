package main

import (
	"strings"
	"testing"
)

func TestFixtureHooksLeaveNormalLaunchUnchanged(t *testing.T) {
	for _, k := range []string{
		"FOLIO_FIXTURE_PAIR_CODE",
		"FOLIO_FIXTURE_PAIR_ADDR",
		"FOLIO_FIXTURE_PAIR_TTL_SECS",
		"FOLIO_FIXTURE_ERROR_HOST",
		"FOLIO_FIXTURE_WEREAD_BOOK_COUNT",
	} {
		t.Setenv(k, "")
	}
	if got := wereadDisplayBookCount(12); got != 12 {
		t.Fatalf("wereadDisplayBookCount(12) = %d; want 12 when fixture env is unset", got)
	}
	if got := wereadDisplayBookCount(0); got != 0 {
		t.Fatalf("wereadDisplayBookCount(0) = %d; want 0 when fixture env is unset", got)
	}
	gotErr := sanitizeRefreshFailure(`Get "https://www.googleapis.com/youtube/v3/search": context deadline exceeded`, true)
	if !strings.Contains(gotErr, "www.googleapis.com") || strings.Contains(gotErr, "soundfield.press") {
		t.Fatalf("sanitizeRefreshFailure normal path = %q; want www.googleapis.com without fixture host", gotErr)
	}
	t.Setenv("FOLIO_FIXTURE_WEREAD_BOOK_COUNT", "445")
	if got := wereadDisplayBookCount(12); got != 445 {
		t.Fatalf("wereadDisplayBookCount(12) with fixture env = %d; want 445", got)
	}
	t.Setenv("FOLIO_FIXTURE_ERROR_HOST", "soundfield.press")
	gotFixtureErr := sanitizeRefreshFailure(`Get "https://www.googleapis.com/youtube/v3/search": context deadline exceeded`, true)
	if !strings.Contains(gotFixtureErr, "soundfield.press") {
		t.Fatalf("sanitizeRefreshFailure with fixture env = %q; want soundfield.press", gotFixtureErr)
	}
}
