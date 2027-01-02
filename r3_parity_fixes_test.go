package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// TestSidebarFooterCountsEveryVisibleVideo pins the status card to the whole
// library size while the All Videos row keeps the unread count.
func TestSidebarFooterCountsEveryVisibleVideo(t *testing.T) {
	a, w := sidebarFooterApp(t, 1)
	a.Channels = append([]core.Channel(nil), a.Channels...)
	a.Videos = []core.Video{
		{ID: "v1", ChannelID: "ch-00", Title: "One", PublishedAt: "2026-12-30T00:00:00Z"},
		{ID: "v2", ChannelID: "ch-00", Title: "Two", PublishedAt: "2026-12-29T00:00:00Z"},
		{ID: "v3", ChannelID: "ch-00", Title: "Three", PublishedAt: "2026-12-28T00:00:00Z"},
	}
	a.Sync.MarkRead("v3", 1)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	footer, ok := tt.AccessByRole(ui.RoleGroup, "侧栏状态")
	if !ok {
		t.Fatalf("sidebar status group missing: %v", tt.Texts())
	}
	_ = footer
	if !tt.HasText("3 条") {
		t.Fatalf("sidebar status card does not report the 3-video library: %v", tt.Texts())
	}
	all, ok := tt.Access("全部视频")
	if !ok {
		t.Fatalf("All Videos row missing: %v", tt.Texts())
	}
	_ = all
	if !tt.HasText("2") {
		t.Fatalf("All Videos unread count missing: %v", tt.Texts())
	}
}

// TestRSSReaderHeaderShowsKickerAndPills pins the prototype's header order:
// source/age/read time above the title, byline plus AI summary and translate
// pills below it, and the summary card's sample-summary footer.
func TestRSSReaderHeaderShowsKickerAndPills(t *testing.T) {
	a, w, _ := aiRootTestApp(t)
	art := seedRSSArticle(t, a, core.RSSArticle{
		ID:          "art-header-pills",
		FeedID:      "feed-header",
		Title:       "Polish Your Product",
		Link:        "https://feeds.example.com/header",
		PublishedAt: time.Now().Add(-2 * time.Hour).Format(time.RFC3339),
		ContentHTML: "<p>" + longSummaryBody() + "</p>",
		IsFullText:  true,
		Blocks:      []core.ArticleBlock{{Type: core.BlockParagraph, Text: longSummaryBody()}},
	})
	w.selectWorkspace(WorkspaceRSS)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()
	header, ok := tt.AccessByRole(ui.RoleGroup, "Article header")
	if !ok {
		t.Fatal("reader header missing")
	}
	feed, ok := rssHeaderNode(t, tt, header.Bounds, "AI Feed")
	if !ok {
		t.Fatalf("kicker source missing: %v", tt.Texts())
	}
	title, ok := rssHeaderNode(t, tt, header.Bounds, "Polish Your Product")
	if !ok {
		t.Fatal("reader title missing")
	}
	if feed.Y >= title.Y {
		t.Fatalf("kicker source %v should sit above title %v", feed, title)
	}
	for _, want := range []string{"36 em 舒适阅读列 · 隐藏系统滚动条", "2 分钟阅读", "AI 总结", "翻译", "示例摘要 · 跟随设置提示词"} {
		if !tt.HasText(want) {
			t.Fatalf("reader header missing %q: %v", want, tt.Texts())
		}
	}
}

// TestRSSFeedRowUsesInitialTileAndRedErrorDot pins the clean prototype's
// source avatar and failure marker.
func TestRSSFeedRowUsesInitialTileAndRedErrorDot(t *testing.T) {
	tokens := mui.NewTokens(nil, false)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(tokens.Sidebar).Padding(8).Children(func() {
			mui.SidebarRow{Key: "feed-initial", Label: "Craig Mod", Feed: true, Avatar: "https://example.com/missing.png", AvatarSeed: "feed-1"}.Build(c, tokens)
			mui.SidebarRow{Key: "feed-error", Label: "Sound Field", Feed: true, AvatarSeed: "feed-2", Count: "1", Error: true, ErrorTooltip: "failed"}.Build(c, tokens)
		})
	}, 260, 120)
	tt.Frame()
	if !tt.HasText("C") {
		t.Fatalf("feed initial tile missing: %v", tt.Texts())
	}
	img := tt.Image()
	dangerPixels := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if uint8(r>>8) == tokens.Danger.R && uint8(g>>8) == tokens.Danger.G && uint8(b>>8) == tokens.Danger.B {
				dangerPixels++
			}
		}
	}
	if dangerPixels == 0 {
		t.Fatal("red error dot missing from row")
	}
}

// TestWereadNoteLabelDropsChapterSuffix pins quote attribution to book and
// author only, without the chapter suffix the clean prototype omits.
func TestWereadNoteLabelDropsChapterSuffix(t *testing.T) {
	a := &App{WereadBooks: []core.WereadBook{{BookID: "b1", Title: "苦妓回忆录", Author: "[哥]加西亚·马尔克斯"}}}
	w := &Window{app: a}
	n := core.WereadNote{BookID: "b1", ChapterName: "第 3 章"}
	if got, want := wereadNoteBookLabel(w, n), "《苦妓回忆录》 · [哥]加西亚·马尔克斯"; got != want {
		t.Fatalf("note label = %q, want %q", got, want)
	}
}

// TestReadLaterSourceBadgesUsePrototypeLowercase pins the lowercase source
// tokens the clean prototype prints in saved-link cards and the reader kicker.
func TestReadLaterSourceBadgesUsePrototypeLowercase(t *testing.T) {
	cases := []struct {
		source core.ReadLaterSource
		want   string
	}{
		{core.ReadLaterSourceRaindrop, "raindrop"},
		{core.ReadLaterSourceRSS, "rss"},
		{core.ReadLaterSourceManual, "manual"},
	}
	for _, zh := range []bool{true, false} {
		for _, tc := range cases {
			if got := readLaterSourceBadge(tc.source, zh); got != tc.want {
				t.Fatalf("badge(%q, zh=%v) = %q, want %q", tc.source, zh, got, tc.want)
			}
		}
	}
}

// TestSplitAISummaryPointsSeparatesLeadAndBullets pins the summary card's
// takeaway paragraph plus dot bullets parsed from the model's markdown lines.
func TestSplitAISummaryPointsSeparatesLeadAndBullets(t *testing.T) {
	lead, points := splitAISummaryPoints("核心观点：桌面端阅读器应保持安静。\n\n- 按时间顺序呈现有限订阅。\n- 正文隐藏系统滚动条。\n- AI 总结放在标题下方。")
	if lead != "核心观点：桌面端阅读器应保持安静。" {
		t.Fatalf("lead = %q", lead)
	}
	if len(points) != 3 || points[0] != "按时间顺序呈现有限订阅。" || points[2] != "AI 总结放在标题下方。" {
		t.Fatalf("points = %q", points)
	}
	lead, points = splitAISummaryPoints("这是测试摘要：核心观点与关键事实。")
	if lead != "这是测试摘要：核心观点与关键事实。" || len(points) != 0 {
		t.Fatalf("single-paragraph summary = %q, %q", lead, points)
	}
}

// TestToastEntranceMatchesPrototypeJelly pins the notice entrance: 170ms fade
// plus a 260ms jelly scale from 0.95 and 14pt rise, suppressed under Reduce Motion.
func TestToastEntranceMatchesPrototypeJelly(t *testing.T) {
	scale, dy, op := mui.ToastMotion(0, false)
	if scale != 0.95 || dy != 14 || op != 0 {
		t.Fatalf("toast at t=0 = scale %v dy %v op %v, want 0.95/14/0", scale, dy, op)
	}
	midScale, midDy, midOp := mui.ToastMotion(170*time.Millisecond, false)
	if midOp != 1 {
		t.Fatalf("toast opacity at 170ms = %v, want 1", midOp)
	}
	if midScale <= 0.95 || midScale > 1 || midDy < 0 || midDy >= 14 {
		t.Fatalf("toast mid jelly = scale %v dy %v, want scale in (0.95,1] and dy in [0,14)", midScale, midDy)
	}
	if scale, dy, op := mui.ToastMotion(260*time.Millisecond, false); scale != 1 || dy != 0 || op != 1 {
		t.Fatalf("toast settled = %v/%v/%v, want 1/0/1", scale, dy, op)
	}
	if scale, dy, op := mui.ToastMotion(0, true); scale != 1 || dy != 0 || op != 1 {
		t.Fatalf("reduce motion toast = %v/%v/%v, want 1/0/1", scale, dy, op)
	}
}

// TestWereadStatsAllAveragesAcrossReadDays pins the all-time average to the
// active reading days rather than the span since the first read day.
func TestWereadStatsAllAveragesAcrossReadDays(t *testing.T) {
	t.Setenv("FOLIO_NOW", "2026-12-25T19:20:00+08:00")
	a, w := sidebarFooterApp(t, 0)
	a.WereadBooks = []core.WereadBook{{BookID: "b1", Title: "Book One", Category: "历史"}}
	a.WereadReadDays = []core.WereadReadingDay{
		{BookID: "b1", Day: 20190419, Seconds: 600},
		{BookID: "未知", Day: 20261224, Seconds: 1200},
	}
	a.WereadAllNotes = nil
	summary, _, top, _, _, _ := w.wereadStatsData("all", true)
	if summary.ReadDays != 2 || summary.TotalSeconds != 1800 || summary.AverageSeconds != 900 {
		t.Fatalf("all summary = %+v, want readDays=2 total=1800 avg=900", summary)
	}
	if len(top) != 1 || top[0].BookID != "b1" {
		t.Fatalf("all-time top = %+v, want only identifiable book b1", top)
	}
	// Week/month keep the unknown bucket; year drops it.
	a.WereadReadDays = []core.WereadReadingDay{
		{BookID: "b1", Day: 20261224, Seconds: 600},
		{BookID: "未知", Day: 20261225, Seconds: 1200},
	}
	_, _, yearTop, _, _, _ := w.wereadStatsData("year", true)
	for _, b := range yearTop {
		if b.BookID == "未知" {
			t.Fatalf("year top included unknown bucket: %+v", yearTop)
		}
	}
	_, _, weekTop, _, _, _ := w.wereadStatsData("week", true)
	foundUnknown := false
	for _, b := range weekTop {
		foundUnknown = foundUnknown || b.BookID == "未知"
	}
	if !foundUnknown {
		t.Fatalf("week top should keep unknown bucket: %+v", weekTop)
	}
}

// TestFOLIO_NOWPinsAppClock pins the reproducible screenshot clock override.
func TestFOLIO_NOWPinsAppClock(t *testing.T) {
	t.Setenv("FOLIO_NOW", "2026-12-25T19:20:00+08:00")
	a := &App{}
	if got := a.clockNow().Format(time.RFC3339); got != "2026-12-25T19:20:00+08:00" {
		t.Fatalf("clockNow = %q, want fixed 2026-12-25T19:20:00+08:00", got)
	}
	t.Setenv("FOLIO_NOW", "")
	if got := a.clockNow(); time.Since(got) > time.Minute {
		t.Fatalf("clockNow without FOLIO_NOW = %v, want near now", got)
	}
}

// TestWereadReviewInitialLimitMatchesDesign keeps the review grid at the
// prototype's two rows of two quote cards before Load more expands it.
func TestWereadReviewInitialLimitMatchesDesign(t *testing.T) {
	if wereadReviewInitial != 4 {
		t.Fatalf("wereadReviewInitial = %d, want 4", wereadReviewInitial)
	}
}

// TestStatusPopoverHealthyCopyAndOffscreenFallback pins the design's Synced
// heading/clock, unread tiles and the menu-bar fallback corner.
func TestStatusPopoverHealthyCopyAndOffscreenFallback(t *testing.T) {
	now := time.Date(2026, 12, 25, 19, 14, 0, 0, time.FixedZone("CST", 8*3600))
	m := deriveStatus(statusInput{
		Now: now, Locale: "zh-Hans", Online: true,
		Settings: core.Settings{APIKey: "key", LastRefresh: now.Add(-2 * time.Minute).Format(time.RFC3339)},
		Channels: 8, UnreadVideos: 18, UnreadArticles: 20, HasCounts: true,
	})
	if wantClock := now.Local().Format("15:04"); m.Title != "已同步" || m.Body != "所有订阅已是最新" || m.Clock != wantClock {
		t.Fatalf("healthy copy = %q / %q / clock %q, want clock %q", m.Title, m.Body, m.Clock, wantClock)
	}
	if len(m.Details) != 2 || m.Details[0].Value != "18" || m.Details[1].Value != "20" {
		t.Fatalf("healthy tiles = %+v, want 18/20 unread counts", m.Details)
	}
	s := &statusBar{}
	work := mygo.Rectangle{X: 0, Y: 32, Width: 1440, Height: 868}
	if s.trayOnWorkArea(mygo.Rectangle{X: 1340, Y: 0, Width: 81, Height: 24}, work) != true {
		t.Fatal("right-side menu bar item should count as on-screen")
	}
	if s.trayOnWorkArea(mygo.Rectangle{X: 0, Y: 34, Width: 284, Height: 24}, work) {
		t.Fatal("off-screen/leading edge item should trigger the corner fallback")
	}
}

// TestDetailMarkReadStaysDisabledAsWatched pins the sync rule that read state
// is monotonic: marking a video watched leaves the button disabled at Watched
// (已看) with no counter-control to mark it unread again.
func TestDetailMarkReadStaysDisabledAsWatched(t *testing.T) {
	a, w := sidebarFooterApp(t, 1)
	a.Selected = "all"
	a.Videos = []core.Video{{
		ID: "v-watched", Title: "A video to watch", ChannelID: "ch-00",
		ChannelTitle: "Channel 00", PublishedAt: "2026-12-31T00:00:00Z",
	}}
	a.SelectedVideoID = "v-watched"
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("标记为已看"); !ok {
		t.Fatalf("unread video has no mark-read button: %v", tt.Texts())
	}
	if err := tt.Click("标记为已看"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !a.Sync.IsRead("v-watched") {
		t.Fatal("clicking mark-read did not record the read state")
	}
	if _, ok := tt.Find("已看"); !ok {
		t.Fatalf("watched button label missing: %v", tt.Texts())
	}
	if _, ok := tt.Find("标未看"); ok {
		t.Fatalf("detail still offers marking unread: %v", tt.Texts())
	}
	if _, ok := tt.Find("标记为已看"); ok {
		t.Fatalf("watched button still offers mark read: %v", tt.Texts())
	}
}

// TestUnconfiguredAIPillsGuideToSettings pins that the reader's Summary and
// Translate pills never silently toggle when no provider key exists; they
// explain the setup and open the AI settings pane instead.
func TestUnconfiguredAIPillsGuideToSettings(t *testing.T) {
	a, w, _ := aiRootTestApp(t)
	a.Settings.AI.DeepSeekAPIKey = ""
	seedRSSArticle(t, a, core.RSSArticle{
		ID:          "art-unconfigured-ai",
		FeedID:      "feed-header",
		Title:       "Polish Your Product",
		Link:        "https://feeds.example.com/header",
		PublishedAt: time.Now().Add(-2 * time.Hour).Format(time.RFC3339),
		ContentHTML: "<p>" + longSummaryBody() + "</p>",
		IsFullText:  true,
		Blocks:      []core.ArticleBlock{{Type: core.BlockParagraph, Text: longSummaryBody()}},
	})
	w.selectWorkspace(WorkspaceRSS)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	w.selectRSSArticle("art-unconfigured-ai")
	tt.Frame()
	tt.Frame()
	if err := tt.Click("AI 总结"); err != nil {
		t.Fatalf("click AI summary pill: %v", err)
	}
	tt.Frame()
	if len(w.ai.manualSummaries) != 0 {
		t.Fatal("unconfigured AI summary pill still staged a manual summary")
	}
	if !w.settingsWindow.open || w.settingsWindow.pane != settingsAPI {
		t.Fatalf("unconfigured AI summary pill did not open AI settings: %+v", w.settingsWindow)
	}
	// Reset the sheet and confirm the Translate pill takes the same path
	// instead of flipping its blue on-state with no translation to show.
	w.settingsWindow = settingsWindow{}
	w.aiTranslationOn = false
	tt.Frame()
	tt.Frame()
	if err := tt.Click("翻译"); err != nil {
		t.Fatalf("click translate pill: %v", err)
	}
	tt.Frame()
	if w.aiTranslationOn {
		t.Fatal("unconfigured translate pill silently switched on")
	}
	if !w.settingsWindow.open || w.settingsWindow.pane != settingsAPI {
		t.Fatalf("unconfigured translate pill did not open AI settings: %+v", w.settingsWindow)
	}
}
