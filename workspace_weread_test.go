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
	for _, want := range []string{"No books yet", "Sync", "Log in with web cookie"} {
		if !tt.HasText(want) {
			t.Fatalf("English empty state missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("Sync"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Log in with web cookie") || !tt.HasText("Web cookie") {
		t.Fatalf("pressing Sync while signed out should open the login panel; texts=%v", tt.Texts())
	}

	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"网页版 Cookie 登录", "网页版 Cookie"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese login panel missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("No books yet") {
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
	if err := tt.Click("Log in with web cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type(fakeCookie)
	tt.Frame()
	if err := tt.Click("Log in and sync"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if seen != fakeCookie {
		t.Fatalf("login seam saw %q, want %q", seen, fakeCookie)
	}
	if !a.WereadLoggedIn {
		t.Fatal("app should report logged in after saving the cookie")
	}
	if !tt.HasText("Connected") {
		t.Fatalf("account chip should show Connected; texts=%v", tt.Texts())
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
	if err := tt.Click("Log in with web cookie"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("wr_skey=FAKE-BAD")
	tt.Frame()
	if err := tt.Click("Log in and sync"); err != nil {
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
	for _, want := range []string{"Today", "3m", "1 highlights", "1 thoughts today", "Opened today", "穷查理宝典", "Old quote again"} {
		if !tt.HasText(want) {
			t.Fatalf("Today tab missing %q; texts=%v", want, tt.Texts())
		}
	}
	// Today's note appears in the traces card.
	if !tt.HasText("程序的本质是状态机") {
		t.Fatalf("Today tab should list today's note; texts=%v", tt.Texts())
	}

	// Review: selected day notes and the same-date-last-year card.
	if err := tt.Click("Review"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Notes review", "calendar", "On this day", "有亡国，有亡天下"} {
		if !tt.HasText(want) {
			t.Fatalf("Review tab missing %q; texts=%v", want, tt.Texts())
		}
	}
	a.WereadReviewDay = yesterdayDay
	tt.Frame()
	if !tt.HasText("程序的本质是状态机") {
		t.Fatalf("selecting yesterday should show its note; texts=%v", tt.Texts())
	}

	// Shelf and detail
	if err := tt.Click("Shelf"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Shelf · 2 books / 3 local notes", "穷查理宝典", "秋园", "Click a cover for details"} {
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
	if !tt.HasText("Click a cover for details") {
		t.Fatal("Back to shelf should return to the grid")
	}

	// Stats: today has 180 seconds total across 2 categories.
	if err := tt.Click("Stats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Reading stats", "Reading time", "Top 3 books & categories", "Preference:", "87.5%", "12.5%"} {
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
	if !tt.HasText("Reading time") {
		t.Fatalf("Stats week view failed to render; texts=%v", tt.Texts())
	}

	// Chinese labels follow the locale.
	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"今日", "回顾", "书架", "统计", "阅读统计"} {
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
	for _, dark := range []bool{false, true} {
		tokens := mui.NewTokens(nil, dark)
		ramp := wereadHeatmapColors(tokens)
		if ramp[0] != tokens.SurfaceAlt {
			t.Fatalf("dark=%v: level 0 = %+v, want SurfaceAlt", dark, ramp[0])
		}
		if ramp[4] != tokens.WorkspaceWeChat {
			t.Fatalf("dark=%v: level 4 = %+v, want WorkspaceWeChat", dark, ramp[4])
		}
	}
}

func TestWereadAnnualHeatmapStates(t *testing.T) {
	a := newTestApp(t, t.TempDir())
	defer a.Close()
	a.WereadBooks = []core.WereadBook{{ID: "wb-1", Title: "Test Book"}}
	a.WereadTab = "today"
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
