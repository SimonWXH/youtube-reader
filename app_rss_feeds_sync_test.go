package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/simon/youtube-reader/core"
)

// sharedRSSFeed is one record of the shared sync file's rss.feeds list, the
// shape docs/android/parity.md freezes for a peer client: the stable feed id,
// the title the reader shows, the feed URL, and the record's own stamp with its
// tombstone.
type sharedRSSFeed struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	FeedURL   string `json:"feedUrl"`
	UpdatedAt int64  `json:"updatedAt"`
	Deleted   bool   `json:"deleted"`
	DeletedAt int64  `json:"deletedAt"`
}

// readSharedRSSFeeds reads the rss.feeds records the shared sync file carries,
// and the device the payload is attributed to. Each record keeps its raw JSON
// too, so a test can check both the values and the exact fields published.
func readSharedRSSFeeds(t *testing.T, path string) (string, map[string]sharedRSSFeed, map[string]map[string]json.RawMessage) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the shared sync file: %v", err)
	}
	var payload struct {
		RSS struct {
			DeviceID string                     `json:"deviceId"`
			Feeds    map[string]json.RawMessage `json:"feeds"`
		} `json:"rss"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("the shared sync file is not readable JSON: %v", err)
	}
	feeds := make(map[string]sharedRSSFeed, len(payload.RSS.Feeds))
	fields := make(map[string]map[string]json.RawMessage, len(payload.RSS.Feeds))
	for id, raw := range payload.RSS.Feeds {
		var rec sharedRSSFeed
		if err := json.Unmarshal(raw, &rec); err != nil {
			t.Fatalf("rss.feeds[%q] is not a subscription record: %v", id, err)
		}
		var record map[string]json.RawMessage
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatalf("rss.feeds[%q] is not a JSON object: %v", id, err)
		}
		feeds[id] = rec
		fields[id] = record
	}
	return payload.RSS.DeviceID, feeds, fields
}

// newSyncTestApp is a test app whose sync file the test names, so two devices
// can share it the way a Syncthing folder does.
func newSyncTestApp(t *testing.T, deviceID, syncPath string) *App {
	t.Helper()
	a := newTestApp(t, t.TempDir())
	t.Cleanup(func() { a.Close() })
	a.DeviceID = deviceID
	a.Settings.SyncPath = syncPath
	a.Sync.DeviceID = deviceID
	return a
}

// TestSyncFilePublishesTheRSSSubscriptionList covers the empty-file case: a
// device that subscribes publishes each feed's stable id, title and feed URL,
// and nothing of its own fetching, so a peer client can fetch the feed itself.
func TestSyncFilePublishesTheRSSSubscriptionList(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)

	now := time.Now().UnixMilli()
	subscribed := []core.RSSFeed{
		{ID: core.FeedID("https://feeds.example.com/tech.xml"), FeedURL: "https://feeds.example.com/tech.xml", Title: "Tech Notes", UpdatedAt: now - 2000},
		{ID: core.FeedID("https://feeds.example.com/mine.xml"), FeedURL: "https://feeds.example.com/mine.xml", Title: "Fetched Name", CustomTitle: "My Feed", UpdatedAt: now - 1000},
	}
	for _, feed := range subscribed {
		if err := a.SubscribeRSSFeed(feed, ""); err != nil {
			t.Fatalf("subscribe %q: %v", feed.ID, err)
		}
	}

	deviceID, feeds, fields := readSharedRSSFeeds(t, syncPath)
	if deviceID != a.DeviceID {
		t.Fatalf("rss.deviceId = %q, want the device that wrote the list %q", deviceID, a.DeviceID)
	}
	if len(feeds) != len(subscribed) {
		t.Fatalf("rss.feeds carries %d subscriptions, want %d: %+v", len(feeds), len(subscribed), feeds)
	}
	for _, feed := range subscribed {
		rec, ok := feeds[feed.ID]
		if !ok {
			t.Fatalf("the published list is missing %q: %+v", feed.ID, feeds)
		}
		if rec.ID != feed.ID || rec.FeedURL != feed.FeedURL {
			t.Fatalf("published record %+v, want feed %q at %q", rec, feed.ID, feed.FeedURL)
		}
		if rec.Title != feed.DisplayName() {
			t.Fatalf("published title %q, want the title the reader shows %q", rec.Title, feed.DisplayName())
		}
		stored, err := a.Store.GetRSSFeed(context.Background(), feed.ID)
		if err != nil || stored == nil {
			t.Fatalf("read the stored feed %q: %v", feed.ID, err)
		}
		if rec.Deleted || rec.UpdatedAt != stored.UpdatedAt {
			t.Fatalf("published record %+v, want the stored live subscription stamped %d", rec, stored.UpdatedAt)
		}
		// Only what a peer needs to fetch the feed itself: the HTTP validators,
		// fetch stamps and error state of this device stay on this device.
		want := map[string]bool{"id": true, "title": true, "feedUrl": true, "updatedAt": true}
		for key := range fields[feed.ID] {
			if !want[key] {
				t.Fatalf("published record %q carries %q: %v", feed.ID, key, fields[feed.ID])
			}
		}
	}

	// A save that changes nothing leaves the published list alone.
	before, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save: %v", err)
	}
	_, after, _ := readSharedRSSFeeds(t, syncPath)
	if len(after) != len(feeds) {
		t.Fatalf("a second save changed the published list: %+v", after)
	}
	for id, rec := range feeds {
		if after[id] != rec {
			t.Fatalf("a second save rewrote %q: %+v, want %+v (file was %s)", id, after[id], rec, before)
		}
	}
}

// TestSyncSaveUnionsAPeersRSSSubscriptionList covers the union rule: the file
// is shared, so a save takes in what the peer published and writes both lists
// back. A device never replaces the peer's subscriptions with its own.
func TestSyncSaveUnionsAPeersRSSSubscriptionList(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)

	now := time.Now().UnixMilli()
	mine := core.RSSFeed{ID: core.FeedID("https://feeds.example.com/mine.xml"), FeedURL: "https://feeds.example.com/mine.xml", Title: "Mine", UpdatedAt: now - 1000}
	if err := a.SubscribeRSSFeed(mine, ""); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	// The peer (an Android client on the same folder) published a feed of its
	// own between this device's saves.
	shared, err := core.LoadSyncWithConflicts(syncPath, "device-android")
	if err != nil {
		t.Fatalf("load the shared file: %v", err)
	}
	shared.DeviceID = "device-android"
	shared.UpdatedAt = 1 // an old payload: the save must union, not rely on the file being newer
	theirs := core.RSSFeed{ID: core.FeedID("https://feeds.example.com/theirs.xml"), FeedURL: "https://feeds.example.com/theirs.xml", Title: "Theirs", UpdatedAt: now - 500}
	shared.RSS.Feeds[theirs.ID] = theirs
	if err := core.SaveSyncAtomic(syncPath, shared); err != nil {
		t.Fatalf("write the peer's list: %v", err)
	}

	if err := a.SaveSync(); err != nil {
		t.Fatalf("save: %v", err)
	}
	_, feeds, _ := readSharedRSSFeeds(t, syncPath)
	for _, want := range []core.RSSFeed{mine, theirs} {
		rec, ok := feeds[want.ID]
		if !ok {
			t.Fatalf("the save dropped %q: %+v", want.ID, feeds)
		}
		if rec.Title != want.Title || rec.FeedURL != want.FeedURL {
			t.Fatalf("record %+v, want %+v", rec, want)
		}
	}
	if len(feeds) != 2 {
		t.Fatalf("the union carries %d feeds, want 2: %+v", len(feeds), feeds)
	}

	// Every later save keeps the peer's feed, not just the one that read it.
	if err := a.SaveSync(); err != nil {
		t.Fatalf("second save: %v", err)
	}
	if _, again, _ := readSharedRSSFeeds(t, syncPath); len(again) != 2 {
		t.Fatalf("a later save dropped the peer's feed: %+v", again)
	}

	// The peer's feed never became a local subscription: syncing a list is not
	// the mac client subscribing to someone else's feeds.
	if a.HasRSSFeed(theirs.ID) {
		t.Fatalf("the peer's feed joined this device's own subscriptions")
	}
}

// TestSyncSaveKeepsALocalUnsubscribeOverAStalePeerCopy covers the rule that
// makes unsubscribing expressible: the file carries a tombstone with the moment
// of the unsubscribe, and a stale copy of the file - the state another device
// still holds, or a cloud folder puts back - cannot revive the feed on any
// later save.
func TestSyncSaveKeepsALocalUnsubscribeOverAStalePeerCopy(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)

	feed := core.RSSFeed{ID: core.FeedID("https://feeds.example.com/gone.xml"), FeedURL: "https://feeds.example.com/gone.xml", Title: "Going Away"}
	if err := a.SubscribeRSSFeed(feed, ""); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	stale, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatalf("read the shared file: %v", err)
	}

	// The user unsubscribes. The tombstone reaches the shared file at once.
	if err := a.DeleteRSSFeed(feed.ID); err != nil {
		t.Fatalf("unsubscribe: %v", err)
	}
	_, feeds, _ := readSharedRSSFeeds(t, syncPath)
	rec, ok := feeds[feed.ID]
	if !ok || !rec.Deleted || rec.DeletedAt == 0 {
		t.Fatalf("the shared file records %+v (present %v), want the unsubscribe", rec, ok)
	}
	stored, err := a.Store.GetRSSFeed(context.Background(), feed.ID)
	if err != nil || stored == nil {
		t.Fatalf("read the store's tombstone: %v", err)
	}
	if rec.DeletedAt != stored.DeletedAt {
		t.Fatalf("published tombstone stamp %d, want the store's %d", rec.DeletedAt, stored.DeletedAt)
	}

	// A cloud folder puts the copy written before the unsubscribe back, and the
	// device saves over it - three times, because the stale copy can arrive
	// between any two saves.
	for round := 1; round <= 3; round++ {
		if err := os.WriteFile(syncPath, stale, 0o600); err != nil {
			t.Fatalf("restore the stale copy: %v", err)
		}
		if err := a.SaveSync(); err != nil {
			t.Fatalf("save over the stale copy: %v", err)
		}
		_, after, _ := readSharedRSSFeeds(t, syncPath)
		kept, ok := after[feed.ID]
		if !ok || !kept.Deleted || kept.DeletedAt != rec.DeletedAt {
			t.Fatalf("save %d over the stale copy revived the feed: %+v", round, kept)
		}
	}

	// A still-subscribed peer's own save is not a membership change either: it
	// republishes the feed's stored stamp, which the tombstone already beats.
	peer := core.NewRSSSyncState("device-android")
	peer.DeviceID = "device-android"
	peer.Feeds[feed.ID] = core.RSSFeed{ID: feed.ID, FeedURL: feed.FeedURL, Title: feed.Title, UpdatedAt: stored.UpdatedAt - 1000}
	a.Sync.MergeRSSFeeds(&peer)
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save after the peer republished: %v", err)
	}
	if _, after, _ := readSharedRSSFeeds(t, syncPath); !after[feed.ID].Deleted {
		t.Fatalf("a peer's unchanged copy revived the feed: %+v", after[feed.ID])
	}

	// Subscribing again is a newer record, and the feed comes back - an
	// unsubscribe is expressible without being a one-way door.
	if err := a.SubscribeRSSFeed(feed, ""); err != nil {
		t.Fatalf("subscribe again: %v", err)
	}
	_, revived, _ := readSharedRSSFeeds(t, syncPath)
	if revived[feed.ID].Deleted {
		t.Fatalf("subscribing again left the tombstone in place: %+v", revived[feed.ID])
	}
}

// TestSyncRSSFeedIDsSurviveSavesAndRelaunches covers the id rule: the published
// key is the feed's stable id, so a second save and a later launch of the same
// install publish the same ids instead of growing new ones.
func TestSyncRSSFeedIDsSurviveSavesAndRelaunches(t *testing.T) {
	dir := launchHome(t)
	writeLaunchSettings(t, dir, core.Settings{LastSelectedDestination: "all"})
	syncPath := filepath.Join(dir, "youtube-reader-sync.json")

	ctx := context.Background()
	store, err := core.OpenStore(ctx, filepath.Join(dir, "videos.sqlite"))
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	now := time.Now().UnixMilli()
	want := make(map[string]string, 2)
	for _, feed := range []core.RSSFeed{
		{ID: core.FeedID("https://feeds.example.com/one.xml"), FeedURL: "https://feeds.example.com/one.xml", Title: "One", UpdatedAt: now - 2000},
		{ID: core.FeedID("https://feeds.example.com/two.xml"), FeedURL: "https://feeds.example.com/two.xml", Title: "Two", UpdatedAt: now - 1000},
	} {
		if err := store.SaveRSSFeed(ctx, feed); err != nil {
			t.Fatalf("save %q: %v", feed.ID, err)
		}
		want[feed.ID] = feed.Title
	}
	store.Close()

	// The launch publishes the list the install already holds.
	a, err := LoadApp()
	if err != nil {
		t.Fatalf("LoadApp: %v", err)
	}
	_, published, _ := readSharedRSSFeeds(t, syncPath)
	if len(published) != len(want) {
		t.Fatalf("the launch published %+v, want %v", published, want)
	}
	for id, title := range want {
		if rec, ok := published[id]; !ok || rec.Title != title {
			t.Fatalf("the launch published %+v, want %q titled %q", published, id, title)
		}
	}
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save: %v", err)
	}
	a.Close()

	// A relaunch reads the same file and the same store, and the ids hold.
	b, err := LoadApp()
	if err != nil {
		t.Fatalf("second LoadApp: %v", err)
	}
	defer b.Close()
	_, again, _ := readSharedRSSFeeds(t, syncPath)
	if len(again) != len(want) {
		t.Fatalf("the relaunch published %+v, want the same %d ids", again, len(want))
	}
	for id := range want {
		if _, ok := again[id]; !ok {
			t.Fatalf("the relaunch lost %q: %+v", id, again)
		}
	}
}

// TestSyncLoadsALegacyFileWithoutTheRSSFeedsSection covers the upgrade: a file
// written before the subscription list existed carries an rss object with only
// its read vector, and must load cleanly - keeping those reads, and gaining the
// list on the same launch.
func TestSyncLoadsALegacyFileWithoutTheRSSFeedsSection(t *testing.T) {
	dir := launchHome(t)
	writeLaunchSettings(t, dir, core.Settings{LastSelectedDestination: "all"})
	syncPath := filepath.Join(dir, "youtube-reader-sync.json")
	legacy := `{
  "schemaVersion": 1,
  "deviceID": "device-old",
  "updatedAt": 1,
  "groups": {},
  "channels": {},
  "readStates": {},
  "favorites": {},
  "rss": {
    "schemaVersion": 1,
    "deviceId": "device-old",
    "updatedAt": 1,
    "readStates": {
      "art:feed:aaaaaaaaaaaaaaaa:bbbbbbbbbbbbbbbb": {
        "device-old": {"read": true, "updatedAt": 5}
      }
    }
  }
}`
	if err := os.WriteFile(syncPath, []byte(legacy), 0o600); err != nil {
		t.Fatalf("write the legacy file: %v", err)
	}

	ctx := context.Background()
	store, err := core.OpenStore(ctx, filepath.Join(dir, "videos.sqlite"))
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	feed := core.RSSFeed{ID: core.FeedID("https://feeds.example.com/legacy.xml"), FeedURL: "https://feeds.example.com/legacy.xml", Title: "Legacy Install Feed", UpdatedAt: 1000}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatalf("save the feed: %v", err)
	}
	if err := store.SaveRSSArticles(ctx, []core.RSSArticle{{
		ID:          "art:feed:aaaaaaaaaaaaaaaa:bbbbbbbbbbbbbbbb",
		FeedID:      feed.ID,
		Title:       "Read On The Old Build",
		Link:        "https://feeds.example.com/legacy/one",
		Snippet:     "A snippet long enough to fill both summary lines of the row.",
		PublishedAt: time.Now().Add(-time.Hour).Format(time.RFC3339),
		UpdatedAt:   time.Now().UnixMilli(),
	}}); err != nil {
		t.Fatalf("save the article: %v", err)
	}
	store.Close()

	a, err := LoadApp()
	if err != nil {
		t.Fatalf("a launch on the legacy file failed: %v", err)
	}
	if !a.Sync.IsRSSRead("art:feed:aaaaaaaaaaaaaaaa:bbbbbbbbbbbbbbbb") {
		a.Close()
		t.Fatalf("the launch dropped the legacy read vector: %+v", a.Sync.RSS.ReadStates)
	}
	a.Close()

	deviceID, feeds, _ := readSharedRSSFeeds(t, syncPath)
	if rec, ok := feeds[feed.ID]; !ok || rec.Deleted || rec.Title != feed.Title {
		t.Fatalf("the legacy file gained %+v, want the install's subscription published", feeds)
	}
	if deviceID == "device-old" {
		t.Fatalf("the rewritten file is still attributed to the old device: %q", deviceID)
	}
}

// TestSyncFeedStampIgnoresLocalOnlyChanges covers the stamp's one job in the
// shared file: ordering this device's subscription against a peer's
// unsubscribe. Only a change to what the record publishes may move it, so the
// local actions that change just the feed's folder or its automatic full-text
// switch must leave it alone - otherwise their next save would outvote the
// peer's tombstone and the phone would resume fetching a feed the user removed.
func TestSyncFeedStampIgnoresLocalOnlyChanges(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)

	feed := core.RSSFeed{ID: core.FeedID("https://feeds.example.com/kept.xml"), FeedURL: "https://feeds.example.com/kept.xml", Title: "Kept"}
	if err := a.SubscribeRSSFeed(feed, ""); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	_, published, _ := readSharedRSSFeeds(t, syncPath)
	stamp := published[feed.ID].UpdatedAt
	if stamp == 0 {
		t.Fatalf("the subscribe published no stamp: %+v", published)
	}

	// The peer unsubscribed while this device was offline, so the file's newest
	// record for the feed is a tombstone.
	shared, err := core.LoadSyncWithConflicts(syncPath, "device-android")
	if err != nil {
		t.Fatalf("load the shared file: %v", err)
	}
	shared.DeviceID = "device-android"
	shared.RSS.Feeds[feed.ID] = core.RSSFeed{ID: feed.ID, FeedURL: feed.FeedURL, Title: feed.Title, UpdatedAt: stamp + 1, Deleted: true, DeletedAt: stamp + 1}
	if err := core.SaveSyncAtomic(syncPath, shared); err != nil {
		t.Fatalf("write the peer's unsubscribe: %v", err)
	}

	group, err := a.CreateRSSGroup("Reading")
	if err != nil {
		t.Fatalf("create the folder: %v", err)
	}
	local := []struct {
		name string
		run  func() error
	}{
		{"moving the feed into a folder", func() error { return a.MoveRSSFeedToGroup(feed.ID, group.ID) }},
		{"turning automatic full text off", func() error { return a.SetRSSFeedAutoFullText(feed.ID, false) }},
		{"deleting the folder", func() error { return a.DeleteRSSGroup(group.ID) }},
	}
	for _, action := range local {
		if err := action.run(); err != nil {
			t.Fatalf("%s: %v", action.name, err)
		}
		stored, err := a.Store.GetRSSFeed(context.Background(), feed.ID)
		if err != nil || stored == nil {
			t.Fatalf("read the stored feed after %s: %v", action.name, err)
		}
		if stored.UpdatedAt != stamp {
			t.Fatalf("%s moved the feed stamp to %d, want the unchanged %d", action.name, stored.UpdatedAt, stamp)
		}
		if err := a.SaveSync(); err != nil {
			t.Fatalf("save after %s: %v", action.name, err)
		}
		_, after, _ := readSharedRSSFeeds(t, syncPath)
		if rec := after[feed.ID]; !rec.Deleted {
			t.Fatalf("%s revived the peer's unsubscribe: %+v", action.name, rec)
		}
	}
}

// TestSyncOPMLImportPublishesTheSubscriptionList covers the third way a user
// adds subscriptions: an OPML import writes the store off the main thread, so
// the window's completion is what makes the new feeds visible to a peer. Without
// it the phone keeps fetching nothing until some unrelated save happens.
func TestSyncOPMLImportPublishesTheSubscriptionList(t *testing.T) {
	a, w := setupRSSTestApp(t)

	opml := `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head><title>Subscriptions</title></head>
  <body>
    <outline text="Imported Feed" title="Imported Feed" type="rss" xmlUrl="https://feeds.example.com/imported.xml" />
  </body>
</opml>`
	path := filepath.Join(t.TempDir(), "imported.opml")
	if err := os.WriteFile(path, []byte(opml), 0o600); err != nil {
		t.Fatalf("write the OPML file: %v", err)
	}

	res, err := a.ImportRSSOPMLPaths(context.Background(), []string{path})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(res.NewFeedIDs) != 1 {
		t.Fatalf("the import added %v, want one feed", res.NewFeedIDs)
	}

	w.finishRSSOPMLImport(res, nil, false)

	_, feeds, _ := readSharedRSSFeeds(t, a.Settings.SyncPath)
	rec, ok := feeds[res.NewFeedIDs[0]]
	if !ok {
		t.Fatalf("the import did not publish %q: %+v", res.NewFeedIDs[0], feeds)
	}
	if rec.FeedURL != "https://feeds.example.com/imported.xml" || rec.Deleted {
		t.Fatalf("published record %+v, want the imported feed", rec)
	}
	if rec.Title != "Imported Feed" {
		t.Fatalf("published title %q, want the imported feed's title", rec.Title)
	}
}

// TestSyncRenamePublishesTheNewTitle covers the title half of the published
// record: renaming a feed changes what a peer reads, so it reaches the shared
// file at once instead of on whatever save happens next.
func TestSyncRenamePublishesTheNewTitle(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)

	feed := core.RSSFeed{ID: core.FeedID("https://feeds.example.com/renamed.xml"), FeedURL: "https://feeds.example.com/renamed.xml", Title: "Original Name"}
	if err := a.SubscribeRSSFeed(feed, ""); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if _, published, _ := readSharedRSSFeeds(t, syncPath); published[feed.ID].Title != "Original Name" {
		t.Fatalf("the subscribe published %q, want the title it added", published[feed.ID].Title)
	}

	if err := a.RenameRSSFeed(feed.ID, "Renamed By The Reader"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	_, renamed, _ := readSharedRSSFeeds(t, syncPath)
	if renamed[feed.ID].Title != "Renamed By The Reader" {
		t.Fatalf("the shared file still carries %q after the rename", renamed[feed.ID].Title)
	}
}
