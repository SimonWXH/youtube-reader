package main

import (
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// Read Later's reading stage has a tick rail on each side of the article. The
// left rail is the outline: one mark per heading, with its preview on hover
// and a jump on click, sharing the RSS rail's 24 pt lane, 8 pt pitch and
// tenth-to-quarter track clamp. The right rail maps saved highlights to their
// place in the article and paints them bright yellow, so a long saved page
// shows at a glance where its marked passages sit. Both rails are painted, not
// built per mark, so an article with a long outline still costs one paint.
const (
	readLaterRailWidth       float32 = rssTickRailWidth
	readLaterRailEdgeGap     float32 = rssTickRailEdgeGap
	readLaterRailLaneWidth   float32 = readLaterRailWidth + readLaterRailEdgeGap
	readLaterTrackInsetY     float32 = 12
	readLaterPreviewWidth    float32 = 230
	readLaterPreviewGap      float32 = 8
	readLaterPreviewMargin   float32 = 6
	readLaterPreviewRunes    int     = 72
	readLaterPreviewMaxLines int     = 3
	readLaterHighlightTickW  float32 = 13
	readLaterHighlightTickH  float32 = 2
	readLaterHighlightHoverW float32 = 18
	readLaterHighlightHoverH float32 = 4
)

// readLaterOutlineSections lists every heading block in order: the outline
// includes the first-level heading the RSS rail deliberately leaves off, so a
// saved article's title-level section appears beside its prose.
func readLaterOutlineSections(blocks []core.ArticleBlock) []readLaterOutlineTick {
	ticks := make([]readLaterOutlineTick, 0)
	for i, block := range blocks {
		if block.Type != core.BlockHeading {
			continue
		}
		text := strings.TrimSpace(block.Text)
		if text == "" {
			text = strings.TrimSpace(core.CleanSnippet("", block.HTML, 0))
		}
		if text == "" {
			continue
		}
		preview := ""
		for j := i + 1; j < len(blocks); j++ {
			next := blocks[j]
			if next.Type == core.BlockHeading {
				break
			}
			if next.Type == core.BlockParagraph {
				preview = rssPreviewWords(next, readLaterPreviewRunes)
				break
			}
		}
		ticks = append(ticks, readLaterOutlineTick{Block: i, Heading: text, Preview: preview})
	}
	return ticks
}

// readLaterOutlineTick is one entry of the article outline rail.
type readLaterOutlineTick struct {
	Block   int
	Heading string
	Preview string
}

// readLaterTickRects lays the rail's marks inside rail with the same fixed
// pitch and mark sizes as the RSS rail. rightAligned places marks against the
// rail's trailing edge; the left outline places them against its leading edge.
func readLaterTickRects(rail ui.Rect, count, active, hover int, viewportH float32, rightAligned bool) []ui.Rect {
	if count <= 0 || rail.W <= 0 || rail.H <= 0 || viewportH <= 0 {
		return nil
	}
	first := rssTickFirstCentre(rail, count, viewportH)
	rects := make([]ui.Rect, count)
	for i := range rects {
		width, height := rssTickInactiveW, rssTickInactiveH
		switch {
		case i == active:
			width, height = rssTickActiveW, rssTickActiveH
		case i == hover:
			width, height = rssTickHoverW, rssTickHoverH
		}
		centre := first + float32(i)*rssTickPitch
		x := rail.X + rssTickInsetX
		if rightAligned {
			x = rail.X + rail.W - rssTickInsetX - width
		}
		rects[i] = ui.Rect{X: x, Y: centre - height/2, W: width, H: height}
	}
	return rects
}

// readLaterTickIndexAt maps a pointer in a tick rail to the mark under it.
func readLaterTickIndexAt(rail ui.Rect, count int, viewportH, x, y float32, rightAligned bool) int {
	if count <= 0 || viewportH <= 0 || !rail.Contains(x, y) {
		return -1
	}
	left := rail.X + rssTickInsetX
	if rightAligned {
		left = rail.X + rail.W - rssTickInsetX - rssTickActiveW
	}
	if x < left || x > left+rssTickActiveW {
		return -1
	}
	first := rssTickFirstCentre(rail, count, viewportH)
	half := rssTickPitch / 2
	if y < first-half || y >= first+float32(count-1)*rssTickPitch+half {
		return -1
	}
	return clampInt(int((y-first)/rssTickPitch+0.5), 0, count-1)
}

// readLaterPreviewRect places a hover bubble in the rail's coordinates. The
// outline rail opens its bubble to the right over the reading column; the
// highlight rail opens its bubble to the left, mirrored.
func readLaterPreviewRect(rail, mark ui.Rect, width, height, gap, margin float32, toRight bool) ui.Rect {
	if rail.H <= 0 || width <= 0 || height <= 0 {
		return ui.Rect{}
	}
	top := mark.Y + mark.H/2 - rail.Y - height/2
	lowest := max(rail.H-margin-height, margin)
	x := rail.W - rssTickInsetX - rssTickActiveW - gap - width
	if toRight {
		x = rssTickInsetX + rssTickActiveW + gap
	}
	return ui.Rect{
		X: x,
		Y: clamp(top, margin, lowest),
		W: width,
		H: height,
	}
}

// readLaterPreviewHeight is the room a hover bubble keeps for a title and its
// optional body lines, matching the RSS rail's preview rhythm.
func readLaterPreviewHeight(lines int) float32 {
	height := 2*mui.Space(2) + 2*mui.Hairline + mui.PopoverTitle.LineHeight
	if lines > 0 {
		height += mui.Space(0.5) + float32(lines)*mui.PopoverBody.LineHeight
	}
	return height
}

// readLaterHighlightAnchor is one saved highlight placed in the document: the
// fraction of the reading content before its first selected rune.
type readLaterHighlightAnchor struct {
	Highlight readLaterHighlightRef
	Block     int
	Fraction  float32
	Text      string
}

// readLaterHighlightRef keeps a highlight id, quote and ranges alongside its
// document position for the right rail.
type readLaterHighlightRef struct {
	ID     string
	Quote  string
	Ranges []core.ReadLaterHighlightRange
}

// readLaterHighlightAnchors maps each highlight's first valid range onto a
// fraction of the body's total laid-out height. The content height comes from
// the blocks' current laid-out bounds, so a font-size change recomputes the
// positions for the same anchored passages rather than keeping old pixels.
func readLaterHighlightAnchors(highlights []core.ReadLaterHighlight, blocks []core.ArticleBlock, bounds []ui.Rect, viewport ui.Rect, scrollY float32) []readLaterHighlightAnchor {
	if len(highlights) == 0 || len(blocks) == 0 || len(bounds) == 0 || viewport.H <= 0 {
		return nil
	}
	contentH := float32(0)
	for i, b := range bounds {
		if i >= len(blocks) || b.H <= 0 {
			continue
		}
		bottom := b.Y + b.H - viewport.Y + scrollY
		if bottom > contentH {
			contentH = bottom
		}
	}
	if contentH <= 0 {
		return nil
	}
	out := make([]readLaterHighlightAnchor, 0, len(highlights))
	for _, h := range highlights {
		var chosen core.ReadLaterHighlightRange
		ok := false
		for _, r := range h.Ranges {
			if r.Block >= 0 && r.Block < len(blocks) && r.Block < len(bounds) && bounds[r.Block].H > 0 {
				chosen = r
				ok = true
				break
			}
		}
		if !ok {
			continue
		}
		b := bounds[chosen.Block]
		fracInBlock := float32(0)
		if runes := len([]rune(readLaterBlockText(blocks[chosen.Block]))); runes > 0 {
			fracInBlock = clamp(float32(chosen.Start)/float32(runes), 0, 1)
		}
		contentY := b.Y - viewport.Y + scrollY + fracInBlock*b.H
		fraction := clamp(contentY/contentH, 0, 1)
		out = append(out, readLaterHighlightAnchor{
			Highlight: readLaterHighlightRef{
				ID:     h.ID,
				Quote:  h.Quote,
				Ranges: append([]core.ReadLaterHighlightRange(nil), h.Ranges...),
			},
			Block:    chosen.Block,
			Fraction: fraction,
			Text:     h.Quote,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Fraction != out[j].Fraction {
			return out[i].Fraction < out[j].Fraction
		}
		return out[i].Highlight.ID < out[j].Highlight.ID
	})
	return out
}

// readLaterHighlightRects maps anchor fractions to marks on the right rail's
// track, right-aligned on the pane edge.
func readLaterHighlightRects(rail ui.Rect, anchors []readLaterHighlightAnchor, hover int) []ui.Rect {
	if rail.H <= 2*readLaterTrackInsetY || len(anchors) == 0 || rail.W <= 0 {
		return nil
	}
	trackTop := rail.Y + readLaterTrackInsetY
	trackH := rail.H - 2*readLaterTrackInsetY
	rects := make([]ui.Rect, len(anchors))
	for i, a := range anchors {
		width, height := readLaterHighlightTickW, readLaterHighlightTickH
		if i == hover {
			width, height = readLaterHighlightHoverW, readLaterHighlightHoverH
		}
		centre := trackTop + clamp(a.Fraction, 0, 1)*trackH
		top := clamp(centre-height/2, trackTop-height/2, trackTop+trackH-height/2)
		rects[i] = ui.Rect{
			X: rail.X + rail.W - rssTickInsetX - width,
			Y: top,
			W: width,
			H: height,
		}
	}
	return rects
}

// readLaterHighlightIndexAt returns the highlight mark nearest the pointer.
func readLaterHighlightIndexAt(rail ui.Rect, anchors []readLaterHighlightAnchor, x, y float32) int {
	if rail.H <= 2*readLaterTrackInsetY || len(anchors) == 0 || !rail.Contains(x, y) {
		return -1
	}
	left := rail.X + rail.W - rssTickInsetX - readLaterHighlightHoverW
	if x < left {
		return -1
	}
	trackTop := rail.Y + readLaterTrackInsetY
	trackH := rail.H - 2*readLaterTrackInsetY
	best, bestDist := -1, float32(math.MaxFloat32)
	for i, a := range anchors {
		cy := trackTop + clamp(a.Fraction, 0, 1)*trackH
		d := float32(math.Abs(float64(y - cy)))
		if d < bestDist {
			best, bestDist = i, d
		}
	}
	if bestDist > rssTickPitch {
		return -1
	}
	return best
}

// readLaterHighlightFill is the reading background of a marked passage: warm
// yellow that keeps text readable in both appearances.
func readLaterHighlightFill(t mui.Tokens) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 214, 10, 0.30)
	}
	return ui.Hex("#ffe680")
}

// readLaterHighlightMark is the rail's bright yellow mark, deliberately
// brighter than the text fill so the right rail reads as a highlight scale.
func readLaterHighlightMark(t mui.Tokens) ui.Color {
	if t.Dark {
		return ui.Hex("#ffe14d")
	}
	return ui.Hex("#f2b705")
}

// readLaterBlockText is the text a block draws in the reading body: its own
// text, or the markup cleanup's words when a parser stored only HTML. The
// selection ranges and highlight painting both read this same string.
func readLaterBlockText(block core.ArticleBlock) string {
	switch block.Type {
	case core.BlockCode:
		return strings.TrimSuffix(block.Text, "\n")
	}
	if strings.TrimSpace(block.Text) != "" {
		return block.Text
	}
	return core.CleanSnippet("", block.HTML, 0)
}

// readLaterHighlightRun is one slice of a block's text; HighlightID names the
// highlight that owns the slice, empty for plain text. Clicking a highlighted
// run removes that highlight, so runs keep their owner instead of being
// flattened into anonymous painted ranges.
type readLaterHighlightRun struct {
	Text        string
	HighlightID string
}

// readLaterHighlightRuns splits one block's text into plain and highlighted
// runs. Overlapping highlights split into non-overlapping runs owned by the
// first highlight in the list; the whole block is always covered.
func readLaterHighlightRuns(text string, highlights []core.ReadLaterHighlight, blockIndex int) []readLaterHighlightRun {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	type covered struct {
		start, end int
		id         string
	}
	var ranges []covered
	cuts := []int{0, len(runes)}
	for _, h := range highlights {
		for _, r := range h.Ranges {
			if r.Block != blockIndex {
				continue
			}
			start := clampInt(r.Start, 0, len(runes))
			end := clampInt(r.End, 0, len(runes))
			if end <= start {
				continue
			}
			ranges = append(ranges, covered{start: start, end: end, id: h.ID})
			cuts = append(cuts, start, end)
		}
	}
	if len(ranges) == 0 {
		return []readLaterHighlightRun{{Text: text}}
	}
	sort.Ints(cuts)
	var runs []readLaterHighlightRun
	for i := 0; i+1 < len(cuts); i++ {
		start, end := cuts[i], cuts[i+1]
		if end <= start {
			continue
		}
		id := ""
		for _, r := range ranges {
			if r.start <= start && end <= r.end {
				id = r.id
				break
			}
		}
		if n := len(runs); n > 0 && runs[n-1].HighlightID == id {
			runs[n-1].Text += string(runes[start:end])
			continue
		}
		runs = append(runs, readLaterHighlightRun{Text: string(runes[start:end]), HighlightID: id})
	}
	return runs
}

// Progress & highlight 9-tick left rail metrics matched to
// folio-macos-clean.html (.mac-tick-rail.left).
const (
	progressTickCount          = 9
	progressTickTrackH float32 = 108
	progressTickWidth  float32 = 8
	progressTickHLW    float32 = 13
	progressTickHoverW float32 = 18
	progressTickH      float32 = 2
	progressTickMatch  float32 = 0.08
)

// progressTickHasHighlight reports whether any saved highlight fraction falls
// within the prototype's tolerance window of tick fraction frac.
func progressTickHasHighlight(hlFracs []float32, frac float32) bool {
	for _, hf := range hlFracs {
		if float32(math.Abs(float64(hf-frac))) < progressTickMatch {
			return true
		}
	}
	return false
}

// readerProgressTickRail draws the left-edge 9-tick progress & highlight rail
// shared by RSS and Read Later readers. It renders 9 equally spaced marks in a
// 108 pt track centered near 56% of the viewport height, without a full-height
// vertical rule. Resting opacity is 0.28 and rises to 0.92 on hover or scroll.
func (w *Window) readerProgressTickRail(c *ui.Context, t mui.Tokens, key string, scroll *ui.ScrollState, hlFracs []float32, scrolling bool) {
	zh := localeIsChinese(c.Locale())
	label := "Progress & Highlights"
	if zh {
		label = "进度与划线刻度轨"
	}
	rail := ui.Box(c.Key(key)).Absolute().Left(10).Top(0).Bottom(0).Width(24).ZIndex(9).
		Cursor(ui.CursorPointer).Role(ui.RoleGroup).Label(label)
	hovered := rail.Hovered()
	opacity := float32(0.28)
	if hovered || scrolling {
		opacity = 0.92
	}
	hoverIdx := -1
	if hovered {
		if _, py, inside := rail.PointerPosition(); inside {
			h := rail.LayoutBounds().H
			if h > 0 {
				topY := h*0.56 - progressTickTrackH/2
				rel := py - topY
				if rel >= -6 && rel <= progressTickTrackH+6 {
					hoverIdx = clampInt(int(rel/(progressTickTrackH/float32(progressTickCount-1))+0.5), 0, progressTickCount-1)
				}
			}
		}
	}
	if hoverIdx >= 0 && rail.Clicked() && scroll != nil && scroll.MaxY > 0 {
		frac := float32(hoverIdx) / float32(progressTickCount-1)
		scroll.ScrollTo(0, frac*scroll.MaxY, ui.Smooth)
	}
	curFrac := float32(0)
	if scroll != nil && scroll.MaxY > 0 {
		curFrac = clamp(scroll.Y/scroll.MaxY, 0, 1)
	}
	hlColor := ui.Hex("#e0aa06")
	if t.Dark {
		hlColor = ui.Hex("#ffe14d")
	}
	rail.Opacity(opacity).Draw(func(p *ui.Painter, r ui.Rect) {
		trackTop := r.Y + r.H*0.56 - progressTickTrackH/2
		step := progressTickTrackH / float32(progressTickCount-1)
		for i := 0; i < progressTickCount; i++ {
			frac := float32(i) / float32(progressTickCount-1)
			isHL := progressTickHasHighlight(hlFracs, frac)
			isActive := scroll != nil && scroll.MaxY > 0 && float32(math.Abs(float64(curFrac-frac))) < 0.065
			tw := progressTickWidth
			th := progressTickH
			col := t.Muted.Alpha(0.65)
			if isHL {
				tw = progressTickHLW
				col = hlColor
			}
			if isActive {
				tw = 17
				th = 2.5
				col = t.Accent
			}
			if i == hoverIdx {
				tw = progressTickHoverW
				col = t.Text
			}
			cy := trackTop + float32(i)*step
			p.Fill(ui.Rect{X: r.X, Y: cy - th/2, W: tw, H: th}, col, th/2)
		}
	})
}
