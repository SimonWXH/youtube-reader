package main

import (
	_ "embed"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	mui "github.com/simon/youtube-reader/ui"
)

// The left rail is the window's full-height navigation column: the app icon,
// a search shortcut for the current list, the four workspaces, and at the
// bottom the refresh state, quick add and Settings. It replaces the old
// horizontal dock at the top of the sidebar.
const (
	railWidth      float32 = 60
	railTopInset   float32 = 36 // room for the window's traffic lights above the app icon
	railButton     float32 = 36
	railGlyph      float32 = 19
	railIconSize   float32 = 28
	railIconRadius float32 = 7
)

//go:embed resources/icon.png
var railAppIconPNG []byte

var (
	railAppIconOnce sync.Once
	railAppIcon     *ui.Bitmap
)

// railAppIconBitmap decodes the bundled app icon once, at the size the rail
// shows it, so a frame never redecodes a 1024 px PNG.
func railAppIconBitmap() *ui.Bitmap {
	railAppIconOnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(railAppIconPNG, 64); err == nil {
			railAppIcon = bmp
		}
	})
	return railAppIcon
}

// rail renders the full-height vertical navigation column. Every control is
// icon-only and shows no count; the active workspace keeps its brand colour
// while the rest stay muted, and hover or press draws the same 1 pt outline
// the old dock used instead of a plate behind the ink.
func (w *Window) rail(c *ui.Context, t mui.Tokens) {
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
		ui.Column(c).Height(railTopInset).Shrink(0)
		if bmp := railAppIconBitmap(); bmp != nil {
			ui.Box(c.Key("rail-app-icon")).Size(railIconSize, railIconSize).Radius(railIconRadius).Clip().Children(func() {
				ui.Image(c, bmp).Fit(ui.Cover).Size(railIconSize, railIconSize).Role(ui.RoleImage).Label("YouTube Reader")
			})
		}
		ui.Column(c).Height(mui.Space(3)).Shrink(0)

		searchLabel, searchTip := "Search", "Search the current list"
		if zh {
			searchLabel, searchTip = "搜索", "搜索当前列表"
		}
		w.railIconButton(c, t, railIconSpec{
			key: "rail-search", label: searchLabel, tooltip: searchTip,
			disabled: active == WorkspaceWeChatNotes,
			glyph:    "magnifyingglass",
			onClick:  func() { w.focusSearch = true },
		})

		ui.Column(c).Height(mui.Space(2)).Shrink(0)
		tabs := ui.Column(c.Key("rail-workspaces")).Shrink(0).AlignItems(ui.Center).
			Role(ui.RoleTabList).Label("Workspaces")
		tabs.Children(func() {
			th := c.Theme()
			if th == nil {
				th = ui.LightTheme()
			}
			tipFill, tipText := th.Inverse, th.InverseText
			if tipFill == ui.Transparent {
				tipFill = th.Text
			}
			if tipText == ui.Transparent {
				tipText = th.Background
			}
			tipFontSize := th.FontSize
			if tipFontSize <= 0 {
				tipFontSize = 13
			}
			for i, id := range order {
				i := i
				id := id
				meta := dockMeta(locale, id)
				selected := id == active

				slot := ui.ButtonBase(c).Key("dock-item-"+id).
					Size(railButton, railButton).Padding(0).Radius(mui.RadiusControl).
					Label(meta.Title).Description(meta.Title).Transition(mui.Fade).
					Cursor(ui.CursorPointer).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
					Role(ui.RoleTab).AccessSelected(selected)
				ui.TooltipBase(c, slot, func(tip ui.Element) {
					tip.MaxWidth(th.Space(80)).
						Padding(th.Space(1.25), th.Space(2)).
						Radius(th.Space(1.25)).
						Background(tipFill).
						TextColor(tipText).
						FontSize(tipFontSize-1).
						Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.2)).
						AttachTo(slot, ui.AnchorRight, ui.AnchorLeft).
						Margin(0, 0, 0, th.Space(1.5)).
						Children(func() { ui.Text(c, meta.Title) })
				})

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
				slot.Draw(func(p *ui.Painter, r ui.Rect) {
					switch {
					case slot.Pressed():
						p.Stroke(r, t.Accent, mui.RadiusControl, 1)
					case slot.Hovered():
						p.Stroke(r, t.WorkspaceDockHoverOutline, mui.RadiusControl, 1)
					}
					if over && dragged.ID != "" && dragged.ID != id {
						lineY := r.Y
						if insertAfter {
							lineY = r.Y + r.H - 2
						}
						p.Fill(ui.Rect{X: r.X, Y: lineY, W: r.W, H: 2}, t.Accent, 0)
					}
					mui.WorkspaceIconDraw(p, r, meta.Icon, iconColor)
				})
				if slot.Clicked() {
					w.selectWorkspace(id)
				}
				ui.Column(c).Height(mui.Space(1.25)).Shrink(0)
			}
		})

		ui.Spacer(c)

		w.railRefreshButton(c, t, zh)
		w.railQuickAddButton(c, t, zh)
		w.railSettingsButton(c, t, zh)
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

// railIconButton is one 36 pt rail control: an 18 pt glyph in the slot's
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
	btn.Children(func() {
		if spec.spinner {
			ui.Spinner(c).Size(railGlyph, railGlyph).TextColor(face)
			return
		}
		sfsymbols.Symbol(c, spec.glyph).Size(railGlyph).Color(face).Element.Role(ui.RoleNone)
	})
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if spec.disabled {
			return
		}
		switch {
		case btn.Pressed():
			p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
			p.Stroke(r, t.Accent, mui.RadiusControl, mui.Hairline)
		case btn.Hovered():
			p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
			p.Stroke(r, t.WorkspaceDockHoverOutline, mui.RadiusControl, mui.Hairline)
		}
		if spec.dot {
			p.Fill(ui.Rect{X: r.X + r.W - 11, Y: r.Y + r.H - 11, W: 6, H: 6}, spec.dotColor, 3)
		}
	})
	if !spec.disabled && btn.Clicked() && spec.onClick != nil {
		spec.onClick()
	}
	return btn
}

// railRefreshButton is the rail's refresh and sync state: an arrow that
// refreshes the library, a spinner while a refresh runs, and a small success
// dot when the library is configured, online and up to date. Offline or a
// quota pause disables the click but keeps the icon visible.
func (w *Window) railRefreshButton(c *ui.Context, t mui.Tokens, zh bool) {
	label := "Refresh"
	if zh {
		label = "刷新"
	}
	spec := railIconSpec{
		key: "rail-refresh", label: label, glyph: toolbarSymbolRefresh, tooltip: label,
		onClick: func() { w.runRefresh(true) },
	}
	if w.app != nil && w.app.Busy {
		spec.label = toolbarCopy(c.Locale()).refreshing
		spec.tooltip = spec.label
		spec.spinner = true
		spec.disabled = true
	} else if w.offline {
		spec.disabled = true
		spec.tooltip = mui.OfflineTooltipIn(c.Locale())
	} else if w.app != nil && w.app.refreshBlocked(time.Now()) {
		spec.disabled = true
	} else if w.railSyncHealthy() {
		spec.dot = true
		spec.dotColor = t.Success
	}
	w.railIconButton(c, t, spec)
}

// railSyncHealthy reports whether the refresh dot should show: the reader has
// a key, at least one successful refresh and nothing failed since, and no
// refresh is running or offline.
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
		case *menuOpen || btn.Pressed():
			p.Fill(r, t.AccentSoft, mui.RadiusControl)
			p.Stroke(r, t.Accent, mui.RadiusControl, mui.Hairline)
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
		key: "rail-settings", label: label, tooltip: label, glyph: "gearshape",
		onClick: func() { w.openSettingsWindow() },
	})
}
