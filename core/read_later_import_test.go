package core

import (
	"context"
	"path/filepath"
	"testing"
)

// TestParseRaindropCSVExport covers Raindrop's CSV export shape: a header row
// with id,title,note,excerpt,url,folder,tags,created,cover,highlights,favorite,
// quoted fields holding commas and line breaks, rows without a usable URL, and
// the columns the importer maps onto a saved item.
func TestParseRaindropCSVExport(t *testing.T) {
	data := []byte("\uFEFFid,title,note,excerpt,url,folder,tags,created,cover,highlights,favorite\n" +
		"101,\"A Layman Thinks About AI\",my note,\"An excerpt, with a comma\",https://example.com/ai?utm_source=raindrop,Articles,\"AI, deep-dive\",2026-12-08T06:13:39.413Z,,\"first highlight\nsecond highlight\",true\n" +
		"102,\"\",,,\"https://example.com/ai/?utm_source=other\",Inbox,,not-a-date,,,false\n" +
		"103,No link row,,,javascript:void(0),Inbox,,2026-12-01T00:00:00Z,,,false\n" +
		"104,Second post,,,\"https://example.org/post,with comma\",Inbox,,2026-12-02T00:00:00Z,,,false\n")

	parsed, err := ParseReadLaterExport("Articles.csv", data)
	if err != nil {
		t.Fatalf("ParseReadLaterExport: %v", err)
	}
	if parsed.Format != "csv" {
		t.Fatalf("format = %q, want csv", parsed.Format)
	}
	if parsed.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 (the javascript row)", parsed.Skipped)
	}
	if len(parsed.Entries) != 3 {
		t.Fatalf("entries = %d, want 3: %+v", len(parsed.Entries), parsed.Entries)
	}
	first := parsed.Entries[0]
	if first.Title != "A Layman Thinks About AI" || first.Note != "my note" ||
		first.Excerpt != "An excerpt, with a comma" || first.Folder != "Articles" {
		t.Fatalf("first entry = %+v", first)
	}
	if len(first.Tags) != 2 || first.Tags[0] != "AI" || first.Tags[1] != "deep-dive" {
		t.Fatalf("tags = %v, want AI and deep-dive", first.Tags)
	}
	if first.CreatedAt != 1796710419413 || !first.Starred {
		t.Fatalf("created = %d starred = %v", first.CreatedAt, first.Starred)
	}
	// A row with no title falls back to the excerpt, then the host, at item
	// creation; and a duplicate canonical URL within one file collapses.
	items := ReadLaterItemsFromImport(parsed.Entries, 9_000_000)
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 (duplicate canonical URL collapsed): %+v", len(items), items)
	}
	if items[0].Source != ReadLaterSourceRaindrop || !items[0].Starred || items[0].StarredAt != first.CreatedAt {
		t.Fatalf("first item = %+v", items[0])
	}
	if items[1].Title != "Second post" || items[1].URL != "https://example.org/post,with%20comma" && items[1].URL != "https://example.org/post,with comma" {
		t.Fatalf("second item = %+v", items[1])
	}
}

// TestParseRaindropHTMLExport covers the Netscape bookmark HTML Raindrop
// exports: one link per saved page, ADD_DATE in Unix seconds, TAGS, a <DD>
// description, and folder headings that yield no item.
func TestParseRaindropHTMLExport(t *testing.T) {
	data := []byte(`<!DOCTYPE NETSCAPE-Bookmark-file-1>
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks</H1>
<DL><p>
    <DT><H3 ADD_DATE="1700000000" LAST_MODIFIED="1700000000">Articles</H3>
    <DL><p>
        <DT><A HREF="https://example.com/first" ADD_DATE="1796710419" TAGS="AI,reading">First saved page</A>
        <DD>A short description of the first page
        <DT><A HREF="https://example.com/second?utm_source=x">Second saved page</A>
        <DT><A HREF="place:sort=8">Folder</A>
    </DL><p>
</DL><p>`)

	parsed, err := ParseReadLaterExport("bookmarks.html", data)
	if err != nil {
		t.Fatalf("ParseReadLaterExport: %v", err)
	}
	if parsed.Format != "html" || parsed.Skipped != 1 {
		t.Fatalf("format = %q skipped = %d", parsed.Format, parsed.Skipped)
	}
	if len(parsed.Entries) != 2 {
		t.Fatalf("entries = %d, want 2: %+v", len(parsed.Entries), parsed.Entries)
	}
	first := parsed.Entries[0]
	if first.Title != "First saved page" || first.URL != "https://example.com/first" {
		t.Fatalf("first entry = %+v", first)
	}
	if first.CreatedAt != 1796710419000 {
		t.Fatalf("created = %d, want Unix seconds as ms", first.CreatedAt)
	}
	if len(first.Tags) != 2 || first.Tags[0] != "AI" || first.Tags[1] != "reading" {
		t.Fatalf("tags = %v", first.Tags)
	}
	if first.Note != "A short description of the first page" {
		t.Fatalf("note = %q", first.Note)
	}
	items := ReadLaterItemsFromImport(parsed.Entries, 1)
	if len(items) != 2 {
		t.Fatalf("items = %d", len(items))
	}
	if items[0].ID != ReadLaterItemID("https://example.com/first") || items[0].Source != ReadLaterSourceRaindrop {
		t.Fatalf("item = %+v", items[0])
	}
	// The second row has no date, so the import time stands in.
	if items[1].CreatedAt != 1 {
		t.Fatalf("second created = %d, want import time", items[1].CreatedAt)
	}
}

// TestParseReadLaterExportSniffsAndRejects checks format detection by content
// and that an unrelated file reports a plain error instead of importing junk.
func TestParseReadLaterExportSniffsAndRejects(t *testing.T) {
	if _, err := ParseReadLaterExport("export.txt", []byte("title,url\nA,https://example.com/a\n")); err != nil {
		t.Fatalf("a CSV without a name hint should still parse: %v", err)
	}
	if _, err := ParseReadLaterExport("empty.csv", nil); err == nil {
		t.Fatal("an empty file parsed")
	}
	if _, err := ParseReadLaterExport("notes.txt", []byte("just some text, no columns here")); err == nil {
		t.Fatal("unrelated text parsed as an export")
	}
	if _, err := ParseReadLaterExport("bad.csv", []byte("id,title\n1,A\n")); err == nil {
		t.Fatal("a CSV with no url column parsed")
	}
}

// TestImportReadLaterItemsIsIdempotent covers the import itself: the first run
// creates the items, a repeated run adds nothing, and an existing star or
// tombstone survives a later import.
func TestImportReadLaterItemsIsIdempotent(t *testing.T) {
	ctx := context.Background()
	store, err := OpenStore(ctx, filepath.Join(t.TempDir(), "later.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	data := []byte("id,title,note,excerpt,url,folder,tags,created,cover,highlights,favorite\n" +
		"1,First,,,https://example.com/a,Articles,,2026-12-01T00:00:00Z,,,true\n" +
		"2,Second,,,https://example.com/b,Articles,,2026-12-02T00:00:00Z,,,false\n")
	parsed, err := ParseReadLaterExport("Articles.csv", data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	items := ReadLaterItemsFromImport(parsed.Entries, 1000)
	created, existing, err := store.ImportReadLaterItems(ctx, items)
	if err != nil || created != 2 || existing != 0 {
		t.Fatalf("first import = %d created, %d existing, %v", created, existing, err)
	}

	// Star one item and delete the other after the import, later than the
	// items' own save dates so the stamps win.
	const later = int64(2_000_000_000_000)
	stored, _ := store.GetReadLaterItem(ctx, items[1].ID)
	starred := stored.ApplyStar(true, later)
	if err := store.SaveReadLaterItem(ctx, starred); err != nil {
		t.Fatalf("star: %v", err)
	}
	if err := store.DeleteReadLaterItem(ctx, items[0].ID, later); err != nil {
		t.Fatalf("delete: %v", err)
	}

	reimport := ReadLaterItemsFromImport(parsed.Entries, 1000)
	created, existing, err = store.ImportReadLaterItems(ctx, reimport)
	if err != nil || created != 0 || existing != 2 {
		t.Fatalf("second import = %d created, %d existing, %v", created, existing, err)
	}
	live, _ := store.ListReadLaterItems(ctx)
	if len(live) != 1 || live[0].ID != items[1].ID || !live[0].Starred || live[0].StarredAt != later {
		t.Fatalf("import changed the existing items: %+v", live)
	}
	deleted, _ := store.GetReadLaterItem(ctx, items[0].ID)
	if deleted == nil || !deleted.Deleted {
		t.Fatalf("import revived a deleted item: %+v", deleted)
	}
}
