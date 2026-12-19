package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

func TestReadLaterItemIdentityAndNormalization(t *testing.T) {
	a, ok := NewReadLaterItem("  HTTPS://Example.COM:443/blog/post/?utm_source=x&a=1#part  ", "Post", ReadLaterSourceManual, "", 1000)
	if !ok {
		t.Fatal("a valid URL did not produce an item")
	}
	if a.URL != "https://example.com/blog/post?a=1" {
		t.Errorf("canonical URL = %q", a.URL)
	}
	b, ok := NewReadLaterItem("example.com/blog/post/?a=1", "Post again", ReadLaterSourceRSS, "article:1", 2000)
	if !ok || a.ID != b.ID {
		t.Fatalf("equivalent URLs should share an id: %q vs %q", a.ID, b.ID)
	}
	if _, ok := NewReadLaterItem("   ", "empty", ReadLaterSourceManual, "", 1); ok {
		t.Error("an empty URL produced an item")
	}
	if _, ok := NewReadLaterItem("https://example.com", "unknown source", ReadLaterSource("other"), "", 1); ok {
		t.Error("an unknown source produced an item")
	}
	if a.ID != ReadLaterItemID(a.URL) || !strings.HasPrefix(a.ID, "later:") {
		t.Errorf("id %q is not derived from the canonical URL", a.ID)
	}
}

func TestReadLaterStoreCRUDStarDeleteAndOfflineReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "later.sqlite")
	store, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	item, ok := NewReadLaterItem("https://example.com/a", "A post", ReadLaterSourceRSS, "article:1", 1000)
	if !ok {
		t.Fatal("NewReadLaterItem failed")
	}
	if err := store.SaveReadLaterItem(ctx, item); err != nil {
		t.Fatalf("SaveReadLaterItem: %v", err)
	}
	// Sending the same page from Raindrop later updates the existing row but
	// keeps one item and its first-save time.
	raindrop, _ := NewReadLaterItem("https://example.com/a?utm_source=raindrop", "A post", ReadLaterSourceRaindrop, "raindrop:9", 2000)
	if err := store.SaveReadLaterItem(ctx, raindrop); err != nil {
		t.Fatalf("re-save: %v", err)
	}
	all, err := store.ListReadLaterItems(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("ListReadLaterItems = %d, %v", len(all), err)
	}
	if all[0].Source != ReadLaterSourceRaindrop || all[0].SourceRef != "raindrop:9" || all[0].CreatedAt != 1000 {
		t.Errorf("re-save lost metadata or creation time: %+v", all[0])
	}

	starred := all[0].ApplyStar(true, 3000)
	if err := store.SaveReadLaterItem(ctx, starred); err != nil {
		t.Fatalf("star: %v", err)
	}
	byURL, err := store.GetReadLaterItemByURL(ctx, "https://example.com/a")
	if err != nil || byURL == nil || !byURL.Starred || byURL.StarredAt != 3000 {
		t.Fatalf("GetReadLaterItemByURL = %+v, %v", byURL, err)
	}

	if err := store.DeleteReadLaterItem(ctx, item.ID, 4000); err != nil {
		t.Fatalf("DeleteReadLaterItem: %v", err)
	}
	live, _ := store.ListReadLaterItems(ctx)
	if len(live) != 0 {
		t.Errorf("deleted item still listed: %+v", live)
	}
	tombstones, _ := store.ListDeletedReadLaterItems(ctx)
	if len(tombstones) != 1 || !tombstones[0].Deleted || tombstones[0].DeletedAt != 4000 {
		t.Errorf("tombstone = %+v", tombstones)
	}

	// A peer's older copy must not resurrect the deletion, on save or batch save.
	if err := store.SaveReadLaterItem(ctx, starred); err != nil {
		t.Fatalf("stale save: %v", err)
	}
	if err := store.SaveReadLaterItems(ctx, []ReadLaterItem{starred}); err != nil {
		t.Fatalf("stale batch save: %v", err)
	}
	afterStale, _ := store.GetReadLaterItem(ctx, item.ID)
	if afterStale == nil || !afterStale.Deleted {
		t.Fatalf("older copy revived a deleted item: %+v", afterStale)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopened, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	live, _ = reopened.ListReadLaterItems(ctx)
	tombstones, _ = reopened.ListDeletedReadLaterItems(ctx)
	if len(live) != 0 || len(tombstones) != 1 {
		t.Errorf("after reopen live=%d deleted=%d", len(live), len(tombstones))
	}
	if err := reopened.RestoreReadLaterItem(ctx, item.ID, 5000); err != nil {
		t.Fatalf("restore: %v", err)
	}
	live, _ = reopened.ListReadLaterItems(ctx)
	if len(live) != 1 || live[0].Deleted || live[0].CreatedAt != 1000 {
		t.Errorf("restore = %+v", live)
	}
}

func TestReadLaterStoreRejectsInvalidItems(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if err := store.SaveReadLaterItem(ctx, ReadLaterItem{ID: "later:x", URL: "https://example.com"}); err == nil {
		t.Error("item without a source was accepted")
	}
	if err := store.SaveReadLaterItem(ctx, ReadLaterItem{URL: "https://example.com", Source: ReadLaterSourceManual}); err == nil {
		t.Error("item without an id was accepted")
	}
}

func TestReadLaterStoreMigratesOlderDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.sqlite")
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatalf("open old sqlite: %v", err)
	}
	for _, ddl := range []string{
		`CREATE TABLE channels (id TEXT PRIMARY KEY, title TEXT, group_ids TEXT, avatar_url TEXT, uploads TEXT, updated_at INTEGER)`,
		`CREATE TABLE videos (id TEXT PRIMARY KEY, channel_id TEXT, channel_title TEXT, title TEXT, description TEXT, thumbnail_url TEXT, avatar_url TEXT, published_at TEXT, duration TEXT, width INTEGER, height INTEGER, is_short INTEGER)`,
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE queue (id INTEGER PRIMARY KEY AUTOINCREMENT, payload TEXT)`,
	} {
		if _, err := db.Execute(ctx, ddl); err != nil {
			t.Fatalf("old DDL %q: %v", ddl, err)
		}
	}
	if _, err := db.Execute(ctx, `INSERT INTO meta(key,value) VALUES('revision','7')`); err != nil {
		t.Fatalf("seed meta: %v", err)
	}
	db.Close()

	store, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("OpenStore on older DB: %v", err)
	}
	defer store.Close()
	if got := store.Meta(ctx, "revision"); got != "7" {
		t.Errorf("older data lost: revision = %q", got)
	}
	if _, err := store.ListReadLaterItems(ctx); err != nil {
		t.Fatalf("list on migrated store: %v", err)
	}
	item, _ := NewReadLaterItem("https://example.com/old-store", "Works", ReadLaterSourceManual, "", time.Now().UnixMilli())
	if err := store.SaveReadLaterItem(ctx, item); err != nil {
		t.Fatalf("save on migrated store: %v", err)
	}
}

func TestReadLaterThumbnailRoundTripAndMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old-rl.sqlite")
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Pre-thumbnail schema.
	_, err = db.Execute(ctx, `CREATE TABLE read_later_items (id TEXT PRIMARY KEY, url TEXT NOT NULL, title TEXT, source TEXT NOT NULL, source_ref TEXT, starred INTEGER NOT NULL DEFAULT 0, starred_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, deleted INTEGER NOT NULL DEFAULT 0, deleted_at INTEGER NOT NULL DEFAULT 0)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Execute(ctx, `INSERT INTO read_later_items(id,url,title,source,created_at,updated_at) VALUES('later:legacy','https://example.com/old','Old','manual',10,10)`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	store, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("OpenStore migrate: %v", err)
	}
	defer store.Close()

	legacy, err := store.GetReadLaterItem(ctx, "later:legacy")
	if err != nil || legacy == nil || legacy.ThumbnailURL != "" {
		t.Fatalf("legacy item = %+v, %v", legacy, err)
	}

	item, ok := ReadLaterItemFromRSSArticle(RSSArticle{
		ID:        "art:1",
		Link:      "https://sspai.com/post/12345",
		Title:     "Post with cover",
		HeroImage: "https://cdnfile.sspai.com/cover.jpg",
	}, 1000)
	if !ok || item.ThumbnailURL != "https://cdnfile.sspai.com/cover.jpg" {
		t.Fatalf("from RSS = %+v, ok=%v", item, ok)
	}
	if err := store.SaveReadLaterItem(ctx, item); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetReadLaterItem(ctx, item.ID)
	if err != nil || got == nil || got.ThumbnailURL != item.ThumbnailURL {
		t.Fatalf("stored item = %+v, %v", got, err)
	}
	if rec := got.SyncRecord(); rec.ThumbnailURL != item.ThumbnailURL {
		t.Fatalf("SyncRecord lost thumbnailUrl: %+v", rec)
	}

	// Extraction backfill for items saved without a thumbnail.
	if err := store.SaveReadLaterExtraction(ctx, ReadLaterExtraction{
		ItemID:        "later:legacy",
		URL:           "https://example.com/old",
		SanitizedHTML: "<p>hello</p>",
		LeadImageURL:  "https://example.com/lead.png",
		FetchedAt:     2000,
	}); err != nil {
		t.Fatal(err)
	}
	thumbs := store.ListReadLaterExtractionThumbnails(ctx)
	if thumbs["later:legacy"] != "https://example.com/lead.png" {
		t.Fatalf("thumbs = %+v", thumbs)
	}

	// Raindrop CSV cover column.
	parsed, err := ParseReadLaterExport("raindrop.csv", []byte("id,title,url,cover,created\n1,Test,https://example.com/rd,https://example.com/rd-cover.jpg,2026-12-19T00:00:00Z\n"))
	if err != nil {
		t.Fatal(err)
	}
	imported := ReadLaterItemsFromImport(parsed.Entries, 3000)
	if len(imported) != 1 || imported[0].ThumbnailURL != "https://example.com/rd-cover.jpg" {
		t.Fatalf("imported = %+v", imported)
	}
}

func TestReadLaterSyncStatePublishAndMerge(t *testing.T) {
	a := NewReadLaterSyncState()
	b := NewReadLaterSyncState()
	item, _ := NewReadLaterItem("https://example.com/x", "X", ReadLaterSourceRSS, "article:1", 1000)
	a.PublishItem(item)
	if !a.PublishItem(item.ApplyStar(true, 2000)) {
		t.Fatal("starring did not publish")
	}
	// A stale republish from device B cannot undo the star.
	b.PublishItem(item)
	merged := MergeReadLaterSync(a, b)
	if got := merged.Items[item.ID]; !got.Starred || got.StarredAt != 2000 || got.SourceRef != "article:1" {
		t.Errorf("merged star = %+v", got)
	}

	deleted := item.ApplyDelete(3000)
	b.PublishItem(deleted)
	merged = MergeReadLaterSync(a, b)
	if got := merged.Items[item.ID]; !got.Deleted || got.DeletedAt != 3000 {
		t.Errorf("tombstone did not win: %+v", got)
	}
	// An old copy with no star and no tombstone stays dead.
	stale := NewReadLaterSyncState()
	stale.PublishItem(item)
	merged = MergeReadLaterSync(merged, stale)
	if got := merged.Items[item.ID]; !got.Deleted {
		t.Errorf("older copy revived an item: %+v", got)
	}
	if strings.Contains(mustJSON(t, merged), "content") {
		t.Error("sync payload carried a body")
	}
}

func TestReadLaterSyncFileLegacyAndRoundTrip(t *testing.T) {
	legacy := `{"schemaVersion":1,"deviceID":"A","updatedAt":7,"groups":{},"channels":{},"readStates":{},"favorites":{}}`
	path := filepath.Join(t.TempDir(), "sync.json")
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := LoadSyncWithConflicts(path, "B")
	if err != nil {
		t.Fatalf("legacy load: %v", err)
	}
	if state.ReadLater == nil || len(state.ReadLater.Items) != 0 {
		t.Errorf("legacy file did not load with an empty section: %+v", state.ReadLater)
	}

	item, _ := NewReadLaterItem("https://example.com/save", "Saved", ReadLaterSourceManual, "", 1000)
	state.ReadLater.PublishItem(item.ApplyStar(true, 2000))
	if err := SaveSyncAtomic(path, state); err != nil {
		t.Fatalf("SaveSyncAtomic: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["readLater"]; !ok {
		t.Error("saved sync file has no readLater section")
	}
	if strings.Contains(string(data), "body") || strings.Contains(string(data), "blocks") || strings.Contains(string(data), "contentHtml") {
		t.Error("sync file carried local article content")
	}
	again, err := LoadSyncWithConflicts(path, "B")
	if err != nil {
		t.Fatalf("round trip: %v", err)
	}
	got := again.ReadLater.Items[item.ID]
	if !got.Starred || got.Title != "Saved" || got.URL != item.URL {
		t.Errorf("round trip lost metadata: %+v", got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
