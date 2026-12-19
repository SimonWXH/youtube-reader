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
		case "/fav.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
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

func TestDiscoverFaviconPrefersPNGOverICOAndFallsBackToOGImage(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tie":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head>
<link rel="icon" href="/favicon.ico">
<link rel="icon" type="image/png" href="/favicon.png">
</head></html>`)
		case "/favicon.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		case "/dead":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head>
<link rel="apple-touch-icon" href="/missing-apple.png">
<link rel="icon" type="image/png" href="/live-icon.png">
</head></html>`)
		case "/live-icon.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		case "/og":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="/cover.png"></head></html>`)
		case "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	if got := DiscoverDirectFaviconURL(context.Background(), ts.Client(), ts.URL+"/tie"); got != ts.URL+"/favicon.png" {
		t.Fatalf("tie = %q, want %q", got, ts.URL+"/favicon.png")
	}
	if got := DiscoverDirectFaviconURL(context.Background(), ts.Client(), ts.URL+"/dead"); got != ts.URL+"/live-icon.png" {
		t.Fatalf("dead declaration = %q, want fallback %q", got, ts.URL+"/live-icon.png")
	}
	ogServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/og":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="/cover.png"></head></html>`)
		case "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ogServer.Close()
	if got := DiscoverDirectFaviconURL(context.Background(), ogServer.Client(), ogServer.URL+"/og"); got != ogServer.URL+"/cover.png" {
		t.Fatalf("og = %q, want %q", got, ogServer.URL+"/cover.png")
	}
}

func TestDiscoverFaviconProbesMultipleRootPaths(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head></head></html>`)
		case "/apple-touch-icon.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	if got := DiscoverDirectFaviconURL(context.Background(), ts.Client(), ts.URL+"/"); got != ts.URL+"/apple-touch-icon.png" {
		t.Fatalf("root multi-probe = %q, want %q", got, ts.URL+"/apple-touch-icon.png")
	}
}

func TestDiscoverFallbackFaviconUsesDuckDuckGoAndSkipsLocalHosts(t *testing.T) {
	if got := DiscoverFallbackFaviconURL(context.Background(), http.DefaultClient, "http://127.0.0.1:8080/"); got != "" {
		t.Fatalf("loopback fallback = %q, want empty", got)
	}
	if got := DiscoverFallbackFaviconURL(context.Background(), http.DefaultClient, "http://localhost:3000/"); got != "" {
		t.Fatalf("localhost fallback = %q, want empty", got)
	}

	client := &http.Client{Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == "https://icons.duckduckgo.com/ip3/example.com.ico" {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(strings.NewReader(string(png1x1))),
				Request:    req,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	})}
	got := DiscoverFaviconURL(context.Background(), client, "https://example.com/")
	if want := "https://icons.duckduckgo.com/ip3/example.com.ico"; got != want {
		t.Fatalf("fallback = %q, want %q", got, want)
	}
}

func TestFetchFeedDiscoversFaviconOn304WhenMissing(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.WriteHeader(http.StatusNotModified)
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><link rel="icon" href="/icon.png"></head></html>`)
		case "/icon.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	feed := RSSFeed{ID: "feed:304", FeedURL: ts.URL + "/feed.xml", SiteURL: ts.URL + "/", ETag: `"v1"`, UpdatedAt: time.Now().UnixMilli()}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	fetcher := NewRSSFetcher(store, WithHTTPClient(ts.Client()), WithExtractFullText(false))
	res, err := fetcher.FetchFeed(ctx, feed)
	if err != nil || !res.NotModified {
		t.Fatalf("FetchFeed 304 = %+v, %v", res, err)
	}
	stored, _ := store.GetRSSFeed(ctx, feed.ID)
	if stored == nil || stored.AvatarURL != ts.URL+"/icon.png" {
		t.Fatalf("AvatarURL after 304 = %+v, want %s", stored, ts.URL+"/icon.png")
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
