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
	rss.ReadStates["art-synced"] = map[string]core.RSSReadRecord{
		"device-other": {ArticleID: "art-synced", DeviceID: "device-other", Read: true, UpdatedAt: otherRead},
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
		{ID: "art-synced", FeedID: feed.ID, Title: "Read On The Other Device", Link: "https://feeds.example.com/publish/synced", PublishedAt: time.Now().Add(-4 * time.Hour).Format(time.RFC3339), UpdatedAt: now},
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

// TestLaunchPublishesPreExistingRSSReads covers the upgrade: a device whose
// store already held reads never published them, so a plain launch must put
// them into the shared sync file under this device's id, keeping the stamps
// the store holds and the reads the other device already published. It never
// publishes an article the store has not marked read, never claims an article
// the file already records as read, and it completes itself - a second launch
// leaves the file alone - while a replaced file is filled again on the next
// launch.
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
	if rec, ok := merged.RSS.ReadStates["art-synced"][a.DeviceID]; ok {
		t.Fatalf("a read the file already carried was published again as %+v", rec)
	}
	published, err := os.ReadFile(syncPath)
	if err != nil {
		a.Close()
		t.Fatalf("read the sync file: %v", err)
	}
	a.Close()

	// The read record is the part of the payload every device parses once per
	// read article, so it carries only the flag and the stamp its map keys
	// already name.
	var payload struct {
		RSS struct {
			ReadStates map[string]map[string]map[string]any `json:"readStates"`
		} `json:"rss"`
	}
	if err := json.Unmarshal(published, &payload); err != nil {
		t.Fatalf("unmarshal the sync file: %v", err)
	}
	fields := payload.RSS.ReadStates["art-read"][a.DeviceID]
	if len(fields) != 2 || fields["read"] != true {
		t.Fatalf("the published read record carries %v, want only the read flag and its stamp", fields)
	}
	if _, ok := fields["updatedAt"]; !ok {
		t.Fatalf("the published read record carries %v, want its read stamp", fields)
	}

	// The publish is done: a later launch does not rewrite the file.
	b, err := LoadApp()
	if err != nil {
		t.Fatalf("second LoadApp: %v", err)
	}
	again, err := os.ReadFile(syncPath)
	if err != nil {
		b.Close()
		t.Fatalf("read the sync file after the second launch: %v", err)
	}
	if string(again) != string(published) {
		b.Close()
		t.Fatalf("the second launch rewrote the sync file:\n%s\nwant:\n%s", again, published)
	}
	b.Close()

	// Losing the file does not lose the history: the next launch fills the
	// replacement from the store, so the other devices see the reads again.
	if err := os.Remove(syncPath); err != nil {
		t.Fatalf("remove the sync file: %v", err)
	}
	c, err := LoadApp()
	if err != nil {
		t.Fatalf("third LoadApp: %v", err)
	}
	defer c.Close()
	restored, err := core.LoadSyncWithConflicts(syncPath, c.DeviceID)
	if err != nil {
		t.Fatalf("read the replacement sync file: %v", err)
	}
	if rec, ok := restored.RSS.ReadStates["art-read"][c.DeviceID]; !ok || !rec.Read || rec.UpdatedAt != readAt {
		t.Fatalf("the replacement file holds %+v (present %v), want the stored read at %d on %q", rec, ok, readAt, c.DeviceID)
	}
}
