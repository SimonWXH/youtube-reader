package core

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRSSBlocksMigration(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy.sqlite")

	store, err := OpenStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenStore initial: %v", err)
	}
	if err := store.SaveRSSFeed(ctx, RSSFeed{
		ID:        "feed-1",
		FeedURL:   "https://example.com/feed.xml",
		Title:     "Example",
		UpdatedAt: 1000,
	}); err != nil {
		t.Fatalf("SaveRSSFeed: %v", err)
	}

	body := "<p>" + strings.Repeat("Legacy article paragraph content for migration check. ", 20) + "</p>"
	blocksJSON := EncodeBlocksJSON(ParseHTMLBlocks(body))
	for i := 0; i < 60; i++ {
		id := fmt.Sprintf("art-%d", i)
		if i == 0 {
			id = "art-1"
		} else if id == "art-1" {
			id = "art-60"
		}
		if _, err := store.DB().Execute(ctx, `INSERT INTO rss_articles(
			id, feed_id, title, link, guid, author, published_at, snippet,
			content_html, feed_content_html, is_full_text, hero_image, cover_checked, blocks_json,
			read, read_at, starred, starred_at, updated_at, rendered_html, base_url
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, "feed-1", "Migrated", fmt.Sprintf("https://example.com/%d", i), fmt.Sprintf("g-%d", i), "Author",
			"2026-01-01T00:00:00Z", "snippet", body, "<p>feed</p>", 1, "", 0, blocksJSON,
			1, 1234, 1, 5678, 9999, body, fmt.Sprintf("https://example.com/%d", i),
		); err != nil {
			t.Fatalf("insert legacy article %d: %v", i, err)
		}
	}
	// Reset migration flag to simulate an older database that still holds blocks_json.
	if _, err := store.DB().Execute(ctx, `DELETE FROM meta WHERE key = 'rss_blocks_json_cleared'`); err != nil {
		t.Fatalf("reset meta flag: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close before migration: %v", err)
	}

	beforeInfo, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat before migration: %v", err)
	}

	// Close after migration so WAL checkpointed pages reflect the true on-disk size.
	migrated, err := OpenStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenStore migration: %v", err)
	}
	_, _ = migrated.DB().Execute(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)

	afterInfo, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat after migration: %v", err)
	}
	t.Logf("migration db bytes: before=%d after=%d", beforeInfo.Size(), afterInfo.Size())
	defer migrated.Close()

	rows, err := migrated.DB().Query(ctx, `SELECT COALESCE(blocks_json, '') FROM rss_articles WHERE id = 'art-1'`)
	if err != nil {
		t.Fatalf("query blocks_json: %v", err)
	}
	if len(rows.Values) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows.Values))
	}
	if got, _ := rows.Values[0][0].(string); got != "" {
		t.Fatalf("expected cleared blocks_json, got %d bytes", len(got))
	}

	got, err := migrated.GetRSSArticle(ctx, "art-1")
	if err != nil {
		t.Fatalf("GetRSSArticle: %v", err)
	}
	if got == nil {
		t.Fatal("expected article after migration")
	}
	if got.ContentHTML != body || got.RenderedHTML != body || got.FeedContentHTML != "<p>feed</p>" {
		t.Fatalf("article body lost during migration")
	}
	if !got.Read || got.ReadAt != 1234 || !got.Starred || got.StarredAt != 5678 {
		t.Fatalf("article read/starred state lost during migration: read=%v starred=%v", got.Read, got.Starred)
	}
	if len(got.Blocks) == 0 {
		t.Fatal("expected GetRSSArticle to parse blocks on demand")
	}
}

func TestRSSOnDemandBlocks(t *testing.T) {
	ctx := context.Background()
	store, err := OpenStore(ctx, filepath.Join(t.TempDir(), "ondemand.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	_ = store.SaveRSSFeed(ctx, RSSFeed{ID: "f1", FeedURL: "https://example.com/rss", Title: "F1", UpdatedAt: 1})
	htmlBody := "<p>Hello <b>world</b></p><p>Second paragraph.</p>"
	if err := store.SaveRSSArticles(ctx, []RSSArticle{{
		ID:          "a1",
		FeedID:      "f1",
		Title:       "Title",
		Link:        "https://example.com/a1",
		ContentHTML: htmlBody,
		Blocks:      ParseHTMLBlocks(htmlBody),
		UpdatedAt:   2,
	}}); err != nil {
		t.Fatalf("SaveRSSArticles: %v", err)
	}

	rows, err := store.DB().Query(ctx, `SELECT COALESCE(blocks_json, '') FROM rss_articles WHERE id = 'a1'`)
	if err != nil {
		t.Fatalf("query blocks_json: %v", err)
	}
	if raw, _ := rows.Values[0][0].(string); raw != "" {
		t.Fatalf("expected SaveRSSArticles not to persist blocks_json, got %q", raw)
	}

	art, err := store.GetRSSArticle(ctx, "a1")
	if err != nil {
		t.Fatalf("GetRSSArticle: %v", err)
	}
	if len(art.Blocks) < 2 {
		t.Fatalf("expected on-demand blocks >= 2, got %d", len(art.Blocks))
	}
}

func makeRSSFeedXML(feedIdx, count int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>Feed `)
	b.WriteString(fmt.Sprintf("%d", feedIdx))
	b.WriteString(`</title><link>https://example.com/</link>`)
	for i := 0; i < count; i++ {
		b.WriteString(fmt.Sprintf(`<item><title>Item %d-%d</title><guid>g-%d-%d</guid><link>https://example.com/%d/%d</link><pubDate>Mon, 01 Jan 2026 00:00:00 GMT</pubDate><description><![CDATA[<p>Summary for item %d-%d</p>]]></description></item>`, feedIdx, i, feedIdx, i, feedIdx, i, feedIdx, i))
	}
	b.WriteString(`</channel></rss>`)
	return b.String()
}

func TestFetchAllFeedsBatch(t *testing.T) {
	ctx := context.Background()
	store, err := OpenStore(ctx, filepath.Join(t.TempDir(), "batch.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	const feedCount = 20
	const itemsPerFeed = 15
	feedsXML := make([]string, feedCount)
	for i := 0; i < feedCount; i++ {
		feedsXML[i] = makeRSSFeedXML(i, itemsPerFeed)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var idx int
		if _, err := fmt.Sscanf(r.URL.Path, "/feed/%d.xml", &idx); err != nil || idx < 0 || idx >= feedCount {
			http.NotFound(w, r)
			return
		}
		if idx == feedCount-1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feedsXML[idx]))
	}))
	defer srv.Close()

	for i := 0; i < feedCount; i++ {
		if err := store.SaveRSSFeed(ctx, RSSFeed{
			ID:        fmt.Sprintf("feed-%d", i),
			FeedURL:   fmt.Sprintf("%s/feed/%d.xml", srv.URL, i),
			Title:     fmt.Sprintf("Feed %d", i),
			AvatarURL: "https://example.com/icon.png",
			UpdatedAt: 1,
		}); err != nil {
			t.Fatalf("SaveRSSFeed %d: %v", i, err)
		}
	}

	fetcher := NewRSSFetcher(store, WithConcurrency(8), WithExtractFullText(false), WithCoverFetch(false))
	results, err := fetcher.FetchAllFeeds(ctx, true)
	if err != nil {
		t.Fatalf("first FetchAllFeeds: %v", err)
	}
	if len(results) != feedCount {
		t.Fatalf("expected %d results, got %d", feedCount, len(results))
	}
	var failedFound bool
	for _, r := range results {
		if r.FeedID == fmt.Sprintf("feed-%d", feedCount-1) && r.Error != nil {
			failedFound = true
			break
		}
	}
	if !failedFound {
		t.Fatal("expected HTTP 500 feed to report an error")
	}

	// Mark one article read and starred and confirm warm refresh preserves it.
	artID := ArticleID("feed-0", "g-0-0")
	if err := store.MarkRSSArticleRead(ctx, "test-device", artID, true, 1234); err != nil {
		t.Fatalf("MarkRSSArticleRead: %v", err)
	}
	if err := store.SetRSSArticleStarred(ctx, artID, true, 5678); err != nil {
		t.Fatalf("SetRSSArticleStarred: %v", err)
	}

	start := time.Now()
	_, err = fetcher.FetchAllFeeds(ctx, true)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("warm FetchAllFeeds: %v", err)
	}
	t.Logf("warm refresh (%d feeds x %d items): %v", feedCount, itemsPerFeed, elapsed)

	art, err := store.GetRSSArticle(ctx, artID)
	if err != nil || art == nil {
		t.Fatalf("GetRSSArticle after warm refresh: %v", err)
	}
	if !art.Read || !art.Starred {
		t.Fatalf("warm refresh lost read/starred state: read=%v starred=%v", art.Read, art.Starred)
	}
}

func BenchmarkFetchAllFeedsLocal(b *testing.B) {
	ctx := context.Background()
	store, err := OpenStore(ctx, filepath.Join(b.TempDir(), "bench.sqlite"))
	if err != nil {
		b.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	const feedCount = 20
	const itemsPerFeed = 15
	feedsXML := make([]string, feedCount)
	for i := 0; i < feedCount; i++ {
		feedsXML[i] = makeRSSFeedXML(i, itemsPerFeed)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var idx int
		if _, err := fmt.Sscanf(r.URL.Path, "/feed/%d.xml", &idx); err != nil || idx < 0 || idx >= feedCount {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feedsXML[idx]))
	}))
	defer srv.Close()

	for i := 0; i < feedCount; i++ {
		_ = store.SaveRSSFeed(ctx, RSSFeed{
			ID:        fmt.Sprintf("feed-%d", i),
			FeedURL:   fmt.Sprintf("%s/feed/%d.xml", srv.URL, i),
			Title:     fmt.Sprintf("Feed %d", i),
			AvatarURL: "https://example.com/icon.png",
			UpdatedAt: 1,
		})
	}
	fetcher := NewRSSFetcher(store, WithConcurrency(8), WithExtractFullText(false), WithCoverFetch(false))
	if _, err := fetcher.FetchAllFeeds(ctx, true); err != nil {
		b.Fatalf("warmup FetchAllFeeds: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := fetcher.FetchAllFeeds(ctx, true); err != nil {
			b.Fatalf("FetchAllFeeds: %v", err)
		}
	}
}

func make150KBArticleHTML() string {
	para := "<p>This is a realistic article paragraph with sufficient prose length to represent a full long-form essay that Mercury extracts cleanly without dropping relevant sentences or links to <a href=\"https://example.com/ref\">references</a>.</p>\n"
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><title>Benchmark Article</title></head><body><header><nav><a href="/">Home</a></nav></header><article><h1>Benchmark Article</h1>`)
	for b.Len() < 150*1024 {
		b.WriteString(para)
	}
	b.WriteString(`</article><footer>Copyright Example</footer></body></html>`)
	return b.String()
}

func BenchmarkExtractArticleHTML150KB(b *testing.B) {
	pageHTML := make150KBArticleHTML()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := ExtractArticleHTML(pageHTML, "https://example.com/article")
		if len(res.Text) < 100 {
			b.Fatalf("unexpected short extraction: %d", len(res.Text))
		}
	}
}
