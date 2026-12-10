package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The window chrome takes its geometry from the agreed design (board A1/A1.1):
// a 52 pt toolbar drawn over the hidden-inset title bar and a 44 pt list
// filter strip under it. Toolbar controls are 28 pt with 16 pt glyphs and no
// bezel; their spacing comes from the shared 4 pt ladder in ui/theme.go.
const (
	toolbarHeight      float32 = 52
	toolbarControl     float32 = 28
	toolbarGlyph       float32 = 16
	contentStripHeight float32 = 44
	channelMenuWidth   float32 = 160
	channelMenuIcon    float32 = 36
	searchFieldWidth   float32 = 200
	searchFieldMin     float32 = 124
)

// The toolbar uses native SF Symbols, like the status popover and the
// shared pane states. The control's own label names the command; the glyph
// is decoration and carries a stable name for frame tests.
const (
	toolbarSymbolSidebar     = "sidebar.left"
	toolbarSymbolRefresh     = "arrow.clockwise"
	toolbarSymbolMore        = "ellipsis.circle"
	toolbarSymbolUnwatched   = "square"
	toolbarSymbolUnwatchedOn = "checkmark.square"
)

// toolbarWords are the toolbar, overflow menu, and menu bar commands in the
// reader's language. The menu bar's custom items take them again when the
// language changes, so no surface keeps the previous language's words.
type toolbarWords struct {
	refresh          string
	refreshing       string
	more             string
	settings         string
	importOPML       string
	exportOPML       string
	exportFavorites  string
	restoreFavorites string
	showSidebar      string
	hideSidebar      string
	file             string
	view             string
}

// toolbarCopy returns the toolbar words in locale.
func toolbarCopy(locale string) toolbarWords {
	if localeIsChinese(locale) {
		return toolbarWords{
			refresh: "刷新", refreshing: "正在刷新", more: "更多", settings: "设置…",
			importOPML: "导入 OPML…", exportOPML: "导出 OPML…",
			exportFavorites: "导出收藏…", restoreFavorites: "恢复收藏…",
			showSidebar: "显示边栏", hideSidebar: "隐藏边栏", file: "文件", view: "视图",
		}
	}
	return toolbarWords{
		refresh: "Refresh", refreshing: "Refreshing", more: "More", settings: "Settings…",
		importOPML: "Import OPML…", exportOPML: "Export OPML…",
		exportFavorites: "Export Favorites…", restoreFavorites: "Restore Favorites…",
		showSidebar: "Show Sidebar", hideSidebar: "Hide Sidebar", file: "File", view: "View",
	}
}

// shell is the window root: the toolbar spans the window, as the title bar it
// replaces does, so the traffic lights sit inside it; the panes sit below.
// Keeping the toolbar here leaves the split layout in detail.go as it is,
// apart from the sidebar-hidden flag it reads. The view grows into the height
// left under the toolbar: the pane row fills its parent, so handing it the
// whole window would lay the panes 52 pt past the window's bottom edge and
// clip the bottom margin every scrolling pane reserves.
func (w *Window) shell(c *ui.Context) {
	t := c.Theme()
	tokens := mui.NewTokens(t, t.Dark)
	w.frame = c
	for _, toast := range w.pendingToasts {
		c.AddToast(toast)
	}
	w.pendingToasts = nil
	ui.Column(c).Fill().Background(tokens.App).Children(func() {
		w.toolbar(c, tokens)
		ui.Column(c).Grow(1).MinHeight(0).Children(func() { w.view(c) })
		// The add-subscription and add-RSS panels are modal surfaces: they
		// cover the toolbar as well as the panes behind their scrim.
		w.addDialogModal(c, tokens)
		w.addRSSDialogModal(c, tokens)
	})
}

// toolbar draws the 52 pt window toolbar: the sidebar toggle on the leading
// side, the window title centred on the window, and on the trailing side only
// the refresh control and the overflow menu. Every control is borderless so
// the bar reads as part of the window frame.
func (w *Window) toolbar(c *ui.Context, t mui.Tokens) {
	// The traffic lights keep their own room, so the leading control starts
	// clear of them whatever the title bar style reports. Full screen has no
	// controls to clear, so the bar keeps one panel inset instead.
	leading := max(c.TitleBar().Left+mui.Space(2), mui.Space(4))
	bar := ui.Column(c).Height(toolbarHeight).Shrink(0).FillWidth().Background(t.App).DragWindow()
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	bar.Children(func() {
		// The controls are one stop of Tab, as a toolbar's are natively; the
		// arrows move between them.
		ui.Row(c).Fill().Padding(0, mui.Space(4), 0, leading).AlignItems(ui.Center).
			Role(ui.RoleToolbar).Label("Toolbar").FocusGroup(ui.Horizontal).Children(func() {
			w.sidebarToggle(c, t)
			ui.Spacer(c)
			ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
				w.refreshControl(c, t)
				w.overflowControl(c, t)
			})
		})
		// The title centres on the window, not on what the traffic lights and
		// the trailing group leave over.
		ui.Row(c).Absolute().Left(0).Right(0).Top(0).Height(toolbarHeight).
			Justify(ui.Center).AlignItems(ui.Center).
			HitTest(func(x, y float32, r ui.Rect) bool { return false }).Children(func() {
			title := ui.Text(c, w.titleIn(c.Locale())).SingleLine()
			if room := windowWidth(c) - 2*(leading+searchFieldWidth); room > 0 {
				title = title.MaxWidth(room)
			}
			mui.ToolbarTitle.Apply(title).TextColor(t.Text)
		})
	})
}

// toolbarControl is one borderless 28 pt toolbar control. It takes the
// sidebar, refresh, and overflow faces from the tokens and shows the focus
// ring 3 pt outside its bounds.
type toolbarControlSpec struct {
	key      string
	label    string
	tooltip  string
	on       bool   // drawn as chosen, in the accent tint
	disabled bool   // no pointer, no keyboard activation
	content  func() // the glyph, or a spinner while the control works
	onClick  func()
}

func (w *Window) toolbarControl(c *ui.Context, t mui.Tokens, spec toolbarControlSpec) ui.Element {
	face := t.Muted
	switch {
	case spec.disabled:
		face = t.Faint
	case spec.on:
		face = t.Accent
	}
	var bg ui.Color
	if spec.on {
		bg = t.AccentSoft
	}
	el := ui.ButtonBase(c).Key(spec.key).Size(toolbarControl, toolbarControl).Padding(0).
		Radius(mui.RadiusControl).Background(bg).TextColor(face).Label(spec.label).
		Tooltip(spec.tooltip).Cursor(ui.CursorPointer).Transition(mui.Fade).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	if spec.disabled {
		el = el.Disabled(true)
	}
	el.Children(spec.content)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if spec.disabled {
			return
		}
		if el.Pressed() || (el.Hovered() && !spec.on) {
			p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
		}
	})
	if !spec.disabled && el.Clicked() && spec.onClick != nil {
		spec.onClick()
	}
	return el
}

// sidebarToggle shows and hides the sidebar. It stays lit while the sidebar
// is hidden so the frame says where the navigation went.
func (w *Window) sidebarToggle(c *ui.Context, t mui.Tokens) {
	label := w.sidebarMenuLabelIn(c.Locale())
	w.toolbarControl(c, t, toolbarControlSpec{
		key:     "sidebar-toggle",
		label:   label,
		tooltip: label,
		on:      w.sidebarHidden,
		content: func() {
			color := t.Muted
			if w.sidebarHidden {
				color = t.Accent
			}
			sfsymbols.Symbol(c, toolbarSymbolSidebar).Size(toolbarGlyph).
				Color(color).Element.Role(ui.RoleNone)
		},
		onClick: func() { w.setSidebarHidden(!w.sidebarHidden) },
	})
}

// refreshControl refreshes, and is the app's one visible sign that a refresh
// is running: a spinner replaces the glyph in the same 28 pt box, and repeat
// activation is disabled until the refresh returns.
func (w *Window) refreshControl(c *ui.Context, t mui.Tokens) {
	words := toolbarCopy(c.Locale())
	spec := toolbarControlSpec{
		key:     "refresh",
		label:   words.refresh,
		tooltip: words.refresh,
		content: func() {
			sfsymbols.Symbol(c, toolbarSymbolRefresh).Size(toolbarGlyph).
				Color(t.Muted).Element.Role(ui.RoleNone)
		},
		onClick: func() { w.runRefresh(true) },
	}
	if w.app.refreshBlocked(time.Now()) {
		spec.disabled = true
	}
	// Offline disables the control and names the reason, as the board asks;
	// the status surface keeps the Retry that can actually run.
	if w.offline {
		spec.disabled = true
		spec.tooltip = mui.OfflineTooltipIn(c.Locale())
	}
	if w.app.Busy {
		spec.label, spec.tooltip, spec.disabled = words.refreshing, words.refreshing, true
		spec.content = func() { ui.Spinner(c).Size(toolbarGlyph, toolbarGlyph).TextColor(t.Muted) }
	}
	w.toolbarControl(c, t, spec)
}

// overflowControl opens the menu of the app's secondary commands. MyGo draws
// it in the window, so it lines up with the control's trailing edge.
func (w *Window) overflowControl(c *ui.Context, t mui.Tokens) {
	words := toolbarCopy(c.Locale())
	el := w.toolbarControl(c, t, toolbarControlSpec{
		key:     "more",
		label:   words.more,
		tooltip: words.more,
		content: func() {
			sfsymbols.Symbol(c, toolbarSymbolMore).Size(toolbarGlyph).
				Color(t.Muted).Element.Role(ui.RoleNone)
		},
	})
	el.PopoverMenuButton(func(m *ui.Menu) { w.overflowMenuIn(c.Locale(), m) },
		ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
}

// overflowMenu is the toolbar's overflow: the commands that also exist as
// toolbar controls or menu commands, then the secondary ones. Anything that
// cannot run right now is dimmed, not hidden.
func (w *Window) overflowMenu(m *ui.Menu) { w.overflowMenuIn(effectiveLocale(), m) }

// overflowMenuIn is overflowMenu in the reader's language.
func (w *Window) overflowMenuIn(locale string, m *ui.Menu) {
	words := toolbarCopy(locale)
	blocked := w.app.refreshBlocked(time.Now())
	if m.Item(words.refresh).Shortcut(ui.Cmd, ui.KeyR).Disabled(w.app.Busy || blocked || w.offline).Chosen() {
		w.runRefresh(true)
	}
	if m.Item(words.settings).Shortcut(ui.Cmd, ui.KeyComma).Chosen() {
		w.openSettingsWindow()
	}
	m.Separator()
	if m.Item(words.importOPML).Chosen() {
		if w.activeWorkspaceName() == WorkspaceRSS {
			w.importRSSOPML(w.frame)
		} else {
			w.importOPML(w.frame)
		}
	}
	if m.Item(words.exportOPML).Disabled(w.activeWorkspaceName() != WorkspaceRSS).Chosen() {
		w.exportRSSOPML(w.frame)
	}
	if m.Item(words.exportFavorites).Chosen() {
		w.exportFavorites(w.frame)
	}
	if m.Item(words.restoreFavorites).Chosen() {
		w.restoreFavorites(w.frame)
	}
}

func (w *Window) exportFavorites(c *ui.Context) {
	locale := frameLocale(c)
	if err := w.app.ExportFavorites(); err != nil {
		msg := "Export failed: " + err.Error()
		if localeIsChinese(locale) {
			msg = "导出失败：" + err.Error()
		}
		w.toast(c, msg, true)
		return
	}
	w.saveSettings(func(s *core.Settings) bool {
		s.LastFavoritesExport = core.FormatRFC3339(time.Now())
		return true
	})
	msg := "Favorites exported"
	if localeIsChinese(locale) {
		msg = "收藏已导出"
	}
	w.toast(c, msg, false)
	w.refreshSettingsWindow()
}

// contentStrip is the 44 pt list filter: the channel drop-down, the search
// field, the unwatched check box, and the count of what is shown, right
// aligned in tabular figures. While the content pane loads its first cards,
// the count's place holds Cancel instead: this strip is the pane's header, so
// the one control that ends the load belongs here and the skeleton stays free
// of buttons and spinners.
func (w *Window) contentStrip(c *ui.Context, t mui.Tokens) {
	locale := c.Locale()
	zh := localeIsChinese(locale)
	allChannels, unwatched := "All channels", "Unwatched"
	if zh {
		allChannels, unwatched = "全部频道", "未看"
	}
	loading := mui.ContentPaneState(w.contentPaneInput()) == mui.PaneLoading
	options := []string{allChannels}
	ids := []string{""}
	for _, ch := range w.app.Channels {
		options = append(options, ch.Title)
		ids = append(ids, ch.ID)
	}
	selected := allChannels
	for i, id := range ids {
		if id == w.app.ChannelFilter {
			selected = options[i]
		}
	}
	n := len(w.app.VisibleVideos())
	count := fmt.Sprintf("%d video%s", n, plural(n))
	if zh {
		count = fmt.Sprintf("%d 个视频", n)
	}
	labelWidth, _ := c.MeasureText(0, ui.Span{Text: unwatched, Size: mui.Control.Size, Weight: int(mui.Control.Weight)})
	countWidth, _ := c.MeasureText(0, ui.Span{Text: count, Size: mui.Metadata.Size, Weight: int(mui.Metadata.Weight)})
	trailingWidth := countWidth + 2
	if loading {
		// The trailing item is the Cancel button: its label plus the action's
		// horizontal padding and hairline.
		cancelWidth, _ := c.MeasureText(0, ui.Span{Text: mui.LoadingCancelLabelIn(locale), Size: mui.Control.Size, Weight: int(mui.Control.Weight)})
		trailingWidth = cancelWidth + 2*mui.Space(3) + 2*mui.Hairline
	}
	checkboxWidth := mui.Space(4) + mui.Space(2) + labelWidth
	available := w.contentWidth
	if available <= 0 {
		available = windowWidth(c)
	}
	channelWidth, searchWidth, gap, collapsed := fitFilterStrip(
		max(0, available-2*mui.Space(4)), channelMenuWidth, checkboxWidth, toolbarControl, trailingWidth, 4,
	)
	strip := ui.Row(c).Height(contentStripHeight).Shrink(0).FillWidth().
		Padding(0, mui.Space(4)).AlignItems(ui.Center).Gap(gap).
		Role(ui.RoleGroup).Label(filterGroupLabel(locale))
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	strip.Children(func() {
		if channelWidth < channelMenuWidth {
			channel := ui.PopoverMenuButton(c.Key("channel-filter"), "", func(m *ui.Menu) {
				for i, label := range options {
					if m.Item(label).Radio(label == selected).Chosen() {
						w.app.ChannelFilter = ids[i]
					}
				}
			})
			channel.Size(channelWidth, toolbarControl).
				MinWidth(channelWidth).MaxWidth(channelWidth).Shrink(0).Padding(0).
				Background(ui.Color{}).Border(0, ui.Color{}).
				Label(channelFilterLabel(locale)).Tooltip(selected).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Cursor(ui.CursorPointer)
			channel.Draw(func(p *ui.Painter, r ui.Rect) {
				if channel.Pressed() || channel.Hovered() {
					p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
				}
			})
		} else {
			channel := ui.Select(c.Key("channel-filter"), &selected, options).
				Width(channelWidth).MinWidth(channelWidth).MaxWidth(channelWidth).Shrink(0).
				Height(toolbarControl).Padding(0, mui.Space(3)).FontSize(mui.Control.Size).
				Tooltip(selected)
			if channel.Changed() {
				for i, label := range options {
					if label == selected {
						w.app.ChannelFilter = ids[i]
					}
				}
			}
		}
		ui.SearchField(c.Key("search"), &w.app.Search).
			Width(searchWidth).MinWidth(searchWidth).MaxWidth(searchWidth).Shrink(0).
			Height(toolbarControl).FontSize(mui.Control.Size).Label(searchVideosLabel(locale))
		if collapsed {
			box := ui.CheckboxBase(c.Key("unwatched"), &w.app.UnreadOnly).
				Size(toolbarControl, toolbarControl).Center().Shrink(0).
				Label(unwatched).Tooltip(unwatched).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
				Cursor(ui.CursorPointer)
			face := t.Muted
			glyph, state := toolbarSymbolUnwatched, unwatchedStateLabel(locale, false)
			if w.app.UnreadOnly {
				face, glyph, state = t.Accent, toolbarSymbolUnwatchedOn, unwatchedStateLabel(locale, true)
			}
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				if box.Pressed() || box.Hovered() {
					p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
				}
			})
			box.Children(func() {
				sfsymbols.Symbol(c, glyph).Size(toolbarGlyph).
					Color(face).Element.Role(ui.RoleNone).Label(state)
			})
		} else {
			ui.Checkbox(c.Key("unwatched"), &w.app.UnreadOnly, unwatched).
				Shrink(0).FontSize(mui.Control.Size).Label(unwatched)
		}
		ui.Spacer(c)
		if loading {
			mui.PaneAction(c, t, "loading-cancel", mui.LoadingCancelLabelIn(locale), false, false, "", w.cancelRefreshRun)
			return
		}
		mui.Metadata.Apply(ui.Text(c, count)).
			TextColor(t.Muted).SingleLine().Shrink(0)
	})
}

// fitFilterStrip gives the filter controls their widths for the room the row
// has: the search field shrinks first, but never below the width its contents
// need, then a channel menu collapses to its glyph form, then the check box
// collapses to its icon, and then the gaps tighten. A strip with no channel
// menu passes 0 for its width, and a check box with no icon form passes 0 for
// the icon, so only the search field and the gaps give way. The count always
// stays visible as text. The row never clips its controls or runs under the
// detail pane.
func fitFilterStrip(inner, channel, checkbox, checkboxIcon, count float32, gaps int) (channelWidth, search, gap float32, collapsed bool) {
	channelWidth, search, gap = channel, searchFieldWidth, mui.Space(2)
	need := func() float32 {
		box := checkbox
		if collapsed {
			box = checkboxIcon
		}
		return channelWidth + search + box + count + float32(gaps)*gap
	}
	deficit := need() - inner
	if deficit <= 0 {
		return channelWidth, search, gap, false
	}
	shrink := func(deficit float32, value *float32, floor float32) float32 {
		d := min(deficit, *value-floor)
		*value -= d
		return deficit - d
	}
	deficit = shrink(deficit, &search, searchFieldMin)
	if deficit > 0 && channelWidth > 0 {
		channelWidth = channelMenuIcon
		deficit = need() - inner
	}
	if deficit > 0 && checkboxIcon > 0 {
		collapsed = true
		deficit = need() - inner
	}
	if deficit > 0 {
		d := min(deficit, float32(gaps)*(gap-mui.Space(1)))
		gap -= d / float32(gaps)
		deficit -= d
	}
	return channelWidth, search, gap, collapsed
}

// filterGroupLabel, channelFilterLabel, searchVideosLabel, and
// unwatchedStateLabel name the filter strip's controls in the reader's
// language.
func filterGroupLabel(locale string) string {
	if localeIsChinese(locale) {
		return "视频筛选"
	}
	return "Video filters"
}

func channelFilterLabel(locale string) string {
	if localeIsChinese(locale) {
		return "频道筛选"
	}
	return "Channel filter"
}

func searchVideosLabel(locale string) string {
	if localeIsChinese(locale) {
		return "搜索视频"
	}
	return "Search videos"
}

func unwatchedStateLabel(locale string, on bool) string {
	if localeIsChinese(locale) {
		if on {
			return "仅看未看"
		}
		return "未看筛选关闭"
	}
	if on {
		return "Unwatched on"
	}
	return "Unwatched off"
}

func (w *Window) title() string { return w.titleIn("en") }

// titleIn is title() in the reader's language: the fixed destinations read
// in that language, while a group or channel keeps the name it was given.
func (w *Window) titleIn(locale string) string {
	zh := localeIsChinese(locale)
	switch w.activeWorkspaceName() {
	case WorkspaceRSS:
		if zh {
			return "RSS 文章"
		}
		return "RSS"
	case WorkspaceReadLater:
		if zh {
			return "稍后读"
		}
		return "Read Later"
	case WorkspaceWeChatNotes:
		if zh {
			return "微信读书笔记"
		}
		return "WeChat Notes"
	}
	switch {
	case w.app.Selected == "all":
		if zh {
			return "全部视频"
		}
		return "All videos"
	case w.app.Selected == "favorites":
		if zh {
			return "收藏"
		}
		return "Favorites"
	case strings.HasPrefix(w.app.Selected, "group:"):
		gid := strings.TrimPrefix(w.app.Selected, "group:")
		if g, ok := w.app.Sync.Groups[gid]; ok {
			return g.Name
		}
		for _, g := range w.app.Groups {
			if g.ID == gid {
				return g.Name
			}
		}
	case strings.HasPrefix(w.app.Selected, "channel:"):
		ch := w.channelByID(strings.TrimPrefix(w.app.Selected, "channel:"))
		return ch.Title
	}
	return "YouTube Reader"
}

// installMenu builds the native standard menu bar, App through Help, with
// Settings… at Command-Comma in the App menu, the app's document commands and
// Close Window in File, and every toolbar command mirrored, so the toolbar is
// a shortcut surface and never the only way to run a command.
func (w *Window) installMenu() {
	words := toolbarCopy(effectiveLocale())
	settings := &mygo.MenuItem{Label: words.settings, Accelerator: "Cmd+,", Click: func(*mygo.MenuItem, *mygo.Window) {
		w.openSettingsWindow()
	}}
	w.menuSettings = settings
	w.menuSidebar = &mygo.MenuItem{Label: w.sidebarMenuLabelIn(effectiveLocale()), Accelerator: "Ctrl+Cmd+S", Click: func(*mygo.MenuItem, *mygo.Window) {
		w.setSidebarHidden(!w.sidebarHidden)
	}}
	w.menuRefresh = &mygo.MenuItem{Label: words.refresh, Accelerator: "Cmd+R", Click: func(*mygo.MenuItem, *mygo.Window) {
		w.runRefresh(true)
	}}
	appMenu := &mygo.MenuItem{Label: mygo.App.Name(), Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleAbout},
		mygo.Separator(),
		settings,
		mygo.Separator(),
		{Role: mygo.RoleServices},
		mygo.Separator(),
		{Role: mygo.RoleHide},
		{Role: mygo.RoleHideOthers},
		{Role: mygo.RoleUnhide},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	}}
	w.menuFileImport = &mygo.MenuItem{Label: words.importOPML, Click: func(*mygo.MenuItem, *mygo.Window) {
		if w.activeWorkspaceName() == WorkspaceRSS {
			w.importRSSOPML(nil)
		} else {
			w.importOPML(nil)
		}
	}}
	w.menuFileExportOPML = &mygo.MenuItem{Label: words.exportOPML, Click: func(*mygo.MenuItem, *mygo.Window) {
		w.exportRSSOPML(nil)
	}}
	w.menuFileExportFavorites = &mygo.MenuItem{Label: words.exportFavorites, Click: func(*mygo.MenuItem, *mygo.Window) { w.exportFavorites(nil) }}
	w.menuFileRestoreFavorites = &mygo.MenuItem{Label: words.restoreFavorites, Click: func(*mygo.MenuItem, *mygo.Window) { w.restoreFavorites(nil) }}
	fileMenu := &mygo.MenuItem{Label: words.file, Submenu: []*mygo.MenuItem{
		w.menuFileImport,
		w.menuFileExportOPML,
		w.menuFileExportFavorites,
		w.menuFileRestoreFavorites,
		mygo.Separator(),
		{Role: mygo.RoleClose},
	}}
	w.menuFile = fileMenu
	// MyGo's Reload, Force Reload, Toggle DevTools and Zoom roles are
	// omitted: this window draws its own content with Content: ui.View, so
	// performRole returns before acting on them, and RoleReload's default
	// accelerator is Command-R, which is already the app's Refresh. A menu
	// command that cannot act is worse than no command.
	viewMenu := &mygo.MenuItem{Label: words.view, Submenu: []*mygo.MenuItem{
		w.menuRefresh,
		mygo.Separator(),
		w.menuSidebar,
		mygo.Separator(),
		{Role: mygo.RoleToggleFullScreen},
	}}
	w.menuView = viewMenu
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		appMenu,
		fileMenu,
		{Role: mygo.RoleEditMenu},
		viewMenu,
		{Role: mygo.RoleWindowMenu},
		{Role: mygo.RoleHelp, Submenu: []*mygo.MenuItem{}},
	}))
	// The menu bar is built once: a language change relabels it here, and
	// refreshes the status item and the settings window's title, which are
	// the other surfaces built outside a frame.
	mygo.App.OnLocaleChanged(func(locale string) {
		w.applyMenuLocale(locale)
		if w.settingsWindow.win != nil {
			w.settingsWindow.win.SetTitle(w.settingsWindow.pane.titleIn(locale))
		}
		if w.status != nil {
			w.status.refresh()
			w.status.invalidate()
		}
	})
}

// applyMenuLocale relabels the custom menu bar items in locale. MyGo's own
// role menus already redraw in the shown language.
func (w *Window) applyMenuLocale(locale string) {
	words := toolbarCopy(locale)
	set := func(item *mygo.MenuItem, label string) {
		if item != nil {
			item.SetLabel(label)
		}
	}
	set(w.menuSettings, words.settings)
	set(w.menuRefresh, words.refresh)
	set(w.menuSidebar, w.sidebarMenuLabelIn(locale))
	set(w.menuFile, words.file)
	set(w.menuView, words.view)
	set(w.menuFileImport, words.importOPML)
	set(w.menuFileExportOPML, words.exportOPML)
	set(w.menuFileExportFavorites, words.exportFavorites)
	set(w.menuFileRestoreFavorites, words.restoreFavorites)
}

// setSidebarHidden hides or shows the sidebar pane from a toolbar control or
// a menu command, both of which run on the main thread.
func (w *Window) setSidebarHidden(hidden bool) {
	apply := func() {
		w.sidebarHidden = hidden
		if w.menuSidebar != nil {
			w.menuSidebar.SetLabel(w.sidebarMenuLabelIn(effectiveLocale()))
		}
	}
	if w.window != nil {
		w.window.Update(apply)
		return
	}
	apply()
}

func (w *Window) sidebarMenuLabel() string { return w.sidebarMenuLabelIn("en") }

// sidebarMenuLabelIn is sidebarMenuLabel in locale.
func (w *Window) sidebarMenuLabelIn(locale string) string {
	words := toolbarCopy(locale)
	if w.sidebarHidden {
		return words.showSidebar
	}
	return words.hideSidebar
}

// syncRefreshMenu dims the View menu's Refresh command while a refresh is
// running or while a quota pause or a missing key makes one impossible, as the
// toolbar control is dimmed.
func (w *Window) syncRefreshMenu() {
	if w.menuRefresh != nil {
		w.menuRefresh.SetEnabled(!w.app.Busy && !w.offline && !w.app.refreshBlocked(time.Now()))
	}
}
