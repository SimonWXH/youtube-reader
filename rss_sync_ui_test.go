package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// seedRSSSyncLibrary gives one device the same two-article RSS library, so a
// cross-device test drives the reader window the user sees on each side
// instead of comparing two in-memory states.
func seedRSSSyncLibrary(t *testing.T, a *App, titles map[string]string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UnixMilli()
	feed := core.RSSFeed{ID: "feed-sync", FeedURL: "https://feeds.example.com/sync.xml", SiteURL: "https://feeds.example.com", Title: "Sync Feed", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatalf("save the feed: %v", err)
	}
	articles := make([]core.RSSArticle, 0, len(titles))
	i := 0
	for id, title := range titles {
		i++
		articles = append(articles, core.RSSArticle{
			ID: id, FeedID: feed.ID, Title: title,
			Link:        "https://feeds.example.com/sync/" + id,
			PublishedAt: time.Now().Add(-time.Duration(i) * time.Hour).Format(time.RFC3339),
			Snippet:     "A snippet long enough to fill both summary lines of the row.",
			UpdatedAt:   now,
		})
	}
	if err := a.Store.SaveRSSArticles(ctx, articles); err != nil {
		t.Fatalf("save the articles: %v", err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatalf("reload rss: %v", err)
	}
}

// dumpRSSSyncArtifact copies a file the test produced into the evidence
// directory named by YTREADER_EVIDENCE_DIR, so a reviewer can read the sync
// payload the two devices actually exchanged.
func dumpRSSSyncArtifact(t *testing.T, name string, data []byte) {
	t.Helper()
	dir := os.Getenv("YTREADER_EVIDENCE_DIR")
	if dir == "" {
		return
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Logf("evidence %s: %v", name, err)
	}
}

// TestRSSSyncReadReachesTheOtherDevicesReader drives the whole cross-device
// path through the product's own windows: the reader opens an article on the
// first device, the second device launches against the same sync file, and its
// article list, unread dot and unread count show the read the first device
// made. It also tries to take that read back with a newer unread record from
// the other side, which the monotonic rule forbids.
func TestRSSSyncReadReachesTheOtherDevicesReader(t *testing.T) {
	stubNetImages(t)
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	titles := map[string]string{
		"art-sync-one": "A Story One Device Read",
		"art-sync-two": "A Story No Device Read",
	}

	// Two data directories, one shared sync file: the deployment the README
	// describes for a macOS client and an Android client on one Syncthing folder.
	mac := newTestApp(t, t.TempDir())
	t.Cleanup(func() { mac.Close() })
	mac.DeviceID = "device-mac"
	mac.Settings.SyncPath = syncPath
	mac.Sync.DeviceID = mac.DeviceID
	seedRSSSyncLibrary(t, mac, titles)

	android := newTestApp(t, t.TempDir())
	t.Cleanup(func() { android.Close() })
	android.DeviceID = "device-android"
	android.Settings.SyncPath = syncPath
	android.Sync.DeviceID = android.DeviceID
	seedRSSSyncLibrary(t, android, titles)

	macWindow := &Window{app: mac, selectedIndex: new(int)}
	macWindow.selectWorkspace(WorkspaceRSS)
	macTester := ui.NewTester(macWindow.shell, 1280, 808)
	macTester.Frame()

	androidWindow := &Window{app: android, selectedIndex: new(int)}
	androidWindow.selectWorkspace(WorkspaceRSS)
	androidTester := ui.NewTester(androidWindow.shell, 1280, 808)
	androidTester.Frame()

	// Before the sync, both readers draw the article with its unread dot.
	if _, ok := androidTester.Find("Unread: " + titles["art-sync-one"]); !ok {
		t.Fatalf("the second device did not start with the article unread: %v", androidTester.Texts())
	}
	if android.RSSTotalUnread != 2 {
		t.Fatalf("the second device starts at %d unread, want 2", android.RSSTotalUnread)
	}
	saveRSSReadStateScreenshot(t, androidTester, "sync-01-android-before-read.png")

	// The reader on the first device opens the article, the act that marks it
	// read in the library and in the shared file.
	row, ok := macTester.Find(titles["art-sync-one"])
	if !ok {
		t.Fatalf("the first device's article row is missing: %v", macTester.Texts())
	}
	macTester.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	macTester.Frame()
	if art := mac.SelectedRSSArticle(); art == nil || !art.Read {
		t.Fatalf("opening the article on the first device left it unread: %+v", art)
	}
	if _, ok := macTester.Find("Unread: " + titles["art-sync-one"]); ok {
		t.Fatal("the first device still draws the unread dot after opening the article")
	}
	saveRSSReadStateScreenshot(t, macTester, "sync-02-mac-article-read.png")

	raw, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatalf("the first device did not write the shared sync file: %v", err)
	}
	dumpRSSSyncArtifact(t, "sync-03-sync-file-after-mac-read.json", raw)

	// What the file carries is the Android contract's shape: rss.readStates
	// keyed by article id, then by the device that made the read.
	var payload struct {
		RSS struct {
			DeviceID   string `json:"deviceId"`
			ReadStates map[string]map[string]struct {
				Read      bool  `json:"read"`
				UpdatedAt int64 `json:"updatedAt"`
			} `json:"readStates"`
		} `json:"rss"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("the sync file is not readable JSON: %v", err)
	}
	record, ok := payload.RSS.ReadStates["art-sync-one"]["device-mac"]
	if !ok || !record.Read || record.UpdatedAt == 0 {
		t.Fatalf("the sync file records %+v, want a read by device-mac", payload.RSS.ReadStates["art-sync-one"])
	}

	// The second device launches on that file: it loads the shared state and
	// reloads its library, which is the launch path the user experiences.
	loaded, err := core.LoadSyncWithConflicts(syncPath, android.DeviceID)
	if err != nil {
		t.Fatalf("the second device could not load the sync file: %v", err)
	}
	android.Sync = loaded
	if err := android.ReloadRSS(); err != nil {
		t.Fatalf("the second device reloaded rss: %v", err)
	}
	androidTester.Frame()
	if stored, err := android.Store.GetRSSArticle(context.Background(), "art-sync-one"); err != nil || stored == nil || !stored.Read {
		t.Fatalf("the second device's store did not absorb the read: %v %+v", err, stored)
	}
	if _, ok := androidTester.Find("Unread: " + titles["art-sync-one"]); ok {
		t.Fatalf("the second device still draws the synced article unread: %v", androidTester.Texts())
	}
	if _, ok := androidTester.Find("Unread: " + titles["art-sync-two"]); !ok {
		t.Fatalf("the second device lost the unread dot of the article nobody read: %v", androidTester.Texts())
	}
	if android.RSSTotalUnread != 1 {
		t.Fatalf("the second device counts %d unread after the sync, want 1", android.RSSTotalUnread)
	}
	saveRSSReadStateScreenshot(t, androidTester, "sync-04-android-after-synced-read.png")

	// Adversarial: the other device's newer unread record must not take the
	// read back, neither in the loaded state nor in the reader it draws.
	stale := core.NewRSSSyncState(android.DeviceID)
	stale.DeviceID = android.DeviceID
	stale.UpdatedAt = 1
	stale.ReadStates["art-sync-one"] = map[string]core.RSSReadRecord{
		android.DeviceID: {Read: false, UpdatedAt: time.Now().Add(24 * time.Hour).UnixMilli()},
	}
	conflict := core.SyncState{
		SchemaVersion: 1, DeviceID: android.DeviceID, UpdatedAt: 1,
		Groups: map[string]core.ChannelGroup{}, Channels: map[string]core.Channel{},
		ReadStates: map[string]map[string]core.ReadRecord{},
		Favorites:  map[string]core.FavoriteRecord{}, RSS: &stale,
	}
	data, err := json.Marshal(conflict)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(syncPath+".sync-conflict-android", data, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := core.LoadSyncWithConflicts(syncPath, android.DeviceID)
	if err != nil {
		t.Fatalf("the second device could not load after the conflicting write: %v", err)
	}
	if !again.IsRSSRead("art-sync-one") {
		t.Fatalf("a newer unread record took the read back: %+v", again.RSS.ReadStates)
	}
	android.Sync = again
	if err := android.ReloadRSS(); err != nil {
		t.Fatalf("the second device reloaded after the conflicting write: %v", err)
	}
	androidTester.Frame()
	if _, ok := androidTester.Find("Unread: " + titles["art-sync-one"]); ok {
		t.Fatal("the reader brought the article back as unread after the conflicting write")
	}
	if stored, err := android.Store.GetRSSArticle(context.Background(), "art-sync-one"); err != nil || stored == nil || !stored.Read {
		t.Fatalf("the conflicting write changed the second device's store: %v %+v", err, stored)
	}
	saveRSSReadStateScreenshot(t, androidTester, "sync-05-android-read-survives-conflict.png")

	// The second device saves for an unrelated reason - reading a video - and
	// must neither write the first device's read away nor lose its own copy.
	android.MarkRead(core.Video{ID: "video-filler", ChannelID: "channel-filler", Title: "A video read on the second device"})
	after, err := core.LoadSyncWithConflicts(syncPath, "device-mac")
	if err != nil {
		t.Fatalf("the first device could not reload the sync file: %v", err)
	}
	if !after.IsRSSRead("art-sync-one") {
		t.Fatalf("the second device's save erased the first device's read: %+v", after.RSS.ReadStates)
	}
	if !after.IsRead("video-filler") {
		t.Fatal("the second device's own video read did not reach the shared file")
	}
	raw, err = os.ReadFile(syncPath)
	if err != nil {
		t.Fatalf("read the sync file after the second save: %v", err)
	}
	dumpRSSSyncArtifact(t, "sync-06-sync-file-after-second-device-save.json", raw)
}

// TestRSSBulkReadReachesTheOtherDevicesReader drives the bulk read the shortcut
// runs - the action a reader uses to clear a feed - through the shared file: the
// second device launches and draws both articles read.
func TestRSSBulkReadReachesTheOtherDevicesReader(t *testing.T) {
	stubNetImages(t)
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	titles := map[string]string{
		"art-bulk-one": "A Story Cleared In Bulk One",
		"art-bulk-two": "A Story Cleared In Bulk Two",
	}

	mac := newTestApp(t, t.TempDir())
	t.Cleanup(func() { mac.Close() })
	mac.DeviceID = "device-mac-bulk"
	mac.Settings.SyncPath = syncPath
	mac.Sync.DeviceID = mac.DeviceID
	seedRSSSyncLibrary(t, mac, titles)

	android := newTestApp(t, t.TempDir())
	t.Cleanup(func() { android.Close() })
	android.DeviceID = "device-android-bulk"
	android.Settings.SyncPath = syncPath
	android.Sync.DeviceID = android.DeviceID
	seedRSSSyncLibrary(t, android, titles)

	macWindow := &Window{app: mac, selectedIndex: new(int)}
	macWindow.selectWorkspace(WorkspaceRSS)
	macTester := ui.NewTester(macWindow.shell, 1280, 808)
	macTester.Frame()
	if mac.RSSTotalUnread != 2 {
		t.Fatalf("the first device starts at %d unread, want 2", mac.RSSTotalUnread)
	}

	// Shift-Command-U on the All Unread destination marks both articles read.
	macTester.Key(ui.Cmd|ui.Shift, ui.KeyU)
	macTester.Frame()
	if mac.RSSTotalUnread != 0 {
		t.Fatalf("the bullet read left %d unread, want none", mac.RSSTotalUnread)
	}
	saveRSSReadStateScreenshot(t, macTester, "sync-10-mac-bulk-read.png")

	loaded, err := core.LoadSyncWithConflicts(syncPath, android.DeviceID)
	if err != nil {
		t.Fatalf("the second device could not load the sync file: %v", err)
	}
	for id := range titles {
		if !loaded.IsRSSRead(id) {
			t.Fatalf("the bulk read did not reach the shared file for %q: %+v", id, loaded.RSS.ReadStates)
		}
	}
	android.Sync = loaded
	if err := android.ReloadRSS(); err != nil {
		t.Fatalf("the second device reloaded rss: %v", err)
	}
	androidWindow := &Window{app: android, selectedIndex: new(int)}
	androidWindow.selectWorkspace(WorkspaceRSS)
	androidTester := ui.NewTester(androidWindow.shell, 1280, 808)
	androidTester.Frame()
	if android.RSSTotalUnread != 0 {
		t.Fatalf("the second device counts %d unread after the bulk read, want 0", android.RSSTotalUnread)
	}
	if _, ok := androidTester.Find("Unread: " + titles["art-bulk-one"]); ok {
		t.Fatal("the second device still draws a bullet-read article unread")
	}
	saveRSSReadStateScreenshot(t, androidTester, "sync-11-android-after-bulk-read.png")
}

// TestRSSSyncLegacyFileUpgradeAbsorbsReads starts the second device on a sync
// file an older build wrote - no rss object at all - and checks it launches as
// before, then absorbs the first device's read once that device upgrades the
// file with its read vector.
func TestRSSSyncLegacyFileUpgradeAbsorbsReads(t *testing.T) {
	stubNetImages(t)
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	titles := map[string]string{
		"art-legacy-one": "A Story From Before The Upgrade",
		"art-legacy-two": "Another Story From Before The Upgrade",
	}
	legacy := `{"schemaVersion":1,"deviceID":"device-old","updatedAt":1,"groups":{},"channels":{},"readStates":{},"favorites":{}}`
	if err := os.WriteFile(syncPath, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	android := newTestApp(t, t.TempDir())
	t.Cleanup(func() { android.Close() })
	android.DeviceID = "device-android-legacy"
	android.Settings.SyncPath = syncPath
	seedRSSSyncLibrary(t, android, titles)

	state, err := core.LoadSyncWithConflicts(syncPath, android.DeviceID)
	if err != nil {
		t.Fatalf("the upgraded device could not load a legacy sync file: %v", err)
	}
	android.Sync = state
	if err := android.ReloadRSS(); err != nil {
		t.Fatalf("the upgraded device reloaded rss: %v", err)
	}
	androidWindow := &Window{app: android, selectedIndex: new(int)}
	androidWindow.selectWorkspace(WorkspaceRSS)
	androidTester := ui.NewTester(androidWindow.shell, 1280, 808)
	androidTester.Frame()
	if android.RSSTotalUnread != 2 {
		t.Fatalf("the legacy file left %d unread, want both articles", android.RSSTotalUnread)
	}
	saveRSSReadStateScreenshot(t, androidTester, "sync-20-legacy-file-launch.png")

	mac := newTestApp(t, t.TempDir())
	t.Cleanup(func() { mac.Close() })
	mac.DeviceID = "device-mac-legacy"
	mac.Settings.SyncPath = syncPath
	mac.Sync.DeviceID = mac.DeviceID
	seedRSSSyncLibrary(t, mac, titles)
	macWindow := &Window{app: mac, selectedIndex: new(int)}
	macWindow.selectWorkspace(WorkspaceRSS)
	macTester := ui.NewTester(macWindow.shell, 1280, 808)
	macTester.Frame()
	row, ok := macTester.Find(titles["art-legacy-one"])
	if !ok {
		t.Fatalf("the upgrading device's article row is missing: %v", macTester.Texts())
	}
	macTester.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	macTester.Frame()

	// The upgraded file carries the read vector a legacy peer never wrote.
	raw, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatalf("the upgrading device did not write the sync file: %v", err)
	}
	dumpRSSSyncArtifact(t, "sync-21-sync-file-after-upgrade-read.json", raw)
	var payload struct {
		RSS *struct {
			ReadStates map[string]map[string]core.RSSReadRecord `json:"readStates"`
		} `json:"rss"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("the upgraded sync file is not readable JSON: %v", err)
	}
	if payload.RSS == nil {
		t.Fatalf("the upgraded sync file carries no rss object: %s", raw)
	}
	if rec := payload.RSS.ReadStates["art-legacy-one"]["device-mac-legacy"]; !rec.Read {
		t.Fatalf("the upgraded file records %+v for the read", payload.RSS.ReadStates["art-legacy-one"])
	}

	loaded, err := core.LoadSyncWithConflicts(syncPath, android.DeviceID)
	if err != nil {
		t.Fatalf("the upgraded device reloaded the sync file: %v", err)
	}
	android.Sync = loaded
	if err := android.ReloadRSS(); err != nil {
		t.Fatalf("the upgraded device reloaded rss: %v", err)
	}
	androidTester.Frame()
	if android.RSSTotalUnread != 1 {
		t.Fatalf("the upgraded device counts %d unread, want 1", android.RSSTotalUnread)
	}
	if _, ok := androidTester.Find("Unread: " + titles["art-legacy-one"]); ok {
		t.Fatal("the upgraded device still draws the synced article unread")
	}
	saveRSSReadStateScreenshot(t, androidTester, "sync-22-legacy-upgrade-absorbs-read.png")
}
