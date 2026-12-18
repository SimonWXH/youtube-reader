package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestReadingFontFamily pins the fallback chain: the default keeps bundled
// Geist first for Latin, then the two CJK reading faces named by the design
// direction when installed, and a chosen family leads while the default chain
// stays behind it for glyphs it lacks.
func TestReadingFontFamily(t *testing.T) {
	defaultChain := "Geist, LXGW WenKai, Sarasa UI SC"
	if got := ReadingFontFamily(""); got != defaultChain {
		t.Fatalf("ReadingFontFamily(\"\") = %q, want %q", got, defaultChain)
	}
	if got := ReadingFontFamily("  "); got != defaultChain {
		t.Fatalf("ReadingFontFamily(blank) = %q, want %q", got, defaultChain)
	}
	if got := ReadingFontFamily("Songti SC"); got != "Songti SC, "+defaultChain {
		t.Fatalf("ReadingFontFamily(Songti SC) = %q, want chosen first then the default chain", got)
	}
	if got := ReadingFontFamily(defaultChain); got != defaultChain {
		t.Fatalf("ReadingFontFamily(default chain) = %q, want it unchanged", got)
	}
}

// TestGeistIsRegistered checks that the bundled Geist faces reach MyGo's font
// list under one non-monospaced family, and that the chooser offers system
// families rather than the app's own bundled face.
func TestGeistIsRegistered(t *testing.T) {
	registered := false
	for _, f := range ui.FontFamilies() {
		if f.Name == GeistFont {
			registered = true
			if !f.Registered {
				t.Fatal("Geist is listed but not marked as bundled")
			}
			if f.Monospaced {
				t.Fatal("Geist is listed as monospaced")
			}
		}
	}
	if !registered {
		t.Fatalf("bundled %q family is missing from FontFamilies", GeistFont)
	}
	for _, name := range ReadingFontChoices() {
		if name == GeistFont {
			t.Fatal("ReadingFontChoices offered the bundled family as a system font")
		}
	}
}

// TestArticleTypeForSizeWithFamily checks that a reader's chosen reading font
// reaches every prose role while a code block keeps the monospace face, and
// that an empty family restores the default chain.
func TestArticleTypeForSizeWithFamily(t *testing.T) {
	chain := ReadingFontFamily("Songti SC")
	scale := ArticleTypeForSizeWithFamily(16, chain)
	for name, role := range map[string]TextStyle{
		"title": scale.Title,
		"h1":    scale.Heading1,
		"h2":    scale.Heading2,
		"h3":    scale.Heading3,
		"h4":    scale.Heading4,
		"h5":    scale.Heading5,
		"h6":    scale.Heading6,
		"body":  scale.Body,
		"quote": scale.Quote,
	} {
		if role.Family != chain {
			t.Errorf("%s family = %q, want %q", name, role.Family, chain)
		}
	}
	if scale.Code.Family != MonoFont {
		t.Fatalf("code family = %q, want %q", scale.Code.Family, MonoFont)
	}
	if !strings.HasPrefix(chain, "Songti SC, ") || !strings.HasSuffix(chain, DefaultReadingFont) {
		t.Fatalf("chosen chain %q does not lead with the pick and keep the default fallback", chain)
	}
	if got := ArticleTypeForSizeWithFamily(16, ""); got != ArticleTypeForSize(16) {
		t.Fatalf("an empty family built %+v, want the default rung %+v", got, ArticleTypeForSize(16))
	}
}
