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

// launchPublishFixture writes the sync file and the store an upgrade leaves
// behind: another device already published its reads, and this device's store
// holds articles that were read before the sync file ever carried them.
func launchPublishFixture(t *testing.T, dir string) (syncPath string, readAt int64) {
	t.Helper()
	ctx := context.Background()
	syncPath = filepath.Join(dir, "youtube-reader-sync.json")

	otherRead := int64(1_600_000_000_000)
	rss := core.NewRSSSyncState("device-other")
	rss.ReadStates["art-other"] = map[string]core.RSSReadRecord{
		"device-other": {ArticleID: "art-other", DeviceID: "device-other", Read: true, UpdatedAt: otherRead},
	}
	state := core.SyncState{
		SchemaVersion: 1,
		DeviceID:      "device-other",
		Groups:        map[string]core.ChannelGroup{},
		Channels:      map[string]core.Channel{},
		ReadStates:    map[string]map[string]core.ReadRecord{},
		Favorites:     map[string]core.FavoriteRecord{},
		RSS:           &rss,
	}
	if err := core.SaveSyncAtomic(syncPath, state); err != nil {
		t.Fatalf("write the sync file: %v", err)
	}

	store, err := core.OpenStore(ctx, filepath.Join(dir, "videos.sqlite"))
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	defer store.Close()
	now := time.Now().UnixMilli()
	feed := core.RSSFeed{ID: "feed-publish", FeedURL: "https://feeds.example.com/publish.xml", SiteURL: "https://feeds.example.com", Title: "Publish Feed", UpdatedAt: now}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatalf("save the feed: %v", err)
	}
	articles := []core.RSSArticle{
		{ID: "art-read", FeedID: feed.ID, Title: "Read Before The Sync File Existed", Link: "https://feeds.example.com/publish/read", PublishedAt: time.Now().Add(-2 * time.Hour).Format(time.RFC3339), UpdatedAt: now},
		{ID: "art-unread", FeedID: feed.ID, Title: "Never Read", Link: "https://feeds.example.com/publish/unread", PublishedAt: time.Now().Add(-3 * time.Hour).Format(time.RFC3339), UpdatedAt: now},
	}
	if err := store.SaveRSSArticles(ctx, articles); err != nil {
		t.Fatalf("save the articles: %v", err)
	}
	readAt = time.Now().Add(-30 * 24 * time.Hour).UnixMilli()
	if _, err := store.MarkRSSArticlesRead(ctx, core.RSSReadScope{ArticleIDs: []string{"art-read"}}, "device-legacy", true, readAt); err != nil {
		t.Fatalf("mark the article read: %v", err)
	}
	return syncPath, readAt
}

// readStoredSettings returns the settings.json a launch left behind.
func readStoredSettings(t *testing.T, dir string) core.Settings {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	var settings core.Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("unmarshal settings.json: %v", err)
	}
	return settings
}

// TestLaunchPublishesPreExistingRSSReads covers the upgrade: a device whose
// store already held reads never published them, so a plain launch must put
// them into the shared sync file under this device's id, keeping the stamps
// the store holds and the reads the other device already published. It runs
// once - a second launch leaves the file alone - and it never publishes an
// article the store has not marked read.
func TestLaunchPublishesPreExistingRSSReads(t *testing.T) {
	dir := launchHome(t)
	writeLaunchSettings(t, dir, core.Settings{LastSelectedDestination: "all"})
	syncPath, readAt := launchPublishFixture(t, dir)

	a, err := LoadApp()
	if err != nil {
		t.Fatalf("LoadApp: %v", err)
	}
	merged, err := core.LoadSyncWithConflicts(syncPath, a.DeviceID)
	if err != nil {
		a.Close()
		t.Fatalf("read the published sync file: %v", err)
	}
	rec, ok := merged.RSS.ReadStates["art-read"][a.DeviceID]
	if !ok || !rec.Read || rec.UpdatedAt != readAt {
		t.Fatalf("published read record is %+v (present %v), want read at %d on %q", rec, ok, readAt, a.DeviceID)
	}
	if _, ok := merged.RSS.ReadStates["art-unread"]; ok {
		t.Fatalf("an unread article gained a read record: %+v", merged.RSS.ReadStates["art-unread"])
	}
	if rec, ok := merged.RSS.ReadStates["art-other"]["device-other"]; !ok || !rec.Read {
		t.Fatalf("the other device's read record is %+v (present %v), want it kept", rec, ok)
	}
	if settings := readStoredSettings(t, dir); !settings.RSSReadHistoryPublished {
		t.Fatal("the launch published the read history without recording that it did")
	}
	published, err := os.ReadFile(syncPath)
	if err != nil {
		a.Close()
		t.Fatalf("read the sync file: %v", err)
	}
	a.Close()

	// The one-time publish is done: a later launch does not rewrite the file.
	b, err := LoadApp()
	if err != nil {
		t.Fatalf("second LoadApp: %v", err)
	}
	defer b.Close()
	again, err := os.ReadFile(syncPath)
	if err != nil {
		t.Fatalf("read the sync file after the second launch: %v", err)
	}
	if string(again) != string(published) {
		t.Fatalf("the second launch rewrote the sync file:\n%s\nwant:\n%s", again, published)
	}
}
