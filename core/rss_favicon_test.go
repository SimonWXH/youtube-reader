package core

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// png1x1 is a valid tiny PNG signature and enough bytes to be recognized as
// an image; the icon is never decoded in this package.
var png1x1 = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func TestDiscoverFaviconPrefersDeclaredIconAndResolvesRelative(t *testing.T) {
	var requested []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.Path)
		switch r.URL.Path {
		case "/blog/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><html><head>
<link rel="icon" href="/assets/favicon-32.png" sizes="32x32">
<link rel="apple-touch-icon" href="/assets/apple-icon.png" sizes="180x180">
</head><body></body></html>`)
		case "/assets/apple-icon.png", "/assets/favicon-32.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	got := DiscoverFaviconURL(context.Background(), ts.Client(), ts.URL+"/blog/")
	want := ts.URL + "/assets/apple-icon.png"
	if got != want {
		t.Fatalf("DiscoverFaviconURL = %q, want the declared apple touch icon %q", got, want)
	}
	for _, path := range requested {
		if path == "/favicon.ico" {
			t.Fatalf("a declared icon must not fall back to /favicon.ico: %v", requested)
		}
	}
}

func TestDiscoverFaviconFallsBackToRootFaviconIco(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<!doctype html><html><head><title>No link</title></head></html>`)
		case "/favicon.ico":
			w.Header().Set("Content-Type", "image/x-icon")
			_, _ = w.Write([]byte("\x00\x00\x01\x00\x01\x00\x01\x00\x01\x00"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	got := DiscoverFaviconURL(context.Background(), ts.Client(), ts.URL+"/")
	if want := ts.URL + "/favicon.ico"; got != want {
		t.Fatalf("DiscoverFaviconURL = %q, want %q", got, want)
	}
}

func TestDiscoverFaviconRejectsNonImageResponses(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Not an icon</title></channel></rss>`)
	}))
	defer ts.Close()

	if got := DiscoverFaviconURL(context.Background(), ts.Client(), ts.URL); got != "" {
		t.Fatalf("DiscoverFaviconURL = %q, want empty for a feed response", got)
	}
}

func TestFetchFeedStoresSiteFavicon(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel>
<title>Icon Blog</title><link>`+ts.URL+`/</link><description>d</description>
<item><title>One</title><link>`+ts.URL+`/post/1</link><guid>one</guid><description>hello</description></item>
</channel></rss>`)
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><link rel="icon" href="/site-icon.png"></head></html>`)
		case "/site-icon.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	feed := RSSFeed{ID: "feed:icon", FeedURL: ts.URL + "/feed.xml", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	fetcher := NewRSSFetcher(store, WithHTTPClient(ts.Client()), WithExtractFullText(false))
	if _, err := fetcher.FetchFeed(ctx, feed); err != nil {
		t.Fatalf("FetchFeed: %v", err)
	}
	stored, err := store.GetRSSFeed(ctx, feed.ID)
	if err != nil || stored == nil {
		t.Fatalf("read stored feed: %v", err)
	}
	if want := ts.URL + "/site-icon.png"; stored.AvatarURL != want {
		t.Fatalf("AvatarURL = %q, want site favicon %q", stored.AvatarURL, want)
	}
}

func TestFetchFeedFallsBackToFeedImageWhenNoFavicon(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel>
<title>Photo Blog</title><link>`+ts.URL+`/</link><description>d</description>
<image><url>`+ts.URL+`/feed-logo.png</url><title>Photo Blog</title><link>`+ts.URL+`/</link></image>
<item><title>One</title><link>`+ts.URL+`/post/1</link><guid>one</guid><description>hello</description></item>
</channel></rss>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	feed := RSSFeed{ID: "feed:photo", FeedURL: ts.URL + "/feed.xml", UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	fetcher := NewRSSFetcher(store, WithHTTPClient(ts.Client()), WithExtractFullText(false))
	if _, err := fetcher.FetchFeed(ctx, feed); err != nil {
		t.Fatalf("FetchFeed: %v", err)
	}
	stored, err := store.GetRSSFeed(ctx, feed.ID)
	if err != nil || stored == nil {
		t.Fatalf("read stored feed: %v", err)
	}
	if want := ts.URL + "/feed-logo.png"; stored.AvatarURL != want {
		t.Fatalf("AvatarURL = %q, want feed image fallback %q", stored.AvatarURL, want)
	}
}

func TestResolveRSSSourceIncludesSiteFavicon(t *testing.T) {
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel>
<title>Resolved Icon</title><link>`+ts.URL+`/</link><description>d</description>
<item><title>One</title><link>`+ts.URL+`/post/1</link></item></channel></rss>`)
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><link rel="shortcut icon" href="/fav.png"></head></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	res, err := ResolveRSSSource(context.Background(), ts.Client(), ts.URL+"/feed.xml")
	if err != nil {
		t.Fatalf("ResolveRSSSource: %v", err)
	}
	if want := ts.URL + "/fav.png"; res.Feed.AvatarURL != want {
		t.Fatalf("Feed.AvatarURL = %q, want %q", res.Feed.AvatarURL, want)
	}
	if !strings.HasPrefix(res.Feed.FeedURL, ts.URL) {
		t.Fatalf("unexpected feed URL %q", res.Feed.FeedURL)
	}
}
