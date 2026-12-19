package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockTransport struct {
	roundTripFunc func(req *http.Request) (*http.Response, error)
}

func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return m.roundTripFunc(req)
}

func TestCleanSnippet(t *testing.T) {
	raw := `<p>Hello <b>World</b>! &amp; welcome to &#39;Go&#39; programming.   New lines<br>and spaces.</p>`
	got := CleanSnippet(raw, "", 100)
	want := "Hello World! & welcome to 'Go' programming. New lines and spaces."
	if got != want {
		t.Fatalf("CleanSnippet got %q; want %q", got, want)
	}

	// Truncation check
	long := strings.Repeat("A", 300)
	truncated := CleanSnippet(long, "", 50)
	if len([]rune(truncated)) != 53 || !strings.HasSuffix(truncated, "...") {
		t.Fatalf("CleanSnippet should truncate to 50 runes + '...', got length %d: %q", len([]rune(truncated)), truncated)
	}

	// Entities must be decoded exactly once: a post quoting markup shows the
	// literal "&amp;" text, not the "&" it decodes to.
	quoted := CleanSnippet(`<p>A &amp;amp; B</p>`, "", 100)
	if quoted != "A &amp; B" {
		t.Fatalf("CleanSnippet must decode entities once, got %q; want %q", quoted, "A &amp; B")
	}
}

func TestParseHTMLBlocks(t *testing.T) {
	htmlContent := `
	<h1>Main Article Title</h1>
	<h2>Section Heading</h2>
	<p>This is the first introductory paragraph with a <a href="https://example.com">link</a> inside.</p>
	<blockquote>This is a memorable quote from an expert.</blockquote>
	<pre><code class="language-go">func main() {
    println("Hello, RSS!")
}</code></pre>
	<figure>
		<img src="https://example.com/figure.png" alt="Architecture diagram">
		<figcaption>Figure 1: High level architecture</figcaption>
	</figure>
	<ul>
		<li>Point number one</li>
		<li>Point number two</li>
	</ul>
	`

	blocks := ParseHTMLBlocks(htmlContent)
	if len(blocks) < 6 {
		t.Fatalf("expected at least 6 blocks, got %d", len(blocks))
	}

	// Heading 1
	if blocks[0].Type != BlockHeading || blocks[0].Level != 1 || blocks[0].Text != "Main Article Title" {
		t.Errorf("block 0: expected H1, got %+v", blocks[0])
	}
	// Heading 2
	if blocks[1].Type != BlockHeading || blocks[1].Level != 2 || blocks[1].Text != "Section Heading" {
		t.Errorf("block 1: expected H2, got %+v", blocks[1])
	}
	// Paragraph
	if blocks[2].Type != BlockParagraph || !strings.Contains(blocks[2].Text, "introductory paragraph") {
		t.Errorf("block 2: expected paragraph, got %+v", blocks[2])
	}
	// Blockquote
	if blocks[3].Type != BlockBlockquote || !strings.Contains(blocks[3].Text, "memorable quote") {
		t.Errorf("block 3: expected blockquote, got %+v", blocks[3])
	}
	// Code
	if blocks[4].Type != BlockCode || blocks[4].Language != "go" || !strings.Contains(blocks[4].Text, "println") {
		t.Errorf("block 4: expected code with lang 'go', got %+v", blocks[4])
	}
	// Figure image with caption
	if blocks[5].Type != BlockImage || blocks[5].URL != "https://example.com/figure.png" || blocks[5].Caption != "Figure 1: High level architecture" {
		t.Errorf("block 5: expected image with caption, got %+v", blocks[5])
	}

	// Verify all blocks have stable hashes
	for i, b := range blocks {
		if b.Hash == "" {
			t.Errorf("block %d hash is empty", i)
		}
	}
}

func TestParseHTMLBlocksPlainTextFallback(t *testing.T) {
	plain := "First paragraph text.\n\nSecond paragraph text."
	blocks := ParseHTMLBlocks(plain)
	if len(blocks) != 2 {
		t.Fatalf("expected 2 paragraph blocks, got %d", len(blocks))
	}
	if blocks[0].Text != "First paragraph text." || blocks[1].Text != "Second paragraph text." {
		t.Fatalf("unexpected blocks text: %+v", blocks)
	}
}

// sspai's pages ship each body picture with its address already absolute in
// src, and repeat the untransformed original in data-original. The NetNewsWire
// order reads data-original first, so the block URL is the original the page
// holds, not the transformed src. The transformed twin is the same picture at
// another size.
func TestParseHTMLBlocksKeepsAnAlreadyResolvedPicture(t *testing.T) {
	const src = "https://cdnfile.sspai.com/2026/11/25/article/059192f3eea37fdaf3a0519800f48d8d.jpeg?imageView2/2/w/1120/q/90/interlace/1/ignore-error/1"
	const original = "https://cdnfile.sspai.com/2026/11/25/article/059192f3eea37fdaf3a0519800f48d8d.jpeg"
	content := `<figure><img src="` + src + `" data-original="` + original + `" alt="AI 原始草图（上） vs Keynote 最终成品图（下）对比"><figcaption>AI 原始草图（上） vs Keynote 最终成品图（下）对比</figcaption></figure>`

	blocks := ParseHTMLBlocks(content)
	var images []ArticleBlock
	for _, b := range blocks {
		if b.Type == BlockImage {
			images = append(images, b)
		}
	}
	if len(images) != 1 {
		t.Fatalf("got %d image blocks, want 1: %+v", len(images), blocks)
	}
	if images[0].URL != original {
		t.Fatalf("image URL = %q, want data-original %q by NetNewsWire's order", images[0].URL, original)
	}
	if images[0].Caption == "" {
		t.Fatalf("image lost its caption: %+v", images[0])
	}
}

// blockImageURLs collects the picture blocks' addresses in body order.
func blockImageURLs(blocks []ArticleBlock) []string {
	var urls []string
	for _, b := range blocks {
		if b.Type == BlockImage {
			urls = append(urls, b.URL)
		}
	}
	return urls
}

// A feed body that carries its own HTML keeps the picture its lazy loader
// points at, in NetNewsWire's order: data-lazy-srcset, data-srcset,
// data-lazy-src, data-src, data-original, srcset, then src. Each case drops
// the winning attribute, so the next in the order must win.
func TestParseHTMLBlocksImageAttributeOrder(t *testing.T) {
	lazySrcset := `data-lazy-srcset="https://cdn.example.com/lazy-400.jpg 400w, https://cdn.example.com/lazy-1600.jpg 1600w"`
	dataSrcset := `data-srcset="https://cdn.example.com/ds-400.jpg 400w, https://cdn.example.com/ds-1600.jpg 1600w"`
	lazySrc := `data-lazy-src="https://cdn.example.com/lazy-src.jpg"`
	dataSrc := `data-src="https://cdn.example.com/data-src.jpg"`
	original := `data-original="https://cdn.example.com/original.jpg"`
	srcset := `srcset="https://cdn.example.com/ss-400.jpg 400w, https://cdn.example.com/ss-1600.jpg 1600w"`
	src := `src="https://cdn.example.com/plain-src.jpg"`
	join := func(attrs ...string) string { return "<img " + strings.Join(attrs, " ") + ` alt="order">` }

	cases := []struct {
		name   string
		markup string
		want   string
	}{
		{"every attribute present", join(lazySrcset, dataSrcset, lazySrc, dataSrc, original, srcset, src), "https://cdn.example.com/lazy-1600.jpg"},
		{"no data-lazy-srcset", join(dataSrcset, lazySrc, dataSrc, original, srcset, src), "https://cdn.example.com/ds-1600.jpg"},
		{"no lazy srcset", join(lazySrc, dataSrc, original, srcset, src), "https://cdn.example.com/lazy-src.jpg"},
		{"no data-lazy-src", join(dataSrc, original, srcset, src), "https://cdn.example.com/data-src.jpg"},
		{"no data-src", join(original, srcset, src), "https://cdn.example.com/original.jpg"},
		{"no lazy source", join(srcset, src), "https://cdn.example.com/ss-1600.jpg"},
		{"src alone", join(src), "https://cdn.example.com/plain-src.jpg"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			urls := blockImageURLs(ParseHTMLBlocks(tc.markup))
			if len(urls) != 1 || urls[0] != tc.want {
				t.Fatalf("image URLs = %v, want [%q]", urls, tc.want)
			}
		})
	}
}

// The srcset choice is shared with the extractor: the narrowest candidate at
// least 1200w wide, else the widest.
func TestParseHTMLBlocksImageSrcsetPick(t *testing.T) {
	cases := []struct {
		name   string
		markup string
		want   string
	}{
		{
			"narrowest at least 1200w",
			`<img src="https://cdn.example.com/fallback.jpg" srcset="https://cdn.example.com/a-400.jpg 400w, https://cdn.example.com/a-1200.jpg 1200w, https://cdn.example.com/a-2000.jpg 2000w" alt="wide">`,
			"https://cdn.example.com/a-1200.jpg",
		},
		{
			"none reaches 1200w takes the widest",
			`<img src="https://cdn.example.com/fallback.jpg" srcset="https://cdn.example.com/a-400.jpg 400w, https://cdn.example.com/a-800.jpg 800w" alt="wide">`,
			"https://cdn.example.com/a-800.jpg",
		},
		{
			"relative lazy source resolves against the article base",
			`<img src="/placeholder.gif" data-src="/media/photo.jpg" alt="relative">`,
			"https://example.com/media/photo.jpg",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks := ParseHTMLBlocksWithBase(tc.markup, "https://example.com/post/1")
			urls := blockImageURLs(blocks)
			if len(urls) != 1 || urls[0] != tc.want {
				t.Fatalf("image URLs = %v, want [%q]", urls, tc.want)
			}
		})
	}
}

// A 1x1 tracking pixel makes no image block, whatever carries it; a real
// lazy source under a pixel src still shows, and a photo under a tracking-
// looking path is a photo.
func TestParseHTMLBlocksTrackingPixelsRemoved(t *testing.T) {
	cases := []struct {
		name   string
		markup string
		want   []string
	}{
		{"1x1 gif by name", `<img src="https://example.com/1x1.gif" alt="track">`, nil},
		{"1x1 png by name", `<img src="https://example.com/1x1.png" width="1" height="1" alt="track">`, nil},
		{"relative pixel", `<img src="/pixel.gif" alt="track">`, nil},
		{"declared 1x1", `<img src="https://example.com/beacon" width="1" height="1" alt="track">`, nil},
		{"pixel inside a paragraph", `<p><img src="https://example.com/1x1.gif" alt="track"></p>`, nil},
		{"real lazy source under a pixel src", `<img src="https://example.com/1x1.gif" data-src="https://example.com/real.jpg" alt="real">`, []string{"https://example.com/real.jpg"}},
		{"photo under a track path", `<img src="https://example.com/track/cover.jpg" alt="cover">`, []string{"https://example.com/track/cover.jpg"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			urls := blockImageURLs(ParseHTMLBlocks(tc.markup))
			if len(urls) != len(tc.want) {
				t.Fatalf("image URLs = %v, want %v", urls, tc.want)
			}
			for i := range tc.want {
				if urls[i] != tc.want[i] {
					t.Fatalf("image URLs = %v, want %v", urls, tc.want)
				}
			}
		})
	}
}

// The feed body and the extracted page read the same picture from the same
// markup, through the one shared rule.
func TestFeedAndExtractedImagesPickTheSameSource(t *testing.T) {
	markup := `<img src="/placeholder.gif" data-src="https://cdn.example.com/real.jpg" alt="real">`
	if urls := blockImageURLs(ParseHTMLBlocks(markup)); len(urls) != 1 || urls[0] != "https://cdn.example.com/real.jpg" {
		t.Fatalf("feed image URLs = %v, want the lazy source", urls)
	}
	root := parseMercuryFragment(t, markup)
	convertLazyLoadedImages(root)
	images := mercuryElementDescendants(root, "img")
	if len(images) != 1 || attrOf(images[0], "src") != "https://cdn.example.com/real.jpg" {
		t.Fatalf("extracted image src = %q, want the same lazy source", attrOf(firstMercuryNode(t, root, "img"), "src"))
	}

	pixelRoot := parseMercuryFragment(t, `<img src="https://example.com/1x1.gif" alt="track">`)
	convertLazyLoadedImages(pixelRoot)
	if images := mercuryElementDescendants(pixelRoot, "img"); len(images) != 0 {
		t.Fatalf("extracted page kept %d tracking-pixel images, want none", len(images))
	}
}

func TestExtractHeroImage(t *testing.T) {
	html := `<p>Intro text</p><img src="https://example.com/lead.jpg" alt="lead"><p>More text</p>`
	got := ExtractHeroImage(html)
	if got != "https://example.com/lead.jpg" {
		t.Fatalf("ExtractHeroImage got %q; want https://example.com/lead.jpg", got)
	}
	lazy := `<img src="https://static.lancdn.com/landian/public/images/loading.webp" data-src="https://img.lancdn.com/landian/2026/12/156157.avif" alt="real">`
	if got := ExtractHeroImage(lazy); got != "https://img.lancdn.com/landian/2026/12/156157.avif" {
		t.Fatalf("ExtractHeroImage(lazy) = %q, want data-src AVIF URL", got)
	}
}

func TestExtractFullTextSuccess(t *testing.T) {
	richHTML := `<!DOCTYPE html>
<html>
<head><title>Full Tech Article</title></head>
<body>
<article>
	<h1>In-depth Deep Dive into Modern Systems</h1>
	<p>This is a comprehensive article containing thorough technical analysis and detailed descriptions designed to satisfy the readability threshold cleanly and reliably.</p>
	<p>Second paragraph expanding on architecture, scalability patterns, decoupled synchronization models, and zero-downtime database upgrades.</p>
	<img src="https://example.com/diagram.png" alt="Architecture">
</article>
</body>
</html>`

	client := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
					Body:       io.NopCloser(strings.NewReader(richHTML)),
				}, nil
			},
		},
	}

	result, err := ExtractFullText(
		context.Background(),
		client,
		"https://example.com/article/1",
		"<p>Fallback summary</p>",
		"Fallback summary",
	)

	if err != nil {
		t.Fatalf("ExtractFullText returned unexpected error: %v", err)
	}
	if !result.IsFullText {
		t.Fatalf("IsFullText should be true on successful extraction")
	}
	if len(result.Blocks) == 0 {
		t.Fatalf("blocks should not be empty")
	}
	if !strings.Contains(result.ContentHTML, "comprehensive article") {
		t.Fatalf("ContentHTML missing expected extracted text: %s", result.ContentHTML)
	}
	if result.BaseURL != "https://example.com/article/1" {
		t.Fatalf("BaseURL = %q", result.BaseURL)
	}
}

func TestExtractFullTextFailureDegradation(t *testing.T) {
	// Mock HTTP client returning 404 Not Found
	client404 := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Status:     "404 Not Found",
					Body:       io.NopCloser(strings.NewReader("Not Found")),
				}, nil
			},
		},
	}

	fallbackHTML := "<p>This is the original feed summary description.</p>"
	fallbackSnippet := "This is the original feed summary description."

	degraded, err := ExtractFullText(
		context.Background(),
		client404,
		"https://example.com/article/missing",
		fallbackHTML,
		fallbackSnippet,
	)

	// Invariant: Extraction failure MUST NOT return fatal error (smooth degradation)
	if err != nil {
		t.Fatalf("expected nil error on degradation, got: %v", err)
	}
	if degraded.IsFullText {
		t.Fatalf("IsFullText must be false on degradation")
	}
	if degraded.ContentHTML != fallbackHTML {
		t.Fatalf("ContentHTML should be fallbackHTML, got: %s", degraded.ContentHTML)
	}
	if len(degraded.Blocks) != 1 || degraded.Blocks[0].Text != fallbackSnippet {
		t.Fatalf("blocks should degrade to fallback summary block, got: %+v", degraded.Blocks)
	}

	// Also verify network error degradation
	clientNetErr := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return nil, errors.New("dial tcp: connection refused")
			},
		},
	}

	failedFetch, errNet := ExtractFullText(
		context.Background(),
		clientNetErr,
		"https://example.com/article/down",
		fallbackHTML,
		fallbackSnippet,
	)
	if errNet != nil {
		t.Fatalf("expected nil error on network failure degradation, got: %v", errNet)
	}
	if failedFetch.IsFullText {
		t.Fatalf("IsFullText must be false on network failure")
	}
}

func TestExtractFullTextAntiHotlink403(t *testing.T) {
	client403 := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Status:     "403 Forbidden",
					Body:       io.NopCloser(strings.NewReader("Cloudflare WAF / Anti-hotlink 403 Forbidden")),
				}, nil
			},
		},
	}

	fallbackHTML := "<p>Feed summary for 403 hotlink article.</p>"
	fallbackSnippet := "Feed summary for 403 hotlink article."

	blocked, err := ExtractFullText(
		context.Background(),
		client403,
		"https://anti-hotlink.example.com/post/1",
		fallbackHTML,
		fallbackSnippet,
	)

	if err != nil {
		t.Fatalf("unexpected error on 403 anti-hotlink: %v", err)
	}
	if blocked.IsFullText {
		t.Fatalf("IsFullText should be false on 403 anti-hotlink")
	}
	if blocked.ContentHTML != fallbackHTML {
		t.Fatalf("ContentHTML = %q, want %q", blocked.ContentHTML, fallbackHTML)
	}
	if len(blocked.Blocks) != 1 || blocked.Blocks[0].Text != fallbackSnippet {
		t.Fatalf("blocks should hold fallback snippet, got: %+v", blocked.Blocks)
	}
}

func TestExtractFullTextMalformedTruncatedHTML(t *testing.T) {
	truncated := `<!DOCTYPE html><html><head><title>Truncated</title></head><body><article><h1>Broken</h1><p>Cut off mid-stream <div class="unclosed`
	client := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     http.Header{"Content-Type": []string{"text/html"}},
					Body:       io.NopCloser(strings.NewReader(truncated)),
				}, nil
			},
		},
	}

	fallbackHTML := "<p>Truncated article fallback summary.</p>"
	fallbackSnippet := "Truncated article fallback summary."

	truncatedResult, err := ExtractFullText(
		context.Background(),
		client,
		"https://example.com/truncated",
		fallbackHTML,
		fallbackSnippet,
	)

	if err != nil {
		t.Fatalf("malformed truncated HTML must not cause error: %v", err)
	}
	if truncatedResult.IsFullText {
		t.Fatalf("IsFullText should be false for insufficient truncated text")
	}
	if len(truncatedResult.Blocks) == 0 {
		t.Fatalf("blocks should not be empty")
	}
	if !strings.Contains(truncatedResult.ContentHTML, "Truncated article fallback summary") {
		t.Fatalf("ContentHTML missing fallback: %s", truncatedResult.ContentHTML)
	}
}

func TestExtractFullTextTimeoutResponse(t *testing.T) {
	clientTimeout := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return nil, context.DeadlineExceeded
			},
		},
	}

	fallbackHTML := "<p>Timeout fallback content</p>"
	fallbackSnippet := "Timeout fallback content"

	timedOut, err := ExtractFullText(
		context.Background(),
		clientTimeout,
		"https://slow.example.com/timeout",
		fallbackHTML,
		fallbackSnippet,
	)

	if err != nil {
		t.Fatalf("expected nil error on timeout degradation, got: %v", err)
	}
	if timedOut.IsFullText {
		t.Fatalf("IsFullText must be false on timeout")
	}
	if len(timedOut.Blocks) == 0 || timedOut.Blocks[0].Text != fallbackSnippet {
		t.Fatalf("expected degraded blocks on timeout, got: %+v", timedOut.Blocks)
	}
}

func TestExtractFullTextEmptyAndShortText(t *testing.T) {
	// 1. Completely empty article body
	emptyHTML := `<html><body><article></article></body></html>`
	clientEmpty := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(emptyHTML)),
				}, nil
			},
		},
	}

	empty, err1 := ExtractFullText(
		context.Background(),
		clientEmpty,
		"https://example.com/empty",
		"<p>Fallback</p>",
		"Fallback",
	)
	if err1 != nil || empty.IsFullText {
		t.Fatalf("empty HTML should degrade with nil error: err=%v, IsFullText=%v", err1, empty.IsFullText)
	}

	// 2. Short text below 100 runes (e.g. paywall stub "Please subscribe to read the full article.")
	shortHTML := `<html><body><article><h1>Subscribers Only</h1><p>Please log in or subscribe to read the full article.</p></article></body></html>`
	clientShort := &http.Client{
		Transport: &mockTransport{
			roundTripFunc: func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(shortHTML)),
				}, nil
			},
		},
	}

	short, err2 := ExtractFullText(
		context.Background(),
		clientShort,
		"https://example.com/paywall",
		"<p>Fallback</p>",
		"Fallback",
	)
	if err2 != nil || short.IsFullText {
		t.Fatalf("short paywall text should degrade with nil error: err=%v, IsFullText=%v", err2, short.IsFullText)
	}
}

// The reader's gate counts characters, not bytes: a 69 character Chinese post
// is 207 bytes long and still too short to stand in for the feed's own body.
func TestExtractFullTextCountsCharactersNotBytes(t *testing.T) {
	page := readMercuryFixture(t, "short-chinese-post.html")
	client := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
			Body:       io.NopCloser(strings.NewReader(page)),
		}, nil
	}}}

	result, err := ExtractFullText(context.Background(), client, "https://tiny.example/note", "<p>只有摘要。</p>", "只有摘要。")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsFullText {
		t.Fatalf("a 69 character page was taken as full text; the gate counted bytes")
	}
	if result.ContentHTML != "<p>只有摘要。</p>" {
		t.Fatalf("content = %q, want the feed's own body kept", result.ContentHTML)
	}
}
