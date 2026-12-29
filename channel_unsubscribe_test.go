package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

func TestChannelContextMenuPresenceAndBilingualLabels(t *testing.T) {
	dir := t.TempDir()
	syncPath := filepath.Join(dir, "youtube-reader-sync.json")
	a := newTestApp(t, dir)
	defer a.Close()
	a.Settings.SyncPath = syncPath

	chGrouped := core.Channel{ID: "ch-grouped", Title: "Veritasium", AvatarURL: "https://example.com/v.jpg"}
	chUngrouped := core.Channel{ID: "ch-ungrouped", Title: "3Blue1Brown", AvatarURL: "https://example.com/3b.jpg"}
	g := core.ChannelGroup{ID: "group-tech", Name: "Tech", ChannelIDs: []string{chGrouped.ID}, UpdatedAt: 100}

	a.Sync.Groups = map[string]core.ChannelGroup{"group-tech": g}
	a.Groups = []core.ChannelGroup{g}
	a.Sync.Channels = map[string]core.Channel{
		chGrouped.ID:   chGrouped,
		chUngrouped.ID: chUngrouped,
	}
	a.Channels = []core.Channel{chGrouped, chUngrouped}
	_ = a.SetGroupCollapsed("group-tech", false)
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save sync: %v", err)
	}

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)

	// 1. English locale: both grouped and ungrouped rows have "Unsubscribe" as the first/only menu item
	tt.SetLocale("en")
	tt.Frame()

	// Grouped channel row
	if err := tt.RightClick("Veritasium"); err != nil {
		t.Fatalf("right click Veritasium in English: %v", err)
	}
	menu := tt.Menu()
	if len(menu) != 1 || menu[0] != "Unsubscribe" {
		t.Fatalf("English grouped channel menu = %v, want [Unsubscribe]", menu)
	}

	// Ungrouped channel row
	if err := tt.RightClick("3Blue1Brown"); err != nil {
		t.Fatalf("right click 3Blue1Brown in English: %v", err)
	}
	menu = tt.Menu()
	if len(menu) != 1 || menu[0] != "Unsubscribe" {
		t.Fatalf("English ungrouped channel menu = %v, want [Unsubscribe]", menu)
	}

	// 2. Chinese locale: both rows have "取消订阅" as the menu item
	tt.SetLocale("zh-Hans")
	tt.Frame()

	if err := tt.RightClick("Veritasium"); err != nil {
		t.Fatalf("right click Veritasium in Chinese: %v", err)
	}
	menu = tt.Menu()
	if len(menu) != 1 || menu[0] != "取消订阅" {
		t.Fatalf("Chinese grouped channel menu = %v, want [取消订阅]", menu)
	}

	if err := tt.RightClick("3Blue1Brown"); err != nil {
		t.Fatalf("right click 3Blue1Brown in Chinese: %v", err)
	}
	menu = tt.Menu()
	if len(menu) != 1 || menu[0] != "取消订阅" {
		t.Fatalf("Chinese ungrouped channel menu = %v, want [取消订阅]", menu)
	}
}

func TestChannelUnsubscribeDialogWordingAndOptions(t *testing.T) {
	origDialog := dialogMessage
	defer func() { dialogMessage = origDialog }()

	dir := t.TempDir()
	a := newTestApp(t, dir)
	defer a.Close()

	ch := core.Channel{ID: "ch-science", Title: "Kurzgesagt"}
	a.Sync.Channels = map[string]core.Channel{ch.ID: ch}
	a.Channels = []core.Channel{ch}

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)

	var lastOpts mygo.MessageOptions

	// English check
	tt.SetLocale("en")
	tt.Frame()
	dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		lastOpts = opts
		return mygo.MessageResult{Button: 0}, nil // cancel
	}

	if err := tt.RightClick("Kurzgesagt"); err != nil {
		t.Fatalf("right click Kurzgesagt: %v", err)
	}
	if err := tt.ChooseMenuItem("Unsubscribe"); err != nil {
		t.Fatalf("choose Unsubscribe: %v", err)
	}

	if lastOpts.Title != "Unsubscribe from Kurzgesagt?" {
		t.Fatalf("English title = %q, want 'Unsubscribe from Kurzgesagt?'", lastOpts.Title)
	}
	if lastOpts.Message != "Unsubscribe from Kurzgesagt?" {
		t.Fatalf("English message = %q, want 'Unsubscribe from Kurzgesagt?'", lastOpts.Message)
	}
	if lastOpts.Detail != "This channel and its un-favorited videos will be removed from your library." {
		t.Fatalf("English detail = %q", lastOpts.Detail)
	}
	if !slices.Equal(lastOpts.Buttons, []string{"Cancel", "Unsubscribe"}) {
		t.Fatalf("English buttons = %v, want [Cancel Unsubscribe]", lastOpts.Buttons)
	}
	if lastOpts.DefaultButton != 0 {
		t.Fatalf("DefaultButton = %d, want 0 (Cancel)", lastOpts.DefaultButton)
	}
	if lastOpts.CancelButton != 0 {
		t.Fatalf("CancelButton = %d, want 0 (Cancel)", lastOpts.CancelButton)
	}
	if !slices.Equal(lastOpts.DestructiveButtons, []int{1}) {
		t.Fatalf("DestructiveButtons = %v, want [1]", lastOpts.DestructiveButtons)
	}

	// Chinese check
	tt.SetLocale("zh-CN")
	tt.Frame()
	lastOpts = mygo.MessageOptions{}

	if err := tt.RightClick("Kurzgesagt"); err != nil {
		t.Fatalf("right click Kurzgesagt in Chinese: %v", err)
	}
	if err := tt.ChooseMenuItem("取消订阅"); err != nil {
		t.Fatalf("choose 取消订阅: %v", err)
	}

	if lastOpts.Title != "取消订阅 Kurzgesagt？" {
		t.Fatalf("Chinese title = %q, want '取消订阅 Kurzgesagt？'", lastOpts.Title)
	}
	if lastOpts.Message != "取消订阅 Kurzgesagt？" {
		t.Fatalf("Chinese message = %q, want '取消订阅 Kurzgesagt？'", lastOpts.Message)
	}
	if lastOpts.Detail != "该频道及其未收藏的视频将从本地列表中移除。" {
		t.Fatalf("Chinese detail = %q", lastOpts.Detail)
	}
	if !slices.Equal(lastOpts.Buttons, []string{"取消", "取消订阅"}) {
		t.Fatalf("Chinese buttons = %v, want [取消 取消订阅]", lastOpts.Buttons)
	}
	if lastOpts.DefaultButton != 0 {
		t.Fatalf("DefaultButton = %d, want 0 (取消)", lastOpts.DefaultButton)
	}
	if lastOpts.CancelButton != 0 {
		t.Fatalf("CancelButton = %d, want 0 (取消)", lastOpts.CancelButton)
	}
	if !slices.Equal(lastOpts.DestructiveButtons, []int{1}) {
		t.Fatalf("DestructiveButtons = %v, want [1]", lastOpts.DestructiveButtons)
	}
}

func TestChannelUnsubscribeCancelKeepsData(t *testing.T) {
	origDialog := dialogMessage
	defer func() { dialogMessage = origDialog }()

	dir := t.TempDir()
	a := newTestApp(t, dir)
	defer a.Close()

	ch := core.Channel{ID: "ch-1", Title: "Tech Channel"}
	v1 := core.Video{ID: "v-1", ChannelID: "ch-1", Title: "Video 1"}
	g := core.ChannelGroup{ID: "g-1", Name: "Tech Group", ChannelIDs: []string{"ch-1"}, UpdatedAt: 100}

	a.Sync.Channels = map[string]core.Channel{ch.ID: ch}
	a.Sync.Groups = map[string]core.ChannelGroup{g.ID: g}
	a.Settings.NotificationIDs = []string{"ch-1"}
	_ = a.SaveSync()
	_ = a.SaveSettings()

	ctx := context.Background()
	_ = a.Store.CommitRefresh(ctx, core.RefreshCommit{
		Channels: []core.Channel{ch},
		Videos:   []core.Video{v1},
		Revision: 1,
	})
	_ = a.reload()
	_ = a.SetGroupCollapsed("g-1", false)

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.SetLocale("en")
	tt.Frame()

	// Simulate user clicking Cancel (button 0)
	dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.MessageResult{Button: 0}, nil
	}

	if err := tt.RightClick("Tech Channel"); err != nil {
		t.Fatalf("right click: %v", err)
	}
	if err := tt.ChooseMenuItem("Unsubscribe"); err != nil {
		t.Fatalf("choose Unsubscribe: %v", err)
	}

	// Verify nothing was changed
	if _, ok := a.Sync.Channels["ch-1"]; !ok {
		t.Fatal("Sync.Channels was modified on Cancel")
	}
	if !slices.Contains(a.Sync.Groups["g-1"].ChannelIDs, "ch-1") {
		t.Fatal("group was modified on Cancel")
	}
	if !slices.Contains(a.Settings.NotificationIDs, "ch-1") {
		t.Fatal("notification preferences modified on Cancel")
	}
	channels, err := a.Store.Channels(ctx)
	if err != nil || len(channels) != 1 {
		t.Fatalf("Store channels modified on Cancel: %v, err=%v", channels, err)
	}
	videos, err := a.Store.Videos(ctx)
	if err != nil || len(videos) != 1 {
		t.Fatalf("Store videos modified on Cancel: %v, err=%v", videos, err)
	}
}

func TestChannelUnsubscribeCascadeAndPreservesFavorites(t *testing.T) {
	origDialog := dialogMessage
	defer func() { dialogMessage = origDialog }()

	dir := t.TempDir()
	syncPath := filepath.Join(dir, "youtube-reader-sync.json")
	a := newTestApp(t, dir)
	defer a.Close()
	a.Settings.SyncPath = syncPath

	ch1 := core.Channel{ID: "ch-1", Title: "Physics Channel"}
	ch2 := core.Channel{ID: "ch-2", Title: "Math Channel"}

	vNormal1 := core.Video{ID: "v-normal-1", ChannelID: "ch-1", Title: "Quantum Physics", PublishedAt: "2026-01-01T00:00:00Z"}
	vNormal2 := core.Video{ID: "v-normal-2", ChannelID: "ch-1", Title: "Relativity", PublishedAt: "2026-01-02T00:00:00Z"}
	vFav1 := core.Video{ID: "v-fav-1", ChannelID: "ch-1", Title: "Favorite Quantum Experiment", PublishedAt: "2026-01-03T00:00:00Z"}
	vOther := core.Video{ID: "v-other", ChannelID: "ch-2", Title: "Linear Algebra", PublishedAt: "2026-01-04T00:00:00Z"}

	g1 := core.ChannelGroup{ID: "g-science", Name: "Science", ChannelIDs: []string{"ch-1", "ch-2"}, UpdatedAt: 100}

	a.Sync.Channels = map[string]core.Channel{ch1.ID: ch1, ch2.ID: ch2}
	a.Sync.Groups = map[string]core.ChannelGroup{g1.ID: g1}
	a.Settings.NotificationIDs = []string{"ch-1", "ch-2"}

	// Favorite v-fav-1
	a.Sync.SetFavorite(vFav1, true, 2000)
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save initial sync: %v", err)
	}
	if err := a.SaveSettings(); err != nil {
		t.Fatalf("save initial settings: %v", err)
	}

	ctx := context.Background()
	if err := a.Store.CommitRefresh(ctx, core.RefreshCommit{
		Channels: []core.Channel{ch1, ch2},
		Videos:   []core.Video{vNormal1, vNormal2, vFav1, vOther},
		Revision: 1,
	}); err != nil {
		t.Fatalf("store commit: %v", err)
	}

	_ = a.reload()
	_ = a.SetGroupCollapsed("g-science", false)
	a.Selected = "channel:ch-1"
	a.ChannelFilter = "ch-1"
	a.SelectedVideoID = "v-normal-1"

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.SetLocale("en")
	tt.Frame()

	// Simulate user clicking Unsubscribe (button 1)
	dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.MessageResult{Button: 1}, nil
	}

	if err := tt.RightClick("Physics Channel"); err != nil {
		t.Fatalf("right click Physics Channel: %v", err)
	}
	if err := tt.ChooseMenuItem("Unsubscribe"); err != nil {
		t.Fatalf("choose Unsubscribe: %v", err)
	}
	// Let the 350ms collapseAndRun exit finish before asserting removal.
	tt.Advance(mui.MotionCollapseTotal)
	tt.Frame()

	// 1. Channel removed from Sync.Channels
	if _, ok := a.Sync.Channels["ch-1"]; ok {
		t.Fatal("ch-1 still exists in Sync.Channels")
	}
	if _, ok := a.Sync.Channels["ch-2"]; !ok {
		t.Fatal("ch-2 missing from Sync.Channels")
	}

	// 2. Channel removed from group ChannelIDs and UpdatedAt updated
	gAfter := a.Sync.Groups["g-science"]
	if slices.Contains(gAfter.ChannelIDs, "ch-1") {
		t.Fatalf("group still contains ch-1: %v", gAfter.ChannelIDs)
	}
	if !slices.Contains(gAfter.ChannelIDs, "ch-2") {
		t.Fatalf("group missing ch-2: %v", gAfter.ChannelIDs)
	}
	if gAfter.UpdatedAt <= 100 {
		t.Fatalf("group UpdatedAt not bumped: got %d, want > 100", gAfter.UpdatedAt)
	}

	// 3. Removed from notification IDs
	if slices.Contains(a.Settings.NotificationIDs, "ch-1") {
		t.Fatalf("NotificationIDs still has ch-1: %v", a.Settings.NotificationIDs)
	}
	if !slices.Contains(a.Settings.NotificationIDs, "ch-2") {
		t.Fatalf("NotificationIDs missing ch-2: %v", a.Settings.NotificationIDs)
	}

	// 4. Selection degraded to "all", ChannelFilter cleared, SelectedVideoID cleared
	if a.Selected != "all" {
		t.Fatalf("Selected = %q, want 'all'", a.Selected)
	}
	if a.ChannelFilter != "" {
		t.Fatalf("ChannelFilter = %q, want empty", a.ChannelFilter)
	}
	if a.SelectedVideoID != "" {
		t.Fatalf("SelectedVideoID = %q, want empty", a.SelectedVideoID)
	}

	// 5. In SQLite Store:
	// - Channel row removed
	storeChans, err := a.Store.Channels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range storeChans {
		if c.ID == "ch-1" {
			t.Fatal("Store.Channels still contains ch-1")
		}
	}

	// - Non-favorited videos deleted, favorited video preserved!
	storeVids, err := a.Store.Videos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var foundNormal1, foundNormal2, foundFav1, foundOther bool
	for _, v := range storeVids {
		switch v.ID {
		case "v-normal-1":
			foundNormal1 = true
		case "v-normal-2":
			foundNormal2 = true
		case "v-fav-1":
			foundFav1 = true
		case "v-other":
			foundOther = true
		}
	}
	if foundNormal1 {
		t.Fatal("v-normal-1 was not deleted from SQLite")
	}
	if foundNormal2 {
		t.Fatal("v-normal-2 was not deleted from SQLite")
	}
	if !foundFav1 {
		t.Fatal("RED LINE VIOLATION: favorited video v-fav-1 was deleted from SQLite!")
	}
	if !foundOther {
		t.Fatal("v-other of other channel was deleted from SQLite")
	}

	// 6. Memory a.Videos and VisibleVideos accessibility
	if !a.Sync.IsFavorite("v-fav-1") {
		t.Fatal("v-fav-1 missing from Sync.Favorites")
	}
	video, ok := a.VideoByID("v-fav-1")
	if !ok || video.ID != "v-fav-1" {
		t.Fatalf("VideoByID('v-fav-1') = %v, found=%v", video, ok)
	}

	// Visible in favorites
	a.Selected = "favorites"
	favVids := a.VisibleVideos()
	var favVisible bool
	for _, v := range favVids {
		if v.ID == "v-fav-1" {
			favVisible = true
		}
	}
	if !favVisible {
		t.Fatal("favorited video v-fav-1 not visible in favorites destination")
	}

	// Visible in All videos
	a.Selected = "all"
	allVids := a.VisibleVideos()
	var allVisible bool
	for _, v := range allVids {
		if v.ID == "v-fav-1" {
			allVisible = true
		}
	}
	if !allVisible {
		t.Fatal("favorited video v-fav-1 not visible in All destination")
	}

	// 7. Check persisted sync file on disk
	data, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatal(err)
	}
	var loadedSync core.SyncState
	if err := json.Unmarshal(data, &loadedSync); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadedSync.Channels["ch-1"]; ok {
		t.Fatal("persisted sync file still has ch-1")
	}
	if slices.Contains(loadedSync.Groups["g-science"].ChannelIDs, "ch-1") {
		t.Fatal("persisted sync file group still has ch-1")
	}
	if _, ok := loadedSync.Favorites["v-fav-1"]; !ok {
		t.Fatal("persisted sync file missing v-fav-1 favorite")
	}
}

func TestChannelUnsubscribePreservesSelectedVideoIfFavorited(t *testing.T) {
	origDialog := dialogMessage
	defer func() { dialogMessage = origDialog }()

	dir := t.TempDir()
	a := newTestApp(t, dir)
	defer a.Close()

	ch := core.Channel{ID: "ch-fav", Title: "Fav Channel"}
	vFav := core.Video{ID: "v-fav-selected", ChannelID: "ch-fav", Title: "Saved Forever"}

	a.Sync.Channels = map[string]core.Channel{ch.ID: ch}
	a.Sync.SetFavorite(vFav, true, 5000)
	_ = a.SaveSync()

	ctx := context.Background()
	_ = a.Store.CommitRefresh(ctx, core.RefreshCommit{
		Channels: []core.Channel{ch},
		Videos:   []core.Video{vFav},
		Revision: 1,
	})
	_ = a.reload()

	a.Selected = "channel:ch-fav"
	a.SelectedVideoID = "v-fav-selected"

	dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.MessageResult{Button: 1}, nil
	}

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.SetLocale("en")
	tt.Frame()

	if err := tt.RightClick("Fav Channel"); err != nil {
		t.Fatalf("right click: %v", err)
	}
	if err := tt.ChooseMenuItem("Unsubscribe"); err != nil {
		t.Fatalf("choose Unsubscribe: %v", err)
	}
	// Let the 350ms collapseAndRun exit finish before asserting removal.
	tt.Advance(mui.MotionCollapseTotal)
	tt.Frame()

	// Channel destination degraded to all, but the favorited video remains selected
	if a.Selected != "all" {
		t.Fatalf("Selected = %q, want 'all'", a.Selected)
	}
	if a.SelectedVideoID != "v-fav-selected" {
		t.Fatalf("SelectedVideoID = %q, want 'v-fav-selected'", a.SelectedVideoID)
	}
}

func TestChannelUnsubscribeAndResubscribeSymmetry(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, dir)
	defer a.Close()

	ch := core.Channel{ID: "ch-sym", Title: "Symmetry Channel"}
	vFav := core.Video{ID: "v-sym-fav", ChannelID: "ch-sym", Title: "Sym Fav Video"}
	vOld := core.Video{ID: "v-sym-old", ChannelID: "ch-sym", Title: "Sym Old Video"}

	// 1. Initial subscription
	if err := a.AddSubscription(ch, ""); err != nil {
		t.Fatalf("initial AddSubscription: %v", err)
	}
	a.Sync.SetFavorite(vFav, true, 3000)
	_ = a.SaveSync()

	ctx := context.Background()
	_ = a.Store.CommitRefresh(ctx, core.RefreshCommit{
		Channels: []core.Channel{ch},
		Videos:   []core.Video{vFav, vOld},
		Revision: 1,
	})
	_ = a.reload()

	// 2. Unsubscribe
	if err := a.UnsubscribeChannel(ch.ID); err != nil {
		t.Fatalf("UnsubscribeChannel: %v", err)
	}

	if _, ok := a.Sync.Channels[ch.ID]; ok {
		t.Fatal("channel still in Sync.Channels after unsubscribe")
	}

	// 3. Re-subscribe
	if err := a.AddSubscription(ch, ""); err != nil {
		t.Fatalf("re-subscribing failed: %v", err)
	}

	if _, ok := a.Sync.Channels[ch.ID]; !ok {
		t.Fatal("channel not restored in Sync.Channels after re-subscribing")
	}

	// Favorited video is still intact
	if !a.Sync.IsFavorite(vFav.ID) {
		t.Fatal("v-sym-fav lost favorite status after re-subscribe")
	}
	video, ok := a.VideoByID(vFav.ID)
	if !ok || video.ID != vFav.ID {
		t.Fatalf("v-sym-fav not found after re-subscribe: %v, ok=%v", video, ok)
	}
}

func TestChannelUnsubscribeEvidenceScreenshots(t *testing.T) {
	dir := os.Getenv("YTREADER_EVIDENCE_DIR")
	if dir == "" {
		t.Skip("YTREADER_EVIDENCE_DIR is unset")
	}

	origDialog := dialogMessage
	defer func() { dialogMessage = origDialog }()

	tempDir := t.TempDir()
	syncPath := filepath.Join(tempDir, "youtube-reader-sync.json")
	a := newTestApp(t, tempDir)
	defer a.Close()
	a.Settings.SyncPath = syncPath

	chGrouped := core.Channel{ID: "ch-grouped", Title: "Veritasium", AvatarURL: "https://example.com/v.jpg"}
	chUngrouped := core.Channel{ID: "ch-ungrouped", Title: "3Blue1Brown", AvatarURL: "https://example.com/3b.jpg"}
	g := core.ChannelGroup{ID: "group-tech", Name: "Tech", ChannelIDs: []string{chGrouped.ID}, UpdatedAt: 100}

	vNormal := core.Video{ID: "v-normal", ChannelID: chGrouped.ID, Title: "The Simplest Math Problem", PublishedAt: "2026-01-01T00:00:00Z"}
	vFav := core.Video{ID: "v-fav", ChannelID: chGrouped.ID, Title: "Why The Speed of Light Cannot Be Measured", PublishedAt: "2026-01-02T00:00:00Z"}
	vOther := core.Video{ID: "v-other", ChannelID: chUngrouped.ID, Title: "Essence of Linear Algebra", PublishedAt: "2026-01-03T00:00:00Z"}

	a.Sync.Groups = map[string]core.ChannelGroup{"group-tech": g}
	a.Groups = []core.ChannelGroup{g}
	a.Sync.Channels = map[string]core.Channel{
		chGrouped.ID:   chGrouped,
		chUngrouped.ID: chUngrouped,
	}
	a.Channels = []core.Channel{chGrouped, chUngrouped}
	a.Settings.NotificationIDs = []string{chGrouped.ID, chUngrouped.ID}

	// Favorite v-fav
	a.Sync.SetFavorite(vFav, true, 1000)
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save sync: %v", err)
	}
	if err := a.SaveSettings(); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	ctx := context.Background()
	if err := a.Store.CommitRefresh(ctx, core.RefreshCommit{
		Channels: []core.Channel{chGrouped, chUngrouped},
		Videos:   []core.Video{vNormal, vFav, vOther},
		Revision: 1,
	}); err != nil {
		t.Fatalf("store commit: %v", err)
	}
	_ = a.reload()
	_ = a.SetGroupCollapsed("group-tech", false)

	// Set selection to the channel that will be unsubscribed
	a.Selected = "channel:" + chGrouped.ID
	a.ChannelFilter = chGrouped.ID
	a.SelectedVideoID = vNormal.ID

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)

	// 1. Screenshot of right-click menu in English
	tt.SetLocale("en")
	tt.Frame()
	if err := tt.RightClick("Veritasium"); err != nil {
		t.Fatalf("right click Veritasium: %v", err)
	}
	menu := tt.Menu()
	if len(menu) != 1 || menu[0] != "Unsubscribe" {
		t.Fatalf("English menu = %v, want [Unsubscribe]", menu)
	}
	saveScreenshot(t, tt, filepath.Join(dir, "sidebar-channel-context-menu-en.png"))

	// 2. Screenshot of right-click menu in Chinese
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if err := tt.RightClick("Veritasium"); err != nil {
		t.Fatalf("right click Veritasium in Chinese: %v", err)
	}
	menuZh := tt.Menu()
	if len(menuZh) != 1 || menuZh[0] != "取消订阅" {
		t.Fatalf("Chinese menu = %v, want [取消订阅]", menuZh)
	}
	saveScreenshot(t, tt, filepath.Join(dir, "sidebar-channel-context-menu-zh.png"))

	// 3. User chooses Unsubscribe -> dialog appears -> user confirms
	dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.MessageResult{Button: 1}, nil // confirm Unsubscribe
	}
	if err := tt.ChooseMenuItem("取消订阅"); err != nil {
		t.Fatalf("choose 取消订阅: %v", err)
	}

	// Channel is now unsubscribed!
	// 4. Capture screenshot of the window after unsubscribe (All videos view)
	tt.Frame()
	saveScreenshot(t, tt, filepath.Join(dir, "sidebar-after-unsubscribe-all-preserved.png"))

	// 5. Switch to Favorites view and capture screenshot
	a.Selected = "favorites"
	tt.Frame()
	saveScreenshot(t, tt, filepath.Join(dir, "sidebar-after-unsubscribe-favorites-preserved.png"))

	// 6. Export persisted sync.json to evidence
	syncData, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatalf("read sync file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sync-state-after-unsubscribe.json"), syncData, 0o644); err != nil {
		t.Fatalf("write evidence sync: %v", err)
	}

	// 7. Export SQLite state to evidence
	storeChans, _ := a.Store.Channels(ctx)
	storeVids, _ := a.Store.Videos(ctx)
	var dbReport strings.Builder
	dbReport.WriteString(fmt.Sprintf("=== SQLite Channels (%d rows) ===\n", len(storeChans)))
	for _, c := range storeChans {
		dbReport.WriteString(fmt.Sprintf("- ID: %s | Title: %s\n", c.ID, c.Title))
	}
	dbReport.WriteString(fmt.Sprintf("\n=== SQLite Videos (%d rows) ===\n", len(storeVids)))
	for _, v := range storeVids {
		dbReport.WriteString(fmt.Sprintf("- ID: %s | Channel: %s | Title: %s | FavoritedAt: %d\n", v.ID, v.ChannelID, v.Title, v.FavoritedAt))
	}
	if err := os.WriteFile(filepath.Join(dir, "sqlite-videos-after-unsubscribe.txt"), []byte(dbReport.String()), 0o644); err != nil {
		t.Fatalf("write evidence db: %v", err)
	}

	// 8. Re-subscribe and capture screenshot
	if err := a.AddSubscription(chGrouped, "group-tech"); err != nil {
		t.Fatalf("re-subscribe: %v", err)
	}
	a.Selected = "channel:" + chGrouped.ID
	tt.Frame()
	saveScreenshot(t, tt, filepath.Join(dir, "sidebar-after-resubscribe.png"))
}

// TestChannelHoverShowsUnsubscribeAfter450ms checks that hovering a grouped or
// ungrouped channel row keeps the quick unsubscribe button hidden before
// 450 ms, resets on early leave, shows it after 450 ms, keeps it visible when
// moving onto the button itself, and invokes the unsubscribe confirmation
// dialog on click.
func TestChannelHoverShowsUnsubscribeAfter450ms(t *testing.T) {
	origDialog := dialogMessage
	defer func() { dialogMessage = origDialog }()

	for _, tc := range []struct {
		locale string
		prefix string
		group  bool
		title  string
		id     string
	}{
		{"en", "Unsubscribe ", true, "Veritasium", "ch-grouped"},
		{"en", "Unsubscribe ", false, "3Blue1Brown", "ch-ungrouped"},
		{"zh-Hans", "取消订阅 ", true, "Veritasium", "ch-grouped"},
		{"zh-Hans", "取消订阅 ", false, "3Blue1Brown", "ch-ungrouped"},
	} {
		t.Run(tc.locale+"/"+tc.id, func(t *testing.T) {
			dir := t.TempDir()
			a := newTestApp(t, dir)
			defer a.Close()
			a.Settings.SyncPath = filepath.Join(dir, "sync.json")

			chGrouped := core.Channel{ID: "ch-grouped", Title: "Veritasium"}
			chUngrouped := core.Channel{ID: "ch-ungrouped", Title: "3Blue1Brown"}
			g := core.ChannelGroup{ID: "group-tech", Name: "Tech", ChannelIDs: []string{chGrouped.ID}, UpdatedAt: 100}
			a.Sync.Groups = map[string]core.ChannelGroup{"group-tech": g}
			a.Groups = []core.ChannelGroup{g}
			a.Sync.Channels = map[string]core.Channel{
				chGrouped.ID:   chGrouped,
				chUngrouped.ID: chUngrouped,
			}
			a.Channels = []core.Channel{chGrouped, chUngrouped}
			_ = a.SetGroupCollapsed("group-tech", false)

			w := &Window{app: a, selectedIndex: new(int)}
			tt := ui.NewTester(w.view, 1280, 840)
			tt.SetLocale(tc.locale)
			tt.Frame()

			wantBtn := tc.prefix + tc.title
			if _, ok := tt.AccessByRole(ui.RoleButton, wantBtn); ok {
				t.Fatalf("unsubscribe button %q shown while idle", wantBtn)
			}

			row, ok := tt.AccessByRole(ui.RoleButton, tc.title)
			if !ok {
				t.Fatalf("channel row %q not found", tc.title)
			}

			// Hovering less than 450 ms must not show the button.
			tt.Move(row.Bounds.X+40, row.Bounds.Y+row.Bounds.H/2)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			if _, ok := tt.AccessByRole(ui.RoleButton, wantBtn); ok {
				t.Fatalf("unsubscribe button %q appeared after only 300ms", wantBtn)
			}

			// Leaving early resets the 450 ms timer.
			tt.Move(1, 1)
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
			tt.Move(row.Bounds.X+40, row.Bounds.Y+row.Bounds.H/2)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			if _, ok := tt.AccessByRole(ui.RoleButton, wantBtn); ok {
				t.Fatalf("unsubscribe button %q appeared before 450ms after re-hover", wantBtn)
			}

			// Completing 450 ms reveals the button.
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
			btn, ok := tt.AccessByRole(ui.RoleButton, wantBtn)
			if !ok {
				t.Fatalf("unsubscribe button %q did not appear after 500ms hover", wantBtn)
			}
			if btn.Bounds.X < row.Bounds.X || btn.Bounds.X+btn.Bounds.W > row.Bounds.X+row.Bounds.W {
				t.Fatalf("unsubscribe button %+v lies outside channel row %+v", btn.Bounds, row.Bounds)
			}

			// Moving onto the button keeps it visible.
			tt.Move(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			btn, ok = tt.AccessByRole(ui.RoleButton, wantBtn)
			if !ok {
				t.Fatalf("unsubscribe button %q disappeared when pointer moved onto it", wantBtn)
			}

			if shotDir := os.Getenv("MYGO_SETTINGS_SCREENSHOTS"); shotDir != "" && tc.group {
				if err := os.MkdirAll(shotDir, 0o755); err != nil {
					t.Fatal(err)
				}
				saveScreenshot(t, tt, filepath.Join(shotDir, "sidebar-hover-unsub-"+tc.locale+".png"))
			}

			// Clicking the button opens the unsubscribe confirmation dialog and
			// confirming removes the channel without selecting it.
			var gotOpts mygo.MessageOptions
			dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
				gotOpts = opts
				return mygo.MessageResult{Button: 1}, nil
			}
			tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
			tt.Frame()
			tt.Advance(mui.MotionCollapseTotal)
			tt.Frame()
			if !strings.Contains(gotOpts.Title, tc.title) {
				t.Fatalf("dialog title = %q, want channel %q", gotOpts.Title, tc.title)
			}
			if a.Selected == "channel:"+tc.id {
				t.Fatalf("clicking unsubscribe selected channel %q", tc.id)
			}
			for _, remaining := range a.Channels {
				if remaining.ID == tc.id {
					t.Fatalf("channel %q still subscribed after confirm", tc.id)
				}
			}
		})
	}
}

func saveScreenshot(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	tt.Frame()
	var buf bytes.Buffer
	if err := png.Encode(&buf, tt.Image()); err != nil {
		t.Fatalf("png encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write screenshot %s: %v", path, err)
	}
	t.Logf("saved screenshot %s (%d bytes)", path, buf.Len())
}
