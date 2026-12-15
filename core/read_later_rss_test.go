package core

import (
	"context"
	"testing"
	"time"
)

// Test intent (YOR-47 item 4): sending an RSS article to read later keeps the
// article id as the source reference and the article's link as the item's own
// URL, so the item can be opened after the article is gone from its feed.
func TestReadLaterItemFromRSSArticleKeepsSourceAndURL(t *testing.T) {
	article := RSSArticle{
		ID:     "art:feed:abcd1234:version1",
		FeedID: "feed:abcd1234",
		Title:  "  A post worth keeping  ",
		Link:   "HTTPS://Example.COM/blog/kept/?utm_source=feed#comments",
	}
	item, ok := ReadLaterItemFromRSSArticle(article, 1000)
	if !ok {
		t.Fatal("an article with a link did not produce an item")
	}
	if item.Source != ReadLaterSourceRSS {
		t.Errorf("source = %q, want rss", item.Source)
	}
	if item.SourceRef != article.ID {
		t.Errorf("sourceRef = %q, want the article id %q", item.SourceRef, article.ID)
	}
	if item.URL != "https://example.com/blog/kept" {
		t.Errorf("url = %q, want the canonical link", item.URL)
	}
	if item.Title != "A post worth keeping" {
		t.Errorf("title = %q", item.Title)
	}
	if item.CreatedAt != 1000 || item.UpdatedAt != 1000 {
		t.Errorf("stamps = %d/%d, want 1000/1000", item.CreatedAt, item.UpdatedAt)
	}

	if _, ok := ReadLaterItemFromRSSArticle(RSSArticle{ID: "art:x", Title: "No link"}, 1000); ok {
		t.Error("a linkless article produced an item")
	}
}

// Test intent (YOR-47 item 4): the same article sent twice — and the same page
// sent from a second article with an equivalent link — stays one item, and a
// second send never clears a star the reader already set.
func TestSendRSSArticleToReadLaterDeduplicates(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	feedID := FeedID("https://example.com/feed.xml")
	first := RSSArticle{
		ID: firstArticleID(feedID, "guid-1"), FeedID: feedID,
		Title: "First copy", Link: "https://example.com/post?utm_medium=rss",
		PublishedAt: "2026-01-01T00:00:00Z", UpdatedAt: 100,
	}
	second := RSSArticle{
		ID: firstArticleID(feedID, "guid-2"), FeedID: feedID,
		Title: "Second copy", Link: "https://EXAMPLE.com/post/",
		PublishedAt: "2026-01-02T00:00:00Z", UpdatedAt: 200,
	}
	if err := store.SaveRSSArticles(ctx, []RSSArticle{first, second}); err != nil {
		t.Fatalf("seed articles: %v", err)
	}

	sent, err := store.SendRSSArticleToReadLater(ctx, first.ID, 1000)
	if err != nil {
		t.Fatalf("send first: %v", err)
	}
	if sent.SourceRef != first.ID {
		t.Fatalf("first send sourceRef = %q, want %q", sent.SourceRef, first.ID)
	}
	starred := sent.ApplyStar(true, 2000)
	if err := store.SaveReadLaterItem(ctx, starred); err != nil {
		t.Fatalf("star: %v", err)
	}

	again, err := store.SendRSSArticleToReadLater(ctx, first.ID, 3000)
	if err != nil {
		t.Fatalf("send again: %v", err)
	}
	fromSecond, err := store.SendRSSArticleToReadLater(ctx, second.ID, 4000)
	if err != nil {
		t.Fatalf("send second article: %v", err)
	}
	if again.ID != sent.ID || fromSecond.ID != sent.ID {
		t.Fatalf("ids differ: %q, %q, %q", sent.ID, again.ID, fromSecond.ID)
	}

	live, err := store.ListReadLaterItems(ctx)
	if err != nil || len(live) != 1 {
		t.Fatalf("live items = %d, %v, want exactly one", len(live), err)
	}
	got := live[0]
	if got.CreatedAt != 1000 {
		t.Errorf("createdAt = %d, want the first send's 1000", got.CreatedAt)
	}
	if !got.Starred || got.StarredAt != 2000 {
		t.Errorf("a resend cleared the star: %+v", got)
	}
	if got.URL != "https://example.com/post" {
		t.Errorf("url = %q", got.URL)
	}

	if _, err := store.SendRSSArticleToReadLater(ctx, "art:missing", 5000); err == nil {
		t.Error("sending a missing article succeeded")
	}
}

// Test intent (YOR-47 item 4): after the article — and its whole feed — is
// removed from the local store, the read-later item still lists and still
// carries the URL a reader can open.
func TestSendRSSArticleToReadLaterSurvivesFeedRemoval(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	feedID := FeedID("https://example.com/vanishing.xml")
	article := RSSArticle{
		ID: firstArticleID(feedID, "guid-gone"), FeedID: feedID,
		Title: "Soon gone", Link: "https://blog.example.com/soon-gone",
		PublishedAt: "2026-01-01T00:00:00Z", UpdatedAt: 100,
	}
	if err := store.SaveRSSFeed(ctx, RSSFeed{
		ID: feedID, FeedURL: "https://example.com/vanishing.xml",
		Title: "Vanishing", UpdatedAt: 100,
	}); err != nil {
		t.Fatalf("seed feed: %v", err)
	}
	if err := store.SaveRSSArticles(ctx, []RSSArticle{article}); err != nil {
		t.Fatalf("seed article: %v", err)
	}

	sent, err := store.SendRSSArticleToReadLater(ctx, article.ID, 1000)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := store.DeleteRSSFeed(ctx, feedID, true); err != nil {
		t.Fatalf("remove feed: %v", err)
	}
	if gone, err := store.GetRSSArticle(ctx, article.ID); err != nil || gone != nil {
		t.Fatalf("article after feed removal = %+v, %v, want gone", gone, err)
	}

	live, err := store.ListReadLaterItems(ctx)
	if err != nil || len(live) != 1 {
		t.Fatalf("live items after removal = %d, %v", len(live), err)
	}
	if live[0].ID != sent.ID || live[0].URL != "https://blog.example.com/soon-gone" || live[0].SourceRef != article.ID {
		t.Errorf("surviving item = %+v", live[0])
	}
	byURL, err := store.GetReadLaterItemByURL(ctx, "https://blog.example.com/soon-gone?utm_source=x")
	if err != nil || byURL == nil || byURL.ID != sent.ID {
		t.Errorf("lookup by URL after removal = %+v, %v", byURL, err)
	}
}

// Test intent (YOR-47 item 4): a star set on the read-later item is carried by
// the sync record and wins a merge against an older unstarred copy, so the
// star propagates to the other device.
func TestReadLaterStarFromRSSSendPropagatesThroughSync(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	feedID := FeedID("https://example.com/star.xml")
	article := RSSArticle{
		ID: firstArticleID(feedID, "guid-star"), FeedID: feedID,
		Title: "Star me", Link: "https://example.com/star-me",
		PublishedAt: "2026-01-01T00:00:00Z", UpdatedAt: 100,
	}
	if err := store.SaveRSSArticles(ctx, []RSSArticle{article}); err != nil {
		t.Fatalf("seed article: %v", err)
	}
	sent, err := store.SendRSSArticleToReadLater(ctx, article.ID, time.Now().UnixMilli()-1000)
	if err != nil {
		t.Fatalf("send: %v", err)
	}

	// Device A stars the item; device B still holds the unstarred copy.
	a := NewReadLaterSyncState()
	b := NewReadLaterSyncState()
	a.PublishItem(sent.ApplyStar(true, sent.CreatedAt+500))
	b.PublishItem(*sent)
	merged := MergeReadLaterSync(b, a)
	got := merged.Items[sent.ID]
	if !got.Starred || got.StarredAt != sent.CreatedAt+500 {
		t.Errorf("merged star = %+v, want the starred record", got)
	}
	if got.Source != ReadLaterSourceRSS || got.SourceRef != article.ID || got.URL != article.Link {
		t.Errorf("merged identity = %+v", got)
	}
}

func firstArticleID(feedID, guid string) string {
	return ArticleID(feedID, ArticleDeduplicationKey(guid, "", ""))
}
