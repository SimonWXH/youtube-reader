package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The video grid keeps the framework's virtual scrolling: ui.GridView owns the
// rows and builds only the ones in view. These are the card measurements it is
// given, so a card is a full-bleed 16:9 thumbnail over a fixed text block.
const (
	// gridGap and gridOuterPadding match the clean prototype's 15 pt column
	// gap and 21 pt side margins; the scroller overlays the trailing margin.
	gridGap             float32 = 15
	gridOuterPadding    float32 = 21
	scrollbarTrackWidth float32 = 12
	// gridScrollbarReserve is zero because the prototype hides the scroller
	// over the trailing margin instead of reserving card width for it.
	gridScrollbarReserve float32 = 0
	// gridDecorInset is the room each card leaves inside the GridView's clip
	// for its selection halo and focus ring, which paint outside the card.
	// The grid's outer padding is reduced by as much so the cards keep the
	// width the metrics give them.
	gridDecorInset float32 = mui.FocusRingGap + mui.FocusRing
	// gridCardTextBlock is the card's text area below the thumbnail: 8 pt
	// padding, a two-line 13/18 title (36), 4 pt, an 18 pt footer row and
	// 8 pt padding. Two points stay clear at the bottom of the card.
	gridCardTextBlock float32 = 76
	// gridThumbAspect is the thumbnail's height over the card's width.
	gridThumbAspect float32 = 9.0 / 16.0
	// gridBottomInset is the extra space after the last row so the final
	// card clears the window's bottom edge when the grid is scrolled to the
	// end. The same inset serves the sidebar and detail scroll surfaces.
	gridBottomInset float32 = mui.ScrollBottomInset
	// gridCellInset is the clear 2 pt border the framework reserves on every
	// GridView cell, so that a cell's own selection stroke never moves its
	// content. The card cancels it: its width is the column's width and its
	// gutters are the grid's 8 pt gap.
	gridCellInset float32 = 2
	// gridFitEpsilon keeps the framework's float division from rounding a
	// column away when a minimum width divides the pane exactly.
	gridFitEpsilon float32 = 0.05
)

// gridMetrics is how one grid of cards lays out at one content width: the
// columns it takes, and the width and height each card then has.
type gridMetrics struct {
	Columns int
	Width   float32
	Height  float32
}

// gridCardMetrics reads the card metrics for a grid content width (the pane
// less the grid's padding and the scrollbar reserve) and the grid's 8 pt gap.
// The setting is an explicit column count: the cards divide the available
// width between those columns, with the same gap, so the grid fills the pane
// at every window width.
func gridCardMetrics(available, gap float32, columns int) gridMetrics {
	available = max(available, 1)
	gap = max(gap, 0)
	columns = clampInt(columns, minMaxGridColumns, maxMaxGridColumns)
	width := (available - gap*float32(columns-1)) / float32(columns)
	return gridMetrics{Columns: columns, Width: width, Height: gridCardHeight(width)}
}

// gridCardHeight is the agreed card height: the width times nine sixteenths
// for the thumbnail, plus the text block.
func gridCardHeight(width float32) float32 {
	return width*gridThumbAspect + gridCardTextBlock
}

// gridMinWidth is the minimum item width ui.GridView needs to lay the cards
// out in exactly these columns at this width.
func (m gridMetrics) gridMinWidth(gap float32) float32 {
	return m.Width - gap/float32(m.Columns) - gridFitEpsilon
}

// gridWidth is the width the cards and their gaps take, which is the pane's
// content width: an explicit column setting divides the whole pane.
func (m gridMetrics) gridWidth(gap float32) float32 {
	return float32(m.Columns)*m.Width + gap*float32(m.Columns-1)
}

func (w *Window) gridArea(c *ui.Context, t mui.Tokens) {
	videos := w.app.VisibleVideos()
	gap := gridGap
	padding := gridOuterPadding
	ui.Column(c).Grow(1).Padding(padding-gridDecorInset, padding, padding+gridBottomInset-gridDecorInset, padding-gridDecorInset).Children(func() {
		target := -1
		if w.app.SelectedVideoID != "" {
			for i := range videos {
				if videos[i].ID == w.app.SelectedVideoID {
					target = i
					break
				}
			}
			if target < 0 {
				w.app.SelectedVideoID = ""
			}
		}
		lastIndex := 0
		if w.grid.Selected != nil {
			lastIndex = max(*w.grid.Selected, 0)
		}
		w.selectedIndex = &target
		w.grid.Selected = w.selectedIndex
		// The scrollbar takes its track and a clear gap out of the card area;
		// the bar itself sits flush to the grid box in that reserved space.
		metrics := gridCardMetrics(w.gridContentWidth(padding)-gridScrollbarReserve, gap, w.app.settingsSnapshot().MaxGridColumns)
		focusIndex := max(target, 0)
		animKey := fmt.Sprintf("%s|%s|%s|%t|%d", w.app.Selected, w.app.ChannelFilter, w.app.Search, w.app.UnreadOnly, len(videos))
		elapsed := w.workspaceAnimElapsed(WorkspaceVideos, animKey, time.Now())
		if elapsed < videoCardAnimTotal(len(videos)) {
			c.AnimationFrame()
		}
		// The ring belongs to the chosen card, or to the first card while the
		// grid has the keyboard focus and nothing is chosen yet.
		grid := ui.GridView(c, &w.grid, len(videos), metrics.gridMinWidth(gap), metrics.Height, func(i int) {
			w.videoCard(c, t, i, focusIndex, videos[i], metrics, elapsed)
		}).Grow(1).Width(metrics.gridWidth(gap)+2*gridDecorInset).
			Padding(gridDecorInset, gridDecorInset, gridDecorInset, gridDecorInset).
			ScrollbarInsets(0, 0, gridBottomInset, 0).FocusRing(false)
		w.trackGridFocus(c, grid, focusIndex, lastIndex)
		// A press outside the floating panel closes it; the release that
		// lands on a card while the panel slides out must not reopen it for
		// that card.
		closing := !w.detail.openState && w.detail.progress > 0
		if grid.Changed() && !closing {
			if w.grid.Selected != nil && *w.grid.Selected < len(videos) {
				w.app.SelectedVideoID = videos[*w.grid.Selected].ID
			}
		}
		// A channel's own page carries the control that reads one more page of
		// its history, under the grid's last row. Every other destination mixes
		// channels, and a history page belongs to one.
		if channelID := destinationID(w.app.Selected, "channel:"); channelID != "" {
			w.channelHistoryFooter(c, t, channelID, metrics.gridWidth(gap))
		} else if len(videos) > 0 {
			// Mixed destinations still offer history paging for the oldest
			// visible channel that has not finished its archive.
			backfillChannel := videos[len(videos)-1].ChannelID
			for i := len(videos) - 1; i >= 0; i-- {
				id := videos[i].ChannelID
				if id != "" && !w.app.BackfillCursors[id].Complete() {
					backfillChannel = id
					break
				}
			}
			if backfillChannel != "" {
				w.channelHistoryFooter(c, t, backfillChannel, metrics.gridWidth(gap))
			}
		}
	})
}

// trackGridFocus keeps whether the grid shows the keyboard focus, which the
// cards read while they build, before the grid itself exists in the pass, and
// brings the ring's card into view when the grid takes the focus or the card
// under the ring changes. A change asks for the pass that paints it.
func (w *Window) trackGridFocus(c *ui.Context, grid ui.Element, focusIndex, lastIndex int) {
	focused := grid.FocusVisible()
	if gridFocusScroll(focused, w.gridKeyboardFocus, focusIndex, lastIndex) {
		w.grid.ScrollIntoView(focusIndex)
	}
	if focused == w.gridKeyboardFocus {
		return
	}
	w.gridKeyboardFocus = focused
	c.AnimationFrame()
}

// gridFocusScroll reports whether the ring's card must be scrolled into view:
// when the grid takes the keyboard focus, and when the card under the ring
// changes as it keeps it, as a filter moves the chosen card. Neither moves for
// the user's own scrolling, which the ring leaves alone.
func gridFocusScroll(focused, wasFocused bool, focusIndex, lastIndex int) bool {
	return focused && (!wasFocused || focusIndex != lastIndex)
}

// gridContentWidth is the width the cards may use: the grid pane on this
// frame, less the grid's own padding.
func (w *Window) gridContentWidth(padding float32) float32 {
	available := w.gridAvailableWidth
	if available <= 0 {
		available = w.contentWidth
	}
	return available - 2*padding
}

func (w *Window) videoCard(c *ui.Context, t mui.Tokens, index, focusIndex int, v core.Video, m gridMetrics, elapsed time.Duration) {
	selected := w.app.SelectedVideoID == v.ID
	read := w.app.Sync.IsRead(v.ID)
	favorited := w.app.Sync.IsFavorite(v.ID)
	offsetY := videoCardEntranceOffsetY(elapsed, index)
	card := ui.Column(c).Height(m.Height).Margin(-gridCellInset).Radius(mui.RadiusCard).Background(t.App).Clip().Transition(mui.Fade)
	hovered := card.Hovered()
	// PressedInside reads the cell's press without marking the card clickable,
	// so GridView continues to own click selection across the whole card.
	pressed := card.PressedInside()
	if !w.effectiveReduceMotion(c) && pressed {
		card.Scale(0.985, 0.985)
	}
	w.applyCollapse(c, "vid-card:"+v.ID, card, m.Height)
	if read && !selected {
		card.Opacity(0.58)
	}
	if hovered {
		card.Background(t.Surface).Shadow(0, 4, 14, -2, ui.RGBA(0, 0, 0, 0.10)).Border(mui.Hairline, t.BorderSoft)
	}
	stroke := videoCardStroke(t, selected, hovered)
	card.Children(func() {
		thumb := ui.Box(c).Height(m.Height-gridCardTextBlock).FillWidth().Radius(mui.RadiusCard).Clip().Border(mui.Hairline, stroke)
		if !w.effectiveReduceMotion(c) && hovered {
			thumb.Scale(1.025, 1.025)
		}
		thumb.Children(func() {
			mui.Thumbnail(c, t, v.ThumbnailURL, 0, 0)
			if favorited {
				starLabel := "Favorited"
				if localeIsChinese(c.Locale()) {
					starLabel = "已收藏"
				}
				ui.Row(c).Key("video-card-star:"+v.ID).Absolute().Top(6).Right(6).
					Size(22, 22).Radius(11).Background(ui.RGBA(16, 17, 20, videoCardFavAlpha)).
					Center().Role(ui.RoleImage).Label(starLabel).Children(func() {
					sfsymbols.Symbol(c, "star.fill").Size(12).Color(ui.Hex(videoCardFavHex)).Element.Role(ui.RoleNone)
				})
			}
			if dur := formatVideoDuration(v.Duration); dur != "" {
				ui.Row(c).Key("video-card-duration:"+v.ID).Absolute().Bottom(6).Right(6).
					Height(18).Padding(0, 6).Radius(4).Background(ui.RGBA(16, 17, 20, videoCardDurationAlpha)).
					AlignItems(ui.Center).Children(func() {
					ui.Text(c, dur).FontSize(10.5).FontWeight(500).TextColor(ui.Hex("#FFFFFF")).SingleLine()
				})
			}
		})
		ui.Row(c).Grow(1).Padding(mui.Space(2), mui.Space(1), 0, mui.Space(1)).Gap(mui.Space(2)).AlignItems(ui.Start).Children(func() {
			mui.ChannelAvatar(c, t, v.AvatarURL, v.ChannelTitle, 24)
			ui.Column(c).Grow(1).MinWidth(0).Gap(mui.Space(1)).Children(func() {
				mui.CardTitle.Apply(ui.Text(c, v.Title)).FontWeight(videoCardTitleWeight(read)).TextColor(cardTitleColorForVideo(t, selected, read)).
					Height(mui.CardTitle.LineHeight * 2).MaxLines(2).Wrap().Label(v.Title)
				w.videoCardFooter(c, t, v)
			})
		})
	})
	// The keyboard focus ring is the grid's, so it shows only once the grid
	// was reached from the keyboard. It sits outside the selection stroke and
	// its halo, and marks the first card while nothing is chosen, where the
	// arrows start from.
	focused := index == focusIndex && w.gridKeyboardFocus
	card.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if offsetY > 0 {
			// Fade a subtle surface veil out as the macCardIn entrance settles,
			// preserving exact layout and hit-test bounds (TestToolbarChrome).
			alpha := (offsetY / 8) * 0.28
			p.Fill(r, t.App.Alpha(alpha), mui.RadiusCard)
		}
		if selected {
			p.Stroke(outsetRect(r, mui.FocusRing), t.Accent.Alpha(0.24), mui.RadiusCard+mui.FocusRing, mui.FocusRing)
		}
		if focused {
			// The ring's inner edge sits FocusRingGap outside the card, clear
			// of the selection stroke and its halo.
			offset := mui.FocusRingGap + mui.FocusRing
			p.Stroke(outsetRect(r, offset), t.Focus, mui.RadiusCard+offset, mui.FocusRing)
		}
	})
}

// videoCardFooter is the card's 18 pt footer: the unwatched dot, the channel
// link, and the compact relative time, in the 11 pt footer role.
func (w *Window) videoCardFooter(c *ui.Context, t mui.Tokens, v core.Video) {
	ui.Row(c).Height(18).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
		if !w.app.Sync.IsRead(v.ID) {
			ui.Row(c).Size(6, 6).Radius(mui.RadiusCheck).Background(t.Accent).Label(unwatchedDotLabel(c.Locale()))
		}
		w.channelLink(c, t, v)
		if v.IsShort {
			mui.Metadata.Apply(ui.Text(c, "Shorts")).TextColor(t.Muted).SingleLine()
		}
		mui.Metadata.Apply(ui.Text(c, compactRelativeAge(v.PublishedAt, time.Now()))).TextColor(t.Muted).SingleLine()
	})
}

// compactRelativeAge formats an RFC3339 timestamp using the prototype's short
// age tokens (e.g. 2h, 1d, 2w, 3mo, 1y) across both languages.
func compactRelativeAge(raw string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	d := now.Sub(t)
	if d < time.Minute {
		return "now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	days := int(d.Hours() / 24)
	if days < 14 {
		return fmt.Sprintf("%dd", days)
	}
	if days < 60 {
		return fmt.Sprintf("%dw", days/7)
	}
	if days < 365 {
		return fmt.Sprintf("%dmo", days/30)
	}
	return fmt.Sprintf("%dy", days/365)
}

func (w *Window) channelLink(c *ui.Context, t mui.Tokens, v core.Video) {
	link := mui.Metadata.Apply(ui.Text(c, v.ChannelTitle)).TextColor(t.Muted).SingleLine().Grow(1)
	if v.ChannelID == "" {
		return
	}
	open := func() { w.navigateToChannel(v.ChannelID) }
	link.Cursor(ui.CursorPointer).Tooltip(channelLinkTooltip(v.ChannelTitle, c.Locale())).Role(ui.RoleLink).Focusable().OnClick(open).OnShortcut(0, ui.KeyEnter, open)
}

// unwatchedDotLabel names the card footer's unread dot for assistive technology.
func unwatchedDotLabel(locale string) string {
	if localeIsChinese(locale) {
		return "未看"
	}
	return "Unwatched"
}

func channelLinkTooltip(title, locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		if title == "" {
			return "查看频道"
		}
		return "查看频道 " + title
	}
	if title == "" {
		return "View channel"
	}
	return "View " + title
}

const (
	// Prototype video card overlay badges (folio-macos-clean.html .vid-dur / .vid-fav-badge).
	videoCardDurationAlpha = 0.78
	videoCardFavAlpha      = 0.70
	videoCardFavHex        = "#F6C453"
)

// videoCardAnimTotal returns the duration after which every visible card's
// macCardIn entrance animation has settled.
func videoCardAnimTotal(count int) time.Duration {
	if count <= 0 {
		return 0
	}
	return time.Duration(min((count-1)*22, 180))*time.Millisecond + 280*time.Millisecond
}

// videoCardEntranceOffsetY computes the macCardIn translateY offset (8 pt -> 0)
// over 280 ms with per-card stagger capped at 180 ms.
func videoCardEntranceOffsetY(elapsed time.Duration, index int) float32 {
	const dur = 280 * time.Millisecond
	delay := time.Duration(min(index*22, 180)) * time.Millisecond
	local := elapsed - delay
	if local <= 0 {
		return 8
	}
	if local >= dur {
		return 0
	}
	p := float32(local) / float32(dur)
	return mui.Lerp(8, 0, mui.EaseProgress(mui.EaseEffectsFast, p))
}

// videoCardTitleWeight returns 400 for read videos and 600 for unread videos,
// matching .vid-card.is-read .vid-title in folio-macos-clean.html.
func videoCardTitleWeight(read bool) int {
	if read {
		return 400
	}
	return 600
}

// videoCardStroke returns the card's border ink: accent when selected,
// stronger hairline when hovered, and soft hairline at rest.
func videoCardStroke(t mui.Tokens, selected, hovered bool) ui.Color {
	if selected {
		return t.Accent
	}
	if hovered {
		return t.Border
	}
	return t.BorderSoft
}

// cardTitleColor is the card title's colour: the accent marks the chosen card
// along with its stroke and halo, and every other title keeps the body colour.
func cardTitleColor(t mui.Tokens, selected bool) ui.Color {
	if selected {
		return t.Accent
	}
	return t.Text
}

// cardTitleColorForVideo softens watched video titles to muted ink when not selected.
func cardTitleColorForVideo(t mui.Tokens, selected, read bool) ui.Color {
	if selected {
		return t.Text
	}
	if read {
		return t.Muted
	}
	return t.Text
}

// formatVideoDuration formats an ISO-8601 YouTube duration (e.g. PT12M34S) as
// a compact clock string (12:34 or 1:02:03) for the video card corner pill.
func formatVideoDuration(raw string) string {
	secs, ok := core.DurationSeconds(raw)
	if !ok || secs <= 0 {
		return ""
	}
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// coverCardCorners paints behind over the square corners a card's radius cuts
// away, then puts the card's own rounded face back inside them. The framework
// paints a plain background corner there, and this leaves only the card's.
func coverCardCorners(p *ui.Painter, r ui.Rect, radius float32, behind, face ui.Color) {
	for _, corner := range [4][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		right, bottom := corner[0], corner[1]
		x, y := r.X, r.Y
		if right {
			x = r.X + r.W - radius
		}
		if bottom {
			y = r.Y + r.H - radius
		}
		square := ui.Rect{X: x, Y: y, W: radius, H: radius}
		disc := ui.Rect{X: x, Y: y, W: 2 * radius, H: 2 * radius}
		if right {
			disc.X -= radius
		}
		if bottom {
			disc.Y -= radius
		}
		p.Clip(square, 0, func() { p.Fill(square, behind, 0) })
		p.Clip(square, 0, func() { p.Fill(disc, face, radius) })
	}
}

// outsetRect grows r by d on every side.
func outsetRect(r ui.Rect, d float32) ui.Rect {
	return ui.Rect{X: r.X - d, Y: r.Y - d, W: r.W + 2*d, H: r.H + 2*d}
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
