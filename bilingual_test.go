package main

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The remaining surfaces the language switch must reach: every pair below
// names the same control in both shipped languages, so a dropped Chinese
// answer, or a Chinese answer that copied the English, fails here.

func TestToolbarAndMenuWordsInBothLanguages(t *testing.T) {
	en, zh := toolbarCopy("en"), toolbarCopy("zh-Hans")
	pairs := [][2]string{
		{en.refresh, zh.refresh},
		{en.refreshing, zh.refreshing},
		{en.more, zh.more},
		{en.settings, zh.settings},
		{en.importOPML, zh.importOPML},
		{en.exportOPML, zh.exportOPML},
		{en.exportFavorites, zh.exportFavorites},
		{en.restoreFavorites, zh.restoreFavorites},
		{en.showSidebar, zh.showSidebar},
		{en.hideSidebar, zh.hideSidebar},
		{en.file, zh.file},
		{en.view, zh.view},
	}
	for _, pair := range pairs {
		if pair[0] == "" || pair[1] == "" {
			t.Fatalf("toolbar words must be written in both languages: %+v", pair)
		}
		if pair[0] == pair[1] {
			t.Errorf("toolbar words %q and %q must differ", pair[0], pair[1])
		}
	}
	if zh.refresh != "刷新" || zh.more != "更多" {
		t.Errorf("Chinese toolbar words = %q/%q, want 刷新/更多", zh.refresh, zh.more)
	}
	// An unshipped language reads the English interface, as before.
	if got := toolbarCopy("fr-FR"); got != en {
		t.Errorf("an unshipped language reads %q words, want the English set", got.refresh)
	}
	// The filter strip above the grid follows the same language.
	if got := unwatchedDotLabel("zh-Hans"); got != "未看" {
		t.Errorf("unwatched dot = %q in Chinese, want 未看", got)
	}
	if got := unwatchedDotLabel("en"); got != "Unwatched" {
		t.Errorf("unwatched dot = %q in English, want Unwatched", got)
	}
}

func TestWindowTitleInBothLanguages(t *testing.T) {
	w := &Window{app: &App{}}
	w.app.Selected = "all"
	if got := w.titleIn("zh-Hans"); got != "全部视频" {
		t.Errorf("All videos in Chinese = %q, want 全部视频", got)
	}
	if got := w.titleIn("en"); got != "All videos" {
		t.Errorf("All videos in English = %q, want All videos", got)
	}
	if got := w.title(); got != "All videos" {
		t.Errorf("title() = %q, want the English All videos", got)
	}
	w.app.Selected = "favorites"
	if got := w.titleIn("zh-Hans"); got != "收藏" {
		t.Errorf("Favorites in Chinese = %q, want 收藏", got)
	}
}

func TestSidebarHeadsInBothLanguages(t *testing.T) {
	if got := libraryHeader("zh-Hans"); got != "视频订阅" {
		t.Errorf("Library in Chinese = %q, want 视频订阅", got)
	}
	if got := allVideosLabel("zh-Hans"); got != "全部视频" {
		t.Errorf("All videos row in Chinese = %q, want 全部视频", got)
	}
	if got := favoritesLabel("zh-Hans"); got != "收藏视频" {
		t.Errorf("Favorites row in Chinese = %q, want 收藏视频", got)
	}
	if got := libraryHeader("en"); got != "Library" {
		t.Errorf("Library in English = %q, want Library", got)
	}
	if got := allVideosLabel("en"); got != "All Videos" {
		t.Errorf("All Videos row in English = %q, want All Videos", got)
	}
	if got := groupsHeader("zh-Hans"); got != "频道分组" {
		t.Errorf("Groups header in Chinese = %q, want 频道分组", got)
	}
	if got := groupsHeader("en"); got != "Groups" {
		t.Errorf("Groups header in English = %q, want Groups", got)
	}
}

func TestDetailWordsInBothLanguages(t *testing.T) {
	en, zh := detailCopy("en"), detailCopy("zh-Hans")
	pairs := [][2]string{
		{en.details, zh.details},
		{en.closeDetails, zh.closeDetails},
		{en.couldNotLoad, zh.couldNotLoad},
		{en.couldNotLoadBody, zh.couldNotLoadBody},
		{en.description, zh.description},
		{en.more, zh.more},
		{en.showLess, zh.showLess},
		{en.openOnYouTube, zh.openOnYouTube},
		{en.copyLink, zh.copyLink},
		{en.favorite, zh.favorite},
		{en.unfavorite, zh.unfavorite},
		{en.read, zh.read},
		{en.published, zh.published},
		{en.duration, zh.duration},
		{en.channel, zh.channel},
		{en.videoID, zh.videoID},
		{en.resizeDetails, zh.resizeDetails},
		{en.resizeSidebar, zh.resizeSidebar},
	}
	for _, pair := range pairs {
		if pair[0] == "" || pair[1] == "" || pair[0] == pair[1] {
			t.Errorf("detail words must differ across languages: %q / %q", pair[0], pair[1])
		}
	}
	if !strings.Contains(publishedLabelIn("zh-Hans", "2026-03-02T14:32:00Z"), "2026年") {
		t.Errorf("published label in Chinese = %q, want a Chinese date", publishedLabelIn("zh-Hans", "2026-03-02T14:32:00Z"))
	}
}

func TestSettingsWordsAndPanesInBothLanguages(t *testing.T) {
	en, zh := settingsCopy("en"), settingsCopy("zh-Hans")
	pairs := [][2]string{
		{en.apiKey, zh.apiKey},
		{en.refreshInterval, zh.refreshInterval},
		{en.showShorts, zh.showShorts},
		{en.gridColumns, zh.gridColumns},
		{en.language, zh.language},
		{en.backgroundHelper, zh.backgroundHelper},
		{en.installHelper, zh.installHelper},
		{en.subscriptions, zh.subscriptions},
		{en.backupFile, zh.backupFile},
		{en.exportFavorites, zh.exportFavorites},
		{en.syncFile, zh.syncFile},
		{en.forceTakeOver, zh.forceTakeOver},
		{en.eraseFavorites, zh.eraseFavorites},
		{en.notificationsDenied, zh.notificationsDenied},
		{en.openSystemSettings, zh.openSystemSettings},
		{en.appearanceThemeMode, zh.appearanceThemeMode},
		{en.appearanceSystem, zh.appearanceSystem},
		{en.appearanceLight, zh.appearanceLight},
		{en.appearanceDark, zh.appearanceDark},
		{en.appearancePalette, zh.appearancePalette},
		{en.appearanceStyle, zh.appearanceStyle},
		{en.appearanceReadingTheme, zh.appearanceReadingTheme},
		{en.appearanceRail, zh.appearanceRail},
		{en.appearanceRailFollow, zh.appearanceRailFollow},
		{en.appearanceMotion, zh.appearanceMotion},
		{en.appearanceReduceMotion, zh.appearanceReduceMotion},
		{en.appearanceReset, zh.appearanceReset},
		{en.aboutTagline, zh.aboutTagline},
		{en.aboutRuntime, zh.aboutRuntime},
		{en.aboutPlatform, zh.aboutPlatform},
		{en.aboutLibrary, zh.aboutLibrary},
	}
	for _, pair := range pairs {
		if pair[0] == "" || pair[1] == "" || pair[0] == pair[1] {
			t.Errorf("settings words must differ across languages: %q / %q", pair[0], pair[1])
		}
	}
	if zh.apiKey != "API 密钥" || zh.language != "界面语言" {
		t.Errorf("Chinese settings words = %q/%q, want API 密钥/界面语言", zh.apiKey, zh.language)
	}
	// Pane titles follow the language; the stored pane names do not change.
	if got := settingsAppearance.titleIn("zh-Hans"); got != "外观" {
		t.Errorf("Appearance pane in Chinese = %q, want 外观", got)
	}
	if got := settingsAbout.titleIn("zh-Hans"); got != "关于与诊断" {
		t.Errorf("About pane in Chinese = %q, want 关于与诊断", got)
	}
	if got := settingsBackups.titleIn("zh-Hans"); got != "备份与同步" {
		t.Errorf("Backups pane in Chinese = %q, want 备份与同步", got)
	}
	if got := settingsNotifications.titleIn("zh-Hans"); got != "通知" {
		t.Errorf("Notifications pane in Chinese = %q, want 通知", got)
	}
	if got := settingsBackups.name(); got != "Backups" {
		t.Errorf("stored pane name = %q, want Backups unchanged", got)
	}
	// Refresh intervals read in the shown language and parse back from it.
	if got := refreshChoiceLabelIn("zh-Hans", 0); got != "手动" {
		t.Errorf("Manual in Chinese = %q, want 手动", got)
	}
	if got := refreshChoiceLabelIn("zh-Hans", 15); got != "每 15 分钟" {
		t.Errorf("15 min in Chinese = %q, want 每 15 分钟", got)
	}
	if got := refreshChoiceMinutesIn("zh-Hans", "15 分钟"); got != 15 {
		t.Errorf("15 分钟 parses to %d minutes, want 15", got)
	}
	if got := refreshChoiceMinutesIn("zh-Hans", "手动"); got != 0 {
		t.Errorf("手动 parses to %d minutes, want 0", got)
	}
}

func TestStatusCopyInChinese(t *testing.T) {
	now := time.Date(2026, 3, 2, 14, 32, 0, 0, time.Local)
	in := statusInput{
		Now: now, Online: true, Locale: "zh-Hans", Channels: 42,
		Settings: core.Settings{
			APIKey: "key", RefreshMinutes: 60,
			LastRefresh: now.Add(-2 * time.Minute).Format(time.RFC3339),
		},
	}
	m := deriveStatus(in)
	if m.Title != "已同步" {
		t.Errorf("up-to-date title in Chinese = %q, want 已同步", m.Title)
	}
	if m.Body != "所有订阅已是最新" {
		t.Errorf("up-to-date body in Chinese = %q, want 所有订阅已是最新", m.Body)
	}
	if m.Clock != "14:32" {
		t.Errorf("up-to-date clock = %q, want 14:32", m.Clock)
	}
	found := map[string]string{}
	for _, d := range m.Details {
		found[d.Label] = d.Value
	}
	if _, ok := found["频道"]; !ok {
		t.Errorf("details in Chinese = %+v, want a 频道 row", m.Details)
	}
	if _, ok := found["下次刷新"]; !ok {
		t.Errorf("details in Chinese = %+v, want a 下次刷新 row", m.Details)
	}
	if got := statusActionLabelIn("zh-Hans", statusRefreshNow, statusUpToDate); got != "立即刷新" {
		t.Errorf("Refresh now in Chinese = %q, want 立即刷新", got)
	}
	if got := statusActionLabelIn("zh-Hans", statusOpenSettings, statusFailed); got != "打开设置…" {
		t.Errorf("Open Settings in Chinese = %q, want 打开设置…", got)
	}
	if got := statusItemTitleIn("zh-Hans", statusFailed); got != "刷新失败" {
		t.Errorf("menu bar title in Chinese = %q, want 刷新失败", got)
	}
	if got := relativeTimeIn("zh-Hans", now, now.Add(-time.Hour)); got != "1 小时前" {
		t.Errorf("1 hr ago in Chinese = %q, want 1 小时前", got)
	}
	if got := remainingTimeIn("zh-Hans", now, now.Add(5*time.Minute)); got != "5 分钟" {
		t.Errorf("5 min left in Chinese = %q, want 5 分钟", got)
	}
	title, _, _ := pausedAlertIn("zh-Hans", now)
	if title != "刷新已暂停" {
		t.Errorf("paused alert in Chinese = %q, want 刷新已暂停", title)
	}
	// The setup state reads Chinese too, and English is unchanged.
	setup := in
	setup.Settings.APIKey = ""
	if got := deriveStatus(setup).Title; got != "设置 folio" {
		t.Errorf("setup title in Chinese = %q, want 设置 folio", got)
	}
	setup.Locale = "en"
	if got := deriveStatus(setup).Title; got != "Set up folio" {
		t.Errorf("setup title in English = %q, want Set up folio", got)
	}
}

// TestStatusPopoverScreenshotsChinese renders the Chinese status popover
// under MYGO_STATUS_SCREENSHOTS, the same gate as the English review shots,
// so the Chinese states can be eyeballed like the English ones.
func TestStatusPopoverScreenshotsChinese(t *testing.T) {
	dir := os.Getenv("MYGO_STATUS_SCREENSHOTS")
	if dir == "" {
		t.Skip("MYGO_STATUS_SCREENSHOTS is unset")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 1, 14, 32, 0, 0, time.Local)
	base := statusInput{
		Now: now, Online: true, Locale: "zh-Hans", Channels: 42,
		Settings: core.Settings{APIKey: "key", RefreshMinutes: 60, LastRefresh: now.Add(-2 * time.Minute).Format(time.RFC3339)},
	}
	offline := base
	offline.Online = false
	failed := base
	failed.Settings.RecentFailures = []core.RefreshFailure{{
		At:      now.Add(-4 * time.Minute).Format(time.RFC3339),
		Message: "dial tcp: no route to host",
	}}
	for name, in := range map[string]statusInput{"up-to-date": base, "offline": offline, "failed": failed} {
		m := deriveStatus(in)
		tt := ui.NewTester(statusPanelView(m, statusActions{}, statusPopoverWidth/2),
			int(statusPopoverWidth), int(statusPopoverMaxHeight+statusArrowStrip)+200)
		tt.SetScale(2)
		tt.Frame()
		tt.Advance(mui.MotionInteraction + 20*time.Millisecond)
		tt.Frame()
		rect := panelBounds(t, tt)
		shot := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		draw.Draw(shot, shot.Bounds(), image.NewUniform(statusShotBackdrop), image.Point{}, draw.Src)
		draw.Draw(shot, shot.Bounds(), tt.Image(), rect.Min, draw.Over)
		var buf bytes.Buffer
		if err := png.Encode(&buf, shot); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "status-zh-"+name+"-light.png")
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", path)
	}
}

func TestSharedStateCopyInChinese(t *testing.T) {
	if got := mui.CopyForEmptyIn("zh-Hans", mui.EmptyNoVideos).Title; got != "这里还没有内容" {
		t.Errorf("empty title in Chinese = %q, want 这里还没有内容", got)
	}
	if got := mui.CopyForEmptyIn("en", mui.EmptyNoVideos).Title; got != "Nothing here yet" {
		t.Errorf("empty title in English = %q, want Nothing here yet", got)
	}
	if got := mui.LoadingCancelLabelIn("zh-Hans"); got != "取消" {
		t.Errorf("loading cancel in Chinese = %q, want 取消", got)
	}
	if got := mui.OfflineTooltipIn("zh-Hans"); got != "当前离线" {
		t.Errorf("offline tooltip in Chinese = %q, want 当前离线", got)
	}
	title, sentence, _ := mui.EmptySidebarCopyIn("zh-Hans")
	if title != "暂无频道" || sentence == "" {
		t.Errorf("sidebar empty in Chinese = %q / %q", title, sentence)
	}
	if got := core.RelativeDateIn("zh-Hans", time.Now().Add(-72*time.Hour).Format(time.RFC3339), time.Now()); got != "3天前" {
		t.Errorf("relative date in Chinese = %q, want 3天前", got)
	}
}
