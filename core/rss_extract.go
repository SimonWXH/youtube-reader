package core

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	xhtml "golang.org/x/net/html"
)

const (
	// MinFullTextLength is the minimum number of effective text runes required
	// for an extracted article to be considered valid full text. Content with
	// fewer runes smoothly degrades to the feed's original summary.
	MinFullTextLength = 100
)

var (
	codeLangRegex = regexp.MustCompile(`(?:language-|lang-)([a-zA-Z0-9_\-]+)`)
)

// CleanSnippet strips HTML tags, decodes HTML entities, collapses extra whitespace,
// and truncates the string to maxRunes for list previews. It streams HTML tokens
// without building a DOM tree and stops once maxRunes runes are collected.
func CleanSnippet(desc, content string, maxRunes int) string {
	raw := desc
	if strings.TrimSpace(raw) == "" {
		raw = content
	}
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = 200
	}

	z := xhtml.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	out.Grow(min(len(raw), maxRunes*4))
	runeCount := 0
	needSpace := false
	truncated := false
	skipDepth := 0

	appendText := func(s string) {
		for _, r := range s {
			if unicode.IsSpace(r) {
				if runeCount > 0 {
					needSpace = true
				}
				continue
			}
			if needSpace && runeCount > 0 {
				if runeCount >= maxRunes {
					truncated = true
					return
				}
				out.WriteByte(' ')
				runeCount++
				needSpace = false
			}
			if runeCount >= maxRunes {
				truncated = true
				return
			}
			out.WriteRune(r)
			runeCount++
		}
	}

	for !truncated {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		switch tt {
		case xhtml.TextToken:
			if skipDepth == 0 {
				appendText(string(z.Text()))
			}
		case xhtml.StartTagToken, xhtml.EndTagToken, xhtml.SelfClosingTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if tag == "script" || tag == "style" {
				if tt == xhtml.StartTagToken {
					skipDepth++
				} else if tt == xhtml.EndTagToken && skipDepth > 0 {
					skipDepth--
				}
				continue
			}
			if isSnippetBreakTag(tag) && runeCount > 0 {
				needSpace = true
			}
		}
	}

	if truncated {
		return out.String() + "..."
	}
	return out.String()
}

func isSnippetBreakTag(tag string) bool {
	switch tag {
	case "br", "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "li", "tr", "blockquote", "pre", "section", "article", "hr":
		return true
	}
	return false
}

// ExtractHeroImage scans HTML for the first valid image source, preferring
// lazy-loaded attributes before src so placeholder GIFs are skipped.
func ExtractHeroImage(htmlContent string) string {
	if htmlContent == "" {
		return ""
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return ""
	}
	found := ""
	doc.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		for _, attr := range []string{"data-lazy-src", "data-src", "data-original", "src"} {
			v := strings.TrimSpace(img.AttrOr(attr, ""))
			if v == "" || strings.HasPrefix(strings.ToLower(v), "data:") {
				continue
			}
			lower := strings.ToLower(v)
			if strings.Contains(lower, "loading.webp") || strings.Contains(lower, "placeholder.") || strings.Contains(lower, "1x1.") {
				continue
			}
			found = v
			return false
		}
		return true
	})
	return found
}

// ParseHTMLBlocks converts an HTML document or snippet into a slice of structured ArticleBlocks.
func ParseHTMLBlocks(htmlContent string) []ArticleBlock {
	trimmed := strings.TrimSpace(htmlContent)
	if trimmed == "" {
		return nil
	}

	// Plain text without HTML tags
	if !strings.Contains(trimmed, "<") || !strings.Contains(trimmed, ">") {
		paras := strings.Split(trimmed, "\n\n")
		var out []ArticleBlock
		for _, p := range paras {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, ArticleBlock{
					Type: BlockParagraph,
					Text: p,
					HTML: "<p>" + html.EscapeString(p) + "</p>",
					Hash: ParagraphHash(BlockParagraph, p, ""),
				})
			}
		}
		return out
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return []ArticleBlock{{
			Type: BlockParagraph,
			Text: trimmed,
			HTML: "<p>" + html.EscapeString(trimmed) + "</p>",
			Hash: ParagraphHash(BlockParagraph, trimmed, ""),
		}}
	}

	var blocks []ArticleBlock
	root := doc.Find("body")
	if root.Length() == 0 {
		root = doc.Selection
	}

	// Feed bodies carry the same lazy loaders as article pages, so the same
	// rule that picks a page's picture picks the feed's: the NetNewsWire
	// attribute order, the srcset choice, and no tracking pixel. A feed body
	// keeps its data attributes, so the chosen value is written back as src
	// and srcset instead of relying on the browser to read a lazy attribute.
	// A picture that is only a 1x1 tracking pixel is taken out of the body,
	// so no image block is made for it.
	root.Find("img").Each(func(_ int, img *goquery.Selection) {
		attrs := map[string]string{}
		for _, attribute := range img.Get(0).Attr {
			attrs[strings.ToLower(attribute.Key)] = attribute.Val
		}
		source, srcset := pickLazyImageSource(attrs)
		if source == "" && srcset == "" && trackingPixelAttrs(attrs) {
			img.Remove()
			return
		}
		if source != "" {
			img.SetAttr("src", source)
		}
		if srcset != "" {
			img.SetAttr("srcset", srcset)
		}
	})

	// Traverse top-level elements of body or article wrapper
	collectBlocks(root, &blocks)

	if len(blocks) == 0 {
		// Fallback if no block elements were parsed
		text := strings.TrimSpace(doc.Text())
		if text != "" {
			blocks = append(blocks, ArticleBlock{
				Type: BlockParagraph,
				Text: text,
				HTML: "<p>" + html.EscapeString(text) + "</p>",
				Hash: ParagraphHash(BlockParagraph, text, ""),
			})
		}
	}

	return blocks
}

// ParseHTMLBlocksWithBase parses HTML into blocks and resolves each picture's
// relative reference against base, so a body stored as the feed delivered it
// renders the pictures it refers to.
func ParseHTMLBlocksWithBase(htmlContent, base string) []ArticleBlock {
	blocks := ParseHTMLBlocks(htmlContent)
	resolveBlockAssets(blocks, base)
	return blocks
}

// resolveBlockAssets resolves every picture block's URL against base.
func resolveBlockAssets(blocks []ArticleBlock, base string) {
	for i := range blocks {
		if blocks[i].Type == BlockImage {
			blocks[i].URL = resolveAssetURL(base, blocks[i].URL)
		}
	}
}

func collectBlocks(sel *goquery.Selection, blocks *[]ArticleBlock) {
	sel.Children().Each(func(i int, child *goquery.Selection) {
		tag := strings.ToLower(goquery.NodeName(child))
		switch tag {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level, _ := strconv.Atoi(tag[1:])
			text := strings.TrimSpace(child.Text())
			inner, _ := child.Html()
			*blocks = append(*blocks, ArticleBlock{
				Type:  BlockHeading,
				Level: level,
				Text:  text,
				HTML:  inner,
				Hash:  ParagraphHash(BlockHeading, text, ""),
			})

		case "p":
			// If paragraph only wraps an image, treat it as an image block
			img := child.Find("img")
			if img.Length() == 1 && strings.TrimSpace(child.Text()) == "" {
				src, _ := img.Attr("src")
				alt, _ := img.Attr("alt")
				*blocks = append(*blocks, ArticleBlock{
					Type: BlockImage,
					URL:  src,
					Alt:  alt,
					Hash: ParagraphHash(BlockImage, alt, src),
				})
				return
			}
			text := strings.TrimSpace(child.Text())
			inner, _ := child.Html()
			if text != "" || child.Find("img, a").Length() > 0 {
				*blocks = append(*blocks, ArticleBlock{
					Type: BlockParagraph,
					Text: text,
					HTML: inner,
					Hash: ParagraphHash(BlockParagraph, text, ""),
				})
			}

		case "blockquote":
			text := strings.TrimSpace(child.Text())
			inner, _ := child.Html()
			*blocks = append(*blocks, ArticleBlock{
				Type: BlockBlockquote,
				Text: text,
				HTML: inner,
				Hash: ParagraphHash(BlockBlockquote, text, ""),
			})

		case "pre":
			code := child.Find("code")
			lang := ""
			class, _ := child.Attr("class")
			if match := codeLangRegex.FindStringSubmatch(class); len(match) > 1 {
				lang = match[1]
			} else if code.Length() > 0 {
				cClass, _ := code.Attr("class")
				if match := codeLangRegex.FindStringSubmatch(cClass); len(match) > 1 {
					lang = match[1]
				}
			}
			text := child.Text()
			*blocks = append(*blocks, ArticleBlock{
				Type:     BlockCode,
				Text:     text,
				Language: lang,
				Hash:     ParagraphHash(BlockCode, text, ""),
			})

		case "img":
			src, _ := child.Attr("src")
			alt, _ := child.Attr("alt")
			*blocks = append(*blocks, ArticleBlock{
				Type: BlockImage,
				URL:  src,
				Alt:  alt,
				Hash: ParagraphHash(BlockImage, alt, src),
			})

		case "figure":
			img := child.Find("img")
			src, _ := img.Attr("src")
			alt, _ := img.Attr("alt")
			caption := strings.TrimSpace(child.Find("figcaption").Text())
			if src != "" {
				*blocks = append(*blocks, ArticleBlock{
					Type:    BlockImage,
					URL:     src,
					Alt:     alt,
					Caption: caption,
					Hash:    ParagraphHash(BlockImage, alt+caption, src),
				})
			}

		case "ul", "ol":
			var items []string
			child.Find("li").Each(func(_ int, li *goquery.Selection) {
				t := strings.TrimSpace(li.Text())
				if t != "" {
					items = append(items, t)
				}
			})
			if len(items) > 0 {
				text := strings.Join(items, "\n• ")
				if tag == "ul" {
					text = "• " + text
				}
				inner, _ := child.Html()
				*blocks = append(*blocks, ArticleBlock{
					Type: BlockList,
					Text: text,
					HTML: inner,
					Hash: ParagraphHash(BlockList, text, ""),
				})
			}

		case "div", "section", "article", "main":
			// If container holds block elements, recurse into them
			if child.Children().Length() > 0 {
				collectBlocks(child, blocks)
			} else {
				text := strings.TrimSpace(child.Text())
				if text != "" {
					inner, _ := child.Html()
					*blocks = append(*blocks, ArticleBlock{
						Type: BlockParagraph,
						Text: text,
						HTML: inner,
						Hash: ParagraphHash(BlockParagraph, text, ""),
					})
				}
			}

		default:
			// For inline or unrecognized containers with meaningful text
			text := strings.TrimSpace(child.Text())
			if text != "" {
				inner, _ := child.Html()
				*blocks = append(*blocks, ArticleBlock{
					Type: BlockParagraph,
					Text: text,
					HTML: inner,
					Hash: ParagraphHash(BlockParagraph, text, ""),
				})
			}
		}
	})
}

// FullTextResult is one article's body for the reader: the extracted article
// when the page gave enough text, and the feed's own body when it did not. The
// feed's body is never replaced in storage by this value.
type FullTextResult struct {
	// ContentHTML is the body the reader shows: the extraction's output when
	// IsFullText is true, otherwise the feed's own HTML.
	ContentHTML string
	Blocks      []ArticleBlock
	IsFullText  bool
	HeroImage   string
	// BaseURL is the URL relative references in ContentHTML resolve against.
	BaseURL string
	// Article is the page's own extraction when IsFullText, metadata and
	// cleaned body included, so a caller can keep the whole result in the
	// extraction record. It is the zero value when the result degraded to the
	// feed's text.
	Article ExtractedArticle
}

// ExtractFullText fetches pageURL and reads it with the local Mercury engine.
// When the fetch fails, times out, or the page holds too little text, it
// degrades to fallbackHTML or fallbackSnippet without returning an error, so an
// article always has a body to show.
func ExtractFullText(ctx context.Context, client *http.Client, pageURL string, fallbackHTML, fallbackSnippet string) (FullTextResult, error) {
	if client != nil && isArticlePageURL(pageURL) {
		if pageHTML, ok := fetchArticlePage(ctx, client, pageURL); ok {
			article := ExtractArticleHTML(pageHTML, pageURL)
			if utf8.RuneCountInString(article.Text) >= MinFullTextLength {
				if parsed := ParseHTMLBlocks(article.Content); len(parsed) > 0 {
					return FullTextResult{
						ContentHTML: article.Content,
						Blocks:      parsed,
						IsFullText:  true,
						HeroImage:   article.LeadImageURL,
						BaseURL:     pageURL,
						Article:     article,
					}, nil
				}
			}
		}
	}

	// ==================================================================================
	// SMOOTH DEGRADATION (平滑降级): Fall back to Feed summary / description
	// ==================================================================================
	contentHTML := fallbackHTML
	if strings.TrimSpace(contentHTML) == "" {
		contentHTML = "<p>" + html.EscapeString(fallbackSnippet) + "</p>"
	}
	blocks := ParseHTMLBlocks(contentHTML)
	heroImage := firstBlockImageURL(blocks)
	if heroImage == "" {
		heroImage = ExtractHeroImage(contentHTML)
	}
	return FullTextResult{
		ContentHTML: contentHTML,
		Blocks:      blocks,
		IsFullText:  false,
		HeroImage:   heroImage,
	}, nil
}

// isArticlePageURL reports whether a link can be handed to the page fetch: only
// plain HTTP and HTTPS addresses are read.
func isArticlePageURL(pageURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

// fetchArticlePage reads one article page, bounded to 10 MB so a runaway
// response cannot exhaust memory.
func fetchArticlePage(ctx context.Context, client *http.Client, pageURL string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) YouTubeReader/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil || resp == nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return "", false
	}
	return string(body), true
}

func firstBlockImageURL(blocks []ArticleBlock) string {
	for _, b := range blocks {
		if b.Type == BlockImage {
			if u := strings.TrimSpace(b.URL); u != "" {
				return u
			}
		}
	}
	return ""
}
