package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

const railRefreshRSSFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
<title>Rail Feed</title><link>https://example.com/</link><description>Local feed</description>
<item><title>Refresh brings this article</title><link>https://example.com/refresh-article</link><guid>https://example.com/refresh-article</guid><pubDate>Tue, 11 Feb 2026 12:00:00 GMT</pubDate><description>Article body from the local feed.</description></item>
</channel></rss>`

// The rail Refresh control, the View menu and Command-R must follow the active
// workspace: RSS starts its own fetch and shows its own spinner without
// touching the Videos refresh state or disabling Videos' control.
func TestRailRefreshDispatchesRSSAndIsolatesWorkspaceState(t *testing.T) {
	oldStart, oldDeliver := railRSSRefreshStart, railRSSRefreshDeliver
	defer func() { railRSSRefreshStart, railRSSRefreshDeliver = oldStart, oldDeliver }()
	var pending func()
	railRSSRefreshStart = func(job func()) { pending = job }
	railRSSRefreshDeliver = func(deliver func()) { deliver() }

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = io.WriteString(w, railRefreshRSSFixture)
	}))
	defer srv.Close()

	a, w := setupWorkspaceTestApp(t)
	w.menuRefresh = &mygo.MenuItem{Label: "Refresh"}
	if err := a.SubscribeRSSFeed(core.RSSFeed{ID: "feed:rail", FeedURL: srv.URL + "/feed.xml", Title: "Rail Feed"}, ""); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceRSS)

	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if !w.menuRefresh.IsEnabled() {
		t.Fatal("RSS refresh command should be enabled before a refresh starts")
	}
	if err := tt.Click("Refresh"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if pending == nil {
		t.Fatal("pressing the rail refresh on RSS did not start an RSS fetch")
	}
	if a.Busy {
		t.Fatal("RSS refresh marked Videos busy")
	}
	if !chromeControl(t, tt, "Refreshing").Disabled {
		t.Fatal("RSS refresh control should show its spinner disabled while running")
	}
	if w.menuRefresh.IsEnabled() {
		t.Fatal("RSS refresh command stayed enabled while the RSS fetch runs")
	}

	// Switching away to Videos while RSS still fetches must show Videos' own
	// idle refresh state, not RSS's spinner or disabled state.
	w.selectWorkspace(WorkspaceVideos)
	tt.Frame()
	if _, ok := tt.Access("Refresh"); !ok {
		t.Fatal("Videos refresh control should stay available while RSS refreshes")
	}
	if _, ok := tt.Access("Refreshing"); ok {
		t.Fatal("RSS spinner leaked into the Videos workspace")
	}
	if !w.menuRefresh.IsEnabled() {
		t.Fatal("Videos refresh command should be enabled while RSS fetches in the background")
	}

	w.selectWorkspace(WorkspaceRSS)
	tt.Frame()
	if _, ok := tt.Access("Refreshing"); !ok {
		t.Fatal("RSS refresh lost its spinner after switching back")
	}

	pending()
	tt.Frame()
	if _, ok := tt.Access("Refresh"); !ok {
		t.Fatal("RSS refresh control did not return to idle after the fetch finished")
	}
	if len(a.RSSArticles) == 0 {
		t.Fatal("RSS refresh did not reload the fetched articles into the library")
	}
	if !w.menuRefresh.IsEnabled() {
		t.Fatal("RSS refresh command stayed disabled after the fetch finished")
	}

	// The overflow menu's Refresh uses the same workspace dispatch as the rail.
	pending = nil
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Refresh"); err != nil {
		t.Fatal(err)
	}
	if pending == nil {
		t.Fatal("choosing the menu's Refresh on RSS did not start an RSS fetch")
	}
	if a.Busy {
		t.Fatal("menu Refresh on RSS started a Videos refresh")
	}
	pending()
	tt.Frame()
}

// Refresh availability is decided per workspace: the YouTube API key and quota
// block only Videos, offline blocks network refreshes, and a signed-out WeChat
// Notes page keeps its control to open the login panel.
func TestRefreshAvailabilityIsPerWorkspace(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	a.Settings.APIKey = ""
	a.WereadLoggedIn = true

	offlineCases := []struct {
		workspace string
		offline   bool
		loggedIn  bool
		want      bool
	}{
		{WorkspaceVideos, true, true, true},
		{WorkspaceRSS, true, true, true},
		{WorkspaceReadLater, true, true, true},
		{WorkspaceWeChatNotes, true, true, true},
		{WorkspaceVideos, false, true, true}, // API key missing blocks Videos
		{WorkspaceRSS, false, true, false},
		{WorkspaceReadLater, false, true, false},
		{WorkspaceWeChatNotes, false, true, false},
		{WorkspaceWeChatNotes, true, false, false}, // signed out opens the login panel
	}
	for _, tc := range offlineCases {
		w.offline = tc.offline
		a.WereadLoggedIn = tc.loggedIn
		got, _ := w.refreshWorkspaceDisabledReasonIn(tc.workspace, "en")
		if got != tc.want {
			t.Fatalf("%s offline=%v loggedIn=%v disabled=%v, want %v", tc.workspace, tc.offline, tc.loggedIn, got, tc.want)
		}
	}
}

// The WeChat Notes workspace refresh runs the saved-cookie sync under its own
// Syncing state, isolated from the Videos refresh state.
func TestRailRefreshOnWeChatNotesRunsWereadSync(t *testing.T) {
	oldStart, oldDeliver := wereadSyncStart, wereadSyncDeliver
	oldSync := wereadSavedCookieSync
	defer func() {
		wereadSyncStart, wereadSyncDeliver = oldStart, oldDeliver
		wereadSavedCookieSync = oldSync
	}()
	var pending func()
	wereadSyncStart = func(job func()) { pending = job }
	wereadSyncDeliver = func(deliver func()) { deliver() }
	calls := 0
	wereadSavedCookieSync = func(a *App) error {
		calls++
		return nil
	}

	a, w := setupWorkspaceTestApp(t)
	a.WereadLoggedIn = true
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if err := tt.Click("Refresh"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if pending == nil || calls != 0 {
		t.Fatalf("rail refresh on WeChat Notes: pending=%v calls=%d", pending != nil, calls)
	}
	if !a.WereadSyncing {
		t.Fatal("WeChat Notes refresh did not use its own syncing state")
	}
	if a.Busy {
		t.Fatal("WeChat Notes refresh marked Videos busy")
	}
	if _, ok := tt.Access("Syncing…"); !ok {
		t.Fatal("WeChat Notes refresh control should show its syncing spinner")
	}

	w.selectWorkspace(WorkspaceVideos)
	tt.Frame()
	if _, ok := tt.Access("Refresh"); !ok {
		t.Fatal("Videos refresh control should stay available while WeChat Notes syncs")
	}

	w.selectWorkspace(WorkspaceWeChatNotes)
	pending()
	tt.Frame()
	if calls != 1 {
		t.Fatalf("weread sync ran %d times, want 1", calls)
	}
	if a.WereadSyncing {
		t.Fatal("WeChat Notes sync state stayed running after the job finished")
	}
	if _, ok := tt.Access("Refresh"); !ok {
		t.Fatal("WeChat Notes refresh control did not return to idle")
	}
}

// Read Later refresh reloads the local list and retries only pages whose body
// has not been fetched or failed before; already stored bodies are left alone.
func TestReadLaterRefreshReloadsListAndRetriesPendingBodies(t *testing.T) {
	oldStart, oldDeliver := readLaterFetchStart, readLaterFetchDeliver
	defer func() { readLaterFetchStart, readLaterFetchDeliver = oldStart, oldDeliver }()
	var jobs []func()
	readLaterFetchStart = func(job func()) { jobs = append(jobs, job) }
	readLaterFetchDeliver = func(deliver func()) { deliver() }

	fixture, err := os.ReadFile("core/testdata/readlater/substack.html")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	requested := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requested[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	a, w := setupWorkspaceTestApp(t)
	a.rssHTTPClient = srv.Client()
	ctx := context.Background()
	makeItem := func(path, title string) core.ReadLaterItem {
		item, ok := core.NewReadLaterItem(srv.URL+path, title, core.ReadLaterSourceManual, "", 1000)
		if !ok {
			t.Fatal("read later item")
		}
		if err := a.Store.SaveReadLaterItem(ctx, item); err != nil {
			t.Fatal(err)
		}
		return item
	}
	good := makeItem("/good", "Stored page")
	failed := makeItem("/failed", "Failed page")
	missing := makeItem("/missing", "Missing page")
	if err := a.Store.SaveReadLaterExtraction(ctx, core.ReadLaterExtraction{
		ItemID: good.ID, URL: good.URL, Title: good.Title,
		SanitizedHTML: "<p>Already saved body.</p>",
		Blocks:        []core.ArticleBlock{{Type: core.BlockParagraph, Text: "Already saved body."}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveReadLaterExtraction(ctx, core.ReadLaterExtraction{
		ItemID: failed.ID, URL: failed.URL, Title: failed.Title, ErrorKind: "fetch-failed",
	}); err != nil {
		t.Fatal(err)
	}

	w.selectWorkspace(WorkspaceReadLater)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	// The local list starts empty: the reload from pressing Refresh is what
	// brings the stored pages into memory.
	if len(a.ReadLaterItems) != 0 {
		t.Fatalf("precondition: ReadLaterItems = %d, want 0 before reload", len(a.ReadLaterItems))
	}
	if err := tt.Click("Refresh"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.ReadLaterItems) != 3 {
		t.Fatalf("Read Later refresh reloaded %d pages, want 3", len(a.ReadLaterItems))
	}
	if len(jobs) != 2 {
		t.Fatalf("Read Later refresh started %d body fetches, want 2 (failed and missing)", len(jobs))
	}
	if !w.railRefresh.readLater {
		t.Fatal("Read Later refresh should hold its own running state while fetches wait")
	}
	if _, ok := tt.Access("Refreshing"); !ok {
		t.Fatal("Read Later refresh control should show a spinner while retries are in flight")
	}
	if a.Busy {
		t.Fatal("Read Later refresh marked Videos busy")
	}

	w.selectWorkspace(WorkspaceVideos)
	tt.Frame()
	if _, ok := tt.Access("Refresh"); !ok {
		t.Fatal("Videos refresh control should stay available while Read Later retries")
	}

	w.selectWorkspace(WorkspaceReadLater)
	for _, job := range jobs {
		job()
	}
	tt.Frame()
	if w.railRefresh.readLater {
		t.Fatal("Read Later refresh state stayed running after retries settled")
	}
	mu.Lock()
	goodHits, failedHits, missingHits := requested["/good"], requested["/failed"], requested["/missing"]
	mu.Unlock()
	if goodHits != 0 {
		t.Fatalf("stored page was fetched again %d times", goodHits)
	}
	if failedHits != 1 || missingHits != 1 {
		t.Fatalf("requests good=%d failed=%d missing=%d, want 0/1/1", goodHits, failedHits, missingHits)
	}
	for _, item := range []core.ReadLaterItem{failed, missing} {
		ex, err := a.ReadLaterExtraction(item.ID)
		if err != nil || ex == nil || !ex.Succeeded() {
			t.Fatalf("retried page %s extraction = %+v, %v", item.ID, ex, err)
		}
	}
	if ex, _ := a.ReadLaterExtraction(good.ID); ex == nil || ex.SanitizedHTML != "<p>Already saved body.</p>" {
		t.Fatalf("stored page extraction was overwritten: %+v", ex)
	}
	if _, ok := tt.Access("Refresh"); !ok {
		t.Fatal("Read Later refresh control did not return to idle")
	}
}

func TestRSSRefreshFailedCountCopyPluralization(t *testing.T) {
	cases := []struct {
		locale string
		failed int
		want   string
	}{
		{"en", 0, "0 feeds failed to refresh"},
		{"en", 1, "1 feed failed to refresh"},
		{"en", 2, "2 feeds failed to refresh"},
		{"zh-Hans", 0, "0 个订阅源刷新失败"},
		{"zh-Hans", 1, "1 个订阅源刷新失败"},
		{"zh-Hans", 2, "2 个订阅源刷新失败"},
	}
	for _, tc := range cases {
		if got := rssRefreshFailedCountCopy(tc.locale, tc.failed); got != tc.want {
			t.Errorf("rssRefreshFailedCountCopy(%q, %d) = %q, want %q", tc.locale, tc.failed, got, tc.want)
		}
	}
}
