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
// src, and repeat the untransformed original in data-original, the attribute a
// lazy loader would read. The blocks keep the src the page resolved: the picture
// is never described by the lazy twin alone, so nothing has to be swapped out
// before it can be shown.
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
	if images[0].URL != src {
		t.Fatalf("image URL = %q, want the page's own src %q", images[0].URL, src)
	}
	if images[0].Caption == "" {
		t.Fatalf("image lost its caption: %+v", images[0])
	}
}

func TestExtractHeroImage(t *testing.T) {
	html := `<p>Intro text</p><img src="https://example.com/lead.jpg" alt="lead"><p>More text</p>`
	got := ExtractHeroImage(html)
	if got != "https://example.com/lead.jpg" {
		t.Fatalf("ExtractHeroImage got %q; want https://example.com/lead.jpg", got)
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
