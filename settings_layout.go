package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The settings overlay and compact dialog metrics come from
// folio-macos-clean.html: a 740 x 560 sheet centred over the window with a
// blurred, dimmed scrim, a 186 pt icon sidebar, and a 46 pt pane header.
const (
	settingsSheetRadius      float32 = 12
	settingsSidebarPadV      float32 = 12
	settingsSidebarPadH      float32 = 10
	settingsNavHeight        float32 = 30
	settingsNavRadius        float32 = 7
	settingsNavGap           float32 = 3
	settingsNavIcon          float32 = 15
	settingsTrafficLight     float32 = 12
	settingsHeadPadH         float32 = 18
	settingsScrollPadVTop    float32 = 16
	settingsScrollPadHBottom float32 = 24
	settingsScrollPadHSide   float32 = 20
	settingsGroupTitleH      float32 = 17
	settingsGroupTitleGap    float32 = 6
	settingsGroupGap         float32 = 16
	settingsGroupRadius      float32 = 10
	settingsRowPadV          float32 = 11
	settingsRowPadH          float32 = 14
	settingsRowGap           float32 = 14
	settingsRowInfoGap       float32 = 2
	settingsRowTitleSize     float32 = 13
	settingsRowDescSize      float32 = 11.5
	settingsSwitchW          float32 = 34
	settingsSwitchH          float32 = 20
	settingsSwitchCorner     float32 = 10
	settingsNotifHeadH       float32 = 40
	settingsNotifRowPadV     float32 = 9
	settingsPaletteTileH     float32 = 64
	settingsPaletteDot       float32 = 22
	settingsLogBoxMaxH       float32 = 168
	settingsBarTrackH        float32 = 5
	settingsModalBlur        float32 = 1.2
	settingsCloseBtn         float32 = 28
)

// Compact dialog metrics for the three small sheets (Add subscription, Add RSS
// Feed, Save to Read Later): 460 pt wide, head / body / footer.
const (
	compactSheetWidth  float32 = 460
	compactHeadPadT    float32 = 14
	compactHeadPadH    float32 = 16
	compactHeadPadB    float32 = 12
	compactBodyPad     float32 = 16
	compactBodyGap     float32 = 12
	compactFootPadV    float32 = 12
	compactFootPadH    float32 = 16
	compactFootGap     float32 = 8
	compactInputH      float32 = 30
	compactSelectH     float32 = 28
	compactInputPadX   float32 = 9
	compactFieldGap    float32 = 5
	compactBtnH        float32 = 28
	compactBtnPadX     float32 = 12
	compactBtnRadius   float32 = 6
	compactSheetRadius float32 = 12
)

// settingsScrimMaterial paints the blurred backdrop and then the modal scrim
// over it in one pass, so the dialog backdrop both blurs and dims the window.
type settingsScrimMaterial struct {
	blur       float32
	scrim      ui.Color
	reduceMove bool
	reduceTran bool
}

func (m settingsScrimMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if m.blur > 0 && !m.reduceMove && !m.reduceTran {
		glass.Blur{Radius: m.blur}.PaintMaterial(p, box, radii)
	}
	p.Fill(box, m.scrim, radii[0])
}

// settingsPaneIcon returns the Lucide icon of a settings pane matching the
// prototype sidebar.
func settingsPaneIcon(p settingsPane) *ui.SVG {
	switch p {
	case settingsAppearance:
		return mui.IconPalette
	case settingsAPI:
		return mui.IconKey
	case settingsReading:
		return mui.IconType
	case settingsBackups:
		return mui.IconDatabase
	case settingsNotifications:
		return mui.IconBell
	case settingsAbout:
		return mui.IconInfo
	default:
		return mui.IconSliders
	}
}

func settingsCloseLabel(locale string) string {
	if localeIsChinese(locale) {
		return "关闭 (Esc)"
	}
	return "Close (Esc)"
}

// settingsGroupCard draws a group title above a white rounded card whose rows
// are built by rows.
func (w *Window) settingsGroupCard(c *ui.Context, t mui.Tokens, key, title string, rows func()) {
	ui.Column(c.Key("settings-group-" + key)).FillWidth().Shrink(0).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(11).FontWeight(int(mui.Semibold)).TextColor(t.Muted).
				SingleLine().Margin(0, 0, settingsGroupTitleGap, 4)
		}
		card := ui.Column(c.Key("settings-card-"+key)).FillWidth().Background(t.Surface).
			Border(mui.Hairline, t.BorderSoft).Radius(settingsGroupRadius).Clip()
		card.Children(rows)
	})
}

// settingsRowDivider paints the hairline between rows of a group card.
func settingsRowDivider(p *ui.Painter, r ui.Rect, t mui.Tokens) {
	p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
}

// settingsRowItem draws one prototype .set-row: title and optional description
// on the left, control on the right.
func (w *Window) settingsRowItem(c *ui.Context, t mui.Tokens, key string, last bool, title, desc string, control func()) {
	row := ui.Row(c.Key(key)).FillWidth().Shrink(0).Padding(settingsRowPadV, settingsRowPadH).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(settingsRowGap)
	if !last {
		row.Draw(func(p *ui.Painter, r ui.Rect) { settingsRowDivider(p, r, t) })
	}
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(settingsRowInfoGap).Children(func() {
			ui.Text(c, title).FontSize(settingsRowTitleSize).FontWeight(int(mui.Medium)).TextColor(t.Text).SingleLine()
			if desc != "" {
				ui.Text(c, desc).FontSize(settingsRowDescSize).TextColor(t.Muted).Wrap()
			}
		})
		if control != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(control)
		}
	})
}

// settingsRowStacked draws a row whose control sits under its title and
// description, full width, as the API key rows do.
func (w *Window) settingsRowStacked(c *ui.Context, t mui.Tokens, key string, last bool, title string, titleTail func(), desc string, content func()) {
	col := ui.Column(c.Key(key)).FillWidth().Shrink(0).Padding(settingsRowPadV, settingsRowPadH).Gap(8)
	if !last {
		col.Draw(func(p *ui.Painter, r ui.Rect) { settingsRowDivider(p, r, t) })
	}
	col.Children(func() {
		ui.Column(c).FillWidth().Gap(settingsRowInfoGap).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, title).FontSize(settingsRowTitleSize).FontWeight(int(mui.Medium)).TextColor(t.Text).SingleLine()
				if titleTail != nil {
					titleTail()
				}
			})
			if desc != "" {
				ui.Text(c, desc).FontSize(settingsRowDescSize).TextColor(t.Muted).Wrap()
			}
		})
		if content != nil {
			content()
		}
	})
}

// settingsRowNode draws a full-width custom row inside a group card.
func (w *Window) settingsRowNode(c *ui.Context, t mui.Tokens, key string, last bool, fn func()) {
	col := ui.Column(c.Key(key)).FillWidth().Shrink(0)
	if !last {
		col.Draw(func(p *ui.Painter, r ui.Rect) { settingsRowDivider(p, r, t) })
	}
	col.Children(fn)
}

// settingsInlineSelect styles a pop-up trigger as the prototype's .mac-select:
// 28 pt tall, 6 pt radius, SurfaceAlt fill and a 1 pt border.
func (w *Window) settingsInlineSelect(c *ui.Context, t mui.Tokens, key string, width float32, choices []settingsChoice, selected *string, onChange func(string)) ui.Element {
	parts := ui.SelectBase(c.Key(key), selected)
	trigger := parts.Trigger.Height(compactSelectH).Width(width).Shrink(0).PaddingX(compactInputPadX).
		Justify(ui.SpaceBetween).AlignItems(ui.Center).Label(*selected).
		Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Transition(mui.Fade)
	trigger.Children(func() {
		ui.Text(c, *selected).FontSize(12.5).FontWeight(int(mui.Medium)).TextColor(t.Text).SingleLine()
		ui.Icon(c, mui.IconChevronDown).Size(12, 12).TextColor(t.Muted).Role(ui.RoleNone)
	})
	trigger.Draw(func(p *ui.Painter, r ui.Rect) {
		if face, ok := buttonPressFace(trigger, t); ok {
			p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, face, mui.RadiusControl)
		}
	})
	parts.Popup(func(panel ui.Element) {
		panel.MinWidth(width).Padding(mui.Space(1)).Radius(mui.RadiusNotice).
			Background(t.Surface).Border(mui.Hairline, t.Border).
			Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow)
		for _, choice := range choices {
			item := parts.Item(choice.value).Height(compactSelectH).Padding(0, settingsSegmentPadX).
				Radius(mui.RadiusControl).Justify(ui.Start).AlignItems(ui.Center)
			switch {
			case item.Highlighted():
				item.Background(t.AccentSoft)
			case choice.value == *selected:
				item.Background(t.SurfaceAlt)
			}
			item.Children(func() {
				color := t.Text
				if item.Highlighted() {
					color = t.Accent
				}
				ui.Text(c, choice.label).FontSize(12.5).TextColor(color).SingleLine()
			})
		}
	})
	if trigger.Changed() && onChange != nil {
		onChange(*selected)
	}
	return trigger
}

// settingsCompactSwitch renders the prototype's 34 x 20 rounded switch.
func (w *Window) settingsCompactSwitch(c *ui.Context, t mui.Tokens, key string, on *bool, label string) ui.Element {
	themed := *c.Theme()
	themed.Accent = t.Accent
	themed.AccentText = t.AccentText
	themed.InactiveAccent = t.Text.Alpha(0.18)
	themed.Focus = t.Focus
	themed.FocusRingWidth = mui.FocusRing
	themed.FocusRingOffset = mui.FocusRingGap
	var sw ui.Element
	ui.Themed(c, &themed).Background(ui.Transparent).Shrink(0).Children(func() {
		sw = ui.Switch(c.Key(key), on).Size(settingsSwitchW, settingsSwitchH).Radius(settingsSwitchCorner).
			Shrink(0).Label(label).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	})
	return sw
}

// settingsCompactButton renders a .mac-btn: 28 pt tall, 6 pt radius, 12 pt
// horizontal padding; primary fills with the accent and secondary sits on the
// surface with a 1 pt border.
func (w *Window) settingsCompactButton(c *ui.Context, t mui.Tokens, key, label string, glyph *ui.SVG, kind settingsButtonKind, enabled bool, onClick func()) ui.Element {
	background, border, text := t.Surface, t.Border, t.Text
	switch kind {
	case settingsButtonPrimary:
		background, border, text = t.Accent, t.Accent, t.AccentText
	case settingsButtonDanger:
		background, border, text = t.Surface, t.Border, t.Danger
	}
	if !enabled {
		background, border, text = t.SurfaceAlt, t.BorderSoft, t.Muted
	}
	btn := ui.ButtonBase(c.Key(key)).Height(compactBtnH).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).
		Padding(0, compactBtnPadX).Gap(6).Radius(compactBtnRadius).
		Background(background).Border(mui.Hairline, border).TextColor(text).
		Cursor(ui.CursorPointer).Label(label).Transition(mui.Fade).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	if !enabled {
		btn.Disabled(true)
	}
	if btn.Hovered() && enabled {
		switch kind {
		case settingsButtonPrimary:
			btn.Background(darken(t.Accent, 0.12))
		default:
			btn.Background(t.SurfaceAlt)
		}
	}
	if btn.Pressed() && enabled {
		btn.Opacity(0.85)
		if !w.effectiveReduceMotion(c) {
			btn.Scale(0.96, 0.96)
		}
	}
	btn.Children(func() {
		if glyph != nil {
			ui.Icon(c, glyph).Size(14, 14).TextColor(text).Role(ui.RoleNone)
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(int(mui.Medium)).TextColor(text).SingleLine()
	})
	if btn.Clicked() && enabled && onClick != nil {
		onClick()
	}
	return btn
}

// darken mixes c toward black by amount, for hovered primary fills.
func darken(c ui.Color, amount float32) ui.Color {
	mix := func(v uint8) uint8 { return uint8(float32(v) * (1 - amount)) }
	return ui.RGBA(mix(c.R), mix(c.G), mix(c.B), float32(c.A)/255)
}

type segThumbState struct {
	init   bool
	fromX  float32
	fromW  float32
	toX    float32
	toW    float32
	curX   float32
	curW   float32
	selIdx int
	start  time.Time
}

var (
	segThumbMu     sync.Mutex
	segThumbStates = map[string]*segThumbState{}
)

const segThumbDuration = 240 * time.Millisecond

func segThumbFor(key string) *segThumbState {
	segThumbMu.Lock()
	defer segThumbMu.Unlock()
	st, ok := segThumbStates[key]
	if !ok {
		st = &segThumbState{}
		segThumbStates[key] = st
	}
	return st
}

// resetSegThumb forgets a control's thumb so the next frame places it without
// sliding from a position the previous sheet left behind.
func resetSegThumb(key string) {
	segThumbMu.Lock()
	defer segThumbMu.Unlock()
	delete(segThumbStates, key)
}

// settingsSegmentedControl renders the prototype's .wr-seg: a SurfaceAlt
// track with 2 pt padding, a 1 pt BorderSoft border and a 240ms sliding
// white active thumb.
func (w *Window) settingsSegmentedControl(c *ui.Context, t mui.Tokens, key, label string, options []settingsChoice, selectedValue string, onSelect func(string)) {
	selected := 0
	for i, opt := range options {
		if opt.value == selectedValue {
			selected = i
			break
		}
	}
	parts := ui.SegmentedBase(c.Key(key), &selected, len(options))
	track := parts.Track.Height(28).Shrink(0).Padding(2).Gap(2).
		Radius(8).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
		AlignItems(ui.Center).Label(label)
	var segEls []ui.Element
	track.Children(func() {
		segEls = make([]ui.Element, len(options))
		for i, opt := range options {
			segment := parts.Segment(i).Height(22).Padding(0, 11).Radius(6).Center().
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Transition(mui.Fade)
			segEls[i] = segment
			iconColor := t.Muted
			if i == selected || segment.Hovered() {
				iconColor = t.Text
			}
			segment.Background(ui.Transparent)
			segment.Children(func() {
				ui.Text(c, opt.label).FontSize(12).FontWeight(int(mui.Medium)).TextColor(iconColor).SingleLine()
			})
		}
	})
	st := segThumbFor(key)
	reduce := w.effectiveReduceMotion(c)
	track.Draw(func(p *ui.Painter, box ui.Rect) {
		if selected < 0 || selected >= len(segEls) {
			return
		}
		target := segEls[selected].LayoutBounds()
		if target.W <= 0 {
			return
		}
		relX := target.X - box.X
		now := c.Now()
		if !st.init || reduce {
			st.init = true
			st.selIdx = selected
			st.fromX, st.fromW = relX, target.W
			st.toX, st.toW = relX, target.W
			st.curX, st.curW = relX, target.W
			st.start = time.Time{}
		} else if st.selIdx != selected {
			st.fromX, st.fromW = st.curX, st.curW
			st.toX, st.toW = relX, target.W
			st.selIdx = selected
			st.start = now
		} else if st.start.IsZero() {
			st.toX, st.toW = relX, target.W
			st.curX, st.curW = relX, target.W
		}
		if !st.start.IsZero() {
			elapsed := now.Sub(st.start)
			if elapsed >= segThumbDuration {
				st.curX, st.curW = st.toX, st.toW
				st.start = time.Time{}
			} else {
				prog := float32(elapsed) / float32(segThumbDuration)
				st.curX = mui.Lerp(st.fromX, st.toX, mui.EaseProgress(mui.EaseJelly, prog))
				st.curW = mui.Lerp(st.fromW, st.toW, mui.EaseProgress(mui.EaseDrawer, prog))
				c.AnimationFrame()
			}
		}
		thumb := ui.Rect{X: box.X + st.curX, Y: box.Y + 2, W: st.curW, H: box.H - 4}
		p.Fill(thumb, t.Surface, 6)
		p.Stroke(thumb, t.BorderSoft, 6, mui.Hairline)
	})
	if track.Changed() && selected >= 0 && selected < len(options) && onSelect != nil {
		onSelect(options[selected].value)
	}
}

// compactSheetHead draws the shared small-sheet header: 14 pt title and a
// 28 pt close control over a hairline.
func (w *Window) compactSheetHead(c *ui.Context, t mui.Tokens, title string, onClose func()) {
	head := ui.Row(c.Key("compact-sheet-head")).FillWidth().Shrink(0).
		Padding(compactHeadPadT, compactHeadPadH, compactHeadPadB, compactHeadPadH).
		AlignItems(ui.Center).Justify(ui.SpaceBetween)
	head.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	head.Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
		closeBtn := ui.ButtonBase(c).Key("compact-sheet-close").Width(28).Height(28).Center().
			Radius(mui.RadiusControl).Cursor(ui.CursorPointer).Label(settingsCloseLabel(c.Locale())).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Transition(mui.Fade)
		if closeBtn.Hovered() {
			closeBtn.Background(t.SurfaceHover)
		}
		closeBtn.Children(func() {
			ui.Icon(c, mui.IconClose).Size(16, 16).TextColor(t.Muted).Role(ui.RoleNone)
		})
		if closeBtn.Clicked() && onClose != nil {
			onClose()
		}
	})
}

// compactSheetFieldLabel is the 12 pt muted label above a compact sheet input.
func compactSheetFieldLabel(c *ui.Context, t mui.Tokens, text string) {
	ui.Text(c, text).FontSize(12).TextColor(t.Muted).SingleLine()
}

// compactSheetInputLook styles a text input as the prototype's .mac-input.
func compactSheetInputLook(field ui.Element, t mui.Tokens) ui.Element {
	return field.Height(compactInputH).PaddingX(compactInputPadX).Radius(mui.RadiusControl).
		Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).TextColor(t.Text).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
}

// compactSheetFoot draws the shared small-sheet footer with right-aligned
// Cancel and primary buttons on the SurfaceAlt strip.
func (w *Window) compactSheetFoot(c *ui.Context, t mui.Tokens, buttons func()) {
	foot := ui.Row(c.Key("compact-sheet-foot")).FillWidth().Shrink(0).
		Padding(compactFootPadV, compactFootPadH).AlignItems(ui.Center).Justify(ui.End).Gap(compactFootGap).
		Background(t.SurfaceAlt)
	foot.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	foot.Children(buttons)
}

// settingsFooterNote draws the Firefox extension group title and card styling
// shared with the reading pane.
func (w *Window) settingsReadingTheme(c *ui.Context, t mui.Tokens, settings core.Settings) {
	zh := localeIsChinese(c.Locale())
	active := normalizedReadingThemeID(settings.ReadingTheme)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		for _, rt := range mui.ReadingThemes {
			rt := rt
			name := rt.NameEn
			if zh {
				name = rt.NameZh
			}
			selected := rt.ID == active
			btn := ui.ButtonBase(c.Key("settings-reading-theme-" + rt.ID)).
				Width(58).Height(30).Center().Radius(mui.RadiusControl).
				Background(rt.Bg).TextColor(rt.Fg).Label(name).Cursor(ui.CursorPointer).
				Role(ui.RoleRadio).AccessSelected(selected).Transition(mui.Fade).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			borderW := mui.Hairline
			if selected {
				borderW = 1.5
				btn.Border(borderW, t.Accent)
			} else {
				btn.Border(borderW, rt.Border)
			}
			btn.Children(func() {
				ui.Text(c, name).FontSize(11.5).TextColor(rt.Fg).SingleLine()
			})
			if btn.Clicked() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.ReadingTheme == rt.ID {
						return false
					}
					s.ReadingTheme = rt.ID
					return true
				})
			}
		}
	})
}

// settingsProgressRow is one labelled bar in the About pane's memory card.
func settingsProgressRow(c *ui.Context, t mui.Tokens, key, label, value string, fraction float32) {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	ui.Column(c.Key(key)).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(t.Text).SingleLine()
			ui.Text(c, value).FontSize(12).TextColor(t.Muted).SingleLine()
		})
		track := ui.Box(c).FillWidth().Height(settingsBarTrackH).Radius(settingsBarTrackH / 2).Background(t.SurfaceAlt)
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, t.SurfaceAlt, settingsBarTrackH/2)
			if fraction > 0 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: max(r.W*fraction, 2), H: r.H}, t.Accent, settingsBarTrackH/2)
			}
		})
	})
}

// settingsLogBox draws the monospace diagnostic log card. Lines are already
// formatted and sanitized by the diagnostic log ring buffer.
func (w *Window) settingsLogBox(c *ui.Context, t mui.Tokens, lines []string) {
	box := ui.Column(c.Key("settings-log-box")).FillWidth().Shrink(0).
		Padding(10, 12).Gap(3).Radius(8).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
		Clip().MaxHeight(settingsLogBoxMaxH)
	box.Children(func() {
		for i, line := range lines {
			ui.Text(c.Key(fmt.Sprintf("settings-log-line-%d", i)), line).FontSize(11).TextColor(t.Muted).
				Wrap().SingleLine()
		}
	})
}

// settingsPaneAnimElapsed advances the 190 ms pane-switch entrance and returns
// its progress and whether another frame is needed.
func (w *Window) settingsPaneAnimElapsed(c *ui.Context) (float32, bool) {
	sw := &w.settingsWindow
	if sw.paneAnimStart.IsZero() {
		if !sw.paneAnimPending {
			return 1, false
		}
		sw.paneAnimStart = c.Now()
	}
	const dur = 190 * time.Millisecond
	elapsed := c.Now().Sub(sw.paneAnimStart)
	if elapsed >= dur {
		sw.paneAnimPending = false
		return 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	sw.paneAnimPending = true
	c.AnimationFrame()
	return float32(elapsed) / float32(dur), true
}

// advanceSettingsOverlay steps the sheet's open and close animation, driven by
// the modal-in and modal-out durations from ui/theme.go. Under Reduce Motion
// it snaps between the two endpoints.
func (w *Window) advanceSettingsOverlay(c *ui.Context) {
	sw := &w.settingsWindow
	if !sw.animating {
		return
	}
	target := float32(1)
	dur := mui.MotionModalIn
	ease := mui.Ease
	if sw.closing {
		target = 0
		dur = mui.MotionModalOut
		ease = mui.EaseExit
	}
	if sw.animStart.IsZero() {
		sw.animStart = c.Now()
	}
	if w.effectiveReduceMotion(c) {
		sw.animProgress = target
		sw.animating = false
		if sw.closing {
			w.finishCloseSettingsWindow()
		}
		return
	}
	elapsed := c.Now().Sub(sw.animStart)
	if elapsed < 0 {
		elapsed = 0
	}
	p := float32(elapsed) / float32(dur)
	if p >= 1 {
		sw.animProgress = target
		sw.animating = false
		if sw.closing {
			w.finishCloseSettingsWindow()
		}
		return
	}
	sw.animProgress = sw.animFrom + (target-sw.animFrom)*mui.EaseProgress(ease, p)
	c.AnimationFrame()
}

// settingsModal renders the 740 x 560 in-window settings sheet over a blurred
// and dimmed scrim. It is called from the modal layer after the small dialogs
// so it sits on top.
func (w *Window) settingsModal(c *ui.Context, t mui.Tokens) {
	sw := &w.settingsWindow
	if !sw.open && !sw.closing {
		return
	}
	w.advanceSettingsOverlay(c)
	if !sw.open && !sw.closing {
		return
	}
	reduce := w.effectiveReduceMotion(c)
	p := sw.animProgress
	if reduce {
		p = 1
		if sw.closing {
			p = 0
		}
	}
	scrim := t.ModalScrim.Alpha(float32(t.ModalScrim.A) / 255 * p)
	open := true
	var sheet ui.Element
	sheet = ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Material(settingsScrimMaterial{
			blur:       settingsModalBlur * p,
			scrim:      scrim,
			reduceMove: reduce,
			reduceTran: c.Preferences().ReduceTransparency,
		})
		panel.Width(settingsWindowWidth).Height(settingsWindowHeight).Shrink(0).
			Radius(settingsSheetRadius).Background(t.App).Clip().Label(settingsCloseLabel(c.Locale()))
		panel.Shadow(0, mui.ElevationModalOffsetY, mui.ElevationModalBlur, mui.ElevationModalSpread, t.ModalShadow)
		panel.Draw(func(painter *ui.Painter, r ui.Rect) {
			painter.Stroke(r, t.Border, settingsSheetRadius, mui.Hairline)
		})
		if !reduce {
			scale := 0.95 + 0.05*p
			panel.Scale(scale, scale).Translate(0, 8*(1-p)).Opacity(p)
		}
		panel.Children(func() {
			w.settingsView(c)
			if w.motionState().themeReveal.active {
				reveal := ui.Box(c.Key("settings-theme-reveal")).Absolute().Fill().ZIndex(999).
					HitTest(func(_, _ float32, _ ui.Rect) bool { return false })
				w.drawThemeRevealPath(c, reveal)
			}
		})
	})
	sheet.OnShortcut(0, ui.KeyEscape, func() {
		w.closeSettingsWindow()
		c.Invalidate()
	})
	if sheet.Dismissed() {
		w.closeSettingsWindow()
		c.Invalidate()
	}
}

// settingsSizeStepper is the compact 28 pt minus / value / plus control used
// for the AI panel point sizes.
func (w *Window) settingsSizeStepper(c *ui.Context, t mui.Tokens, key, label string, value, lo, hi int, onChange func(int)) {
	words := settingsCopy(c.Locale())
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		minus := ui.ButtonBase(c.Key(key+"-minus")).Width(28).Height(28).Center().Shrink(0).
			Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
			Cursor(ui.CursorPointer).Label(words.decrease + " " + label).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		if value <= lo {
			minus.Disabled(true).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
		} else if minus.Hovered() {
			minus.Background(t.SurfaceAlt)
		}
		minus.Children(func() {
			ui.Icon(c, settingsIconMinus).Size(13, 13).TextColor(t.Text).Role(ui.RoleNone)
		})
		if minus.Clicked() && value > lo && onChange != nil {
			onChange(clampInt(value-1, lo, hi))
		}

		ui.Text(c, fmt.Sprintf("%d pt", value)).FontSize(12).FontWeight(int(mui.Medium)).TextColor(t.Text).
			Width(42).Center().SingleLine()

		plus := ui.ButtonBase(c.Key(key+"-plus")).Width(28).Height(28).Center().Shrink(0).
			Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
			Cursor(ui.CursorPointer).Label(words.increase + " " + label).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		if value >= hi {
			plus.Disabled(true).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
		} else if plus.Hovered() {
			plus.Background(t.SurfaceAlt)
		}
		plus.Children(func() {
			ui.Icon(c, settingsIconPlus).Size(13, 13).TextColor(t.Text).Role(ui.RoleNone)
		})
		if plus.Clicked() && value < hi && onChange != nil {
			onChange(clampInt(value+1, lo, hi))
		}
	})
}

// settingsCompactIconButton is a 28 x 28 icon-only .mac-btn with an
// accessible name.
func (w *Window) settingsCompactIconButton(c *ui.Context, t mui.Tokens, key string, glyph *ui.SVG, accessible string, onClick func()) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).Width(28).Height(28).Center().Shrink(0).
		Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
		Cursor(ui.CursorPointer).Label(accessible).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Transition(mui.Fade)
	if btn.Hovered() {
		btn.Background(t.SurfaceAlt)
	}
	if btn.Pressed() && !w.effectiveReduceMotion(c) {
		btn.Scale(0.96, 0.96)
	}
	btn.Children(func() {
		ui.Icon(c, glyph).Size(15, 15).TextColor(t.Text).Role(ui.RoleNone)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}
