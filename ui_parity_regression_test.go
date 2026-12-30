package main

import (
	"context"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// TestReaderProgressTickRailMatchesPrototypeGeometry pins the round-2 miss:
// both readers draw a 2 px, 0.28-opacity left rail with 9 ticks in a 108 pt
// track centered at 56% of the viewport, highlight ticks 13 px wide in amber
// (#e0aa06), inactive ticks 8 px, and no full-height vertical rule. The render
// test scans painted pixels so a regression that drops ticks, draws a full
// rule, moves the rail, or changes tick widths fails even if the layout box
// stays present.
func TestReaderProgressTickRailMatchesPrototypeGeometry(t *testing.T) {
	if progressTickCount != 9 {
		t.Fatalf("progressTickCount = %d, want 9", progressTickCount)
	}
	if progressTickTrackH != 108 || progressTickWidth != 8 || progressTickHLW != 13 ||
		progressTickHoverW != 18 || progressTickH != 2 || progressTickMatch != 0.08 {
		t.Fatalf("tick rail constants drifted: track=%v width=%v hl=%v hover=%v h=%v match=%v",
			progressTickTrackH, progressTickWidth, progressTickHLW, progressTickHoverW, progressTickH, progressTickMatch)
	}
	for _, tc := range []struct {
		frac, hl float32
		want     bool
	}{
		{0, 0, true},
		{0, 0.07, true},
		{0, 0.09, false},
		{0.5, 0.43, true},
		{0.5, 0.57, true},
		{0.5, 0.59, false},
		{0.25, 0.31, true},
		{0.25, 0.35, false},
		{0.75, 0.69, true},
	} {
		if got := progressTickHasHighlight([]float32{tc.hl}, tc.frac); got != tc.want {
			t.Errorf("progressTickHasHighlight(%v, %v) = %v, want %v", tc.hl, tc.frac, got, tc.want)
		}
	}
	if progressTickHasHighlight(nil, 0.5) {
		t.Fatal("no highlights must not light a tick")
	}

	w := &Window{}
	tokens := mui.NewTokens(ui.LightTheme(), false)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("rail-test-surface")).Width(300).Height(400).Fill().Background(ui.Hex("#f5f5f3")).Children(func() {
			w.readerProgressTickRail(c, tokens, "parity-tick-rail", nil, []float32{0.5}, false)
		})
	}, 300, 400)
	tt.Frame()
	railNode, ok := tt.AccessByRole(ui.RoleGroup, "Progress & Highlights")
	if !ok {
		t.Fatal("left tick rail has no accessible group")
	}
	rail := railNode.Bounds
	if rail.W != 24 {
		t.Fatalf("tick rail width = %v, want 24", rail.W)
	}
	if math.Abs(float64(rail.X-10)) > 0.01 {
		t.Fatalf("tick rail X = %v, want 10 pt inset", rail.X)
	}
	clusters := scanTickClusters(t, tt.Image(), rail)
	if len(clusters) != 9 {
		t.Fatalf("painted %d tick clusters, want 9: %+v", len(clusters), clusters)
	}
	top := rail.Y + rail.H*0.56 - progressTickTrackH/2
	if math.Abs(float64(clusters[0].center()-top)) > 2 {
		t.Fatalf("first tick center = %v, want track top %v", clusters[0].center(), top)
	}
	if span := clusters[8].center() - clusters[0].center(); math.Abs(float64(span-progressTickTrackH)) > 2 {
		t.Fatalf("tick track span = %v, want %v", span, progressTickTrackH)
	}
	for i, cluster := range clusters {
		wantWidth := 8
		if i == 4 {
			wantWidth = 13
		}
		if cluster.maxWidth < wantWidth-1 || cluster.maxWidth > wantWidth+1 {
			t.Fatalf("tick %d painted width = %d, want %d (cluster %+v)", i, cluster.maxWidth, wantWidth, cluster)
		}
	}
}

func TestRSSReaderDrawsLeftProgressTickRail(t *testing.T) {
	_, w, tt := rssReaderTestWindow(t)
	openRSSReaderTickArticle(t, tt)
	body, ok := tt.AccessByRole(ui.RoleGroup, "Article body")
	if !ok {
		t.Fatal("RSS article body has no accessible group")
	}
	railNode, ok := tt.AccessByRole(ui.RoleGroup, "Progress & Highlights")
	if !ok {
		t.Fatal("RSS reader draws no left progress & highlights rail")
	}
	if railNode.Bounds.X != body.Bounds.X+10 {
		t.Fatalf("RSS left rail X = %v, want 10 pt inside body left %v", railNode.Bounds.X, body.Bounds.X)
	}
	if railNode.Bounds.W != 24 {
		t.Fatalf("RSS left rail width = %v, want 24", railNode.Bounds.W)
	}
	clusters := scanTickClusters(t, tt.Image(), railNode.Bounds)
	if len(clusters) != 9 {
		t.Fatalf("RSS left rail painted %d ticks, want 9: %+v", len(clusters), clusters)
	}
	// The current reading position is the one tick the prototype allows to be
	// active (17 px accent). Every other tick rests at 8 px.
	activeIdx := -1
	if w.rssReader.scroll.MaxY > 0 {
		frac := clamp(w.rssReader.scroll.Y/w.rssReader.scroll.MaxY, 0, 1)
		activeIdx = int(math.Round(float64(frac * float32(progressTickCount-1))))
	}
	for i, cluster := range clusters {
		if i == activeIdx {
			if cluster.maxWidth < 16 || cluster.maxWidth > 18 {
				t.Fatalf("RSS active tick %d width = %d, want 17 (cluster %+v)", i, cluster.maxWidth, cluster)
			}
			continue
		}
		if cluster.maxWidth < 7 || cluster.maxWidth > 9 {
			t.Fatalf("RSS resting tick %d width = %d, want 8 (cluster %+v)", i, cluster.maxWidth, cluster)
		}
	}
}

func openParityReadLaterReader(t *testing.T, blocks []core.ArticleBlock, highlight *core.ReadLaterHighlightRange) (*App, *Window, *ui.Tester) {
	t.Helper()
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	item, err := a.AddReadLaterLink("https://example.com/parity-reading")
	if err != nil {
		t.Fatal(err)
	}
	ex := core.ReadLaterExtraction{
		ItemID:        item.ID,
		URL:           item.URL,
		Title:         "Parity Reading Test",
		SanitizedHTML: "<p>Parity fixture body.</p>",
		Blocks:        blocks,
		WordCount:     120,
		FetchedAt:     time.Now().UnixMilli(),
	}
	if err := a.Store.SaveReadLaterExtraction(ctx, ex); err != nil {
		t.Fatal(err)
	}
	if highlight != nil {
		if _, err := a.SaveReadLaterHighlight(item.ID, []core.ReadLaterHighlightRange{*highlight}, "quick", "yellow"); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceReadLater)
	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	tt.Frame()
	return a, w, tt
}

func longParityBlocks(count int) []core.ArticleBlock {
	blocks := make([]core.ArticleBlock, 0, count)
	blocks = append(blocks, core.ArticleBlock{Type: core.BlockHeading, Level: 1, Text: "Opening Heading"})
	for i := 0; i < count; i++ {
		blocks = append(blocks, core.ArticleBlock{
			Type: core.BlockParagraph,
			Text: "Paragraph body text that gives the reader enough vertical content to scroll and anchor highlights.",
		})
	}
	return blocks
}

func TestReadLaterReaderDrawsLeftProgressTickRailAndHeaderLayout(t *testing.T) {
	blocks := longParityBlocks(36)
	_, w, tt := openParityReadLaterReader(t, blocks, &core.ReadLaterHighlightRange{Block: 2, Start: 0, End: 12})

	body, ok := tt.AccessByRole(ui.RoleGroup, "Article body")
	if !ok {
		t.Fatal("read later body has no accessible group")
	}
	railNode, ok := tt.AccessByRole(ui.RoleGroup, "Progress & Highlights")
	if !ok {
		t.Fatal("read later reader draws no left progress & highlights rail")
	}
	if railNode.Bounds.X != body.Bounds.X+10 {
		t.Fatalf("left rail X = %v, want body left %v + 10", railNode.Bounds.X, body.Bounds.X)
	}
	if railNode.Bounds.W != 24 {
		t.Fatalf("left rail width = %v, want 24", railNode.Bounds.W)
	}
	clusters := scanTickClusters(t, tt.Image(), railNode.Bounds)
	if len(clusters) != 9 {
		t.Fatalf("read later left rail painted %d ticks, want 9: %+v", len(clusters), clusters)
	}
	highlighted := 0
	for i, cluster := range clusters {
		if cluster.maxWidth >= 12 && cluster.maxWidth <= 14 {
			highlighted++
		}
		if cluster.maxWidth < 7 {
			t.Fatalf("read later tick %d painted only %d px wide (cluster %+v)", i, cluster.maxWidth, cluster)
		}
	}
	if highlighted == 0 {
		t.Fatalf("saved highlight painted no 13 px amber tick: %+v", clusters)
	}

	// Header layout: 42 pt bar, actions on the left, metadata centered,
	// maximize on the right, and toggle labels for maximize/restore.
	headerNode, ok := tt.AccessByRole(ui.RoleToolbar, "Article actions")
	if !ok {
		t.Fatal("read later reader header has no toolbar")
	}
	header := headerNode.Bounds
	if math.Abs(float64(header.H-readLaterHeaderHeight)) > 0.5 {
		t.Fatalf("reader header height = %v, want %v", header.H, readLaterHeaderHeight)
	}
	findInHeader := func(name string) (ui.Rect, bool) {
		for _, info := range tt.AccessAll() {
			if info.Name == name && info.Bounds.X >= header.X && info.Bounds.X < header.X+header.W &&
				info.Bounds.Y >= header.Y && info.Bounds.Y < header.Y+header.H && info.Bounds.H > 0 {
				return info.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	left, ok := findInHeader("Star")
	if !ok {
		t.Fatalf("header missing Star action; accessible names in header: %v", namesInRect(tt, header))
	}
	maximize, ok := findInHeader("Maximize reading")
	if !ok {
		t.Fatalf("header missing Maximize reading action; accessible names in header: %v", namesInRect(tt, header))
	}
	if left.X >= header.X+header.W/2 {
		t.Fatalf("Star action at X=%v sits in the right half of header %v", left.X, header)
	}
	if maximize.X <= header.X+header.W/2 {
		t.Fatalf("Maximize action at X=%v sits in the left half of header %v", maximize.X, header)
	}
	for _, name := range []string{"Open in Browser", "Refetch", "Delete"} {
		if _, ok := findInHeader(name); !ok {
			t.Fatalf("header missing %q action; names=%v", name, namesInRect(tt, header))
		}
	}
	// Metadata center text is reachable through the header's child nodes.
	foundMeta := false
	for _, info := range tt.AccessAll() {
		if strings.Contains(info.Name, "example.com") && info.Bounds.X >= header.X && info.Bounds.X < header.X+header.W &&
			info.Bounds.Y >= header.Y && info.Bounds.Y < header.Y+header.H {
			foundMeta = true
			break
		}
	}
	if !foundMeta {
		t.Fatalf("header missing centered host metadata; names=%v", namesInRect(tt, header))
	}

	// Maximize toggles its label and state through the actual button click.
	maxCenter := maximize
	tt.ClickAt(maxCenter.X+maxCenter.W/2, maxCenter.Y+maxCenter.H/2)
	tt.Frame()
	tt.Frame()
	if !w.readLater.maximized {
		t.Fatal("clicking Maximize reading did not maximize the reader")
	}
	if _, ok := findInHeader("Exit maximize"); !ok {
		t.Fatalf("maximized header missing Exit maximize; names=%v", namesInHeader(t, tt))
	}
	restore, ok := findInHeader("Exit maximize")
	if !ok {
		t.Fatal("missing restore button")
	}
	tt.ClickAt(restore.X+restore.W/2, restore.Y+restore.H/2)
	tt.Frame()
	tt.Frame()
	if w.readLater.maximized {
		t.Fatal("clicking Exit maximize did not restore the reader")
	}
	if _, ok := findInHeader("Maximize reading"); !ok {
		t.Fatal("restored header missing Maximize reading")
	}
}

func namesInRect(tt *ui.Tester, rect ui.Rect) []string {
	out := []string{}
	for _, info := range tt.AccessAll() {
		if info.Bounds.X >= rect.X && info.Bounds.X < rect.X+rect.W &&
			info.Bounds.Y >= rect.Y && info.Bounds.Y < rect.Y+rect.H && info.Name != "" {
			out = append(out, info.Name)
		}
	}
	return out
}

func namesInHeader(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	headerNode, ok := tt.AccessByRole(ui.RoleToolbar, "Article actions")
	if !ok {
		return nil
	}
	return namesInRect(tt, headerNode.Bounds)
}

// TestReadLaterHeaderAutoHideAndPeekRules pins the round-2 hiding behavior:
// downward scrolling past the threshold hides the reader header, scrolling
// back up reveals it, reaching the top resets it, and the top peek band
// temporarily reveals it while hidden.
func TestReadLaterHeaderAutoHideAndPeekRules(t *testing.T) {
	cases := []struct {
		name     string
		scrollY  float32
		lastY    float32
		hidden   bool
		wantHide bool
		wantLast float32
	}{
		{"negative clamps to top", -20, 80, true, false, 0},
		{"top reset reveals", 12, 80, true, false, 12},
		{"down past threshold hides", 45, 10, false, true, 45},
		{"down within top band stays visible", 40, 10, false, false, 10},
		{"down exactly threshold does not hide", 60, 44, false, false, 44},
		{"down above threshold hides", 61, 44, false, true, 61},
		{"up small delta keeps hidden", 91, 100, true, true, 100},
		{"up exactly show delta keeps hidden", 90, 100, true, true, 100},
		{"up past show delta reveals", 89, 100, true, false, 89},
		{"hidden downward tracks new bottom", 130, 100, true, true, 130},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hidden, last := updateReadLaterHeaderVisibility(tc.scrollY, tc.lastY, tc.hidden)
			if hidden != tc.wantHide || last != tc.wantLast {
				t.Fatalf("updateReadLaterHeaderVisibility(%v,%v,%v) = (%v,%v), want (%v,%v)",
					tc.scrollY, tc.lastY, tc.hidden, hidden, last, tc.wantHide, tc.wantLast)
			}
		})
	}
	peekCases := []struct {
		name            string
		hidden, peeking bool
		inside          bool
		pointerY        float32
		wantPeek        bool
	}{
		{"visible header never peeks", false, false, true, 4, false},
		{"hidden pointer enters peek zone", true, false, true, readLaterHeaderPeekZone, true},
		{"hidden pointer just below peek zone", true, false, true, readLaterHeaderPeekZone + 0.5, false},
		{"hidden pointer outside pane", true, false, false, 4, false},
		{"peeking stays within header height", true, true, true, readLaterHeaderHeight, true},
		{"peeking leaves header height", true, true, true, readLaterHeaderHeight + 1, false},
		{"peeking pointer outside pane resets", true, true, false, 4, false},
	}
	for _, tc := range peekCases {
		t.Run(tc.name, func(t *testing.T) {
			got := updateReadLaterHeaderPeek(tc.hidden, tc.peeking, tc.inside, tc.pointerY)
			if got != tc.wantPeek {
				t.Fatalf("updateReadLaterHeaderPeek(%v,%v,%v,%v) = %v, want %v",
					tc.hidden, tc.peeking, tc.inside, tc.pointerY, got, tc.wantPeek)
			}
		})
	}
}

func TestReadLaterReaderHeaderHidesOnScrollAndReturnsOnUp(t *testing.T) {
	blocks := longParityBlocks(48)
	_, w, tt := openParityReadLaterReader(t, blocks, nil)
	restHeader, ok := tt.AccessByRole(ui.RoleToolbar, "Article actions")
	if !ok {
		t.Fatal("reader header missing at rest")
	}
	peekX := restHeader.Bounds.X + restHeader.Bounds.W/2
	peekY := restHeader.Bounds.Y + 6
	if w.readLater.bodyScroll.MaxY <= 100 {
		t.Fatalf("fixture article cannot scroll enough: MaxY=%v", w.readLater.bodyScroll.MaxY)
	}
	w.readLater.bodyScroll.Y = 200
	tt.Frame()
	tt.Frame()
	if !w.readLater.headerHidden {
		t.Fatalf("scrolling down to 200 did not hide header (lastY=%v)", w.readLater.headerLastScrollY)
	}
	if _, ok := tt.AccessByRole(ui.RoleToolbar, "Article actions"); ok {
		t.Fatal("reader header still present while it is auto-hidden")
	}
	// Peek: pointer near the top edge while hidden reveals the header.
	tt.Move(peekX, peekY)
	tt.Frame()
	tt.Frame()
	if !w.readLater.headerPeek {
		t.Fatal("pointer in top peek zone did not reveal hidden header")
	}
	if _, ok := tt.AccessByRole(ui.RoleToolbar, "Article actions"); !ok {
		t.Fatal("peeking header did not rebuild the header bar")
	}
	tt.Move(peekX, restHeader.Bounds.Y+200)
	tt.Frame()
	if w.readLater.headerPeek {
		t.Fatal("pointer leaving header height did not end peek")
	}
	w.readLater.bodyScroll.Y = 120
	tt.Frame()
	tt.Frame()
	if w.readLater.headerHidden {
		t.Fatalf("scrolling back up did not reveal header (lastY=%v)", w.readLater.headerLastScrollY)
	}
	if _, ok := tt.AccessByRole(ui.RoleToolbar, "Article actions"); !ok {
		t.Fatal("header did not return after scrolling up")
	}
	w.readLater.bodyScroll.Y = 0
	tt.Frame()
	tt.Frame()
	if w.readLater.headerHidden || w.readLater.headerLastScrollY != 0 {
		t.Fatalf("scroll returning to top left hidden=%v lastY=%v", w.readLater.headerHidden, w.readLater.headerLastScrollY)
	}
}

type tickCluster struct {
	y0, y1   int
	minX     int
	maxX     int
	maxWidth int
}

func (c tickCluster) center() float32 {
	return (float32(c.y0) + float32(c.y1)) / 2
}

// scanTickClusters finds painted tick rows inside rail and groups adjacent
// rows into marks. It uses a modest colour-distance threshold so the resting
// 0.28-opacity rail still registers while a missing or full-height rule does
// not look like 9 separate marks.
func scanTickClusters(t *testing.T, img image.Image, rail ui.Rect) []tickCluster {
	t.Helper()
	if img == nil {
		t.Fatal("tester rendered no image")
	}
	bounds := img.Bounds()
	bgX := int(math.Round(float64(rail.X + rail.W - 2)))
	bgY := int(math.Round(float64(rail.Y + 4)))
	if bgX < bounds.Min.X || bgX >= bounds.Max.X || bgY < bounds.Min.Y || bgY >= bounds.Max.Y {
		t.Fatalf("rail bounds %v fall outside image %v", rail, bounds)
	}
	bgR, bgG, bgB, _ := img.At(bgX, bgY).RGBA()
	x0 := int(math.Round(float64(rail.X)))
	x1 := int(math.Round(float64(rail.X + rail.W)))
	if x1 > bounds.Max.X {
		x1 = bounds.Max.X
	}
	y0 := int(math.Round(float64(rail.Y)))
	y1 := int(math.Round(float64(rail.Y + rail.H)))
	if y1 > bounds.Max.Y {
		y1 = bounds.Max.Y
	}
	clusters := []tickCluster{}
	activeRows := []struct{ y, firstX, lastX, count int }{}
	for y := y0; y < y1; y++ {
		first, last, count := -1, -1, 0
		for x := x0; x < x1; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			diff := pixelAbsDiff(r, bgR) + pixelAbsDiff(g, bgG) + pixelAbsDiff(b, bgB)
			if diff > 12*257 {
				if first < 0 {
					first = x
				}
				last = x
				count++
			}
		}
		if count > 0 {
			activeRows = append(activeRows, struct{ y, firstX, lastX, count int }{y, first, last, count})
		}
	}
	for _, row := range activeRows {
		if len(clusters) > 0 && row.y <= clusters[len(clusters)-1].y1+1 {
			c := &clusters[len(clusters)-1]
			c.y1 = row.y
			if row.firstX < c.minX {
				c.minX = row.firstX
			}
			if row.lastX > c.maxX {
				c.maxX = row.lastX
			}
			if row.count > c.maxWidth {
				c.maxWidth = row.count
			}
			continue
		}
		clusters = append(clusters, tickCluster{
			y0: row.y, y1: row.y, minX: row.firstX, maxX: row.lastX, maxWidth: row.count,
		})
	}
	// A full-height vertical rule merges every row into one cluster; that will
	// fail the 9-cluster assertion above rather than being split by small gaps.
	return clusters
}

func pixelAbsDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
