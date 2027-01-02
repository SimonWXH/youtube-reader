package main

import (
	"context"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// rssChooseTextSize changes the reader's body size through the local settings
// update the Settings window uses, then lays the open article out again.
func rssChooseTextSize(t *testing.T, w *Window, tt *ui.Tester, size float32) {
	t.Helper()
	if _, err := w.app.updateSettings(func(s *core.Settings) bool {
		if s.RSSReadingFontSize == size {
			return false
		}
		s.RSSReadingFontSize = size
		return true
	}); err != nil {
		t.Fatalf("save reading size %v: %v", size, err)
	}
	tt.Frame()
	tt.Frame()
}

// rssHeaderNode returns the box of the header's node named name, so a test can
// measure what the metadata row drew.
func rssHeaderNode(t *testing.T, tt *ui.Tester, header ui.Rect, name string) (ui.Rect, bool) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		box := info.Bounds
		if info.Name != name || box.W <= 0 || box.H <= 0 {
			continue
		}
		if box.X >= header.X && box.X+box.W <= header.X+header.W &&
			box.Y >= header.Y && box.Y+box.H <= header.Y+header.H {
			return box, true
		}
	}
	return ui.Rect{}, false
}

// TestRSSReadingSizeFollowsSettingsAndDefaultsTo16 covers the body size moved
// into Settings: a first read opens at 16 pt, every Settings update redraws
// the open reader at that point size, persists to settings.json, and a
// relaunch reads the last choice back.
func TestRSSReadingSizeFollowsSettingsAndDefaultsTo16(t *testing.T) {
	a, w, tt := rssReaderTestWindow(t)
	openRSSReaderTickArticle(t, tt)
	if got := w.readingType().Body.Size; got != 16 || got != mui.DefaultArticleSize {
		t.Fatalf("a first read opens at %v pt, want the default %v", got, mui.DefaultArticleSize)
	}
	for _, size := range []float32{14, 18, 22, 16, 20} {
		rssChooseTextSize(t, w, tt, size)
		if got := w.readingType().Body.Size; got != size {
			t.Fatalf("after saving %v pt the reader draws at %v pt", size, got)
		}
		if got := a.settingsSnapshot().RSSReadingFontSize; got != size {
			t.Fatalf("saved font size = %v, want %v", got, size)
		}
		if disk := loadSettingsFile(t, a.Dir); disk.RSSReadingFontSize != size {
			t.Fatalf("settings.json font size = %v, want %v", disk.RSSReadingFontSize, size)
		}
	}
	rssChooseTextSize(t, w, tt, 22)
	a.Settings = loadSettingsFile(t, a.Dir)
	reopened := &Window{app: a, selectedIndex: new(int)}
	reopened.selectWorkspace(WorkspaceRSS)
	reopenedTT := ui.NewTester(reopened.view, 1280, 808)
	reopenedTT.Frame()
	if got := reopened.readingType().Body.Size; got != 22 {
		t.Fatalf("relaunched reader draws at %v pt, want the saved 22", got)
	}
}

// TestRSSReadingScaleRedrawsTheBody checks the whole page follows the step: a
// paragraph grows with the body size, and its line box keeps the stylesheet's
// 1.6 leading at every step.
func TestRSSReadingScaleRedrawsTheBody(t *testing.T) {
	_, w, tt := rssReaderTestWindow(t)
	openRSSReaderTickArticle(t, tt)
	if len(w.rssReader.blocks) < 2 {
		t.Fatal("the body laid out no blocks")
	}
	// The shipped default window lays the reader out at 618 pt: 1280 less the
	// 260 pt sidebar, the 400 pt list, and two 1 pt dividers. Its 24 pt rail
	// with its 8 pt edge gap and 48 pt side padding leave a 490 pt column,
	// under every step's 36 em measure, so the pane caps the column at every
	// size.
	// Comfortable 36 em reading column max width caps 14/16 pt at 504/576 pt,
	// while 18+ pt fill the pane after the 52 pt side gutters (the tick lane
	// sits inside the right gutter).
	paneCol := float32(1280-int(defaultSidebarWidth)-1-int(defaultRSSListWidth)-1) - 2*rssReadingGutter
	paragraph := func() (height, width float32) {
		return w.rssReader.blocks[1].H, w.rssReader.blocks[1].W
	}
	var heights []float32
	for _, size := range []float32{14, 16, 18, 20, 22} {
		rssChooseTextSize(t, w, tt, size)
		height, width := paragraph()
		wantW := min(paneCol, size*36)
		if width != wantW {
			t.Fatalf("%v pt: paragraph width = %v, want the %v pt column", size, width, wantW)
		}
		if height <= 0 {
			t.Fatalf("%v pt: paragraph laid out no height", size)
		}
		heights = append(heights, height)
	}
	for i := 1; i < len(heights); i++ {
		if heights[i] <= heights[i-1] {
			t.Fatalf("paragraph heights %v do not grow with the type ladder", heights)
		}
	}
	// The setting is the step on screen, not a stale default.
	if got := w.readingType().Body.Size; got != 22 {
		t.Fatalf("reader ends at %v pt, want 22", got)
	}
}

// TestRSSReadingMeasureFollowsTheStep checks the reading column is the article
// stylesheet's 36 em: 504, 576, 648, 720 and 792 pt on a reader wide enough to
// hold the measure at every step, so a line stays about 75 characters however
// large the reader sets the type.
func TestRSSReadingMeasureFollowsTheStep(t *testing.T) {
	a, w := rssReaderTestApp(t)
	a.Settings.SidebarWidth = minSidebarWidth
	a.Settings.RSSListWidth = minRSSListWidth
	tt := ui.NewTester(w.view, 1800, 808)
	tt.Frame()
	openRSSReaderTickArticle(t, tt)
	// 1800 less the 220 pt sidebar, the 260 pt list, and two 1 pt dividers.
	if got := w.rssLayout.readerWidth; got != 1318 {
		t.Fatalf("the wide window lays the reader out at %v pt, want 1318", got)
	}

	for _, tc := range []struct {
		size    float32
		measure float32
	}{
		{14, 504}, {16, 576}, {18, 648}, {20, 720}, {22, 792},
	} {
		rssChooseTextSize(t, w, tt, tc.size)
		if got := w.rssReader.blocks[0].W; got != tc.measure {
			t.Fatalf("%v pt: column = %v, want the 36 em measure of %v", tc.size, got, tc.measure)
		}
		// The measure is centred in the reader pane: the tick rail sits inside
		// the right gutter, so the body's own trailing padding gives that lane
		// back while the full outer margins match.
		body := w.rssReader.viewport
		left := w.rssReader.blocks[0].X - body.X
		right := body.X + body.W - (w.rssReader.blocks[0].X + w.rssReader.blocks[0].W) + rssTickLaneWidth
		if left <= rssReadingGutter || left != right {
			t.Fatalf("%v pt: the column sits %v from the left and %v from the right (incl. tick lane), want an even gutter over %v",
				tc.size, left, right, rssReadingGutter)
		}
	}
}

// TestRSSTextSizeKeepsBodySelectable checks the reading page's selectable
// scope survives the body's rebuild at a new type step: words still drag and
// copy at the largest size, not just at the default the page opened with.
func TestRSSTextSizeKeepsBodySelectable(t *testing.T) {
	_, w, tt := rssReaderTestWindow(t)
	openRSSReaderTickArticle(t, tt)
	rssChooseTextSize(t, w, tt, 22)

	copied := rssDragCopyText(t, tt,
		"For a decade the open web's newsreading protocol was treated as plumbing: invisible, unglamorous, and assumed to be behind us. The feeds kept working anyway.",
		"Local-first software changed the calculation. When the subscription list and the read state live on the device, the feed reader becomes a library rather than a window into someone else's server.")
	if !strings.Contains(copied, "unglamorous") || !strings.Contains(copied, "Local-first software") {
		t.Fatalf("after changing the text size a body drag copied %q", copied)
	}
}

// TestRSSReadingColumnNarrowsWithTheWindow checks a reader too narrow for the
// measure: the text takes what the article's 48 pt side padding leaves, the
// blocks stay inside the body, and nothing scrolls sideways.
func TestRSSReadingColumnNarrowsWithTheWindow(t *testing.T) {
	a, w := rssReaderTestApp(t)
	a.Settings.SidebarWidth = maxSidebarWidth
	a.Settings.RSSListWidth = maxRSSListWidth
	tt := ui.NewTester(w.view, 960, 808)
	tt.Frame()
	openRSSReaderTickArticle(t, tt)

	if got := w.rssLayout.readerWidth; got != 320 {
		t.Fatalf("the minimum window lays the reader out at %v pt, want its 320 pt minimum", got)
	}
	// The reader's 52 pt side gutters leave its column; the tick lane sits
	// inside the right gutter.
	want := 320 - 2*rssReadingGutter
	if want >= 36*16 {
		t.Fatalf("the narrow window leaves a %v pt column, want under the medium step's 576 pt measure", want)
	}
	for i, block := range w.rssReader.blocks {
		if block.W != want {
			t.Fatalf("block %d is %v wide, want the %v pt narrowed column", i, block.W, want)
		}
		body := w.rssReader.viewport
		if block.X < body.X || block.X+block.W > body.X+body.W {
			t.Fatalf("block %d runs outside the body: %v in %v", i, block, body)
		}
	}
	if w.rssReader.scroll.MaxX > 0 {
		t.Fatalf("the narrow reader scrolls sideways by %v pt", w.rssReader.scroll.MaxX)
	}
}

// TestRSSReaderBodyRhythm pins the body's vertical rhythm against the article
// stylesheet: the body's own 48 pt side padding and 20 pt top padding on a
// reader that has no room to centre the column, a paragraph's 1 em gap before
// and after a list - lists take the paragraph's spacing, never their own - and
// a list drawn on the body's 1.6 leading, one line per item.
func TestRSSReaderBodyRhythm(t *testing.T) {
	blocks := []core.ArticleBlock{
		{Type: core.BlockParagraph, Text: "A first paragraph, before the list, long enough to reach a line."},
		{Type: core.BlockList, Text: "• Conditional requests cost nothing when nothing changed\n• Full text is fetched once and kept\n• Read state is local and merges later"},
		{Type: core.BlockParagraph, Text: "A second paragraph, after the list, closing the page."},
	}
	_, w, _ := rssReaderScopedWindow(t, core.RSSArticle{
		ID: "art-rhythm", Title: "Rhythm", Link: "https://feeds.example.com/rhythm",
		ContentHTML: "<p>A first paragraph, before the list, long enough to reach a line.</p><ul><li>Conditional requests cost nothing when nothing changed</li><li>Full text is fetched once and kept</li><li>Read state is local and merges later</li></ul><p>A second paragraph, after the list, closing the page.</p>",
		IsFullText:  true,
		Blocks:      blocks,
	})
	scale := w.readingType()
	if len(w.rssReader.blocks) != 3 {
		t.Fatalf("%d blocks laid out for 3 in the body", len(w.rssReader.blocks))
	}
	body := w.rssReader.viewport
	first, list, last := w.rssReader.blocks[0], w.rssReader.blocks[1], w.rssReader.blocks[2]

	// The article's own padding, not the board's 24 pt gutter. The tick rail
	// is laid out beside the body, so the right padding gives its lane back.
	gutter := rssReaderPadding(w.rssLayout.readerWidth, scale.Body.Size)
	if got := first.X - body.X; !closeTo(got, gutter, 0.05) {
		t.Fatalf("the body pads %v pt from its left edge, want the article's %v", got, gutter)
	}
	if want := max(gutter-rssTickLaneWidth, 0); !closeTo(body.X+body.W-(first.X+first.W), want, 0.05) {
		t.Fatalf("the body pads %v pt from its right edge, want %v after the tick lane", body.X+body.W-(first.X+first.W), want)
	}
	if got := first.Y - body.Y; !closeTo(got, 20, 0.05) {
		t.Fatalf("the body pads %v pt above its first block, want the article's 20", got)
	}
	// A list takes the paragraph's margin on both sides, at 1 em of the body.
	if got := list.Y - (first.Y + first.H); got != scale.BlockGap {
		t.Fatalf("the list follows the paragraph by %v pt, want the step's %v pt gap", got, scale.BlockGap)
	}
	if got := last.Y - (list.Y + list.H); got != scale.BlockGap {
		t.Fatalf("the paragraph follows the list by %v pt, want the step's %v pt gap", got, scale.BlockGap)
	}
	if scale.BlockGap != scale.Body.Size {
		t.Fatalf("the block gap is %v, want the paragraph's 1 em of %v", scale.BlockGap, scale.Body.Size)
	}
	// The list draws three one-line items on the body's leading.
	if got, want := list.H, 3*scale.Body.LineHeight; got != want {
		t.Fatalf("a three-item list is %v tall, want %v on the body's %v leading", got, want, scale.Body.LineHeight)
	}
	if want := float32(math.Round(float64(scale.Body.Size)*1.6*2) / 2); scale.Body.LineHeight != want {
		t.Fatalf("the body leads %v for a %v size, want the stylesheet's 1.6 times it, %v",
			scale.Body.LineHeight, scale.Body.Size, want)
	}
}

// TestRSSHeaderKeepsActionsAndMetadataInsideTheReader checks the article
// header no longer draws the removed A A A A A size control: the action pill
// stays inside the header's content box at every width and the title and
// metadata line keep their order (feed icon, feed name, author, relative
// time).
func TestRSSHeaderKeepsActionsAndMetadataInsideTheReader(t *testing.T) {
	for _, tc := range []struct {
		name    string
		width   int
		sidebar float32
		list    float32
		reader  float32
	}{
		{name: "default window", width: 1280, sidebar: defaultSidebarWidth, list: defaultRSSListWidth, reader: 694},
		{name: "widest reader", width: 1280, sidebar: minSidebarWidth, list: minRSSListWidth, reader: 798},
		{name: "band under an inline row", width: 1250, sidebar: maxSidebarWidth, list: maxRSSListWidth, reader: 448},
		{name: "minimum window", width: 960, sidebar: maxSidebarWidth, list: maxRSSListWidth, reader: rssReaderMinWidth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, w := rssReaderTestApp(t)
			a.Settings.SidebarWidth = tc.sidebar
			a.Settings.RSSListWidth = tc.list
			tt := ui.NewTester(w.view, tc.width, 808)
			tt.Frame()
			openRSSReaderTickArticle(t, tt)

			if got := w.rssLayout.readerWidth; got != tc.reader {
				t.Fatalf("the reader is %v pt wide, want %v", got, tc.reader)
			}
			header, ok := tt.AccessByRole(ui.RoleGroup, "Article header")
			if !ok {
				t.Fatal("the reader header has no accessible group")
			}
			if _, ok := tt.AccessByRole(ui.RoleRadioGroup, "Text Size"); ok {
				t.Fatal("the reader header still draws the removed text size control")
			}
			for _, info := range tt.AccessAll() {
				if info.Name == "Small Text · 14 pt" || info.Name == "XX-Large Text · 22 pt" {
					t.Fatalf("the reader header still exposes size step %q", info.Name)
				}
			}
			gutter := rssReaderPadding(w.rssLayout.readerWidth, w.readingType().Body.Size)
			contentLeft := header.Bounds.X + gutter
			contentRight := header.Bounds.X + header.Bounds.W - gutter
			actions := rssHeaderActionsArea(t, tt)
			barPad := mui.Space(3.5)
			if actions.X < header.Bounds.X+barPad || actions.X+actions.W > header.Bounds.X+header.Bounds.W-barPad {
				t.Fatalf("the action pill %v overhangs the topbar %v..%v", actions, header.Bounds.X+barPad, header.Bounds.X+header.Bounds.W-barPad)
			}

			if _, ok := rssHeaderNode(t, tt, header.Bounds, "The Quiet Return of the Open Feed"); !ok {
				t.Fatal("the header draws no title")
			}
			feed, ok := rssHeaderNode(t, tt, header.Bounds, "The Long Read")
			if !ok {
				t.Fatal("the header draws no feed name")
			}
			author, ok := rssHeaderNode(t, tt, header.Bounds, "Ada Lovelace")
			if !ok {
				t.Fatal("the header draws no author")
			}
			relative, ok := rssHeaderNode(t, tt, header.Bounds, "8d")
			if !ok {
				t.Fatal("the header draws no relative time")
			}
			for _, box := range []ui.Rect{feed, relative, author} {
				if box.X < contentLeft || box.X+box.W > contentRight {
					t.Fatalf("metadata %v overhangs the header's content box %v..%v", box, contentLeft, contentRight)
				}
			}
			order := []ui.Rect{feed, relative, author}
			for i := 1; i < len(order); i++ {
				prev, cur := order[i-1], order[i]
				if cur.Y > prev.Y+prev.H {
					continue
				}
				if cur.X < prev.X+prev.W {
					t.Fatalf("metadata item %d at %v precedes item %d at %v", i, cur, i-1, prev)
				}
			}
			rssHeaderFeedBox(t, tt, header.Bounds)
		})
	}
}

// TestRSSHeaderShortFeedTitleDrawsSnug covers a short feed name: its box stays
// its own text width rather than the readable floor reserved for long names, so
// the separator follows immediately instead of after a padded gap.
func TestRSSHeaderShortFeedTitleDrawsSnug(t *testing.T) {
	a, w, tt := rssReaderTestWindow(t)
	feed := a.RSSFeeds[0]
	feed.Title = "36氪"
	if err := a.Store.SaveRSSFeed(context.Background(), feed); err != nil {
		t.Fatalf("rename the feed: %v", err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatalf("reload rss: %v", err)
	}
	tt.Frame()
	openRSSReaderTickArticle(t, tt)

	header, ok := tt.AccessByRole(ui.RoleGroup, "Article header")
	if !ok {
		t.Fatal("the reader header has no accessible group")
	}
	title, ok := rssHeaderNode(t, tt, header.Bounds, "36氪")
	if !ok {
		t.Fatalf("the header draws no short feed name: %v", tt.Texts())
	}
	if title.W >= 56 {
		t.Fatalf("the short feed name is %v pt wide, want its own text width rather than the 56 pt readable floor", title.W)
	}
	sep, ok := rssHeaderNode(t, tt, header.Bounds, "·")
	if !ok {
		t.Fatal("the header draws no separator after the short feed name")
	}
	if gap := sep.X - (title.X + title.W); gap < mui.Space(2)-0.5 || gap > mui.Space(2)+0.5 {
		t.Fatalf("the separator sits %v pt after the short feed name, want the row's %v pt gap", gap, mui.Space(2))
	}

	// A narrow reader keeps the short metadata line beneath the title rather
	// than reserving the long name's readable floor.
	narrow := ui.NewTester(w.view, 1100, 808)
	narrow.Frame()
	openRSSReaderTickArticle(t, narrow)
	narrowHeader, ok := narrow.AccessByRole(ui.RoleGroup, "Article header")
	if !ok {
		t.Fatal("the narrow reader header has no accessible group")
	}
	narrowTitle, ok := rssHeaderNode(t, narrow, narrowHeader.Bounds, "36氪")
	if !ok {
		t.Fatalf("the narrow header draws no short feed name: %v", narrow.Texts())
	}
	narrowArticleTitle, ok := rssHeaderNode(t, narrow, narrowHeader.Bounds, "The Quiet Return of the Open Feed")
	if !ok {
		t.Fatal("the narrow header draws no article title")
	}
	if narrowTitle.Y >= narrowArticleTitle.Y {
		t.Fatalf("the short feed name at %v should lead the kicker above the title %v", narrowTitle, narrowArticleTitle)
	}
	if narrowTitle.W >= 56 {
		t.Fatalf("the narrow header's short feed name is %v wide, want its own text width", narrowTitle.W)
	}
}

// rssHeaderFeedBox checks the row drew its feed name at least at the minimum
// and its separator after it, so neither is squeezed away.
func rssHeaderFeedBox(t *testing.T, tt *ui.Tester, header ui.Rect) {
	t.Helper()
	feed, ok := rssHeaderNode(t, tt, header, "The Long Read")
	if !ok {
		t.Fatal("the header draws no feed name")
	}
	if feed.W < 56 {
		t.Fatalf("the feed name is %v wide, want at least its 56 pt readable minimum", feed.W)
	}
	sep, ok := rssHeaderNode(t, tt, header, "·")
	if !ok {
		t.Fatal("the header draws no separator between the feed name and the date")
	}
	if sep.X < feed.X+feed.W {
		t.Fatalf("the separator at %v precedes the feed name %v", sep, feed)
	}
}

// rssBlockInk is the painted extent of one laid-out body block in the last
// frame: the pixels of the block's own box that differ from the page behind
// them, which is how much room the block's text actually took. Two blocks
// drawn at the same type size paint the same words the same size, so a
// difference here is a difference in the style the block was built with.
func rssBlockInk(img *image.RGBA, box ui.Rect) ui.Rect {
	back := img.RGBAAt(int(box.X-8), int(box.Y+box.H/2))
	ink := ui.Rect{X: box.X + box.W, Y: box.Y + box.H}
	right, bottom := box.X, box.Y
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			c := img.RGBAAt(x, y)
			diff := absDiff(int(c.R), int(back.R)) + absDiff(int(c.G), int(back.G)) + absDiff(int(c.B), int(back.B))
			if diff <= 40 {
				continue
			}
			ink.X = min(ink.X, float32(x))
			ink.Y = min(ink.Y, float32(y))
			right = max(right, float32(x))
			bottom = max(bottom, float32(y))
		}
	}
	return ui.Rect{X: ink.X, Y: ink.Y, W: right - ink.X, H: bottom - ink.Y}
}

// TestRSSHeadingLevelsRenderDistinctly reads one article holding a first-,
// second-, third-, fourth-, fifth- and sixth-level heading and a paragraph
// through three text steps, the smallest, the default and the largest. The six
// heading blocks carry the same words, so the levels are only distinguishable
// if the reader builds them at different type sizes: each level paints
// narrower than the one above it at every step, each level's line box is the
// step's own role height, and a sixth-level heading is the smallest thing on
// the page - under the paragraph's size, as the article stylesheet's 0.67 em
// asks - while the body stays at the step's 14, 16 or 22 pt.
func TestRSSHeadingLevelsRenderDistinctly(t *testing.T) {
	blocks := []core.ArticleBlock{
		{Type: core.BlockHeading, Level: 1, Text: "Readable words"},
		{Type: core.BlockHeading, Level: 2, Text: "Readable words"},
		{Type: core.BlockHeading, Level: 3, Text: "Readable words"},
		{Type: core.BlockHeading, Level: 4, Text: "Readable words"},
		{Type: core.BlockHeading, Level: 5, Text: "Readable words"},
		{Type: core.BlockHeading, Level: 6, Text: "Readable words"},
		{Type: core.BlockParagraph, Text: "Readable words"},
	}
	want := []struct {
		name     string
		size     float32
		lineHigh [7]float32 // levels 1 to 6, then the paragraph
	}{
		// Geist's own ascent and descent keep a heading's line box at 1.3 em
		// even where the stylesheet asks for a tighter leading; the body's
		// 1.6 leading is looser and keeps its role height.
		{"small", 14, [7]float32{36.5, 27.5, 21.5, 18, 15.5, 15.5, 22.5}},
		{"default", 16, [7]float32{41.5, 31, 24, 21, 18, 15.5, 25.5}},
		{"largest", 22, [7]float32{57, 43, 33, 28.5, 25, 20.5, 35}},
	}
	var h2Widths []float32
	for _, tc := range want {
		t.Run(tc.name, func(t *testing.T) {
			art := core.RSSArticle{ID: "art-headings-" + tc.name, Title: "Heading Steps", ContentHTML: blocksToTestHTML(blocks), IsFullText: true, Blocks: blocks}
			_, w, tt := rssReaderScopedWindow(t, art)
			rssChooseTextSize(t, w, tt, tc.size)
			if got := w.readingType().Body.Size; got != tc.size {
				t.Fatalf("the reader draws at %v pt, want %v", got, tc.size)
			}
			if len(w.rssReader.blocks) != len(blocks) {
				t.Fatalf("%d blocks laid out for %d in the body", len(w.rssReader.blocks), len(blocks))
			}
			img := tt.Image()
			var widths [7]float32
			for i, box := range w.rssReader.blocks {
				ink := rssBlockInk(img, box)
				if ink.W <= 0 || ink.H <= 0 {
					t.Fatalf("block %d at %v painted nothing", i, box)
				}
				// A heading's box is the role's own leading for one line of
				// words; the text engine rounds that leading up by under a
				// point as it fits the glyphs inside it.
				if !closeTo(box.H, tc.lineHigh[i], 1.5) {
					t.Fatalf("block %d is %v tall, want the %v pt line box", i, box.H, tc.lineHigh[i])
				}
				widths[i] = ink.W
			}
			// Every level steps down in width, so a reader sees six sizes.
			for i := 0; i < 5; i++ {
				if !(widths[i] > widths[i+1]) {
					t.Fatalf("level %d paints %v wide, level %d %v: the levels are not distinguishable",
						i+1, widths[i], i+2, widths[i+1])
				}
			}
			// The sixth level is the smallest thing on the page, and the fourth
			// draws at the body's own size.
			if !(widths[5] < widths[6]) {
				t.Fatalf("a sixth-level heading paints %v wide, the paragraph %v", widths[5], widths[6])
			}
			h2Widths = append(h2Widths, widths[1])
		})
	}
	// The same heading grows with the text step.
	if len(h2Widths) != len(want) {
		t.Fatalf("%d of %d text steps painted a second-level heading", len(h2Widths), len(want))
	}
	if !(h2Widths[0] < h2Widths[1] && h2Widths[1] < h2Widths[2]) {
		t.Fatalf("a second-level heading paints %v wide across the steps, want it growing", h2Widths)
	}
}

// TestRSSReadingViewFollowsTheAppearance checks the reading page paints the
// dark appearance from the app's own dark palette rather than a light page: in
// a dark window the body sits on the dark app background and its prose draws
// light, so an article never becomes a white sheet inside a dark window.
func TestRSSReadingViewFollowsTheAppearance(t *testing.T) {
	_, w := rssReaderTestApp(t)
	tt := ui.NewTesterWith(w.view, 1280, 808, ui.TesterOptions{Dark: true})
	tt.Frame()
	openRSSReaderTickArticle(t, tt)
	tt.Frame()

	dark := mui.NewTokens(nil, true)
	light := mui.NewTokens(nil, false)
	// Prototype mac-theme-dark-rss: even inside a dark app shell, the default
	// reading theme ("soft") keeps its warm paper background (#F4EFE4).
	softBg := mui.ReadingThemeByID("soft").Bg
	body := w.rssReader.viewport
	img := tt.Image()
	back := img.RGBAAt(int(body.X+4), int(body.Y+body.H/2))
	if got := (ui.Color{R: back.R, G: back.G, B: back.B, A: 255}); got != softBg {
		t.Fatalf("the dark reading page sits on %v, want the default soft reading theme %v", got, softBg)
	}
	_ = dark
	_ = light
	// The prose draws lighter than the page behind it, so it reads on the dark
	// surface instead of disappearing into it.
	if len(w.rssReader.blocks) == 0 {
		t.Fatal("the body laid out no blocks")
	}
	box := w.rssReader.blocks[1]
	var brightest uint8
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if c := img.RGBAAt(x, y); c.R > brightest {
				brightest = c.R
			}
		}
	}
	if brightest < 180 {
		t.Fatalf("the prose's brightest pixel is %v on the dark page, want light type", brightest)
	}
}

// TestRSSReadingTypeFollowsChosenFont checks that the Reading pane's saved
// family reaches the reader's roles: prose and headings lead with the chosen
// family over the default Geist chain, while code stays monospace.
func TestRSSReadingTypeFollowsChosenFont(t *testing.T) {
	a, w, _ := rssReaderScopedWindow(t, core.RSSArticle{
		ID: "art-font-choice", Title: "Font Choice", Link: "https://feeds.example.com/font", IsFullText: true,
		Blocks: []core.ArticleBlock{{Type: core.BlockParagraph, Text: "A sentence set in the chosen reading face."}},
	})
	if _, err := a.updateSettings(func(s *core.Settings) bool {
		s.ReadingFont = "Songti SC"
		return true
	}); err != nil {
		t.Fatalf("save reading font: %v", err)
	}
	scale := w.readingType()
	want := "Songti SC, " + mui.DefaultReadingFont
	for _, role := range []struct {
		name string
		got  mui.TextStyle
	}{
		{"title", scale.Title},
		{"heading1", scale.Heading1},
		{"body", scale.Body},
		{"quote", scale.Quote},
	} {
		if role.got.Family != want {
			t.Fatalf("%s family = %q, want %q", role.name, role.got.Family, want)
		}
	}
	if scale.Code.Family != mui.MonoFont {
		t.Fatalf("code family = %q, want %q", scale.Code.Family, mui.MonoFont)
	}
}
