package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The window chrome uses a unified full-width 40 pt top bar drawn over the
// hidden-inset title bar (traffic lights, folio brand, sidebar toggle, and
// overflow menu). Toolbar controls are 28 pt with 16 pt glyphs and no bezel;
// their spacing comes from the shared 4 pt ladder in ui/theme.go. The RSS
// workspace's 44 pt filter strip still shares contentStripHeight and
// fitFilterStrip with the 200 pt search field and its 124 pt minimum.
const (
	toolbarHeight      float32 = 40
	toolbarControl     float32 = 28
	toolbarGlyph       float32 = 16
	contentStripHeight float32 = 44
	searchFieldWidth   float32 = 200
	searchFieldMin     float32 = 124
)

// The toolbar uses native SF Symbols, like the status popover and the
// shared pane states. The control's own label names the command; the glyph
// is decoration and carries a stable name for frame tests.
const (
	toolbarSymbolSidebar = "sidebar.left"
	toolbarSymbolRefresh = "arrow.clockwise"
	toolbarSymbolMore    = "ellipsis.circle"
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
	searchVideos     string
	cmdPlaceholder   string
	markAllRead      string
	filterAll        string
	filterUnread     string
	filterTipVideos  string
	filterTipRSS     string
	filterTipNA      string
}

// toolbarCopy returns the toolbar words in locale.
func toolbarCopy(locale string) toolbarWords {
	if localeIsChinese(locale) {
		return toolbarWords{
			refresh: "刷新", refreshing: "正在刷新", more: "更多", settings: "设置…",
			importOPML: "导入 OPML…", exportOPML: "导出 OPML…",
			exportFavorites: "导出收藏…", restoreFavorites: "恢复收藏…",
			showSidebar: "显示边栏", hideSidebar: "隐藏边栏", file: "文件", view: "视图",
			cmdPlaceholder: "搜索或运行命令", markAllRead: "全部标为已读",
			filterAll: "显示全部", filterUnread: "仅显示未读",
			filterTipVideos: "切换全部 / 仅看未看", filterTipRSS: "切换全部 / 仅看未读",
			filterTipNA: "仅视频与 RSS 支持筛选",
		}
	}
	return toolbarWords{
		refresh: "Refresh", refreshing: "Refreshing", more: "More", settings: "Settings…",
		importOPML: "Import OPML…", exportOPML: "Export OPML…",
		exportFavorites: "Export Favorites…", restoreFavorites: "Restore Favorites…",
		showSidebar: "Show Sidebar", hideSidebar: "Hide Sidebar", file: "File", view: "View",
		cmdPlaceholder: "Search or command", markAllRead: "Mark all as read",
		filterAll: "Showing all", filterUnread: "Showing unread",
		filterTipVideos: "Toggle all / unwatched only", filterTipRSS: "Toggle all / unread only",
		filterTipNA: "All / Unread toggle applies to Videos & RSS",
	}
}

func (w *Window) anyModalOpen() bool {
	return w.addDialog.open || w.addRSSDialog.open || w.addLinkDialog.open || w.wereadLoginOpen || w.cmdPalette().open || w.confirmMarkAllState().open
}

func windowSettings(app *App) core.Settings {
	if app == nil {
		return core.Settings{}
	}
	return app.settingsSnapshot()
}

// resolveWindowAppearance resolves the effective dark mode, palette tokens,
// and matching ui.Theme from saved local settings. When ThemeMode overrides
// the system appearance, the derived ui.Theme starts from the opposite base
// theme so un-overridden system fields (scrollbars, pressed plates) match.
func resolveWindowAppearance(base *ui.Theme, settings core.Settings) (mui.Tokens, ui.Theme) {
	if base == nil {
		base = ui.LightTheme()
	}
	dark := mui.ResolveThemeDark(settings.ThemeMode, base.Dark)
	tokens := mui.NewTokensForPalette(base, dark, settings.PaletteID, settings.SchemeStyle)
	themed := *base
	if dark != base.Dark {
		if dark {
			themed = *ui.DarkTheme()
		} else {
			themed = *ui.LightTheme()
		}
		if base.Spacing > 0 {
			themed.Spacing = base.Spacing
		}
		if base.FontSize > 0 {
			themed.FontSize = base.FontSize
		}
		if base.TooltipDelay != 0 {
			themed.TooltipDelay = base.TooltipDelay
		}
		if base.Radius > 0 {
			themed.Radius = base.Radius
		}
	}
	themed.Dark = dark
	themed.Background = tokens.App
	themed.Surface = tokens.Surface
	themed.SurfaceHover = tokens.SurfaceHover
	themed.Border = tokens.Border
	themed.Text = tokens.Text
	themed.TextMuted = tokens.Muted
	themed.Accent = tokens.Accent
	themed.AccentText = tokens.AccentText
	themed.Danger = tokens.Danger
	themed.Warning = tokens.Warning
	themed.Success = tokens.Success
	themed.Focus = tokens.Focus
	return tokens, themed
}

func prefersReducedMotion(c *ui.Context, settings core.Settings) bool {
	return (c != nil && c.Preferences().ReduceMotion) || settings.ReduceMotion
}

// shell is the window root: the full-width unified top bar across the top, then
// the navigation rail and the panes beneath it. The top bar owns the top-left
// corner where the macOS traffic lights sit, so the rail sits cleanly below it
// without a divider crossing the window controls. The root takes files dropped
// anywhere on the window for the Raindrop import.
func (w *Window) shell(c *ui.Context) {
	t := c.Theme()
	settings := windowSettings(w.app)
	tokens, themed := resolveWindowAppearance(t, settings)
	railTokens := tokens
	if !settings.RailFollowTheme {
		railTokens = mui.NewTokens(t, themed.Dark)
	}
	w.frame = c
	w.inShell = true
	defer func() { w.inShell = false }()
	// The View menu lives outside the frame, so its Refresh command follows the
	// active workspace and that workspace's refresh state on every frame.
	w.syncRefreshMenu()
	c.OnWindowShortcut(ui.Cmd, ui.KeyK, w.toggleCommandPalette)
	maximized := w.readLaterMaximized()
	w.railShown = !maximized
	for _, toast := range w.pendingToasts {
		w.enqueueCustomToast(toast.Title, toast.Type == "error", c.Now())
	}
	w.pendingToasts = nil
	ui.Themed(c, &themed).Fill().Background(tokens.App).Children(func() {
		root := ui.Column(c.Key("app-shell")).Fill().Background(tokens.App)
		root.Children(func() {
			w.toolbar(c, tokens)
			w.winProgressBar(c, tokens)
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				if !maximized {
					w.rail(c, railTokens)
				}
				ui.Column(c).Grow(1).MinWidth(0).Children(func() { w.view(c) })
			})
			w.fixtureOpenDialog()
			// The add-subscription, add-RSS, add-link, WeRead login and drop panels
			// are modal surfaces over the whole window, rail and toolbar included.
			w.addDialogModal(c, tokens)
			w.addRSSDialogModal(c, tokens)
			w.addLinkModal(c, tokens)
			w.wereadLoginModal(c, tokens)
			w.commandPaletteModal(c, tokens)
			w.confirmMarkAllModal(c, tokens)
			w.customToastStack(c, tokens)
			if root.FileDragOver() {
				w.readLaterDropOverlay(c, tokens)
			}
			if files := root.DroppedFiles(); len(files) > 0 {
				w.handleDroppedFiles(c, tokens, files)
			}
		})
		w.drawThemeRevealOverlay(c, root)
	})
}

// toolbar draws the 40 pt full-width unified top bar: the traffic light safe
// zone, the folio wordmark and the sidebar toggle on the leading side, a
// centered ⌘K command entry pill, and the mark-all-read, unread filter toggle,
// and overflow menu on the trailing side (refresh lives at the bottom of the
// navigation rail). Every control is borderless so the bar reads as part of
// the window frame.
func (w *Window) toolbar(c *ui.Context, t mui.Tokens) {
	// The traffic lights keep their own room, so the wordmark starts clear of
	// them whatever the title bar style reports. Full screen has no controls
	// to clear, so the bar keeps one panel inset instead.
	leading := max(c.TitleBar().Left+mui.Space(2), mui.Space(3.5))
	words := toolbarCopy(c.Locale())
	bar := ui.Column(c.Key("window-toolbar")).Height(toolbarHeight).Shrink(0).FillWidth().Background(t.Sidebar).DragWindow()
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	bar.Children(func() {
		// The controls are one stop of Tab, as a toolbar's are natively; the
		// arrows move between them.
		ui.Row(c).Fill().Padding(0, mui.Space(3.5), 0, leading).AlignItems(ui.Center).Gap(mui.Space(2)).
			Role(ui.RoleToolbar).Label("Toolbar").FocusGroup(ui.Horizontal).Children(func() {
			if img := mui.FolioIcon(); img != nil {
				ui.Image(c, img).Key("toolbar-brand-icon").Size(16, 16).Radius(4).Shrink(0)
			}
			mui.ToolbarTitle.Apply(ui.Text(c.Key("toolbar-brand"), "folio")).TextColor(t.Text).SingleLine().Shrink(0)
			w.sidebarToggle(c, t)
			ui.Spacer(c)
			// Centered ⌘K command entry pill
			cmdPill := ui.ButtonBase(c).Key("toolbar-cmd-pill").
				Height(24).Padding(0, 9).Radius(mui.RadiusControl).
				Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
				Label(words.cmdPlaceholder).Tooltip(words.cmdPlaceholder + " (⌘K)").
				Cursor(ui.CursorPointer).Transition(mui.Fade).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			cmdPill.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(mui.Space(1.5)).Children(func() {
					ui.Icon(c, mui.IconSearch).Size(12, 12).TextColor(t.Muted).Role(ui.RoleNone)
					ui.Text(c, words.cmdPlaceholder).FontSize(11.5).TextColor(t.Muted).SingleLine()
					ui.Row(c.Key("toolbar-cmd-kbd")).Padding(0, 4).Radius(3).
						Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
						AlignItems(ui.Center).Children(func() {
						ui.Text(c, "⌘K").FontSize(10).TextColor(t.Muted).SingleLine()
					})
				})
			})
			if cmdPill.Clicked() {
				w.toggleCommandPalette()
			}
			ui.Spacer(c)
			ws := w.activeWorkspaceName()
			if ws == WorkspaceVideos || ws == WorkspaceRSS {
				w.toolbarControl(c, t, toolbarControlSpec{
					key:      "tb-mark-all",
					label:    words.markAllRead,
					tooltip:  words.markAllRead,
					disabled: w.offline,
					content: func() {
						color := t.Muted
						if w.offline {
							color = t.Faint
						}
						ui.Icon(c, mui.IconDoneAll).Size(toolbarGlyph, toolbarGlyph).
							TextColor(color).Role(ui.RoleNone)
					},
					onClick: func() { w.toolbarMarkAllRead() },
				})
				unreadOn := w.toolbarUnreadFilterOn()
				tip := words.filterTipRSS
				if ws == WorkspaceVideos {
					tip = words.filterTipVideos
				}
				w.toolbarControl(c, t, toolbarControlSpec{
					key:     "tb-unread-toggle",
					label:   tip,
					tooltip: tip,
					on:      unreadOn,
					content: func() {
						color := t.Muted
						ic := mui.IconFilterAll
						if unreadOn {
							color = t.Accent
							ic = mui.IconFilterUnread
						}
						ui.Icon(c, ic).Size(toolbarGlyph, toolbarGlyph).
							TextColor(color).Role(ui.RoleNone)
					},
					onClick: func() { w.toolbarToggleUnreadFilter() },
				})
			}
			w.overflowControl(c, t)
		})
	})
}

// winProgressBar is the 2 pt indeterminate line under the unified top bar
// while the active workspace refreshes, matching .win-progress + macProgress.
func (w *Window) winProgressBar(c *ui.Context, t mui.Tokens) {
	active := w.app != nil && w.workspaceRefreshRunning(w.activeWorkspaceName())
	xPercent, opacity, show := w.winProgressMotion(c, active)
	if !show {
		return
	}
	bar := ui.Box(c.Key("win-progress")).Absolute().Top(toolbarHeight).Left(0).Right(0).
		Height(2).ZIndex(30).Clip().Opacity(opacity).IgnoreInput(true)
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		if xPercent == 0 && opacity < 1 {
			// Reduced motion: the static full-width pill at 60%.
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, t.Accent, 1)
			return
		}
		wPill := r.W * 0.32
		x := r.X + wPill*(xPercent/100)
		p.Fill(ui.Rect{X: x, Y: r.Y, W: wPill, H: r.H}, t.Accent, 1)
	})
}

func (w *Window) toolbarUnreadFilterOn() bool {
	if w.app == nil {
		return false
	}
	return w.app.UnreadOnly
}

func (w *Window) toolbarToggleUnreadFilter() {
	if w.app == nil {
		return
	}
	w.app.UnreadOnly = !w.app.UnreadOnly
	if w.frame != nil {
		w.frame.Invalidate()
	}
}

func videoBulkReadToast(locale string, changed int) string {
	zh := localeIsChinese(locale)
	switch {
	case changed == 0 && zh:
		return "没有需要标记的视频"
	case changed == 0:
		return "No videos to mark"
	case changed == 1 && zh:
		return "已将 1 个视频标记为已读"
	case changed == 1:
		return "Marked 1 video as read"
	case zh:
		return fmt.Sprintf("已将 %d 个视频标记为已读", changed)
	}
	return fmt.Sprintf("Marked %d videos as read", changed)
}

func (w *Window) toolbarMarkAllRead() {
	if w.app == nil {
		return
	}
	locale := effectiveLocale()
	if w.frame != nil && w.frame.Valid() {
		locale = w.frame.Locale()
	}
	zh := localeIsChinese(locale)
	if w.offline {
		msg := "Offline: couldn't mark all as read"
		if zh {
			msg = "当前离线，无法全部标为已读"
		}
		w.toast(w.frame, msg, true)
		return
	}
	ws := w.activeWorkspaceName()
	if ws != WorkspaceRSS && ws != WorkspaceVideos {
		return
	}
	if ws == WorkspaceVideos {
		w.confirmMarkAllVideosRead(w.frame, w.titleIn(locale), w.app.VisibleVideos())
		return
	}
	changed, err := w.app.MarkAllReadForWorkspace()
	if err != nil {
		msg := "Couldn't update the read state"
		if zh {
			msg = "无法更新已读状态"
		}
		w.toast(w.frame, msg, true)
		return
	}
	msg := videoBulkReadToast(locale, changed)
	if ws == WorkspaceRSS {
		msg = rssBulkReadToast(locale, changed)
	}
	w.toast(w.frame, msg, false)
	if w.frame != nil && w.frame.Valid() {
		w.frame.Invalidate()
	}
	w.invalidateMainWindow()
}

// toolbarControl is one borderless 28 pt toolbar control. It takes the
// sidebar and overflow faces from the tokens and shows the focus ring 3 pt
// outside its bounds.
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
			ui.Icon(c, mui.IconSidebar).Size(toolbarGlyph, toolbarGlyph).
				TextColor(color).Role(ui.RoleNone)
		},
		onClick: func() { w.setSidebarHidden(!w.sidebarHidden) },
	})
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
			ui.Icon(c, mui.IconMore).Size(toolbarGlyph, toolbarGlyph).
				TextColor(t.Muted).Role(ui.RoleNone)
		},
	})
	el.PopoverMenuButton(func(m *ui.Menu) { w.overflowMenuIn(c.Locale(), m) },
		ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
}

// overflowMenu is the toolbar's overflow: the commands that also exist as
// toolbar controls or menu commands, then the secondary ones. Anything that
// cannot run right now is dimmed, not hidden.
func (w *Window) overflowMenu(m *ui.Menu) { w.overflowMenuIn(effectiveLocale(), m) }

// openWorkspaceAdd dispatches the add action to the active workspace's own
// entry modal, matching the prototype's add-button behavior.
func (w *Window) openWorkspaceAdd() {
	switch w.activeWorkspaceName() {
	case WorkspaceRSS:
		w.openAddRSSDialog()
	case WorkspaceReadLater:
		w.openAddLinkDialog()
	case WorkspaceWeChatNotes:
		w.openWereadLogin()
	default:
		w.openAddDialog()
	}
}

// overflowMenuIn is overflowMenu in the reader's language.
func (w *Window) overflowMenuIn(locale string, m *ui.Menu) {
	words := toolbarCopy(locale)
	refreshDisabled, _ := w.refreshDisabledReasonIn(locale)
	if m.Item(words.refresh).Shortcut(ui.Cmd, ui.KeyR).Disabled(refreshDisabled).Chosen() {
		w.refreshActiveWorkspace()
	}
	if m.Item(words.settings).Shortcut(ui.Cmd, ui.KeyComma).Chosen() {
		w.openSettingsWindow()
	}
	if m.Item(sidebarMenuCopy(locale).addSubscription).Chosen() {
		w.openWorkspaceAdd()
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
		channelWidth = 36 // the channel menu's collapsed glyph width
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
			return "微信读书"
		}
		return "WeRead"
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
	return "folio"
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
		w.refreshActiveWorkspace()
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

// syncRefreshMenu dims the View menu's Refresh command while the active
// workspace cannot refresh: a running refresh, a missing key or quota pause on
// Videos, or offline where the workspace needs the network. The overflow item
// reads the same answer.
func (w *Window) syncRefreshMenu() {
	if w.menuRefresh == nil {
		return
	}
	disabled, _ := w.refreshDisabledReason()
	enabled := !disabled
	if w.menuRefresh.IsEnabled() != enabled {
		w.menuRefresh.SetEnabled(enabled)
	}
}
