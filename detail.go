package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
	"github.com/simon/youtube-reader/ui/imgcache"
)

// detailsDividerGrip is the width of the divider's hit area: the 1 pt line
// plus mui.Space(1) over either side. It is the board's 9 pt value, not a
// spacing step, so it lives beside the divider rather than in the token layer.
const detailsDividerGrip float32 = 9

// The floating detail panel keeps a 12 pt breathing margin from the top and
// bottom edges and a 20 pt margin from the right edge, matching the design
// screenshot's pane bounds, and slides in from beyond the right edge over the
// grid. The opening curve overshoots its target by 8% (easeOutBack with
// c=1.5) before settling, the jelly bounce the redesign asks for.
const (
	detailEdgeMargin    float32 = 12
	detailRightMargin   float32 = 20
	detailSlideGap      float32 = 8
	detailOpenDuration          = 420 * time.Millisecond
	detailCloseDuration         = 220 * time.Millisecond
)

// detailJellyEase is easeOutBack with c=1.5: it reaches its target at k=0.6,
// overshoots to 1.08, and settles at 1 at k=1.
func detailJellyEase(k float32) float32 {
	if k <= 0 {
		return 0
	}
	if k >= 1 {
		return 1
	}
	const c float32 = 1.5
	u := k - 1
	return 1 + (c+1)*u*u*u + c*u*u
}

// detailKeyStep is the pane width an arrow key asks for: the board's 8 pt.
var detailKeyStep = mui.Space(2)

// detailState is the detail pane's own state: where its width came from,
// where the open/close animation is, the video it shows while it closes,
// and the interaction state of the divider.
type detailState struct {
	seeded bool
	width  float32 // the user's width, always within minDetailsWidth..maxDetailsWidth

	started   bool
	openState bool
	from      float32
	shown     float32
	progress  float32
	start     time.Time
	animating bool
	takeFocus bool

	dragging  bool
	overshoot float32

	videoID      string
	video        core.Video
	hasVideo     bool
	errID        string
	errDismissed bool
	more         bool
	content      detailContent
	pane         ui.Handle
	close        ui.Handle

	returnFocus bool
	returnIndex int
}

type detailContent uint8

const (
	detailContentNone detailContent = iota
	detailContentVideo
	detailContentError
)

// detailWords are the video detail pane's words in the reader's language.
type detailWords struct {
	details, closeDetails, couldNotLoad, couldNotLoadBody, retry  string
	description, more, showLess, showFullDescription              string
	openOnYouTube, copyLink, favorite, unfavorite, read           string
	published, duration, channel, videoID                         string
	thumbnailUnavailable, loadingThumbnail                        string
	couldNotReload, stillUnavailable, couldNotCopy, linkCopied    string
	addedFavorites, removedFavorites, resizeDetails, videoDetails string
	resizeSidebar                                                 string
}

// detailCopy returns the detail pane's words in locale.
func detailCopy(locale string) detailWords {
	if localeIsChinese(locale) {
		return detailWords{
			details: "详情", closeDetails: "关闭详情", couldNotLoad: "无法加载此视频",
			couldNotLoadBody: "该视频可能已被删除，或你的列表已变化。请重试以重新加载。", retry: "重试",
			description: "描述", more: "更多", showLess: "收起", showFullDescription: "显示完整描述",
			openOnYouTube: "在 YouTube 上打开…", copyLink: "复制链接", favorite: "收藏", unfavorite: "已收藏", read: "已读",
			published: "发布时间", duration: "时长", channel: "频道", videoID: "视频 ID",
			thumbnailUnavailable: "缩略图不可用", loadingThumbnail: "正在加载缩略图",
			couldNotReload: "无法重新加载视频", stillUnavailable: "该视频仍不可用", couldNotCopy: "无法复制链接", linkCopied: "链接已复制",
			addedFavorites: "已加入收藏", removedFavorites: "已从收藏移除", resizeDetails: "调整详情面板大小", videoDetails: "视频详情",
			resizeSidebar: "调整边栏大小",
		}
	}
	return detailWords{
		details: "Details", closeDetails: "Close details", couldNotLoad: "Couldn't load this video",
		couldNotLoadBody: "It may have been removed, or your list changed. Try again to reload it.", retry: "Retry",
		description: "Description", more: "More", showLess: "Show less", showFullDescription: "Show the full description",
		openOnYouTube: "Open on YouTube…", copyLink: "Copy link", favorite: "Favorite", unfavorite: "Unfavorite", read: "Read",
		published: "Published", duration: "Duration", channel: "Channel", videoID: "Video ID",
		thumbnailUnavailable: "Thumbnail unavailable", loadingThumbnail: "Loading thumbnail",
		couldNotReload: "Couldn't reload videos", stillUnavailable: "This video is still unavailable", couldNotCopy: "Couldn't copy link", linkCopied: "Link copied",
		addedFavorites: "Added to favorites", removedFavorites: "Removed from favorites", resizeDetails: "Resize details pane", videoDetails: "Video details",
		resizeSidebar: "Resize sidebar",
	}
}

func (d *detailState) contentKind() detailContent {
	switch {
	case d.errID != "":
		return detailContentError
	case d.hasVideo:
		return detailContentVideo
	}
	return detailContentNone
}

// clampDetailsWidth keeps a pane width inside the board's 280-480 range.
func clampDetailsWidth(width float32) float32 {
	return clamp(width, minDetailsWidth, maxDetailsWidth)
}

// initialDetailsWidth turns a stored preference into a usable width: zero
// on first launch means the board's 340 default, and older settings that
// stored the removed 560 maximum come back inside the new range.
func initialDetailsWidth(pref float32) float32 {
	if pref <= 0 {
		pref = defaultDetailsWidth
	}
	return clampDetailsWidth(pref)
}

// detailsWidthForKey reports the pane width a divider key asks for, and
// whether the key is one of them. The divider sits left of the pane, so
// Left widens it and Right narrows it; Home and End follow the same
// direction, going to the widest and narrowest bounds.
func detailsWidthForKey(width float32, key ui.Key) (float32, bool) {
	switch key {
	case ui.KeyLeft:
		return clampDetailsWidth(width + detailKeyStep), true
	case ui.KeyRight:
		return clampDetailsWidth(width - detailKeyStep), true
	case ui.KeyHome:
		return maxDetailsWidth, true
	case ui.KeyEnd:
		return minDetailsWidth, true
	}
	return width, false
}

// detailWidthForRoom is the width the floating panel can show inside the
// available content width: up to 480 pt, shrinking with the window so the
// panel keeps its 12 pt margins and never overflows.
func detailWidthForRoom(width, available float32) float32 {
	room := available - detailEdgeMargin - detailRightMargin
	if room < minDetailsWidth {
		room = minDetailsWidth
	}
	return clamp(width, minDetailsWidth, min(maxDetailsWidth, room))
}

func (w *Window) view(c *ui.Context) {
	w.ensureWorkspaceInit()
	c.OnWindowShortcut(ui.Cmd, ui.Key1, func() { w.selectWorkspaceByIndex(0) })
	c.OnWindowShortcut(ui.Cmd, ui.Key2, func() { w.selectWorkspaceByIndex(1) })
	c.OnWindowShortcut(ui.Cmd, ui.Key3, func() { w.selectWorkspaceByIndex(2) })
	c.OnWindowShortcut(ui.Cmd, ui.Key4, func() { w.selectWorkspaceByIndex(3) })

	t := c.Theme()
	settings := windowSettings(w.app)
	tokens, themed := resolveWindowAppearance(t, settings)
	d := &w.detail

	windowTotal := windowWidth(c)
	areaTotal := w.contentAreaWidth(c)
	if !d.seeded {
		d.seeded = true
		d.width = initialDetailsWidth(settings.DetailsWidth)
	}
	w.seedRSSLayout(settings.RSSListWidth)

	selectedID := w.app.SelectedVideoID
	if w.activeWorkspaceName() != WorkspaceVideos {
		selectedID = ""
	}
	if selectedID != "" {
		if v, ok := w.app.VideoByID(selectedID); ok {
			if d.videoID != selectedID {
				d.more = false
			}
			d.videoID, d.video, d.hasVideo, d.errID = selectedID, v, true, ""
			d.errDismissed = false
		} else {
			d.videoID, d.hasVideo, d.errID = "", false, selectedID
			d.errDismissed = false
		}
	}
	open := selectedID != "" || (d.errID != "" && !d.errDismissed)

	content := d.contentKind()
	if open && d.content != detailContentNone && d.content != content && d.pane.FocusWithin(c) {
		d.close.Focus()
	}
	d.content = content

	fitted := detailWidthForRoom(d.width, areaTotal)
	shown := w.advanceDetails(c, open, fitted)
	// The detail panel now floats over the grid, so it takes no width from
	// the sidebar or the content. The RSS workspace's reader remains adaptive.
	// The rail takes its 60 pt from the window before the columns share the
	// rest. In RSS at the minimum window the article column would fall below
	// its filter strip's room, so the sidebar's room is fitted against the
	// pane area less the rail's share again: the sidebar yields that width
	// before the list gives up the search field, Unread box and count.
	sidebarTotal := areaTotal
	if w.activeWorkspaceName() == WorkspaceRSS {
		if w.railShown {
			sidebarTotal -= railWidth
		}
		w.sidebarWidth = boundedRSSSidebarWidth(settings.SidebarWidth, sidebarTotal)
	} else {
		w.sidebarWidth = boundedSidebarWidth(settings.SidebarWidth, 0, areaTotal)
	}
	sidebar := w.sidebarWidth
	d.shown = shown

	// Videos, RSS, Read Later and WeRead share the collapsible library sidebar
	// beside the rail (Read Later also folds it away while the reader is
	// maximized).
	sbHidden := w.sidebarHidden || w.readLaterMaximized()
	sbWidthFrac, sbOpacity, sbAnim := w.sidebarToggleMotion(c, sbHidden)
	showSidebar := !sbHidden || sbAnim
	sbDisplayW := sidebar * sbWidthFrac
	if !sbAnim {
		if sbHidden {
			sbDisplayW = 0
		} else {
			sbDisplayW = sidebar
		}
	}
	renderBody := func() {
		bodyRow := ui.Row(c).Fill().AlignItems(ui.Stretch)
		if w.anyModalOpen() && !w.effectiveReduceMotion(c) {
			bodyRow.Scale(0.985, 0.985)
		}
		bodyRow.Children(func() {
			// Zone A hook: a folded sidebar has no column, split or grip.
			layoutSidebar := sbDisplayW
			var line ui.Element
			if !showSidebar || sbDisplayW <= 0.5 {
				layoutSidebar = 0
			} else {
				sbCol := ui.Column(c).Width(sbDisplayW).Shrink(0).Clip()
				if sbAnim && sbOpacity < 0.999 {
					sbCol.Opacity(sbOpacity)
				}
				sbCol.Children(func() {
					w.sidebar(c, tokens)
				})
				if !sbHidden {
					line = w.sidebarDivider(c, tokens, sidebar, 0, sidebarTotal)
				}
			}
			ui.Column(c).Grow(1).MinWidth(0).Clip().Children(func() {
				dy, op, anim := w.workspaceEnterMotion(c, "ws:"+w.activeWorkspaceName())
				area := ui.Column(c).Fill()
				if anim {
					area.Translate(0, dy).Opacity(op)
				}
				area.Children(func() {
					w.mainArea(c, tokens, shown, layoutSidebar)
				})
			})
			if !sbHidden && !sbAnim {
				w.sidebarDividerGrip(c, tokens, line, sidebar, shown, sidebarTotal)
			}
		})
		if d.progress > 0 || open {
			w.detailOverlay(c, tokens, d.progress, shown, windowTotal)
		}
	}
	if w.inShell {
		renderBody()
	} else {
		ui.Themed(c, &themed).Fill().Background(tokens.App).Children(renderBody)
	}

	if d.returnFocus {
		d.returnFocus = false
		if d.returnIndex >= 0 {
			w.grid.ScrollIntoView(d.returnIndex)
		}
		w.grid.Focus(c)
	}
	if !open && !d.animating && d.progress <= 0 {
		d.videoID, d.video, d.hasVideo, d.more = "", core.Video{}, false, false
		d.errID, d.errDismissed = "", false
	}
}

// mainArea lays out the active workspace in the row beside the sidebar. The
// video grid keeps the whole row: the floating detail panel overlays it
// instead of taking a column, so the grid never re-columns for the panel.
func (w *Window) mainArea(c *ui.Context, t mui.Tokens, shown, sidebar float32) {
	w.contentPane = ui.Element{}
	rowWidth := w.contentAreaWidth(c) - sidebar
	if sidebar > 0 {
		rowWidth -= splitDividerWidth()
	}

	switch w.activeWorkspaceName() {
	case WorkspaceRSS:
		w.rssMainArea(c, t, rowWidth)
		return
	case WorkspaceReadLater:
		w.readLaterMainArea(c, t, rowWidth)
		return
	case WorkspaceWeChatNotes:
		w.wechatNotesMainArea(c, t, rowWidth)
		return
	}

	// The grid keeps the whole row: the detail panel floats above it from
	// the right instead of taking a column out of the layout.
	w.contentWidth = max(rowWidth, 0)
	w.gridAvailableWidth = w.contentWidth
	w.contentPane = ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		w.content(c, t)
	})
}

// advanceDetails drives the panel's slide progress: 0 is off the right edge
// and 1 is at rest. Opening uses the 420 ms jelly curve that overshoots to
// 1.08 before settling; closing uses the 220 ms ease-out. The width itself
// changes only when fitted to the window. Reduce Motion goes straight to the
// target.
func (w *Window) advanceDetails(c *ui.Context, open bool, fitted float32) float32 {
	d := &w.detail
	target := float32(0)
	if open {
		target = 1
	}
	if !d.started {
		d.started = true
		d.openState = open
		d.progress = target
		d.shown = fitted
		if open {
			d.takeFocus = true
		}
		return d.shown
	}
	d.shown = fitted
	if open != d.openState {
		d.openState = open
		d.from = d.progress
		d.start = c.Now()
		d.animating = true
		d.overshoot = 0
		if open {
			d.takeFocus = true
		}
	}
	if !d.animating {
		d.progress = target
		return d.shown
	}
	if prefersReducedMotion(c, windowSettings(w.app)) {
		d.animating = false
		d.progress = target
		return d.shown
	}
	duration := detailCloseDuration
	if open {
		duration = detailOpenDuration
	}
	k := float32(c.Now().Sub(d.start)) / float32(duration)
	if k >= 1 {
		d.animating = false
		d.progress = target
		return d.shown
	}
	if k < 0 {
		k = 0
	}
	if open {
		d.progress = d.from + (1-d.from)*detailJellyEase(k)
	} else {
		d.progress = d.from * (1 - mui.Ease(k))
	}
	c.AnimationFrame()
	return d.shown
}

// sidebarDividerGrip is the drag handle's width over the 1 pt line, the
// split's 6 pt value. It is the handle's size, not a spacing step.
const sidebarDividerGrip float32 = 6

// sidebarKeyStep is the sidebar width an arrow key asks for.
var sidebarKeyStep = mui.Space(2.5)

// sidebarDivider is the 1 pt line between the navigation column and the
// content. A press focuses it and the arrows step it. The floating detail
// panel takes no room from the sidebar, so only the window's room for the
// grid's minimum bounds the drag; the stored width is kept while it is
// squeezed, and the drag writes only widths the user can see. The drag handle
// is committed after the content column so its whole area, on either side of
// the line, receives the pointer.
func (w *Window) sidebarDivider(c *ui.Context, t mui.Tokens, shown, detailShown, total float32) ui.Element {
	line := ui.Box(c).Key("sidebar-divider").Width(splitDividerWidth()).FillHeight().
		Focusable().Role(ui.RoleSplitter).Label(detailCopy(c.Locale()).resizeSidebar).
		Range(float64(minSidebarWidth), float64(maxSidebarWidth), float64(shown)).
		Step(float64(sidebarKeyStep)).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	line.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, t.Border, 0)
	})
	if line.Shortcut(0, ui.KeyLeft) {
		w.setSidebarWidth(shown-sidebarKeyStep, detailShown, total)
	}
	if line.Shortcut(0, ui.KeyRight) {
		w.setSidebarWidth(shown+sidebarKeyStep, detailShown, total)
	}
	return line
}

// sidebarDividerGrip carries the drag, the col-resize cursor and the hover
// ink for the line. It is built after the content column, over both sides of
// the seam, so a press 2 pt either side of the line works.
func (w *Window) sidebarDividerGrip(c *ui.Context, t mui.Tokens, line ui.Element, width, detailShown, total float32) {
	handle := ui.Box(c).Absolute().Top(0).FillHeight().Width(sidebarDividerGrip).
		Left(width - (sidebarDividerGrip-splitDividerWidth())/2).Cursor(ui.CursorResizeEW)
	dx, _, held := handle.Dragged()
	switch {
	case held:
		line.Focus()
		if dx != 0 {
			w.dragSidebar(dx, width, detailShown, total)
		}
	case w.sidebarDragging:
		w.sidebarDragging = false
		w.sidebarOvershoot = 0
	}
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		if handle.Hovered() || w.sidebarDragging {
			x := r.X + (sidebarDividerGrip-splitDividerWidth())/2
			p.Fill(ui.Rect{X: x, Y: r.Y, W: splitDividerWidth(), H: r.H}, t.Accent, 0)
		}
	})
}

// dragSidebar moves the divider by dx DIPs from the width on screen, keeping
// the pointer's blocked travel so coming back moves the divider only once the
// pointer is over it again.
func (w *Window) dragSidebar(dx, shown, detailShown, total float32) {
	if !w.sidebarDragging {
		w.sidebarDragging = true
		w.sidebarOvershoot = 0
	}
	room := w.sidebarRoom(detailShown, total)
	want := shown + dx + w.sidebarOvershoot
	next := clamp(want, minSidebarWidth, room)
	w.sidebarOvershoot = want - next
	if next == shown {
		return
	}
	w.sidebarWidth = next
	w.persistSidebarWidth(next)
}

// setSidebarWidth commits a divider key's width, keeping it inside the range
// the split's arrows used: the pane's room bounds the widest it can show.
func (w *Window) setSidebarWidth(width, detailShown, total float32) {
	room := w.sidebarRoom(detailShown, total)
	next := clamp(width, minSidebarWidth, room)
	if next == w.sidebarWidth {
		return
	}
	w.sidebarWidth = next
	w.persistSidebarWidth(next)
}

// detailOverlay draws the floating detail panel over the content: the panel
// sliding in from beyond the right edge with the jelly overshoot, its resize
// grip, and the outside-press dismissal. It stays non-modal so the toolbar
// and sidebar keep working while the panel is open; a press anywhere outside
// the panel or its seam closes it.
func (w *Window) detailOverlay(c *ui.Context, t mui.Tokens, progress, width, total float32) {
	d := &w.detail
	words := detailCopy(c.Locale())
	ui.Overlay(c, func() {
		travel := width + detailRightMargin + detailSlideGap
		offset := (1 - progress) * travel
		panel := ui.Column(c.Key("details-panel")).Absolute().
			Right(detailRightMargin).Top(toolbarHeight+detailEdgeMargin).Bottom(detailEdgeMargin).Width(width).
			Background(t.Surface).Radius(mui.RadiusWindow).Border(mui.Hairline, t.Border).
			Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow).
			Clip().Translate(offset, 0).Bind(&d.pane).
			Role(ui.RoleDialog).Label(words.videoDetails).
			OnShortcut(0, ui.KeyEscape, func() {
				w.closeDetails(c)
			})
		panel.Children(func() {
			w.detailHeader(c, t)
			switch {
			case d.errID != "":
				w.detailError(c, t)
			case d.hasVideo:
				w.detailVideo(c, t, d.video)
			}
		})

		line := w.detailsSplitter(c, t, width, total)
		grip := w.detailsSplitterGrip(c, t, line, width, total)

		// A press on the grid closes the panel; presses on the toolbar and
		// sidebar keep their own action, and a press on the seam beside the
		// panel resizes instead of dismissing.
		onSeam := line.PressedInside() || grip.PressedInside()
		onContent := w.contentPane.PressedInside()
		if (onContent && !onSeam && panel.PressedOutside()) || panel.OverlayShortcut(0, ui.KeyEscape) {
			w.closeDetails(c)
		}
	})
}

// detailsSplitter is the focusable 1 pt seam just left of the floating panel.
// Arrow keys resize the panel, Home and End go to its bounds, and Escape
// closes it. Its grip, committed after it, carries the drag and the pointer.
func (w *Window) detailsSplitter(c *ui.Context, t mui.Tokens, width, total float32) ui.Element {
	d := &w.detail
	seam := total - detailRightMargin - width - splitDividerWidth()
	line := ui.Box(c).Key("details-divider").Absolute().Top(toolbarHeight+detailEdgeMargin).Bottom(detailEdgeMargin).
		Left(seam).Width(splitDividerWidth()).
		Focusable().Role(ui.RoleSplitter).Label(detailCopy(c.Locale()).resizeDetails).
		Range(float64(minDetailsWidth), float64(maxDetailsWidth), float64(d.shown)).
		Step(float64(detailKeyStep)).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
		OnShortcut(0, ui.KeyEscape, func() {
			w.closeDetails(c)
		})
	settled := detailWidthForRoom(d.width, total)
	room := detailWidthForRoom(maxDetailsWidth, total)
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd} {
		next, ok := detailsWidthForKey(settled, key)
		if !ok || !line.Shortcut(0, key) {
			continue
		}
		if next > room && d.width > next {
			continue
		}
		w.setDetailsWidth(next, true)
	}
	return line
}

// detailsSplitterGrip carries the drag, the col-resize cursor and the
// double-click reset for the panel's left seam.
func (w *Window) detailsSplitterGrip(c *ui.Context, t mui.Tokens, line ui.Element, width, total float32) ui.Element {
	d := &w.detail
	seam := total - detailRightMargin - width - splitDividerWidth()
	handle := ui.Box(c).Key("details-divider-grip").Absolute().Top(toolbarHeight + detailEdgeMargin).Bottom(detailEdgeMargin).
		Left(seam - (detailsDividerGrip-splitDividerWidth())/2).Width(detailsDividerGrip).
		Cursor(ui.CursorResizeEW)
	dx, _, held := handle.Dragged()
	if held {
		line.Focus()
		if !d.dragging {
			d.dragging = true
			d.overshoot = 0
		}
		if dx != 0 {
			w.dragDetails(dx, total)
		}
	} else if d.dragging {
		d.dragging = false
		w.persistDetailsWidth()
	}
	if handle.DoubleClicked() {
		w.setDetailsWidth(defaultDetailsWidth, true)
	}
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		if handle.Hovered() || d.dragging {
			x := r.X + (detailsDividerGrip-splitDividerWidth())/2
			p.Fill(ui.Rect{X: x, Y: r.Y, W: splitDividerWidth(), H: r.H}, t.Accent, 0)
		}
	})
	return handle
}

// contentAreaWidth is the window width available to the panes: the whole
// window when the view is tested on its own, or the window less the
// navigation rail when the window shell hosts it.
func (w *Window) contentAreaWidth(c *ui.Context) float32 {
	width := windowWidth(c)
	if w.railShown {
		width -= railWidth
	}
	return width
}

// detailFitWidth is the width the floating panel fits inside: the whole
// window, since it overlays the sidebar and grid alike and keeps its own
// margins inside that width.
func (w *Window) detailFitWidth(c *ui.Context) float32 {
	return windowWidth(c)
}

// dragDetails moves the panel seam by dx DIPs, keeping the pointer on it
// rather than burning the overshoot when it goes past a bound. The floating
// panel may use the room the window leaves inside its margins.
func (w *Window) dragDetails(dx, rowWidth float32) {
	d := &w.detail
	room := detailWidthForRoom(maxDetailsWidth, rowWidth)
	settled := detailWidthForRoom(d.width, rowWidth)
	want := settled - dx + d.overshoot
	next := clamp(want, minDetailsWidth, room)
	d.overshoot = want - next
	width := want
	if want > room && d.width > width {
		width = d.width
	}
	d.width = clampDetailsWidth(width)
	d.shown = next
	d.animating = false
}

// setDetailsWidth commits a width from a key or a double click. The frame in
// flight keeps the width it was laid out with, so the pane and the grid share
// one width; advanceDetails shows the new one on the next frame. The choice is
// saved at once because no drag is in flight.
func (w *Window) setDetailsWidth(width float32, persist bool) {
	d := &w.detail
	d.width = clampDetailsWidth(width)
	d.animating = false
	d.overshoot = 0
	if persist {
		w.persistDetailsWidth()
	}
}

// persistDetailsWidth writes the pane width once, when the user lets go.
func (w *Window) persistDetailsWidth() {
	width := w.detail.width
	_, _ = w.app.updateSettings(func(s *core.Settings) bool {
		if s.DetailsWidth == width {
			return false
		}
		s.DetailsWidth = width
		return true
	})
}

// closeDetails hides the pane and gives the keyboard back to the grid.
func (w *Window) closeDetails(c *ui.Context) {
	d := &w.detail
	if w.selectedIndex != nil {
		d.returnIndex = *w.selectedIndex
	}
	if d.dragging {
		// A close in the middle of a drag still saves what the pointer
		// last chose, because no further release frame may come.
		d.dragging = false
		w.persistDetailsWidth()
	}
	if d.errID != "" {
		d.errDismissed = true
	}
	w.app.SelectedVideoID = ""
	// Settings is its own window now, so closing the pane always hands the
	// keyboard back to the grid.
	d.returnFocus = true
}

func (w *Window) detailHeader(c *ui.Context, t mui.Tokens) {
	head := ui.Row(c).Height(mui.Space(10)).Shrink(0).Padding(0, mui.Space(3), 0, mui.Space(4)).
		Gap(mui.Space(2)).AlignItems(ui.Center)
	head.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	head.Children(func() {
		words := detailCopy(c.Locale())
		mui.SectionHeader.Apply(ui.Text(c, words.videoDetails)).TextColor(t.Muted).SingleLine().Grow(1)
		if w.detail.content == detailContentVideo && w.detail.video.ID != "" {
			v := w.detail.video
			copied := detailCopySuccessID == v.ID && !detailCopySuccessAt.IsZero() && time.Since(detailCopySuccessAt) < 1600*time.Millisecond
			copyBtn := ui.ButtonBase(c).Key("details-copy-link-top").Size(mui.Space(7), mui.Space(7)).
				Radius(mui.RadiusControl).Border(0, ui.Color{}).Background(ui.Color{}).
				Cursor(ui.CursorPointer).Transition(mui.Fade).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
				Role(ui.RoleButton).Label(words.copyLink).Tooltip(words.copyLink)
			copyBtn.Children(func() {
				w.copySwapIcon(c, "detail-copy:"+v.ID, mui.IconCopy, t.Muted, t.Success, 15, copied)
			})
			copyBtn.OnClick(func() {
				c.WriteClipboardThen(youtubeWatchURL(v.ID), func(err error) {
					if err != nil {
						w.toast(c, words.couldNotCopy, true)
						return
					}
					detailCopySuccessID = v.ID
					detailCopySuccessAt = time.Now()
					w.noteCopied("detail-copy:"+v.ID, c.Now())
					w.toast(c, words.linkCopied, false)
					w.invalidateMainWindow()
				})
			})
		}
		close := ui.ButtonBase(c).Key("details-close").Size(mui.Space(7), mui.Space(7)).
			Radius(mui.RadiusControl).Border(0, ui.Color{}).Background(ui.Color{}).
			TextColor(t.Muted).Cursor(ui.CursorPointer).Transition(mui.Fade).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
			Role(ui.RoleButton).Label(detailCopy(c.Locale()).closeDetails).Tooltip(detailCopy(c.Locale()).closeDetails).Bind(&w.detail.close)
		if w.detail.takeFocus {
			close.AutoFocus()
			w.detail.takeFocus = false
		}
		close.Children(func() {
			sfsymbols.Symbol(c, "xmark").Size(mui.Space(4)).Color(t.Muted).Element.Role(ui.RoleNone)
		})
		close.Draw(func(p *ui.Painter, r ui.Rect) {
			switch {
			case close.Pressed():
				p.Fill(r, t.Face(mui.Active, false, false).Background, mui.RadiusControl)
			case close.Hovered():
				p.Fill(r, t.Face(mui.Hover, false, false).Background, mui.RadiusControl)
			}
		})
		close.OnClick(func() {
			w.closeDetails(c)
		})
	})
}

func (w *Window) detailError(c *ui.Context, t mui.Tokens) {
	ui.Column(c).Grow(1).Padding(mui.Space(4), mui.Space(4), mui.Space(4)+mui.ScrollBottomInset, mui.Space(4)).Gap(mui.Space(3)).Children(func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Start).Children(func() {
			sfsymbols.Symbol(c, "exclamationmark.triangle").Size(mui.Space(4)).Color(t.Danger).Element.Role(ui.RoleNone)
			words := detailCopy(c.Locale())
			mui.SectionHeader.Apply(ui.Text(c, words.couldNotLoad)).TextColor(t.Text).Wrap().Grow(1)
		})
		mui.Body.Apply(ui.Text(c, detailCopy(c.Locale()).couldNotLoadBody)).
			TextColor(t.Muted).Wrap()
		w.detailAction(c, t, "details-retry", detailCopy(c.Locale()).retry, false, func() {
			w.retryDetails(c)
		})
	})
}

func (w *Window) retryDetails(c *ui.Context) {
	words := detailCopy(frameLocale(c))
	id := w.detail.errID
	if err := w.app.reload(); err != nil {
		w.toast(c, words.couldNotReload, true)
		return
	}
	v, ok := w.app.VideoByID(id)
	if !ok {
		w.toast(c, words.stillUnavailable, true)
		return
	}
	w.detail.videoID, w.detail.video, w.detail.hasVideo, w.detail.more = id, v, true, false
	w.detail.errID = ""
	w.app.SelectedVideoID = id
}

var (
	detailCopySuccessAt time.Time
	detailCopySuccessID string
	detailFavBounceAt   time.Time
	detailFavBounceID   string
)

func (w *Window) detailVideo(c *ui.Context, t mui.Tokens, v core.Video) {
	d := &w.detail
	innerWidth := max(d.shown-2*mui.Space(4), 0)

	body := ui.Scroll(c.Key(v.ID)).Grow(1).MinWidth(0).
		Padding(mui.Space(4), mui.Space(4), mui.Space(4)+mui.ScrollBottomInset, mui.Space(4)).Gap(mui.Space(3))
	body.Children(func() {
		w.detailHero(c, t, v, innerWidth)

		mui.DetailTitle.Apply(ui.Text(c, v.Title)).TextColor(t.Text).Wrap()

		w.detailMeta(c, t, v)

		if desc := strings.TrimSpace(v.Description); desc != "" {
			ui.Column(c).Gap(10).Children(func() {
				for _, para := range strings.Split(desc, "\n\n") {
					if para = strings.TrimSpace(para); para == "" {
						continue
					}
					ui.Text(c, para).FontSize(12.5).LineHeight(1.65).TextColor(t.Text).Wrap()
				}
			})
		}
	})

	actions := ui.Column(c).Shrink(0).Padding(mui.Space(3), mui.Space(4), mui.Space(4)+mui.ScrollBottomInset, mui.Space(4)).
		Gap(mui.Space(2))
	actions.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	actions.Children(func() {
		words := detailCopy(c.Locale())
		zh := localeIsChinese(c.Locale())
		ui.Row(c).Gap(mui.Space(2)).Children(func() {
			openLabel := "Open on YouTube"
			if zh {
				openLabel = "在 YouTube 打开"
			}
			openBtn := ui.ButtonBase(c.Key("details-open-youtube")).Height(mui.Space(7.5)).Padding(0, mui.Space(3)).
				Radius(mui.RadiusControl).Background(t.Accent).TextColor(t.AccentText).
				Cursor(ui.CursorPointer).Grow(7).Basis(0).MinWidth(0).Center().
				Label(openLabel).Role(ui.RoleButton).Transition(mui.Fade).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			openBtn.Children(func() {
				ui.Row(c).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, mui.IconExternal).Size(13, 13).TextColor(t.AccentText).Role(ui.RoleNone)
					mui.Control.Apply(ui.Text(c, openLabel)).TextColor(t.AccentText).SingleLine()
				})
			})
			openBtn.OnClick(func() {
				w.app.MarkRead(v)
				c.OpenURL(youtubeWatchURL(v.ID))
			})

			isFav := w.app.Sync.IsFavorite(v.ID)
			popKey := "video-fav:" + v.ID
			popScale := w.favPopScale(c, popKey)
			label := words.favorite
			favIcon := mui.IconStar
			favColor := t.Text
			if isFav {
				label = words.unfavorite
				favIcon = mui.IconStarFill
				favColor = ui.Hex("#F5C451")
			}
			favBtn := ui.ButtonBase(c.Key("details-favorite")).Height(mui.Space(7.5)).Padding(0, mui.Space(2.5)).
				Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
				Cursor(ui.CursorPointer).Grow(3).Basis(0).MinWidth(0).Center().
				Label(label).Role(ui.RoleButton).Transition(mui.Fade).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			if popScale != 1 {
				favBtn.Scale(popScale, popScale)
			}
			favBtn.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if ringScale, ringOp, ringOn := w.ringConfirmMotion(c, popKey); ringOn && ringOp > 0 {
					dw := r.W * (ringScale - 1) * 0.5
					dh := r.H * (ringScale - 1) * 0.5
					ringRect := ui.Rect{X: r.X - dw, Y: r.Y - dh, W: r.W + 2*dw, H: r.H + 2*dh}
					p.Stroke(ringRect, t.Accent.Alpha(ringOp), mui.RadiusControl*ringScale, 1.5)
				}
			})
			favBtn.Children(func() {
				ui.Row(c).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, favIcon).Size(12, 12).TextColor(favColor).Role(ui.RoleNone)
					mui.Control.Apply(ui.Text(c, label)).TextColor(t.Text).SingleLine()
				})
			})
			favBtn.OnClick(func() {
				w.app.ToggleFavorite(v)
				w.startFavPop(c, popKey)
				if w.app.Sync.IsFavorite(v.ID) {
					w.toast(c, words.addedFavorites, false)
				} else {
					w.toast(c, words.removedFavorites, false)
				}
				w.invalidateMainWindow()
			})
		})

		isRead := w.app.Sync.IsRead(v.ID)
		markLabel := "Mark read"
		if zh {
			markLabel = "标记为已看"
		}
		if isRead {
			markLabel = "Watched"
			if zh {
				markLabel = "已看"
			}
		}
		markBtn := ui.ButtonBase(c.Key("details-mark-read")).Height(mui.Space(7)).FillWidth().
			Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
			Center().Label(markLabel).Role(ui.RoleButton).Transition(mui.Fade).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		if isRead {
			markBtn = markBtn.Disabled(true)
		} else {
			markBtn = markBtn.Cursor(ui.CursorPointer)
		}
		markBtn.Children(func() {
			col := t.Text
			if isRead {
				col = t.Muted
			}
			mui.Control.Apply(ui.Text(c, markLabel)).TextColor(col).SingleLine()
		})
		if !isRead {
			markBtn.OnClick(func() {
				markedToast := markedToastText(zh)
				if w.app.UnreadOnly {
					w.startCollapse(c, "vid-card:"+v.ID, func() {
						w.app.MarkRead(v)
						w.toast(c, markedToast, false)
						w.invalidateMainWindow()
					})
					c.Invalidate()
					return
				}
				w.app.MarkRead(v)
				w.toast(c, markedToast, false)
				w.invalidateMainWindow()
			})
		}
	})
}

// markedToastText returns the toast a video shows after it is marked watched;
// read state is globally monotonic, so there is no unread counterpart.
func markedToastText(zh bool) string {
	markedToast := "Marked as read"
	if zh {
		markedToast = "已标记为已看"
	}
	if override := os.Getenv("FOLIO_FIXTURE_MARKED_TOAST"); override != "" {
		markedToast = override
	}
	return markedToast
}

// detailHeroSide is the hero bitmap's longest side. It is fixed at the
// widest pane's 2x, so the open/close animation, a divider drag and a window
// resize all reuse one decoded image instead of asking netimage for a new
// size on every frame.
const detailHeroSide = int(maxDetailsWidth * 2)

// detailHero is the 16:9 header image. While the network image comes it
// is a neutral surface with one small spinner, so the pane keeps its
// geometry and never shows invented content.
func (w *Window) detailHero(c *ui.Context, t mui.Tokens, v core.Video, width float32) {
	height := width * 9 / 16
	frame := ui.Row(c).Height(height).FillWidth().Radius(mui.RadiusCard).Clip().
		Background(t.SurfaceAlt).Center()
	if v.ThumbnailURL == "" {
		frame.Children(func() {
			sfsymbols.Symbol(c, "play.fill").Size(mui.Space(7)).Color(t.Muted).Element.Role(ui.RoleNone)
		})
		return
	}
	src, err := imgcache.Load(c, v.ThumbnailURL, imgcache.Options{MaxSide: detailHeroSide})
	switch {
	case src != nil:
		frame.Children(func() {
			ui.Image(c, src).Fit(ui.Cover).Fill()
			if dur := formatVideoDuration(v.Duration); dur != "" {
				ui.Row(c).Key("detail-hero-duration:"+v.ID).Absolute().Bottom(8).Right(8).
					Height(20).Padding(0, 7).Radius(5).Background(ui.RGBA(16, 17, 20, videoCardDurationAlpha)).
					AlignItems(ui.Center).Children(func() {
					ui.Text(c, dur).FontSize(11).FontWeight(500).TextColor(ui.Hex("#FFFFFF")).SingleLine()
				})
			}
		})
	case err != nil:
		frame.Tooltip(detailCopy(c.Locale()).thumbnailUnavailable).Children(func() {
			sfsymbols.Symbol(c, "play.fill").Size(mui.Space(7)).Color(t.Muted).Element.Role(ui.RoleNone)
		})
	default:
		frame.Children(func() {
			ui.Spinner(c).Size(mui.Space(4), mui.Space(4)).TextColor(t.Muted).Label(detailCopy(c.Locale()).loadingThumbnail)
		})
	}
}

func (w *Window) detailMeta(c *ui.Context, t mui.Tokens, v core.Video) {
	meta := ui.Row(c).Gap(mui.Space(1.5)).AlignItems(ui.Center).Wrap()
	meta.Children(func() {
		mui.ChannelAvatar(c, t, v.AvatarURL, v.ChannelTitle, 20)
		first := true
		add := func(text string, color ui.Color) {
			if !first {
				detailMetaText(c, t, "·").TextColor(t.Faint)
			}
			first = false
			detailMetaText(c, t, text).TextColor(color)
		}
		if v.ChannelTitle != "" {
			add(v.ChannelTitle, t.Muted)
		}
		if stamp := strings.TrimSpace(v.PublishedAt); stamp != "" {
			add(compactRelativeAge(v.PublishedAt, w.app.clockNow()), t.Muted)
		}
	})
}

// detailFacts is the structured tail: a hairline, then 12 pt labels on the
// left and 13 pt values on the right, 12 pt apart with rows 8 pt apart.
func (w *Window) detailFacts(c *ui.Context, t mui.Tokens, v core.Video) {
	ui.Column(c).Gap(mui.Space(2)).Children(func() {
		ui.Box(c).Height(mui.Hairline).FillWidth().Background(t.BorderSoft)
		words := detailCopy(c.Locale())
		detailFact(c, t, words.published, publishedLabelIn(c.Locale(), v.PublishedAt))
		detailFact(c, t, words.duration, detailDuration(v.Duration))
		detailFact(c, t, words.channel, v.ChannelTitle)
		detailFact(c, t, words.videoID, v.ID)
	})
}

func detailFact(c *ui.Context, t mui.Tokens, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Row(c).AlignItems(ui.Baseline).Gap(mui.Space(3)).Children(func() {
		mui.Secondary.Apply(ui.Text(c, label)).TextColor(t.Muted).SingleLine().Shrink(0)
		mui.Control.Apply(ui.Text(c, value)).TextColor(t.Text).FontFeatures("tnum").
			TextAlign(ui.End).SingleLine().Grow(1)
	})
}

// detailAction is a 28 pt action face drawn from the shared tokens. The
// primary is the accent fill; the secondaries are neutral.
func (w *Window) detailAction(c *ui.Context, t mui.Tokens, key, label string, primary bool, onClick func()) ui.Element {
	face := t.Face(mui.Default, primary, false)
	el := ui.ButtonBase(c).Key(key).Height(mui.Space(7)).
		Padding(0, mui.Space(3)).Radius(mui.RadiusControl).Border(mui.Hairline, face.Border).
		Background(face.Background).TextColor(face.Text).Cursor(ui.CursorPointer).
		Transition(mui.Fade).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	el.Children(func() {
		mui.Control.Apply(ui.Text(c, label)).SingleLine()
	})
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		hover := ui.Rect{X: r.X - mui.Hairline, Y: r.Y - mui.Hairline, W: r.W + 2*mui.Hairline, H: r.H + 2*mui.Hairline}
		switch {
		case el.Pressed():
			p.Fill(hover, t.Face(mui.Active, primary, false).Background, mui.RadiusControl)
		case el.Hovered():
			p.Fill(hover, t.Face(mui.Hover, primary, false).Background, mui.RadiusControl)
		}
	})
	el.OnClick(onClick)
	return el
}

func detailMetaText(c *ui.Context, t mui.Tokens, text string) ui.Element {
	return mui.Secondary.Apply(ui.Text(c, text)).TextColor(t.Muted).FontFeatures("tnum").SingleLine()
}

// descriptionOverflows reports whether the description needs the More
// disclosure: it wraps to more lines than the six the clamped text shows.
// MeasureText cannot tell: it includes hard newlines and its natural line
// height is not the fixed 18 pt the clamped text draws, so the shaped line
// count is the honest measure.
func descriptionOverflows(text string, width float32) bool {
	if width <= 0 {
		return false
	}
	layout := ui.ShapeText(text, ui.Font{
		Family: mui.SFFont,
		Size:   mui.Body.Size,
		Weight: int(mui.Body.Weight),
	}, width)
	return len(layout.Lines()) > 6
}

// detailDuration writes a YouTube ISO 8601 duration as the short clock
// form the board shows: 12:34, or 1:02:03.
func detailDuration(raw string) string {
	sec, ok := core.DurationSeconds(raw)
	if !ok {
		return raw
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func publishedLabel(stamp string) string { return publishedLabelIn("en", stamp) }

// publishedLabelIn is publishedLabel in the reader's language.
func publishedLabelIn(locale, stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return stamp
	}
	if localeIsChinese(locale) {
		return t.Local().Format("2006年1月2日 15:04")
	}
	return t.Local().Format("Jan 2, 2006 at 15:04")
}

func youtubeWatchURL(id string) string {
	return "https://www.youtube.com/watch?v=" + id
}

// sidebarRoom is the widest the sidebar may be in the active workspace: the
// grid's minimum bounds it on the video pages, while the RSS reader is
// adaptive, so that page reserves the article list's and the reader's minimums
// instead.
func (w *Window) sidebarRoom(shown, total float32) float32 {
	if w.activeWorkspaceName() == WorkspaceRSS {
		limit := maxSidebarWidth
		if total > 0 {
			limit = min(limit, total-2*splitDividerWidth()-rssSidebarReserve)
		}
		return max(limit, minSidebarWidth)
	}
	return boundedSidebarWidth(maxSidebarWidth, shown, total)
}

// boundedSidebarWidth fits the sidebar inside the window while leaving the
// grid its minimum. The detail panel floats over the content and takes no
// room, so the second argument is kept only for the existing call sites. The
// sidebar never goes below its own minimum.
func boundedSidebarWidth(width, _ float32, total float32) float32 {
	width = clampSidebarWidth(width)
	limit := maxSidebarWidth
	if total > 0 {
		room := total - 2*splitDividerWidth() - minGridWidth
		limit = min(limit, room)
	}
	limit = max(limit, minSidebarWidth)
	return clamp(width, minSidebarWidth, limit)
}

// clampSidebarWidth keeps the user's requested sidebar width inside the
// board's 220-320 range, with zero meaning the 260 default.
func clampSidebarWidth(width float32) float32 {
	if width <= 0 {
		width = defaultSidebarWidth
	}
	return clamp(width, minSidebarWidth, maxSidebarWidth)
}

func (w *Window) persistSidebarWidth(width float32) {
	width = clampSidebarWidth(width)
	_, _ = w.app.updateSettings(func(s *core.Settings) bool {
		if s.SidebarWidth == width {
			return false
		}
		s.SidebarWidth = width
		return true
	})
}

func splitDividerWidth() float32 {
	return 1 // The divider line itself; the drag handle overlays both panes.
}

func windowWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	return w
}

func clamp(v, min, max float32) float32 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
