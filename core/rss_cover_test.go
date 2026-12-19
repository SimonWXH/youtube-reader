package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

func TestParseRSSCoverPageCandidatesUsesOGTwitterThenBody(t *testing.T) {
	cases := []struct {
		name string
		html string
		page string
		meta []string
		body string
	}{
		{
			name: "og image only, the feed carries no image",
			html: `<html><head><meta property="og:image" content="https://img.lancdn.co/landian/2026/12/156157.png"></head><body><p>text</p></body></html>`,
			page: "https://landian.news/2026/12/156157.html",
			meta: []string{"https://img.lancdn.co/landian/2026/12/156157.png"},
		},
		{
			name: "og image keeps its query parameters",
			html: `<html><head><meta property="og:image" content="https://rssfile.sspai.com/2026/12/19/article/abc.jpg?imageView2/1/w/1080"></head><body></body></html>`,
			page: "https://sspai.com/post/1",
			meta: []string{"https://rssfile.sspai.com/2026/12/19/article/abc.jpg?imageView2/1/w/1080"},
		},
		{
			name: "twitter image is resolved against the page",
			html: `<html><head><meta name="twitter:image" content="/uploads/tw.png"></head><body></body></html>`,
			page: "https://example.com/posts/1",
			meta: []string{"https://example.com/uploads/tw.png"},
		},
		{
			name: "og image before twitter image",
			html: `<html><head><meta name="twitter:image" content="https://example.com/uploads/tw.png"><meta property="og:image" content="https://example.com/uploads/og.png"></head><body></body></html>`,
			page: "https://example.com/posts/1",
			meta: []string{"https://example.com/uploads/og.png", "https://example.com/uploads/tw.png"},
		},
		{
			name: "generic social image falls back to the body image",
			html: `<html><head><meta property="og:image" content="https://example.com/assets/social.png"></head><body><article><img src="/uploads/photo.jpg"></article></body></html>`,
			page: "https://example.com/posts/1",
			body: "https://example.com/uploads/photo.jpg",
		},
		{
			name: "placeholder og image falls back to a lazy body image",
			html: `<html><head><meta property="og:image" content="https://example.com/img/1x1.png"></head><body><article><img data-src="/uploads/body.jpg" src="data:image/gif;base64,R0lGOD"></article></body></html>`,
			page: "https://example.com/posts/1",
			body: "https://example.com/uploads/body.jpg",
		},
		{
			name: "banner path is skipped",
			html: `<html><head><meta property="og:image" content="https://example.com/banner/site.jpg"></head><body><article><img src="/uploads/body.jpg"></article></body></html>`,
			page: "https://example.com/posts/1",
			body: "https://example.com/uploads/body.jpg",
		},
		{
			name: "without meta the body image is used",
			html: `<html><body><article><img src="https://cdn.example.com/uploads/only.jpg"></article></body></html>`,
			page: "https://example.com/posts/1",
			body: "https://cdn.example.com/uploads/only.jpg",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseRSSCoverPageCandidates(tc.html, tc.page)
			if strings.Join(got.Meta, ",") != strings.Join(tc.meta, ",") {
				t.Fatalf("meta = %v, want %v", got.Meta, tc.meta)
			}
			if got.Body != tc.body {
				t.Fatalf("body = %q, want %q", got.Body, tc.body)
			}
		})
	}
}

func TestFetchRSSCoverCandidatesCapsPageAt512KB(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<html><head>")
		_, _ = io.WriteString(w, "<!--")
		for i := 0; i < 600; i++ {
			_, _ = io.WriteString(w, strings.Repeat("x", 1024))
		}
		_, _ = io.WriteString(w, "--><meta property=\"og:image\" content=\"https://example.com/uploads/late.jpg\"></head><body></body></html>")
	}))
	defer server.Close()

	got, err := FetchRSSCoverCandidates(context.Background(), server.Client(), server.URL+"/post")
	if err != nil {
		t.Fatalf("fetch cover candidates: %v", err)
	}
	if len(got.Meta) != 0 || got.Body != "" {
		t.Fatalf("content past 512KB must not be parsed, got %+v", got)
	}
	if hits.Load() != 1 {
		t.Fatalf("page requests = %d, want 1", hits.Load())
	}
}

func TestFillRSSCoversLeavesFailedPageUncheckedForRetry(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	var attempts atomic.Int32
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/post-1" {
			if attempts.Add(1) == 1 {
				http.Error(w, "busy", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/uploads/cover.jpg"></head><body></body></html>`)
			return
		}
		_, _ = io.WriteString(w, "<html><body>home</body></html>")
	}))
	defer server.Close()
	serverURL = server.URL

	feed := RSSFeed{ID: "feed:retry", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRSSArticles(ctx, []RSSArticle{{ID: "art:retry:1", FeedID: feed.ID, Title: "Post 1", Link: server.URL + "/post-1", PublishedAt: "2026-12-19T00:00:00Z", UpdatedAt: 1}}); err != nil {
		t.Fatal(err)
	}
	opts := RSSCoverOptions{Client: server.Client()}
	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	candidates, err := store.ListRSSCoverCandidates(ctx, feed.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 {
		t.Fatalf("a failed page must stay unchecked for retry, candidates = %d", len(candidates))
	}
	art, _ := store.GetRSSArticle(ctx, "art:retry:1")
	if art.HeroImage != "" {
		t.Fatalf("a failed fetch must not write a cover: %q", art.HeroImage)
	}

	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	art, _ = store.GetRSSArticle(ctx, "art:retry:1")
	if art.HeroImage != server.URL+"/uploads/cover.jpg" {
		t.Fatalf("retry cover = %q", art.HeroImage)
	}
	candidates, _ = store.ListRSSCoverCandidates(ctx, feed.ID, 0)
	if len(candidates) != 0 {
		t.Fatalf("a checked article must not be requested again, candidates = %d", len(candidates))
	}
	hitCount := attempts.Load()
	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != hitCount {
		t.Fatalf("checked article was requested again: %d -> %d", hitCount, attempts.Load())
	}
}

func TestFillRSSCoversMarksCoverlessPageCheckedWithoutRepeat(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	var pageHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/empty-page" {
			pageHits.Add(1)
		}
		_, _ = io.WriteString(w, `<html><head></head><body><p>words without any picture</p></body></html>`)
	}))
	defer server.Close()

	feed := RSSFeed{ID: "feed:coverless", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRSSArticles(ctx, []RSSArticle{{ID: "art:coverless:1", FeedID: feed.ID, Title: "No Picture", Link: server.URL + "/empty-page", PublishedAt: "2026-12-19T00:00:00Z", UpdatedAt: 1}}); err != nil {
		t.Fatal(err)
	}
	opts := RSSCoverOptions{Client: server.Client()}
	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	art, _ := store.GetRSSArticle(ctx, "art:coverless:1")
	if art.HeroImage != "" {
		t.Fatalf("cover = %q, want empty", art.HeroImage)
	}
	candidates, err := store.ListRSSCoverCandidates(ctx, feed.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 0 {
		t.Fatalf("a coverless page must be marked checked, candidates = %d", len(candidates))
	}
	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	if got := pageHits.Load(); got != 1 {
		t.Fatalf("coverless page requests = %d, want 1", got)
	}
}

func TestFillRSSCoversSkipsHomepageCoverAndUsesBodyImage(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/":
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/static/hero.jpg"></head><body></body></html>`)
		case "/post-1":
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/static/hero.jpg"></head><body><article><img src="/uploads/own.jpg"></article></body></html>`)
		default:
			_, _ = io.WriteString(w, "<html><body>ok</body></html>")
		}
	}))
	defer server.Close()
	serverURL = server.URL

	feed := RSSFeed{ID: "feed:homepage", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRSSArticles(ctx, []RSSArticle{{ID: "art:homepage:1", FeedID: feed.ID, Title: "Post", Link: server.URL + "/post-1", PublishedAt: "2026-12-19T00:00:00Z", UpdatedAt: 1}}); err != nil {
		t.Fatal(err)
	}

	if _, err := FillRSSCovers(ctx, store, feed, RSSCoverOptions{Client: server.Client()}); err != nil {
		t.Fatal(err)
	}
	art, _ := store.GetRSSArticle(ctx, "art:homepage:1")
	if art.HeroImage != server.URL+"/uploads/own.jpg" {
		t.Fatalf("cover = %q, want the body image", art.HeroImage)
	}
}

func TestFillRSSCoversSkipsSharedMajorityCoverAndUsesBodyImage(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/static/home.jpg"></head><body></body></html>`)
			return
		}
		n := strings.TrimPrefix(r.URL.Path, "/post-")
		_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/shared/cover.jpg"></head><body><article><img src="/uploads/post-`+n+`.jpg"></article></body></html>`)
	}))
	defer server.Close()
	serverURL = server.URL

	feed := RSSFeed{ID: "feed:majority", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	saveCoverArticles(t, store, feed.ID, server.URL+"/post-1", server.URL+"/post-2", server.URL+"/post-3")

	if _, err := FillRSSCovers(ctx, store, feed, RSSCoverOptions{Client: server.Client()}); err != nil {
		t.Fatal(err)
	}
	articles, err := store.ListRSSArticles(ctx, RSSArticleFilter{FeedID: feed.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, art := range articles {
		if strings.Contains(art.HeroImage, "/shared/cover.jpg") {
			t.Fatalf("shared majority image was used as a cover: %q", art.HeroImage)
		}
		if !strings.Contains(art.HeroImage, "/uploads/post-") {
			t.Fatalf("cover = %q, want the per-article body image", art.HeroImage)
		}
	}
}

func TestFillRSSCoversCapsTwentyPerFeedAndDoesNotRepeat(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	var serverURL string
	var postNames sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			_, _ = io.WriteString(w, "<html><body>home</body></html>")
			return
		}
		postNames.Store(r.URL.Path, true)
		name := strings.TrimPrefix(r.URL.Path, "/")
		_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/covers/`+name+`.jpg"></head><body></body></html>`)
	}))
	defer server.Close()
	serverURL = server.URL

	feed := RSSFeed{ID: "feed:cap", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	links := make([]string, 25)
	for i := range links {
		links[i] = fmt.Sprintf("%s/article-%02d", server.URL, i+1)
	}
	saveCoverArticles(t, store, feed.ID, links...)

	opts := RSSCoverOptions{Client: server.Client()}
	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	if count := countSyncMap(&postNames); count != 20 {
		t.Fatalf("first batch page requests = %d, want 20", count)
	}
	articles, _ := store.ListRSSArticles(ctx, RSSArticleFilter{FeedID: feed.ID})
	covered := 0
	for _, art := range articles {
		if art.HeroImage != "" {
			covered++
		}
	}
	if covered != 20 {
		t.Fatalf("covered = %d, want 20", covered)
	}
	candidates, _ := store.ListRSSCoverCandidates(ctx, feed.ID, 0)
	if len(candidates) != 5 {
		t.Fatalf("remaining candidates = %d, want 5", len(candidates))
	}

	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	if count := countSyncMap(&postNames); count != 25 {
		t.Fatalf("second batch total page requests = %d, want 25", count)
	}
	candidates, _ = store.ListRSSCoverCandidates(ctx, feed.ID, 0)
	if len(candidates) != 0 {
		t.Fatalf("remaining candidates = %d, want 0", len(candidates))
	}
	if _, err := FillRSSCovers(ctx, store, feed, opts); err != nil {
		t.Fatal(err)
	}
	if count := countSyncMap(&postNames); count != 25 {
		t.Fatalf("checked articles were requested again, total = %d", count)
	}
}

func TestFillRSSCoversReadsAtMostFourPagesAtOnce(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	var serverURL string
	var active, peak atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/" {
			_, _ = io.WriteString(w, "<html><body>home</body></html>")
			return
		}
		now := active.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
		active.Add(-1)
		name := strings.TrimPrefix(r.URL.Path, "/")
		_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="`+serverURL+`/covers/`+name+`.jpg"></head><body></body></html>`)
	}))
	defer server.Close()
	serverURL = server.URL

	feed := RSSFeed{ID: "feed:conc", FeedURL: server.URL + "/feed.xml", SiteURL: server.URL + "/", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	links := make([]string, 8)
	for i := range links {
		links[i] = fmt.Sprintf("%s/article-%02d", server.URL, i+1)
	}
	saveCoverArticles(t, store, feed.ID, links...)

	if _, err := FillRSSCovers(ctx, store, feed, RSSCoverOptions{Client: server.Client()}); err != nil {
		t.Fatal(err)
	}
	if got := peak.Load(); got > 4 || got < 2 {
		t.Fatalf("peak concurrent page reads = %d, want more than 1 and at most 4", got)
	}
}

func TestFetchFeedWithCoverFetchFillsMissingHeroImageAndSkipsRepeat(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const feedXML = `<?xml version="1.0"?><rss version="2.0"><channel><title>Cover Feed</title><link>https://cover.example/</link>
<item><title>Post One</title><link>https://cover.example/post-1</link><guid>g1</guid><pubDate>Sat, 19 Dec 2026 01:00:00 GMT</pubDate><description>Short text only.</description></item>
</channel></rss>`
	feed := RSSFeed{ID: "feed:cover", FeedURL: "https://cover.example/feed.xml", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	var articleRequests atomic.Int32
	client := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		status := http.StatusOK
		body := ""
		switch req.URL.Path {
		case "/feed.xml":
			body = feedXML
		case "/post-1":
			articleRequests.Add(1)
			body = `<html><head><meta property="og:image" content="https://cover.example/uploads/one.jpg"></head><body></body></html>`
		case "/favicon.ico":
			status = http.StatusNotFound
		default:
			body = `<html><head></head><body>site</body></html>`
		}
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}}}

	fetcher := NewRSSFetcher(store, WithHTTPClient(client), WithCoverFetch(true), WithCoverHTTPClient(client))
	if _, err := fetcher.FetchFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	articles, _ := store.ListRSSArticles(ctx, RSSArticleFilter{FeedID: feed.ID})
	if len(articles) != 1 || articles[0].HeroImage != "https://cover.example/uploads/one.jpg" {
		t.Fatalf("article cover = %+v", articles)
	}
	if got := articleRequests.Load(); got != 1 {
		t.Fatalf("article page requests = %d, want 1", got)
	}
	if _, err := fetcher.FetchFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if got := articleRequests.Load(); got != 1 {
		t.Fatalf("a later refresh requested the article page again: %d", got)
	}
}

func saveCoverArticles(t *testing.T, store *Store, feedID string, links ...string) {
	t.Helper()
	articles := make([]RSSArticle, 0, len(links))
	for i, link := range links {
		articles = append(articles, RSSArticle{
			ID:          fmt.Sprintf("art:cover:%s:%02d", feedID, i+1),
			FeedID:      feedID,
			Title:       fmt.Sprintf("Post %d", i+1),
			Link:        link,
			PublishedAt: fmt.Sprintf("2026-12-19T00:%02d:00Z", i),
			Snippet:     "snippet",
			ContentHTML: "<p>body</p>",
			UpdatedAt:   int64(i + 1),
		})
	}
	if err := store.SaveRSSArticles(context.Background(), articles); err != nil {
		t.Fatalf("save cover test articles: %v", err)
	}
}

func countSyncMap(m *sync.Map) int {
	n := 0
	m.Range(func(_, _ any) bool { n++; return true })
	return n
}

func TestStoreAddsCoverCheckedToAnOlderArticleTable(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/old-cover.sqlite"
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE rss_articles (id TEXT PRIMARY KEY, feed_id TEXT NOT NULL, title TEXT NOT NULL, link TEXT, guid TEXT, author TEXT, published_at TEXT, snippet TEXT, content_html TEXT, is_full_text INTEGER NOT NULL DEFAULT 0, hero_image TEXT, blocks_json TEXT, read INTEGER NOT NULL DEFAULT 0, read_at INTEGER NOT NULL DEFAULT 0, starred INTEGER NOT NULL DEFAULT 0, starred_at INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL)`,
		`INSERT INTO rss_articles(id,feed_id,title,link,published_at,updated_at) VALUES('art:old','feed:old','Old Empty','https://example.com/old','2026-12-01T00:00:00Z',1)`,
		`INSERT INTO rss_articles(id,feed_id,title,link,hero_image,published_at,updated_at) VALUES('art:with','feed:old','Old With Cover','https://example.com/with','https://example.com/cover.jpg','2026-12-02T00:00:00Z',2)`,
	} {
		if _, err := db.Execute(ctx, ddl); err != nil {
			t.Fatalf("%s: %v", ddl, err)
		}
	}
	db.Close()

	store, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("open older store: %v", err)
	}
	defer store.Close()

	candidates, err := store.ListRSSCoverCandidates(ctx, "feed:old", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].ArticleID != "art:old" {
		t.Fatalf("candidates = %+v, want only the empty-cover article", candidates)
	}
	if err := store.SaveRSSArticleCovers(ctx, []RSSArticleCoverUpdate{{ArticleID: "art:old", HeroImage: "https://example.com/new.jpg", Checked: true}}); err != nil {
		t.Fatal(err)
	}
	art, _ := store.GetRSSArticle(ctx, "art:old")
	if art.HeroImage != "https://example.com/new.jpg" {
		t.Fatalf("cover = %q", art.HeroImage)
	}
	candidates, _ = store.ListRSSCoverCandidates(ctx, "feed:old", 20)
	if len(candidates) != 0 {
		t.Fatalf("checked old article still queued: %+v", candidates)
	}
}
