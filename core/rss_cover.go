package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	xhtml "golang.org/x/net/html"
)

// Cover extraction for RSS articles whose feed carried no image. A page is
// read once, limited to MaxRSSCoverBodyBytes, and its declared image is taken
// in the order og:image, twitter:image, then the best body image. Site-wide
// art (the homepage's own og:image, one address shared by most of a feed's
// articles, or a path named logo/banner/social/placeholder) is skipped.
const (
	DefaultRSSCoverMaxPerFeed  = 20
	DefaultRSSCoverConcurrency = 4
	MaxRSSCoverBodyBytes       = 512 * 1024
	DefaultRSSCoverTimeout     = 10 * time.Second

	// RSSCoverUserAgent is a desktop browser user agent: some sites serve
	// their social metadata only to browsers, and the feed's own reader UA
	// gets a thin page on those.
	RSSCoverUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var defaultRSSCoverHTTPClient = &http.Client{Timeout: DefaultRSSCoverTimeout}

// RSSCoverCandidates is what one article page offers as its cover, in
// preference order: accepted, non-site-wide meta images first, then the body
// image if the page has one.
type RSSCoverCandidates struct {
	Meta []string
	Body string
}

// RSSCoverOptions configures one cover check run.
type RSSCoverOptions struct {
	Client      *http.Client
	MaxPerFeed  int
	Concurrency int
}

func (o RSSCoverOptions) maxPerFeed() int {
	if o.MaxPerFeed > 0 {
		return o.MaxPerFeed
	}
	return DefaultRSSCoverMaxPerFeed
}

func (o RSSCoverOptions) concurrency() int {
	if o.Concurrency > 0 {
		return o.Concurrency
	}
	return DefaultRSSCoverConcurrency
}

func (o RSSCoverOptions) client() *http.Client {
	if o.Client != nil {
		return o.Client
	}
	return defaultRSSCoverHTTPClient
}

// FillRSSCovers checks one capped batch of a feed's cover-less articles and
// writes the definitive results back. A fetch that fails leaves cover_checked
// at zero so a later refresh retries it; a successful page with no usable
// cover is marked checked so it is not requested again.
func FillRSSCovers(ctx context.Context, store *Store, feed RSSFeed, opts RSSCoverOptions) (int, error) {
	candidates, err := store.ListRSSCoverCandidates(ctx, feed.ID, opts.maxPerFeed())
	if err != nil {
		return 0, err
	}
	return fillRSSCoverCandidates(ctx, store, feed, candidates, opts)
}

// BackfillRSSCovers checks every cover-less article of one feed, in batches of
// MaxPerFeed. It is the old-library path and runs once per launch; failures
// stay unchecked for the next launch or refresh.
func BackfillRSSCovers(ctx context.Context, store *Store, feed RSSFeed, opts RSSCoverOptions) (int, error) {
	candidates, err := store.ListRSSCoverCandidates(ctx, feed.ID, 0)
	if err != nil || len(candidates) == 0 {
		return 0, err
	}
	homepageOG := fetchRSSCoverHomepageOG(ctx, feed, opts)
	batchSize := opts.maxPerFeed()
	total := 0
	for start := 0; start < len(candidates); start += batchSize {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		end := min(start+batchSize, len(candidates))
		checked, err := fillRSSCoverBatch(ctx, store, candidates[start:end], opts, homepageOG)
		total += checked
		if err != nil {
			return total, err
		}
		// A batch where every page failed means the network or site is down;
		// stop this feed's backlog and leave it to a later launch or refresh.
		if checked == 0 {
			break
		}
	}
	return total, nil
}

func fillRSSCoverCandidates(ctx context.Context, store *Store, feed RSSFeed, candidates []RSSCoverCandidate, opts RSSCoverOptions) (int, error) {
	if len(candidates) == 0 {
		return 0, nil
	}
	homepageOG := fetchRSSCoverHomepageOG(ctx, feed, opts)
	return fillRSSCoverBatch(ctx, store, candidates, opts, homepageOG)
}

func fillRSSCoverBatch(ctx context.Context, store *Store, candidates []RSSCoverCandidate, opts RSSCoverOptions, homepageOG string) (int, error) {
	type outcome struct {
		candidates RSSCoverCandidates
		err        error
	}
	results := make([]outcome, len(candidates))
	client := opts.client()
	sem := make(chan struct{}, opts.concurrency())
	var wg sync.WaitGroup
	for i, candidate := range candidates {
		wg.Add(1)
		go func(idx int, link string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[idx].err = ctx.Err()
				return
			}
			defer func() { <-sem }()
			cands, err := FetchRSSCoverCandidates(ctx, client, link)
			results[idx] = outcome{candidates: cands, err: err}
		}(i, candidate.Link)
	}
	wg.Wait()

	// Count the first meta candidate across successful pages of this batch:
	// one address shared by most of a feed's articles is its site-wide art,
	// not a per-article cover.
	counts := make(map[string]int)
	metaTotal := 0
	for _, r := range results {
		if r.err != nil || len(r.candidates.Meta) == 0 {
			continue
		}
		metaTotal++
		if id := rssCoverURLIdentity(r.candidates.Meta[0]); id != "" {
			counts[id]++
		}
	}
	majority := make(map[string]bool)
	if metaTotal >= 2 {
		for id, n := range counts {
			if n >= 2 && n*2 > metaTotal {
				majority[id] = true
			}
		}
	}

	usable := func(raw string) string {
		if raw == "" || !mercuryAcceptLeadImageURL(raw) || rssCoverURLIsGeneric(raw) {
			return ""
		}
		id := rssCoverURLIdentity(raw)
		if id == "" || (homepageOG != "" && id == homepageOG) || majority[id] {
			return ""
		}
		return raw
	}

	updates := make([]RSSArticleCoverUpdate, 0, len(candidates))
	for i, candidate := range candidates {
		r := results[i]
		if r.err != nil {
			// Transient failure: leave cover_checked at zero so the next
			// refresh or launch retries this article.
			continue
		}
		chosen := ""
		for _, meta := range r.candidates.Meta {
			if u := usable(meta); u != "" {
				chosen = u
				break
			}
		}
		if chosen == "" {
			chosen = usable(r.candidates.Body)
		}
		updates = append(updates, RSSArticleCoverUpdate{
			ArticleID: candidate.ArticleID,
			HeroImage: chosen,
			Checked:   true,
		})
	}
	if len(updates) > 0 {
		if err := store.SaveRSSArticleCovers(ctx, updates); err != nil {
			return 0, err
		}
	}
	return len(updates), nil
}

// FetchRSSCoverCandidates reads one article page and reports its cover
// candidates. A non-2xx response or network failure is an error so the article
// is retried later; a successful HTML page with no candidates is a definitive
// answer.
func FetchRSSCoverCandidates(ctx context.Context, client *http.Client, pageURL string) (RSSCoverCandidates, error) {
	pageHTML, finalURL, err := fetchRSSCoverPage(ctx, client, pageURL)
	if err != nil {
		return RSSCoverCandidates{}, err
	}
	return parseRSSCoverPageCandidates(pageHTML, finalURL), nil
}

func fetchRSSCoverPage(ctx context.Context, client *http.Client, pageURL string) (string, string, error) {
	trimmed := strings.TrimSpace(pageURL)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", "", fmt.Errorf("cover page URL is not http(s): %q", pageURL)
	}
	if client == nil {
		client = defaultRSSCoverHTTPClient
	}
	requestCtx, cancel := context.WithTimeout(ctx, DefaultRSSCoverTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, trimmed, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", RSSCoverUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,zh-CN;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	finalURL := trimmed
	if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.String() != "" {
		finalURL = resp.Request.URL.String()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", finalURL, fmt.Errorf("cover page %s: HTTP %s", trimmed, resp.Status)
	}
	if isRSSCoverBinaryContentType(resp.Header.Get("Content-Type")) {
		return "", finalURL, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxRSSCoverBodyBytes))
	if err != nil {
		return "", finalURL, err
	}
	return string(body), finalURL, nil
}

func isRSSCoverBinaryContentType(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if ct == "" {
		return false
	}
	return strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "audio/") ||
		strings.HasPrefix(ct, "video/") || ct == "application/pdf" ||
		ct == "application/octet-stream"
}

func parseRSSCoverPageCandidates(pageHTML, pageURL string) RSSCoverCandidates {
	out := RSSCoverCandidates{}
	if strings.TrimSpace(pageHTML) == "" {
		return out
	}
	document, err := xhtml.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return out
	}
	base := mercuryBaseURL(document, pageURL)
	convertLazyLoadedImages(document)
	og, twitter := rssCoverMetaImages(document, base)
	seen := make(map[string]bool)
	add := func(list []string) {
		for _, raw := range list {
			if seen[raw] || !mercuryAcceptLeadImageURL(raw) || rssCoverURLIsGeneric(raw) {
				continue
			}
			seen[raw] = true
			out.Meta = append(out.Meta, raw)
		}
	}
	add(og)
	add(twitter)

	bodyNode := mercuryFirstElement(document, "body")
	if bodyNode == nil {
		bodyNode = document
	}
	// The body image selector scores the page's own img nodes, so make their
	// addresses absolute first; relative ones would otherwise be rejected by
	// the URL filter.
	makeMercuryLinksAbsolute(bodyNode, base)
	if picked := leadImageFromContent(bodyNode); picked != "" {
		resolved := absolutizeMercuryURL(base, picked)
		if mercuryAcceptLeadImageURL(resolved) && !rssCoverURLIsGeneric(resolved) {
			out.Body = resolved
		}
	}
	return out
}

// rssCoverMetaImages returns the page's resolved og:image and twitter:image
// declarations in document order, without the placeholder filter, so callers
// can either compare a homepage's own image or filter an article's.
func rssCoverMetaImages(document *xhtml.Node, base *url.URL) (og []string, twitter []string) {
	for _, meta := range mercuryElementDescendants(document, "meta") {
		key := strings.ToLower(strings.TrimSpace(firstNonEmpty(
			attrOf(meta, "property"), attrOf(meta, "name"), attrOf(meta, "itemprop"),
		)))
		content := strings.TrimSpace(attrOf(meta, "content"))
		if key == "" || content == "" {
			continue
		}
		resolved := absolutizeMercuryURL(base, content)
		if resolved == "" {
			continue
		}
		switch key {
		case "og:image", "og:image:url", "og:image:secure_url":
			og = append(og, resolved)
		case "twitter:image", "twitter:image:src":
			twitter = append(twitter, resolved)
		}
	}
	return og, twitter
}

func fetchRSSCoverHomepageOG(ctx context.Context, feed RSSFeed, opts RSSCoverOptions) string {
	siteURL := rssCoverSiteURL(feed)
	if siteURL == "" {
		return ""
	}
	og, err := fetchRSSCoverSiteOG(ctx, opts.client(), siteURL)
	if err != nil {
		return ""
	}
	return og
}

func fetchRSSCoverSiteOG(ctx context.Context, client *http.Client, siteURL string) (string, error) {
	pageHTML, finalURL, err := fetchRSSCoverPage(ctx, client, siteURL)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(pageHTML) == "" {
		return "", nil
	}
	document, err := xhtml.Parse(strings.NewReader(pageHTML))
	if err != nil {
		return "", err
	}
	base := mercuryBaseURL(document, finalURL)
	og, twitter := rssCoverMetaImages(document, base)
	for _, list := range [][]string{og, twitter} {
		for _, raw := range list {
			if !mercuryAcceptLeadImageURL(raw) {
				continue
			}
			if id := rssCoverURLIdentity(raw); id != "" {
				return id, nil
			}
		}
	}
	return "", nil
}

func rssCoverSiteURL(feed RSSFeed) string {
	if site := strings.TrimSpace(feed.SiteURL); site != "" {
		return site
	}
	parsed, err := url.Parse(strings.TrimSpace(feed.FeedURL))
	if err != nil || parsed.Host == "" {
		return ""
	}
	scheme := parsed.Scheme
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	return scheme + "://" + parsed.Host + "/"
}

// rssCoverURLIsGeneric rejects a URL whose path names site-wide art rather
// than an article image.
func rssCoverURLIsGeneric(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return true
	}
	path := strings.ToLower(parsed.Path)
	for _, token := range []string{"logo", "banner", "social", "placeholder"} {
		if strings.Contains(path, token) {
			return true
		}
	}
	return false
}

// rssCoverURLIdentity compares two image addresses ignoring scheme and host
// case, so http and https or an upper-case host still match.
func rssCoverURLIdentity(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Host) + parsed.EscapedPath() + "?" + parsed.RawQuery
}
