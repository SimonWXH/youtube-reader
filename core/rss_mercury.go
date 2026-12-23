package core

// A local reimplementation of the Postlight Mercury Parser generic extractor,
// used to read the full text of an article page without a hosted service or a
// per-site rule set. The rules, numeric thresholds and cleaning order follow the
// Mercury source as quoted in the RSS full-text research report (section 3, with
// the image rules of sections 4.1 and 4.2); the report itself is the authority
// where Mercury's code and its description disagree.
//
// There is no network access here: the caller fetches a page and hands the HTML
// in. Extraction never mutates the feed item it belongs to; the caller decides
// which body to render (report section 6).

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/andybalholm/cascadia"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	// MercuryExtractorName and MercuryExtractorVersion identify the engine in a
	// stored extraction. The version is bumped when a rules change means already
	// stored text should be extracted again.
	MercuryExtractorName    = "mercury-local"
	MercuryExtractorVersion = "1"

	mercuryKeepClass            = "mercury-parser-keep"
	mercuryAuthorMaxLength      = 300
	mercuryExcerptMaxLength     = 200
	mercuryExcerptSourceLength  = 1000
	mercuryLeadImageTargetWidth = 1200
)

// ExtractedArticle is one page's extraction in the shape Mercury returns.
// The client shows title, byline, date and lead image separately, so they are
// returned as fields instead of being left inside the body HTML.
type ExtractedArticle struct {
	Title            string
	Author           string
	DatePublished    string // RFC 3339 in UTC; empty when the page carries no date
	Dek              string
	LeadImageURL     string
	Content          string // cleaned article HTML with absolute URLs
	Text             string // Content as plain text, used for the length gate
	URL              string
	Domain           string
	Excerpt          string
	WordCount        int
	Direction        string
	ExtractorName    string
	ExtractorVersion string
}

// mercuryExtractionOptions carries the three switches Mercury's graded fallback
// turns off one at a time; see ExtractArticleHTML.
type mercuryExtractionOptions struct {
	stripUnlikelyCandidates bool
	weightNodes             bool
	cleanConditionally      bool
}

// ExtractArticleHTML reads one article page. It reports no error: when the page
// yields too little text the returned Content stays below the reader's
// threshold and the caller keeps the feed's own body.
//
// The retry ladder is Mercury's node-is-sufficient check: a candidate below the
// reader's 100 character gate (MinFullTextLength) is re-read with
// stripUnlikelyCandidates off, then weightNodes, then cleanConditionally, so a
// hard page degrades in steps instead of to nothing.
func ExtractArticleHTML(pageHTML, pageURL string) ExtractedArticle {
	pageHTML = strings.TrimSpace(pageHTML)
	pageURL = strings.TrimSpace(pageURL)
	result := ExtractedArticle{
		URL:              pageURL,
		Domain:           hostOfURL(pageURL),
		Direction:        "ltr",
		ExtractorName:    MercuryExtractorName,
		ExtractorVersion: MercuryExtractorVersion,
	}
	if pageHTML == "" {
		return result
	}
	options := mercuryExtractionOptions{stripUnlikelyCandidates: true, weightNodes: true, cleanConditionally: true}
	for {
		// Each attempt parses afresh because extraction edits the tree.
		document, err := xhtml.Parse(strings.NewReader(pageHTML))
		if err != nil {
			return result
		}
		result = extractOneDocument(document, pageURL, options)
		if utf8.RuneCountInString(result.Text) >= MinFullTextLength {
			return result
		}
		switch {
		case options.stripUnlikelyCandidates:
			options.stripUnlikelyCandidates = false
		case options.weightNodes:
			options.weightNodes = false
		case options.cleanConditionally:
			options.cleanConditionally = false
		default:
			return result
		}
	}
}

func extractOneDocument(document *xhtml.Node, pageURL string, options mercuryExtractionOptions) ExtractedArticle {
	base := mercuryBaseURL(document, pageURL)
	meta := readMercuryMetadata(document, pageURL, base)

	convertLazyLoadedImages(document)

	candidate, scores := extractBestNode(document, options)
	content := cleanMercuryContent(candidate, base, pageURL, meta.title, options, scores)

	contentText := textOf(content)
	result := ExtractedArticle{
		Title:            meta.title,
		Author:           meta.author,
		DatePublished:    meta.datePublished,
		Dek:              meta.dek,
		LeadImageURL:     meta.leadImage,
		URL:              pageURL,
		Domain:           hostOfURL(pageURL),
		Direction:        mercuryDirection(document, contentText),
		ExtractorName:    MercuryExtractorName,
		ExtractorVersion: MercuryExtractorVersion,
		Text:             contentText,
	}
	if content != nil {
		result.Content = renderNodeHTML(content)
	}
	result.WordCount = len(strings.Fields(result.Text))
	if result.LeadImageURL == "" {
		result.LeadImageURL = leadImageFromContent(content)
	}
	result.Excerpt = meta.excerpt
	if result.Excerpt == "" {
		result.Excerpt = mercuryEllipsize(mercuryTruncateRunes(result.Text, mercuryExcerptSourceLength), mercuryExcerptMaxLength)
	}
	return result
}

// ---------------------------------------------------------------------------
// Candidate selection (report section 3.1)
// ---------------------------------------------------------------------------

// extractBestNode removes unlikely candidates, turns shallow divs into
// paragraphs, scores the tree twice and merges the top candidate's siblings.
func extractBestNode(root *xhtml.Node, options mercuryExtractionOptions) (*xhtml.Node, map[*xhtml.Node]float64) {
	if options.stripUnlikelyCandidates {
		stripUnlikelyCandidates(root)
	}
	convertShallowDivsToParagraphs(root)

	scores := make(map[*xhtml.Node]float64, 64)
	scorer := &mercuryScorer{scores: scores, weightNodes: options.weightNodes}
	scorer.scoreContent(root)

	candidate := mercuryTopCandidate(root, scores)
	return candidate, scores
}

// stripUnlikelyCandidates drops nodes whose id or class matches Mercury's
// blacklist, unless the same string also matches the whitelist. Anchor elements
// are left alone: a link's own class often matches ("share", "related").
func stripUnlikelyCandidates(root *xhtml.Node) {
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		for child := current.FirstChild; child != nil; {
			next := child.NextSibling
			if child.Type == xhtml.ElementNode && child.Data != "a" {
				signature := attrOf(child, "class") + " " + attrOf(child, "id")
				if strings.TrimSpace(signature) != "" &&
					!mercuryCandidateWhitelist.MatchString(signature) &&
					mercuryCandidateBlacklist.MatchString(signature) {
					detachNode(child)
					child = next
					continue
				}
			}
			walk(child)
			child = next
		}
	}
	if root != nil {
		walk(root)
	}
}

// convertShallowDivsToParagraphs is Mercury's convert-to-paragraphs pass: runs of
// two or more <br> become a paragraph break, and a div holding no block-level
// child is scored as a paragraph.
func convertShallowDivsToParagraphs(root *xhtml.Node) {
	brsToParagraphs(root)
	walkDescendants(root, func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && node.Data == "div" && !divHasBlockChild(node) {
			renameElement(node, "p")
		}
	})
}

// divHasBlockChild reports whether a div is a layout container rather than a
// paragraph. Mercury's own tag list predates <main>, <section> and <article>, so
// a layout div around them became a <p> holding block elements; that produces
// invalid HTML and merges the whole page into one paragraph block here.
func divHasBlockChild(node *xhtml.Node) bool {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != xhtml.ElementNode {
			continue
		}
		if mercuryBlockLevelTags[child.Data] || child.Data == "a" || child.Data == "img" {
			return true
		}
	}
	return false
}

func brsToParagraphs(root *xhtml.Node) {
	collapsing := false
	for _, br := range mercuryElementDescendants(root, "br") {
		parent := parentElement(br)
		if parent == nil {
			continue
		}
		if next := nextElement(br); next != nil && next.Data == "br" {
			collapsing = true
			detachNode(br)
			continue
		}
		if collapsing {
			collapsing = false
			paragraphizeFromBR(br, parent)
		}
	}
}

// paragraphizeFromBR moves the inline siblings that follow br into a new
// paragraph in br's place.
func paragraphizeFromBR(br, parent *xhtml.Node) {
	paragraph := &xhtml.Node{Type: xhtml.ElementNode, Data: "p", DataAtom: atom.P}
	moved := false
	for sibling := br.NextSibling; sibling != nil; sibling = br.NextSibling {
		if sibling.Type == xhtml.ElementNode && mercuryBlockLevelTags[sibling.Data] {
			break
		}
		detachNode(sibling)
		paragraph.AppendChild(sibling)
		moved = true
	}
	parent.InsertBefore(paragraph, br)
	detachNode(br)
	if !moved {
		detachNode(paragraph)
	}
}

// mercuryScorer keeps Mercury's per-node scores in a map instead of a "score"
// attribute, so no scoring state reaches the output HTML.
type mercuryScorer struct {
	scores      map[*xhtml.Node]float64
	weightNodes bool
}

func (s *mercuryScorer) score(node *xhtml.Node) (float64, bool) {
	value, ok := s.scores[node]
	return value, ok && value != 0
}

func (s *mercuryScorer) initScore(node *xhtml.Node) float64 {
	if value, ok := s.score(node); ok {
		return value
	}
	value := mercuryScoreNode(node)
	if s.weightNodes {
		value += mercuryNodeWeight(node)
	}
	s.scores[node] = value
	return value
}

func (s *mercuryScorer) addScore(node *xhtml.Node, amount float64) {
	if node == nil || node.Type != xhtml.ElementNode {
		return
	}
	// Mercury turns a scored span into a div so it keeps block layout.
	if node.Data == "span" {
		renameElement(node, "div")
	}
	s.scores[node] = s.initScore(node) + amount
}

// scoreContent adds the hNews bonuses and scores paragraphs and their ancestors
// twice, as Mercury does: the second pass picks up parents whose children were
// only scored in the first.
func (s *mercuryScorer) scoreContent(root *xhtml.Node) {
	for _, pair := range mercuryHNewsSelectors {
		parentMatcher := compileSelector(pair.parent)
		if parentMatcher == nil {
			continue
		}
		for _, child := range mercuryFindAll(root, pair.child) {
			for ancestor := parentElement(child); ancestor != nil; ancestor = parentElement(ancestor) {
				if parentMatcher.Match(ancestor) {
					s.addScore(ancestor, 80)
					break
				}
			}
		}
	}
	s.scoreParagraphs(root)
	s.scoreParagraphs(root)
}

func (s *mercuryScorer) scoreParagraphs(root *xhtml.Node) {
	walkDescendants(root, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode || (node.Data != "p" && node.Data != "pre") {
			return
		}
		if _, seen := s.scores[node]; seen {
			return
		}
		s.scores[node] = s.initScore(node)
		raw := mercuryScoreParagraph(node)
		parent := parentElement(node)
		s.addScore(parent, raw)
		if grandparent := parentElement(parent); grandparent != nil {
			s.addScore(grandparent, raw/2)
		}
	})
}

// mercuryTopCandidate picks the highest scoring element, ignoring tags that can
// never be the article, and falls back to the body or the first element.
func mercuryTopCandidate(root *xhtml.Node, scores map[*xhtml.Node]float64) *xhtml.Node {
	var candidate *xhtml.Node
	topScore := 0.0
	walkDescendants(root, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode || mercuryNonTopCandidateTags[node.Data] {
			return
		}
		score, ok := scores[node]
		if !ok || score <= topScore {
			return
		}
		topScore = score
		candidate = node
	})
	if candidate == nil {
		if body := mercuryFirstElement(root, "body"); body != nil {
			return body
		}
		var first *xhtml.Node
		walkDescendants(root, func(node *xhtml.Node) {
			if first == nil && node.Type == xhtml.ElementNode {
				first = node
			}
		})
		if first != nil {
			return first
		}
		if root.Type == xhtml.ElementNode {
			return root
		}
		return nil
	}
	return mercuryMergeSiblings(candidate, topScore, scores)
}

// mercuryMergeSiblings folds the candidate's scored siblings into a wrapper so a
// body split across several divs is not lost. The score threshold is
// max(10, topScore*0.25); link-heavy siblings lose 20, link-free ones gain 20,
// and a sibling sharing the candidate's class gains a fifth of its score.
func mercuryMergeSiblings(candidate *xhtml.Node, topScore float64, scores map[*xhtml.Node]float64) *xhtml.Node {
	parent := parentElement(candidate)
	if parent == nil {
		return candidate
	}
	threshold := math.Max(10, topScore*0.25)
	wrapper := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	appended := 0
	onlyCandidate := true
	for _, sibling := range elementChildren(parent) {
		if mercuryNonTopCandidateTags[sibling.Data] {
			continue
		}
		siblingScore, ok := scores[sibling]
		if !ok {
			continue
		}
		if sibling == candidate {
			detachNode(sibling)
			wrapper.AppendChild(sibling)
			appended++
			continue
		}
		density := mercuryLinkDensity(sibling)
		contentBonus := 0.0
		if density < 0.05 {
			contentBonus += 20
		}
		if density >= 0.5 {
			contentBonus -= 20
		}
		if class := attrOf(sibling, "class"); class != "" && class == attrOf(candidate, "class") {
			contentBonus += topScore * 0.2
		}
		keep := siblingScore+contentBonus >= threshold
		if !keep && sibling.Data == "p" {
			text := textOf(sibling)
			length := utf8.RuneCountInString(text)
			keep = (length > 80 && density < 0.25) || (length <= 80 && density == 0 && mercuryHasSentenceEnd(text))
		}
		if keep {
			detachNode(sibling)
			wrapper.AppendChild(sibling)
			appended++
			onlyCandidate = false
		}
	}
	if appended == 0 {
		return candidate
	}
	if appended == 1 && onlyCandidate {
		return candidate
	}
	return wrapper
}

// mercuryScoreParagraph is Mercury's score-paragraph: under 25 characters the
// paragraph scores nothing; otherwise 1 plus a comma each plus a length bonus,
// minus 1 when the paragraph ends with a colon.
func mercuryScoreParagraph(node *xhtml.Node) float64 {
	text := textOf(node)
	if utf8.RuneCountInString(text) < 25 {
		return 0
	}
	score := 1 + float64(strings.Count(text, ",")) + mercuryScoreLength(utf8.RuneCountInString(text), node.Data)
	if strings.HasSuffix(text, ":") {
		score--
	}
	return score
}

// mercuryScoreLength is Mercury's score-length curve, capped at 3. Monospace
// blocks use the same -2 curve as paragraphs because they carry prose too.
func mercuryScoreLength(length int, tag string) float64 {
	chunks := float64(length) / 50
	if chunks <= 0 {
		return 0
	}
	bonus := chunks - 1.25
	if tag == "p" || tag == "pre" {
		bonus = chunks - 2
	}
	return math.Min(math.Max(bonus, 0), 3)
}

// mercuryScoreNode is Mercury's tag weight used to seed a node's score.
func mercuryScoreNode(node *xhtml.Node) float64 {
	switch node.Data {
	case "p", "li", "span", "pre":
		return mercuryScoreParagraph(node)
	case "div":
		return 5
	case "td", "blockquote", "ol", "ul", "dl":
		return 3
	case "address", "form":
		return -3
	case "th":
		return -5
	}
	return 0
}

// mercuryNodeWeight is Mercury's get-weight: id and class hints move a node by
// 25, a photo-ish class adds 10 and the readability asset class adds 25.
func mercuryNodeWeight(node *xhtml.Node) float64 {
	weight := 0.0
	if id := attrOf(node, "id"); id != "" {
		if mercuryPositiveScoreHints.MatchString(id) {
			weight += 25
		}
		if mercuryNegativeScoreHints.MatchString(id) {
			weight -= 25
		}
	}
	if class := attrOf(node, "class"); class != "" {
		// The hint pair is judged once: a node matching both must not move twice.
		if weight == 0 {
			if mercuryPositiveScoreHints.MatchString(class) {
				weight += 25
			}
			if mercuryNegativeScoreHints.MatchString(class) {
				weight -= 25
			}
		}
		if mercuryPhotoHints.MatchString(class) {
			weight += 10
		}
		if mercuryAssetHints.MatchString(class) {
			weight += 25
		}
	}
	return weight
}

// mercuryLinkDensity is the share of a node's text that lives inside links.
func mercuryLinkDensity(node *xhtml.Node) float64 {
	total := utf8.RuneCountInString(textOf(node))
	if total == 0 {
		return 0
	}
	var link strings.Builder
	for _, anchor := range mercuryElementDescendants(node, "a") {
		link.WriteString(textOf(anchor))
	}
	linkLength := utf8.RuneCountInString(link.String())
	if linkLength > total {
		return 1
	}
	return float64(linkLength) / float64(total)
}

func mercuryHasSentenceEnd(text string) bool {
	trimmed := strings.TrimRight(text, " ")
	return strings.HasSuffix(trimmed, ".")
}

// ---------------------------------------------------------------------------
// Cleaning the chosen node (report section 3.2)
// ---------------------------------------------------------------------------

// cleanMercuryContent runs Mercury's cleaner in order on a detached copy of the
// candidate, so the document the metadata was read from is never touched.
func cleanMercuryContent(candidate *xhtml.Node, base *url.URL, pageURL, title string, options mercuryExtractionOptions, scores map[*xhtml.Node]float64) *xhtml.Node {
	if candidate == nil {
		return nil
	}
	detachNode(candidate)
	if candidate.Data == "html" || candidate.Data == "body" {
		renameElement(candidate, "div")
	}

	cleanMercuryImages(candidate)
	makeMercuryLinksAbsolute(candidate, base)
	markMercuryKeep(candidate, pageURL)
	stripMercuryJunkTags(candidate)
	normalizeMercuryHOnes(candidate)
	cleanMercuryHeaders(candidate, title)
	if options.cleanConditionally {
		cleanMercuryConditionally(candidate, scores)
	}
	removeMercuryEmptyParagraphs(candidate)
	cleanMercuryAttributes(candidate)
	return candidate
}

// cleanMercuryImages drops images smaller than 10 px and spacer images, and
// removes the height attribute so the renderer scales them by width. A missing
// dimension counts as 20 px. This rule is deliberately aggressive upstream; it
// must not be widened to the representative-image filter (report section 9).
func cleanMercuryImages(candidate *xhtml.Node) {
	for _, image := range mercuryElementDescendants(candidate, "img") {
		width := parseLeadingInt(attrOf(image, "width"))
		height := parseLeadingInt(attrOf(image, "height"))
		effectiveWidth := width
		if effectiveWidth == 0 {
			effectiveWidth = 20
		}
		effectiveHeight := height
		if effectiveHeight == 0 {
			effectiveHeight = 20
		}
		if effectiveWidth < 10 || effectiveHeight < 10 {
			detachNode(image)
			continue
		}
		if height != 0 {
			removeAttrOf(image, "height")
		}
		if mercurySpacerImageURL.MatchString(attrOf(image, "src")) {
			detachNode(image)
		}
	}
}

// makeMercuryLinksAbsolute resolves href, src and srcset against the page's
// <base href> or the page itself. Fragments stay fragments and already-schemed
// values are left alone, so xml:base-style relative text is not rewritten twice.
func makeMercuryLinksAbsolute(candidate *xhtml.Node, base *url.URL) {
	walkSelfAndDescendants(candidate, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode {
			return
		}
		if value := attrOf(node, "href"); value != "" {
			setAttrOf(node, "href", absolutizeMercuryURL(base, value))
		}
		if value := attrOf(node, "src"); value != "" {
			setAttrOf(node, "src", absolutizeMercuryURL(base, value))
		}
		if value := attrOf(node, "srcset"); value != "" {
			setAttrOf(node, "srcset", absolutizeMercurySrcset(base, value))
		}
	})
}

// markMercuryKeep tags embeds worth keeping with Mercury's keep class: the video
// players it supports and an iframe on the article's own host.
func markMercuryKeep(candidate *xhtml.Node, pageURL string) {
	prefixes := append([]string(nil), mercuryKeepIframePrefixes...)
	if parsed, err := url.Parse(pageURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		prefixes = append(prefixes, parsed.Scheme+"://"+parsed.Host)
	}
	for _, iframe := range mercuryElementDescendants(candidate, "iframe") {
		src := strings.TrimSpace(attrOf(iframe, "src"))
		if src == "" {
			continue
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(src, prefix) {
				addClass(iframe, mercuryKeepClass)
				break
			}
		}
	}
}

// stripMercuryJunkTags removes tags that never carry article text, unless an
// embed was marked keep.
func stripMercuryJunkTags(candidate *xhtml.Node) {
	walkSelfAndDescendants(candidate, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode || !mercuryStrippedTags[node.Data] {
			return
		}
		if hasClass(node, mercuryKeepClass) {
			return
		}
		detachNode(node)
	})
}

// normalizeMercuryHOnes removes H1s, or turns them into H2s when the page uses
// three or more, which reads as a sectioned article rather than one title.
func normalizeMercuryHOnes(candidate *xhtml.Node) {
	hOnes := mercuryElementDescendants(candidate, "h1")
	if len(hOnes) < 3 {
		for _, heading := range hOnes {
			detachNode(heading)
		}
		return
	}
	for _, heading := range hOnes {
		renameElement(heading, "h2")
	}
}

// cleanMercuryHeaders drops subheadings that appear before the first paragraph,
// repeat the extracted title, or carry a negative id/class weight. The first
// paragraph is looked for among the candidate's descendants.
func cleanMercuryHeaders(candidate *xhtml.Node, title string) {
	seenParagraph := false
	walkSelfAndDescendants(candidate, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode {
			return
		}
		if node.Data == "p" {
			seenParagraph = true
			return
		}
		if !mercuryHeaderTags[node.Data] {
			return
		}
		matchesTitle := title != "" && textOf(node) == title
		if !seenParagraph || matchesTitle || mercuryNodeWeight(node) < 0 {
			detachNode(node)
		}
	})
}

// cleanMercuryConditionally removes containers that are navigation, sharing or
// boilerplate: a negative score, or fewer than ten commas and one of the
// upstream signal sets. Lists and tables are judged per node and never removed
// wholesale (report section 9).
func cleanMercuryConditionally(candidate *xhtml.Node, scores map[*xhtml.Node]float64) {
	walkSelfAndDescendants(candidate, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode || !mercuryConditionallyCleanTags[node.Data] {
			return
		}
		if !isAttachedTo(node, candidate) {
			return
		}
		if hasClass(node, mercuryKeepClass) {
			return
		}
		if containsKeptNode(node) {
			return
		}
		weight := mercuryNodeWeight(node) + mercuryScoreNode(node)
		if stored, ok := scores[node]; ok && stored != 0 {
			weight = stored
		}
		if weight < 0 {
			detachNode(node)
			return
		}
		removeMercuryUnlessContent(node, weight)
	})
}

func containsKeptNode(node *xhtml.Node) bool {
	found := false
	walkDescendants(node, func(descendant *xhtml.Node) {
		if !found && descendant.Type == xhtml.ElementNode && hasClass(descendant, mercuryKeepClass) {
			found = true
		}
	})
	return found
}

func removeMercuryUnlessContent(node *xhtml.Node, weight float64) {
	if hasClass(node, "entry-content-asset") {
		return
	}
	content := textOf(node)
	if strings.Count(content, ",") >= 10 {
		return
	}
	paragraphs, inputs, images, scripts := 0, 0, 0, 0
	walkDescendants(node, func(descendant *xhtml.Node) {
		if descendant.Type != xhtml.ElementNode {
			return
		}
		switch descendant.Data {
		case "p":
			paragraphs++
		case "input":
			inputs++
		case "img":
			images++
		case "script":
			scripts++
		}
	})
	if float64(inputs) > float64(paragraphs)/3 {
		detachNode(node)
		return
	}
	length := utf8.RuneCountInString(content)
	if length < 25 && images == 0 {
		detachNode(node)
		return
	}
	density := mercuryLinkDensity(node)
	if weight < 25 && density > 0.2 && length > 75 {
		detachNode(node)
		return
	}
	if weight >= 25 && density > 0.5 {
		// A list introduced by "…:" belongs to the article even if it is linky.
		if node.Data == "ul" || node.Data == "ol" {
			if previous := prevElement(node); previous != nil && strings.HasSuffix(textOf(previous), ":") {
				return
			}
		}
		detachNode(node)
		return
	}
	if scripts > 0 && length < 150 {
		detachNode(node)
	}
}

// removeMercuryEmptyParagraphs drops paragraphs with neither text nor media.
func removeMercuryEmptyParagraphs(candidate *xhtml.Node) {
	for _, paragraph := range mercuryElementDescendants(candidate, "p") {
		hasMedia := false
		walkDescendants(paragraph, func(descendant *xhtml.Node) {
			if !hasMedia && descendant.Type == xhtml.ElementNode && (descendant.Data == "img" || descendant.Data == "iframe") {
				hasMedia = true
			}
		})
		if !hasMedia && textOf(paragraph) == "" {
			detachNode(paragraph)
		}
	}
}

// cleanMercuryAttributes keeps only the attributes the reader view can use and
// drops author styling.
func cleanMercuryAttributes(candidate *xhtml.Node) {
	walkSelfAndDescendants(candidate, func(node *xhtml.Node) {
		if node.Type != xhtml.ElementNode {
			return
		}
		keptAttributes := node.Attr[:0]
		for _, attribute := range node.Attr {
			if !mercuryAllowedAttributes[strings.ToLower(attribute.Key)] {
				continue
			}
			keptAttributes = append(keptAttributes, attribute)
		}
		node.Attr = keptAttributes
		if hasClass(node, mercuryKeepClass) {
			tokens := strings.Fields(attrOf(node, "class"))
			remaining := tokens[:0]
			for _, token := range tokens {
				if token != mercuryKeepClass {
					remaining = append(remaining, token)
				}
			}
			if len(remaining) == 0 {
				removeAttrOf(node, "class")
			} else {
				setAttrOf(node, "class", strings.Join(remaining, " "))
			}
		}
	})
}

// ---------------------------------------------------------------------------
// Metadata (report section 3.3)
// ---------------------------------------------------------------------------

type mercuryMetadata struct {
	title         string
	author        string
	datePublished string
	dek           string
	excerpt       string
	leadImage     string
}

func readMercuryMetadata(document *xhtml.Node, pageURL string, base *url.URL) mercuryMetadata {
	return mercuryMetadata{
		title:         mercuryTitle(document),
		author:        mercuryAuthor(document),
		datePublished: mercuryDatePublished(document, pageURL),
		dek:           mercuryDek(document),
		excerpt:       normalizeSpaces(mercuryMetaContent(document, []string{"og:description", "twitter:description"})),
		leadImage:     mercuryMetaLeadImage(document, base),
	}
}

func mercuryTitle(document *xhtml.Node) string {
	if value := mercuryMetaContent(document, mercuryStrongTitleMetaTags); value != "" {
		return mercuryCleanTitle(value, document)
	}
	if value := mercuryFirstSelectorText(document, mercuryStrongTitleSelectors); value != "" {
		return mercuryCleanTitle(value, document)
	}
	if value := mercuryMetaContent(document, mercuryWeakTitleMetaTags); value != "" {
		return mercuryCleanTitle(value, document)
	}
	if value := mercuryFirstSelectorText(document, mercuryWeakTitleSelectors); value != "" {
		return mercuryCleanTitle(value, document)
	}
	return ""
}

// mercuryCleanTitle falls back to the page's single H1 when a title is too long
// to be a headline, which is what site-name suffixes produce.
func mercuryCleanTitle(title string, document *xhtml.Node) string {
	cleaned := normalizeSpaces(title)
	if utf8.RuneCountInString(cleaned) > 150 {
		if hOnes := mercuryElementDescendants(document, "h1"); len(hOnes) == 1 {
			cleaned = normalizeSpaces(textOf(hOnes[0]))
		}
	}
	return cleaned
}

func mercuryAuthor(document *xhtml.Node) string {
	for _, value := range []string{
		mercuryMetaContent(document, mercuryAuthorMetaTags),
		mercuryFirstSelectorText(document, mercuryAuthorSelectors),
	} {
		length := utf8.RuneCountInString(value)
		if length > 0 && length < mercuryAuthorMaxLength {
			return mercuryCleanAuthor(value)
		}
	}
	// A byline that only says "By …" is still a byline.
	for _, selector := range []string{"#byline", ".byline"} {
		nodes := mercuryFindAll(document, selector)
		if len(nodes) != 1 {
			continue
		}
		text := textOf(nodes[0])
		if strings.HasPrefix(strings.TrimSpace(text), "By") {
			return mercuryCleanAuthor(text)
		}
	}
	return ""
}

func mercuryCleanAuthor(author string) string {
	cleaned := normalizeSpaces(mercuryAuthorPrefix.ReplaceAllString(author, ""))
	if utf8.RuneCountInString(cleaned) >= mercuryAuthorMaxLength {
		return ""
	}
	return cleaned
}

func mercuryDatePublished(document *xhtml.Node, pageURL string) string {
	if value := mercuryMetaContent(document, mercuryDateMetaTags); value != "" {
		if iso := mercuryParseDate(value); iso != "" {
			return iso
		}
	}
	if value := mercuryFirstSelectorText(document, mercuryDateSelectors); value != "" {
		if iso := mercuryParseDate(value); iso != "" {
			return iso
		}
	}
	for _, pattern := range mercuryDateURLPatterns {
		if match := pattern.FindStringSubmatch(pageURL); len(match) > 1 {
			if iso := mercuryParseDate(match[1]); iso != "" {
				return iso
			}
		}
	}
	return ""
}

// mercuryDek is the page's own summary paragraph. It is dropped when it repeats
// the excerpt, is too short or too long, or is really a link.
func mercuryDek(document *xhtml.Node) string {
	text := normalizeSpaces(mercuryFirstSelectorText(document, []string{".entry-summary"}))
	length := utf8.RuneCountInString(text)
	if length < 5 || length > 1000 {
		return ""
	}
	if mercuryFirstWords(text) == mercuryFirstWords(mercuryMetaContent(document, []string{"og:description", "twitter:description"})) {
		return ""
	}
	if strings.Contains(strings.ToLower(text), "http://") || strings.Contains(strings.ToLower(text), "https://") {
		return ""
	}
	return text
}

func mercuryFirstWords(text string) string {
	words := strings.Fields(text)
	if len(words) > 10 {
		words = words[:10]
	}
	return strings.Join(words, " ")
}

func mercuryEllipsize(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	trimmed := mercuryTruncateRunes(text, limit-1)
	return strings.TrimRight(trimmed, " ") + "…"
}

func mercuryTruncateRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	count := 0
	for i := range text {
		if count == limit {
			return text[:i]
		}
		count++
	}
	return text
}

func mercuryDirection(document *xhtml.Node, text string) string {
	if htmls := mercuryElementDescendants(document, "html"); len(htmls) > 0 {
		switch strings.ToLower(strings.TrimSpace(attrOf(htmls[0], "dir"))) {
		case "ltr":
			return "ltr"
		case "rtl":
			return "rtl"
		}
	}
	rtl, latin := 0, 0
	for _, r := range text {
		switch {
		case r >= 0x0590 && r <= 0x06FF:
			rtl++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			latin++
		}
	}
	if rtl > latin && rtl > 0 {
		return "rtl"
	}
	return "ltr"
}

// mercuryMetaLeadImage takes the page's declared lead image first.
func mercuryMetaLeadImage(document *xhtml.Node, base *url.URL) string {
	if value := mercuryMetaContent(document, mercuryLeadImageMetaTags); value != "" {
		resolved := absolutizeMercuryURL(base, value)
		if mercuryAcceptLeadImageURL(resolved) {
			return resolved
		}
	}
	for _, link := range mercuryElementDescendants(document, "link") {
		if !strings.EqualFold(strings.TrimSpace(attrOf(link, "rel")), "image_src") {
			continue
		}
		resolved := absolutizeMercuryURL(base, strings.TrimSpace(attrOf(link, "href")))
		if mercuryAcceptLeadImageURL(resolved) {
			return resolved
		}
	}
	return ""
}

// leadImageFromContent scores the body images when the page declares none: URL
// hints, alt text, figure and caption context, dimensions and position decide,
// and only a positive score is used.
func leadImageFromContent(content *xhtml.Node) string {
	if content == nil {
		return ""
	}
	images := mercuryElementDescendants(content, "img")
	if len(images) == 0 {
		return ""
	}
	bestScore := 0.0
	var best *xhtml.Node
	bestURL := ""
	for index, image := range images {
		source := strings.TrimSpace(attrOf(image, "src"))
		if source == "" || !mercuryLeadImageNodeAllowed(image) {
			continue
		}
		score := mercuryScoreImageURL(source)
		if strings.TrimSpace(attrOf(image, "alt")) != "" {
			score += 5
		}
		score += mercuryScoreImageParents(image)
		score += mercuryScoreImageSibling(image)
		score += mercuryScoreImageDimensions(image, source)
		score += float64(len(images))/2 - float64(index)
		if score > bestScore {
			bestScore = score
			best = image
			bestURL = source
		}
	}
	if best == nil {
		return ""
	}
	picked := bestURL
	if srcset := attrOf(best, "srcset"); srcset != "" {
		if candidate := mercuryPickSrcsetCandidate(srcset); candidate != "" {
			picked = candidate
		}
	}
	if !mercuryAcceptLeadImageURL(picked) {
		return ""
	}
	return picked
}

// mercuryScoreImageURL is Mercury's URL part of the image score: 20 for a likely
// content path or a JPEG, -20 for an asset-ish path, -10 for a GIF.
func mercuryScoreImageURL(source string) float64 {
	score := 0.0
	if mercuryPositiveImageURLHints.MatchString(source) {
		score += 20
	}
	if mercuryNegativeImageURLHints.MatchString(source) {
		score -= 20
	}
	if mercuryGIFURL.MatchString(source) {
		score -= 10
	}
	if mercuryJPGURL.MatchString(source) {
		score += 10
	}
	return score
}

// mercuryScoreImageParents awards a figure, and photo-ish parent or grandparent.
func mercuryScoreImageParents(image *xhtml.Node) float64 {
	score := 0.0
	for ancestor := parentElement(image); ancestor != nil; ancestor = parentElement(ancestor) {
		if ancestor.Data == "figure" {
			score += 25
			break
		}
	}
	parent := parentElement(image)
	for _, node := range []*xhtml.Node{parent, parentElement(parent)} {
		if node == nil {
			continue
		}
		if mercuryPhotoHints.MatchString(attrOf(node, "class") + " " + attrOf(node, "id")) {
			score += 15
		}
	}
	return score
}

// mercuryScoreImageSibling awards a caption beside the image.
func mercuryScoreImageSibling(image *xhtml.Node) float64 {
	sibling := nextElement(image)
	if sibling == nil {
		return 0
	}
	score := 0.0
	if sibling.Data == "figcaption" {
		score += 25
	}
	if mercuryPhotoHints.MatchString(attrOf(sibling, "class") + " " + attrOf(sibling, "id")) {
		score += 15
	}
	return score
}

// mercuryScoreImageDimensions penalises skinny thumbnails and rewards area.
func mercuryScoreImageDimensions(image *xhtml.Node, source string) float64 {
	score := 0.0
	width := parseLeadingInt(attrOf(image, "width"))
	height := parseLeadingInt(attrOf(image, "height"))
	if width != 0 && width <= 50 {
		score -= 50
	}
	if height != 0 && height <= 50 {
		score -= 50
	}
	if width > 0 && height > 0 && !strings.Contains(strings.ToLower(source), "sprite") {
		area := float64(width) * float64(height)
		if area < 5000 {
			score -= 100
		} else {
			score += math.Round(area / 1000)
		}
	}
	return score
}

// mercuryLeadImageNodeAllowed applies the image rules the body keeps but a lead
// image must pass: no emoji or smiley classes, and declared dimensions of at
// least 64 px with an aspect ratio of at most 6 when they are declared at all.
func mercuryLeadImageNodeAllowed(image *xhtml.Node) bool {
	class := strings.ToLower(attrOf(image, "class"))
	if strings.Contains(class, "emoji") || strings.Contains(class, "wp-smiley") {
		return false
	}
	width := parseLeadingInt(attrOf(image, "width"))
	height := parseLeadingInt(attrOf(image, "height"))
	if width > 0 && width < 64 {
		return false
	}
	if height > 0 && height < 64 {
		return false
	}
	if width > 0 && height > 0 {
		longest, shortest := math.Max(float64(width), float64(height)), math.Min(float64(width), float64(height))
		if shortest > 0 && longest/shortest > 6 {
			return false
		}
	}
	return true
}

// mercuryAcceptLeadImageURL is NetNewsWire's representative-image filter as it
// applies to a lead image (report section 4.2): plain HTTP(S) with a host, no
// SVG, no placeholder or tracking address, and no badge or avatar host. The
// filter never runs over body images, which Mercury already filtered.
func mercuryAcceptLeadImageURL(candidate string) bool {
	trimmed := strings.TrimSpace(candidate)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return false
	}
	path := strings.ToLower(parsed.Path)
	if strings.HasSuffix(path, ".svg") || strings.HasSuffix(path, ".svgz") {
		return false
	}
	address := path + "?" + strings.ToLower(parsed.RawQuery)
	for _, token := range mercuryPlaceholderImageTokens {
		if strings.Contains(address, token) {
			return false
		}
	}
	for _, segment := range mercuryTrackingImagePathSegments {
		if strings.Contains(path, segment) {
			return false
		}
	}
	host := strings.ToLower(parsed.Hostname())
	for _, blocked := range mercuryBlockedImageHosts {
		if host == blocked || strings.HasSuffix(host, "."+blocked) {
			return false
		}
	}
	return true
}

// mercuryPickSrcsetCandidate is NetNewsWire's srcset choice: the narrowest
// candidate at least 1200 px wide, else the widest; without widths, the largest
// density, where a bare candidate counts as 1x.
func mercuryPickSrcsetCandidate(srcset string) string {
	type candidate struct {
		url     string
		width   int
		density float64
	}
	var candidates []candidate
	for _, part := range strings.Split(srcset, ",") {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		entry := candidate{url: fields[0], density: 1}
		if len(fields) > 1 {
			descriptor := fields[1]
			if strings.HasSuffix(descriptor, "w") {
				if width, err := strconv.Atoi(strings.TrimSuffix(descriptor, "w")); err == nil {
					entry.width = width
				}
			} else if strings.HasSuffix(descriptor, "x") {
				if density, err := strconv.ParseFloat(strings.TrimSuffix(descriptor, "x"), 64); err == nil {
					entry.density = density
				}
			}
		}
		candidates = append(candidates, entry)
	}
	if len(candidates) == 0 {
		return ""
	}
	var withWidth []candidate
	for _, entry := range candidates {
		if entry.width > 0 {
			withWidth = append(withWidth, entry)
		}
	}
	if len(withWidth) > 0 {
		chosen := withWidth[0]
		chosenAtLeastTarget := chosen.width >= mercuryLeadImageTargetWidth
		for _, entry := range withWidth[1:] {
			entryAtOrAboveTarget := entry.width >= mercuryLeadImageTargetWidth
			switch {
			case entryAtOrAboveTarget && !chosenAtLeastTarget:
				chosen, chosenAtLeastTarget = entry, true
			case entryAtOrAboveTarget && chosenAtLeastTarget && entry.width < chosen.width:
				chosen = entry
			case !entryAtOrAboveTarget && !chosenAtLeastTarget && entry.width > chosen.width:
				chosen = entry
			}
		}
		return chosen.url
	}
	best := candidates[0]
	for _, entry := range candidates[1:] {
		if entry.density > best.density {
			best = entry
		}
	}
	return best.url
}

// ---------------------------------------------------------------------------
// Images: lazy attributes (report section 4.1)
// ---------------------------------------------------------------------------

// mercuryLazySrcsetAttributes and mercuryLazySourceAttributes are the lazy
// loader attributes NetNewsWire reads, in the order it trusts them. The order
// is the rule: a data-srcset beats a data-lazy-src, whichever comes first in
// the markup.
var (
	mercuryLazySrcsetAttributes = []string{"data-lazy-srcset", "data-srcset"}
	mercuryLazySourceAttributes = []string{"data-lazy-src", "data-src", "data-original"}
)

// convertLazyLoadedImages rewrites each image's lazy attributes in place the
// way NetNewsWire's image parser does, through the same pickLazyImageSource
// rule the feed body parser uses: a lazy srcset is copied into srcset to keep
// with its chosen candidate in src, a lazy source replaces a placeholder src,
// and a picture that is only a 1x1 tracking pixel is dropped. JSON values are
// unwrapped first.
//
// Images inside <picture> are left alone: the browser picks from <source>, so a
// rewritten src would disagree with the picture it belongs to.
func convertLazyLoadedImages(root *xhtml.Node) {
	for _, image := range mercuryElementDescendants(root, "img") {
		if insidePicture(image) {
			continue
		}
		attrs := map[string]string{}
		for _, attribute := range image.Attr {
			attrs[strings.ToLower(attribute.Key)] = attribute.Val
		}
		source, srcset := pickLazyImageSource(attrs)
		if source == "" && srcset == "" && isMercuryTrackingPixel(image) {
			detachNode(image)
			continue
		}
		if srcset != "" {
			setAttrOf(image, "srcset", srcset)
		}
		if source != "" {
			setAttrOf(image, "src", source)
		}
	}
}

// pickLazyImageSource is the one image rule both the page extractor and the
// feed body parser use. It returns the address to show and the srcset to
// keep, trying data-lazy-srcset, data-srcset, data-lazy-src, data-src,
// data-original, srcset and src in that order; a srcset is reduced to
// mercuryPickSrcsetCandidate's choice and a 1x1 tracking pixel never counts.
// A relative address is kept as the last resort, in the same order, so a
// feed body that only carries one still shows its picture once the base is
// known; a data: address is never a source.
func pickLazyImageSource(attrs map[string]string) (source, srcset string) {
	// An image declared at most 1 px on both axes is a tracking pixel
	// whatever address it carries; NetNewsWire rejects it before any URL.
	width, height := parseLeadingInt(attrs["width"]), parseLeadingInt(attrs["height"])
	if width > 0 && height > 0 && width <= 1 && height <= 1 {
		return "", ""
	}
	// Lazy srcsets first: each is reduced to the one candidate to show.
	for _, name := range mercuryLazySrcsetAttributes {
		value := strings.TrimSpace(unwrapLazyJSON(attrs[name]))
		if !mercuryHTTPURL.MatchString(value) {
			continue
		}
		if candidate := mercuryPickSrcsetCandidate(value); candidate != "" && !isTrackingPixelURL(candidate) {
			return candidate, value
		}
	}
	// Lazy sources next: the real address under a placeholder src.
	for _, name := range mercuryLazySourceAttributes {
		value := strings.TrimSpace(unwrapLazyJSON(attrs[name]))
		if !mercuryHTTPURL.MatchString(value) || !mercuryImageValue.MatchString(value) {
			continue
		}
		if isTrackingPixelURL(value) {
			continue
		}
		return value, ""
	}
	// The image's own srcset, then its src.
	if value := strings.TrimSpace(unwrapLazyJSON(attrs["srcset"])); mercuryHTTPURL.MatchString(value) {
		if candidate := mercuryPickSrcsetCandidate(value); candidate != "" && !isTrackingPixelURL(candidate) {
			return candidate, value
		}
	}
	if value := strings.TrimSpace(unwrapLazyJSON(attrs["src"])); mercuryHTTPURL.MatchString(value) && mercuryImageValue.MatchString(value) && !isTrackingPixelURL(value) {
		return value, ""
	}
	// Nothing absolute: keep the best relative address there is, unless it is
	// a tracking pixel, so the caller can resolve it against the article base.
	order := append(append(append([]string{}, mercuryLazySrcsetAttributes...), mercuryLazySourceAttributes...), "srcset", "src")
	for _, name := range order {
		value := strings.TrimSpace(unwrapLazyJSON(attrs[name]))
		if value == "" || strings.HasPrefix(strings.ToLower(value), "data:") {
			continue
		}
		if strings.Contains(name, "srcset") {
			candidate := mercuryPickSrcsetCandidate(value)
			if candidate == "" || isTrackingPixelURL(candidate) {
				continue
			}
			keep := ""
			if candidate != value {
				keep = value
			}
			return candidate, keep
		}
		if isTrackingPixelURL(value) {
			continue
		}
		return value, ""
	}
	return "", ""
}

// isMercuryTrackingPixel reports whether an image has no usable source but
// is itself a 1x1 tracking pixel or placeholder, so the cleaner drops it.
// A genuine picture under a tracking-looking path still has a source above
// and is kept.
func isMercuryTrackingPixel(image *xhtml.Node) bool {
	attrs := map[string]string{}
	for _, attribute := range image.Attr {
		attrs[strings.ToLower(attribute.Key)] = attribute.Val
	}
	return trackingPixelAttrs(attrs)
}

// trackingPixelAttrs reports whether the addresses an image carries are a
// 1x1 tracking pixel or placeholder: a tracking address, or a declared size
// of at most 1 px on both axes. Callers only ask once pickLazyImageSource
// found nothing worth showing.
func trackingPixelAttrs(attrs map[string]string) bool {
	if isTrackingPixelURL(attrs["src"]) || isTrackingPixelURL(attrs["srcset"]) {
		return true
	}
	width := parseLeadingInt(attrs["width"])
	height := parseLeadingInt(attrs["height"])
	return width > 0 && height > 0 && width <= 1 && height <= 1
}

// isTrackingPixelURL reports whether an address is a 1x1 tracking pixel or
// placeholder: a blocked host, a file name like 1x1.png or blank.gif on any
// host, or a tracking path component on something that is not a photo file.
// Relative addresses are judged by file name and path alone, so a feed body
// pixel is caught before its base is known. A data: address is inline
// content, not a pixel by address, and is left to the declared-size check.
func isTrackingPixelURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "data" {
		return false
	}
	if scheme != "" && scheme != "http" && scheme != "https" {
		return true
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.ToLower(parsed.Path)
	if host != "" {
		for _, blocked := range mercuryBlockedImageHosts {
			if host == blocked || strings.HasSuffix(host, "."+blocked) {
				return true
			}
		}
	}
	base := path[strings.LastIndex(path, "/")+1:]
	extension := ""
	if dot := strings.LastIndex(base, "."); dot >= 0 {
		extension = base[dot+1:]
		base = base[:dot]
	}
	for _, name := range mercuryTrackingPixelFileNames {
		if base == name {
			return true
		}
	}
	if !mercuryPhotoFileExtensions[extension] {
		for _, segment := range strings.Split(path, "/") {
			for _, blocked := range mercuryTrackingPathComponents {
				if segment == blocked {
					return true
				}
			}
		}
	}
	return false
}

func insidePicture(image *xhtml.Node) bool {
	for ancestor := parentElement(image); ancestor != nil; ancestor = parentElement(ancestor) {
		if ancestor.Data == "picture" {
			return true
		}
	}
	return false
}

// unwrapLazyJSON reads the src out of a data attribute that holds JSON, which
// some lazy loaders write instead of a bare URL.
func unwrapLazyJSON(value string) string {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "'{") {
		return value
	}
	trimmed = strings.Trim(trimmed, "'")
	var payload struct {
		Src string `json:"src"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err == nil && payload.Src != "" {
		return payload.Src
	}
	return value
}

// ---------------------------------------------------------------------------
// Small DOM helpers
// ---------------------------------------------------------------------------

func attrOf(node *xhtml.Node, key string) string {
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, key) {
			return attribute.Val
		}
	}
	return ""
}

func setAttrOf(node *xhtml.Node, key, value string) {
	for i := range node.Attr {
		if strings.EqualFold(node.Attr[i].Key, key) {
			node.Attr[i].Val = value
			return
		}
	}
	node.Attr = append(node.Attr, xhtml.Attribute{Key: key, Val: value})
}

func removeAttrOf(node *xhtml.Node, key string) {
	kept := node.Attr[:0]
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, key) {
			continue
		}
		kept = append(kept, attribute)
	}
	node.Attr = kept
}

func hasClass(node *xhtml.Node, class string) bool {
	for _, token := range strings.Fields(attrOf(node, "class")) {
		if token == class {
			return true
		}
	}
	return false
}

func addClass(node *xhtml.Node, class string) {
	if hasClass(node, class) {
		return
	}
	existing := strings.TrimSpace(attrOf(node, "class"))
	if existing == "" {
		setAttrOf(node, "class", class)
		return
	}
	setAttrOf(node, "class", existing+" "+class)
}

func renameElement(node *xhtml.Node, name string) {
	node.Data = name
	if parsed := atom.Lookup([]byte(name)); parsed != 0 {
		node.DataAtom = parsed
	}
}

func parentElement(node *xhtml.Node) *xhtml.Node {
	if node == nil {
		return nil
	}
	if parent := node.Parent; parent != nil && parent.Type == xhtml.ElementNode {
		return parent
	}
	return nil
}

func elementChildren(node *xhtml.Node) []*xhtml.Node {
	var children []*xhtml.Node
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == xhtml.ElementNode {
			children = append(children, child)
		}
	}
	return children
}

func prevElement(node *xhtml.Node) *xhtml.Node {
	for sibling := node.PrevSibling; sibling != nil; sibling = sibling.PrevSibling {
		if sibling.Type == xhtml.ElementNode {
			return sibling
		}
	}
	return nil
}

func nextElement(node *xhtml.Node) *xhtml.Node {
	for sibling := node.NextSibling; sibling != nil; sibling = sibling.NextSibling {
		if sibling.Type == xhtml.ElementNode {
			return sibling
		}
	}
	return nil
}

func walkDescendants(node *xhtml.Node, fn func(*xhtml.Node)) {
	if node == nil {
		return
	}
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			fn(child)
			walk(child)
		}
	}
	walk(node)
}

func descendantsOf(node *xhtml.Node) []*xhtml.Node {
	var nodes []*xhtml.Node
	walkDescendants(node, func(child *xhtml.Node) {
		nodes = append(nodes, child)
	})
	return nodes
}

func walkSelfAndDescendants(node *xhtml.Node, fn func(*xhtml.Node)) {
	if node == nil {
		return
	}
	fn(node)
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		for child := current.FirstChild; child != nil; {
			next := child.NextSibling
			fn(child)
			walk(child)
			child = next
		}
	}
	walk(node)
}

func selfAndDescendants(node *xhtml.Node) []*xhtml.Node {
	if node == nil {
		return nil
	}
	return append([]*xhtml.Node{node}, descendantsOf(node)...)
}

func isAttachedTo(node, root *xhtml.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current == root {
			return true
		}
	}
	return false
}

func detachNode(node *xhtml.Node) {
	if node == nil || node.Parent == nil {
		return
	}
	node.Parent.RemoveChild(node)
}

// textOf is a node's visible text with whitespace collapsed. Block boundaries
// contribute a space, so a word is never glued to the next paragraph's first
// word when the source has no whitespace between the two tags.
func textOf(node *xhtml.Node) string {
	if node == nil {
		return ""
	}
	var builder strings.Builder
	pendingSpace := false
	hasText := false
	writeChunk := func(s string) {
		start := -1
		for i := 0; i < len(s); {
			b := s[i]
			if b < utf8.RuneSelf {
				if b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v' {
					if start >= 0 {
						if pendingSpace {
							builder.WriteByte(' ')
							pendingSpace = false
						}
						builder.WriteString(s[start:i])
						hasText = true
						start = -1
					}
					if hasText {
						pendingSpace = true
					}
					i++
					continue
				}
				if start < 0 {
					start = i
				}
				i++
				continue
			}
			r, size := utf8.DecodeRuneInString(s[i:])
			if unicode.IsSpace(r) {
				if start >= 0 {
					if pendingSpace {
						builder.WriteByte(' ')
						pendingSpace = false
					}
					builder.WriteString(s[start:i])
					hasText = true
					start = -1
				}
				if hasText {
					pendingSpace = true
				}
				i += size
				continue
			}
			if start < 0 {
				start = i
			}
			i += size
		}
		if start >= 0 {
			if pendingSpace {
				builder.WriteByte(' ')
				pendingSpace = false
			}
			builder.WriteString(s[start:])
			hasText = true
		}
	}
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		switch current.Type {
		case xhtml.TextNode:
			writeChunk(current.Data)
		case xhtml.ElementNode:
			if current.Data == "script" || current.Data == "style" || current.Data == "noscript" {
				return
			}
			block := mercuryBlockLevelTags[current.Data]
			if block && hasText {
				pendingSpace = true
			}
			for child := current.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
			if block && hasText {
				pendingSpace = true
			}
		default:
			for child := current.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
	}
	walk(node)
	return builder.String()
}

func renderNodeHTML(node *xhtml.Node) string {
	if node == nil {
		return ""
	}
	var builder strings.Builder
	if err := xhtml.Render(&builder, node); err != nil {
		return ""
	}
	return builder.String()
}

func normalizeSpaces(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func mercuryElementDescendants(root *xhtml.Node, name string) []*xhtml.Node {
	if root == nil {
		return nil
	}
	var matches []*xhtml.Node
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == xhtml.ElementNode && child.Data == name {
				matches = append(matches, child)
			}
			walk(child)
		}
	}
	walk(root)
	return matches
}

func mercuryFirstElement(root *xhtml.Node, name string) *xhtml.Node {
	if root == nil {
		return nil
	}
	var walk func(*xhtml.Node) *xhtml.Node
	walk = func(current *xhtml.Node) *xhtml.Node {
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == xhtml.ElementNode && child.Data == name {
				return child
			}
			if found := walk(child); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(root)
}

func compileSelector(selector string) cascadia.Selector {
	compiled, err := cascadia.Compile(selector)
	if err != nil {
		return nil
	}
	return compiled
}

// mercuryFindAll returns the descendants matching a selector, in document order.
func mercuryFindAll(root *xhtml.Node, selector string) []*xhtml.Node {
	matcher := compileSelector(selector)
	if matcher == nil {
		return nil
	}
	var matches []*xhtml.Node
	walkDescendants(root, func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && matcher.Match(node) {
			matches = append(matches, node)
		}
	})
	return matches
}

// mercuryFirstSelectorText is the text of the first element matching the first
// selector that matches anything, so selector order is priority.
func mercuryFirstSelectorText(root *xhtml.Node, selectors []string) string {
	for _, selector := range selectors {
		if nodes := mercuryFindAll(root, selector); len(nodes) > 0 {
			return normalizeSpaces(textOf(nodes[0]))
		}
	}
	return ""
}

// mercuryMetaContent reads a <meta> value, trying the names in order so the
// caller's list is the priority, not the document order.
func mercuryMetaContent(root *xhtml.Node, names []string) string {
	metas := mercuryElementDescendants(root, "meta")
	for _, name := range names {
		for _, meta := range metas {
			key := firstNonEmpty(attrOf(meta, "name"), attrOf(meta, "property"), attrOf(meta, "itemprop"))
			if !strings.EqualFold(strings.TrimSpace(key), name) {
				continue
			}
			if content := strings.TrimSpace(attrOf(meta, "content")); content != "" {
				return content
			}
		}
	}
	return ""
}

// mercuryBaseURL picks the URL relative references resolve against: the page's
// <base href> wins, and the page URL is the fallback.
func mercuryBaseURL(document *xhtml.Node, pageURL string) *url.URL {
	resolved, err := url.Parse(pageURL)
	if err != nil {
		resolved = nil
	}
	baseHref := ""
	for _, base := range mercuryElementDescendants(document, "base") {
		if href := strings.TrimSpace(attrOf(base, "href")); href != "" {
			baseHref = href
			break
		}
	}
	if baseHref == "" {
		return resolved
	}
	parsed, err := url.Parse(baseHref)
	if err != nil {
		return resolved
	}
	if parsed.IsAbs() || resolved == nil {
		return parsed
	}
	return resolved.ResolveReference(parsed)
}

func hostOfURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// absolutizeMercuryURL resolves one reference against the base URL, leaving
// fragments and already-schemed values alone.
func absolutizeMercuryURL(base *url.URL, reference string) string {
	trimmed := strings.TrimSpace(reference)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "#") {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "//") {
		scheme := "https:"
		if base != nil && base.Scheme != "" {
			scheme = base.Scheme + ":"
		}
		return scheme + trimmed
	}
	if parsed, err := url.Parse(trimmed); err == nil && parsed.IsAbs() {
		return parsed.String()
	}
	if base == nil {
		return trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	return base.ResolveReference(parsed).String()
}

// absolutizeMercurySrcset resolves every candidate and keeps the first copy of
// each resolved address.
func absolutizeMercurySrcset(base *url.URL, srcset string) string {
	var resolved []string
	seen := make(map[string]bool, 4)
	for _, part := range strings.Split(srcset, ",") {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		address := absolutizeMercuryURL(base, fields[0])
		if address == "" || seen[address] {
			continue
		}
		seen[address] = true
		fields[0] = address
		resolved = append(resolved, strings.Join(fields, " "))
	}
	return strings.Join(resolved, ", ")
}

// parseLeadingInt reads a leading integer the way JavaScript's parseInt does.
func parseLeadingInt(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	end := 0
	if trimmed[0] == '-' || trimmed[0] == '+' {
		end = 1
	}
	for end < len(trimmed) && trimmed[end] >= '0' && trimmed[end] <= '9' {
		end++
	}
	if end == 0 || (end == 1 && (trimmed[0] == '-' || trimmed[0] == '+')) {
		return 0
	}
	value, err := strconv.Atoi(trimmed[:end])
	if err != nil {
		return 0
	}
	return value
}

// ---------------------------------------------------------------------------
// Rule tables (report sections 3.1, 3.2, 3.3, 4.1 and 4.2)
// ---------------------------------------------------------------------------

var (
	mercuryCandidateBlacklist = regexp.MustCompile(`(?i)ad-break|adbox|advert|addthis|agegate|aux|blogger-labels|combx|comment|conversation|disqus|entry-unrelated|extra|foot|header|hidden|loader|login|menu|meta|nav|outbrain|pager|pagination|predicta|presence_control_external|popup|printfriendly|related|remove|remark|rss|share|shoutbox|sidebar|sociable|sponsor|taboola|tools`)
	mercuryCandidateWhitelist = regexp.MustCompile(`(?i)and|article|body|blogindex|column|content|entry-content-asset|format|hfeed|hentry|hatom|main|page|posts|shadow`)
	mercuryPositiveScoreHints = regexp.MustCompile(`(?i)article|articlecontent|instapaper_body|blog|body|content|entry-content-asset|entry|hentry|main|page|pagination|permalink|post|story|text|[-_]copy|\Bcopy`)
	mercuryNegativeScoreHints = regexp.MustCompile(`(?i)adbox|advert|author|bio|bookmark|bottom|byline|clear|com-|combx|comment|contact|copy|credit|crumb|date|deck|excerpt|featured|foot|footer|footnote|graf|head|info|infotext|instapaper_ignore|jump|linebreak|link|masthead|media|meta|modal|outbrain|promo|pr_|related|respond|roundcontent|scroll|secondary|share|shopping|shoutbox|side|sidebar|sponsor|stamp|sub|summary|tags|tools|widget`)
	mercuryPhotoHints         = regexp.MustCompile(`(?i)figure|photo|image|caption`)
	mercuryAssetHints         = regexp.MustCompile(`(?i)entry-content-asset`)

	mercuryHeaderTags     = map[string]bool{"h2": true, "h3": true, "h4": true, "h5": true, "h6": true}
	mercuryBlockLevelTags = map[string]bool{
		"article": true, "aside": true, "blockquote": true, "body": true, "canvas": true,
		"caption": true, "dd": true, "div": true, "dl": true, "dt": true, "fieldset": true,
		"figcaption": true, "figure": true, "footer": true, "form": true, "h1": true,
		"h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "header": true,
		"hgroup": true, "hr": true, "li": true, "main": true, "nav": true, "ol": true,
		"p": true, "pre": true, "section": true, "table": true, "tbody": true, "td": true,
		"tfoot": true, "th": true, "thead": true, "tr": true, "ul": true,
	}
	mercuryStrippedTags = map[string]bool{
		"title": true, "script": true, "noscript": true, "link": true, "style": true,
		"hr": true, "embed": true, "iframe": true, "object": true,
	}
	mercuryConditionallyCleanTags = map[string]bool{
		"ul": true, "ol": true, "table": true, "div": true, "button": true, "form": true,
	}
	mercuryNonTopCandidateTags = map[string]bool{
		"br": true, "b": true, "i": true, "label": true, "hr": true, "area": true,
		"base": true, "basefont": true, "input": true, "img": true, "link": true, "meta": true,
	}
	mercuryAllowedAttributes = map[string]bool{
		"src": true, "srcset": true, "sizes": true, "type": true, "href": true,
		"class": true, "id": true, "alt": true, "xlink:href": true, "width": true,
		"height": true,
	}
	mercuryKeepIframePrefixes = []string{
		"https://www.youtube.com", "https://www.youtube-nocookie.com", "http://www.youtube.com",
		"https://player.vimeo", "http://player.vimeo", "https://www.redditmedia.com",
	}
	mercuryHNewsSelectors = []struct{ parent, child string }{
		{".hentry", ".entry-content"},
		{"entry", ".entry-content"},
		{".entry", ".entry_content"},
		{".post", ".postbody"},
		{".post", ".post_body"},
		{".post", ".post-body"},
	}

	mercuryStrongTitleMetaTags  = []string{"tweetmeme-title", "dc.title", "rbtitle", "headline", "title"}
	mercuryWeakTitleMetaTags    = []string{"og:title"}
	mercuryStrongTitleSelectors = []string{
		".hentry .entry-title", "h1#articleHeader", "h1.articleHeader", "h1.article",
		".instapaper_title", "#meebo-title",
	}
	mercuryWeakTitleSelectors = []string{
		"article h1", "#entry-title", ".entry-title", "#entryTitle", "#entrytitle",
		".entryTitle", ".entrytitle", "#articleTitle", ".articleTitle", "h1.title",
		"h2.article", "h1", "html head title", "title",
	}
	mercuryAuthorMetaTags = []string{
		"byl", "clmst", "dc.author", "dcsext.author", "dc.creator", "rbauthors", "authors",
	}
	mercuryAuthorSelectors = []string{
		".entry .entry-author", ".author.vcard .fn", ".author .vcard .fn",
		".byline.vcard .fn", ".byline .vcard .fn", ".byline .by .author", ".byline .by",
		".byline .author", ".post-author.vcard", ".post-author .vcard", "a[rel=author]",
		"#by_author", ".by_author", "#entryAuthor", ".entryAuthor",
		".byline a[href*=author]", "#author .authorname", ".author .authorname",
		"#author", ".author", ".articleauthor", ".ArticleAuthor", ".byline",
	}
	mercuryDateMetaTags = []string{
		"article:published_time", "displaydate", "dc.date", "dc.date.issued", "rbpubdate",
		"publish_date", "pub_date", "pagedate", "pubdate", "revision_date", "doc_date",
		"date_created", "content_create_date", "lastmodified", "created", "date",
	}
	mercuryDateSelectors = []string{
		".hentry .dtstamp.published", ".hentry .published", ".hentry .dtstamp.updated",
		".hentry .updated", ".single .published", ".meta .published", ".meta .postDate",
		".entry-date", ".byline .date", ".postmetadata .date", ".article_datetime",
		".date-header", ".story-date", ".dateStamp", "#story .datetime", ".dateline", ".pubdate",
	}
	mercuryLeadImageMetaTags = []string{"og:image", "twitter:image", "image_src"}

	mercuryDateURLPatterns = []*regexp.Regexp{
		regexp.MustCompile(`/(20\d{2}/\d{2}/\d{2})/`),
		regexp.MustCompile(`(20\d{2}-[01]\d-[0-3]\d)`),
		regexp.MustCompile(`(?i)/(20\d{2}/(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)/[0-3]\d)/`),
	}
	mercuryAuthorPrefix          = regexp.MustCompile(`(?i)^\s*(posted\s+|written\s+)?by\s*:?\s*`)
	mercuryHTTPURL               = regexp.MustCompile(`(?i)https?://`)
	mercuryImageValue            = regexp.MustCompile(`(?i)\.(png|gif|jpe?g)`)
	mercurySpacerImageURL        = regexp.MustCompile(`(?i)transparent|spacer|blank`)
	mercuryPositiveImageURLHints = regexp.MustCompile(`(?i)upload|wp-content|large|photo|wp-image`)
	mercuryNegativeImageURLHints = regexp.MustCompile(`(?i)spacer|sprite|blank|throbber|gradient|tile|bg|background|icon|social|header|hdr|advert|spinner|loader|loading|default|rating|share|facebook|twitter|theme|promo|ads|wp-includes`)
	mercuryGIFURL                = regexp.MustCompile(`(?i)\.gif(\?.*)?$`)
	mercuryJPGURL                = regexp.MustCompile(`(?i)\.jpe?g(\?.*)?$`)

	mercuryPlaceholderImageTokens    = []string{"1x1", "blank", "pixel", "spacer", "transparent"}
	mercuryTrackingImagePathSegments = []string{"/track", "/pixel", "/beacon", "/analytics", "/counter"}
	mercuryBlockedImageHosts         = []string{
		"gravatar.com", "feedburner.com", "doubleclick.net", "google-analytics.com",
		"scorecardresearch.com", "addthis.com", "sharethis.com",
	}
	// mercuryTrackingPixelFileNames are file names, without extension, that
	// are a tracking pixel or placeholder on any host (NetNewsWire's list).
	mercuryTrackingPixelFileNames = []string{"1x1", "blank", "pixel", "spacer", "transparent"}
	// mercuryTrackingPathComponents are path segments of open- and
	// click-tracking addresses, checked only when the address is not a photo
	// file: a JPEG under /track/ is a photo, a GIF is a beacon.
	mercuryTrackingPathComponents = []string{"open", "track"}
	mercuryPhotoFileExtensions    = map[string]bool{"avif": true, "heic": true, "jpeg": true, "jpg": true, "png": true, "webp": true}
)

// mercuryParseDate converts a page's date string to RFC 3339 UTC. Mercury keeps
// epoch milliseconds and seconds, and invalid dates are no date at all.
func mercuryParseDate(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) == 13 && isAllDigits(trimmed) {
		if millis, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return time.UnixMilli(millis).UTC().Format(time.RFC3339)
		}
	}
	if len(trimmed) == 10 && isAllDigits(trimmed) {
		if seconds, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return time.Unix(seconds, 0).UTC().Format(time.RFC3339)
		}
	}
	for _, layout := range mercuryDateLayouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

var mercuryDateLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	time.RFC1123Z,
	time.RFC1123,
	"Mon, 02 Jan 2006 15:04:05 GMT",
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02",
	"2006/01/02",
	"2006/Jan/02",
	"January 2, 2006",
	"Jan 2, 2006",
	"2 January 2006",
	"02 Jan 2006",
}

func isAllDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return value != ""
}
