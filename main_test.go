package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// TestMain keeps the suite's full-text fetches inline: a fetch a test starts,
// by opening an article or by the retry, has settled by the time the call that
// started it returns, so it never races the frame the test asserts on. Queue
// tests put the goroutine runner back to watch the pool work.
func TestMain(m *testing.M) {
	rssFullTextStart = func(job func()) { job() }
	rssFullTextDeliver = func(deliver func()) { deliver() }
	os.Exit(m.Run())
}

func TestRegisterNotificationClickRoutesChannelID(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir)
	defer a.Close()
	a.Channels = []core.Channel{{ID: "ch-1"}}
	a.Videos = []core.Video{{ID: "v-1", ChannelID: "ch-1"}}
	a.Selected = "all"
	a.ChannelFilter = "ch-other"
	a.Search = "old"
	a.UnreadOnly = true
	a.SelectedVideoID = "v-1"

	w := &Window{app: a, selectedIndex: new(int)}
	registerNotificationClick(w)
	notificationClickHandler(w)(core.ChannelNotificationID("ch-1"))
	if a.Selected != "channel:ch-1" || a.ChannelFilter != "" || a.Search != "" || a.UnreadOnly || a.SelectedVideoID != "" {
		t.Fatalf("id route: %+v", a)
	}
	if got := a.VisibleVideos(); len(got) != 1 || got[0].ID != "v-1" {
		t.Fatalf("routed videos = %+v", got)
	}
}

func TestNotificationClickHandlerRoutesWarmAndColdChannelIDs(t *testing.T) {
	for _, name := range []string{"warm", "cold"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a := newTestApp(t, dir)
			defer a.Close()
			a.Channels = []core.Channel{{ID: "ch-2"}}
			a.Videos = []core.Video{{ID: "v-2", ChannelID: "ch-2"}}
			a.Selected = "all"
			a.ChannelFilter = "ch-other"
			w := &Window{app: a, selectedIndex: new(int)}
			off := registerNotificationClick(w)
			defer off()
			notificationClickHandler(w)(core.ChannelNotificationID("ch-2"))
			if a.Selected != "channel:ch-2" || a.ChannelFilter != "" {
				t.Fatalf("route = %q, %q", a.Selected, a.ChannelFilter)
			}
			if got := a.VisibleVideos(); len(got) != 1 || got[0].ID != "v-2" {
				t.Fatalf("routed videos = %+v", got)
			}
		})
	}
}

func TestNotificationClickHandlerDoesNotRouteWithoutAChannelID(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir)
	defer a.Close()
	a.Channels = []core.Channel{{ID: "ch-1"}}
	a.Selected = "all"
	w := &Window{app: a, selectedIndex: new(int)}
	// A click that carries no channel, or an ID from something else, must
	// leave the reader where it is.
	for _, id := range []string{"", "unrelated-id", core.ChannelNotificationID("")} {
		notificationClickHandler(w)(id)
		if a.Selected != "all" {
			t.Fatalf("click %q routed to %q", id, a.Selected)
		}
	}
}

// chromeWindow is the frame zone A owns: the 40 pt unified top bar, the 48 pt
// rail, and the grid behind them.
func chromeWindow(t *testing.T) *Window {
	t.Helper()
	channels := []core.Channel{
		{ID: "ch-1", Title: "X調查"},
		{ID: "ch-2", Title: "Trafotin"},
		{ID: "ch-3", Title: "GothamChess"},
	}
	synced := map[string]core.Channel{}
	for _, ch := range channels {
		synced[ch.ID] = ch
	}
	return &Window{app: &App{
		Dir:      t.TempDir(),
		Selected: "all",
		Settings: core.Settings{
			APIKey:         "test-key",
			ExpandedGroups: map[string]bool{},
			LastRefresh:    time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339),
		},
		Sync:     core.SyncState{Favorites: map[string]core.FavoriteRecord{}, ReadStates: map[string]map[string]core.ReadRecord{}, Channels: synced},
		Channels: channels,
		Groups:   []core.ChannelGroup{{ID: "group-1", Name: "Blender 3D", ChannelIDs: []string{"ch-2"}}},
		Videos: []core.Video{
			{ID: "v1", ChannelID: "ch-1", ChannelTitle: "X調查", Title: "First video", PublishedAt: "2026-11-21T10:00:00Z"},
			{ID: "v2", ChannelID: "ch-2", ChannelTitle: "Trafotin", Title: "Second video", PublishedAt: "2026-11-21T09:00:00Z"},
			{ID: "v3", ChannelID: "ch-3", ChannelTitle: "GothamChess", Title: "Third video", PublishedAt: "2026-11-21T08:00:00Z"},
		},
	}, selectedIndex: new(int)}
}

func chromeControl(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Name == name {
			return info
		}
	}
	t.Fatalf("no control named %q in %q", name, tt.Texts())
	return ui.AccessInfo{}
}

// TestToolbarChrome checks the 40 pt full-width unified top bar (folio
// wordmark, sidebar toggle, and overflow menu), the 48 pt rail positioned
// cleanly beneath it with no embedded app icon, and the Videos page without a
// filter strip: the content pane starts at the top bar's lower edge, and the
// search field sits in the pinned sidebar header between Library and All
// videos.
func TestToolbarChrome(t *testing.T) {
	for _, size := range [][2]int{{1280, 808}, {960, 640}} {
		width := float32(size[0])
		w := chromeWindow(t)
		tt := ui.NewTester(w.shell, size[0], size[1])
		tt.Frame()

		bar := chromeControl(t, tt, "Toolbar").Bounds
		if bar.X != 0 || bar.Y != 0 || bar.W != width || bar.H != 40 {
			t.Fatalf("%dx%d: toolbar at %v, want full-width x=0 y=0 w=%v h=40", size[0], size[1], bar, width)
		}
		brand, ok := tt.Find("folio")
		if !ok {
			t.Fatalf("%dx%d: top bar folio wordmark missing: %q", size[0], size[1], tt.Texts())
		}
		if brand.Y+brand.H/2 < 18 || brand.Y+brand.H/2 > 22 {
			t.Fatalf("%dx%d: folio wordmark centred at y=%v, want ~20 in the 40 pt top bar", size[0], size[1], brand.Y+brand.H/2)
		}
		for _, name := range []string{"Hide Sidebar", "More"} {
			box := chromeControl(t, tt, name).Bounds
			if box.W != 28 || box.H != 28 {
				t.Fatalf("%dx%d: %s is %vx%v, want 28x28", size[0], size[1], name, box.W, box.H)
			}
			if box.Y+box.H/2 != 20 {
				t.Fatalf("%dx%d: %s centred at y=%v, want 20 in the 40 pt top bar", size[0], size[1], name, box.Y+box.H/2)
			}
		}
		if role := chromeControl(t, tt, "More").Role; role != ui.RoleMenuButton {
			t.Fatalf("%dx%d: More role = %v, want a menu button", size[0], size[1], role)
		}
		rail := chromeControl(t, tt, "Navigation").Bounds
		if rail.X != 0 || rail.Y != 40 || rail.W != 48 || rail.H != float32(size[1])-40 {
			t.Fatalf("%dx%d: rail at %v, want x=0 y=40 w=48 h=%v", size[0], size[1], rail, float32(size[1])-40)
		}
		if _, ok := tt.AccessByRole(ui.RoleImage, "folio"); ok {
			t.Fatalf("%dx%d: old app icon image is still drawn inside the rail", size[0], size[1])
		}

		// No 44 pt filter strip: the grid's first row starts right under the
		// top bar, where the strip used to push it down.
		if _, ok := tt.AccessByRole(ui.RoleGroup, "Video filters"); ok {
			t.Fatalf("%dx%d: the removed video filter strip still draws", size[0], size[1])
		}
		settings := w.app.settingsSnapshot()
		metrics := gridCardMetrics(w.contentWidth-2*mui.Space(4)-gridScrollbarReserve, mui.Space(2), settings.MaxGridColumns)
		wantTitleY := toolbarHeight + mui.Space(4) + metrics.Width*gridThumbAspect + mui.Space(2)
		first, ok := tt.Find("First video")
		if !ok {
			t.Fatalf("%dx%d: first video title missing: %q", size[0], size[1], tt.Texts())
		}
		if abs(first.Y-wantTitleY) > 8 {
			t.Fatalf("%dx%d: first title at y=%v, want %v with the grid starting under the top bar", size[0], size[1], first.Y, wantTitleY)
		}
		for _, gone := range []string{"All channels", "Video filters"} {
			if tt.HasText(gone) {
				t.Fatalf("%dx%d: removed filter control %q is still on screen: %q", size[0], size[1], gone, tt.Texts())
			}
		}
		if _, ok := tt.AccessByRole(ui.RoleCheckBox, "Unwatched"); ok {
			t.Fatalf("%dx%d: the removed Unwatched filter check box is still on screen", size[0], size[1])
		}

		library, ok := tt.Find("Library")
		if !ok {
			t.Fatalf("%dx%d: sidebar Library heading missing: %q", size[0], size[1], tt.Texts())
		}
		if tt.HasText("Search videos") {
			t.Fatalf("%dx%d: removed sidebar search field is still on screen: %q", size[0], size[1], tt.Texts())
		}
		allVideos := chromeControl(t, tt, "All Videos").Bounds
		if allVideos.Y < library.Y+library.H {
			t.Fatalf("%dx%d: All Videos %v is not below Library %v", size[0], size[1], allVideos, library)
		}
	}
}

// TestRailSearchExpandsSidebarAndFocusesSearch checks the rail's search
// shortcut on Videos brings a folded sidebar back, mounts and focuses the
// in-place grid search field instead of opening the command palette, and
// filters the grid to the prototype's empty state.
func TestRailSearchExpandsSidebarAndFocusesSearch(t *testing.T) {
	w := chromeWindow(t)
	w.sidebarHidden = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if tt.HasText("Search videos") {
		t.Fatalf("folded sidebar still drew its search field: %q", tt.Texts())
	}
	if err := tt.Click("Search"); err != nil {
		t.Fatalf("click rail search: %v", err)
	}
	tt.Advance(mui.MotionSidebarToggle + 20*time.Millisecond)
	tt.Frame()
	if w.sidebarHidden {
		t.Fatal("rail search did not expand the folded sidebar")
	}
	if w.cmdPalette().open {
		t.Fatal("rail search on Videos opened the command palette instead of in-place search")
	}
	if w.focusSearch {
		t.Fatal("focusSearch was not consumed by the Videos sidebar")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "Search videos")
	if !ok || !field.Focused {
		t.Fatalf("video search field = %+v (ok=%v), want a focused text field", field, ok)
	}
	tt.Type("zzz")
	tt.Frame()
	if tt.HasText("First video") || tt.HasText("Second video") || tt.HasText("Third video") {
		t.Fatalf("the video grid did not filter in place: %q", tt.Texts())
	}
	if !tt.HasText("No matching videos") || !tt.HasText("Try changing the filter or clearing your search.") {
		t.Fatalf("filtered grid lost the prototype's empty copy: %q", tt.Texts())
	}
}

// TestToolbarSidebarToggleFoldsSidebar checks the leading control really
// hides the sidebar pane, and that the grid reflows rather than leaving a
// gap for it.
func TestToolbarSidebarToggleFoldsSidebar(t *testing.T) {
	w := chromeWindow(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if !tt.HasText("Blender 3D") {
		t.Fatalf("sidebar missing before hiding: %q", tt.Texts())
	}
	gridBefore := w.contentWidth
	if err := tt.Click("Hide Sidebar"); err != nil {
		t.Fatal(err)
	}
	if !w.sidebarHidden {
		t.Fatal("hiding the sidebar did not record the state")
	}
	tt.Advance(mui.MotionSidebarToggle)
	tt.Frame()
	if tt.HasText("Blender 3D") || tt.HasText("Library") {
		t.Fatalf("sidebar still drawn: %q", tt.Texts())
	}
	if w.contentWidth <= gridBefore {
		t.Fatalf("grid did not take the sidebar's width: %v -> %v", gridBefore, w.contentWidth)
	}
	if !tt.HasText("Show Sidebar") {
		t.Fatalf("toolbar does not offer the sidebar back: %q", tt.Texts())
	}
	if err := tt.Click("Show Sidebar"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(mui.MotionSidebarToggle)
	tt.Frame()
	if w.sidebarHidden || !tt.HasText("Blender 3D") {
		t.Fatalf("sidebar did not come back: hidden=%v", w.sidebarHidden)
	}
}

// TestOverflowMenuMirrorsToolbarCommands checks the overflow menu's items and
// that Escape closes the menu. Refresh status belongs to the menu bar item, so
// the menu carries commands only.
func TestOverflowMenuMirrorsToolbarCommands(t *testing.T) {
	w := chromeWindow(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	a := w.app
	a.Settings.LastRefresh = time.Now().Add(-5 * time.Minute).Format(time.RFC3339)
	a.Settings.RecentFailures = []core.RefreshFailure{{At: time.Now().Format(time.RFC3339), Message: "boom"}}
	tt.Frame()
	if err := tt.Click("More"); err != nil {
		t.Fatalf("open overflow menu: %v", err)
	}
	items := tt.Menu()
	for _, want := range []string{"Refresh", "Settings…", "Add Subscription…", "Import OPML…", "Export Favorites…", "Restore Favorites…"} {
		if !slices.Contains(items, want) {
			t.Fatalf("overflow menu %q has no %q", items, want)
		}
	}
	for _, unwanted := range []string{"Refresh issue", "Last refresh 5 min ago", "Not refreshed yet"} {
		if slices.Contains(items, unwanted) {
			t.Fatalf("overflow menu still carries status copy %q: %q", unwanted, items)
		}
	}
	tt.Key(0, ui.KeyEscape)
	if items := tt.Menu(); items != nil {
		t.Fatalf("Escape left the overflow menu open: %q", items)
	}
}

// TestMenuKeepsTheStandardBar checks the app menu repeats the native standard
// menus and their shortcuts, with the app's own commands on top: File closes
// the window on Command-W and carries the document commands the overflow menu
// offers, while View and the App menu mirror the toolbar.
func TestMenuKeepsTheStandardBar(t *testing.T) {
	w := chromeWindow(t)
	w.installMenu()
	items := mygo.App.Menu().Items()

	app := items[0]
	for _, role := range []mygo.MenuRole{mygo.RoleAbout, mygo.RoleServices, mygo.RoleHide, mygo.RoleQuit} {
		if menuItemWithRole(app.Submenu, role) == nil {
			t.Fatalf("App menu has no %s item", role)
		}
	}
	if settings := menuItemWithLabel(app.Submenu, "Settings…"); settings == nil || settings.Accelerator != "Cmd+," {
		t.Fatalf("App menu's Settings… is %+v", settings)
	}

	file := menuItemWithLabel(items, "File")
	if file == nil {
		t.Fatalf("no File menu in %v", menuLabels(items))
	}
	closeItem := menuItemWithRole(file.Submenu, mygo.RoleClose)
	if closeItem == nil || closeItem.Accelerator != "CmdOrCtrl+W" {
		t.Fatalf("File menu's Close Window is %+v", closeItem)
	}
	for _, label := range []string{"Import OPML…", "Export Favorites…", "Restore Favorites…"} {
		if menuItemWithLabel(file.Submenu, label) == nil {
			t.Fatalf("File menu has no %q: %v", label, menuLabels(file.Submenu))
		}
	}

	if menuItemWithRole(items, mygo.RoleEditMenu) == nil {
		t.Fatal("no Edit menu")
	}

	view := menuItemWithLabel(items, "View")
	if view == nil {
		t.Fatalf("no View menu in %v", menuLabels(items))
	}
	if refresh := menuItemWithLabel(view.Submenu, "Refresh"); refresh == nil || refresh.Accelerator != "Cmd+R" {
		t.Fatalf("View menu's Refresh is %+v", refresh)
	}
	if sidebar := menuItemWithLabel(view.Submenu, "Hide Sidebar"); sidebar == nil || sidebar.Accelerator != "Ctrl+Cmd+S" {
		t.Fatalf("View menu's sidebar command is %+v", sidebar)
	}
	if menuItemWithRole(view.Submenu, mygo.RoleToggleFullScreen) == nil {
		t.Fatal("View menu has no full screen command")
	}

	if menuItemWithRole(items, mygo.RoleWindowMenu) == nil {
		t.Fatal("no Window menu")
	}
	help := menuItemWithRole(items, mygo.RoleHelp)
	if help == nil {
		t.Fatal("no Help menu")
	}
	if help.Submenu == nil || help.Type != mygo.MenuItemSubmenu {
		t.Fatalf("Help is not a submenu: %+v", help)
	}

	bound := map[string]string{}
	var walk func([]*mygo.MenuItem)
	walk = func(menuItems []*mygo.MenuItem) {
		for _, item := range menuItems {
			if item.Accelerator != "" {
				if label, ok := bound[item.Accelerator]; ok {
					t.Fatalf("%q is bound to both %q and %q", item.Accelerator, label, item.Label)
				}
				bound[item.Accelerator] = item.Label
			}
			walk(item.Submenu)
		}
	}
	walk(items)
}

func menuItemWithLabel(items []*mygo.MenuItem, label string) *mygo.MenuItem {
	for _, item := range items {
		if item.Label == label {
			return item
		}
	}
	return nil
}

func menuItemWithRole(items []*mygo.MenuItem, role mygo.MenuRole) *mygo.MenuItem {
	for _, item := range items {
		if item.Role == role {
			return item
		}
	}
	return nil
}

func menuLabels(items []*mygo.MenuItem) []string {
	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = item.Label
	}
	return labels
}

// TestToolbarRefreshDimsWhileBusy checks the unavailable state the board
// asks for: the control and the menu command are dimmed, not hidden.
func TestToolbarRefreshDimsWhileBusy(t *testing.T) {
	w := chromeWindow(t)
	w.app.Busy = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	refresh := chromeControl(t, tt, "Refreshing")
	if !refresh.Disabled {
		t.Fatal("rail refresh control is not dimmed while a refresh runs")
	}
	if refresh.Bounds.W != 34 || refresh.Bounds.H != 34 {
		t.Fatalf("rail refresh control is %vx%v, want 34x34", refresh.Bounds.W, refresh.Bounds.H)
	}
	for _, info := range tt.AccessAll() {
		if info.Name == "Refresh" {
			t.Fatal("refresh control still offers its idle label while busy")
		}
	}
	// A disabled control cannot be clicked; if the click lands anywhere, the
	// refresh still must not start.
	_ = tt.Click("Refreshing")
	if !w.app.Busy {
		t.Fatal("pressing the busy refresh control started another refresh")
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	err := tt.ChooseMenuItem("Refresh")
	if err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("the menu's Refresh is choosable while busy: %v", err)
	}
}

// TestRefreshControlsDimWhenRefreshCannotRun checks both conditions
// core.RefreshYoutube refuses reach every refresh surface: the toolbar control,
// the overflow item and the View menu command.
func TestRefreshControlsDimWhenRefreshCannotRun(t *testing.T) {
	cases := []struct {
		name  string
		block func(*App)
	}{
		{"missing key", func(a *App) { a.Settings.APIKey = "" }},
		{"quota pause", func(a *App) {
			a.Settings.QuotaPausedUntil = time.Now().Add(24 * time.Hour).Format(time.RFC3339)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := chromeWindow(t)
			w.menuRefresh = &mygo.MenuItem{Label: "Refresh"}
			tc.block(w.app)
			w.syncRefreshMenu()
			if w.menuRefresh.IsEnabled() {
				t.Fatal("the View menu's Refresh is enabled while a refresh cannot run")
			}
			tt := ui.NewTester(w.shell, 1280, 808)
			tt.Frame()
			control := chromeControl(t, tt, "Refresh")
			if !control.Disabled {
				t.Fatalf("refresh control is not dimmed: %+v", control)
			}
			if err := tt.Click("More"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("Refresh"); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Fatalf("the overflow Refresh is choosable while a refresh cannot run: %v", err)
			}
		})
	}
}

// TestSettingsChangeReenablesRefreshImmediately checks the View menu follows a
// settings write at once instead of waiting for the next refresh or clock tick.
func TestSettingsChangeReenablesRefreshImmediately(t *testing.T) {
	w := chromeWindow(t)
	w.menuRefresh = &mygo.MenuItem{Label: "Refresh"}
	w.app.Settings.APIKey = ""
	w.syncRefreshMenu()
	if w.menuRefresh.IsEnabled() {
		t.Fatal("Refresh is enabled without an API key")
	}
	w.app.Settings.APIKey = "local-key"
	w.settingsChanged()
	if !w.menuRefresh.IsEnabled() {
		t.Fatal("Refresh stayed disabled after the key was saved")
	}
}

// TestToolbarKeyboardOrder checks the keyboard model: Tab enters the unified
// top bar first (arrows move between its controls), then walks the rail from
// search down to Settings, and continues into the content.
func TestToolbarKeyboardOrder(t *testing.T) {
	w := chromeWindow(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.UseScreenReader()
	tt.Frame()

	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Hide Sidebar") {
		t.Fatalf("Tab 1 reached %q, want Hide Sidebar", focusedName(tt))
	}
	tt.Key(0, ui.KeyRight)
	if !tt.Focused("Search or command") {
		t.Fatalf("Right reached %q, want Search or command", focusedName(tt))
	}
	order := []string{"Search", "Videos", "RSS", "Read Later", "WeRead", "Refresh", "Settings", "All Videos"}
	for i, want := range order {
		tt.Key(0, ui.KeyTab)
		if !tt.Focused(want) {
			t.Fatalf("Tab %d reached %q, want %q", i+2, focusedName(tt), want)
		}
	}
}

func focusedName(tt *ui.Tester) string {
	for _, info := range tt.AccessAll() {
		if info.Focused {
			return info.Name
		}
	}
	return ""
}

// TestToolbarSidebarHiddenKeepsTheDetailPane checks the hidden sidebar leaves
// no gap and keeps the detail pane's width: the grid takes the sidebar's room,
// the divider meets the drawer, and a drag while folded saves what it shows.
func TestToolbarSidebarHiddenKeepsTheDetailPane(t *testing.T) {
	const width float32 = 1280
	w := chromeWindow(t)
	w.app.SelectedVideoID = "v1"
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	drawerShown := chromeControl(t, tt, "Video details").Bounds

	w.sidebarHidden = true
	tt.Frame()
	drawerHidden := chromeControl(t, tt, "Video details").Bounds

	if drawerHidden.W != drawerShown.W {
		t.Fatalf("detail pane width changed: %v -> %v", drawerShown.W, drawerHidden.W)
	}
	if drawerHidden.X+drawerHidden.W != width-detailRightMargin {
		t.Fatalf("detail pane ends at %v, want the window's right margin %v", drawerHidden.X+drawerHidden.W, width-detailRightMargin)
	}
	divider, ok := tt.AccessByRole(ui.RoleSplitter, "")
	if !ok {
		t.Fatal("no divider between the grid and the detail pane")
	}
	if divider.Bounds.X+divider.Bounds.W != drawerHidden.X {
		t.Fatalf("gap between the divider at %v and the detail pane at %v", divider.Bounds, drawerHidden)
	}

	target := drawerShown.W + 60
	x, y := divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+200
	tt.Press(x, y)
	tt.Move(x-60, y)
	tt.Release(x-60, y)
	tt.Frame()
	dragged := chromeControl(t, tt, "Video details").Bounds
	if dragged.W != target {
		t.Fatalf("dragged detail pane is %v wide, want %v", dragged.W, target)
	}
	if got := w.app.settingsSnapshot().DetailsWidth; got != target {
		t.Fatalf("dragged detail pane saved %v, want %v", got, target)
	}
}

// TestHiddenSidebarDetailDragKeepsSidebarWidth checks a detail-pane drag while
// the sidebar is folded saves only the detail width, not the fitted width of a
// sidebar the user did not touch.
func TestHiddenSidebarDetailDragKeepsSidebarWidth(t *testing.T) {
	const (
		storedSidebar float32 = 300
		width         float32 = 960
		drag          float32 = 60
	)
	w := chromeWindow(t)
	w.app.Settings.SidebarWidth = storedSidebar
	w.app.SelectedVideoID = "v1"
	w.sidebarHidden = true
	tt := ui.NewTester(w.shell, 960, 808)
	tt.Frame()

	if got := w.app.settingsSnapshot().SidebarWidth; got != storedSidebar {
		t.Fatalf("opening the frame saved sidebar width %v, want %v", got, storedSidebar)
	}
	drawer := chromeControl(t, tt, "Video details").Bounds
	if drawer.W != defaultDetailsWidth {
		t.Fatalf("hidden-sidebar drawer is %v wide, want the stored %v", drawer.W, defaultDetailsWidth)
	}
	if want := width - railWidth; w.contentWidth != want {
		t.Fatalf("grid pane is %v wide, want the full %v pane beside the rail and floating detail pane", w.contentWidth, want)
	}
	divider, ok := tt.AccessByRole(ui.RoleSplitter, "")
	if !ok {
		t.Fatal("no divider between the grid and the detail pane")
	}
	x, y := divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+200
	tt.Press(x, y)
	tt.Move(x-drag, y)
	tt.Release(x-drag, y)
	tt.Frame()

	want := drawer.W + drag
	dragged := chromeControl(t, tt, "Video details").Bounds
	if dragged.W != want {
		t.Fatalf("dragged detail pane is %v wide, want %v", dragged.W, want)
	}
	if got := w.app.settingsSnapshot().DetailsWidth; got != dragged.W {
		t.Fatalf("detail drag saved %v, want the displayed %v", got, dragged.W)
	}
	if got := w.app.settingsSnapshot().SidebarWidth; got != storedSidebar {
		t.Fatalf("detail drag saved sidebar width %v, want the stored %v", got, storedSidebar)
	}
	tt.Frame()
	if again := chromeControl(t, tt, "Video details").Bounds; again.W != dragged.W {
		t.Fatalf("the saved detail width snapped back from %v to %v", dragged.W, again.W)
	}
	w.setSidebarHidden(false)
	tt.Frame()
	if got := w.app.settingsSnapshot().SidebarWidth; got != storedSidebar {
		t.Fatalf("showing the sidebar again used %v, want the stored %v", got, storedSidebar)
	}
}
