package core

import (
	"strings"
	"testing"
)

func TestSanitizeArticleHTMLStripsScriptsStylesForms(t *testing.T) {
	in := `<p>ok</p><script>alert(1)</script><style>.x{color:red}</style><form><input></form>`
	got := SanitizeArticleHTML(in, "https://example.com/a")
	if strings.Contains(got, "script") || strings.Contains(got, "style") || strings.Contains(got, "form") {
		t.Fatalf("not stripped: %s", got)
	}
	if !strings.Contains(got, "ok") {
		t.Fatalf("content lost: %s", got)
	}
}

func TestSanitizeArticleHTMLIframeAllowlist(t *testing.T) {
	in := `<iframe src="https://www.youtube.com/embed/x"></iframe><iframe src="https://evil.example/x"></iframe>`
	got := SanitizeArticleHTML(in, "https://example.com/a")
	if !strings.Contains(got, "youtube.com") {
		t.Fatalf("allowed iframe removed: %s", got)
	}
	if strings.Contains(got, "evil.example") {
		t.Fatalf("disallowed iframe kept: %s", got)
	}
}

func TestSanitizeArticleHTMLStripsAttributes(t *testing.T) {
	in := `<p style="color:red;max-width:10px;font-size:12px;background:blue" color="red" onclick="x()">text</p>`
	got := SanitizeArticleHTML(in, "https://example.com/a")
	if strings.Contains(got, "style=") || strings.Contains(got, "onclick") || strings.Contains(got, "color=") {
		t.Fatalf("attrs not stripped: %s", got)
	}
}

func TestSanitizeArticleHTMLResolvesRelativeURLs(t *testing.T) {
	in := `<a href="/x">l</a><img src="img.png" srcset="a.png 1x, b.png 2x">`
	got := SanitizeArticleHTML(in, "https://example.com/dir/page")
	if !strings.Contains(got, "https://example.com/x") {
		t.Fatalf("href not resolved: %s", got)
	}
	if !strings.Contains(got, "https://example.com/dir/img.png") {
		t.Fatalf("src not resolved: %s", got)
	}
	if !strings.Contains(got, "https://example.com/dir/a.png") {
		t.Fatalf("srcset not resolved: %s", got)
	}
}

func TestResolveRelativeURL(t *testing.T) {
	if got := ResolveRelativeURL("https://example.com/dir/page", "../y"); got != "https://example.com/y" {
		t.Fatalf("got %s", got)
	}
}

func TestSanitizeArticleHTMLImageAspectRatio(t *testing.T) {
	in := `<img src="pic.jpg" width="100" height="50">`
	got := SanitizeArticleHTML(in, "https://example.com/a")
	if !strings.Contains(got, "aspect-ratio:100/50") {
		t.Fatalf("aspect ratio missing: %s", got)
	}
	if !strings.Contains(got, "max-width:100%") {
		t.Fatalf("max-width missing: %s", got)
	}
}

func TestArticleContentStateValues(t *testing.T) {
	if ArticleContentStateFeedContent != "feedContent" {
		t.Fatal("bad")
	}
	if ArticleContentStateExtracted != "extracted" {
		t.Fatal("bad")
	}
	if ArticleContentStateError != "error" {
		t.Fatal("bad")
	}
}
