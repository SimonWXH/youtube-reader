package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The WeRead workspace opens on an empty shelf until a web cookie signs in.
// The login control, sync button and empty state follow the interface
// language, and pressing sync before signing in opens the login panel instead
// of fetching.
func TestWereadEmptyStateAndLoginCopyAreBilingual(t *testing.T) {
	_, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceWeChatNotes)

	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	for _, want := range []string{"Nothing here yet", "Add content…"} {
		if !tt.HasText(want) {
			t.Fatalf("English empty state missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("Add content…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Connect WeRead") || !tt.HasText("Save Cookie") {
		t.Fatalf("pressing Sync while signed out should open the login panel; texts=%v", tt.Texts())
	}

	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"微信读书登录与配对", "保存 Cookie"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese login panel missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("Nothing here yet") {
		t.Fatal("Chinese interface still shows the English empty state")
	}
}

// Signing in pastes a web cookie into the panel; the fake sync seam records
// the pasted value, saves it and reloads the local library, after which the
// page shows the synced book as connected without a network call.
func TestWereadCookieLoginPanelSavesAndShowsSyncedBooks(t *testing.T) {
	oldStart, oldDeliver := wereadSyncStart, wereadSyncDeliver
	wereadSyncStart = func(job func()) { job() }
	wereadSyncDeliver = func(fn func()) { fn() }
	defer func() { wereadSyncStart, wereadSyncDeliver = oldStart, oldDeliver }()

	oldLogin := wereadCookieLoginSync
	defer func() { wereadCookieLoginSync = oldLogin }()
	const fakeCookie = "wr_skey=FAKE-LOGIN-TEST; wr_vid=7"
	var seen string
	wereadCookieLoginSync = func(a *App, raw string) error {
		seen = raw
		ctx := context.Background()
		if err := a.Store.SetWereadCookie(ctx, raw); err != nil {
			return err
		}
		if err := a.Store.SaveWereadBooks(ctx, []core.WereadBook{{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典", Author: "彼得·考夫曼", ReadingProgress: 34, UpdatedAt: 100}}); err != nil {
			return err
		}
		return a.ReloadWeread()
	}

	a, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	if err := tt.Click("Add content…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type(fakeCookie)
	tt.Frame()
	if err := tt.Click("Save Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if seen != fakeCookie {
		t.Fatalf("login seam saw %q, want %q", seen, fakeCookie)
	}
	if !a.WereadLoggedIn {
		t.Fatal("app should report logged in after saving the cookie")
	}
	if !tt.HasText("Synced") {
		t.Fatalf("status card should show Synced; texts=%v", tt.Texts())
	}
	if !tt.HasText("穷查理宝典") {
		t.Fatalf("today view should show the synced book; texts=%v", tt.Texts())
	}
	if tt.HasText("Log in with web cookie") {
		t.Fatal("login panel should close after a successful sign-in")
	}
}

// A rejected cookie keeps the panel open and shows the error in the same
// language, without leaving a saved sign-in behind.
func TestWereadLoginErrorStaysInPanel(t *testing.T) {
	oldStart, oldDeliver := wereadSyncStart, wereadSyncDeliver
	wereadSyncStart = func(job func()) { job() }
	wereadSyncDeliver = func(fn func()) { fn() }
	defer func() { wereadSyncStart, wereadSyncDeliver = oldStart, oldDeliver }()

	oldLogin := wereadCookieLoginSync
	defer func() { wereadCookieLoginSync = oldLogin }()
	wereadCookieLoginSync = func(a *App, raw string) error {
		return errors.New("cookie is invalid or expired")
	}

	a, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	if err := tt.Click("Add content…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("wr_skey=FAKE-BAD")
	tt.Frame()
	if err := tt.Click("Save Cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("cookie is invalid or expired") {
		t.Fatalf("login panel should show the error; texts=%v", tt.Texts())
	}
	if a.WereadLoggedIn {
		t.Fatal("failed login must not mark the app logged in")
	}
}

// The four tabs read only local data: Today summarizes today's minutes and
// notes, Review filters the calendar and shows notes from a year ago, Shelf
// opens book detail, and Stats totals reading time plus top books/categories.
func TestWereadFourTabsReadLocalLibrary(t *testing.T) {
	oldStart, oldDeliver := wereadSyncStart, wereadSyncDeliver
	wereadSyncStart = func(job func()) { job() }
	wereadSyncDeliver = func(fn func()) { fn() }
	defer func() { wereadSyncStart, wereadSyncDeliver = oldStart, oldDeliver }()
	oldPopular := wereadPopularLoad
	defer func() { wereadPopularLoad = oldPopular }()
	wereadPopularLoad = func(a *App, bookID string) error {
		a.WereadPopularHighlights = []core.WereadPopularHighlight{
			{ID: "pop:" + bookID + ":1", BookID: bookID, MarkText: "很多人划过的句子", TotalCount: 42, ChapterTitle: "第一章"},
		}
		return nil
	}

	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	now := time.Now()
	today := now.Year()*10000 + int(now.Month())*100 + now.Day()
	yesterday := now.AddDate(0, 0, -1)
	yesterdayDay := yesterday.Year()*10000 + int(yesterday.Month())*100 + yesterday.Day()
	oldTime := time.Date(now.Year()-1, now.Month(), now.Day(), 9, 0, 0, 0, now.Location())

	books := []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典", Author: "彼得·考夫曼", Category: "个人成长", ReadingProgress: 34, ReadingTime: 22440, TotalReadDay: 18, NoteCount: 1, ReviewCount: 1, Sort: 200, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b2"), BookID: "b2", Title: "秋园", Author: "杨本芬", Category: "文学", ReadingProgress: 100, Finished: true, ReadingTime: 3600, NoteCount: 2, Sort: 100, UpdatedAt: 100},
	}
	if err := a.Store.SaveWereadBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	notes := []core.WereadNote{
		{ID: core.NewWereadHighlightID("h1"), BookID: "b1", Kind: core.WereadHighlight, Content: "程序的本质是状态机", ChapterName: "第一章", CreateTime: now.UnixMilli(), UpdatedAt: 1},
		{ID: core.NewWereadReviewID("r1"), BookID: "b1", Kind: core.WereadThought, Content: "这一章讲缓存", Abstract: "原文", CreateTime: now.UnixMilli(), UpdatedAt: 1},
		{ID: core.NewWereadHighlightID("h2"), BookID: "b2", Kind: core.WereadHighlight, Content: "有亡国，有亡天下", ChapterName: "第一章", CreateTime: oldTime.UnixMilli(), UpdatedAt: 1},
	}
	if err := a.Store.SaveWereadNotes(ctx, notes); err != nil {
		t.Fatal(err)
	}
	days := []core.WereadReadingDay{
		{BookID: "b1", Day: today, Seconds: 120},
		{BookID: "b2", Day: today, Seconds: 60},
		{BookID: "b1", Day: yesterdayDay, Seconds: 300},
	}
	if err := a.Store.SaveWereadReadingDays(ctx, days); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()

	// Today
	for _, want := range []string{"Today", "Quote Reunion", "Continue Reading", "Open Shelf", "穷查理宝典", "秋园"} {
		if !tt.HasText(want) {
			t.Fatalf("Today tab missing %q; texts=%v", want, tt.Texts())
		}
	}
	// Quote Reunion shows the highlight text.
	if !tt.HasText("程序的本质是状态机") {
		t.Fatalf("Today tab should show the highlight quote; texts=%v", tt.Texts())
	}

	// Review: 2-column highlights/thoughts grid
	if err := tt.Click("Review"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Highlights Review", "3 cached local notes", "有亡国，有亡天下", "程序的本质是状态机"} {
		if !tt.HasText(want) {
			t.Fatalf("Review tab missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Shelf and detail
	if err := tt.Click("Shelf"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"2", "books", "3", "notes", "穷查理宝典", "秋园"} {
		if !tt.HasText(want) {
			t.Fatalf("Shelf tab missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("穷查理宝典"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Shelf / 穷查理宝典", "34% progress", "Highlights", "Thoughts", "Popular", "Reviews", "程序的本质是状态机"} {
		if !tt.HasText(want) {
			t.Fatalf("book detail missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("Popular"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("很多人划过的句子") || !tt.HasText("42 readers highlighted") {
		t.Fatalf("popular highlights did not appear; texts=%v", tt.Texts())
	}
	if err := tt.Click("Back to shelf"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("books") || !tt.HasText("穷查理宝典") {
		t.Fatal("Back to shelf should return to the grid")
	}

	// Stats: today has 180 seconds total across 2 categories.
	if err := tt.Click("Stats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Total Reading Time", "Daily Duration", "Top Books", "Categories & Authors", "87.5%", "12.5%", "Export"} {
		if !tt.HasText(want) {
			t.Fatalf("Stats tab missing %q; texts=%v", want, tt.Texts())
		}
	}
	if !tt.HasText("Week") || !tt.HasText("Month") || !tt.HasText("Year") || !tt.HasText("All") {
		t.Fatalf("Stats range tabs missing; texts=%v", tt.Texts())
	}
	if err := tt.Click("Week"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Total Reading Time") {
		t.Fatalf("Stats week view failed to render; texts=%v", tt.Texts())
	}

	// Chinese labels follow the locale.
	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"今日", "回顾", "书架", "统计", "累计阅读时长", "导出图片"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese Stats/nav missing %q; texts=%v", want, tt.Texts())
		}
	}
}

func TestWereadHeatmapLevelsAndColors(t *testing.T) {
	cases := []struct {
		sec  int64
		want int
	}{
		{0, 0},
		{-10, 0},
		{1, 1},
		{900, 1},
		{901, 2},
		{1800, 2},
		{1801, 3},
		{3600, 3},
		{3601, 4},
	}
	for _, tc := range cases {
		if got := wereadHeatmapLevel(tc.sec); got != tc.want {
			t.Fatalf("wereadHeatmapLevel(%d) = %d, want %d", tc.sec, got, tc.want)
		}
	}
	// Intent (folio-macos-clean.html .hm-cell / .wr-pulse-cell): the light steps
	// are the prototype's ink and accent blends; the dark board's captured cells
	// stay at the muted dark teal of its own ramp.
	light := mui.NewTokens(nil, false)
	if got, want := wereadHeatmapColors(light), [5]ui.Color{
		mui.MixOklch(light.Text, light.SurfaceAlt, 0.06),
		mui.MixOklch(light.Accent, light.SurfaceAlt, 0.24),
		mui.MixOklch(light.Accent, light.SurfaceAlt, 0.46),
		mui.MixOklch(light.Accent, light.SurfaceAlt, 0.70),
		mui.MixOklch(light.Accent, light.Text, 0.94),
	}; got != want {
		t.Fatalf("light ramp = %+v, want prototype blends %+v", got, want)
	}
	dark := mui.NewTokens(nil, true)
	if got, want := wereadHeatmapColors(dark), [5]ui.Color{
		ui.Hex("#2a2c2d"), ui.Hex("#363838"), ui.Hex("#424d4e"), ui.Hex("#586c6f"), ui.Hex("#708d94"),
	}; got != want {
		t.Fatalf("dark ramp = %+v, want muted board ramp %+v", got, want)
	}
}

func TestWereadAnnualHeatmapStates(t *testing.T) {
	a := newTestApp(t, t.TempDir())
	defer a.Close()
	a.WereadBooks = []core.WereadBook{{ID: "wb-1", Title: "Test Book"}}
	a.WereadTab = "stats"
	a.WereadStatsRange = "year"
	w := &Window{app: a, selectedIndex: new(int)}

	// Empty state (zh-Hans)
	tt := ui.NewTester(func(c *ui.Context) {
		tokens := mui.NewTokens(c.Theme(), false)
		w.wechatNotesMainArea(c, tokens, 900)
	}, 900, 700)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("全年阅读热力图") {
		t.Fatalf("missing zh heatmap title: %v", tt.Texts())
	}
	if !tt.HasText("近一年暂无阅读记录，同步后会在这里按日点亮。") {
		t.Fatalf("missing zh empty hint: %v", tt.Texts())
	}

	// Loading state (en)
	a.WereadSyncing = true
	tt.SetLocale("en")
	tt.Frame()
	if !tt.HasText("Annual Reading Activity") {
		t.Fatalf("missing en heatmap title: %v", tt.Texts())
	}
	if !tt.HasText("Syncing annual reading data…") {
		t.Fatalf("missing en loading hint: %v", tt.Texts())
	}

	// Populated state
	a.WereadSyncing = false
	a.WereadReadDays = []core.WereadReadingDay{
		{BookID: "wb-1", Day: wereadDayFromTime(time.Now()), Seconds: 1800},
	}
	tt.Frame()
	if !tt.HasText("1 active days · 0.5 h") {
		t.Fatalf("unexpected populated summary: %v", tt.Texts())
	}
}

// Intent (YOR-237 R3, folio-macos-clean.html .hm-grid): annual heatmap fills
// the card's available width evenly across 53 columns with 3pt gaps and no
// 18pt cap, and keeps a 660pt minimum width for horizontal scrolling.
func TestWereadAnnualHeatmapLayout(t *testing.T) {
	cell, gap, gridW, _ := wereadAnnualHeatmapLayout(956)
	if gap != 3 {
		t.Fatalf("gap = %v, want 3 (matching macOS prototype)", gap)
	}
	if gridW < 955 || gridW > 957 {
		t.Fatalf("956px container: gridW = %v, want ~956", gridW)
	}
	if cell <= 14 || cell >= 16 {
		t.Fatalf("956px container: cell = %v, want in (14, 16)", cell)
	}

	wideCell, _, wideW, wideH := wereadAnnualHeatmapLayout(1200)
	if wideW < 1199 || wideW > 1201 {
		t.Fatalf("1200px container: gridW = %v, want ~1200 (no 18pt cap)", wideW)
	}
	if wideCell <= 18 {
		t.Fatalf("1200px container: cell = %v, want > 18 (no cap)", wideCell)
	}
	if wantH := float32(7)*wideCell + 6*3; wideH < wantH-0.1 || wideH > wantH+0.1 {
		t.Fatalf("1200px container: gridH = %v, want %v", wideH, wantH)
	}

	narrowCell, _, narrowW, _ := wereadAnnualHeatmapLayout(400)
	if narrowW < 659 || narrowW > 661 {
		t.Fatalf("400px container: gridW = %v, want min 660", narrowW)
	}
	if narrowCell <= 9 || narrowCell >= 10 {
		t.Fatalf("400px container: cell = %v, want ~9.5", narrowCell)
	}
}

// Intent (YOR-237 R2): normalize WeRead Unix timestamps stored in seconds or
// milliseconds, and return zero time for missing/zero values.
func TestWereadTimestampTime(t *testing.T) {
	if got := core.WereadTimestampTime(0); !got.IsZero() {
		t.Fatalf("ts=0: got %v, want zero", got)
	}
	if got := core.WereadTimestampTime(-10); !got.IsZero() {
		t.Fatalf("ts=-10: got %v, want zero", got)
	}
	sec := int64(1700000000)
	ms := sec * 1000
	gotSec := core.WereadTimestampTime(sec)
	gotMS := core.WereadTimestampTime(ms)
	if !gotSec.Equal(gotMS) {
		t.Fatalf("seconds (%v) != millis (%v)", gotSec, gotMS)
	}
	if gotSec.Year() != 2023 {
		t.Fatalf("ts=%d: year = %d, want 2023", sec, gotSec.Year())
	}
}

// Intent (folio-macos-clean.html WeRead sidebar): the signed-in status card
// omits the extra Sync / Sign out button row and shows Connected beside the
// Sign in / LAN Pair entry.
func TestWereadSidebarSignOutClearsLogin(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	if err := a.Store.SetWereadCookie(ctx, wereadPairTestCookie); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveWereadBooks(ctx, []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典", UpdatedAt: 100},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if !tt.HasText("Synced") {
		t.Fatalf("signed-in footer missing Synced; texts=%v", tt.Texts())
	}
	if tt.HasText("Sign out") {
		t.Fatalf("status card should omit extra Sign out row per prototype; texts=%v", tt.Texts())
	}
}

// Intent (folio-macos-clean.html WeRead sidebar): both heatmaps draw in the
// same frame and must share one entrance animation, so the Pulse grid settles
// at full cell size instead of being pinned at its first-frame scale.
func TestWereadSidebarPulseAnimationSettles(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	if err := a.Store.SaveWereadBooks(ctx, []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典", UpdatedAt: 100},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	st := w.workspaceStates[WorkspaceWeChatNotes]
	if st.AnimKey != "hm:annual:today:month" {
		t.Fatalf("animation key = %q, want the shared annual/Pulse heatmap key", st.AnimKey)
	}
	start := st.AnimStart
	tt.Frame()
	if !w.workspaceStates[WorkspaceWeChatNotes].AnimStart.Equal(start) {
		t.Fatal("a second frame restarted the heatmap animation; both heatmaps must share one start time")
	}
}

// Intent (folio-macos-clean.html WeRead sidebar): WeRead uses the shared
// collapsible main sidebar instead of the old 124 pt embedded nav, with its
// title, Pulse 3-month heatmap card, four SidebarRow tabs, and status footer
// holding Sign in / LAN Pair, Sync, and Sign out.
func TestWereadUsesMainSidebarAndPulseNavigatesToStats(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	today := wereadDayFromTime(time.Now())
	if err := a.Store.SaveWereadBooks(ctx, []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典", UpdatedAt: 100},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveWereadNotes(ctx, []core.WereadNote{
		{ID: core.NewWereadHighlightID("h1"), BookID: "b1", Kind: core.WereadHighlight, Content: "note", CreateTime: time.Now().UnixMilli(), UpdatedAt: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveWereadReadingDays(ctx, []core.WereadReadingDay{
		{BookID: "b1", Day: today, Seconds: 3600},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}

	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	// English sidebar assertions.
	for _, want := range []string{"WeRead", "Pulse", "LAST 3 MO", "1.0", "1 active days", "Today", "Review", "Shelf", "Stats", "Local library ready", "1 book", "1 note", "Synced", "Sign in / LAN Pair"} {
		if !tt.HasText(want) {
			t.Fatalf("English WeRead sidebar missing %q; texts=%v", want, tt.Texts())
		}
	}
	if _, ok := tt.Access("WeRead account"); ok {
		t.Fatal("old embedded 124pt weread-nav account button must not be rendered")
	}

	// The title, Pulse card, and status footer sit in the main sidebar column
	// beside the rail, at the sidebar's resizable width rather than 124 pt.
	title, ok := tt.AccessByRole(ui.RoleHeading, "WeRead")
	if !ok {
		t.Fatalf("WeRead sidebar title missing; texts=%v", tt.Texts())
	}
	if title.Bounds.X < railWidth {
		t.Fatalf("WeRead sidebar title at x=%v sits inside the %v pt rail instead of the main sidebar", title.Bounds.X, railWidth)
	}
	pulse, ok := tt.Access("Pulse")
	if !ok {
		t.Fatalf("Pulse heatmap card missing; texts=%v", tt.Texts())
	}
	wantPulseX := railWidth + mui.Space(2) + 2
	wantPulseW := w.sidebarWidth - 2*mui.Space(2) - 4
	if abs(pulse.Bounds.X-wantPulseX) > 1 || abs(pulse.Bounds.W-wantPulseW) > 1 {
		t.Fatalf("Pulse card at x=%v width=%v, want x=%v width=%v inside the main sidebar", pulse.Bounds.X, pulse.Bounds.W, wantPulseX, wantPulseW)
	}
	footer, ok := tt.AccessByRole(ui.RoleGroup, "Sidebar status")
	if !ok {
		t.Fatalf("main sidebar status footer missing in WeRead; texts=%v", tt.Texts())
	}
	if footer.Bounds.W < minSidebarWidth {
		t.Fatalf("WeRead sidebar width = %v, want >= %v (main sidebar, not 124pt wereadNav)", footer.Bounds.W, minSidebarWidth)
	}

	// Clicking the Pulse card jumps to Stats with the year range selected.
	if err := tt.Click("Pulse"); err != nil {
		t.Fatalf("click Pulse card: %v", err)
	}
	tt.Frame()
	if a.WereadTab != "stats" || a.WereadStatsRange != "year" {
		t.Fatalf("Pulse click = (tab=%q, range=%q), want (stats, year)", a.WereadTab, a.WereadStatsRange)
	}

	// Chinese locale check.
	tt.SetLocale("zh-Hans")
	tt.Frame()
	for _, want := range []string{"微信读书", "阅读脉冲", "近 3 个月", "1 天有阅读", "今日", "回顾", "书架", "统计", "本地库就绪", "1 本", "1 条笔记", "登录 / 局域网配对"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese WeRead sidebar missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Collapsing the main sidebar hides it in WeRead as well.
	w.setSidebarHidden(true)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Sidebar status"); ok {
		t.Fatal("hiding the main sidebar should hide the WeRead sidebar too")
	}
	if _, ok := tt.Access("Pulse"); ok {
		t.Fatal("hiding the main sidebar should hide the WeRead Pulse card too")
	}
}
