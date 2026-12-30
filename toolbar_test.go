package main

import (
	"context"
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

func TestToolbarMarkAllReadVideos(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	a := &App{
		Dir: dir,
		Settings: core.Settings{
			ActiveWorkspace: WorkspaceVideos,
			SyncPath:        filepath.Join(dir, "sync.json"),
		},
		Sync: core.SyncState{},
		Videos: []core.Video{
			{ID: "v-1", ChannelID: "ch-a", Title: "One", PublishedAt: now.Add(-time.Hour).Format(time.RFC3339)},
			{ID: "v-2", ChannelID: "ch-a", Title: "Two", PublishedAt: now.Add(-2 * time.Hour).Format(time.RFC3339)},
			{ID: "v-3", ChannelID: "ch-b", Title: "Three", PublishedAt: now.Add(-3 * time.Hour).Format(time.RFC3339)},
		},
		Selected: "channel:ch-a",
		now:      func() time.Time { return now },
	}
	a.Sync.MarkRead("v-2", now.Add(-30*time.Minute).UnixMilli())

	w := &Window{
		app:             a,
		activeWorkspace: WorkspaceVideos,
	}

	w.toolbarMarkAllRead()

	// On Videos, the toolbar button opens the confirmation modal before
	// mutating read state (mac-modal-confirm-mark-all).
	st := w.confirmMarkAllState()
	if !st.open {
		t.Fatal("expected mark-all confirmation modal to open on Videos")
	}
	if st.unread != 1 {
		t.Fatalf("confirmation unread count = %d, want 1", st.unread)
	}
	if a.Sync.IsRead("v-1") {
		t.Fatal("expected v-1 to stay unread until confirmed")
	}
	// Simulate user confirming.
	st.open = false
	a.MarkAllVideosRead(a.VisibleVideos())
	w.toast(nil, videoBulkReadToast(effectiveLocale(), 1), false)

	if !a.Sync.IsRead("v-1") {
		t.Fatal("expected visible unread video v-1 to be marked read")
	}
	if !a.Sync.IsRead("v-2") {
		t.Fatal("expected already-read video v-2 to stay read")
	}
	if a.Sync.IsRead("v-3") {
		t.Fatal("expected out-of-scope video v-3 to stay unread")
	}
	if a.SaveSyncCalls != 1 {
		t.Fatalf("SaveSyncCalls = %d, want 1", a.SaveSyncCalls)
	}
	if len(w.pendingToasts) != 1 {
		t.Fatalf("pendingToasts len = %d, want 1", len(w.pendingToasts))
	}
	if got := w.pendingToasts[0].Title; got != videoBulkReadToast(effectiveLocale(), 1) {
		t.Fatalf("toast = %q, want %q", got, videoBulkReadToast(effectiveLocale(), 1))
	}
	if w.pendingToasts[0].Type == "error" {
		t.Fatalf("unexpected error toast: %+v", w.pendingToasts[0])
	}

	// Second call is a no-op with a zero-count toast.
	w.pendingToasts = nil
	w.toolbarMarkAllRead()
	if a.SaveSyncCalls != 1 {
		t.Fatalf("second SaveSyncCalls = %d, want 1", a.SaveSyncCalls)
	}
	if len(w.pendingToasts) != 1 || w.pendingToasts[0].Title != videoBulkReadToast(effectiveLocale(), 0) {
		t.Fatalf("second toast = %+v, want %q", w.pendingToasts, videoBulkReadToast(effectiveLocale(), 0))
	}
}

func TestToolbarMarkAllReadRSS(t *testing.T) {
	a := newTestApp(t, t.TempDir())
	t.Cleanup(func() { a.Close() })
	ctx := context.Background()
	now := time.Now()
	nowStr := now.UTC().Format(time.RFC3339)

	feedA := core.RSSFeed{ID: "feed-a", Title: "Feed A", FeedURL: "https://example.com/a.xml", UpdatedAt: now.UnixMilli()}
	feedB := core.RSSFeed{ID: "feed-b", Title: "Feed B", FeedURL: "https://example.com/b.xml", UpdatedAt: now.UnixMilli()}
	if err := a.Store.SaveRSSFeed(ctx, feedA); err != nil {
		t.Fatalf("save feedA: %v", err)
	}
	if err := a.Store.SaveRSSFeed(ctx, feedB); err != nil {
		t.Fatalf("save feedB: %v", err)
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{
		{ID: "art-1", FeedID: feedA.ID, Title: "A1", PublishedAt: nowStr, UpdatedAt: now.UnixMilli()},
		{ID: "art-2", FeedID: feedA.ID, Title: "A2", PublishedAt: nowStr, UpdatedAt: now.UnixMilli()},
		{ID: "art-3", FeedID: feedB.ID, Title: "B1", PublishedAt: nowStr, UpdatedAt: now.UnixMilli()},
	}); err != nil {
		t.Fatalf("save articles: %v", err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatalf("reload rss: %v", err)
	}
	if err := a.SetActiveWorkspace(WorkspaceRSS); err != nil {
		t.Fatalf("set active workspace: %v", err)
	}
	a.Selected = "feed:" + feedA.ID

	if got := a.RSSUnreadCount(""); got != 3 {
		t.Fatalf("initial total RSS unread = %d, want 3", got)
	}

	w := &Window{
		app:             a,
		activeWorkspace: WorkspaceRSS,
	}
	w.toolbarMarkAllRead()

	if got := a.RSSUnreadCount(""); got != 1 {
		t.Fatalf("after mark all total RSS unread = %d, want 1", got)
	}
	if a.RSSUnreadCount(feedA.ID) != 0 {
		t.Fatalf("feedA unread = %d, want 0", a.RSSUnreadCount(feedA.ID))
	}
	if a.RSSUnreadCount(feedB.ID) != 1 {
		t.Fatalf("feedB unread = %d, want 1", a.RSSUnreadCount(feedB.ID))
	}
	if len(w.pendingToasts) != 1 || w.pendingToasts[0].Title != rssBulkReadToast(effectiveLocale(), 2) {
		t.Fatalf("toast = %+v, want %q", w.pendingToasts, rssBulkReadToast(effectiveLocale(), 2))
	}

	// Closing the store makes MarkRSSReadScope fail; verify an error toast is emitted.
	w.pendingToasts = nil
	a.Selected = "feed:" + feedB.ID
	if err := a.Store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	w.toolbarMarkAllRead()
	if len(w.pendingToasts) != 1 || w.pendingToasts[0].Type != "error" {
		t.Fatalf("error toast = %+v, want single error toast", w.pendingToasts)
	}
}

func TestToolbarMarkAllReadOfflineAndOtherWorkspaces(t *testing.T) {
	dir := t.TempDir()
	a := &App{
		Dir: dir,
		Settings: core.Settings{
			ActiveWorkspace: WorkspaceVideos,
			SyncPath:        filepath.Join(dir, "sync.json"),
		},
		Sync:   core.SyncState{},
		Videos: []core.Video{{ID: "v-off", Title: "Stay Unread"}},
	}
	w := &Window{
		app:             a,
		activeWorkspace: WorkspaceVideos,
		offline:         true,
	}
	w.toolbarMarkAllRead()
	if a.Sync.IsRead("v-off") {
		t.Fatal("offline mark-all must not change read state")
	}
	if len(w.pendingToasts) != 1 || w.pendingToasts[0].Type != "error" {
		t.Fatalf("offline toast = %+v, want single error toast", w.pendingToasts)
	}

	// Non-Videos/non-RSS workspaces must be a no-op with no toast.
	w.offline = false
	w.pendingToasts = nil
	w.activeWorkspace = WorkspaceReadLater
	a.Settings.ActiveWorkspace = WorkspaceReadLater
	w.toolbarMarkAllRead()
	if a.Sync.IsRead("v-off") || len(w.pendingToasts) != 0 {
		t.Fatalf("ReadLater workspace changed state or toasted: read=%v toasts=%+v", a.Sync.IsRead("v-off"), w.pendingToasts)
	}
}

func TestVideoBulkReadToastBilingual(t *testing.T) {
	cases := []struct {
		locale  string
		changed int
		want    string
	}{
		{"en", 0, "No videos to mark"},
		{"en", 1, "Marked 1 video as read"},
		{"en", 5, "Marked 5 videos as read"},
		{"zh-Hans", 0, "没有需要标记的视频"},
		{"zh-Hans", 1, "已将 1 个视频标记为已读"},
		{"zh-Hans", 5, "已将 5 个视频标记为已读"},
	}
	for _, tc := range cases {
		if got := videoBulkReadToast(tc.locale, tc.changed); got != tc.want {
			t.Fatalf("videoBulkReadToast(%q, %d) = %q, want %q", tc.locale, tc.changed, got, tc.want)
		}
	}
}

func sameRGBA(got color.Color, want ui.Color) bool {
	r, g, b, a := got.RGBA()
	return absDiff(int(r>>8), int(want.R)) <= 2 &&
		absDiff(int(g>>8), int(want.G)) <= 2 &&
		absDiff(int(b>>8), int(want.B)) <= 2 &&
		absDiff(int(a>>8), int(want.A)) <= 2
}

func TestResolveWindowAppearanceOverridesSystemThemeAndPreservesBaseMetrics(t *testing.T) {
	lightBase := ui.LightTheme()
	lightBase.Spacing = 6
	lightBase.FontSize = 15
	lightBase.TooltipDelay = 300 * time.Millisecond
	lightBase.Radius = 9

	tokens, themed := resolveWindowAppearance(lightBase, core.Settings{
		ThemeMode:   "dark",
		PaletteID:   "ocean",
		SchemeStyle: "vibrant",
	})
	wantTokens := mui.NewTokensForPalette(lightBase, true, "ocean", "vibrant")
	if !tokens.Dark || !themed.Dark {
		t.Fatalf("dark override got tokens.Dark=%v themed.Dark=%v, want true", tokens.Dark, themed.Dark)
	}
	if tokens != wantTokens {
		t.Fatalf("tokens mismatch: got %+v want %+v", tokens, wantTokens)
	}
	if themed.Background != wantTokens.App || themed.Surface != wantTokens.Surface || themed.Accent != wantTokens.Accent {
		t.Fatalf("themed colors not derived from palette tokens: %+v", themed)
	}
	if themed.Spacing != 6 || themed.FontSize != 15 || themed.TooltipDelay != 300*time.Millisecond || themed.Radius != 9 {
		t.Fatalf("base metrics lost on flip: spacing=%v font=%v delay=%v radius=%v",
			themed.Spacing, themed.FontSize, themed.TooltipDelay, themed.Radius)
	}
	if themed.Scrollbar != ui.DarkTheme().Scrollbar {
		t.Fatalf("scrollbar = %+v, want dark theme scrollbar %+v", themed.Scrollbar, ui.DarkTheme().Scrollbar)
	}

	darkBase := ui.DarkTheme()
	lightTokens, lightThemed := resolveWindowAppearance(darkBase, core.Settings{
		ThemeMode:   "light",
		PaletteID:   "forest",
		SchemeStyle: "neutral",
	})
	if lightTokens.Dark || lightThemed.Dark {
		t.Fatalf("light override got tokens.Dark=%v themed.Dark=%v, want false", lightTokens.Dark, lightThemed.Dark)
	}
	if lightThemed.Scrollbar != ui.LightTheme().Scrollbar {
		t.Fatalf("scrollbar = %+v, want light theme scrollbar %+v", lightThemed.Scrollbar, ui.LightTheme().Scrollbar)
	}

	sysTokens, sysThemed := resolveWindowAppearance(darkBase, core.Settings{ThemeMode: "system"})
	if !sysTokens.Dark || !sysThemed.Dark || sysTokens != mui.NewTokens(darkBase, true) {
		t.Fatalf("system mode did not preserve baseline dark tokens: %+v", sysTokens)
	}
}

func exactRGBA(got color.Color, want ui.Color) bool {
	r, g, b, a := got.RGBA()
	return uint8(r>>8) == want.R && uint8(g>>8) == want.G && uint8(b>>8) == want.B && uint8(a>>8) == want.A
}

func TestShellAppliesAppearanceAndRailFollowTheme(t *testing.T) {
	makeWin := func(railFollow bool) *Window {
		a := &App{
			Dir:      t.TempDir(),
			Selected: "all",
			Settings: core.Settings{
				APIKey:          "test-key",
				ThemeMode:       "dark",
				PaletteID:       "ocean",
				SchemeStyle:     "vibrant",
				RailFollowTheme: railFollow,
			},
			Sync: core.SyncState{
				Favorites:  map[string]core.FavoriteRecord{},
				ReadStates: map[string]map[string]core.ReadRecord{},
				Channels:   map[string]core.Channel{},
			},
		}
		return &Window{app: a, selectedIndex: new(int)}
	}
	wantPalette := mui.NewTokensForPalette(ui.LightTheme(), true, "ocean", "vibrant")
	wantNeutralDark := mui.NewTokens(ui.LightTheme(), true)
	if wantPalette.Sidebar == wantNeutralDark.Sidebar {
		t.Fatalf("test fixture sidebar colors match (%v); pick a palette that differs from neutral dark", wantPalette.Sidebar)
	}

	// RailFollowTheme=false keeps rail on neutral dark sidebar while toolbar and content take the Ocean palette.
	wNeutral := makeWin(false)
	ttNeutral := ui.NewTester(wNeutral.shell, 1280, 808)
	ttNeutral.Frame()
	ttNeutral.Advance(mui.MotionInteraction + 20*time.Millisecond)
	ttNeutral.Frame()
	img := ttNeutral.Image()
	// Sample empty toolbar space left of the centered ⌘K command pill.
	if got := img.At(200, 20); !exactRGBA(got, wantPalette.Sidebar) {
		t.Fatalf("toolbar pixel = %v, want ocean dark sidebar %v", got, wantPalette.Sidebar)
	}
	if got := img.At(350, 60); !exactRGBA(got, wantPalette.App) {
		t.Fatalf("content pixel = %v, want ocean dark app %v", got, wantPalette.App)
	}
	if got := img.At(24, 400); !exactRGBA(got, wantNeutralDark.Sidebar) {
		t.Fatalf("rail pixel (follow=false) = %v, want neutral dark sidebar %v", got, wantNeutralDark.Sidebar)
	}

	// RailFollowTheme=true switches the rail sidebar surface to the selected Ocean palette.
	wFollow := makeWin(true)
	ttFollow := ui.NewTester(wFollow.shell, 1280, 808)
	ttFollow.Frame()
	ttFollow.Advance(mui.MotionInteraction + 20*time.Millisecond)
	ttFollow.Frame()
	if got := ttFollow.Image().At(24, 400); !exactRGBA(got, wantPalette.Sidebar) {
		t.Fatalf("rail pixel (follow=true) = %v, want ocean dark sidebar %v", got, wantPalette.Sidebar)
	}
}

func TestPrefersReducedMotionCombinesSystemAndLocalSetting(t *testing.T) {
	cases := []struct {
		name   string
		sys    bool
		local  bool
		want   bool
	}{
		{"neither", false, false, false},
		{"local only", false, true, true},
		{"system only", true, false, true},
		{"both", true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got bool
			tt := ui.NewTesterWith(func(c *ui.Context) {
				got = prefersReducedMotion(c, core.Settings{ReduceMotion: tc.local})
			}, 200, 200, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: tc.sys}})
			tt.Frame()
			if got != tc.want {
				t.Fatalf("prefersReducedMotion(sys=%v, local=%v) = %v, want %v", tc.sys, tc.local, got, tc.want)
			}
		})
	}
}
