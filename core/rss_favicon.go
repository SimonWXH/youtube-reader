package core

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	faviconPageBytes = 512 * 1024
	faviconProbeTime = 8 * time.Second
)

var faviconRootCandidates = []string{
	"/apple-touch-icon.png",
	"/apple-touch-icon-precomposed.png",
	"/favicon.png",
	"/favicon.svg",
	"/favicon.ico",
}

// DiscoverFaviconURL finds a site's icon by probing the site directly first
// (HTML link declarations, og:image, and common root icon paths) and falling
// back to third-party favicon services when direct discovery finds nothing.
// It returns "" when no usable icon is found.
func DiscoverFaviconURL(ctx context.Context, client *http.Client, pageURL string) string {
	if found := DiscoverDirectFaviconURL(ctx, client, pageURL); found != "" {
		return found
	}
	return DiscoverFallbackFaviconURL(ctx, client, pageURL)
}

// DiscoverDirectFaviconURL probes only the site itself for an icon: HTML
// <link rel> declarations (apple-touch-icon, icon, shortcut icon, mask-icon),
// social preview metadata (og:image, twitter:image), and common root paths.
func DiscoverDirectFaviconURL(ctx context.Context, client *http.Client, pageURL string) string {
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
	req.Header.Set("User-Agent", DefaultImageUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")

	base := data.pageURL
	var htmlCandidates []string
	ogFallback := ""
	resp, err := client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.Request != nil && resp.Request.URL != nil {
			base = resp.Request.URL.String()
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			contentType := strings.ToLower(resp.Header.Get("Content-Type"))
			if contentType == "" || strings.Contains(contentType, "html") {
				doc, parseErr := goquery.NewDocumentFromReader(io.LimitReader(resp.Body, faviconPageBytes))
				if parseErr == nil {
					htmlCandidates = faviconCandidatesFromDocument(doc, base)
					ogFallback = metaImageFromDocument(doc, base)
				}
			}
		}
	}

	seen := make(map[string]bool, len(htmlCandidates)+len(faviconRootCandidates))
	for _, candidate := range htmlCandidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		if isUsableFavicon(ctx, client, candidate) {
			return candidate
		}
	}

	root, ok := faviconRootURL(base)
	if !ok {
		root, ok = faviconRootURL(data.pageURL)
	}
	if ok {
		for _, path := range faviconRootCandidates {
			candidate := root + path
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			if isUsableFavicon(ctx, client, candidate) {
				return candidate
			}
		}
	}
	if ogFallback != "" && !seen[ogFallback] && isUsableFavicon(ctx, client, ogFallback) {
		return ogFallback
	}
	return ""
}

// DiscoverFallbackFaviconURL probes public favicon services for a site's host
// after direct probing and any RSS feed image both failed. Local/loopback hosts
// are skipped so tests and intranet sites never leak hostnames to third parties.
func DiscoverFallbackFaviconURL(ctx context.Context, client *http.Client, pageURL string) string {
	host := faviconFallbackHost(pageURL)
	if host == "" {
		return ""
	}
	if client == nil {
		client = &http.Client{Timeout: faviconProbeTime}
	}
	escaped := url.QueryEscape(host)
	candidates := []string{
		"https://icons.duckduckgo.com/ip3/" + url.PathEscape(host) + ".ico",
		"https://www.google.com/s2/favicons?domain=" + escaped + "&sz=128",
	}
	for _, candidate := range candidates {
		if isUsableFavicon(ctx, client, candidate) {
			return candidate
		}
	}
	return ""
}

func faviconFallbackHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		return ""
	}
	return host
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

// faviconCandidatesFromDocument returns declared icon hrefs sorted by score
// descending so callers can skip dead 404 declarations and keep the best live
// icon.
func faviconCandidatesFromDocument(doc *goquery.Document, base string) []string {
	if doc == nil {
		return nil
	}
	type scored struct {
		url   string
		score int
		order int
	}
	var list []scored
	order := 0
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
		resolved := resolveAssetURL(base, href)
		if resolved == "" || !isHTTPURL(resolved) {
			return
		}
		score += faviconFormatBonus(resolved, s.AttrOr("type", ""))
		list = append(list, scored{url: resolved, score: score, order: order})
		order++
	})
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].order < list[j].order
	})
	out := make([]string, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, item := range list {
		if !seen[item.url] {
			seen[item.url] = true
			out = append(out, item.url)
		}
	}
	return out
}

func metaImageFromDocument(doc *goquery.Document, base string) string {
	if doc == nil {
		return ""
	}
	selectors := []string{
		`meta[property="og:image"]`,
		`meta[property="og:image:url"]`,
		`meta[name="twitter:image"]`,
		`meta[name="twitter:image:src"]`,
	}
	for _, sel := range selectors {
		raw := strings.TrimSpace(doc.Find(sel).First().AttrOr("content", ""))
		if raw == "" {
			continue
		}
		resolved := resolveAssetURL(base, raw)
		if resolved != "" && isHTTPURL(resolved) {
			return resolved
		}
	}
	return ""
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
	for _, token := range tokens {
		if token == "mask-icon" {
			return 30
		}
	}
	return 0
}

func faviconFormatBonus(resolvedURL, mimeType string) int {
	mt := strings.ToLower(mimeType)
	if strings.Contains(mt, "svg") || strings.Contains(mt, "png") || strings.Contains(mt, "webp") {
		return 2
	}
	u, err := url.Parse(resolvedURL)
	if err != nil {
		return 0
	}
	path := strings.ToLower(u.Path)
	switch {
	case strings.HasSuffix(path, ".png"),
		strings.HasSuffix(path, ".svg"),
		strings.HasSuffix(path, ".webp"),
		strings.HasSuffix(path, ".jpg"),
		strings.HasSuffix(path, ".jpeg"),
		strings.HasSuffix(path, ".gif"):
		return 2
	default:
		return 0
	}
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
	req.Header.Set("User-Agent", DefaultImageUserAgent)
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/svg+xml,image/*,*/*;q=0.5")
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
