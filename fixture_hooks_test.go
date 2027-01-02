package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFixtureHooksLeaveNormalLaunchUnchanged(t *testing.T) {
	for _, k := range []string{
		"FOLIO_FIXTURE_PAIR_CODE",
		"FOLIO_FIXTURE_PAIR_ADDR",
		"FOLIO_FIXTURE_PAIR_TTL_SECS",
		"FOLIO_FIXTURE_ERROR_HOST",
		"FOLIO_FIXTURE_WEREAD_BOOK_COUNT",
		"FOLIO_FIXTURE_STATS_DATA",
		"FOLIO_FIXTURE_RELTIME",
		"FOLIO_FIXTURE_AVATAR_COLORS",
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
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	if got := relativeTimeIn("zh-Hans", now, now.Add(-2*time.Hour)); got != "2 小时前" {
		t.Fatalf("relativeTimeIn normal path = %q; want 2 小时前", got)
	}
	var sum wereadStatsSummary
	sum.TotalSeconds = 100
	if applyWereadFixtureStats("year", &sum, nil, nil, nil, new(string)) {
		t.Fatal("applyWereadFixtureStats returned true with FOLIO_FIXTURE_STATS_DATA unset")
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
	t.Setenv("FOLIO_FIXTURE_RELTIME", "compact")
	if got := relativeTimeIn("zh-Hans", now, now.Add(-2*time.Hour)); got != "2h" {
		t.Fatalf("relativeTimeIn with FOLIO_FIXTURE_RELTIME=compact = %q; want 2h", got)
	}
	statsPath := filepath.Join(t.TempDir(), "stats.json")
	_ = os.WriteFile(statsPath, []byte(`{"year":{"period":"2026年","h":252,"m":14,"kpis":[{"v":"331","u":"天","l":"阅读天数"}],"cats":[{"name":"经济理财","pct":35.9},{"name":"文学","pct":16.7}]}}`), 0o600)
	t.Setenv("FOLIO_FIXTURE_STATS_DATA", statsPath)
	var bars []wereadBar
	var top []wereadTopBook
	var cats []wereadCategoryShare
	lbl := ""
	if !applyWereadFixtureStats("year", &sum, &bars, &top, &cats, &lbl) {
		t.Fatal("applyWereadFixtureStats returned false with fixture JSON")
	}
	if sum.TotalSeconds != 252*3600+14*60 || sum.ReadDays != 331 || len(cats) != 2 || cats[0].Percent != 35.9 {
		t.Fatalf("unexpected fixture stats: sum=%+v cats=%+v", sum, cats)
	}
}
