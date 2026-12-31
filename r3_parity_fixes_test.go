package main

import (
	"testing"
	"time"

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
