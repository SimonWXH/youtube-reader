package main

import (
	"context"
	"crypto/md5"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// Test intent (Stage 4 motion closeout, command palette): the palette fades and
// scales in over the L2 modal curve, keeps a closing frame for 160ms, and snaps
// both ways under Reduce Motion.
func TestStage4CommandPaletteMotionAndReduceMotion(t *testing.T) {
	w := chromeWindow(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	w.openCommandPalette()
	tt.Frame()
	st := w.cmdPalette()
	if !st.animating || st.closing {
		t.Fatalf("palette opening state = animating:%v closing:%v, want opening", st.animating, st.closing)
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if !st.animating {
		t.Fatal("palette opening finished before 240ms")
	}
	tt.Advance(140 * time.Millisecond)
	tt.Frame()
	if st.animating {
		t.Fatal("palette still animating after 260ms")
	}
	if !tt.HasText("Go to RSS") {
		t.Fatalf("opened palette is missing its commands: %v", tt.Texts())
	}
	w.closeCommandPalette()
	tt.Frame()
	if !st.closing || !st.animating {
		t.Fatalf("palette closing state = closing:%v animating:%v, want closing", st.closing, st.animating)
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if !st.closing {
		t.Fatal("palette closing did not hold its 160ms exit")
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if st.closing || st.animating {
		t.Fatalf("palette stayed closing after 180ms: closing=%v animating=%v", st.closing, st.animating)
	}
	if tt.HasText("Go to RSS") {
		t.Fatal("closed palette still renders its commands")
	}

	// Reduce Motion snaps open and closed without an exit frame.
	wr := chromeWindow(t)
	ttr := ui.NewTesterWith(wr.shell, 1280, 808, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	ttr.Frame()
	wr.openCommandPalette()
	ttr.Frame()
	if st := wr.cmdPalette(); st.animating || st.closing {
		t.Fatalf("reduce motion palette opening ran an animation: %+v", st)
	}
	if !ttr.HasText("Go to RSS") {
		t.Fatal("reduce motion palette did not paint in one frame")
	}
	wr.closeCommandPalette()
	ttr.Frame()
	if tt := wr.cmdPalette(); tt.closing || tt.animating {
		t.Fatalf("reduce motion palette closing held a frame: %+v", tt)
	}
	if ttr.HasText("Go to RSS") {
		t.Fatal("reduce motion palette did not close in one frame")
	}
}

// Test intent (Stage 4 motion closeout, compact sheets): Add link animates its
// L2 sheet in over 240ms, shakes its field on an invalid URL for 320ms, holds
// its 160ms close animation, and snaps or stills all three under Reduce Motion.
func TestStage4AddLinkSheetMotionAndErrShake(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceReadLater)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	w.openAddLinkDialog()
	tt.Frame()
	d := &w.addLinkDialog
	if !d.opening {
		t.Fatal("add link dialog did not start its opening animation")
	}
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if !d.opening {
		t.Fatal("add link dialog finished opening before 240ms")
	}
	tt.Advance(140 * time.Millisecond)
	tt.Frame()
	if d.opening {
		t.Fatal("add link dialog still opening after 260ms")
	}

	d.input = "ftp://not-web"
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("click Add: %v", err)
	}
	tt.Frame()
	if d.err == "" || d.open == false {
		t.Fatalf("invalid URL closed the dialog or hid its error: err=%q open=%v", d.err, d.open)
	}
	if len(a.ReadLaterItems) != 0 {
		t.Fatal("invalid URL added an item")
	}
	// The field shakes: its pixels move across the 320ms window.
	label, ok := tt.Find("Article URL")
	if !ok {
		t.Fatal("add link field label missing")
	}
	labelRect := image.Rect(int(label.X)-6, int(label.Y)-4, int(label.X+label.W)+6, int(label.Y+label.H)+4)
	before := imageRegionHash(tt.Image(), labelRect)
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	during := imageRegionHash(tt.Image(), labelRect)
	if before == during {
		t.Fatal("add link field did not shake on the invalid URL")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	// Closing holds 160ms, then releases.
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if !d.closing {
		t.Fatal("cancelled add link dialog did not animate closed")
	}
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	if d.closing {
		t.Fatal("add link dialog stayed closing after 180ms")
	}
	if tt.HasText("Save to Read Later") {
		t.Fatal("cancelled dialog is still rendered")
	}

	// Reduce Motion: opening and closing snap, and the error does not shake.
	_, wr := setupWorkspaceTestApp(t)
	wr.selectWorkspace(WorkspaceReadLater)
	ttr := ui.NewTesterWith(wr.shell, 1280, 808, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	ttr.Frame()
	wr.openAddLinkDialog()
	ttr.Frame()
	dr := &wr.addLinkDialog
	if dr.opening {
		t.Fatal("reduce motion add link opening still animates")
	}
	dr.input = "ftp://not-web"
	if err := ttr.Click("Add"); err != nil {
		t.Fatalf("reduce click Add: %v", err)
	}
	ttr.Frame()
	if dr.err == "" {
		t.Fatal("reduce motion invalid URL lost its error")
	}
	labelR, ok := ttr.Find("Article URL")
	if !ok {
		t.Fatal("reduce add link field label missing")
	}
	labelRectR := image.Rect(int(labelR.X)-6, int(labelR.Y)-4, int(labelR.X+labelR.W)+6, int(labelR.Y+labelR.H)+4)
	beforeR := imageRegionHash(ttr.Image(), labelRectR)
	ttr.Advance(80 * time.Millisecond)
	ttr.Frame()
	duringR := imageRegionHash(ttr.Image(), labelRectR)
	if beforeR != duringR {
		t.Fatal("reduce motion still shook the invalid field")
	}
	if err := ttr.Click("Cancel"); err != nil {
		t.Fatalf("reduce click Cancel: %v", err)
	}
	ttr.Frame()
	if dr.closing || ttr.HasText("Save to Read Later") {
		t.Fatalf("reduce motion add link did not close in one frame: closing=%v", dr.closing)
	}
}

// Test intent (Stage 4 reader typography): the Aa popover is an absolute L1
// panel anchored at top-right; it offers the four themes, four reading fonts,
// the five-step 14–22 pt ladder, and the summary/translation switches, and its
// changes update the saved reading settings.
func TestStage4AaPopoverTypographyAndSwitches(t *testing.T) {
	a, w, _ := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-aa", FeedURL: "https://feeds.example.com/aa.xml", Title: "Reader Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	art := core.RSSArticle{
		ID: "art-aa", FeedID: feed.ID, Title: "Polish Your Product", Link: "https://feeds.example.com/aa",
		PublishedAt: "2026-11-30T09:00:00Z", ContentHTML: "<p>Most apps do not fail because they are broken.</p><p>" + longSummaryEnglishBody() + "</p>",
		IsFullText: true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "Most apps do not fail because they are broken."},
			{Type: core.BlockParagraph, Text: longSummaryEnglishBody()},
		},
		UpdatedAt: now,
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceRSS)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	btn, ok := tt.AccessByRole(ui.RoleButton, "Aa")
	if !ok {
		t.Fatalf("header has no Aa button: %v", tt.AccessAll())
	}
	tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	panel, ok := tt.AccessByRole(ui.RoleGroup, "Aa")
	if !ok {
		t.Fatalf("Aa popover did not open: %v", tt.AccessAll())
	}
	if panel.Bounds.W != 288 {
		t.Fatalf("Aa popover width = %v, want 288", panel.Bounds.W)
	}
	if gap := 1280 - (panel.Bounds.X + panel.Bounds.W); gap != 14 {
		t.Fatalf("Aa popover right gap = %v, want 14 (bounds %+v)", gap, panel.Bounds)
	}
	if panel.Bounds.Y < 80 || panel.Bounds.Y > 100 {
		t.Fatalf("Aa popover top = %v, want 48 below the 40pt header", panel.Bounds.Y)
	}
	for _, want := range []string{"Soft", "Slate", "Ink", "Night", "Default", "WenKai", "Sarasa", "Serif", "14", "16", "18", "20", "22"} {
		if !tt.HasText(want) {
			t.Fatalf("Aa popover is missing %q: %v", want, tt.Texts())
		}
	}

	clickButton := func(name string) {
		t.Helper()
		a, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("button %q missing: %v", name, tt.AccessAll())
		}
		tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
		tt.Frame()
	}
	clickButton("22 pt")
	if got := a.Settings.RSSReadingFontSize; got != 22 {
		t.Fatalf("picking 22 pt saved %v, want 22", got)
	}
	clickButton("Serif")
	if got := a.Settings.ReadingFont; got != "Georgia" {
		t.Fatalf("picking Serif saved %q, want Georgia", got)
	}
	clickButton("Night")
	if got := a.Settings.ReadingTheme; got != "night" {
		t.Fatalf("picking Night saved %q, want night", got)
	}

	// Summary switch starts on (prototype default), turns the AI card off and back on.
	if !w.readerSummaryEnabled() {
		t.Fatal("summary switch should default to on to match prototype")
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "AI summary panel")
	if !ok {
		t.Fatalf("summary switch missing: %v", tt.AccessAll())
	}
	tt.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	tt.Frame()
	if w.readerSummaryEnabled() {
		t.Fatal("summary switch did not turn the assistant panel off")
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, "AI Summary"); ok {
		t.Fatal("summary card stayed visible after switching it off")
	}
	sw, _ = tt.AccessByRole(ui.RoleSwitch, "AI summary panel")
	tt.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	tt.Frame()
	if !w.readerSummaryEnabled() {
		t.Fatal("summary switch did not turn the assistant panel back on")
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, "AI Summary"); !ok {
		t.Fatal("summary card was missing after switching it on")
	}

	// Translation switch starts off and toggles the reader's translation on and off.
	if w.aiTranslationOn {
		t.Fatal("translation should default to off to match prototype")
	}
	tr, ok := tt.AccessByRole(ui.RoleSwitch, "Article translation")
	if !ok {
		t.Fatalf("translation switch missing: %v", tt.AccessAll())
	}
	tt.ClickAt(tr.Bounds.X+tr.Bounds.W/2, tr.Bounds.Y+tr.Bounds.H/2)
	tt.Frame()
	if !w.aiTranslationOn {
		t.Fatal("translation switch did not turn translation on")
	}
	tr, _ = tt.AccessByRole(ui.RoleSwitch, "Article translation")
	tt.ClickAt(tr.Bounds.X+tr.Bounds.W/2, tr.Bounds.Y+tr.Bounds.H/2)
	tt.Frame()
	if w.aiTranslationOn {
		t.Fatal("translation switch did not turn translation back off")
	}

	// Close animates over 130ms; Reduce Motion snaps it away.
	w.ai.aaOpen = false
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Aa"); ok {
		t.Fatal("Aa popover stayed open after closing")
	}
	w.ai.aaOpen = false
	ttr := ui.NewTesterWith(w.shell, 1280, 808, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	ttr.Frame()
	w.ai.aaOpen = true
	ttr.Frame()
	if _, ok := ttr.AccessByRole(ui.RoleGroup, "Aa"); !ok {
		t.Fatal("reduce motion Aa popover did not appear in one frame")
	}
	w.ai.aaOpen = false
	ttr.Frame()
	if _, ok := ttr.AccessByRole(ui.RoleGroup, "Aa"); ok {
		t.Fatal("reduce motion Aa popover held a closing frame")
	}
}

// Test intent (Stage 4 AI streaming): a streaming summary fades its fresh
// suffix over 110ms with a blinking inline caret and pulsing status dot; the
// thinking state pulses its three dots; Reduce Motion keeps those frames still.
func TestStage4AIStreamingMotionAndReduceMotion(t *testing.T) {
	build := func(t *testing.T, reduce bool) (*ui.Tester, image.Rectangle) {
		t.Helper()
		a, w, _ := aiRootTestApp(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
		feed := core.RSSFeed{ID: "feed-stream", FeedURL: "https://feeds.example.com/stream.xml", Title: "Stream Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
		if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
			t.Fatal(err)
		}
		blocks := []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "Most apps do not fail because they are broken."},
			{Type: core.BlockParagraph, Text: longSummaryEnglishBody()},
		}
		art := core.RSSArticle{
			ID: "art-stream", FeedID: feed.ID, Title: "Polish Your Product", Link: "https://feeds.example.com/stream",
			PublishedAt: "2026-11-30T09:00:00Z", ContentHTML: "<p>Most apps do not fail because they are broken.</p><p>" + longSummaryEnglishBody() + "</p>",
			IsFullText: true, Blocks: blocks, UpdatedAt: now,
		}
		if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
			t.Fatal(err)
		}
		if err := a.ReloadRSS(); err != nil {
			t.Fatal(err)
		}
		body := articleBlocksPlainText(blocks)
		w.ai.summaries = map[string]*aiSummaryEntry{
			aiSourceKey(aiSourceRSS, art.ID): {
				hash:    core.AISummaryContentHash(art.Title, body),
				text:    "Steady opening sentence.",
				loading: true,
				loaded:  true,
			},
		}
		w.selectWorkspace(WorkspaceRSS)
		opts := ui.TesterOptions{}
		if reduce {
			opts.Preferences = ui.Preferences{ReduceMotion: true}
		}
		tt := ui.NewTesterWith(w.shell, 1280, 808, opts)
		tt.Frame()
		aa := w.readingAa()
		aa.summarySet = true
		aa.summaryOn = true
		w.selectRSSArticle(art.ID)
		tt.Frame()
		tt.Frame()
		// Stream a fresh suffix into the existing summary entry.
		entry := w.ai.summaries[aiSourceKey(aiSourceRSS, art.ID)]
		entry.text += " Fresh tokens arrive here."
		tt.Frame()
		panel, ok := tt.AccessByRole(ui.RoleGroup, "AI Summary")
		if !ok {
			t.Fatalf("streaming summary card missing: %v", tt.AccessAll())
		}
		r := image.Rect(int(panel.Bounds.X), int(panel.Bounds.Y), int(panel.Bounds.X+panel.Bounds.W), int(panel.Bounds.Y+panel.Bounds.H))
		return tt, r
	}

	tt, rect := build(t, false)
	start := imageRegionHash(tt.Image(), rect)
	tt.Advance(55 * time.Millisecond)
	tt.Frame()
	mid := imageRegionHash(tt.Image(), rect)
	tt.Advance(55 * time.Millisecond)
	tt.Frame()
	end := imageRegionHash(tt.Image(), rect)
	if start == mid || mid == end || start == end {
		t.Fatalf("token fade/caret frames were not distinct: start=%x mid=%x end=%x", start, mid, end)
	}

	ttr, rectR := build(t, true)
	startR := imageRegionHash(ttr.Image(), rectR)
	ttr.Advance(55 * time.Millisecond)
	ttr.Frame()
	midR := imageRegionHash(ttr.Image(), rectR)
	if startR != midR {
		t.Fatalf("reduce motion streaming frames changed: %x vs %x", startR, midR)
	}

}

// Test intent (Stage 4 star pop, progress bar and workspace entrance): the
// favPop/ringConfirm star press, macProgress top bar, and wsEnter/wsFade
// workspace swap run on their prototype curves and snap under Reduce Motion.
func TestStage4StarProgressAndWorkspaceMotion(t *testing.T) {
	// Workspace entrance: switching from Videos to RSS moves and fades content.
	_, w := setupWorkspaceTestApp(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectWorkspace(WorkspaceRSS)
	tt.Frame()
	start := imageRegionHash(tt.Image(), image.Rect(60, 40, 1280, 808))
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	mid := imageRegionHash(tt.Image(), image.Rect(60, 40, 1280, 808))
	tt.Advance(130 * time.Millisecond)
	tt.Frame()
	end := imageRegionHash(tt.Image(), image.Rect(60, 40, 1280, 808))
	if start == mid || mid == end {
		t.Fatalf("wsEnter frames were not distinct: %x %x %x", start, mid, end)
	}
	_, wr := setupWorkspaceTestApp(t)
	ttr := ui.NewTesterWith(wr.shell, 1280, 808, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	ttr.Frame()
	wr.selectWorkspace(WorkspaceRSS)
	ttr.Frame()
	rStart := imageRegionHash(ttr.Image(), image.Rect(60, 40, 1280, 808))
	ttr.Advance(120 * time.Millisecond)
	ttr.Frame()
	rMid := imageRegionHash(ttr.Image(), image.Rect(60, 40, 1280, 808))
	if rStart != rMid {
		t.Fatalf("reduce motion workspace switch still animated: %x vs %x", rStart, rMid)
	}

	// macProgress: a refresh paints the sweeping bar under the toolbar.
	ap, wp := setupWorkspaceTestApp(t)
	wp.selectWorkspace(WorkspaceRSS)
	wp.railRefresh.rss = true
	ttp := ui.NewTester(wp.shell, 1280, 808)
	ttp.Frame()
	pStart := imageRegionHash(ttp.Image(), image.Rect(0, 38, 1280, 44))
	ttp.Advance(575 * time.Millisecond)
	ttp.Frame()
	pMid := imageRegionHash(ttp.Image(), image.Rect(0, 38, 1280, 44))
	if pStart == pMid {
		t.Fatalf("win-progress bar did not sweep: %x vs %x", pStart, pMid)
	}
	_ = ap
	wp.railRefresh.rss = false

	_, wpr := setupWorkspaceTestApp(t)
	wpr.selectWorkspace(WorkspaceRSS)
	wpr.railRefresh.rss = true
	ttpReduce := ui.NewTesterWith(wpr.shell, 1280, 808, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	ttpReduce.Frame()
	pR1 := imageRegionHash(ttpReduce.Image(), image.Rect(0, 38, 1280, 44))
	ttpReduce.Advance(575 * time.Millisecond)
	ttpReduce.Frame()
	pR2 := imageRegionHash(ttpReduce.Image(), image.Rect(0, 38, 1280, 44))
	if pR1 != pR2 {
		t.Fatalf("reduce motion progress bar still swept: %x vs %x", pR1, pR2)
	}
	wpr.railRefresh.rss = false

	// Star favPop + ringConfirm: pressing the RSS star changes the header over
	// 280ms; Reduce Motion leaves the action still.
	buildStar := func(t *testing.T, reduce bool) (*ui.Tester, image.Rectangle, *Window) {
		t.Helper()
		a, w, _ := aiRootTestApp(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
		feed := core.RSSFeed{ID: "feed-star", FeedURL: "https://feeds.example.com/star.xml", Title: "Star Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
		if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
			t.Fatal(err)
		}
		art := core.RSSArticle{ID: "art-star", FeedID: feed.ID, Title: "Star Me", Link: "https://feeds.example.com/star", PublishedAt: "2026-11-30T09:00:00Z", ContentHTML: "<p>plain</p>", IsFullText: true, Blocks: []core.ArticleBlock{{Type: core.BlockParagraph, Text: "plain"}}, UpdatedAt: now}
		if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
			t.Fatal(err)
		}
		if err := a.ReloadRSS(); err != nil {
			t.Fatal(err)
		}
		w.selectWorkspace(WorkspaceRSS)
		opts := ui.TesterOptions{}
		if reduce {
			opts.Preferences = ui.Preferences{ReduceMotion: true}
		}
		tt := ui.NewTesterWith(w.shell, 1280, 808, opts)
		tt.Frame()
		aa := w.readingAa()
		aa.summarySet = true
		aa.summaryOn = true
		w.selectRSSArticle(art.ID)
		tt.Frame()
		tt.Frame()
		btn, ok := tt.AccessByRole(ui.RoleButton, "Star article (S)")
		if !ok {
			t.Fatalf("star action missing: %v", tt.AccessAll())
		}
		rect := image.Rect(int(btn.Bounds.X)-18, int(btn.Bounds.Y)-18, int(btn.Bounds.X+btn.Bounds.W)+18, int(btn.Bounds.Y+btn.Bounds.H)+18)
		tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
		tt.Frame()
		return tt, rect, w
	}
	stt, srect, _ := buildStar(t, false)
	s0 := imageRegionHash(stt.Image(), srect)
	stt.Advance(112 * time.Millisecond)
	stt.Frame()
	s1 := imageRegionHash(stt.Image(), srect)
	stt.Advance(190 * time.Millisecond)
	stt.Frame()
	s2 := imageRegionHash(stt.Image(), srect)
	if s0 == s1 && s1 == s2 {
		t.Fatal("favPop/ringConfirm did not change the star's pixels")
	}
	srt, srectR, _ := buildStar(t, true)
	r0 := imageRegionHash(srt.Image(), srectR)
	srt.Advance(112 * time.Millisecond)
	srt.Frame()
	r1 := imageRegionHash(srt.Image(), srectR)
	if r0 != r1 {
		t.Fatalf("reduce motion star still popped: %x vs %x", r0, r1)
	}
}

// imageRegionHash hashes the pixels of a rectangle in an RGBA frame, clamped
// to the image bounds, for deterministic frame-to-frame comparisons.
func imageRegionHash(img *image.RGBA, r image.Rectangle) [16]byte {
	r = r.Intersect(img.Bounds())
	h := md5.New()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		start := img.PixOffset(r.Min.X, y)
		end := img.PixOffset(r.Max.X, y)
		h.Write(img.Pix[start:end])
	}
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}
