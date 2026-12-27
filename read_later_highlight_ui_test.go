package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

func TestReadLaterHighlightAppPublishesSyncAndTombstone(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)
	now := time.UnixMilli(1_700_000_000_000)
	a.now = func() time.Time { return now }

	item, err := a.AddReadLaterLink("https://example.com/essay")
	if err != nil {
		t.Fatal(err)
	}
	h, err := a.SaveReadLaterHighlight(item.ID, []core.ReadLaterHighlightRange{{Block: 0, Start: 4, End: 9}}, "quick", "")
	if err != nil {
		t.Fatal(err)
	}
	if h.Color != "yellow" || len(a.ReadLaterHighlightsFor(item.ID)) != 1 {
		t.Fatalf("saved highlight = %+v live=%+v", h, a.ReadLaterHighlightsFor(item.ID))
	}
	peer, err := core.LoadSyncWithConflicts(syncPath, "device-phone")
	if err != nil {
		t.Fatal(err)
	}
	if peer.ReadLater == nil {
		t.Fatal("sync file has no read-later section")
	}
	rec, ok := peer.ReadLater.Highlights[h.ID]
	if !ok || rec.Deleted || rec.Quote != "quick" || len(rec.Ranges) != 1 {
		t.Fatalf("peer highlight record = %+v ok=%v", rec, ok)
	}

	now = now.Add(time.Second)
	if err := a.DeleteReadLaterHighlight(h.ID); err != nil {
		t.Fatal(err)
	}
	if len(a.ReadLaterHighlightsFor(item.ID)) != 0 {
		t.Fatal("deleted highlight still live in memory")
	}
	peer, err = core.LoadSyncWithConflicts(syncPath, "device-phone")
	if err != nil {
		t.Fatal(err)
	}
	rec = peer.ReadLater.Highlights[h.ID]
	if !rec.Deleted || rec.DeletedAt == 0 {
		t.Fatalf("peer should see the tombstone, got %+v", rec)
	}
}

func TestReadLaterReaderDrawsOutlineRailAndHighlightSpans(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	item, err := a.AddReadLaterLink("https://example.com/reading-test")
	if err != nil {
		t.Fatal(err)
	}
	blocks := []core.ArticleBlock{
		{Type: core.BlockHeading, Level: 1, Text: "Opening Heading"},
		{Type: core.BlockParagraph, Text: "The quick brown fox jumps over the lazy dog."},
		{Type: core.BlockHeading, Level: 2, Text: "Second Section"},
		{Type: core.BlockParagraph, Text: "A second paragraph completes the saved article body."},
	}
	ex := core.ReadLaterExtraction{
		ItemID:        item.ID,
		URL:           item.URL,
		Title:         "Reading Test",
		SanitizedHTML: "<h1>Opening Heading</h1><p>The quick brown fox jumps over the lazy dog.</p><h2>Second Section</h2><p>A second paragraph completes the saved article body.</p>",
		Blocks:        blocks,
		WordCount:     15,
		FetchedAt:     time.Now().UnixMilli(),
	}
	if err := a.Store.SaveReadLaterExtraction(ctx, ex); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveReadLaterHighlight(item.ID, []core.ReadLaterHighlightRange{{Block: 1, Start: 4, End: 9}}, "quick", "yellow"); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceReadLater)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	for _, want := range []string{"Opening Heading", "Second Section", "The quick brown fox jumps over the lazy dog."} {
		if !tt.HasText(want) {
			t.Fatalf("reader missing %q; texts=%v", want, tt.Texts())
		}
	}
	// Both rails sit a clear gap inside the reading pane's edges.
	body, ok := tt.AccessByRole(ui.RoleGroup, "Article body")
	if !ok {
		t.Fatal("the read later body has no accessible group")
	}
	outlineRail, ok := tt.AccessByRole(ui.RoleGroup, readLaterOutlineLabel(false))
	if !ok {
		t.Fatal("the read later outline rail has no accessible group")
	}
	highlightRail, ok := tt.AccessByRole(ui.RoleGroup, readLaterHighlightRailLabel(false))
	if !ok {
		t.Fatal("the read later highlight rail has no accessible group")
	}
	if got := highlightRail.Bounds.X; got != body.Bounds.X+readLaterRailEdgeGap {
		t.Fatalf("the highlight rail starts at %v, want %v pt inside the body's left edge %v",
			got, readLaterRailEdgeGap, body.Bounds.X)
	}
	if img := tt.Image(); img != nil {
		if want := float32(img.Bounds().Dx()) - readLaterRailEdgeGap; outlineRail.Bounds.X+outlineRail.Bounds.W != want {
			t.Fatalf("the outline rail ends at %v, want %v (%v pt inside the pane's right edge)",
				outlineRail.Bounds.X+outlineRail.Bounds.W, want, readLaterRailEdgeGap)
		}
	}
	// The outline includes level-1 headings, not just the RSS parser's level-2.
	exLoaded := w.readLater.loaded[item.ID]
	if exLoaded == nil {
		t.Fatal("reader did not record the loaded extraction")
	}
	outline := readLaterOutlineSections(exLoaded.Blocks)
	if len(outline) != 2 || outline[0].Heading != "Opening Heading" || outline[1].Heading != "Second Section" {
		t.Fatalf("outline = %+v, want both h1 and h2", outline)
	}
	// Highlight runs keep their owner so a painted passage can be clicked off.
	runs := readLaterHighlightRuns("The quick fox", []core.ReadLaterHighlight{
		{ID: "hl:1", Ranges: []core.ReadLaterHighlightRange{{Block: 0, Start: 4, End: 9}}},
	}, 0)
	if len(runs) != 3 || runs[0].Text != "The " || runs[1].Text != "quick" || runs[1].HighlightID != "hl:1" || runs[2].Text != " fox" {
		t.Fatalf("runs = %+v", runs)
	}
	// The right rail marks the highlight in bright yellow.
	tokens := mui.NewTokens(ui.LightTheme(), false)
	if readLaterHighlightMark(tokens) == (ui.Color{}) {
		t.Fatal("highlight rail mark colour is empty")
	}
	// Clicking the highlighted words removes the highlight again.
	if len(a.ReadLaterHighlightsFor(item.ID)) != 1 {
		t.Fatalf("highlights before click = %+v", a.ReadLaterHighlightsFor(item.ID))
	}
	quick, ok := tt.Find("quick")
	if !ok {
		t.Fatalf("highlighted run has no clickable box; texts=%v", tt.Texts())
	}
	tt.ClickAt(quick.X+quick.W/2, quick.Y+quick.H/2)
	tt.Frame()
	if got := a.ReadLaterHighlightsFor(item.ID); len(got) != 0 {
		t.Fatalf("clicking a highlighted run left highlights: %+v", got)
	}
}

func TestReadLaterHighlightAnchorsFollowBlocks(t *testing.T) {
	highlights := []core.ReadLaterHighlight{
		{ID: "hl:1", ItemID: "it", Ranges: []core.ReadLaterHighlightRange{{Block: 1, Start: 0, End: 3}}, Quote: "first", UpdatedAt: 10},
		{ID: "hl:2", ItemID: "it", Ranges: []core.ReadLaterHighlightRange{{Block: 3, Start: 0, End: 4}}, Quote: "second", UpdatedAt: 10},
	}
	blocks := []core.ArticleBlock{{}, {}, {}, {}}
	bounds := []ui.Rect{{Y: 0, H: 20}, {Y: 20, H: 40}, {Y: 120, H: 20}, {Y: 200, H: 60}}
	viewport := ui.Rect{Y: 0, H: 200}
	anchors := readLaterHighlightAnchors(highlights, blocks, bounds, viewport, 0)
	if len(anchors) != 2 {
		t.Fatalf("anchors = %+v, want 2", anchors)
	}
	if anchors[0].Fraction <= 0 || anchors[0].Fraction >= 1 || anchors[1].Fraction <= anchors[0].Fraction {
		t.Fatalf("anchor fractions out of order: %+v", anchors)
	}
}

func TestCaptureReadLaterSelectionBuildsRangesAndDismisses(t *testing.T) {
	w := &Window{}
	w.readLater.pendingRanges = nil
	// Two paragraphs selected across blocks: block 0 chars 4..9 and block 1 chars 0..5.
	sel := []ui.SelectedText{
		{ID: 11, Text: "The quick fox", Start: 4, End: 9},
		{ID: 22, Text: "jumps over", Start: 0, End: 5},
	}
	w.captureReadLaterSelection("item-1", sel, map[uint64]int{11: 0, 22: 1})
	if w.readLater.pendingItem != "item-1" || len(w.readLater.pendingRanges) != 2 {
		t.Fatalf("pending = %+v", w.readLater.pendingRanges)
	}
	if w.readLater.pendingRanges[0] != (core.ReadLaterHighlightRange{Block: 0, Start: 4, End: 9}) ||
		w.readLater.pendingRanges[1] != (core.ReadLaterHighlightRange{Block: 1, Start: 0, End: 5}) {
		t.Fatalf("ranges = %+v", w.readLater.pendingRanges)
	}
	if w.readLater.pendingQuote != "quick\njumps" {
		t.Fatalf("quote = %q, want %q", w.readLater.pendingQuote, "quick\njumps")
	}
	// An unknown paragraph id is ignored rather than shifting block offsets.
	w.readLater.pendingRanges = nil
	w.captureReadLaterSelection("item-1", []ui.SelectedText{{ID: 99, Text: "ignored", Start: 0, End: 5}}, map[uint64]int{11: 0})
	if len(w.readLater.pendingRanges) != 0 {
		t.Fatalf("unknown id produced ranges: %+v", w.readLater.pendingRanges)
	}
	// Cancelling dismisses the same selection until it changes.
	w.captureReadLaterSelection("item-1", sel, map[uint64]int{11: 0, 22: 1})
	sig := readLaterSelectionSignature("item-1", w.readLater.pendingRanges)
	w.readLater.dismissedSelection = sig
	w.readLater.pendingRanges = nil
	w.captureReadLaterSelection("item-1", sel, map[uint64]int{11: 0, 22: 1})
	if len(w.readLater.pendingRanges) != 0 {
		t.Fatal("dismissed selection was offered again")
	}
	// Clearing the selection resets the dismissal and removes the pending pill.
	w.readLater.pendingItem = "item-1"
	w.readLater.pendingRanges = []core.ReadLaterHighlightRange{{Block: 0, Start: 4, End: 9}}
	w.readLater.pendingQuote = "quick"
	w.captureReadLaterSelection("item-1", nil, map[uint64]int{11: 0, 22: 1})
	if w.readLater.dismissedSelection != "" {
		t.Fatal("empty selection did not clear dismissal")
	}
	if w.readLater.pendingItem != "" || len(w.readLater.pendingRanges) != 0 || w.readLater.pendingQuote != "" {
		t.Fatalf("empty selection left pending pill state: %+v", w.readLater)
	}
}

// Intent: pin Read Later reader topbar and dual-tick rail geometry to the
// folio-macos-clean.html prototype values (.reader-topbar, .mac-rail-preview,
// .mac-tick-btn.is-hl).
func TestReadLaterPrototypeGeometry(t *testing.T) {
	if readLaterHeaderHeight != 42 {
		t.Fatalf("readLaterHeaderHeight = %v, want 42", readLaterHeaderHeight)
	}
	if readLaterPreviewWidth != 230 {
		t.Fatalf("readLaterPreviewWidth = %v, want 230", readLaterPreviewWidth)
	}
	if readLaterHighlightTickW != 13 || readLaterHighlightTickH != 2 {
		t.Fatalf("readLaterHighlightTick = %vx%v, want 13x2", readLaterHighlightTickW, readLaterHighlightTickH)
	}
}
