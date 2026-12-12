package core

// Fixture and rule tests for the local Mercury extraction engine. Each test
// names the report section it pins; the fixtures in testdata/mercury are page
// shapes a reader meets in the wild: a blog post wrapped in navigation, a
// Chinese hentry page with lazy images and a base href, a documentation page
// with lists and tables, a paywall stub, and a print view whose body sits in a
// container the candidate blacklist matches.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
)

func readMercuryFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "mercury", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(raw)
}

func parseMercuryFragment(t *testing.T, markup string) *xhtml.Node {
	t.Helper()
	document, err := xhtml.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatalf("parse %q: %v", markup, err)
	}
	body := mercuryFirstElement(document, "body")
	if body == nil {
		t.Fatalf("no body in %q", markup)
	}
	return body
}

func firstMercuryNode(t *testing.T, root *xhtml.Node, tag string) *xhtml.Node {
	t.Helper()
	node := mercuryFirstElement(root, tag)
	if node == nil {
		t.Fatalf("no <%s> in the fragment", tag)
	}
	return node
}

// ---------------------------------------------------------------------------
// Candidate selection (report section 3.1, checklist item 5)
// ---------------------------------------------------------------------------

func TestMercuryParagraphScoringThresholds(t *testing.T) {
	// Report 3.1: a paragraph scores nothing under 25 characters, otherwise 1
	// plus a comma each plus the length bonus, minus 1 for a trailing colon.
	cases := []struct {
		name string
		text string
		want float64
	}{
		{"24 characters is nothing", strings.Repeat("a", 24), 0},
		{"25 characters starts at 1", strings.Repeat("a", 25), 1},
		{"two commas add two", strings.Repeat("a", 8) + ", " + strings.Repeat("b", 8) + ", " + strings.Repeat("c", 5), 3},
		{"a trailing colon subtracts one", strings.Repeat("a", 22) + ":", 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			paragraph := firstMercuryNode(t, parseMercuryFragment(t, "<p>"+testCase.text+"</p>"), "p")
			if got := mercuryScoreParagraph(paragraph); got != testCase.want {
				t.Fatalf("mercuryScoreParagraph(%d characters) = %v, want %v", utf8.RuneCountInString(testCase.text), got, testCase.want)
			}
		})
	}
}

func TestMercuryScoreLengthCurve(t *testing.T) {
	// Report 3.1: min(max(chars/50 - 2, 0), 3) for p/pre, min(max(chars/50 -
	// 1.25, 0), 3) otherwise.
	cases := []struct {
		length int
		tag    string
		want   float64
	}{
		{100, "p", 0},
		{150, "p", 1},
		{150, "div", 1.75},
		{400, "p", 3},
		{400, "div", 3},
		{10, "p", 0},
	}
	for _, testCase := range cases {
		if got := mercuryScoreLength(testCase.length, testCase.tag); got != testCase.want {
			t.Fatalf("mercuryScoreLength(%d, %q) = %v, want %v", testCase.length, testCase.tag, got, testCase.want)
		}
	}
}

func TestMercuryNodeWeights(t *testing.T) {
	// Report 3.1: div scores 5, th -5, blockquote 3, address -3.
	cases := []struct {
		markup string
		tag    string
		want   float64
	}{
		{"<div>x</div>", "div", 5},
		{"<table><tr><th>x</th></tr></table>", "th", -5},
		{"<blockquote>x</blockquote>", "blockquote", 3},
		{"<address>x</address>", "address", -3},
	}
	for _, testCase := range cases {
		node := firstMercuryNode(t, parseMercuryFragment(t, testCase.markup), testCase.tag)
		if got := mercuryScoreNode(node); got != testCase.want {
			t.Fatalf("mercuryScoreNode(<%s>) = %v, want %v", testCase.tag, got, testCase.want)
		}
	}
}

func TestMercuryHintWeights(t *testing.T) {
	// Report 3.1: an id or class hint moves a node by 25, a photo-ish class by 10.
	cases := map[string]float64{
		`<div id="content">x</div>`:       25,
		`<div class="sidebar">x</div>`:    -25,
		`<div class="hero photo">x</div>`: 10,
	}
	for markup, want := range cases {
		node := elementChildren(parseMercuryFragment(t, markup))[0]
		if got := mercuryNodeWeight(node); got != want {
			t.Fatalf("mercuryNodeWeight(%s) = %v, want %v", markup, got, want)
		}
	}
}

func TestMercuryHNewsBonus(t *testing.T) {
	// Report 3.1: the hNews parent selectors add 80 to the marked container.
	markup := `<div class="hentry"><h1 class="entry-title">T</h1>
<div class="entry-content"><p>The body text is long enough to be scored as prose, with commas, clauses, and a little length to spare.</p></div></div>`
	document, err := xhtml.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	scores := make(map[*xhtml.Node]float64, 8)
	scorer := &mercuryScorer{scores: scores, weightNodes: true}
	scorer.scoreContent(document)

	var hentry *xhtml.Node
	for _, node := range mercuryFindAll(document, ".hentry") {
		hentry = node
	}
	if hentry == nil {
		t.Fatal("no .hentry node")
	}
	if score := scores[hentry]; score < 80 {
		t.Fatalf(".hentry score = %v, want the 80 point hNews bonus at least", score)
	}
}

func TestMercuryStripUnlikelyCandidates(t *testing.T) {
	// Report 3.1: a blacklisted id or class is removed unless the same string
	// also matches the whitelist, and anchors are left alone.
	root := parseMercuryFragment(t, `<div>
<div class="sidebar widget-area">Recent posts</div>
<div class="post-content">The article body</div>
<a class="share-link" href="/share">Share</a>
</div>`)
	stripUnlikelyCandidates(root)
	if got := mercuryFindAll(root, ".widget-area"); len(got) != 0 {
		t.Fatalf("kept the blacklisted sidebar")
	}
	if got := mercuryFindAll(root, ".post-content"); len(got) != 1 {
		t.Fatalf("removed a node whose class also matches the whitelist")
	}
	if got := mercuryFindAll(root, "a"); len(got) != 1 {
		t.Fatalf("removed the anchor")
	}
}

func TestMercuryFirstAttemptStripsUnlikelyCandidates(t *testing.T) {
	// Report 3.1: the first attempt removes blacklisted containers, and only the
	// graded fallback reads the page with that pass off, so the first attempt
	// must see less text than the last.
	page := readMercuryFixture(t, "print-view-extra.html")
	parse := func() *xhtml.Node {
		document, err := xhtml.Parse(strings.NewReader(page))
		if err != nil {
			t.Fatal(err)
		}
		return document
	}
	withStrip, _ := extractBestNode(parse(), mercuryExtractionOptions{stripUnlikelyCandidates: true, weightNodes: true, cleanConditionally: true})
	withoutStrip, _ := extractBestNode(parse(), mercuryExtractionOptions{stripUnlikelyCandidates: false, weightNodes: true, cleanConditionally: true})
	stripped := utf8.RuneCountInString(textOf(withStrip))
	unfiltered := utf8.RuneCountInString(textOf(withoutStrip))
	if stripped >= unfiltered {
		t.Fatalf("first attempt kept %d characters and the unfiltered one %d; the strip pass did not run", stripped, unfiltered)
	}
}

func TestMercuryTopCandidateFallsBackToBody(t *testing.T) {
	// Report 3.1: with no scored node the body is the candidate.
	document, err := xhtml.Parse(strings.NewReader("<html><body><span>hi</span></body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	candidate := mercuryTopCandidate(document, map[*xhtml.Node]float64{})
	if candidate == nil || candidate.Data != "body" {
		t.Fatalf("candidate = %+v, want the body", candidate)
	}
}

func TestMercuryMergeSiblings(t *testing.T) {
	// Report 3.1: scored siblings are folded in above max(10, topScore*0.25),
	// and a shorter paragraph joins when it is link free and ends like a
	// sentence. A link-heavy sibling stays out.
	markup := `<div id="wrapper">
<div id="content"><p>` + strings.Repeat("Body sentence, with commas, that scores well. ", 4) + `</p></div>
<p>The follow-up paragraph is long enough that its length beats the threshold on its own, carrying the argument into a second block.</p>
<div class="links"><a href="/a">one</a> <a href="/b">two</a> <a href="/c">three</a></div>
</div>`
	document, err := xhtml.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	scores := make(map[*xhtml.Node]float64, 8)
	scorer := &mercuryScorer{scores: scores, weightNodes: true}
	scorer.scoreContent(document)
	candidate := mercuryFindAll(document, "#content")[0]
	merged := mercuryMergeSiblings(candidate, 40, scores)

	text := textOf(merged)
	if !strings.Contains(text, "Body sentence") {
		t.Fatalf("merged text lost the candidate: %q", text)
	}
	if !strings.Contains(text, "The follow-up paragraph") {
		t.Fatalf("merged text lost the scored paragraph sibling: %q", text)
	}
	if strings.Contains(text, "three") {
		t.Fatalf("merged text kept a link-heavy sibling: %q", text)
	}
}

// ---------------------------------------------------------------------------
// Cleaning (report section 3.2, checklist item 6)
// ---------------------------------------------------------------------------

func TestMercuryImageRules(t *testing.T) {
	// Report 3.2: an image below 10 px on either axis is dropped, a missing
	// dimension counts as 20, the height attribute is removed, and a spacer
	// address is dropped.
	markup := `<div>
<img src="/tiny.gif" width="8" height="8" alt="tiny">
<img src="/ok.png" width="640" height="480" alt="ok">
<img src="/no-dims.png" alt="no dims">
<img src="/assets/spacer.gif" width="600" height="400" alt="spacer">
</div>`
	root := parseMercuryFragment(t, markup)
	cleanMercuryImages(root)
	images := mercuryElementDescendants(root, "img")
	if len(images) != 2 {
		t.Fatalf("kept %d images, want the two real ones: %s", len(images), renderNodeHTML(root))
	}
	if altOf := attrOf(images[0], "alt"); altOf != "ok" {
		t.Fatalf("first kept image = %q, want the 640x480 one", altOf)
	}
	if attrOf(images[0], "width") != "640" || attrOf(images[0], "height") != "" {
		t.Fatalf("kept image width=%q height=%q, want width kept and height removed", attrOf(images[0], "width"), attrOf(images[0], "height"))
	}
}

func TestMercuryHOneNormalization(t *testing.T) {
	// Report 3.2: fewer than three H1s are removed, three or more become H2.
	twoHOnes := parseMercuryFragment(t, `<div><h1>One</h1><p>text</p><h1>Two</h1></div>`)
	normalizeMercuryHOnes(twoHOnes)
	if got := mercuryElementDescendants(twoHOnes, "h1"); len(got) != 0 {
		t.Fatalf("kept %d H1s, want none", len(got))
	}
	if got := mercuryElementDescendants(twoHOnes, "h2"); len(got) != 0 {
		t.Fatalf("turned %d H1s into H2s, want them removed", len(got))
	}

	threeHOnes := parseMercuryFragment(t, `<div><h1>One</h1><h1>Two</h1><h1>Three</h1></div>`)
	normalizeMercuryHOnes(threeHOnes)
	if got := mercuryElementDescendants(threeHOnes, "h1"); len(got) != 0 {
		t.Fatalf("kept %d H1s, want them renamed", len(got))
	}
	if got := mercuryElementDescendants(threeHOnes, "h2"); len(got) != 3 {
		t.Fatalf("got %d H2s, want 3", len(got))
	}
}

func TestMercuryHeaderCleaning(t *testing.T) {
	// Report 3.2: a subheading before the first paragraph, one equal to the
	// title, and one with a negative class weight are all removed.
	markup := `<div>
<h2 id="intro">Before the first paragraph</h2>
<p>The first paragraph arrives here and is long enough to count as prose, with commas and clauses.</p>
<h2 id="dup">The One Title</h2>
<h2 id="share">Share this</h2>
<h2 id="keep">A real section</h2>
</div>`
	root := parseMercuryFragment(t, markup)
	cleanMercuryHeaders(root, "The One Title")
	headings := mercuryElementDescendants(root, "h2")
	if len(headings) != 1 || textOf(headings[0]) != "A real section" {
		t.Fatalf("kept headings = %q, want only the real section", textOf(root))
	}
}

func TestMercuryConditionalCleanup(t *testing.T) {
	// Report 3.2: a negative score removes a node, a short text-only node is
	// dropped, a link-heavy div is dropped, and a link-free list stays.
	markup := `<div id="article">
<p>The article introduction is long enough to be scored as prose, with commas, clauses, and detail.</p>
<div class="advert"><p>A sponsored paragraph with enough commas, and clauses, and asides, and numbers, and names, and claims, and footnotes, and captions, and prices, and dates, and links, to survive the content test on its own.</p></div>
<div class="nav-links"><a href="/a">Alpha</a> <a href="/b">Beta</a></div>
<ul><li>First point, with detail.</li><li>Second point, with detail.</li><li>Third point, with detail.</li></ul>
</div>`
	root := parseMercuryFragment(t, markup)
	article := mercuryFindAll(root, "#article")[0]
	cleanMercuryConditionally(article, map[*xhtml.Node]float64{})
	if got := mercuryFindAll(root, ".advert"); len(got) != 0 {
		t.Fatalf("kept the negative-weight advert node")
	}
	if got := mercuryElementDescendants(root, "ul"); len(got) != 1 {
		t.Fatalf("dropped the article's list: %s", renderNodeHTML(article))
	}
}

func TestMercuryAttributeWhitelist(t *testing.T) {
	// Report 3.2: only src, srcset, sizes, type, href, class, id, alt, width and
	// height survive; author styling and event handlers do not.
	root := parseMercuryFragment(t, `<a class="link" id="l1" href="/x" style="color:red" align="left" onclick="steal()" data-x="1">text</a>`)
	cleanMercuryAttributes(root)
	anchor := firstMercuryNode(t, root, "a")
	if attrOf(anchor, "style") != "" || attrOf(anchor, "align") != "" || attrOf(anchor, "onclick") != "" || attrOf(anchor, "data-x") != "" {
		t.Fatalf("kept a disallowed attribute: %s", renderNodeHTML(anchor))
	}
	if attrOf(anchor, "href") != "/x" || attrOf(anchor, "class") != "link" || attrOf(anchor, "id") != "l1" {
		t.Fatalf("dropped an allowed attribute: %s", renderNodeHTML(anchor))
	}
}

// ---------------------------------------------------------------------------
// Links and images (report sections 4.1 and 4.2, checklist items 7 and 8)
// ---------------------------------------------------------------------------

func TestMercuryLinksAreAbsolute(t *testing.T) {
	// Report 4.1: href and src resolve against <base href>, srcset candidates are
	// resolved and deduplicated, fragments stay fragments, and an already
	// absolute address is untouched.
	baseDocument, err := xhtml.Parse(strings.NewReader(`<html><head><base href="https://example.com/blog/post/"></head><body></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	base := mercuryBaseURL(baseDocument, "https://example.com/ignored")
	root := parseMercuryFragment(t, `<div>
<a href="next">next</a>
<a href="#section">anchor</a>
<a href="https://elsewhere.example/x">elsewhere</a>
<img src="images/a.png" srcset="images/a.png 1x, https://cdn.example.com/a@2x.png 2x, images/a.png 2x" alt="a">
</div>`)
	makeMercuryLinksAbsolute(root, base)

	if got := attrOf(mercuryFindAll(root, "a")[0], "href"); got != "https://example.com/blog/post/next" {
		t.Fatalf("relative href = %q", got)
	}
	if got := attrOf(mercuryFindAll(root, "a")[1], "href"); got != "#section" {
		t.Fatalf("fragment href = %q, want it left alone", got)
	}
	if got := attrOf(mercuryFindAll(root, "a")[2], "href"); got != "https://elsewhere.example/x" {
		t.Fatalf("absolute href = %q", got)
	}
	if got := attrOf(firstMercuryNode(t, root, "img"), "src"); got != "https://example.com/blog/post/images/a.png" {
		t.Fatalf("relative src = %q", got)
	}
	wantSrcset := "https://example.com/blog/post/images/a.png 1x, https://cdn.example.com/a@2x.png 2x"
	if got := attrOf(firstMercuryNode(t, root, "img"), "srcset"); got != wantSrcset {
		t.Fatalf("srcset = %q, want deduplicated %q", got, wantSrcset)
	}
}

func TestMercuryLazyImageConversion(t *testing.T) {
	// Report 4.1, NetNewsWire's order: a lazy srcset is reduced to its one
	// candidate in src and kept in full in srcset, a lazy source replaces a
	// placeholder src, JSON values are unwrapped, and <picture> children are
	// left alone.
	root := parseMercuryFragment(t, `<div>
<img data-src="https://cdn.example.com/lazy.jpg?w=900" alt="lazy">
<img src="/placeholder.gif" data-srcset="https://cdn.example.com/lazy-560.jpg 560w, https://cdn.example.com/lazy-1120.jpg 1120w" alt="srcset">
<img src="/placeholder.gif" data-original='{"src": "https://cdn.example.com/json.jpg"}' alt="json">
<picture><source srcset="https://cdn.example.com/wide.webp"><img src="https://cdn.example.com/picture.jpg" data-src="https://cdn.example.com/wrong.jpg" alt="picture"></picture>
</div>`)
	convertLazyLoadedImages(root)
	images := mercuryElementDescendants(root, "img")

	if got := attrOf(images[0], "src"); got != "https://cdn.example.com/lazy.jpg?w=900" {
		t.Fatalf("data-src image = %q", got)
	}
	if got := attrOf(images[1], "src"); got != "https://cdn.example.com/lazy-1120.jpg" {
		t.Fatalf("data-srcset image src = %q, want its picked candidate", got)
	}
	wantSrcset := "https://cdn.example.com/lazy-560.jpg 560w, https://cdn.example.com/lazy-1120.jpg 1120w"
	if got := attrOf(images[1], "srcset"); got != wantSrcset {
		t.Fatalf("data-srcset image srcset = %q, want %q", got, wantSrcset)
	}
	if got := attrOf(images[2], "src"); got != "https://cdn.example.com/json.jpg" {
		t.Fatalf("JSON lazy value = %q", got)
	}
	if got := attrOf(images[3], "src"); got != "https://cdn.example.com/picture.jpg" {
		t.Fatalf("picture image src = %q, want the picture's own src kept", got)
	}
}

func TestMercurySrcsetPick(t *testing.T) {
	// Report 4.1: the narrowest width at least 1200, else the widest, else the
	// largest density with a bare candidate counting as 1x.
	cases := map[string]string{
		"https://cdn.example.com/a-560.jpg 560w, https://cdn.example.com/a-1200.jpg 1200w, https://cdn.example.com/a-1600.jpg 1600w": "https://cdn.example.com/a-1200.jpg",
		"https://cdn.example.com/a-560.jpg 560w, https://cdn.example.com/a-1120.jpg 1120w":                                           "https://cdn.example.com/a-1120.jpg",
		"https://cdn.example.com/a.jpg 1x, https://cdn.example.com/a@2x.jpg 2x":                                                      "https://cdn.example.com/a@2x.jpg",
		"https://cdn.example.com/a.jpg": "https://cdn.example.com/a.jpg",
	}
	for srcset, want := range cases {
		if got := mercuryPickSrcsetCandidate(srcset); got != want {
			t.Fatalf("mercuryPickSrcsetCandidate(%q) = %q, want %q", srcset, got, want)
		}
	}
}

func TestMercuryLeadImageAddressRules(t *testing.T) {
	// Report 4.2: a lead image is plain HTTP(S) with a host, is not an SVG, a
	// placeholder, a tracking address, an avatar or a badge host.
	rejected := []string{
		"data:image/png;base64,AAAA",
		"https://cdn.example.com/logo.svg",
		"https://cdn.example.com/blank.gif",
		"https://cdn.example.com/1x1.png",
		"https://cdn.example.com/track?id=42",
		"https://gravatar.com/avatar/abc.png",
		"https://secure.gravatar.com/avatar/abc.png",
		"https://www.google-analytics.com/collect",
		"/media/local.jpg",
	}
	for _, address := range rejected {
		if mercuryAcceptLeadImageURL(address) {
			t.Fatalf("accepted %q as a lead image", address)
		}
	}
	for _, address := range []string{
		"https://cdn.example.com/2026/11/photo.jpg",
		"http://cdn.example.com/2026/11/photo.png",
	} {
		if !mercuryAcceptLeadImageURL(address) {
			t.Fatalf("rejected %q as a lead image", address)
		}
	}
}

func TestMercuryLeadImageFromBody(t *testing.T) {
	// Report 3.3: body images are scored by context, and a figure caption plus a
	// headline-sized picture beats a small icon.
	markup := `<div>
<p>The article introduction is prose, long enough to be scored, with commas of its own.</p>
<p><img src="https://cdn.example.com/assets/icon.png" width="32" height="32" alt=""></p>
<figure><img src="https://cdn.example.com/2026/11/photo.jpg" width="1200" alt="The picture"><figcaption>The picture</figcaption></figure>
</div>`
	root := parseMercuryFragment(t, markup)
	cleanMercuryContent(root, nil, "https://example.com/post", "", mercuryExtractionOptions{cleanConditionally: true}, map[*xhtml.Node]float64{})
	if got := leadImageFromContent(root); got != "https://cdn.example.com/2026/11/photo.jpg" {
		t.Fatalf("lead image = %q, want the figure picture", got)
	}
}

func TestMercuryEmbedKeepList(t *testing.T) {
	// Report 3.2 and 4.1: a video embed and an iframe on the article's own host
	// survive; an ad iframe is stripped.
	root := parseMercuryFragment(t, `<div>
<iframe src="https://www.youtube.com/embed/abc"></iframe>
<iframe src="https://example.com/widgets/chart"></iframe>
<iframe src="https://ads.example.net/frame"></iframe>
</div>`)
	markMercuryKeep(root, "https://example.com/post")
	stripMercuryJunkTags(root)
	frames := mercuryElementDescendants(root, "iframe")
	if len(frames) != 2 {
		t.Fatalf("kept %d iframes, want the video and the own-host embed", len(frames))
	}
}

// ---------------------------------------------------------------------------
// Metadata (report section 3.3)
// ---------------------------------------------------------------------------

func TestMercuryDateParsing(t *testing.T) {
	// Report 3.3: epoch milliseconds and seconds convert directly, ISO and
	// slash forms parse, and an invalid date is no date.
	cases := map[string]string{
		"1763429400000":             "2025-11-18T01:30:00Z",
		"1763429400":                "2025-11-18T01:30:00Z",
		"2026-11-18T09:30:00+08:00": "2026-11-18T01:30:00Z",
		"2026-11-18":                "2026-11-18T00:00:00Z",
		"2026/03/09":                "2026-03-09T00:00:00Z",
		"September 5, 2026":         "2026-09-05T00:00:00Z",
		"not a date":                "",
	}
	for raw, want := range cases {
		if got := mercuryParseDate(raw); got != want {
			t.Fatalf("mercuryParseDate(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMercuryMetadataFromMarkup(t *testing.T) {
	// Report 3.3: meta names are a priority list, the title falls back through
	// selectors, the author loses a leading "By", and an overlong title falls
	// back to the page's single H1.
	markup := `<html><head>
<meta property="og:title" content="A Too Long Headline That Runs Past One Hundred And Fifty Characters Because The Site Appends Its Whole Name And A Section And A Date To Every Single One Of Them Without Thinking">
<meta name="byl" content="By Wen Zhao">
<meta property="article:published_time" content="2026-11-18T09:30:00+08:00">
<meta property="og:description" content="A short description of the article.">
</head><body><h1>The Short Headline</h1></body></html>`
	document, err := xhtml.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	meta := readMercuryMetadata(document, "https://example.com/2026/11/18/post", nil)
	if meta.title != "The Short Headline" {
		t.Fatalf("title = %q, want the page's single H1", meta.title)
	}
	if meta.author != "Wen Zhao" {
		t.Fatalf("author = %q, want the byline without its By", meta.author)
	}
	if meta.datePublished != "2026-11-18T01:30:00Z" {
		t.Fatalf("date = %q", meta.datePublished)
	}
	if meta.excerpt != "A short description of the article." {
		t.Fatalf("excerpt = %q", meta.excerpt)
	}
}

// ---------------------------------------------------------------------------
// Whole pages (report section 8, checklist item 12)
// ---------------------------------------------------------------------------

func TestExtractArticleBlogPage(t *testing.T) {
	// Report 3: a blog post is read out of a page full of navigation, sharing,
	// comments and ads, and its header fields come back separately.
	article := ExtractArticleHTML(readMercuryFixture(t, "essay-page.html"), "https://fieldnotes.example/2026/11/18/refresh-button.html")

	if article.Title != "The Quiet Cost of a Refresh Button" {
		t.Fatalf("title = %q", article.Title)
	}
	if article.Author != "Mei Lin" {
		t.Fatalf("author = %q", article.Author)
	}
	if article.DatePublished != "2026-11-18T01:30:00Z" {
		t.Fatalf("date = %q", article.DatePublished)
	}
	if article.Excerpt != "Every manual refresh is a small bet that the world changed while you were reading." {
		t.Fatalf("excerpt = %q", article.Excerpt)
	}
	if article.LeadImageURL != "https://fieldnotes.example/media/2026/11/refresh-hero.jpg" {
		t.Fatalf("lead image = %q", article.LeadImageURL)
	}
	if article.ExtractorName != MercuryExtractorName || article.ExtractorVersion != MercuryExtractorVersion {
		t.Fatalf("extractor = %s/%s", article.ExtractorName, article.ExtractorVersion)
	}

	for _, want := range []string{
		"surprisingly hard to make calm",
		"What a refresh really costs",
		"A refresh the reader did not ask for is a bet placed",
		"https://fieldnotes.example/study/2026/latency",
		"https://www.youtube.com/embed/dQw4w9WgXcQ",
		`src="https://fieldnotes.example/media/2026/11/lazy-diagram.jpg"`,
	} {
		if !strings.Contains(article.Content, want) {
			t.Fatalf("content is missing %q:\n%s", want, article.Content)
		}
	}
	for _, unwanted := range []string{
		"Share on Twitter",
		"Buy the 2027 planner",
		"12 thoughts",
		"turned my automatic refresh off",
		"On quiet software",
		"All rights reserved",
		"Tagged performance",
		"ads.example.com/frame",
		"spacer.gif",
		"<script",
		"<style",
		"<form",
		"onclick",
	} {
		if strings.Contains(article.Content, unwanted) {
			t.Fatalf("content kept %q:\n%s", unwanted, article.Content)
		}
	}

	// The reader lays the body out block by block, so the extraction must still
	// read as paragraphs and headings rather than one wall of text.
	blocks := ParseHTMLBlocks(article.Content)
	kinds := map[BlockType]int{}
	for _, block := range blocks {
		kinds[block.Type]++
	}
	if kinds[BlockParagraph] < 4 || kinds[BlockHeading] < 1 {
		t.Fatalf("blocks = %+v, want paragraphs and the section heading", kinds)
	}
}

func TestExtractArticleChineseHentreyPage(t *testing.T) {
	// Report 4.1: the page's base href governs relative addresses, the lazy
	// srcset is taken over, and the lead image is the widest candidate.
	article := ExtractArticleHTML(readMercuryFixture(t, "chinese-hentry.html"), "https://sspai.example.com/post/post-a1b2")

	if article.Title != "我把订阅阅读器改成了本地提取正文" {
		t.Fatalf("title = %q", article.Title)
	}
	if article.Author != "少数派编辑部" {
		t.Fatalf("author = %q", article.Author)
	}
	if article.LeadImageURL != "https://cdn.sspai.example.com/2026/12/local-extract.jpg?imageView2/2/w/1120" {
		t.Fatalf("lead image = %q", article.LeadImageURL)
	}
	if !strings.Contains(article.Content, "本地提取的难点不在抓取") {
		t.Fatalf("content lost the article:\n%s", article.Content)
	}
	// The srcset candidate wins src by NetNewsWire's order (the 2x CDN
	// address); the relative 1x candidate is still resolved against the
	// base href inside the kept srcset.
	if !strings.Contains(article.Content, `src="https://cdn.sspai.example.com/2026/12/flow@2x.png"`) {
		t.Fatalf("srcset candidate was not picked into src:\n%s", article.Content)
	}
	if !strings.Contains(article.Content, `https://sspai.example.com/p/post-a1b2/images/2026/12/flow.png 1x`) {
		t.Fatalf("relative srcset candidate was not resolved against the base href:\n%s", article.Content)
	}
	if strings.Contains(article.Content, "信息流") || strings.Contains(article.Content, "阅读器的排版") {
		t.Fatalf("content kept navigation or related links:\n%s", article.Content)
	}
	if article.Direction != "ltr" {
		t.Fatalf("direction = %q", article.Direction)
	}
}

func TestExtractArticleDocumentationPage(t *testing.T) {
	// Report 9: lists, tables and code blocks are the article, not navigation,
	// and must survive the conditional cleanup.
	article := ExtractArticleHTML(readMercuryFixture(t, "docs-release-notes.html"), "https://toolkit.example/docs/releases/2.4")

	if article.Title != "Release notes 2.4" {
		t.Fatalf("title = %q", article.Title)
	}
	for _, want := range []string{
		"fixes the job runner",
		"A failed job now retries",
		"toolkit upgrade --to 2.4",
		"<table>",
		"Scheduler",
		"Stop the daemon.",
	} {
		if !strings.Contains(article.Content, want) {
			t.Fatalf("content is missing %q:\n%s", want, article.Content)
		}
	}
	for _, unwanted := range []string{"Release notes 2.3", "Toolkit contributors", "On this page"} {
		if strings.Contains(article.Content, unwanted) {
			t.Fatalf("content kept %q:\n%s", unwanted, article.Content)
		}
	}
}

func TestExtractArticleStaysBelowTheGateOnAStub(t *testing.T) {
	// Report 3.1 and 8.5: a stub shorter than 100 characters still extracts,
	// and the caller's gate is what keeps the feed's own body in place.
	article := ExtractArticleHTML(readMercuryFixture(t, "paywall-stub.html"), "https://longread.example.com/members/subs")
	if runes := utf8.RuneCountInString(article.Text); runes >= MinFullTextLength {
		t.Fatalf("stub text is %d runes, want fewer than the %d rune gate", runes, MinFullTextLength)
	}
	if !strings.Contains(article.Content, "Please log in or subscribe") {
		t.Fatalf("content = %q", article.Content)
	}
}

func TestExtractArticleCountsRunesNotBytes(t *testing.T) {
	// Report 3.1: the 100 character gate is characters, so a short Chinese post
	// of 69 characters and 207 bytes stays below it.
	article := ExtractArticleHTML(readMercuryFixture(t, "short-chinese-post.html"), "https://tiny.example/note")
	runes := utf8.RuneCountInString(article.Text)
	if runes != 69 {
		t.Fatalf("text = %d runes, want 69", runes)
	}
	if len(article.Text) <= MinFullTextLength {
		t.Fatalf("text = %d bytes, want more than the %d byte chain to prove runes are counted", len(article.Text), MinFullTextLength)
	}
}

func TestExtractArticleGradedFallback(t *testing.T) {
	// Report 3.1: when the unlikely-candidate pass strips the only container
	// holding the text, the retry with that pass disabled reads the page.
	article := ExtractArticleHTML(readMercuryFixture(t, "print-view-extra.html"), "https://fieldreport.example/week")
	if !strings.Contains(article.Content, "I turned off every push notification on my phone") {
		t.Fatalf("graded fallback did not recover the body:\n%s", article.Content)
	}
	if utf8.RuneCountInString(article.Text) < MinFullTextLength {
		t.Fatalf("recovered text is %d runes, want the page read in full", utf8.RuneCountInString(article.Text))
	}
}

func TestExtractArticleEmptyPage(t *testing.T) {
	article := ExtractArticleHTML("", "https://example.com/empty")
	if article.Content != "" || article.Text != "" {
		t.Fatalf("empty page produced %+v", article)
	}
	if article.URL != "https://example.com/empty" || article.ExtractorName != MercuryExtractorName {
		t.Fatalf("empty page lost its identity: %+v", article)
	}
}
