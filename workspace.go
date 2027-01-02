package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// The four top-level workspaces.
const (
	WorkspaceVideos      = "videos"
	WorkspaceRSS         = "rss"
	WorkspaceReadLater   = "read_later"
	WorkspaceWeChatNotes = "wechat_notes"
)

// DefaultWorkspaceOrder is the standard initial order of the dock items.
var DefaultWorkspaceOrder = []string{
	WorkspaceVideos,
	WorkspaceRSS,
	WorkspaceReadLater,
	WorkspaceWeChatNotes,
}

// isValidWorkspace reports whether id is a valid top-level workspace.
func isValidWorkspace(id string) bool {
	switch id {
	case WorkspaceVideos, WorkspaceRSS, WorkspaceReadLater, WorkspaceWeChatNotes:
		return true
	default:
		return false
	}
}

// sanitizeWorkspaceOrder validates and ensures all 4 workspaces are present exactly once.
func sanitizeWorkspaceOrder(order []string) []string {
	seen := map[string]bool{}
	var res []string
	for _, id := range order {
		if isValidWorkspace(id) && !seen[id] {
			seen[id] = true
			res = append(res, id)
		}
	}
	for _, id := range DefaultWorkspaceOrder {
		if !seen[id] {
			res = append(res, id)
		}
	}
	return res
}

// workspaceDockDrag is the payload carried when dragging a dock item.
type workspaceDockDrag struct {
	ID    string
	Index int
}

// WorkspaceState isolates per-workspace parameters so switching back and forth
// restores each workspace's state without cross-contamination.
type WorkspaceState struct {
	Search         string
	Filter         string
	UnreadOnly     bool
	Selected       string
	SelectedItemID string
	SelectedIndex  *int
	// SidebarScroll is where the workspace's sidebar list is scrolled. Each
	// workspace keeps its own ScrollState, tracked directly by the sidebar
	// scroll container, so switching pages keeps each page's own place.
	SidebarScroll ui.ScrollState
	// ContentScroll is where the workspace's middle timeline is scrolled.
	ContentScroll ui.ScrollState
	// RSSList holds the virtualized article list's row measurement and scroll anchor.
	RSSList ui.ListState
	// Reader is the RSS reading view's place: the open article, where its body
	// is scrolled, and its section rail. Switching pages keeps it, so coming
	// back to an article returns to the section being read.
	Reader rssReaderState
	// AnimKey and AnimStart drive frame-based entrance animations (such as
	// video grid macCardIn and WeRead heatmap hmPop) per workspace.
	AnimKey   string
	AnimStart time.Time
}

// workspaceAnimElapsed returns the elapsed duration for the active entrance
// animation keyed by key in the given workspace, restarting the clock when
// key changes or has not started yet.
func (w *Window) workspaceAnimElapsed(workspace, key string, now time.Time) time.Duration {
	w.ensureWorkspaceInit()
	st := w.workspaceStates[workspace]
	if st == nil {
		st = &WorkspaceState{Selected: "all"}
		w.workspaceStates[workspace] = st
	}
	if st.AnimKey != key || st.AnimStart.IsZero() {
		st.AnimKey = key
		st.AnimStart = now
		return 0
	}
	if v := os.Getenv("FOLIO_FIXTURE_ANIM_ELAPSED_MS"); v != "" && workspace == WorkspaceVideos {
		if ms, err := strconv.Atoi(v); err == nil && ms >= 0 {
			return time.Duration(ms) * time.Millisecond
		}
	}
	d := now.Sub(st.AnimStart)
	if d < 0 {
		return 0
	}
	return d
}

// workspaceSidebarScroll returns the sidebar scroll state of a workspace,
// created on first use so a page keeps its own place.
func (w *Window) workspaceSidebarScroll(id string) *ui.ScrollState {
	w.ensureWorkspaceInit()
	st := w.workspaceStates[id]
	if st == nil {
		st = &WorkspaceState{Selected: "all"}
		w.workspaceStates[id] = st
	}
	return &st.SidebarScroll
}

// workspaceRSSArticlesScroll returns the article list scroll state for RSS.
func (w *Window) workspaceRSSArticlesScroll() *ui.ScrollState {
	w.ensureWorkspaceInit()
	st := w.workspaceStates[WorkspaceRSS]
	if st == nil {
		st = &WorkspaceState{Selected: "all"}
		w.workspaceStates[WorkspaceRSS] = st
	}
	return &st.ContentScroll
}

// workspaceRSSArticlesList returns the virtualized list state for the RSS article column.
func (w *Window) workspaceRSSArticlesList() *ui.ListState {
	w.ensureWorkspaceInit()
	st := w.workspaceStates[WorkspaceRSS]
	if st == nil {
		st = &WorkspaceState{Selected: "all"}
		w.workspaceStates[WorkspaceRSS] = st
	}
	return &st.RSSList
}

func (w *Window) ensureWorkspaceInit() {
	if w.workspaceStates == nil {
		w.workspaceStates = make(map[string]*WorkspaceState, 4)
		videosSelected := "all"
		if w.app != nil && w.app.Selected != "" {
			videosSelected = w.app.Selected
		}
		var videosItemID string
		var videosSearch, videosFilter string
		var videosUnreadOnly bool
		if w.app != nil {
			videosItemID = w.app.SelectedVideoID
			videosSearch = w.app.Search
			videosFilter = w.app.ChannelFilter
			videosUnreadOnly = w.app.UnreadOnly
		}
		w.workspaceStates[WorkspaceVideos] = &WorkspaceState{
			Search:         videosSearch,
			Filter:         videosFilter,
			UnreadOnly:     videosUnreadOnly,
			Selected:       videosSelected,
			SelectedItemID: videosItemID,
		}
		var rssItemID string
		if w.app != nil {
			rssItemID = w.app.SelectedRSSArticleID
		}
		w.workspaceStates[WorkspaceRSS] = &WorkspaceState{
			Selected:       "all",
			SelectedItemID: rssItemID,
		}
		w.workspaceStates[WorkspaceReadLater] = &WorkspaceState{Selected: "all"}
		w.workspaceStates[WorkspaceWeChatNotes] = &WorkspaceState{Selected: "all"}
	}
	if w.activeWorkspace == "" {
		target := WorkspaceVideos
		if w.app != nil && isValidWorkspace(w.app.Settings.ActiveWorkspace) {
			target = w.app.Settings.ActiveWorkspace
		}
		w.activeWorkspace = target
		if target != WorkspaceVideos {
			w.restoreWorkspaceState(target)
		}
	}
}

// activeWorkspaceName returns the currently active workspace.
func (w *Window) activeWorkspaceName() string {
	w.ensureWorkspaceInit()
	return w.activeWorkspace
}

// currentWorkspaceOrder returns the dock items in order.
func (w *Window) currentWorkspaceOrder() []string {
	if w.app != nil {
		return w.app.WorkspaceOrder()
	}
	return append([]string(nil), DefaultWorkspaceOrder...)
}

// selectWorkspace switches to the specified workspace, preserving state isolation.
func (w *Window) selectWorkspace(target string) {
	w.ensureWorkspaceInit()
	if !isValidWorkspace(target) || target == w.activeWorkspace {
		return
	}
	if w.renamingGroupID != "" {
		w.commitRenameGroup(w.renamingGroupID, w.renamingGroupName)
	}
	if w.renamingRSSGroupID != "" {
		w.commitRenameRSSGroup(w.renamingRSSGroupID, w.renamingRSSGroupName)
	}
	if w.renamingRSSFeedID != "" {
		w.commitRenameRSSFeed(w.renamingRSSFeedID, w.renamingRSSFeedName)
	}
	w.saveWorkspaceState(w.activeWorkspace)
	if w.activeWorkspace == WorkspaceReadLater && target != WorkspaceReadLater {
		w.readLater.maximized = false
		w.readLater.headerPeek = false
	}
	if w.activeWorkspace == WorkspaceWeChatNotes && target != WorkspaceWeChatNotes && w.wereadLoginOpen {
		// The modal only lives in the WeRead workspace, so leaving it must
		// close the login dialog and its temporary pairing listener.
		w.closeWereadLogin()
	}
	w.activeWorkspace = target
	if w.app != nil {
		_ = w.app.SetActiveWorkspace(target)
	}
	w.restoreWorkspaceState(target)
	appIdleReclaimer.Schedule()
}

// selectWorkspaceByIndex selects the workspace at position index in current order.
func (w *Window) selectWorkspaceByIndex(index int) {
	order := w.currentWorkspaceOrder()
	if index >= 0 && index < len(order) {
		w.selectWorkspace(order[index])
	}
}

// moveWorkspace moves the dock item with id to target index to.
func (w *Window) moveWorkspace(id string, to int) {
	order := w.currentWorkspaceOrder()
	idx := slices.Index(order, id)
	if idx < 0 {
		return
	}
	order = slices.Delete(order, idx, idx+1)
	if to > idx {
		to--
	}
	if to < 0 {
		to = 0
	}
	if to > len(order) {
		to = len(order)
	}
	order = slices.Insert(order, to, id)
	if w.app != nil {
		_ = w.app.SetWorkspaceOrder(order)
	}
}

// saveWorkspaceState captures the active workspace's state before switching away.
func (w *Window) saveWorkspaceState(id string) {
	w.ensureWorkspaceInit()
	st := w.workspaceStates[id]
	if st == nil {
		st = &WorkspaceState{}
		w.workspaceStates[id] = st
	}
	if w.app != nil {
		st.Search = w.app.Search
		st.Filter = w.app.ChannelFilter
		st.UnreadOnly = w.app.UnreadOnly
		st.Selected = w.app.Selected
		if id == WorkspaceVideos {
			st.SelectedItemID = w.app.SelectedVideoID
		} else if id == WorkspaceRSS {
			st.SelectedItemID = w.app.SelectedRSSArticleID
			st.Reader = w.rssReader
		}
	}
	st.SelectedIndex = w.selectedIndex
}

// restoreWorkspaceState restores the target workspace's state.
func (w *Window) restoreWorkspaceState(id string) {
	w.ensureWorkspaceInit()
	st := w.workspaceStates[id]
	if st == nil {
		st = &WorkspaceState{Selected: "all"}
		w.workspaceStates[id] = st
	}
	if w.app != nil {
		w.app.Search = st.Search
		w.app.ChannelFilter = st.Filter
		w.app.UnreadOnly = st.UnreadOnly
		w.app.Selected = st.Selected
		if id == WorkspaceVideos {
			w.app.SelectedVideoID = st.SelectedItemID
		} else {
			w.app.SelectedVideoID = ""
		}
		if id == WorkspaceRSS {
			if st.SelectedItemID == "" {
				if articles := w.app.VisibleRSSArticles(); len(articles) > 0 {
					st.SelectedItemID = articles[0].ID
				}
			}
			w.app.SelectRSSArticle(st.SelectedItemID)
		} else {
			w.app.SelectedRSSArticleID = ""
		}
		if id == WorkspaceReadLater && w.app.SelectedReadLaterID == "" {
			if items := w.filteredReadLaterItems(); len(items) > 0 {
				w.app.SelectReadLaterItem(items[0].ID)
			}
		}
	}
	if id == WorkspaceRSS {
		w.rssReader = st.Reader
		// A selection the window restores is an article the reader opens
		// again, so it gets the same fetch a click would start.
		if w.app != nil {
			if art := w.app.SelectedRSSArticle(); art != nil {
				w.openRSSFullText(*art)
			}
		}
	} else {
		w.rssReader = rssReaderState{}
	}
	w.selectedIndex = st.SelectedIndex
}

type dockItemMeta struct {
	Icon  mui.WorkspaceIconKind
	Title string
}

// dockMeta names one dock entrance. Its title is the workspace's name in the
// active locale (RSS stays RSS in both), used as the accessible label and as
// the base of the tooltip that also names the slot's shortcut.
func dockMeta(locale, id string) dockItemMeta {
	zh := strings.HasPrefix(strings.ToLower(locale), "zh")
	switch id {
	case WorkspaceVideos:
		title := "Videos"
		if zh {
			title = "视频"
		}
		return dockItemMeta{Icon: mui.WorkspaceIconVideos, Title: title}
	case WorkspaceRSS:
		return dockItemMeta{Icon: mui.WorkspaceIconRSS, Title: "RSS"}
	case WorkspaceReadLater:
		title := "Read Later"
		if zh {
			title = "稍后读"
		}
		return dockItemMeta{Icon: mui.WorkspaceIconReadLater, Title: title}
	case WorkspaceWeChatNotes:
		title := "WeRead"
		if zh {
			title = "微信读书"
		}
		return dockItemMeta{Icon: mui.WorkspaceIconWeChatNotes, Title: title}
	}
	return dockItemMeta{Title: id}
}

// readLaterFilterKey returns the normalized Read Later sidebar filter id.
func (w *Window) readLaterFilterKey() string {
	switch w.readLater.filter {
	case "starred", string(core.ReadLaterSourceRaindrop), string(core.ReadLaterSourceRSS), string(core.ReadLaterSourceManual):
		return w.readLater.filter
	default:
		return "all"
	}
}

// readLaterSidebar renders the Read Later workspace sidebar: header plus the
// five filter rows (All Saved, Starred, Raindrop, From RSS, Manual) with counts.
func (w *Window) readLaterSidebar(c *ui.Context, t mui.Tokens, sidebar ui.Element) {
	nav := &sidebarNav{w: w, focus: w.sidebarFocus, actions: map[string]func(){}}
	w.sidebarFocus = ""
	zh := localeIsChinese(c.Locale())
	title := "Read Later"
	allLabel, starredLabel, raindropLabel, rssLabel, manualLabel := "All Saved", "Starred", "Raindrop", "From RSS", "Manual"
	if zh {
		title = "稍后读"
		allLabel, starredLabel, rssLabel, manualLabel = "全部保存", "星标", "来自 RSS", "手动添加"
	}

	var total, starred, raindrop, fromRSS, manual int
	if w.app != nil {
		total = len(w.app.ReadLaterItems)
		for _, item := range w.app.ReadLaterItems {
			if item.Starred {
				starred++
			}
			switch item.Source {
			case core.ReadLaterSourceRaindrop:
				raindrop++
			case core.ReadLaterSourceRSS:
				fromRSS++
			case core.ReadLaterSourceManual:
				manual++
			}
		}
	}

	activeFilter := w.readLaterFilterKey()
	selectFilter := func(id string) func() {
		return func() {
			w.readLater.filter = id
			if c != nil {
				c.Invalidate()
			}
		}
	}

	pinned := ui.Column(c.Key("read-later-sidebar-pinned")).FillWidth().Shrink(0).
		Padding(0, mui.Space(2))
	pinned.Children(func() {
		sectionHeader(c, t, title)
	})
	ui.Scroll(c.Key("read-later-sidebar-scroll")).Grow(1).MinHeight(0).Clip().
		TrackScroll(w.workspaceSidebarScroll(WorkspaceReadLater)).
		Padding(mui.FocusRingGap+mui.FocusRing, mui.Space(2), mui.Space(2)+mui.ScrollBottomInset).Children(func() {
		nav.row(c, t, mui.SidebarRow{
			Key: "rl-all", Label: allLabel, Symbol: "bookmark", Count: fmt.Sprintf("%d", total),
			Selected: activeFilter == "all",
			OnClick:  selectFilter("all"),
		})
		nav.row(c, t, mui.SidebarRow{
			Key: "rl-starred", Label: starredLabel, Symbol: "star", Count: fmt.Sprintf("%d", starred),
			Selected: activeFilter == "starred",
			OnClick:  selectFilter("starred"),
		})
		nav.row(c, t, mui.SidebarRow{
			Key: "rl-raindrop", Label: raindropLabel, Symbol: "square.stack.3d.up", Count: fmt.Sprintf("%d", raindrop),
			Selected: activeFilter == string(core.ReadLaterSourceRaindrop),
			OnClick:  selectFilter(string(core.ReadLaterSourceRaindrop)),
		})
		nav.row(c, t, mui.SidebarRow{
			Key: "rl-rss", Label: rssLabel, Symbol: "tray", Count: fmt.Sprintf("%d", fromRSS),
			Selected: activeFilter == string(core.ReadLaterSourceRSS),
			OnClick:  selectFilter(string(core.ReadLaterSourceRSS)),
		})
		nav.row(c, t, mui.SidebarRow{
			Key: "rl-manual", Label: manualLabel, Symbol: "link", Count: fmt.Sprintf("%d", manual),
			Selected: activeFilter == string(core.ReadLaterSourceManual),
			OnClick:  selectFilter(string(core.ReadLaterSourceManual)),
		})
	})

	if nav.focused != "" && nav.focused != w.sidebarKeyboard {
		w.sidebarKeyboard = ""
	}
	sidebar.OnShortcut(0, ui.KeyDown, nav.move(1))
	sidebar.OnShortcut(0, ui.KeyUp, nav.move(-1))
}

// rssLoadingSkeleton draws the six placeholder rows of the RSS column's first
// load across the main area.
func (w *Window) rssLoadingSkeleton(c *ui.Context, t mui.Tokens) {
	ui.Column(c.Key("rss-loading-skeleton")).Fill().Padding(24, 22, 0, 22).Gap(14).Role(ui.RoleGroup).Label("Loading RSS").Children(func() {
		for i := 0; i < 6; i++ {
			ui.Box(c.Key(fmt.Sprintf("rss-skeleton-%d", i))).FillWidth().Height(56).Radius(12).Background(mui.MixOklch(t.Text, t.SurfaceAlt, 0.08))
		}
	})
}

func (w *Window) rssMainArea(c *ui.Context, t mui.Tokens, rowWidth float32) {
	w.installRSSShortcuts(c)
	listWidth := rssListWidthForRoom(w.rssLayout.listWidth, rowWidth)
	w.rssLayout.shownWidth = listWidth
	w.rssLayout.readerWidth = max(rowWidth-listWidth-splitDividerWidth(), 0)
	w.contentWidth = listWidth
	w.gridAvailableWidth = listWidth
	if state := os.Getenv("FOLIO_FIXTURE_PANE_STATE"); state == "quiet" || state == "loading" {
		if state == "quiet" {
			mui.EmptyPane(c, t, mui.EmptySpec{
				Key:      "rss-quiet-timeline",
				Copy:     mui.ChannelEmptyCopy(c.Locale(), false),
				Art:      mui.EmptyArtQuietChannel,
				OnAction: func() { w.refreshActiveWorkspace() },
			})
			return
		}
		w.rssLoadingSkeleton(c, t)
		return
	}
	// An RSS refresh owns its own spinner (railRefresh.rss) instead of
	// App.Busy, so the first empty load shows the skeleton while either holds.
	if w.app != nil && (w.app.Busy || w.railRefresh.rss) && len(w.app.RSSArticles) == 0 && len(w.app.RSSFeeds) > 0 {
		w.rssLoadingSkeleton(c, t)
		return
	}
	if w.app != nil && len(w.app.RSSFeeds) == 0 && len(w.app.RSSGroups) == 0 {
		unified := mui.CopyForEmptyIn(c.Locale(), mui.EmptyNoVideos)
		unified.Symbol = "newspaper"
		mui.EmptyPane(c, t, mui.EmptySpec{
			Key:  "rss-page-empty",
			Copy: unified,
			OnAction: func() {
				w.openAddRSSDialog()
			},
		})
		return
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(listWidth).Shrink(0).MinWidth(0).Children(func() {
			w.rssContent(c, t)
		})
		line := w.rssListDivider(c, t, listWidth, rowWidth)
		ui.Column(c).Grow(1).MinWidth(rssReaderMinWidth).Children(func() {
			w.rssReaderPane(c, t)
		})
		w.rssListDividerGrip(c, t, line, listWidth, rowWidth)
	})
}

// rssListDivider is the 1 pt line between the article list and the reader.
// A press focuses it and the arrows step the list width, so the split works
// without a pointer.
func (w *Window) rssListDivider(c *ui.Context, t mui.Tokens, listWidth, rowWidth float32) ui.Element {
	line := ui.Box(c).Key("rss-list-divider").Width(splitDividerWidth()).FillHeight().
		Focusable().Role(ui.RoleSplitter).Label("Resize article list").
		Range(float64(minRSSListWidth), float64(maxRSSListWidth), float64(listWidth)).
		Step(float64(rssListKeyStep)).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	line.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, t.Border, 0)
	})
	if line.Shortcut(0, ui.KeyLeft) {
		w.setRSSListWidth(listWidth-rssListKeyStep, rowWidth)
	}
	if line.Shortcut(0, ui.KeyRight) {
		w.setRSSListWidth(listWidth+rssListKeyStep, rowWidth)
	}
	return line
}

// rssListDividerGrip carries the drag, the col-resize cursor, the hover ink
// and the double-click reset for the list/reader seam.
func (w *Window) rssListDividerGrip(c *ui.Context, t mui.Tokens, line ui.Element, listWidth, rowWidth float32) {
	handle := ui.Box(c).Key("rss-list-divider-grip").Absolute().Top(0).FillHeight().
		Width(detailsDividerGrip).
		Left(listWidth - (detailsDividerGrip-splitDividerWidth())/2).Cursor(ui.CursorResizeEW)
	dx, _, held := handle.Dragged()
	switch {
	case held:
		line.Focus()
		if dx != 0 {
			w.dragRSSList(dx, listWidth, rowWidth)
		}
	case w.rssLayout.dragging:
		w.rssLayout.dragging = false
		w.rssLayout.overshoot = 0
	}
	if handle.DoubleClicked() {
		w.setRSSListWidth(defaultRSSListWidth, rowWidth)
	}
	handle.Draw(func(p *ui.Painter, r ui.Rect) {
		if handle.Hovered() || w.rssLayout.dragging {
			x := r.X + (detailsDividerGrip-splitDividerWidth())/2
			p.Fill(ui.Rect{X: x, Y: r.Y, W: splitDividerWidth(), H: r.H}, t.Accent, 0)
		}
	})
}

// rssListKeyStep is the article list width an arrow key asks for.
var rssListKeyStep = mui.Space(2)

// rssContent renders Column 2: the RSS middle timeline and search filter bar.
func (w *Window) rssContent(c *ui.Context, t mui.Tokens) {
	var articles []core.RSSArticle
	var feeds map[string]core.RSSFeed
	if w.app != nil {
		articles = w.app.VisibleRSSArticles()
		feeds = w.app.rssFeedsByID()
	}
	if w.aiConfigured() && w.aiSettings().AutoTranslateTitlesOn() {
		w.ensureAITitleTranslations(c, rssTitleCandidates(articles, aiAutoTitleLimit))
	}
	ui.Column(c).Grow(1).MinWidth(0).Background(t.App).Children(func() {
		w.rssArticlesArea(c, t, articles, feeds)
	})
}

// selectedRSSSourceTitle returns the human-readable title for the currently selected RSS source/folder.
func (w *Window) selectedRSSSourceTitle(locale string) string {
	words := rssSmartFeedWords(locale)
	if w.app == nil || w.app.Selected == "all" || w.app.Selected == "" {
		return words.all
	}
	if w.app.Selected == todayDestination {
		return words.today
	}
	if w.app.Selected == "starred" {
		return words.starred
	}
	if strings.HasPrefix(w.app.Selected, "feed:") {
		fid := strings.TrimPrefix(w.app.Selected, "feed:")
		if title := w.app.FeedTitle(fid); title != "" {
			return title
		}
		return fid
	}
	if strings.HasPrefix(w.app.Selected, "group:") {
		gid := strings.TrimPrefix(w.app.Selected, "group:")
		for _, g := range w.app.RSSGroups {
			if g.ID == gid {
				return g.Name
			}
		}
		return gid
	}
	return w.app.Selected
}

// rssSelectionUnreadCount returns the unread count matching the current selection.
func (w *Window) rssSelectionUnreadCount() int {
	if w.app == nil {
		return 0
	}
	selected := w.app.Selected
	if selected == "all" || selected == "" {
		return w.app.RSSUnreadCount("")
	}
	if selected == todayDestination {
		return w.app.RSSTodayUnreadCount()
	}
	if selected == "starred" {
		cnt := 0
		for _, art := range w.app.RSSArticles {
			if art.Starred && !art.Read {
				cnt++
			}
		}
		return cnt
	}
	if strings.HasPrefix(selected, "feed:") {
		fid := strings.TrimPrefix(selected, "feed:")
		return w.app.RSSUnreadCount(fid)
	}
	if strings.HasPrefix(selected, "group:") {
		allowed := make(map[string]bool)
		for _, fid := range w.app.RSSGroupFeedIDs(strings.TrimPrefix(selected, "group:")) {
			allowed[fid] = true
		}
		cnt := 0
		for _, art := range w.app.RSSArticles {
			if allowed[art.FeedID] && !art.Read {
				cnt++
			}
		}
		return cnt
	}
	return w.app.RSSUnreadCount("")
}

// rssColumnHeader renders the NetNewsWire-style column header with source title and unread count.
func (w *Window) rssColumnHeader(c *ui.Context, t mui.Tokens) {
	locale := c.Locale()
	zh := strings.HasPrefix(strings.ToLower(locale), "zh")
	title := w.selectedRSSSourceTitle(locale)
	unread := w.rssSelectionUnreadCount()

	var unreadText string
	if unread == 1 {
		unreadText = "1 unread"
		if zh {
			unreadText = "1 篇未读"
		}
	} else {
		unreadText = fmt.Sprintf("%d unread", unread)
		if zh {
			unreadText = fmt.Sprintf("%d 篇未读", unread)
		}
	}

	header := ui.Row(c.Key("rss-column-header")).Height(36).Shrink(0).FillWidth().
		Padding(0, mui.Space(4)).AlignItems(ui.Center).
		Role(ui.RoleGroup).Label("Article column header")
	header.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	header.Children(func() {
		mui.SectionHeader.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine().Shrink(1)
		ui.Spacer(c)
		mui.Metadata.Apply(ui.Text(c, unreadText)).TextColor(t.Muted).SingleLine().Shrink(0)
	})
}

// rssContentStrip renders the filter and search bar for RSS articles. The
// Unread filter is left out at the All Unread destination, where the
// destination already fixes the set the column lists, so the checkbox would
// have nothing to control.
func (w *Window) rssContentStrip(c *ui.Context, t mui.Tokens, visibleCount int) {
	zh := strings.HasPrefix(strings.ToLower(c.Locale()), "zh")
	searchLabel := "Search articles"
	unreadLabel := "Unread"
	if zh {
		searchLabel = "搜索文章"
		unreadLabel = "未读"
	}
	unreadForced := w.app != nil && w.app.RSSUnreadForced()

	var countText string
	if visibleCount == 1 {
		countText = "1 article"
		if zh {
			countText = "1 篇文章"
		}
	} else {
		countText = fmt.Sprintf("%d articles", visibleCount)
		if zh {
			countText = fmt.Sprintf("%d 篇文章", visibleCount)
		}
	}

	var checkboxWidth float32
	if !unreadForced {
		labelWidth, _ := c.MeasureText(0, ui.Span{Text: unreadLabel, Size: mui.Control.Size, Weight: int(mui.Control.Weight)})
		checkboxWidth = mui.Space(4) + mui.Space(2) + labelWidth
	}
	countWidth, _ := c.MeasureText(0, ui.Span{Text: countText, Size: mui.Metadata.Size, Weight: int(mui.Metadata.Weight)})
	available := w.contentWidth
	if available <= 0 {
		available = windowWidth(c)
	}
	gaps := 3
	if unreadForced {
		gaps = 2
	}
	_, searchWidth, gap, _ := fitFilterStrip(
		max(0, available-2*mui.Space(4)), 0, checkboxWidth, 0, countWidth+2, gaps,
	)

	strip := ui.Row(c.Key("rss-filter-strip")).Height(contentStripHeight).Shrink(0).FillWidth().
		Padding(0, mui.Space(4)).AlignItems(ui.Center).Gap(gap).
		Role(ui.RoleGroup).Label("Article filters")
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})

	strip.Children(func() {
		if w.app != nil {
			rssSearch := ui.SearchField(c.Key("rss-search"), &w.app.Search).
				Width(searchWidth).MinWidth(searchWidth).MaxWidth(searchWidth).Shrink(0).
				Height(toolbarControl).FontSize(mui.Control.Size).Label(searchLabel)
			if w.focusSearch {
				w.focusSearch = false
				rssSearch.Focus()
			}
			if !unreadForced {
				ui.Checkbox(c.Key("rss-unread"), &w.app.UnreadOnly, unreadLabel).
					FontSize(mui.Control.Size).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			}
		}
		ui.Spacer(c)
		ui.Text(c, countText).FontSize(mui.Metadata.Size).TextColor(t.Muted).SingleLine().Shrink(0)
	})
}

// rssArticlesArea renders the virtualized scrollable list of article item rows or the empty state.
func (w *Window) rssArticlesArea(c *ui.Context, t mui.Tokens, articles []core.RSSArticle, feeds map[string]core.RSSFeed) {
	revealID := w.rssRevealSelection
	w.rssRevealSelection = ""
	if len(articles) == 0 {
		w.rssEmptyState(c, t)
		return
	}

	listState := w.workspaceRSSArticlesList()
	listState.Key = func(i int) any { return articles[i].ID }
	listState.Label = func(i int) string { return articles[i].Title }
	if revealID != "" {
		for i := range articles {
			if articles[i].ID == revealID {
				listState.ScrollIntoView(i)
				break
			}
		}
	}

	scroll := ui.List(c.Key("rss-articles-scroll"), listState, len(articles), func(i int) {
		art := articles[i]
		isSelected := w.app.SelectedRSSArticleID == art.ID
		w.rssArticleItemRow(c, t, art, isSelected, feeds, false)
	}).Grow(1).MinHeight(0).Clip().
		TrackScroll(w.workspaceRSSArticlesScroll()).
		Padding(10, 8, 12+7+mui.ScrollBottomInset, 8).
		Gap(2).
		Role(ui.RoleList).Label("Articles")

	scroll.OnShortcut(0, ui.KeyDown, func() {
		w.moveRSSSelection(articles, 1)
	})
	scroll.OnShortcut(0, ui.KeyUp, func() {
		w.moveRSSSelection(articles, -1)
	})
}

// rssArticleItemRow renders one compact article card in the middle column,
// matching the prototype's .rss-item: unread dot and feed meta, two-line title,
// two-line excerpt, reading-time foot with star, and a trailing 68×48 thumb.
func (w *Window) rssArticleItemRow(c *ui.Context, t mui.Tokens, art core.RSSArticle, isSelected bool, feeds map[string]core.RSSFeed, reveal bool) {
	zh := strings.HasPrefix(strings.ToLower(c.Locale()), "zh")
	row := ui.ButtonBase(c).Key("rss-article:"+art.ID).
		FillWidth().Padding(10, 10).
		Radius(mui.RadiusPill).Cursor(ui.CursorPointer).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
		Transition(mui.Fade).Role(ui.RoleListItem).Label(art.Title)
	if isSelected {
		row.Background(t.Surface).Border(mui.Hairline, t.Border).
			Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.05))
	}

	row.ContextMenu(func(m *ui.Menu) {
		if !art.Read {
			readLabel := "Mark as Read"
			if zh {
				readLabel = "标记为已读"
			}
			if m.Item(readLabel).Chosen() {
				w.markRSSArticleRead(c, art)
			}
		}
		starLabel := "Star"
		if zh {
			starLabel = "标星"
		}
		if art.Starred {
			starLabel = "Unstar"
			if zh {
				starLabel = "取消标星"
			}
		}
		if m.Item(starLabel).Chosen() {
			w.toggleRSSArticleStar(c, art)
		}
	})

	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if !isSelected && (row.Hovered() || row.Pressed()) {
			p.Fill(r, t.SurfaceAlt, mui.RadiusPill)
		}
	})

	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
			feed := feeds[art.FeedID]
			feedName := feed.DisplayName()
			if feedName == "" {
				feedName = art.FeedID
			}
			sourceName := feedName
			if sourceName == "" {
				sourceName = art.Author
			}
			if sourceName == "" {
				sourceName = "RSS"
			}

			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				// Meta line: unread dot, feed, middot, date.
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					if !art.Read {
						ui.Row(c).Key("rss-unread-dot:"+art.ID).
							Size(6, 6).Radius(3).Background(t.Accent).Shrink(0).
							Label("Unread: " + art.Title).Children(func() {})
					}
					mui.Metadata.Apply(ui.Text(c, sourceName)).FontSize(11).FontWeight(500).TextColor(t.Muted).
						MaxWidth(140).SingleLine().Shrink(0)
					ui.Text(c, "·").FontSize(11).TextColor(t.Faint).SingleLine().Shrink(0)
					now := time.Now()
					if w.app != nil {
						now = w.app.clockNow()
					}
					ageText := FormatArticleDate(art.PublishedAt, now)
					if compact := compactRelativeAge(art.PublishedAt, now); compact != "" && (strings.HasSuffix(compact, "h") || strings.HasSuffix(compact, "m") || strings.HasSuffix(compact, "d")) {
						ageText = compact
					}
					mui.Metadata.Apply(ui.Text(c, ageText)).
						FontSize(11).TextColor(t.Muted).SingleLine().Shrink(0)
				})

				titleColor := t.Text
				if isSelected {
					titleColor = t.Text
				} else if art.Read {
					titleColor = t.Muted
				}
				weight := mui.Semibold
				if art.Read {
					weight = 400
				}
				titleStyle := mui.Control
				titleStyle.Size = 13
				titleStyle.LineHeight = 17.94
				titleStyle.Weight = weight
				titleMax := w.rssLayout.shownWidth - 114
				titleWidth := balancedWrapWidth(c, titleStyle, art.Title, titleMax)
				ui.Text(c, art.Title).FontSize(13).FontWeight(int(weight)).LineHeight(1.38).
					TextColor(titleColor).MaxWidth(titleWidth).MaxLines(2).Wrap()
				// While the reader translates, the list keeps its original titles
				// like the prototype; the secondary translated title is for browsing
				// with translation off.
				if w.aiConfigured() && !w.aiTranslationOn && w.aiSettings().AutoTranslateTitlesOn() {
					if tr := w.aiLookupTranslation(w.aiCurrentPromptHash(), art.Title); tr != "" && tr != art.Title {
						ui.Text(c, tr).FontSize(11).TextColor(t.Muted).MaxLines(1).Wrap()
					}
				}

				snippet := art.Snippet
				if strings.TrimSpace(snippet) == "" {
					snippet = core.CleanSnippet(art.ContentHTML, "", 200)
				}
				if snippet != "" {
					snippetColor := t.Text.Mix(t.Muted, 0.72)
					if art.Read {
						snippetColor = t.Muted
					}
					ui.Text(c, snippet).FontSize(12).FontWeight(400).LineHeight(1.46).
						TextColor(snippetColor).MaxLines(2).Wrap()
				}

				// Foot line: reading time + star.
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					minutes := fmt.Sprintf("%d min", rssArticleReadMinutes(art))
					mui.Metadata.Apply(ui.Text(c, minutes)).FontSize(11).TextColor(t.Muted).SingleLine()
					if art.Starred {
						ui.Row(c).Key("rss-starred-mark:" + art.ID).Shrink(0).AlignItems(ui.Center).
							Role(ui.RoleImage).Label("Starred: " + art.Title).Children(func() {
							sfsymbols.Symbol(c, "star.fill").Size(12).
								Color(ui.RGBA(216, 158, 24, 255)).Element.Role(ui.RoleNone)
						})
					}
				})
			})

			// The article picture trails the row, after the text column.
			mui.ArticleThumbnail(c, t, art.HeroImage, feed.AvatarURL, feed.ID, feedName, art.Title, mui.ArticleThumbnailWidth, mui.ArticleThumbnailHeight)
		})
	})

	if reveal {
		row.ScrollIntoView()
	}

	if row.Clicked() {
		w.selectRSSArticle(art.ID)
	}
}

// selectRSSArticle opens the article the reader chose - a click, Return, or a
// step through the column: the row loads in the reader, its full-text fetch
// starts when the feed asks for it, and the article is marked read. A selection
// restored without a reader's act goes through App.SelectRSSArticle instead and
// marks nothing.
func (w *Window) selectRSSArticle(id string) {
	if w.app == nil {
		return
	}
	if err := w.app.OpenRSSArticle(id); err != nil {
		w.toast(nil, "Couldn't update the read state", true)
	}
	art := w.app.SelectedRSSArticle()
	if art != nil {
		w.openRSSFullText(*art)
		if w.onRSSArticleSelected != nil {
			w.onRSSArticleSelected(*art)
		}
	}
}

// moveRSSSelection moves the selected article up or down in visual order.
func (w *Window) moveRSSSelection(articles []core.RSSArticle, delta int) {
	if len(articles) == 0 {
		return
	}
	current := -1
	for i, art := range articles {
		if art.ID == w.app.SelectedRSSArticleID {
			current = i
			break
		}
	}
	target := 0
	if current >= 0 {
		target = current + delta
	} else if sel := w.app.SelectedRSSArticle(); sel != nil {
		target = rssNeighbourIndex(articles, *sel, delta)
	}
	if target < 0 {
		target = 0
	}
	if target >= len(articles) {
		target = len(articles) - 1
	}
	w.selectRSSArticle(articles[target].ID)
	w.rssRevealSelection = articles[target].ID
}

// rssNeighbourIndex reports which visible article a step from sel should
// reach when sel itself is no longer listed: the first one older than it for
// +1, or past the end when it has no older neighbour; the last one newer for
// -1, or -1 when it has no newer one.
func rssNeighbourIndex(articles []core.RSSArticle, sel core.RSSArticle, delta int) int {
	if delta > 0 {
		for i, art := range articles {
			if rssArticleNewer(sel, art) {
				return i
			}
		}
		return len(articles)
	}
	target := -1
	for i, art := range articles {
		if rssArticleNewer(art, sel) {
			target = i
		}
	}
	return target
}

// FormatArticleDate formats an article's published timestamp for display in the middle list row.
// For recent articles (< 24h), it returns relative time (e.g. "just now", "15m ago", "2h ago").
// If published in the current year, it formats as "Jan 2" (e.g. "Nov 23").
// Otherwise, it formats as "Jan 2, 2006".
func FormatArticleDate(raw string, now time.Time) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	t = t.Local()
	nowLocal := now.Local()
	d := nowLocal.Sub(t)
	if d > -time.Minute && d < 24*time.Hour {
		if rel := core.RelativeDate(raw, now); rel != "" {
			return rel
		}
		return "just now"
	}
	return formatArticleDay(t, nowLocal)
}

// formatArticleDay names the day a published time fell on, with the year only
// when it is not now's: "Nov 23" this year, "Dec 31, 2025" any other.
func formatArticleDay(t, now time.Time) string {
	if t.Year() == now.Year() {
		return t.Format("Jan 2")
	}
	return t.Format("Jan 2, 2006")
}

// rssEmptyState renders the empty article timeline.
func (w *Window) rssEmptyState(c *ui.Context, t mui.Tokens) {
	zh := strings.HasPrefix(strings.ToLower(c.Locale()), "zh")
	title := "No Articles"
	sentence := "Articles from subscribed feeds will appear here."
	if zh {
		title = "暂无文章"
		sentence = "订阅源的文章将显示在此处。"
	}

	if w.app != nil {
		unreadForced := w.app.RSSUnreadForced()
		hasFeeds := len(w.app.RSSFeeds) > 0
		destinationArticles := w.app.RSSDestinationArticleCount()
		searchActive := strings.TrimSpace(w.app.Search) != ""
		unreadActive := w.app.UnreadOnly && !unreadForced
		switch {
		case destinationArticles > 0 && (searchActive || unreadActive):
			title, sentence = rssNoMatchCopy(zh, searchActive, unreadActive)
		case destinationArticles == 0 && unreadForced && hasFeeds:
			quietCopy := mui.ChannelEmptyCopy(c.Locale(), false)
			mui.EmptyPane(c, t, mui.EmptySpec{
				Key:  "rss-quiet-timeline",
				Copy: quietCopy,
				Art:  mui.EmptyArtQuietChannel,
				OnAction: func() {
					w.refreshActiveWorkspace()
				},
			})
			return
		case destinationArticles == 0 && !searchActive && !unreadActive && (!hasFeeds || (w.app.Selected != todayDestination && w.app.Selected != "starred")):
			unified := mui.CopyForEmptyIn(c.Locale(), mui.EmptyNoVideos)
			unified.Symbol = "newspaper"
			mui.EmptyPane(c, t, mui.EmptySpec{
				Key:  "rss-empty-timeline",
				Copy: unified,
				OnAction: func() {
					w.openAddRSSDialog()
				},
			})
			return
		case destinationArticles == 0 && w.app.Selected == todayDestination && hasFeeds:
			title = "No Articles in the Last 24 Hours"
			sentence = "New articles will appear here as your feeds publish them."
			if zh {
				title = "最近 24 小时没有文章"
				sentence = "订阅源更新后，新文章会出现在这里。"
			}
		case destinationArticles == 0 && w.app.Selected == "starred" && hasFeeds:
			title = "No Starred Articles"
			sentence = "Star an article and it will wait for you here."
			if zh {
				title = "没有标星文章"
				sentence = "把文章标星，它就会出现在这里。"
			}
		}
	}

	mui.EmptyPane(c, t, mui.EmptySpec{
		Key: "rss-empty-timeline",
		Copy: mui.EmptyStateCopy{
			Symbol:   "newspaper",
			Title:    title,
			Sentence: sentence,
		},
	})
}

// rssNoMatchCopy words the empty column when nothing matches: it names exactly
// the filters that are hiding the destination's articles.
func rssNoMatchCopy(zh, searchActive, unreadActive bool) (string, string) {
	switch {
	case searchActive && unreadActive:
		if zh {
			return "无匹配文章", "尝试清除搜索词或未读过滤。"
		}
		return "No Matching Articles", "Try clearing search terms or the unread filter."
	case unreadActive:
		if zh {
			return "无匹配文章", "尝试清除未读过滤。"
		}
		return "No Matching Articles", "Try clearing the unread filter."
	}
	if zh {
		return "无匹配文章", "尝试清除搜索词。"
	}
	return "No Matching Articles", "Try clearing the search term."
}

// rssTitleCandidates picks the articles whose titles are translated
// automatically: the newest unread articles first, then the newest read ones
// to fill the limit, so a long list never sends more than aiAutoTitleLimit
// titles to the provider.
func rssTitleCandidates(articles []core.RSSArticle, limit int) []aiTitleCandidate {
	out := make([]aiTitleCandidate, 0, min(len(articles), limit))
	for _, art := range articles {
		if !art.Read && strings.TrimSpace(art.Title) != "" {
			out = append(out, aiTitleCandidate{ID: art.ID, Title: art.Title})
			if len(out) >= limit {
				return out
			}
		}
	}
	for _, art := range articles {
		if art.Read && strings.TrimSpace(art.Title) != "" {
			out = append(out, aiTitleCandidate{ID: art.ID, Title: art.Title})
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}
