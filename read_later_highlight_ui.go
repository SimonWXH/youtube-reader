package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// readLaterSelectionSignature names one selection so a selection the reader
// already saved or cancelled stays dismissed until the selection changes or
// clears, instead of re-offering the pill on every frame.
func readLaterSelectionSignature(itemID string, ranges []core.ReadLaterHighlightRange) string {
	var b strings.Builder
	b.WriteString(itemID)
	for _, r := range ranges {
		fmt.Fprintf(&b, "|%d:%d-%d", r.Block, r.Start, r.End)
	}
	return b.String()
}

func readLaterRangesEqual(a, b []core.ReadLaterHighlightRange) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// captureReadLaterSelection turns the selectable body's current drag
// selection into pending ranges. Selected paragraphs arrive in build order
// with the element id each text node carries, so every part maps back to its
// block's rune offsets; a selection across paragraphs stays one highlight.
func (w *Window) captureReadLaterSelection(itemID string, sel []ui.SelectedText, idToBlock map[uint64]int) {
	st := &w.readLater
	if len(sel) == 0 {
		st.dismissedSelection = ""
		st.pendingItem = ""
		st.pendingRanges = nil
		st.pendingQuote = ""
		return
	}
	ranges := make([]core.ReadLaterHighlightRange, 0, len(sel))
	parts := make([]string, 0, len(sel))
	for _, part := range sel {
		bi, ok := idToBlock[part.ID]
		if !ok {
			continue
		}
		runes := []rune(part.Text)
		start := clampInt(part.Start, 0, len(runes))
		end := clampInt(part.End, 0, len(runes))
		if end <= start {
			continue
		}
		ranges = append(ranges, core.ReadLaterHighlightRange{Block: bi, Start: start, End: end})
		parts = append(parts, string(runes[start:end]))
	}
	ranges = core.NormalizeReadLaterHighlightRanges(ranges)
	if len(ranges) == 0 {
		st.pendingItem = ""
		st.pendingRanges = nil
		st.pendingQuote = ""
		return
	}
	quote := strings.TrimSpace(strings.Join(parts, "\n"))
	sig := readLaterSelectionSignature(itemID, ranges)
	if sig == st.dismissedSelection {
		return
	}
	if st.pendingItem == itemID && readLaterRangesEqual(st.pendingRanges, ranges) && st.pendingQuote == quote {
		return
	}
	st.pendingItem = itemID
	st.pendingRanges = ranges
	st.pendingQuote = quote
}

// saveReadLaterSelection stores the pending selection through the app layer,
// which publishes it to the shared sync file beside the page metadata.
func (w *Window) saveReadLaterSelection(c *ui.Context, itemID string) {
	st := &w.readLater
	ranges := append([]core.ReadLaterHighlightRange(nil), st.pendingRanges...)
	if len(ranges) == 0 || w.app == nil {
		return
	}
	sig := readLaterSelectionSignature(itemID, ranges)
	_, err := w.app.SaveReadLaterHighlight(itemID, ranges, st.pendingQuote, "yellow")
	if err != nil {
		zh := localeIsChinese(frameLocale(c))
		msg := "Could not save the highlight: " + err.Error()
		if zh {
			msg = "保存高亮失败：" + err.Error()
		}
		w.toast(c, msg, true)
		return
	}
	st.dismissedSelection = sig
	st.pendingItem = ""
	st.pendingRanges = nil
	st.pendingQuote = ""
	zh := localeIsChinese(frameLocale(c))
	msg := "Highlight saved"
	if zh {
		msg = "已保存高亮"
	}
	w.toast(c, msg, false)
	w.invalidateMainWindow()
}

func (w *Window) cancelReadLaterSelection(c *ui.Context) {
	st := &w.readLater
	if st.pendingItem != "" && len(st.pendingRanges) > 0 {
		st.dismissedSelection = readLaterSelectionSignature(st.pendingItem, st.pendingRanges)
	}
	st.pendingItem = ""
	st.pendingRanges = nil
	st.pendingQuote = ""
	w.invalidateMainWindow()
}

func (w *Window) deleteReadLaterHighlight(c *ui.Context, id string) {
	if w.app == nil {
		return
	}
	if err := w.app.DeleteReadLaterHighlight(id); err != nil {
		zh := localeIsChinese(frameLocale(c))
		msg := "Could not remove the highlight: " + err.Error()
		if zh {
			msg = "移除高亮失败：" + err.Error()
		}
		w.toast(c, msg, true)
		return
	}
	zh := localeIsChinese(frameLocale(c))
	msg := "Highlight removed"
	if zh {
		msg = "已移除高亮"
	}
	w.toast(c, msg, false)
	w.invalidateMainWindow()
}

// jumpReadLaterToBlock scrolls the body so the block's top sits on the
// reading line, sharing the RSS rail's scroll target rule.
func (w *Window) jumpReadLaterToBlock(block int) {
	st := &w.readLater
	st.bodyScroll.ScrollTo(0, rssBlockScrollY(st.blocks, st.viewport, st.bodyScroll.Y, block), ui.Smooth)
}

func readLaterOutlineLabel(zh bool) string {
	if zh {
		return "文章大纲"
	}
	return "Article outline"
}

func readLaterHighlightRailLabel(zh bool) string {
	if zh {
		return "高亮位置"
	}
	return "Highlight positions"
}

func readLaterSectionPreviewLabel(zh bool) string {
	if zh {
		return "章节预览"
	}
	return "Section preview"
}

func readLaterHighlightPreviewLabel(zh bool) string {
	if zh {
		return "高亮预览"
	}
	return "Highlight preview"
}

func readLaterPreviewQuote(quote string, limit int) string {
	text := strings.Join(strings.Fields(quote), " ")
	if runes := []rune(text); limit > 0 && len(runes) > limit {
		text = strings.TrimSpace(string(runes[:limit])) + "…"
	}
	return text
}

// readLaterOutlineBounds projects the outline entries onto the body blocks'
// laid-out bounds, in outline order, so the reading line picks the current
// heading without re-scanning paragraphs.
func readLaterOutlineBounds(outline []readLaterOutlineTick, blocks []ui.Rect) []ui.Rect {
	bounds := make([]ui.Rect, len(outline))
	for i, tick := range outline {
		if tick.Block >= 0 && tick.Block < len(blocks) {
			bounds[i] = blocks[tick.Block]
		}
	}
	return bounds
}

// readLaterOutlineRail is the left outline rail: one mark per heading
// including h1, the current heading grown and accented, the hovered one grown
// and darker, hover opens the section preview to its right and a click glides
// the body to that heading.
func (w *Window) readLaterOutlineRail(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, blocks []core.ArticleBlock) {
	st := &w.readLater
	st.outlineHover = -1
	outline := readLaterOutlineSections(blocks)
	if len(outline) == 0 {
		ui.Box(c.Key("read-later-outline-rail")).Absolute().Left(readLaterRailEdgeGap).Top(0).Bottom(0).Width(readLaterRailWidth).Shrink(0)
		return
	}
	zh := localeIsChinese(c.Locale())
	rail := ui.Column(c.Key("read-later-outline-rail")).Absolute().Left(readLaterRailEdgeGap).Top(0).Bottom(0).
		Width(readLaterRailWidth).Shrink(0).Role(ui.RoleGroup).Label(readLaterOutlineLabel(zh))
	if st.outlineTickCount > 0 {
		if x, y, over := rail.PointerPosition(); over {
			st.outlineHover = readLaterTickIndexAt(st.outlineRail, st.outlineTickCount, st.outlineTickHeight,
				st.outlineRail.X+x, st.outlineRail.Y+y, false)
		}
	}
	if st.outlineHover >= 0 && rail.Clicked() {
		w.jumpReadLaterOutline(blocks, outline, st.outlineTickCount)
	}
	rail.Draw(func(p *ui.Painter, r ui.Rect) {
		st.outlineRail = r
		st.outlineTickHeight = r.H
		count := rssTickCount(len(outline), r.H)
		st.outlineTickCount = count
		bounds := readLaterOutlineBounds(outline, st.blocks)
		active := rssActiveBlock(bounds, st.viewport)
		if active < 0 && st.bodyScroll.MaxY == 0 {
			active = 0
		}
		if st.outlineJumping {
			if st.bodyScroll.Scrolling() && st.outlineJump >= 0 && st.outlineJump < len(outline) {
				active = st.outlineJump
			} else {
				st.outlineJumping = false
			}
		}
		st.outlineActive = active
		mark := rssTickBucket(active, len(outline), count)
		for i, tick := range readLaterTickRects(r, count, mark, st.outlineHover, r.H, false) {
			color := t.Border
			switch i {
			case mark:
				color = t.Accent
			case st.outlineHover:
				color = t.Muted
			}
			p.Fill(tick, color, tick.H/2)
		}
	})
	if st.outlineHover >= 0 {
		rail.Children(func() {
			w.readLaterOutlinePreview(c, t, outline, st)
		})
	}
}

// jumpReadLaterOutline scrolls to the first heading a clicked mark stands for.
func (w *Window) jumpReadLaterOutline(blocks []core.ArticleBlock, outline []readLaterOutlineTick, count int) {
	st := &w.readLater
	idx := rssTickBlock(st.outlineHover, len(outline), count)
	if idx < 0 || idx >= len(outline) {
		return
	}
	st.outlineJump = idx
	st.outlineJumping = true
	st.outlineActive = idx
	w.jumpReadLaterToBlock(outline[idx].Block)
}

func (w *Window) readLaterOutlinePreview(c *ui.Context, t mui.Tokens, outline []readLaterOutlineTick, st *readLaterUIState) {
	if st.outlineHover < 0 || st.outlineTickCount <= 0 {
		return
	}
	idx := rssTickBlock(st.outlineHover, len(outline), st.outlineTickCount)
	if idx < 0 || idx >= len(outline) {
		return
	}
	marks := readLaterTickRects(st.outlineRail, st.outlineTickCount, rssTickBucket(st.outlineActive, len(outline), st.outlineTickCount),
		st.outlineHover, st.outlineTickHeight, false)
	if st.outlineHover >= len(marks) {
		return
	}
	entry := outline[idx]
	lines := 0
	if entry.Preview != "" {
		lines = 2
	}
	zh := localeIsChinese(c.Locale())
	r := readLaterPreviewRect(st.outlineRail, marks[st.outlineHover], readLaterPreviewWidth,
		readLaterPreviewHeight(lines), readLaterPreviewGap, readLaterPreviewMargin, true)
	bubble := ui.Column(c.Key("read-later-outline-preview")).Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).
		Padding(mui.Space(2)).Gap(mui.Space(0.5)).Radius(mui.RadiusCard).
		Background(t.Surface).Border(mui.Hairline, t.Border).
		Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow).
		IgnoreInput(true).Role(ui.RoleGroup).Label(readLaterSectionPreviewLabel(zh)).
		Transition(ui.ElementTransition{
			Duration:     mui.MotionPopover,
			Ease:         mui.Ease,
			ExitDuration: mui.MotionInteraction,
			Colors:       true,
			Shadows:      true,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	bubble.Children(func() {
		mui.PopoverTitle.Apply(ui.Text(c, entry.Heading)).TextColor(t.Text).SingleLine()
		if entry.Preview != "" {
			mui.PopoverBody.Apply(ui.Text(c, entry.Preview)).TextColor(t.Muted).MaxLines(2).Wrap()
		}
	})
}

// readLaterHighlightRail is the right rail: bright yellow marks map each saved
// highlight to its place in the article. Hover grows the nearest mark and
// shows its quote beside it; a click scrolls to the highlighted block.
func (w *Window) readLaterHighlightRail(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, blocks []core.ArticleBlock, highlights []core.ReadLaterHighlight) {
	st := &w.readLater
	st.highlightHover = -1
	anchors := readLaterHighlightAnchors(highlights, blocks, st.blocks, st.viewport, st.bodyScroll.Y)
	st.highlightAnchors = anchors
	st.highlightCount = len(anchors)
	zh := localeIsChinese(c.Locale())
	rail := ui.Column(c.Key("read-later-highlight-rail")).Width(readLaterRailWidth).Shrink(0).
		Role(ui.RoleGroup).Label(readLaterHighlightRailLabel(zh))
	if len(anchors) > 0 && st.highlightRail.W > 0 {
		if x, y, over := rail.PointerPosition(); over {
			st.highlightHover = readLaterHighlightIndexAt(st.highlightRail, anchors, st.highlightRail.X+x, st.highlightRail.Y+y)
		}
	}
	if st.highlightHover >= 0 && st.highlightHover < len(anchors) && rail.Clicked() {
		w.jumpReadLaterToBlock(anchors[st.highlightHover].Block)
	}
	rail.Draw(func(p *ui.Painter, r ui.Rect) {
		st.highlightRail = r
		rects := readLaterHighlightRects(r, anchors, st.highlightHover)
		if len(rects) > 0 && r.H > 2*readLaterTrackInsetY {
			p.Fill(ui.Rect{X: r.X + r.W - rssTickInsetX - 2, Y: r.Y + readLaterTrackInsetY, W: 1, H: r.H - 2*readLaterTrackInsetY}, t.BorderSoft, 0)
		}
		markColor := readLaterHighlightMark(t)
		for _, tick := range rects {
			p.Fill(tick, markColor, tick.H/2)
		}
	})
	if st.highlightHover >= 0 && st.highlightHover < len(anchors) {
		rail.Children(func() {
			w.readLaterHighlightPreview(c, t, anchors, st, zh)
		})
	}
}

func (w *Window) readLaterHighlightPreview(c *ui.Context, t mui.Tokens, anchors []readLaterHighlightAnchor, st *readLaterUIState, zh bool) {
	rects := readLaterHighlightRects(st.highlightRail, anchors, st.highlightHover)
	if st.highlightHover >= len(rects) {
		return
	}
	quote := readLaterPreviewQuote(anchors[st.highlightHover].Text, 96)
	lines := 0
	if quote != "" {
		lines = 2
	}
	r := readLaterPreviewRect(st.highlightRail, rects[st.highlightHover], readLaterPreviewWidth,
		readLaterPreviewHeight(lines), readLaterPreviewGap, readLaterPreviewMargin, false)
	title := "Highlight"
	if zh {
		title = "高亮"
	}
	if quote == "" {
		quote = "Marked passage"
		if zh {
			quote = "已标记的段落"
		}
	}
	bubble := ui.Column(c.Key("read-later-highlight-preview")).Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).
		Padding(mui.Space(2)).Gap(mui.Space(0.5)).Radius(mui.RadiusCard).
		Background(t.Surface).Border(mui.Hairline, t.Border).
		Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow).
		IgnoreInput(true).Role(ui.RoleGroup).Label(readLaterHighlightPreviewLabel(zh)).
		Transition(ui.ElementTransition{
			Duration:     mui.MotionPopover,
			Ease:         mui.Ease,
			ExitDuration: mui.MotionInteraction,
			Colors:       true,
			Shadows:      true,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	bubble.Children(func() {
		mui.PopoverTitle.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine()
		mui.PopoverBody.Apply(ui.Text(c, quote)).TextColor(t.Muted).MaxLines(2).Wrap()
	})
}

// readLaterSelectionPill is the floating action offered while a selection is
// waiting: save it as a highlight, or dismiss it. It keeps the live selection
// cached in the window state so pressing its button never loses the passage.
func (w *Window) readLaterSelectionPill(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, readerWidth float32) {
	st := &w.readLater
	zh := localeIsChinese(c.Locale())
	count := len(st.pendingRanges)
	label := fmt.Sprintf("%d passage%s selected", count, plural(count))
	if zh {
		label = fmt.Sprintf("已选择 %d 段", count)
	}
	saveLabel := "Save highlight"
	cancelLabel := "Cancel"
	if zh {
		saveLabel = "保存高亮"
		cancelLabel = "取消"
	}
	width := float32(280)
	left := max((readerWidth-width)/2, mui.Space(2))
	pill := ui.Row(c.Key("read-later-selection-pill")).Absolute().Left(left).Bottom(mui.Space(4)).
		Width(width).Height(40).Padding(mui.Space(2), mui.Space(3)).
		Radius(mui.RadiusCard).Background(t.Surface).Border(mui.Hairline, t.Border).
		Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow).
		AlignItems(ui.Center).Gap(mui.Space(2))
	pill.Children(func() {
		mui.Secondary.Apply(ui.Text(c, label)).TextColor(t.Muted).SingleLine().Grow(1)
		cancel := ui.ButtonBase(c.Key("read-later-selection-cancel")).Height(28).Padding(0, mui.Space(2)).
			Radius(mui.RadiusControl).Label(cancelLabel).Cursor(ui.CursorPointer).Transition(mui.Fade).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		cancel.Draw(func(p *ui.Painter, r ui.Rect) {
			if cancel.Hovered() || cancel.Pressed() {
				p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
			}
		})
		cancel.Children(func() {
			mui.Control.Apply(ui.Text(c, cancelLabel)).TextColor(t.Muted).SingleLine()
		})
		if cancel.Clicked() {
			w.cancelReadLaterSelection(c)
		}
		save := ui.ButtonBase(c.Key("read-later-selection-save")).Height(28).Padding(0, mui.Space(3)).
			Radius(mui.RadiusControl).Background(t.Accent).TextColor(t.AccentText).
			Label(saveLabel).Cursor(ui.CursorPointer).Transition(mui.Fade).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		save.Children(func() {
			mui.Control.Apply(ui.Text(c, saveLabel)).TextColor(t.AccentText).SingleLine()
		})
		if save.Clicked() {
			w.saveReadLaterSelection(c, item.ID)
		}
	})
}

// readLaterHighlightsPanel lists the open page's highlights with jump and
// remove actions, opened from the reader header's highlight button.
func (w *Window) readLaterHighlightsPanel(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, highlights []core.ReadLaterHighlight, readerWidth float32) {
	zh := localeIsChinese(c.Locale())
	title := fmt.Sprintf("Highlights (%d)", len(highlights))
	empty := "Select text in the page and save it to see highlights here."
	removeLabel := "Remove highlight"
	closeLabel := "Close highlights"
	if zh {
		title = fmt.Sprintf("高亮（%d）", len(highlights))
		empty = "在正文中选中文字并保存高亮后，这里会列出它们。"
		removeLabel = "移除高亮"
		closeLabel = "关闭高亮列表"
	}
	width := min(float32(300), max(readerWidth-16, 200))
	panel := ui.Column(c.Key("read-later-highlights-panel")).Absolute().Right(mui.Space(2)).Top(mui.Space(2)).
		Width(width).Padding(mui.Space(3)).Gap(mui.Space(1.5)).Radius(mui.RadiusCard).
		Background(t.Surface).Border(mui.Hairline, t.Border).
		Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow)
	panel.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			mui.SectionHeader.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine().Grow(1)
			close := ui.ButtonBase(c.Key("read-later-highlights-close")).Size(24, 24).Padding(0).
				Radius(mui.RadiusControl).Label(closeLabel).Tooltip(closeLabel).Cursor(ui.CursorPointer).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			close.Draw(func(p *ui.Painter, r ui.Rect) {
				if close.Hovered() || close.Pressed() {
					p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
				}
			})
			close.Children(func() {
				sfsymbols.Symbol(c, "xmark").Size(12).Color(t.Muted).Element.Role(ui.RoleNone)
			})
			if close.Clicked() {
				w.readLater.highlightsOpen = false
				w.invalidateMainWindow()
			}
		})
		if len(highlights) == 0 {
			mui.Secondary.Apply(ui.Text(c, empty)).TextColor(t.Muted).Wrap()
			return
		}
		list := ui.Column(c.Key("read-later-highlights-list")).FillWidth().Gap(mui.Space(1)).MaxHeight(240).Clip()
		list.Children(func() {
			for _, h := range highlights {
				h := h
				row := ui.Row(c.Key("read-later-highlight-row:" + h.ID)).FillWidth().AlignItems(ui.Center).Gap(mui.Space(1.5))
				row.Children(func() {
					jump := ui.ButtonBase(c.Key("read-later-highlight-jump:"+h.ID)).Grow(1).MinWidth(0).Height(40).
						Padding(mui.Space(2), mui.Space(2)).Radius(mui.RadiusControl).
						Label(h.Quote).Cursor(ui.CursorPointer).Transition(mui.Fade).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					jump.Draw(func(p *ui.Painter, r ui.Rect) {
						if jump.Hovered() || jump.Pressed() {
							p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
						}
					})
					jump.Children(func() {
						quote := h.Quote
						if strings.TrimSpace(quote) == "" {
							quote = "Marked passage"
							if zh {
								quote = "已标记段落"
							}
						}
						mui.Secondary.Apply(ui.Text(c, quote)).TextColor(t.Text).MaxLines(2).Wrap()
					})
					if jump.Clicked() && len(h.Ranges) > 0 {
						w.jumpReadLaterToBlock(h.Ranges[0].Block)
						w.readLater.highlightsOpen = false
						w.invalidateMainWindow()
					}
					remove := ui.ButtonBase(c.Key("read-later-highlight-remove:"+h.ID)).Size(24, 24).Padding(0).
						Radius(mui.RadiusControl).Label(removeLabel).Tooltip(removeLabel).
						Cursor(ui.CursorPointer).Transition(mui.Fade).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					remove.Draw(func(p *ui.Painter, r ui.Rect) {
						if remove.Hovered() || remove.Pressed() {
							p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
						}
					})
					remove.Children(func() {
						sfsymbols.Symbol(c, "trash").Size(13).Color(t.Muted).Element.Role(ui.RoleNone)
					})
					if remove.Clicked() {
						w.deleteReadLaterHighlight(c, h.ID)
					}
				})
			}
		})
	})
}
