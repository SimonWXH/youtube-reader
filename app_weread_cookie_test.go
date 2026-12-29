package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/ui/imgcache"
	"github.com/simon/youtube-reader/core"
)

// A confirmed expiry asks for a fresh sign-in but leaves the stored cookie in
// place; only an explicit sign-out clears it.
func TestWereadSavedSyncExpiredKeepsStoredCookie(t *testing.T) {
	ctx := context.Background()
	a, _ := setupWorkspaceTestApp(t)
	const saved = "wr_skey=EXPIRED-KEY; wr_vid=1"
	if err := a.Store.SetWereadCookie(ctx, saved); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"errcode":-2012,"errmsg":"登录超时"}`)
	}))
	defer server.Close()
	restore := core.SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	err := a.syncWereadSaved()
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("syncWereadSaved error = %v, want expired prompt", err)
	}
	if got := a.Store.GetWereadCookie(ctx); got != saved {
		t.Fatal("expired saved sync cleared or changed the stored cookie")
	}
}

func TestWereadSavedSyncPersistsRotatedCookie(t *testing.T) {
	ctx := context.Background()
	a, _ := setupWorkspaceTestApp(t)
	const initial = "wr_skey=APP-OLD-1; wr_vid=1"
	const rotated = "wr_skey=APP-NEW-2; wr_vid=1"
	var sawRotated bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/user/notebook" && r.Header.Get("Cookie") == rotated {
			sawRotated = true
		}
		switch r.URL.Path {
		case "/api/user/notebook":
			w.Header().Set("Set-Cookie", "wr_skey=APP-NEW-2; Path=/; HttpOnly; Max-Age=3600")
			io.WriteString(w, `{"books":[{"bookId":"b1","book":{"title":"书一","author":"作者一","cover":"https://img.example/1.jpg"},"noteCount":1,"sort":10}]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","category":"文学-小说","readUpdateTime":10}]}`)
		case "/web/book/readinfo":
			io.WriteString(w, `{"readingTime":60,"totalReadDay":1,"readingProgress":5}`)
		case "/web/book/bookmarklist":
			io.WriteString(w, `{"updated":[{"bookmarkId":"bm-1","bookId":"b1","chapterUid":1,"markText":"划线","type":1,"range":"1-2"}],"chapters":[]}`)
		case "/web/review/list":
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := core.SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()
	if err := a.Store.SetWereadCookie(ctx, initial); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}

	if err := a.syncWereadSaved(); err != nil {
		t.Fatalf("syncWereadSaved: %v", err)
	}
	if got := a.Store.GetWereadCookie(ctx); got != rotated {
		t.Fatal("rotated cookie was not saved locally")
	}
	if !sawRotated {
		t.Fatal("follow-up requests did not use the rotated cookie")
	}
	if !a.WereadLoggedIn || len(a.WereadBooks) != 1 || a.WereadBooks[0].Title != "书一" {
		t.Fatalf("app did not reload synced shelf: loggedIn=%v books=%+v", a.WereadLoggedIn, a.WereadBooks)
	}
}

// The detail page's Sync notes button refreshes only the selected book.
func TestWereadDetailSyncNotesRefreshesSelectedBook(t *testing.T) {
	oldStart, oldDeliver := wereadSyncStart, wereadSyncDeliver
	wereadSyncStart = func(job func()) { job() }
	wereadSyncDeliver = func(fn func()) { fn() }
	defer func() { wereadSyncStart, wereadSyncDeliver = oldStart, oldDeliver }()
	oldBookSync := wereadSavedBookSync
	defer func() { wereadSavedBookSync = oldBookSync }()

	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	books := []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "穷查理宝典", UpdatedAt: 100},
		{ID: core.NewWereadBookID("b2"), BookID: "b2", Title: "秋园", UpdatedAt: 90},
	}
	if err := a.Store.SaveWereadBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SetWereadCookie(ctx, "wr_skey=SYNC-KEY; wr_vid=1"); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	if err := tt.Click("Shelf"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("穷查理宝典"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	var seenBook string
	wereadSavedBookSync = func(a *App, bookID string) error {
		seenBook = bookID
		return nil
	}
	if err := tt.Click("Sync notes"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if seenBook != "b1" {
		t.Fatalf("Sync notes synced book %q, want the selected b1", seenBook)
	}
	if !tt.HasText("Synced from WeRead") {
		t.Fatalf("sync notice missing after selected-book sync; texts=%v", tt.Texts())
	}
}

// The shelf swaps the text placeholder for the book's real cover once its
// CoverURL loads.
func TestWereadShelfRendersRealCoverURL(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 180, G: 80, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	pngBytes := buf.Bytes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(pngBytes)
	}))
	defer server.Close()
	imgcache.SetClient(server.Client())
	coverURL := server.URL + "/cover.png"
	t.Cleanup(func() {
		imgcache.Forget(coverURL)
		imgcache.SetClient(http.DefaultClient)
	})

	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	books := []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "有封面的书", CoverURL: coverURL, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b2"), BookID: "b2", Title: "无封面的书", UpdatedAt: 90},
	}
	if err := a.Store.SaveWereadBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceWeChatNotes)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	if err := tt.Click("Shelf"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("Book cover: 有封面的书") {
			found = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !found {
		t.Fatalf("shelf did not render the loaded cover image; texts=%v", tt.Texts())
	}
	if tt.HasText("Book cover: 无封面的书") {
		t.Fatal("book without a CoverURL must keep its text placeholder instead of a cover image")
	}
	card, ok := tt.Find("有封面的书")
	if !ok {
		t.Fatalf("cover book card missing; texts=%v", tt.Texts())
	}
	// Let the short netimage fade settle, then check the cover cell paints
	// the served reddish cover rather than the neutral placeholder.
	time.Sleep(220 * time.Millisecond)
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if img := tt.Image(); img != nil {
		r, g, b, _ := img.RGBAAt(int(card.X+card.W/2), int(card.Y+36)).RGBA()
		if r <= g || r <= b {
			t.Fatalf("cover cell pixel is not the cover image: r=%d g=%d b=%d", r>>8, g>>8, b>>8)
		}
	}
	if !tt.HasText("无封面的书") {
		t.Fatalf("text placeholder missing for coverless book; texts=%v", tt.Texts())
	}
}
