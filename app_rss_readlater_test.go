package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/simon/youtube-reader/core"
)

// Test intent (YOR-47 item 4): the app-layer send stores the item, publishes
// its metadata to the shared sync file under the rss source with the article
// id as reference, and a second device loading that file sees the same item,
// so a star set afterwards merges back without losing the source.
func TestSendRSSArticleToReadLaterPublishesSyncMetadata(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)
	fixed := time.UnixMilli(1_700_000_000_000)
	a.now = func() time.Time { return fixed }

	feedID := core.FeedID("https://example.com/send.xml")
	article := core.RSSArticle{
		ID:          core.ArticleID(feedID, core.ArticleDeduplicationKey("guid-send", "", "")),
		FeedID:      feedID,
		Title:       "Send me later",
		Link:        "https://example.com/send-me?utm_source=rss",
		PublishedAt: "2026-01-01T00:00:00Z",
		UpdatedAt:   fixed.UnixMilli() - 1000,
	}
	if err := a.Store.SaveRSSArticles(context.Background(), []core.RSSArticle{article}); err != nil {
		t.Fatalf("seed article: %v", err)
	}

	item, err := a.SendRSSArticleToReadLater(article.ID)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if item == nil || item.Source != core.ReadLaterSourceRSS || item.SourceRef != article.ID {
		t.Fatalf("sent item = %+v, want rss source with the article id", item)
	}
	if item.URL != "https://example.com/send-me" {
		t.Fatalf("sent url = %q, want the canonical link", item.URL)
	}

	// The shared file carries the item's metadata on the peer.
	loaded, err := core.LoadSyncWithConflicts(syncPath, "device-phone")
	if err != nil {
		t.Fatalf("load sync file on the peer: %v", err)
	}
	if loaded.ReadLater == nil {
		t.Fatal("the peer loaded no read-later section")
	}
	got, ok := loaded.ReadLater.Items[item.ID]
	if !ok {
		t.Fatalf("peer section = %+v, want the sent item %q", loaded.ReadLater.Items, item.ID)
	}
	if got.SourceRef != article.ID || got.Title != "Send me later" || got.URL != item.URL {
		t.Errorf("peer record = %+v", got)
	}

	// Sending again stays one item on this device and in the file.
	if _, err := a.SendRSSArticleToReadLater(article.ID); err != nil {
		t.Fatalf("send again: %v", err)
	}
	live, err := a.Store.ListReadLaterItems(context.Background())
	if err != nil || len(live) != 1 {
		t.Fatalf("live items = %d, %v, want one", len(live), err)
	}

	// A star made on the peer at a later stamp wins the merge both ways.
	peer := core.NewReadLaterSyncState()
	peer.PublishItem(got.ApplyStar(true, fixed.UnixMilli()+5000))
	merged := core.MergeReadLaterSync(*loaded.ReadLater, peer)
	if star := merged.Items[item.ID]; !star.Starred || star.StarredAt != fixed.UnixMilli()+5000 {
		t.Errorf("merged star = %+v", star)
	}

	// Removing the article's feed afterwards leaves the item and its URL.
	if err := a.Store.DeleteRSSFeed(context.Background(), feedID, true); err != nil {
		t.Fatalf("remove feed: %v", err)
	}
	stored, err := a.Store.GetReadLaterItemByURL(context.Background(), article.Link)
	if err != nil || stored == nil || stored.URL != "https://example.com/send-me" {
		t.Errorf("item after feed removal = %+v, %v", stored, err)
	}
}
