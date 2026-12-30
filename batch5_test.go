package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

func TestExtractWereadCookieHeader(t *testing.T) {
	// Missing wr_skey or wr_vid must not trigger login capture.
	if got, ok := extractWereadCookieHeader([]mygo.Cookie{
		{Name: "wr_vid", Value: "12345", HTTPOnly: true},
		{Name: "wr_rt", Value: "rt1", HTTPOnly: true},
	}); ok || got != "" {
		t.Fatalf("missing wr_skey returned (%q, %v), want empty/false", got, ok)
	}
	if got, ok := extractWereadCookieHeader([]mygo.Cookie{
		{Name: "wr_skey", Value: "sk1", HTTPOnly: true},
	}); ok || got != "" {
		t.Fatalf("missing wr_vid returned (%q, %v), want empty/false", got, ok)
	}

	// Complete set keeps HTTPOnly entries, deduplicates keeping latest value,
	// and drops malformed names or values containing header delimiters.
	got, ok := extractWereadCookieHeader([]mygo.Cookie{
		{Name: "wr_vid", Value: "100", HTTPOnly: true},
		{Name: "wr_skey", Value: "old-skey", HTTPOnly: true},
		{Name: "wr_rt", Value: "refresh-tok", HTTPOnly: true},
		{Name: "bad\r\nname", Value: "x"},
		{Name: "bad_val", Value: "a;b"},
		{Name: "empty_val", Value: "   "},
		{Name: "wr_skey", Value: "new-skey", HTTPOnly: true},
	})
	if !ok {
		t.Fatal("complete cookies reported incomplete")
	}
	want := "wr_vid=100; wr_skey=new-skey; wr_rt=refresh-tok"
	if got != want {
		t.Fatalf("header = %q, want %q", got, want)
	}
}

func TestWereadLoginModalTabsAndSubmitGuards(t *testing.T) {
	oldStart, oldDeliver := wereadSyncStart, wereadSyncDeliver
	wereadSyncStart = func(job func()) { job() }
	wereadSyncDeliver = func(fn func()) { fn() }
	defer func() { wereadSyncStart, wereadSyncDeliver = oldStart, oldDeliver }()

	oldAvail := wereadWebViewAvailable
	wereadWebViewAvailable = func(*Window) bool { return false }
	defer func() { wereadWebViewAvailable = oldAvail }()

	oldLogin := wereadCookieLoginSync
	defer func() { wereadCookieLoginSync = oldLogin }()

	var attempts int
	wereadCookieLoginSync = func(a *App, raw string) error {
		attempts++
		if strings.Contains(raw, "BAD") {
			return errors.New("cookie rejected")
		}
		return a.Store.SetWereadCookie(context.Background(), raw)
	}

	a, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	w.openWereadLogin()
	tt.Frame()
	if w.resolvedWereadLoginTab() != wereadLoginTabManual {
		t.Fatalf("without webview, tab = %q, want %q", w.resolvedWereadLoginTab(), wereadLoginTabManual)
	}
	for _, want := range []string{"QR Scan", "Manual", "Save Cookie"} {
		if !tt.HasText(want) {
			t.Fatalf("modal missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Switching to QR tab when webview is unavailable shows clear guidance.
	if err := tt.Click("QR Scan"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.resolvedWereadLoginTab() != wereadLoginTabQR {
		t.Fatalf("tab = %q, want qr", w.resolvedWereadLoginTab())
	}
	if !tt.HasText("Refresh") || !tt.HasText("Open in window") {
		t.Fatalf("QR tab missing fallback controls; texts=%v", tt.Texts())
	}

	// Chinese copy follows locale.
	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"扫码登录", "手动 Cookie", "刷新页面", "独立窗口打开"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese QR tab missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Failed QR cookie is recorded so repeated checks do not loop forever.
	const bad = "wr_skey=BAD; wr_vid=9"
	w.submitWereadQRCookie(bad)
	if w.wereadQRLastFailedCookie != bad || w.wereadQRStatus != "error" || !w.wereadLoginOpen {
		t.Fatalf("after failed QR cookie: lastFailed=%q status=%q open=%v", w.wereadQRLastFailedCookie, w.wereadQRStatus, w.wereadLoginOpen)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}

	// Valid QR cookie saves and closes the modal.
	const good = "wr_skey=GOOD; wr_vid=9; wr_rt=RT"
	w.submitWereadQRCookie(good)
	if w.wereadLoginOpen {
		t.Fatal("modal should close after valid QR cookie")
	}
	if got := a.Store.GetWereadCookie(context.Background()); got != good {
		t.Fatalf("saved cookie = %q, want %q", got, good)
	}
}

func TestUpdateReadLaterHeaderVisibilityAndPeek(t *testing.T) {
	// Near top stays visible.
	hidden, last := updateReadLaterHeaderVisibility(10, 0, false)
	if hidden || last != 10 {
		t.Fatalf("top band: got (%v, %v), want (false, 10)", hidden, last)
	}
	// Small downward move does not hide yet.
	hidden, last = updateReadLaterHeaderVisibility(24, 10, false)
	if hidden || last != 10 {
		t.Fatalf("small down scroll: got (%v, %v), want (false, 10)", hidden, last)
	}
	// Downward past delta (>16) and past minY (>40) hides header.
	hidden, last = updateReadLaterHeaderVisibility(56, 10, false)
	if !hidden || last != 56 {
		t.Fatalf("down scroll past threshold: got (%v, %v), want (true, 56)", hidden, last)
	}
	// Small upward move keeps header hidden.
	hidden, last = updateReadLaterHeaderVisibility(50, 56, true)
	if !hidden || last != 56 {
		t.Fatalf("small up scroll: got (%v, %v), want (true, 56)", hidden, last)
	}
	// Upward past threshold (>10) restores header.
	hidden, last = updateReadLaterHeaderVisibility(42, 56, true)
	if hidden || last != 42 {
		t.Fatalf("up scroll past threshold: got (%v, %v), want (false, 42)", hidden, last)
	}
	// Returning within top reset zone (<=12) restores header even from hidden.
	hidden, last = updateReadLaterHeaderVisibility(8, 200, true)
	if hidden || last != 8 {
		t.Fatalf("return to top: got (%v, %v), want (false, 8)", hidden, last)
	}

	// Hover peek band: enter <=14 pt shows, stay <=44 pt keeps, leave >44 hides.
	if !updateReadLaterHeaderPeek(true, false, true, 12) {
		t.Fatal("pointer in 14 pt top band should reveal header")
	}
	if updateReadLaterHeaderPeek(true, false, true, 20) {
		t.Fatal("pointer outside 14 pt top band must not reveal hidden header")
	}
	if !updateReadLaterHeaderPeek(true, true, true, 40) {
		t.Fatal("pointer still inside 44 pt revealed header should keep peeking")
	}
	if updateReadLaterHeaderPeek(true, true, true, 52) {
		t.Fatal("pointer below 44 pt header should end peek")
	}
	if updateReadLaterHeaderPeek(false, true, true, 4) {
		t.Fatal("visible header must not report peeking")
	}
}

func TestReadLaterMaximizeHidesListAndRail(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	item1 := core.ReadLaterItem{ID: "rl1", URL: "https://example.com/1", Title: "First Article", Source: core.ReadLaterSourceManual, CreatedAt: 200}
	item2 := core.ReadLaterItem{ID: "rl2", URL: "https://example.com/2", Title: "Second Article", Source: core.ReadLaterSourceManual, CreatedAt: 100}
	if err := a.Store.SaveReadLaterItem(ctx, item1); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveReadLaterItem(ctx, item2); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveReadLaterExtraction(ctx, core.ReadLaterExtraction{
		ItemID:        "rl1",
		Title:         "First Article",
		SanitizedHTML: "<p>Body paragraph for testing immersive reading.</p>",
		Blocks:        []core.ArticleBlock{{Type: core.BlockParagraph, Text: "Body paragraph for testing immersive reading."}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatal(err)
	}
	a.SelectReadLaterItem("rl1")
	w.selectWorkspace(WorkspaceReadLater)

	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if !w.railShown {
		t.Fatal("rail should be visible before maximizing")
	}
	if !tt.HasText("Second Article") {
		t.Fatalf("list column should be visible before maximizing; texts=%v", tt.Texts())
	}

	// Press Enter with no input focused -> maximize hides both list and rail.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !w.readLater.maximized || w.railShown {
		t.Fatalf("after Enter: maximized=%v railShown=%v", w.readLater.maximized, w.railShown)
	}
	if tt.HasText("Second Article") {
		t.Fatal("list column should be hidden while maximized")
	}
	if !tt.HasText("Body paragraph for testing immersive reading.") {
		t.Fatal("article body must remain visible while maximized")
	}

	// Escape exits maximize and restores both rail and list column.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.readLater.maximized || !w.railShown {
		t.Fatalf("after Escape: maximized=%v railShown=%v", w.readLater.maximized, w.railShown)
	}
	if !tt.HasText("Second Article") {
		t.Fatal("list column should return after exiting maximize")
	}

	// Toolbar button also toggles maximize.
	if err := tt.Click("Maximize reading"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.readLater.maximized || w.railShown {
		t.Fatalf("after clicking Maximize reading: maximized=%v railShown=%v", w.readLater.maximized, w.railShown)
	}
	// Leaving Read Later resets maximize so other workspaces keep the rail.
	w.selectWorkspace(WorkspaceVideos)
	tt.Frame()
	if w.readLater.maximized || !w.railShown {
		t.Fatalf("leaving Read Later should clear maximize: maximized=%v railShown=%v", w.readLater.maximized, w.railShown)
	}

	// Switching items resets auto-hidden header state.
	w.selectWorkspace(WorkspaceReadLater)
	w.readLater.headerHidden = true
	w.readLater.headerLastScrollY = 120
	w.readLater.headerPeek = true
	w.selectReadLaterItem(nil, "rl2")
	if w.readLater.headerHidden || w.readLater.headerLastScrollY != 0 || w.readLater.headerPeek {
		t.Fatalf("switching article did not reset header state: %+v", w.readLater)
	}
}

func TestReadLaterHasNoSearchStripAndEnterMaximizes(t *testing.T) {
	_, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceReadLater)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if _, ok := tt.Find("Search Read Later"); ok {
		t.Fatal("Read Later list still draws the removed search strip")
	}
	if _, ok := tt.Find("搜索标题、网站"); ok {
		t.Fatal("Read Later list still draws the removed Chinese search strip")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !w.readLater.maximized {
		t.Fatal("Enter in Read Later does not toggle maximize reading")
	}
}

func TestFirefoxExtensionEmbedAndSettingsReadingPane(t *testing.T) {
	diskPath := filepath.Join("extensions", "firefox-read-later", "signed", firefoxExtensionFileName)
	diskBytes, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("read repo XPI: %v", err)
	}
	if !bytes.Equal(firefoxExtensionXPI, diskBytes) {
		t.Fatalf("embedded XPI (%d bytes) does not match %s (%d bytes)", len(firefoxExtensionXPI), diskPath, len(diskBytes))
	}
	if _, err := ensureFirefoxExtensionFile(""); err == nil {
		t.Fatal("empty baseDir must fail")
	}

	tmpDir := t.TempDir()
	oldDir, oldReveal := firefoxExtensionAppDir, firefoxExtensionRevealFunc
	oldStart, oldDeliver := firefoxExtensionCheckStart, firefoxExtensionCheckDeliver
	oldTarget := firefoxExtensionHealthTarget
	defer func() {
		firefoxExtensionAppDir = oldDir
		firefoxExtensionRevealFunc = oldReveal
		firefoxExtensionCheckStart = oldStart
		firefoxExtensionCheckDeliver = oldDeliver
		firefoxExtensionHealthTarget = oldTarget
	}()
	firefoxExtensionAppDir = func() string { return tmpDir }
	var revealed string
	firefoxExtensionRevealFunc = func(path string) error {
		revealed = path
		return nil
	}
	firefoxExtensionCheckStart = func(job func()) { job() }
	firefoxExtensionCheckDeliver = func(fn func()) { fn() }

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"service":"read-later"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	firefoxExtensionHealthTarget = srv.URL + "/health"

	a := settingsTestApp(t)
	w, readingTT := settingsTester(t, a, settingsReading)
	if readingTT.HasText("Extensions") || readingTT.HasText(firefoxExtensionFileName) {
		t.Fatalf("Reading pane still shows the Firefox card: %v", readingTT.Texts())
	}
	tt := ui.NewTester(func(c *ui.Context) {
		tokens := mui.NewTokens(c.Theme(), false)
		w.firefoxExtensionCard(c, tokens, settingsCopy(c.Locale()))
	}, 700, 760)
	tt.SetClipboard("")
	tt.Frame()

	for _, want := range []string{firefoxExtensionFileName, "Reveal in Finder", "Copy path", "Check receiver"} {
		if !tt.HasText(want) {
			t.Fatalf("Reading pane missing %q; texts=%v", want, tt.Texts())
		}
	}

	if err := tt.Click("Reveal in Finder"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wantPath := firefoxExtensionInstallPath(tmpDir)
	if revealed != wantPath {
		t.Fatalf("revealed = %q, want %q", revealed, wantPath)
	}
	extracted, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("extracted XPI missing: %v", err)
	}
	if !bytes.Equal(extracted, diskBytes) {
		t.Fatal("extracted XPI bytes differ from signed repo XPI")
	}

	if err := tt.Click("Copy path"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != wantPath {
		t.Fatalf("clipboard = %q, want %q", got, wantPath)
	}

	if err := tt.Click("Check receiver"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Receiver ready (127.0.0.1:17832)") {
		t.Fatalf("expected healthy receiver status; texts=%v", tt.Texts())
	}

	// Verify Chinese localization.
	tt.SetLocale("zh-CN")
	tt.Frame()
	for _, want := range []string{"在 Finder 中定位", "复制路径", "检测本机接收端", "接收端运行正常（127.0.0.1:17832）"} {
		if !tt.HasText(want) {
			t.Fatalf("Chinese Reading pane missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Unhealthy receiver reports error state.
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer badSrv.Close()
	firefoxExtensionHealthTarget = badSrv.URL + "/health"
	if err := tt.Click("检测本机接收端"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("接收端未响应：HTTP 503") {
		t.Fatalf("expected unhealthy receiver status; texts=%v", tt.Texts())
	}
}

func TestWereadWebUserAgentExportedAndUsed(t *testing.T) {
	var seenUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"books":[]}`))
	}))
	defer srv.Close()
	restore := core.SetWereadWebEndpoint(srv.URL, srv.Client())
	defer restore()

	a, _ := setupWorkspaceTestApp(t)
	_, _ = core.FetchAndStoreWereadCookie(context.Background(), a.Store, "wr_skey=test; wr_vid=1", 0)
	if seenUA != core.WereadWebUserAgent {
		t.Fatalf("request User-Agent = %q, want %q", seenUA, core.WereadWebUserAgent)
	}
}
