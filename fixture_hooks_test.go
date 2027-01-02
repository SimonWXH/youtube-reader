package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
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
		"FOLIO_FIXTURE_NATIVE_QR",
		"FOLIO_FIXTURE_GROUP_ORDER",
		"FOLIO_FIXTURE_SEED_ORDER",
		"FOLIO_FIXTURE_ANIM_ELAPSED_MS",
		"FOLIO_FIXTURE_MARKED_TOAST",
		"FOLIO_FIXTURE_PANE_STATE",
		"FOLIO_FIXTURE_SETTINGS_LOCALE",
		"FOLIO_FIXTURE_SUMMARY_COLLAPSED",
		"FOLIO_FIXTURE_OPEN_DIALOG",
		"FOLIO_FIXTURE_SHOW_TOAST",
		"FOLIO_FIXTURE_SHOW_TOAST_MS",
	} {
		t.Setenv(k, "")
	}
	if os.Getenv("FOLIO_FIXTURE_PAIR_CODE") != "" || os.Getenv("FOLIO_FIXTURE_PAIR_ADDR") != "" || os.Getenv("FOLIO_FIXTURE_PAIR_TTL_SECS") != "" {
		t.Fatal("pair fixture env vars must be empty on normal launch")
	}
	if os.Getenv("FOLIO_FIXTURE_AVATAR_COLORS") != "" || os.Getenv("FOLIO_FIXTURE_NATIVE_QR") != "" {
		t.Fatal("avatar/native QR fixture env vars must be empty on normal launch")
	}
	if got := parseWereadFixtureDuration("12h35m · 6.2%"); got != 12*3600+35*60 {
		t.Fatalf("parseWereadFixtureDuration(12h35m · 6.2%%) = %d; want %d", got, 12*3600+35*60)
	}
	if got := parseWereadFixtureDuration("8小时57分钟"); got != 8*3600+57*60 {
		t.Fatalf("parseWereadFixtureDuration(8小时57分钟) = %d; want %d", got, 8*3600+57*60)
	}
	if got := parseWereadFixtureDuration("3小时30分 · 88.5%"); got != 3*3600+30*60 {
		t.Fatalf("parseWereadFixtureDuration(3小时30分 · 88.5%%) = %d; want %d", got, 3*3600+30*60)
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
	if applyWereadFixtureStats("year", &sum, nil, nil, nil, nil, new(string), nil) {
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
	var pubs []wereadPublisherTag
	lbl := ""
	if !applyWereadFixtureStats("year", &sum, &bars, &top, &cats, &pubs, &lbl, nil) {
		t.Fatal("applyWereadFixtureStats returned false with fixture JSON")
	}
	if sum.TotalSeconds != 252*3600+14*60 || sum.ReadDays != 331 || len(cats) != 2 || cats[0].Percent != 35.9 {
		t.Fatalf("unexpected fixture stats: sum=%+v cats=%+v", sum, cats)
	}
}

// TestFixtureHooksDefaultToProductBehavior pins the eight later fixture hooks:
// unset, every path produces the product's normal output and state.
func TestFixtureHooksDefaultToProductBehavior(t *testing.T) {
	t.Run("GROUP_ORDER", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_GROUP_ORDER", "")
		s := &core.SyncState{}
		s.ReplaceGroups(
			[]core.ChannelGroup{{ID: "g1", Name: "Group", ChannelIDs: []string{"c-z", "c-a"}}},
			[]core.Channel{{ID: "c-z", Title: "Zeta"}, {ID: "c-a", Title: "Alpha"}}, 1,
		)
		if got := s.Groups["g1"].ChannelIDs; len(got) != 2 || got[0] != "c-a" || got[1] != "c-z" {
			t.Fatalf("normal ReplaceGroups order = %v, want sorted [c-a c-z]", got)
		}
		t.Setenv("FOLIO_FIXTURE_GROUP_ORDER", "1")
		f := &core.SyncState{}
		f.ReplaceGroups(
			[]core.ChannelGroup{{ID: "g1", Name: "Group", ChannelIDs: []string{"c-z", "c-a"}}},
			[]core.Channel{{ID: "c-z", Title: "Zeta"}, {ID: "c-a", Title: "Alpha"}}, 1,
		)
		if got := f.Groups["g1"].ChannelIDs; got[0] != "c-z" || got[1] != "c-a" {
			t.Fatalf("fixture ReplaceGroups order = %v, want preserved [c-z c-a]", got)
		}
	})

	t.Run("SEED_ORDER", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_SEED_ORDER", "")
		a := &App{Selected: "all", RSSArticles: []core.RSSArticle{
			{ID: "art-1", PublishedAt: "2026-12-20T00:00:00Z"},
			{ID: "art-2", PublishedAt: "2026-12-31T00:00:00Z"},
		}}
		if got := a.VisibleRSSArticles(); len(got) != 2 || got[0].ID != "art-2" {
			t.Fatalf("normal VisibleRSSArticles = %v, want newest first", got)
		}
		t.Setenv("FOLIO_FIXTURE_SEED_ORDER", "1")
		if got := a.VisibleRSSArticles(); len(got) != 2 || got[0].ID != "art-1" {
			t.Fatalf("fixture VisibleRSSArticles = %v, want seed order", got)
		}
	})

	t.Run("ANIM_ELAPSED_MS", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_ANIM_ELAPSED_MS", "")
		w := &Window{}
		start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
		if got := w.workspaceAnimElapsed(WorkspaceVideos, "k", start); got != 0 {
			t.Fatalf("first animation frame elapsed = %v, want 0", got)
		}
		if got := w.workspaceAnimElapsed(WorkspaceVideos, "k", start.Add(50*time.Millisecond)); got != 50*time.Millisecond {
			t.Fatalf("normal elapsed = %v, want 50ms", got)
		}
		t.Setenv("FOLIO_FIXTURE_ANIM_ELAPSED_MS", "180")
		if got := w.workspaceAnimElapsed(WorkspaceVideos, "k", start); got != 180*time.Millisecond {
			t.Fatalf("fixture elapsed = %v, want 180ms", got)
		}
	})

	t.Run("MARKED_TOAST", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_MARKED_TOAST", "")
		if got := markedToastText(false); got != "Marked as read" {
			t.Fatalf("normal English marked toast = %q", got)
		}
		if got := markedToastText(true); got != "已标记为已看" {
			t.Fatalf("normal Chinese marked toast = %q", got)
		}
		t.Setenv("FOLIO_FIXTURE_MARKED_TOAST", "已标记为已看")
		if got := markedToastText(false); got != "已标记为已看" {
			t.Fatalf("fixture marked toast override = %q", got)
		}
	})

	t.Run("PANE_STATE", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_PANE_STATE", "")
		a, w := sidebarFooterApp(t, 1)
		a.Selected = "all"
		a.Videos = []core.Video{{ID: "v-pane-state", Title: "Normal pane content", ChannelID: "ch-00", PublishedAt: "2026-12-31T00:00:00Z"}}
		tt := ui.NewTester(w.shell, 1280, 808)
		tt.SetLocale("zh-Hans")
		tt.Frame()
		if !tt.HasText("Normal pane content") {
			t.Fatalf("normal pane lost its content: %v", tt.Texts())
		}
		t.Setenv("FOLIO_FIXTURE_PANE_STATE", "loading")
		tt.Frame()
		if tt.HasText("Normal pane content") {
			t.Fatal("loading fixture pane still shows the normal content")
		}
		if _, ok := tt.Find(mui.LoadingGridLabel); !ok {
			t.Fatalf("loading fixture pane has no skeleton grid: %v", tt.Texts())
		}
	})

	t.Run("SETTINGS_LOCALE", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_SETTINGS_LOCALE", "")
		var got string
		tt := ui.NewTester(func(c *ui.Context) { got = settingsLocale(c) }, 40, 40)
		tt.SetLocale("zh-Hans")
		tt.Frame()
		if got != "zh-Hans" {
			t.Fatalf("normal settings locale = %q, want frame locale zh-Hans", got)
		}
		t.Setenv("FOLIO_FIXTURE_SETTINGS_LOCALE", "en")
		tt.Frame()
		if got != "en" {
			t.Fatalf("fixture settings locale = %q, want en", got)
		}
	})

	t.Run("SUMMARY_COLLAPSED", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_SUMMARY_COLLAPSED", "")
		w := &Window{}
		if !w.readerSummaryEnabled() {
			t.Fatal("normal reader summary starts disabled")
		}
		t.Setenv("FOLIO_FIXTURE_SUMMARY_COLLAPSED", "1")
		if w.readerSummaryEnabled() {
			t.Fatal("summary-collapsed fixture kept the summary enabled")
		}
	})

	t.Run("OPEN_DIALOG", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_OPEN_DIALOG", "")
		w := &Window{app: &App{}}
		w.fixtureOpenDialog()
		if w.addLinkDialog.open || w.wereadLoginOpen || w.addDialog.open || w.addRSSDialog.open {
			t.Fatal("unset open-dialog fixture changed dialog state")
		}
		t.Setenv("FOLIO_FIXTURE_OPEN_DIALOG", "add-link")
		w2 := &Window{app: &App{}}
		w2.fixtureOpenDialog()
		if !w2.addLinkDialog.open {
			t.Fatal("add-link fixture hook did not open the dialog")
		}
		t.Setenv("FOLIO_FIXTURE_OPEN_DIALOG", "popover-aa")
		w3 := &Window{app: &App{}}
		w3.fixtureOpenDialog()
		if !w3.ai.aaOpen {
			t.Fatal("popover-aa fixture hook did not open the reading appearance popover")
		}
		t.Setenv("FOLIO_FIXTURE_OPEN_DIALOG", "popover-menubar")
		w4 := &Window{app: &App{}}
		w4.fixtureOpenDialog()
		if !w4.fixtureDialogOpened {
			t.Fatal("popover-menubar fixture hook did not record its launch request")
		}
	})

	t.Run("SHOW_TOAST", func(t *testing.T) {
		t.Setenv("FOLIO_FIXTURE_SHOW_TOAST", "")
		t.Setenv("FOLIO_FIXTURE_SHOW_TOAST_MS", "")
		w := &Window{app: &App{}}
		w.fixtureOpenDialog()
		if len(w.pendingToasts) != 0 || w.fixtureDialogOpened {
			t.Fatal("unset show-toast fixture changed launch state")
		}
		t.Setenv("FOLIO_FIXTURE_SHOW_TOAST", "已标记为已看")
		w2 := &Window{app: &App{}}
		w2.fixtureOpenDialog()
		if !w2.fixtureDialogOpened || len(w2.pendingToasts) != 1 || w2.pendingToasts[0].Title != "已标记为已看" || w2.pendingToasts[0].Timeout != 2600*time.Millisecond {
			t.Fatalf("show-toast fixture queued %+v, want one Chinese toast with 2600ms timeout", w2.pendingToasts)
		}
		t.Setenv("FOLIO_FIXTURE_SHOW_TOAST_MS", "12000")
		w3 := &Window{app: &App{}}
		w3.fixtureOpenDialog()
		if len(w3.pendingToasts) != 1 || w3.pendingToasts[0].Timeout != 12000*time.Millisecond {
			t.Fatalf("show-toast-ms fixture queued %+v, want 12000ms timeout", w3.pendingToasts)
		}
	})
}

func TestOpenWorkspaceAddDispatchesByWorkspace(t *testing.T) {
	cases := []struct {
		ws   string
		want func(*Window) bool
	}{
		{WorkspaceVideos, func(w *Window) bool { return w.addDialog.open && !w.addRSSDialog.open && !w.addLinkDialog.open && !w.wereadLoginOpen }},
		{WorkspaceRSS, func(w *Window) bool { return w.addRSSDialog.open && !w.addDialog.open && !w.addLinkDialog.open && !w.wereadLoginOpen }},
		{WorkspaceReadLater, func(w *Window) bool { return w.addLinkDialog.open && !w.addDialog.open && !w.addRSSDialog.open && !w.wereadLoginOpen }},
		{WorkspaceWeChatNotes, func(w *Window) bool { return w.wereadLoginOpen && !w.addDialog.open && !w.addRSSDialog.open && !w.addLinkDialog.open }},
	}
	for _, tc := range cases {
		t.Run(tc.ws, func(t *testing.T) {
			w := &Window{app: &App{}}
			w.activeWorkspace = tc.ws
			w.openWorkspaceAdd()
			if !tc.want(w) {
				t.Fatalf("workspace %s opened wrong dialog: add=%v rss=%v link=%v weread=%v",
					tc.ws, w.addDialog.open, w.addRSSDialog.open, w.addLinkDialog.open, w.wereadLoginOpen)
			}
		})
	}
}
