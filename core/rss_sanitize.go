package core

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// ArticleContentState names which body the reader is showing for an article.
type ArticleContentState string

const (
	// ArticleContentStateFeedContent is the body the feed itself delivered.
	ArticleContentStateFeedContent ArticleContentState = "feedContent"
	// ArticleContentStateExtracted is a full text extracted from the article
	// page. Extraction is not implemented yet, so this state is a typed hole
	// that refuses to be filled.
	ArticleContentStateExtracted ArticleContentState = "extracted"
	// ArticleContentStateError is the state where the last attempt failed; the
	// reader keeps showing feed content alongside it.
	ArticleContentStateError ArticleContentState = "error"
)

// RSSArticleRenderState is an alias kept for callers that name the state after
// the article rather than the content.
type RSSArticleRenderState = ArticleContentState

const (
	RSSArticleRenderStateFeedContent = ArticleContentStateFeedContent
	RSSArticleRenderStateExtracted   = ArticleContentStateExtracted
	RSSArticleRenderStateError       = ArticleContentStateError
)

// ArticleTemplateVersion marks the template/extractor version persisted with a
// rendered article body, so a change of template can invalidate stale HTML.
const ArticleTemplateVersion = "1"

// AllowedArticleTags is the explicit allowlist used by the sanitiser.
var AllowedArticleTags = map[string]bool{
	"a": true, "abbr": true, "article": true, "b": true, "blockquote": true,
	"br": true, "caption": true, "cite": true, "code": true, "dd": true,
	"del": true, "details": true, "div": true, "dl": true, "dt": true,
	"em": true, "figcaption": true, "figure": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "hr": true, "i": true,
	"img": true, "ins": true, "kbd": true, "li": true, "mark": true,
	"ol": true, "p": true, "pre": true, "q": true, "s": true, "samp": true,
	"section": true, "small": true, "span": true, "strong": true, "sub": true,
	"summary": true, "sup": true, "table": true, "tbody": true, "td": true,
	"tfoot": true, "th": true, "thead": true, "time": true, "tr": true,
	"u": true, "ul": true, "var": true,
}

var allowedIframeHosts = map[string]bool{
	"www.youtube.com":       true,
	"youtube.com":           true,
	"www.youtube-nocookie.com": true,
	"player.vimeo.com":      true,
	"vimeo.com":             true,
}

// AllowedArticleAttributes is the explicit attribute allowlist.
var AllowedArticleAttributes = map[string]bool{
	"alt": true, "class": true, "decoding": true, "dir": true, "height": true,
	"href": true, "id": true, "lang": true, "loading": true, "sizes": true,
	"src": true, "srcset": true, "title": true, "type": true, "width": true,
}

// SanitizeArticleHTML removes disallowed elements and attributes, resolves
// relative URLs against baseURL, and normalises images.
func SanitizeArticleHTML(input, baseURL string) string {
	return sanitizeArticleHTML(input, baseURL)
}

// Aliases for callers that use other names.
func SanitizeHTML(input, baseURL string) string            { return SanitizeArticleHTML(input, baseURL) }
func SanitizeArticle(input, baseURL string) string         { return SanitizeArticleHTML(input, baseURL) }
func CleanArticleHTML(input, baseURL string) string        { return SanitizeArticleHTML(input, baseURL) }
func SanitizeArticleContent(input, baseURL string) string  { return SanitizeArticleHTML(input, baseURL) }

func sanitizeArticleHTML(input, baseURL string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	base, _ := url.Parse(strings.TrimSpace(baseURL))
	doc, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return ""
	}
	var b strings.Builder
	// html.Parse wraps fragments in html/body; render only their children.
	body := doc
	if htmlDoc := doc; htmlDoc != nil {
		// find body
		var findBody func(*html.Node) *html.Node
		findBody = func(n *html.Node) *html.Node {
			if n.Type == html.ElementNode && n.Data == "body" {
				return n
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if r := findBody(c); r != nil {
					return r
				}
			}
			return nil
		}
		if found := findBody(doc); found != nil {
			body = found
		}
	}
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		renderNode(&b, c, base)
	}
	return strings.TrimSpace(b.String())
}

func renderNode(b *strings.Builder, n *html.Node, base *url.URL) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(html.EscapeString(n.Data))
		return
	case html.CommentNode:
		// strip comments
		return
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if tag == "script" || tag == "style" || tag == "form" || tag == "noscript" ||
			tag == "object" || tag == "embed" || tag == "link" || tag == "meta" ||
			tag == "title" {
			return
		}
		if tag == "iframe" {
			src := attrValue(n, "src")
			u, _ := url.Parse(src)
			host := ""
			if u != nil {
				host = u.Hostname()
			}
			if !allowedIframeHosts[host] {
				return
			}
		}
		if !AllowedArticleTags[tag] && tag != "iframe" {
			// unwrap: render children
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderNode(b, c, base)
			}
			return
		}
		// tracking pixel removal
		if tag == "img" {
			w := attrValue(n, "width")
			h := attrValue(n, "height")
			src := attrValue(n, "src")
			if (w == "1" || w == "0" || h == "1" || h == "0") && strings.Contains(strings.ToLower(src), "pixel") {
				return
			}
			if strings.Contains(strings.ToLower(src), "tracking") || strings.Contains(strings.ToLower(src), "spacer") ||
				strings.Contains(strings.ToLower(src), "transparent") || strings.Contains(strings.ToLower(src), "blank") {
				// only drop when tiny/known spacer; keep normal images whose url happens to contain words? 
				// Drop images whose filename is a spacer/blank/pixel token.
				low := strings.ToLower(src)
				if strings.Contains(low, "spacer") || strings.Contains(low, "transparent") || strings.Contains(low, "blank") || strings.Contains(low, "pixel") || strings.Contains(low, "1x1") {
					return
				}
			}
		}
		b.WriteString("<")
		b.WriteString(tag)
		// attributes
		for _, a := range n.Attr {
			key := strings.ToLower(a.Key)
			if !AllowedArticleAttributes[key] {
				continue
			}
			val := a.Val
			if key == "href" || key == "src" {
				val = resolveRelativeURL(base, val)
			}
			if key == "srcset" {
				val = resolveSrcset(base, val)
			}
			// strip author styling via style attr already not allowed
			b.WriteString(" ")
			b.WriteString(key)
			b.WriteString("=\"")
			b.WriteString(html.EscapeString(val))
			b.WriteString("\"")
		}
		// image normalisation: reserve box with aspect-ratio when dimensions known
		if tag == "img" {
			w := attrValue(n, "width")
			h := attrValue(n, "height")
			if w != "" && h != "" {
				// add style attribute with aspect-ratio; merge not needed since style stripped
				b.WriteString(" style=\"max-width:100%;height:auto;aspect-ratio:")
				b.WriteString(w)
				b.WriteString("/")
				b.WriteString(h)
				b.WriteString("\"")
			} else {
				b.WriteString(" style=\"max-width:100%;height:auto\"")
			}
		}
		if isVoid(tag) {
			b.WriteString(">")
			return
		}
		b.WriteString(">")
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderNode(b, c, base)
		}
		b.WriteString("</")
		b.WriteString(tag)
		b.WriteString(">")
		return
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderNode(b, c, base)
		}
		return
	}
}

func isVoid(tag string) bool {
	switch tag {
	case "br", "hr", "img", "input", "meta", "link":
		return true
	}
	return false
}

func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func resolveRelativeURL(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if base == nil {
		return ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	if u.IsAbs() {
		return u.String()
	}
	return base.ResolveReference(u).String()
}

func resolveSrcset(base *url.URL, val string) string {
	parts := strings.Split(val, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		fields := strings.Fields(p)
		if len(fields) == 0 {
			continue
		}
		fields[0] = resolveRelativeURL(base, fields[0])
		out = append(out, strings.Join(fields, " "))
	}
	return strings.Join(out, ", ")
}

// ResolveRelativeURL is exported for tests.
func ResolveRelativeURL(base, ref string) string {
	b, _ := url.Parse(base)
	return resolveRelativeURL(b, ref)
}
