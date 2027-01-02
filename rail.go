package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	mui "github.com/simon/youtube-reader/ui"
)

// railTooltipWarmup is how long the pointer must rest on a cold rail slot
// before its tooltip opens, and how long the rail stays warmed after a tooltip
// has shown so moving to another slot opens its tooltip right away.
const railTooltipWarmup = 400 * time.Millisecond

// railAnimState holds the per-window sliding indicator position and tooltip
// warmup timestamps without altering the Window struct in main.go.
type railAnimState struct {
	hoveredID      string
	hoverStart     time.Time
	lastHoverTime  time.Time
	activeTipIDs   []string
	tipDismissed   map[string]bool
	slotHovered    map[string]bool
	indicatorInit  bool
	indicatorIndex float32
	indicatorFrom  float32
	indicatorTo    float32
	indicatorStart time.Time
}

const railSlideDuration = 290 * time.Millisecond

var (
	railAnimMu     sync.Mutex
	railAnimStates = map[*Window]*railAnimState{}
)

func (w *Window) railAnim() *railAnimState {
	railAnimMu.Lock()
	defer railAnimMu.Unlock()
	st, ok := railAnimStates[w]
	if !ok {
		st = &railAnimState{}
		railAnimStates[w] = st
	}
	return st
}

// The left rail sits below the unified top bar: a search shortcut for the
// current list, the four workspaces, and at the bottom the refresh state,
// quick add and Settings. Every glyph is 18 pt inside a 34 pt slot.
const (
	railWidth  float32 = 48
	railButton float32 = 34
	railGlyph  float32 = 18
)

func (w *Window) effectiveReduceMotion(c *ui.Context) bool {
	if c != nil && c.Preferences().ReduceMotion {
		return true
	}
	return w.app != nil && w.app.settingsSnapshot().ReduceMotion
}

// trackRailTooltipWarmup waits railTooltipWarmup before showing a tooltip on
// a cold rail slot, wakes the frame when the delay elapses, and keeps the rail
// warmed for railTooltipWarmup so adjacent slots open their tooltips at once.
func (w *Window) trackRailTooltipWarmup(c *ui.Context, anim *railAnimState, id string, hovered, focused bool) bool {
	if anim.slotHovered == nil {
		anim.slotHovered = map[string]bool{}
	}
	wasHovered := anim.slotHovered[id]
	anim.slotHovered[id] = hovered
	if hovered && !wasHovered && anim.tipDismissed != nil {
		delete(anim.tipDismissed, id)
	}
	if !hovered && !focused {
		if anim.hoveredID == id {
			anim.hoveredID = ""
			anim.hoverStart = time.Time{}
		}
		if anim.tipDismissed != nil {
			delete(anim.tipDismissed, id)
		}
		return false
	}
	if anim.tipDismissed[id] {
		return false
	}
	if focused {
		return true
	}
	now := c.Now()
	if !anim.lastHoverTime.IsZero() && now.Sub(anim.lastHoverTime) < railTooltipWarmup {
		anim.hoveredID = id
		anim.hoverStart = now
		anim.lastHoverTime = now
		return true
	}
	if anim.hoveredID != id || anim.hoverStart.IsZero() {
		anim.hoveredID = id
		anim.hoverStart = now
		c.After(railTooltipWarmup)
		return false
	}
	elapsed := now.Sub(anim.hoverStart)
	if elapsed >= railTooltipWarmup {
		anim.lastHoverTime = now
		return true
	}
	c.After(railTooltipWarmup - elapsed)
	return false
}

// rail renders the full-height vertical navigation column. Every control is
// icon-only and shows no count; the active workspace keeps its brand colour
// while the rest stay muted, and hover or press draws the same 1 pt outline
// the old dock used instead of a plate behind the ink.
func (w *Window) rail(c *ui.Context, t mui.Tokens) {
	if w.app != nil {
		settings := w.app.settingsSnapshot()
		if settings.RailFollowTheme {
			dark := mui.ResolveThemeDark(settings.ThemeMode, t.Dark)
			t = mui.NewTokensForPalette(c.Theme(), dark, settings.PaletteID, settings.SchemeStyle)
		}
	}
	order := w.currentWorkspaceOrder()
	active := w.activeWorkspaceName()
	locale := c.Locale()
	zh := localeIsChinese(locale)

	column := ui.Column(c.Key("workspace-rail")).Width(railWidth).Shrink(0).FillHeight().
		Background(t.Sidebar).AlignItems(ui.Center).DragWindow().
		Role(ui.RoleGroup).Label("Navigation")
	column.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + r.W - mui.Hairline, Y: r.Y, W: mui.Hairline, H: r.H}, t.Border, 0)
	})
	column.Children(func() {
		ui.Column(c).Height(mui.Space(2.5)).Shrink(0)

		searchLabel, searchTip := "Search", "Search (⌘K)"
		if zh {
			searchLabel, searchTip = "搜索", "搜索 (⌘K)"
		}
		w.railIconButton(c, t, railIconSpec{
			key: "rail-search", label: searchLabel, tooltip: searchTip,
			disabled: active == WorkspaceWeChatNotes,
			glyph:    "magnifyingglass",
			onClick: func() {
				if active == WorkspaceVideos {
					w.setSidebarHidden(false)
				}
				w.focusSearch = true
				c.Invalidate()
			},
		})

		ui.Column(c).Height(mui.Space(2)).Shrink(0)
		tabs := ui.Column(c.Key("rail-workspaces")).Shrink(0).AlignItems(ui.Center).
			Role(ui.RoleTabList).Label("Workspaces")
		anim := w.railAnim()
		activeIdx := 0
		for i, id := range order {
			if id == active {
				activeIdx = i
				break
			}
		}
		targetIdx := float32(activeIdx)
		now := c.Now()
		if !anim.indicatorInit || w.effectiveReduceMotion(c) {
			anim.indicatorInit = true
			anim.indicatorIndex = targetIdx
			anim.indicatorFrom = targetIdx
			anim.indicatorTo = targetIdx
			anim.indicatorStart = time.Time{}
		} else if anim.indicatorTo != targetIdx {
			anim.indicatorFrom = anim.indicatorIndex
			anim.indicatorTo = targetIdx
			anim.indicatorStart = now
		}
		if !anim.indicatorStart.IsZero() {
			p := float32(now.Sub(anim.indicatorStart)) / float32(railSlideDuration)
			if p >= 1 {
				anim.indicatorIndex = anim.indicatorTo
				anim.indicatorStart = time.Time{}
			} else {
				anim.indicatorIndex = mui.Lerp(anim.indicatorFrom, anim.indicatorTo, mui.EaseProgress(mui.EaseJelly, p))
				c.AnimationFrame()
			}
		}
		stepY := railButton + mui.Space(1.25)
		tabs.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + anim.indicatorIndex*stepY
			pill := ui.Rect{X: r.X, Y: y, W: railButton, H: railButton}
			p.Fill(pill, t.PillActive, mui.RadiusPill)
			p.Stroke(pill, t.BorderSoft, mui.RadiusPill, mui.Hairline)
			bar := ui.Rect{X: pill.X - 7, Y: pill.Y + 7, W: 2.5, H: pill.H - 14}
			p.Fill(bar, t.Accent, 1.25)
		})
		type pendingRailTip struct {
			id    string
			slot  ui.Element
			title string
		}
		var pendingTips []pendingRailTip
		tabs.Children(func() {
			for i, id := range order {
				i := i
				id := id
				meta := dockMeta(locale, id)
				selected := id == active
				tipTitle := railWorkspaceTooltip(locale, id, i)

				slot := ui.ButtonBase(c).Key("dock-item-"+id).
					Size(railButton, railButton).Padding(0).Radius(mui.RadiusControl).
					Label(meta.Title).Description(tipTitle).Transition(mui.Fade).
					Cursor(ui.CursorPointer).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
					Role(ui.RoleTab).AccessSelected(selected)
				if w.trackRailTooltipWarmup(c, anim, id, slot.Hovered(), slot.Focused()) {
					pendingTips = append(pendingTips, pendingRailTip{id: id, slot: slot, title: tipTitle})
				}

				slot.Drag(workspaceDockDrag{ID: id, Index: i})
				if slot.Dragging() {
					slot.Opacity(0.4)
				}
				dragged, over := ui.DragOver[workspaceDockDrag](slot)
				dropped, isDrop := ui.Drop[workspaceDockDrag](slot)

				insertAfter := false
				if over || isDrop {
					if _, y, inside := slot.PointerPosition(); inside {
						insertAfter = y >= slot.LayoutBounds().H/2
					}
				}
				if isDrop && (dragged.ID != "" || dropped.ID != "") {
					dropID := dragged.ID
					if dropID == "" {
						dropID = dropped.ID
					}
					to := i
					if insertAfter {
						to = i + 1
					}
					w.moveWorkspace(dropID, to)
					c.Invalidate()
				}

				iconColor := t.WorkspaceIconColor(meta.Icon, selected)
				if slot.Pressed() && !w.effectiveReduceMotion(c) {
					slot.Scale(0.93, 0.93)
				}
				slot.Draw(func(p *ui.Painter, r ui.Rect) {
					switch {
					case slot.Pressed():
						p.Fill(r, t.SurfaceHover, mui.RadiusPill)
						p.Stroke(r, t.Border, mui.RadiusPill, 1)
					case slot.Hovered() && !selected:
						p.Stroke(r, t.WorkspaceDockHoverOutline, mui.RadiusPill, 1)
					}
					if over && dragged.ID != "" && dragged.ID != id {
						lineY := r.Y
						if insertAfter {
							lineY = r.Y + r.H - 2
						}
						p.Fill(ui.Rect{X: r.X, Y: lineY, W: r.W, H: 2}, t.Accent, 0)
					}
					iconRect := r
					if selected && !w.effectiveReduceMotion(c) {
						dw := r.W * 0.03
						dh := r.H * 0.03
						iconRect = ui.Rect{X: r.X - dw, Y: r.Y - dh, W: r.W + 2*dw, H: r.H + 2*dh}
					}
					mui.WorkspaceIconDraw(p, iconRect, meta.Icon, iconColor)
				})
				if slot.Clicked() {
					w.selectWorkspace(id)
				}
				ui.Column(c).Height(mui.Space(1.25)).Shrink(0)
			}
		})
		c.OnWindowShortcut(0, ui.KeyEscape, func() {
			if len(anim.activeTipIDs) > 0 {
				if anim.tipDismissed == nil {
					anim.tipDismissed = map[string]bool{}
				}
				for _, tid := range anim.activeTipIDs {
					anim.tipDismissed[tid] = true
				}
				c.Invalidate()
			}
		})
		anim.activeTipIDs = anim.activeTipIDs[:0]
		if len(pendingTips) > 0 {
			for _, pt := range pendingTips {
				anim.activeTipIDs = append(anim.activeTipIDs, pt.id)
			}
			// Render tooltips in a top-level ui.Overlay pass-through layer so
			// they always float above the adjacent sidebar instead of clipping
			// inside the 48 pt rail container.
			tipFill := ui.Hex("#1f2023")
			if t.Dark {
				tipFill = ui.Hex("#323438")
			}
			tipText := ui.Hex("#ffffff")
			ui.Overlay(c, func() {
				for _, pt := range pendingTips {
					slot := pt.slot
					if slot.Pressed() {
						continue
					}
					b := slot.Bounds()
					if b.W <= 0 || b.H <= 0 {
						b = slot.LayoutBounds()
					}
					title := pt.title
					ui.Row(c.Key("rail-tip-"+pt.id)).
						Absolute().Left(b.X+b.W+10).Top(b.Y+(b.H-22)/2).
						ZIndex(999).
						Role(ui.RoleTooltip).Label(title).
						IgnoreInput(true).
						Height(22).Padding(0, 8).
						Radius(6).
						AlignItems(ui.Center).
						Background(tipFill).
						TextColor(tipText).
						FontSize(11).FontWeight(500).
						Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.24)).
						Children(func() { ui.Text(c, title).SingleLine() })
				}
			})
		}

		ui.Spacer(c)

		w.railRefreshButton(c, t, zh)
		w.railSettingsButton(c, t, zh)
		ui.Column(c).Height(mui.Space(2)).Shrink(0)
	})
}

type railIconSpec struct {
	key      string
	label    string
	tooltip  string
	glyph    string
	color    ui.Color
	disabled bool
	onClick  func()
	spinner  bool
	dot      bool
	dotColor ui.Color
}

// railIconButton is one 34 pt rail control: an 18 pt glyph in the slot's
// centre, a muted ink that lifts on hover and press, and the same hover and
// press plate a workspace slot draws.
func (w *Window) railIconButton(c *ui.Context, t mui.Tokens, spec railIconSpec) ui.Element {
	face := t.Muted
	if spec.disabled {
		face = t.Faint
	}
	if spec.color != (ui.Color{}) {
		face = spec.color
	}
	btn := ui.ButtonBase(c).Key(spec.key).Size(railButton, railButton).Padding(0).
		Radius(mui.RadiusControl).Label(spec.label).Tooltip(spec.tooltip).
		Transition(mui.Fade).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	if spec.disabled {
		btn = btn.Disabled(true)
	} else {
		btn = btn.Cursor(ui.CursorPointer)
	}
	spinKey := "rail-spin:" + spec.key
	if spec.spinner {
		angle := w.spinAngle(c, spinKey)
		btn.Children(func() {
			ui.Row(c).Size(railButton, railButton).Center().Children(func() {
				sym := sfsymbols.Symbol(c, "arrow.clockwise").Size(railGlyph).Color(face).Element.Role(ui.RoleNone)
				if angle != 0 {
					sym.Rotate(angle)
				}
			})
		})
	} else {
		w.stopSpin(spinKey)
		btn.Children(func() {
			sfsymbols.Symbol(c, spec.glyph).Size(railGlyph).Color(face).Element.Role(ui.RoleNone)
		})
	}
	if !spec.disabled && btn.Pressed() && !w.effectiveReduceMotion(c) {
		btn.Scale(0.93, 0.93)
	}
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if spec.disabled {
			return
		}
		switch {
		case btn.Pressed():
			p.Fill(r, t.SurfaceHover, mui.RadiusControl)
			p.Stroke(r, t.Border, mui.RadiusControl, mui.Hairline)
		case btn.Hovered():
			p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
			p.Stroke(r, t.WorkspaceDockHoverOutline, mui.RadiusControl, mui.Hairline)
		}
		if spec.dot {
			p.Fill(ui.Rect{X: r.X + r.W - 12, Y: r.Y + r.H - 12, W: 6, H: 6}, spec.dotColor, 3)
		}
	})
	if !spec.disabled && btn.Clicked() && spec.onClick != nil {
		spec.onClick()
	}
	return btn
}

// railRefreshButton is the rail's refresh control for the active workspace: an
// arrow that refreshes the page shown, a spinner while that workspace's
// refresh runs, and on Videos a small success dot when the library is
// configured, online and up to date. A disabled click keeps the icon visible.
func (w *Window) railRefreshButton(c *ui.Context, t mui.Tokens, zh bool) {
	locale := c.Locale()
	label := "Refresh"
	if zh {
		label = "刷新"
	}
	name := w.activeWorkspaceName()
	spec := railIconSpec{
		key: "rail-refresh", label: label, glyph: toolbarSymbolRefresh, tooltip: label + " (⌘R)",
		onClick: func() { w.refreshActiveWorkspace() },
	}
	if disabled, tooltip := w.refreshWorkspaceDisabledReasonIn(name, locale); disabled {
		spec.disabled = true
		if w.workspaceRefreshRunning(name) {
			spec.label = railRefreshRunningLabel(name, locale)
			spec.tooltip = spec.label
			spec.spinner = true
		} else if tooltip != "" {
			spec.tooltip = tooltip
		}
	} else if name == WorkspaceVideos && w.railSyncHealthy() {
		spec.dot = true
		spec.dotColor = t.Success
	}
	w.railIconButton(c, t, spec)
}

// railWorkspaceTooltip words one workspace slot's tooltip: its name and the
// shortcut that switches to the slot at its current rail position, matching
// the prototype's "RSS ⌘2" format.
func railWorkspaceTooltip(locale, id string, index int) string {
	return fmt.Sprintf("%s ⌘%d", dockMeta(locale, id).Title, index+1)
}

// railSyncHealthy reports whether the Videos refresh dot should show: the
// reader has a key, at least one successful refresh and nothing failed since,
// and no Videos refresh is running or offline.
func (w *Window) railSyncHealthy() bool {
	if w.app == nil || w.offline || w.app.Busy {
		return false
	}
	settings := w.app.settingsSnapshot()
	return strings.TrimSpace(settings.APIKey) != "" && settings.LastRefresh != "" && len(settings.RecentFailures) == 0
}

// railQuickAddButton is the rail's quick add: a menu of things the current
// workspace can add. Videos offers a new group and a new subscription, RSS a
// new group, a new feed and the OPML commands, and Read Later adds a link.
// The WeChat notes page has nothing to add here, so the control is disabled.
func (w *Window) railQuickAddButton(c *ui.Context, t mui.Tokens, zh bool) {
	active := w.activeWorkspaceName()
	label, tip := "Quick Add", "Quick Add"
	if zh {
		label, tip = "快速添加", "快速添加"
	}
	if active == WorkspaceWeChatNotes {
		w.railIconButton(c, t, railIconSpec{
			key: "rail-quick-add", label: label, tooltip: "Available in Videos, RSS and Read Later",
			glyph: "plus", disabled: true,
		})
		return
	}
	if active == WorkspaceReadLater {
		if zh {
			tip = "添加链接到稍后读"
		} else {
			tip = "Add a link to Read Later"
		}
		w.railIconButton(c, t, railIconSpec{
			key: "rail-quick-add", label: label, tooltip: tip, glyph: "plus",
			onClick: func() { w.openAddLinkDialog() },
		})
		return
	}

	menuOpen := &w.sidebarMenuOpen
	if active == WorkspaceRSS {
		menuOpen = &w.rssSidebarMenuOpen
	}
	btn := ui.ButtonBase(c).Key("rail-quick-add").Size(railButton, railButton).Padding(0).
		Radius(mui.RadiusControl).Label(label).Tooltip(tip).Cursor(ui.CursorPointer).
		Transition(mui.Fade).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	color := t.Muted
	if *menuOpen {
		color = t.Accent
	}
	btn.Children(func() {
		sfsymbols.Symbol(c, "plus").Size(railGlyph).Color(color).Element.Role(ui.RoleNone)
	})
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case *menuOpen:
			p.Fill(r, t.AccentSoft, mui.RadiusControl)
			p.Stroke(r, t.Accent, mui.RadiusControl, mui.Hairline)
		case btn.Pressed():
			p.Fill(r, t.SurfaceHover, mui.RadiusControl)
			p.Stroke(r, t.Border, mui.RadiusControl, mui.Hairline)
		case btn.Hovered():
			p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
			p.Stroke(r, t.WorkspaceDockHoverOutline, mui.RadiusControl, mui.Hairline)
		}
	})
	if active == WorkspaceRSS {
		words := rssSidebarMenuCopy(c.Locale())
		btn.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(words.newGroup).Icon(sidebarMenuNewGroupIcon).Chosen() {
				w.newRSSGroupFromMenu(c)
			}
			if m.Item(words.addSubscription).Icon(sidebarMenuAddSubIcon).Chosen() {
				w.openAddRSSDialog()
			}
			m.Separator()
			if m.Item(words.importOPML).Icon(sidebarMenuImportOPMLIcon).Chosen() {
				w.importRSSOPML(c)
			}
			if m.Item(words.exportOPML).Icon(sidebarMenuExportOPMLIcon).Chosen() {
				w.exportRSSOPML(c)
			}
		}, ui.PopoverMenuButtonOptions{
			At: ui.AnchorTopStart, Self: ui.AnchorBottomStart, Open: menuOpen,
			Panel: func(panel ui.Element) {
				panel.MinWidth(sidebarMenuWidth).Radius(mui.RadiusNotice).
					Border(mui.Hairline/2, t.Border).
					Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow)
			},
		})
		return
	}
	words := sidebarMenuCopy(c.Locale())
	btn.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(words.newGroup).Icon(sidebarMenuNewGroupIcon).Chosen() {
			w.newGroupFromMenu(c)
		}
		if m.Item(words.addSubscription).Icon(sidebarMenuAddSubIcon).Chosen() {
			w.openAddDialog()
		}
	}, ui.PopoverMenuButtonOptions{
		At: ui.AnchorTopStart, Self: ui.AnchorBottomStart, Open: menuOpen,
		Panel: func(panel ui.Element) {
			panel.MinWidth(sidebarMenuWidth).Radius(mui.RadiusNotice).
				Border(mui.Hairline/2, t.Border).
				Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow)
		},
	})
}

func (w *Window) railSettingsButton(c *ui.Context, t mui.Tokens, zh bool) {
	label := "Settings"
	if zh {
		label = "设置"
	}
	w.railIconButton(c, t, railIconSpec{
		key: "rail-settings", label: label, tooltip: label + " (⌘,)", glyph: "gearshape",
		onClick: func() { w.openSettingsWindow() },
	})
}
