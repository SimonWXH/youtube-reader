package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// sidebarFooterApp is a window with a handful of ungrouped channels, so the
// rail sits beside real sidebar rows.
func sidebarFooterApp(t *testing.T, channels int) (*App, *Window) {
	t.Helper()
	a := newTestApp(t, t.TempDir())
	t.Cleanup(a.Close)
	a.Channels = make([]core.Channel, 0, channels)
	for i := 0; i < channels; i++ {
		channel := core.Channel{ID: fmt.Sprintf("ch-%02d", i), Title: fmt.Sprintf("Channel %02d", i)}
		a.Channels = append(a.Channels, channel)
		a.Sync.Channels[channel.ID] = channel
	}
	a.Settings.SidebarWidth = defaultSidebarWidth
	a.Settings.APIKey = "test"
	return a, &Window{app: a, selectedIndex: new(int)}
}

// Test intent (YOR-86, 竖排导航栏): the quick add control lives at the bottom
// of the full-height rail with the refresh and Settings controls, and the old
// sidebar footer bar is gone, so the channel list keeps the full column.
func TestRailBottomHoldsQuickAddAndSettings(t *testing.T) {
	for _, size := range []struct{ w, h int }{{minMainWindowWidth, minMainWindowHeight}, {1280, 808}} {
		_, w := sidebarFooterApp(t, 40)
		tt := ui.NewTester(w.shell, size.w, size.h)
		tt.Frame()

		add, ok := tt.Access("Quick Add")
		if !ok {
			t.Fatalf("%dx%d: Quick Add is not in the frame", size.w, size.h)
		}
		if add.Bounds.W != railButton || add.Bounds.H != railButton {
			t.Fatalf("%dx%d: Quick Add = %vx%v; want %vx%v", size.w, size.h, add.Bounds.W, add.Bounds.H, railButton, railButton)
		}
		if add.Bounds.X < 0 || add.Bounds.X+add.Bounds.W > railWidth {
			t.Fatalf("%dx%d: Quick Add at x %v is outside the %v pt rail", size.w, size.h, add.Bounds.X, railWidth)
		}
		if add.Bounds.Y+add.Bounds.H > float32(size.h) {
			t.Fatalf("%dx%d: Quick Add bottom %v passes the window bottom", size.w, size.h, add.Bounds.Y+add.Bounds.H)
		}
		settings, ok := tt.Access("Settings")
		if !ok {
			t.Fatalf("%dx%d: Settings is not in the frame", size.w, size.h)
		}
		if settings.Bounds.Y <= add.Bounds.Y {
			t.Fatalf("%dx%d: Settings at y %v should sit below Quick Add at y %v", size.w, size.h, settings.Bounds.Y, add.Bounds.Y)
		}
		refresh, ok := tt.Access("Refresh")
		if !ok {
			t.Fatalf("%dx%d: Refresh is not in the frame", size.w, size.h)
		}
		if refresh.Bounds.Y >= add.Bounds.Y {
			t.Fatalf("%dx%d: Refresh at y %v should sit above Quick Add at y %v", size.w, size.h, refresh.Bounds.Y, add.Bounds.Y)
		}
		if _, ok := tt.AccessByRole(ui.RoleGroup, "Library actions"); ok {
			t.Fatalf("%dx%d: the old sidebar footer bar is still drawn", size.w, size.h)
		}
	}
}

func TestQuickAddMenuOffersTwoCommands(t *testing.T) {
	for _, locale := range []string{"en", "zh-Hans"} {
		_, w := sidebarFooterApp(t, 2)
		tt := ui.NewTester(w.shell, 1280, 808)
		tt.SetLocale(locale)
		tt.Frame()
		label := "Quick Add"
		if localeIsChinese(locale) {
			label = "快速添加"
		}
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: click Quick Add: %v", locale, err)
		}
		menu := tt.Menu()
		want := []string{sidebarMenuCopy(locale).newGroup, sidebarMenuCopy(locale).addSubscription}
		if len(menu) != 2 || menu[0] != want[0] || menu[1] != want[1] {
			t.Fatalf("%s: quick add menu = %q; want %q", locale, menu, want)
		}
		if !w.sidebarMenuOpen {
			t.Fatalf("%s: the quick add button does not report its menu open", locale)
		}
	}
}

func TestQuickAddAddSubscriptionOpensTheDialog(t *testing.T) {
	_, w := sidebarFooterApp(t, 2)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if err := tt.Click("Quick Add"); err != nil {
		t.Fatalf("click Quick Add: %v", err)
	}
	if err := tt.ChooseMenuItem(sidebarMenuCopy("en").addSubscription); err != nil {
		t.Fatalf("choose Add Subscription…: %v", err)
	}
	tt.Frame()
	if w.sidebarMenuOpen {
		t.Fatal("the quick add button stayed pressed after its menu closed")
	}
	if !w.addDialog.open {
		t.Fatal("choosing Add Subscription… did not open the dialog")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Add subscription"); !ok {
		t.Fatal("the dialog panel is not in the frame")
	}
	if w.addDialog.groupID != "" {
		t.Fatalf("the dialog started on group %q; want ungrouped with All videos selected", w.addDialog.groupID)
	}
}

func TestQuickAddNewGroupStartsTheInlineRename(t *testing.T) {
	a, w := sidebarFooterApp(t, 2)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	before := len(a.Sync.Groups)
	if err := tt.Click("Quick Add"); err != nil {
		t.Fatalf("click Quick Add: %v", err)
	}
	if err := tt.ChooseMenuItem("New Group"); err != nil {
		t.Fatalf("choose New Group: %v", err)
	}
	tt.Frame()
	if len(a.Sync.Groups) != before+1 {
		t.Fatalf("groups = %d; want the one the menu just added", len(a.Sync.Groups)-before)
	}
	if w.renamingGroupID == "" || w.renamingGroupNew != w.renamingGroupID {
		t.Fatalf("rename state = %q new=%q; want the new group in the inline rename",
			w.renamingGroupID, w.renamingGroupNew)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "Rename New Group"); !ok {
		t.Fatal("the inline rename field is not in the frame")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(a.Sync.Groups) != before {
		t.Fatalf("Escape on the new group left %d groups; want the %d it started with",
			len(a.Sync.Groups), before)
	}
	if w.renamingGroupID != "" {
		t.Fatal("Escape did not leave the inline rename")
	}
}

func TestQuickAddNewGroupKeepsTheChosenName(t *testing.T) {
	a, w := sidebarFooterApp(t, 2)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	if err := tt.Click("Quick Add"); err != nil {
		t.Fatalf("click Quick Add: %v", err)
	}
	if err := tt.ChooseMenuItem("New Group"); err != nil {
		t.Fatalf("choose New Group: %v", err)
	}
	tt.Frame()
	w.renamingGroupName = "Studio"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if w.renamingGroupID != "" {
		t.Fatal("Enter did not commit the inline rename")
	}
	found := false
	for _, group := range a.Sync.Groups {
		if group.Name == "Studio" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the new group is not named Studio: %+v", a.Groups)
	}
}

// Test intent (YOR-86, 竖排导航栏): the rail quick add follows the active
// workspace: RSS shows its feed and OPML commands, and Read Later opens the
// Add link panel instead of a menu.
func TestQuickAddFollowsTheActiveWorkspace(t *testing.T) {
	a, w := sidebarFooterApp(t, 1)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectWorkspace(WorkspaceRSS)
	tt.Frame()
	if err := tt.Click("Quick Add"); err != nil {
		t.Fatalf("click Quick Add in RSS: %v", err)
	}
	menu := tt.Menu()
	words := rssSidebarMenuCopy("en")
	want := []string{words.newGroup, words.addSubscription, "-", words.importOPML, words.exportOPML}
	if len(menu) != len(want) {
		t.Fatalf("RSS quick add menu = %q; want %q", menu, want)
	}
	for i := range want {
		if menu[i] != want[i] {
			t.Fatalf("RSS quick add menu = %q; want %q", menu, want)
		}
	}
	tt.CloseMenu()
	tt.Frame()

	w.selectWorkspace(WorkspaceReadLater)
	tt.Frame()
	if err := tt.Click("Quick Add"); err != nil {
		t.Fatalf("click Quick Add in Read Later: %v", err)
	}
	tt.Frame()
	if !w.addLinkDialog.open {
		t.Fatal("Quick Add in Read Later did not open the Add link panel")
	}
	_ = a
}

func TestSidebarStatusFooterBilingualAndWorkspaces(t *testing.T) {
	a, w := sidebarFooterApp(t, 2)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("en")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Sidebar status"); !ok {
		t.Fatal("missing en Sidebar status group")
	}
	if !tt.HasText("Local library ready") || !tt.HasText("2 channels") {
		t.Fatalf("missing en footer status text: %v", tt.Texts())
	}

	tt.SetLocale("zh-Hans")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleGroup, "侧栏状态"); !ok {
		t.Fatal("missing zh 侧栏状态 group")
	}
	if !tt.HasText("本地库就绪") || !tt.HasText("2 个频道") {
		t.Fatalf("missing zh footer status text: %v", tt.Texts())
	}

	w.selectWorkspace(WorkspaceRSS)
	a.RSSFeeds = []core.RSSFeed{{ID: "f-1", Title: "Feed 1"}}
	tt.Frame()
	if !tt.HasText("1 个订阅源") {
		t.Fatalf("missing RSS feed count in footer: %v", tt.Texts())
	}

	w.selectWorkspace(WorkspaceReadLater)
	rlTester := ui.NewTester(func(c *ui.Context) {
		tokens := mui.NewTokens(c.Theme(), false)
		w.sidebarStatusFooter(c, tokens)
	}, 260, 120)
	rlTester.SetLocale("zh-Hans")
	rlTester.Frame()
	if !rlTester.HasText("离线阅读") {
		t.Fatalf("missing Read Later subtitle in footer: %v", rlTester.Texts())
	}
}

func TestSidebarStatusFooterNilAppSafe(t *testing.T) {
	w := &Window{}
	tt := ui.NewTester(func(c *ui.Context) {
		tokens := mui.NewTokens(c.Theme(), false)
		w.sidebarStatusFooter(c, tokens)
	}, 260, 120)
	tt.Frame()
}

// Test intent (YOR-190): sidebar status card counts use English singular for
// 1 ("1 channel" / "1 feed") and plural otherwise (0, 2), while Chinese keeps
// "%d 个频道" / "%d 个订阅源".
func TestSidebarStatusFooterCountPluralization(t *testing.T) {
	cases := []struct {
		name   string
		ws     string
		locale string
		count  int
		want   string
	}{
		{name: "videos en 0", ws: WorkspaceVideos, locale: "en", count: 0, want: "0 channels"},
		{name: "videos en 1", ws: WorkspaceVideos, locale: "en", count: 1, want: "1 channel"},
		{name: "videos en 2", ws: WorkspaceVideos, locale: "en", count: 2, want: "2 channels"},
		{name: "videos zh 0", ws: WorkspaceVideos, locale: "zh-Hans", count: 0, want: "0 个频道"},
		{name: "videos zh 1", ws: WorkspaceVideos, locale: "zh-Hans", count: 1, want: "1 个频道"},
		{name: "videos zh 2", ws: WorkspaceVideos, locale: "zh-Hans", count: 2, want: "2 个频道"},
		{name: "rss en 0", ws: WorkspaceRSS, locale: "en", count: 0, want: "0 feeds"},
		{name: "rss en 1", ws: WorkspaceRSS, locale: "en", count: 1, want: "1 feed"},
		{name: "rss en 2", ws: WorkspaceRSS, locale: "en", count: 2, want: "2 feeds"},
		{name: "rss zh 0", ws: WorkspaceRSS, locale: "zh-Hans", count: 0, want: "0 个订阅源"},
		{name: "rss zh 1", ws: WorkspaceRSS, locale: "zh-Hans", count: 1, want: "1 个订阅源"},
		{name: "rss zh 2", ws: WorkspaceRSS, locale: "zh-Hans", count: 2, want: "2 个订阅源"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, w := sidebarFooterApp(t, tc.count)
			if tc.ws == WorkspaceRSS {
				a.RSSFeeds = make([]core.RSSFeed, 0, tc.count)
				for i := 0; i < tc.count; i++ {
					a.RSSFeeds = append(a.RSSFeeds, core.RSSFeed{
						ID:    fmt.Sprintf("feed-%02d", i),
						Title: fmt.Sprintf("Feed %02d", i),
					})
				}
			}
			w.selectWorkspace(tc.ws)
			tt := ui.NewTester(w.shell, 1280, 808)
			tt.SetLocale(tc.locale)
			tt.Frame()
			if !slices.Contains(tt.Texts(), tc.want) {
				t.Fatalf("ws=%s locale=%s count=%d: missing exact text %q in %v", tc.ws, tc.locale, tc.count, tc.want, tt.Texts())
			}
		})
	}
}
