package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// openRSSReaderFullTextArticle opens the seeded full-text article in the reader
// and returns its row, so an action test starts from the page a reader sees.
func openRSSReaderFullTextArticle(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	row, ok := tt.Find("The Quiet Return of the Open Feed")
	if !ok {
		t.Fatalf("article row not found: %v", tt.Texts())
	}
	tt.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	tt.Frame()
	return row
}

// TestRSSReaderActionGroupIsFourIcons pins the prototype reader top bar: the
// read state, star, send to Read Later and open original, in that order.
func TestRSSReaderActionGroupIsFourIcons(t *testing.T) {
	a, w, tt := rssReaderTestWindow(t)
	openRSSReaderFullTextArticle(t, tt)

	want := []string{"Mark as Read (M)", "Star article (S)", "Send to Read Later", "Open in Browser"}
	if got := rssHeaderActionNames(t, tt); !slices.Equal(got, want) {
		t.Fatalf("header actions = %q, want %q", got, want)
	}

	area := rssHeaderActionsArea(t, tt)
	if area.H != 24 {
		t.Fatalf("the action row is %vx%v pt, want 24 pt height", area.W, area.H)
	}
	var last ui.Rect
	for i, name := range want {
		box := rssHeaderAction(t, tt, name).Bounds
		if box.W != 24 || box.H != 24 {
			t.Fatalf("%s is %vx%v pt, want the reference's 24 pt box", name, box.W, box.H)
		}
		if i == 0 && (box.X-area.X != 0 || box.Y-area.Y != 0) {
			t.Fatalf("%s sits %v,%v from the action row's corner, want 0,0",
				name, box.X-area.X, box.Y-area.Y)
		}
		if i > 0 {
			if gap := box.X - (last.X + last.W); gap != 1.5 {
				t.Fatalf("%s starts %v pt after %s, want the reference's 1.5 pt gap", name, gap, want[i-1])
			}
		}
		last = box
	}
	if last.X+last.W > area.X+area.W+0.5 {
		t.Fatalf("the last action at %v runs past the row %v", last, area)
	}
	header, ok := tt.AccessByRole(ui.RoleGroup, "Article header")
	if !ok {
		t.Fatal("the reader header has no accessible group")
	}
	feed, ok := rssHeaderNode(t, tt, header.Bounds, "The Long Read")
	if !ok {
		t.Fatal("the header draws no feed name in its metadata row")
	}
	if feed.Y <= area.Y+area.H {
		t.Fatalf("the feed name at %v sits on the action row; want it below", feed)
	}

	for _, name := range want {
		info := rssHeaderAction(t, tt, name)
		if name == "Mark as Read (M)" {
			if !info.Disabled || info.Description != "Read" {
				t.Fatalf("the read action on the read article = %+v, want it disabled and describing Read", info)
			}
			continue
		}
		if info.Disabled {
			t.Fatalf("%s is disabled on an article it can act on", name)
		}
		if !info.Focusable {
			t.Fatalf("%s cannot take the keyboard focus", name)
		}
	}

	// An article without a link cannot be sent to Read Later or opened, and
	// both controls say why.
	linkless := rssReaderTestArticle()
	linkless.ID, linkless.Link = "art-linkless", ""
	if err := a.Store.SaveRSSArticles(context.Background(), []core.RSSArticle{linkless}); err != nil {
		t.Fatalf("save the linkless article: %v", err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatalf("reload rss: %v", err)
	}
	a.SelectedRSSArticleID = linkless.ID
	tt.Frame()
	for _, name := range []string{"Send to Read Later", "Open in Browser"} {
		info := rssHeaderAction(t, tt, name)
		if !info.Disabled {
			t.Fatalf("%s is enabled on an article without a link", name)
		}
		if info.Description != "This article has no link" {
			t.Fatalf("%s's tooltip = %q, want the reason it cannot act", name, info.Description)
		}
	}
	if info := rssHeaderAction(t, tt, "Mark as Read (M)"); info.Disabled {
		t.Fatal("the read action is disabled on an unread article")
	}
	if info := rssHeaderAction(t, tt, "Star article (S)"); info.Disabled {
		t.Fatal("the star is disabled on an article without a link")
	}
	_ = w

	tt.SetLocale("zh")
	tt.Frame()
	zhWant := []string{"标记为已读 (M)", "标星 (S)", "发送到稍后读", "在浏览器中打开"}
	if got := rssHeaderActionNames(t, tt); !slices.Equal(got, zhWant) {
		t.Fatalf("Chinese header actions = %q, want %q", got, zhWant)
	}
	if got := rssHeaderAction(t, tt, "发送到稍后读").Description; got != "这篇文章没有链接" {
		t.Fatalf("Chinese bookmark tooltip = %q, want the reason it cannot act", got)
	}
}

// TestRSSReaderSendToReadLaterSavesPage covers the bookmark action: it saves
// the open article into Read Later under its title and confirms with a toast.
func TestRSSReaderSendToReadLaterSavesPage(t *testing.T) {
	a, _, tt := rssReaderTestWindow(t)
	openRSSReaderFullTextArticle(t, tt)
	art := a.SelectedRSSArticle()
	if art == nil {
		t.Fatal("no selected article")
	}
	clickRSSHeaderAction(t, tt, "Send to Read Later")
	tt.Frame()
	items, err := a.Store.ListReadLaterItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if it.URL == art.Link && it.Title == art.Title {
			found = true
		}
	}
	if !found {
		t.Fatalf("Read Later items = %+v, want the article at %q", items, art.Link)
	}
	if a.SelectedRSSArticle() == nil || a.SelectedRSSArticle().ID != art.ID {
		t.Fatal("sending to Read Later left the RSS reader")
	}
	// A second press keeps a single saved item.
	clickRSSHeaderAction(t, tt, "Send to Read Later")
	tt.Frame()
	items, err = a.Store.ListReadLaterItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("Read Later has %d items after sending twice, want 1", len(items))
	}
}

func TestRSSReaderReadActionMarksReadOnly(t *testing.T) {
	a, w, tt := rssReaderTestWindow(t)
	before := a.RSSTotalUnread

	a.SelectRSSArticle("art-summary")
	tt.Frame()
	if art := a.SelectedRSSArticle(); art == nil || art.Read {
		t.Fatalf("a restored selection marked the article read: %+v", art)
	}
	if info := rssHeaderAction(t, tt, "Mark as Read (M)"); info.Disabled {
		t.Fatalf("the read action is disabled on an unread article: %q", rssHeaderActionNames(t, tt))
	}

	clickRSSHeaderAction(t, tt, "Mark as Read (M)")
	tt.Frame()
	if !a.SelectedRSSArticle().Read {
		t.Fatal("the read action did not mark the article read")
	}
	if got := a.RSSTotalUnread; got != before-1 {
		t.Fatalf("total unread = %d after marking one read, want %d", got, before-1)
	}
	if _, ok := tt.Find("Unread: A Summary Only Post"); ok {
		t.Fatal("the read article still shows its unread dot")
	}

	firstReadAt := a.SelectedRSSArticle().ReadAt
	if info := rssHeaderAction(t, tt, "Mark as Read (M)"); !info.Disabled || info.Description != "Read" {
		t.Fatalf("the read action on the read article = %+v, want it disabled and describing Read", info)
	}
	clickRSSHeaderAction(t, tt, "Mark as Read (M)")
	tt.Frame()
	if art := a.SelectedRSSArticle(); art == nil || !art.Read || art.ReadAt != firstReadAt {
		t.Fatalf("the second read moved the state or stamp: %+v", art)
	}
	stored, err := a.Store.GetRSSArticle(context.Background(), "art-summary")
	if err != nil || stored == nil {
		t.Fatalf("read the article back: %v, %v", stored, err)
	}
	if !stored.Read || stored.ReadAt != firstReadAt {
		t.Fatalf("the store did not keep the read state: %+v", stored)
	}
	_ = w
}

func TestRSSReaderStarActionStillToggles(t *testing.T) {
	a, _, tt := rssReaderTestWindow(t)
	openRSSReaderFullTextArticle(t, tt)
	if a.SelectedRSSArticle().Starred {
		t.Fatal("the seeded article starts starred")
	}
	before := a.RSSStarredTotal
	clickRSSHeaderAction(t, tt, "Star article (S)")
	if !a.SelectedRSSArticle().Starred {
		t.Fatal("the star action did not star the article")
	}
	if got := a.RSSStarredTotal; got != before+1 {
		t.Fatalf("the starred count = %d after starring one, want %d", got, before+1)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Unstar article (S)"); !ok {
		t.Fatalf("the star did not take its starred state's name: %q", rssHeaderActionNames(t, tt))
	}
	clickRSSHeaderAction(t, tt, "Unstar article (S)")
	if a.SelectedRSSArticle().Starred {
		t.Fatal("the star action did not unstar the article")
	}
}

func TestRSSReaderActionsTakeTheKeyboard(t *testing.T) {
	a, _, tt := rssReaderTestWindow(t)
	openRSSReaderFullTextArticle(t, tt)
	if info := rssHeaderAction(t, tt, "Mark as Read (M)"); !info.Disabled {
		t.Fatalf("the read action is not disabled on the read article: %+v", info)
	}
	for _, name := range rssHeaderActionNames(t, tt) {
		if name == "Mark as Read (M)" {
			continue
		}
		reached := false
		for range 200 {
			if rssHeaderAction(t, tt, name).Focused {
				reached = true
				break
			}
			tt.Key(0, ui.KeyTab)
		}
		if !reached {
			t.Fatalf("Tab never reached %q", name)
		}
	}
	if art := a.SelectedRSSArticle(); art == nil || !art.Read {
		t.Fatalf("the keyboard left the article %+v, want it read", art)
	}
}

func TestRSSAirScreenshots(t *testing.T) {
	dir := os.Getenv("YTREADER_AIR_SCREENSHOTS")
	if dir == "" {
		t.Skip("YTREADER_AIR_SCREENSHOTS is unset")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, locale := range []string{"en", "zh"} {
		tt := rssAirShotWindow(t, locale)
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		saveRSSAirShot(t, tt, filepath.Join(dir, "reader-"+locale+".png"), image.Rect(0, 0, 0, 0))

		header, ok := tt.AccessByRole(ui.RoleGroup, "Article header")
		if !ok {
			t.Fatal("the reader header has no accessible group")
		}
		crop := image.Rect(int(header.Bounds.X), int(header.Bounds.Y),
			int(header.Bounds.X+header.Bounds.W), int(header.Bounds.Y+header.Bounds.H))
		saveRSSAirShot(t, tt, filepath.Join(dir, "toolbar-"+locale+".png"), crop)

		sidebar := image.Rect(0, int(header.Bounds.Y)-80, int(header.Bounds.X), int(header.Bounds.Y)+260)
		saveRSSAirShot(t, tt, filepath.Join(dir, "sidebar-"+locale+".png"), sidebar)
	}

	_, w := rssReaderTestApp(t)
	dark := ui.NewTester(w.view, 1280, 808)
	dark.Frame()
	openRSSReaderFullTextArticle(t, dark)
	dark.SetDark(true)
	dark.Advance(300 * time.Millisecond)
	dark.Frame()
	if header, ok := dark.AccessByRole(ui.RoleGroup, "Article header"); ok {
		saveRSSAirShot(t, dark, filepath.Join(dir, "toolbar-dark.png"),
			image.Rect(int(header.Bounds.X), int(header.Bounds.Y),
				int(header.Bounds.X+header.Bounds.W), int(header.Bounds.Y+header.Bounds.H)))
	} else {
		t.Fatal("the dark reader header has no accessible group")
	}

	narrowApp, narrowWindow := rssReaderTestApp(t)
	narrowApp.Settings.SidebarWidth = maxSidebarWidth
	narrowApp.Settings.RSSListWidth = maxRSSListWidth
	narrow := ui.NewTester(narrowWindow.view, 960, 808)
	narrow.Frame()
	openRSSReaderFullTextArticle(t, narrow)
	if header, ok := narrow.AccessByRole(ui.RoleGroup, "Article header"); ok {
		saveRSSAirShot(t, narrow, filepath.Join(dir, "toolbar-narrow.png"),
			image.Rect(int(header.Bounds.X), int(header.Bounds.Y),
				int(header.Bounds.X+header.Bounds.W), int(header.Bounds.Y+header.Bounds.H)))
	} else {
		t.Fatal("the narrow reader header has no accessible group")
	}
}

// rssAirShotWindow opens a full-text article in a fresh window at the locale.
func rssAirShotWindow(t *testing.T, locale string) *ui.Tester {
	t.Helper()
	_, _, tt := rssReaderTestWindow(t)
	tt.SetLocale(locale)
	tt.Frame()
	openRSSReaderFullTextArticle(t, tt)
	tt.Frame()
	return tt
}

// saveRSSAirShot writes the frame, or crop of it, as a PNG.
func saveRSSAirShot(t *testing.T, tt *ui.Tester, path string, crop image.Rectangle) {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatalf("%s: the frame has no image", path)
	}
	src := image.Image(img)
	if !crop.Empty() {
		clipped := crop.Intersect(img.Bounds())
		if clipped.Empty() {
			t.Fatalf("%s: crop %v misses the frame %v", path, crop, img.Bounds())
		}
		src = img.SubImage(clipped)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, src); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	t.Logf("saved %s", path)
}
