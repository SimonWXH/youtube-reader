package core

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	faviconPageBytes = 512 * 1024
	faviconProbeTime = 8 * time.Second
)

// DiscoverFaviconURL finds a site's icon: the largest icon declared in the
// page's <link rel="icon"> family, otherwise the conventional /favicon.ico at
// the site root. It returns "" when the page is unreachable or declares no
// usable icon. Errors are deliberately swallowed by callers: a missing icon
// must never fail a feed fetch.
func DiscoverFaviconURL(ctx context.Context, client *http.Client, pageURL string) string {
	data, ok := faviconPageSource(pageURL)
	if !ok {
		return ""
	}
	if client == nil {
		client = &http.Client{Timeout: faviconProbeTime}
	}

	reqCtx, cancel := context.WithTimeout(ctx, faviconProbeTime)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, data.pageURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", DefaultRSSUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")

	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	base := data.pageURL
	if resp.Request != nil && resp.Request.URL != nil {
		base = resp.Request.URL.String()
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		if contentType == "" || strings.Contains(contentType, "html") {
			doc, parseErr := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, faviconPageBytes))
			if parseErr == nil {
				if found := faviconFromDocument(doc, base); found != "" {
					return found
				}
			}
		}
	}

	root, ok := faviconRootURL(base)
	if !ok {
		return ""
	}
	candidate := root + "/favicon.ico"
	if isUsableFavicon(ctx, client, candidate) {
		return candidate
	}
	return ""
}

type faviconPage struct {
	pageURL string
}

// faviconPageSource picks the HTML page to inspect: the feed's site URL when
// it names one, otherwise the origin of the feed URL.
func faviconPageSource(pageURL string) (faviconPage, bool) {
	pageURL = strings.TrimSpace(pageURL)
	if pageURL == "" {
		return faviconPage{}, false
	}
	u, err := url.Parse(pageURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return faviconPage{}, false
	}
	return faviconPage{pageURL: pageURL}, true
}

// faviconFromDocument returns the best declared icon href, resolved against
// base. Apple touch icons are preferred for their square, high-resolution
// artwork; ordinary icon rel values follow in document order.
func faviconFromDocument(doc *goquery.Document, base string) string {
	if doc == nil {
		return ""
	}
	best := ""
	bestScore := 0
	doc.Find("link[rel]").Each(func(_ int, s *goquery.Selection) {
		rel, _ := s.Attr("rel")
		href, _ := s.Attr("href")
		href = strings.TrimSpace(href)
		if rel == "" || href == "" {
			return
		}
		score := faviconRelScore(rel)
		if score == 0 {
			return
		}
		if sizes, ok := s.Attr("sizes"); ok {
			score += faviconSizesBonus(sizes)
		}
		if score > bestScore {
			resolved := resolveAssetURL(base, href)
			if resolved != "" && isHTTPURL(resolved) {
				best = resolved
				bestScore = score
			}
		}
	})
	return best
}

func faviconRelScore(rel string) int {
	tokens := strings.Fields(strings.ToLower(rel))
	for _, token := range tokens {
		switch token {
		case "apple-touch-icon", "apple-touch-icon-precomposed":
			return 100
		}
	}
	for _, token := range tokens {
		if token == "icon" {
			return 50
		}
	}
	return 0
}

func faviconSizesBonus(sizes string) int {
	sizes = strings.ToLower(strings.TrimSpace(sizes))
	if strings.Contains(sizes, "any") {
		return 20
	}
	best := 0
	for _, field := range strings.Fields(sizes) {
		parts := strings.SplitN(field, "x", 2)
		if len(parts) != 2 {
			continue
		}
		w, werr := strconv.Atoi(parts[0])
		h, herr := strconv.Atoi(parts[1])
		if werr == nil && herr == nil && w > 0 && h > 0 && w*h > best {
			best = w * h
		}
	}
	switch {
	case best >= 512*512:
		return 16
	case best >= 180*180:
		return 12
	case best >= 64*64:
		return 8
	case best >= 32*32:
		return 4
	default:
		return 0
	}
}

// faviconRootURL returns scheme://host for pageURL.
func faviconRootURL(pageURL string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return u.Scheme + "://" + u.Host, true
}

// faviconOriginPage picks the page to scan for a feed: its site URL, or the
// feed URL's origin when no site URL is known.
func faviconOriginPage(feedURL, siteURL string) string {
	if s := strings.TrimSpace(siteURL); s != "" {
		return s
	}
	root, ok := faviconRootURL(feedURL)
	if !ok {
		return ""
	}
	return root + "/"
}

// isUsableFavicon probes candidate and reports whether it returns an image.
// A feed server often answers every path with its XML; requiring image bytes
// or an image content type keeps that from being cached as the site's icon.
func isUsableFavicon(ctx context.Context, client *http.Client, candidate string) bool {
	reqCtx, cancel := context.WithTimeout(ctx, faviconProbeTime)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, candidate, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", DefaultRSSUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/svg+xml,image/*,*/*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(resp.Body, head)
	return looksLikeImage(head[:n], resp.Header.Get("Content-Type"))
}

func looksLikeImage(head []byte, contentType string) bool {
	trimmed := bytes.TrimSpace(head)
	for len(trimmed) > 0 && trimmed[0] == '\xef' {
		trimmed = trimmed[min(len(trimmed), 3):]
	}
	switch {
	case bytes.HasPrefix(trimmed, []byte("\x00\x00\x01\x00")),
		bytes.HasPrefix(trimmed, []byte("\x89PNG\r\n\x1a\n")),
		bytes.HasPrefix(trimmed, []byte("GIF87a")),
		bytes.HasPrefix(trimmed, []byte("GIF89a")),
		bytes.HasPrefix(trimmed, []byte{0xff, 0xd8, 0xff}),
		bytes.HasPrefix(trimmed, []byte("RIFF")) && bytes.Contains(trimmed[:min(len(trimmed), 16)], []byte("WEBP")):
		return true
	}
	lower := strings.ToLower(string(trimmed[:min(len(trimmed), 512)]))
	if strings.Contains(lower, "<svg") {
		return true
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	return strings.HasPrefix(mediaType, "image/") && len(head) > 0
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
