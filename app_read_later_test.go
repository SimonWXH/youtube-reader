package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/simon/youtube-reader/core"
)

// Test intent (YOR-86, Raindrop 拖放导入): dropping a Raindrop CSV export adds
// every linked row as a Raindrop-sourced saved page, publishes the new pages
// to the shared sync file, and a second import of the same file creates
// nothing.
func TestImportReadLaterFileAddsRaindropPagesAndIsIdempotent(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)
	fixed := time.UnixMilli(1_790_000_000_000)
	a.now = func() time.Time { return fixed }

	csv := "id,title,note,excerpt,url,folder,tags,created,cover,highlights,favorite\n" +
		`101,Designing Calm Software,,A short excerpt,https://example.com/calm?utm_source=x,,,"2026-12-01T08:00:00.000Z",,,"true"` + "\n" +
		`102,Second Read,,,https://example.org/second,,,2026-12-02T09:30:00.000Z,,,` + "\n" +
		`103,No Link,,,,,,2026-12-03T00:00:00.000Z,,,` + "\n"
	path := filepath.Join(t.TempDir(), "Articles.csv")
	if err := os.WriteFile(path, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}

	summary, err := a.ImportReadLaterFile(path)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if summary.File != "Articles.csv" || summary.Format != "csv" || summary.Imported != 2 || summary.Existing != 0 || summary.Skipped != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(a.ReadLaterItems) != 2 {
		t.Fatalf("loaded items = %d, want 2", len(a.ReadLaterItems))
	}
	var starred *core.ReadLaterItem
	for i := range a.ReadLaterItems {
		if a.ReadLaterItems[i].Source != core.ReadLaterSourceRaindrop {
			t.Errorf("item %q source = %q, want raindrop", a.ReadLaterItems[i].Title, a.ReadLaterItems[i].Source)
		}
		if a.ReadLaterItems[i].URL == "https://example.com/calm" {
			starred = &a.ReadLaterItems[i]
		}
	}
	if starred == nil || !starred.Starred || starred.StarredAt != fixedFromCSV(t) {
		t.Fatalf("starred item = %+v, want starred at the export time", starred)
	}

	// The peer loading the shared file sees both pages as raindrop source.
	loaded, err := core.LoadSyncWithConflicts(syncPath, "device-phone")
	if err != nil || loaded.ReadLater == nil {
		t.Fatalf("load sync file: %v", err)
	}
	if len(loaded.ReadLater.Items) != 2 {
		t.Fatalf("peer sees %d items, want 2", len(loaded.ReadLater.Items))
	}
	for _, item := range loaded.ReadLater.Items {
		if item.Source != core.ReadLaterSourceRaindrop {
			t.Errorf("peer item %q source = %q", item.Title, item.Source)
		}
	}

	// Dropping the same export again creates nothing and leaves the library
	// as it was.
	again, err := a.ImportReadLaterFile(path)
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if again.Imported != 0 || again.Existing != 2 || again.Skipped != 1 {
		t.Fatalf("second summary = %+v", again)
	}
	if len(a.ReadLaterItems) != 2 {
		t.Fatalf("loaded items after second import = %d, want 2", len(a.ReadLaterItems))
	}
}

func fixedFromCSV(t *testing.T) int64 {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, "2026-12-01T08:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return parsed.UnixMilli()
}

// Test intent (YOR-86, Raindrop 拖放导入): a page deleted locally is never
// revived by dropping the same export again, while a page still present keeps
// its local star and removal.
func TestDeletedImportedItemStaysDeletedOnReimport(t *testing.T) {
	a := newSyncTestApp(t, "device-mac", filepath.Join(t.TempDir(), "sync.json"))
	fixed := time.UnixMilli(2_000_000_000_000)
	a.now = func() time.Time { return fixed }

	var csv string
	csv += "id,title,url,folder,tags,created,favorite\n"
	for i := 1; i <= 2; i++ {
		created := fixed.Add(-time.Duration(i) * time.Second).UTC().Format(time.RFC3339)
		csv += fmt.Sprintf("%d,Page %d,https://example.com/page-%d,,,%s,\n", i, i, i, created)
	}
	path := filepath.Join(t.TempDir(), "Articles.csv")
	if err := os.WriteFile(path, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ImportReadLaterFile(path); err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(a.ReadLaterItems) != 2 {
		t.Fatalf("items = %d, want 2", len(a.ReadLaterItems))
	}
	keepID, dropID := a.ReadLaterItems[0].ID, a.ReadLaterItems[1].ID
	if err := a.SetReadLaterStarred(keepID, true); err != nil {
		t.Fatalf("star: %v", err)
	}
	if err := a.DeleteReadLaterItem(dropID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(a.ReadLaterItems) != 1 || a.ReadLaterItems[0].ID != keepID {
		t.Fatalf("after delete items = %+v, want only %q", a.ReadLaterItems, keepID)
	}

	again, err := a.ImportReadLaterFile(path)
	if err != nil {
		t.Fatalf("re-import: %v", err)
	}
	if again.Imported != 0 || again.Existing != 2 {
		t.Fatalf("re-import summary = %+v, want 0 imported and both entries reported as existing", again)
	}
	if len(a.ReadLaterItems) != 1 || a.ReadLaterItems[0].ID != keepID {
		t.Fatalf("after re-import items = %+v, want only %q", a.ReadLaterItems, keepID)
	}
	if !a.ReadLaterItems[0].Starred {
		t.Fatalf("re-import cleared the local star on %q", keepID)
	}
	// A tombstone survives the re-import in the store itself.
	item, err := a.Store.GetReadLaterItem(context.Background(), dropID)
	if err != nil || item == nil || !item.Deleted {
		t.Fatalf("deleted item = %+v, %v, want its tombstone kept", item, err)
	}
}

// Test intent (YOR-86, 稍后读阅读界面): a dropped bookmarks HTML export is
// accepted the same way as CSV, and a non-export file fails with a message
// instead of changing the library.
func TestImportReadLaterFileAcceptsBookmarksHTMLAndRejectsOtherFiles(t *testing.T) {
	a := newSyncTestApp(t, "device-mac", filepath.Join(t.TempDir(), "sync.json"))
	a.now = func() time.Time { return time.UnixMilli(1_790_000_500_000) }

	html := `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
  <DT><A HREF="https://example.com/one" ADD_DATE="1796000000" TAGS="design">One</A>
  <DD>A description of one.
  <DT><A HREF="javascript:void(0)">Bad row</A>
</DL><p>`
	path := filepath.Join(t.TempDir(), "bookmarks.html")
	if err := os.WriteFile(path, []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	summary, err := a.ImportReadLaterFile(path)
	if err != nil {
		t.Fatalf("import html: %v", err)
	}
	if summary.Format != "html" || summary.Imported != 1 || summary.Skipped != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(a.ReadLaterItems) != 1 || a.ReadLaterItems[0].URL != "https://example.com/one" {
		t.Fatalf("items = %+v", a.ReadLaterItems)
	}
	if a.ReadLaterItems[0].Title != "One" {
		t.Errorf("title = %q, want One", a.ReadLaterItems[0].Title)
	}

	bad := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(bad, []byte("just some writing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ImportReadLaterFile(bad); err == nil {
		t.Fatal("importing a non-export file succeeded, want an error")
	}
	if len(a.ReadLaterItems) != 1 {
		t.Fatalf("a rejected import changed the library to %d items", len(a.ReadLaterItems))
	}
}

func TestReadLaterSoftDeleteUndo(t *testing.T) {
	dir := t.TempDir()
	store, err := core.OpenStore(context.Background(), filepath.Join(dir, "reader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	a := &App{
		Dir:      dir,
		Store:    store,
		Settings: core.Settings{SyncPath: filepath.Join(dir, "sync.json")},
		now:      func() time.Time { return now },
	}
	item, err := a.AddReadLaterLink("https://example.com/undo-me")
	if err != nil {
		t.Fatal(err)
	}
	hl, err := a.SaveReadLaterHighlight(item.ID, []core.ReadLaterHighlightRange{{Block: 0, Start: 0, End: 5}}, "hello", "yellow")
	if err != nil {
		t.Fatal(err)
	}

	if err := a.DeleteReadLaterItem(item.ID); err != nil {
		t.Fatal(err)
	}
	if a.ReadLaterItemByID(item.ID) != nil {
		t.Fatal("deleted item still visible in live list")
	}
	stored, err := store.GetReadLaterItem(context.Background(), item.ID)
	if err != nil || stored == nil || !stored.Deleted {
		t.Fatalf("tombstone missing after soft delete: %+v, err=%v", stored, err)
	}
	tombstoneUpdatedAt := stored.UpdatedAt
	if got := a.PendingReadLaterUndoTitle(); got != item.Title {
		t.Fatalf("PendingReadLaterUndoTitle = %q, want %q", got, item.Title)
	}

	// Restore within the same millisecond: updated_at must still strictly advance.
	ok, err := a.UndoDeleteReadLaterItem()
	if err != nil || !ok {
		t.Fatalf("UndoDeleteReadLaterItem = (%v, %v), want (true, nil)", ok, err)
	}
	restored, err := store.GetReadLaterItem(context.Background(), item.ID)
	if err != nil || restored == nil || restored.Deleted {
		t.Fatalf("restored item missing or still deleted: %+v, err=%v", restored, err)
	}
	if restored.UpdatedAt <= tombstoneUpdatedAt {
		t.Fatalf("restored updated_at = %d, want > %d", restored.UpdatedAt, tombstoneUpdatedAt)
	}
	if a.ReadLaterItemByID(item.ID) == nil {
		t.Fatal("restored item missing from live list")
	}
	highlights := a.ReadLaterHighlightsFor(item.ID)
	if len(highlights) != 1 || highlights[0].ID != hl.ID {
		t.Fatalf("highlights after undo = %+v, want [%s]", highlights, hl.ID)
	}
	if got := a.PendingReadLaterUndoTitle(); got != "" {
		t.Fatalf("undo title should clear after undo, got %q", got)
	}

	// Delete again and let the window expire.
	if err := a.DeleteReadLaterItem(item.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(ReadLaterUndoWindow + time.Second)
	ok, err = a.UndoDeleteReadLaterItem()
	if err != nil || ok {
		t.Fatalf("expired UndoDeleteReadLaterItem = (%v, %v), want (false, nil)", ok, err)
	}
	if a.ReadLaterItemByID(item.ID) != nil {
		t.Fatal("item should remain deleted after undo window expires")
	}
	expiredStored, err := store.GetReadLaterItem(context.Background(), item.ID)
	if err != nil || expiredStored == nil || !expiredStored.Deleted {
		t.Fatalf("tombstone missing after expiry: %+v, err=%v", expiredStored, err)
	}
}
