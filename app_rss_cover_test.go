package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/simon/youtube-reader/core"
)

func TestBackfillRSSCoversFillsOldArticlesAndKeepsFailedOnesForLater(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t, t.TempDir())
	defer a.Close()

	var serverURL string
	var okRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/old-1":
			okRequests.Add(1)
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/uploads/old-1.jpg"></head><body></body></html>`)
		case "/old-2":
			http.Error(w, "busy", http.StatusServiceUnavailable)
		default:
			_, _ = io.WriteString(w, `<html><head></head><body>site</body></html>`)
		}
	}))
	defer server.Close()
	serverURL = server.URL
	a.rssHTTPClient = server.Client()

	feed := core.RSSFeed{ID: "feed:old", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", Title: "Old Feed", UpdatedAt: time.Now().UnixMilli()}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{
		{ID: "art:old-1", FeedID: feed.ID, Title: "Old One", Link: server.URL + "/old-1", PublishedAt: "2026-12-18T00:00:00Z", Snippet: "s", UpdatedAt: 1},
		{ID: "art:old-2", FeedID: feed.ID, Title: "Old Two", Link: server.URL + "/old-2", PublishedAt: "2026-12-17T00:00:00Z", Snippet: "s", UpdatedAt: 2},
	}); err != nil {
		t.Fatal(err)
	}

	if err := a.BackfillRSSCovers(ctx); err != nil {
		t.Fatalf("BackfillRSSCovers: %v", err)
	}
	first, _ := a.Store.GetRSSArticle(ctx, "art:old-1")
	if first.HeroImage != server.URL+"/uploads/old-1.jpg" {
		t.Fatalf("old article cover = %q", first.HeroImage)
	}
	failed, _ := a.Store.GetRSSArticle(ctx, "art:old-2")
	if failed.HeroImage != "" {
		t.Fatalf("failed old article must have no cover: %q", failed.HeroImage)
	}
	candidates, _ := a.Store.ListRSSCoverCandidates(ctx, feed.ID, 10)
	if len(candidates) != 1 || candidates[0].ArticleID != "art:old-2" {
		t.Fatalf("remaining candidates = %+v, want only the failed article", candidates)
	}

	// The checked article is not requested again on the next pass.
	if err := a.BackfillRSSCovers(ctx); err != nil {
		t.Fatalf("second BackfillRSSCovers: %v", err)
	}
	if got := okRequests.Load(); got != 1 {
		t.Fatalf("checked article page requests = %d, want 1", got)
	}
}

func TestPublishRSSSubscriptionsStartsOneTimeCoverBackfill(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t, t.TempDir())
	defer a.Close()

	var serverURL string
	fetched := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/old-post" {
			select {
			case fetched <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/uploads/old.jpg"></head><body></body></html>`)
			return
		}
		_, _ = io.WriteString(w, `<html><head></head><body>site</body></html>`)
	}))
	defer server.Close()
	serverURL = server.URL
	a.rssHTTPClient = server.Client()

	feed := core.RSSFeed{ID: "feed:reload", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", Title: "Reload Feed", UpdatedAt: time.Now().UnixMilli()}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{{ID: "art:reload", FeedID: feed.ID, Title: "Old", Link: server.URL + "/old-post", PublishedAt: "2026-12-18T00:00:00Z", Snippet: "s", UpdatedAt: 1}}); err != nil {
		t.Fatal(err)
	}

	if err := a.PublishRSSSubscriptions(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fetched:
	case <-time.After(2 * time.Second):
		t.Fatal("PublishRSSSubscriptions did not start the cover backfill")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		art, _ := a.Store.GetRSSArticle(ctx, "art:reload")
		if art != nil && art.HeroImage == server.URL+"/uploads/old.jpg" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("backfill did not store the cover, got %+v", art)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFetchRSSFeedUsesArticleClientForCoverFetch(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t, t.TempDir())
	defer a.Close()

	var serverURL string
	var feedXML string
	var articleHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/feed.xml":
			_, _ = io.WriteString(w, feedXML)
		case "/fresh":
			articleHits.Add(1)
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/uploads/fresh.jpg"></head><body></body></html>`)
		default:
			_, _ = io.WriteString(w, `<html><head></head><body>site</body></html>`)
		}
	}))
	defer server.Close()
	serverURL = server.URL
	a.rssHTTPClient = server.Client()

	feedXML = fmt.Sprintf(`<?xml version="1.0"?><rss version="2.0"><channel><title>App Feed</title><link>%s/</link>
<item><title>Fresh Post</title><link>%s/fresh</link><guid>fresh-1</guid><pubDate>Sat, 19 Dec 2026 01:00:00 GMT</pubDate><description>Only a summary in the feed.</description></item>
</channel></rss>`, server.URL, server.URL)
	feed := core.RSSFeed{ID: "feed:app", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", Title: "App Feed", UpdatedAt: time.Now().UnixMilli()}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}

	res, err := a.FetchRSSFeed(ctx, feed.ID)
	if err != nil {
		t.Fatalf("FetchRSSFeed: %v", err)
	}
	if res.ItemsSaved != 1 {
		t.Fatalf("ItemsSaved = %d, want 1", res.ItemsSaved)
	}
	articles, _ := a.Store.ListRSSArticles(ctx, core.RSSArticleFilter{FeedID: feed.ID})
	if len(articles) != 1 || articles[0].HeroImage != server.URL+"/uploads/fresh.jpg" {
		t.Fatalf("stored article cover = %+v", articles)
	}
	if got := articleHits.Load(); got != 1 {
		t.Fatalf("article page requests = %d, want 1", got)
	}
}
