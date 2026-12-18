package ui

import "testing"

// TestArticleTypeLadder pins the reading view's five steps and each step's
// whole page: the body sizes the control offers (14, 16, 18, 20 and 22 pt, the
// article stylesheet's five), a headline at 1.85 em, six in-body heading levels
// at 2, 1.5, 1.17, 1, 0.83 and 0.67 em that never invert, body and quote at the
// step's own size on the stylesheet's 1.6 leading, a code block a notch under
// the body in the mono face, and the vertical rhythm the step sets: a
// paragraph's 1 em gap and half that again as a heading's extra lead-in. The
// default step is the stylesheet's medium, 16 pt.
func TestArticleTypeLadder(t *testing.T) {
	for _, tc := range []struct {
		name string
		body float32
		want struct {
			title, h1, h2, h3, h4, h5, h6, code, gap, lead float32
		}
	}{
		{"small", 14, struct {
			title, h1, h2, h3, h4, h5, h6, code, gap, lead float32
		}{26, 28, 21, 16.5, 14, 11.5, 11, 13, 14, 7}},
		{"medium", 16, struct {
			title, h1, h2, h3, h4, h5, h6, code, gap, lead float32
		}{29.5, 32, 24, 18.5, 16, 13.5, 11, 15, 16, 8}},
		{"large", 18, struct {
			title, h1, h2, h3, h4, h5, h6, code, gap, lead float32
		}{33.5, 36, 27, 21, 18, 15, 12, 17, 18, 9}},
		{"x-large", 20, struct {
			title, h1, h2, h3, h4, h5, h6, code, gap, lead float32
		}{37, 40, 30, 23.5, 20, 16.5, 13.5, 19, 20, 10}},
		{"xx-large", 22, struct {
			title, h1, h2, h3, h4, h5, h6, code, gap, lead float32
		}{40.5, 44, 33, 25.5, 22, 18.5, 14.5, 20.5, 22, 11}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scale := ArticleTypeForSize(tc.body)
			if scale.Body.Size != tc.body {
				t.Fatalf("ArticleTypeForSize(%v) draws a %v pt body", tc.body, scale.Body.Size)
			}
			if got := scale.Title.Size; got != tc.want.title {
				t.Fatalf("headline = %v pt, want the stylesheet's 1.85 em at %v", got, tc.want.title)
			}
			// The page's headline sits over the second heading level and under
			// the body's first, at every step.
			if !(scale.Heading1.Size > scale.Title.Size && scale.Title.Size > scale.Heading2.Size) {
				t.Fatalf("%s: h1 %v, headline %v, h2 %v: the headline is not between the first levels",
					tc.name, scale.Heading1.Size, scale.Title.Size, scale.Heading2.Size)
			}
			for _, want := range []struct {
				name string
				got  TextStyle
				size float32
			}{
				{"h1", scale.Heading1, tc.want.h1},
				{"h2", scale.Heading2, tc.want.h2},
				{"h3", scale.Heading3, tc.want.h3},
				{"h4", scale.Heading4, tc.want.h4},
				{"h5", scale.Heading5, tc.want.h5},
				{"h6", scale.Heading6, tc.want.h6},
			} {
				if want.got.Size != want.size {
					t.Fatalf("%s = %v pt, want %v", want.name, want.got.Size, want.size)
				}
				if want.got.Weight != Semibold || want.got.Family != DefaultReadingFont || want.got.Tracking != 0 {
					t.Fatalf("%s: %v/%q/%.2f, want the default reading face, Semibold, no tracking",
						want.name, want.got.Weight, want.got.Family, want.got.Tracking)
				}
				if want.got.LineHeight < want.got.Size {
					t.Fatalf("%s: the %v line height is under its %v size",
						want.name, want.got.LineHeight, want.got.Size)
				}
			}
			// Every level is smaller than the one above it, and no heading is
			// under the type scale's 11 pt floor.
			if !(scale.Heading1.Size > scale.Heading2.Size && scale.Heading2.Size > scale.Heading3.Size &&
				scale.Heading3.Size > scale.Heading4.Size && scale.Heading4.Size > scale.Heading5.Size &&
				scale.Heading5.Size > scale.Heading6.Size) {
				t.Fatalf("%s: the heading ladder inverts: %v, %v, %v, %v, %v, %v", tc.name,
					scale.Heading1.Size, scale.Heading2.Size, scale.Heading3.Size,
					scale.Heading4.Size, scale.Heading5.Size, scale.Heading6.Size)
			}
			if scale.Heading6.Size < 11 {
				t.Fatalf("%s: the sixth level draws at %v pt, under the 11 pt floor", tc.name, scale.Heading6.Size)
			}
			// Body and quote take the step itself on its 1.6 leading.
			wantBody := TextStyle{Family: DefaultReadingFont, Size: tc.body, LineHeight: roundHalf(tc.body * 1.6), Weight: Regular}
			if scale.Body != wantBody {
				t.Fatalf("%s: body = %+v, want %+v", tc.name, scale.Body, wantBody)
			}
			if scale.Quote != scale.Body {
				t.Fatalf("%s: quote %v, want the body's own %v", tc.name, scale.Quote, scale.Body)
			}
			if scale.Code.Size != tc.want.code || scale.Code.Family != MonoFont || scale.Code.Size >= scale.Body.Size {
				t.Fatalf("%s: code %v (%q), want %v in the mono face under the %v body",
					tc.name, scale.Code, scale.Code.Family, tc.want.code, scale.Body.Size)
			}
			// The rhythm is the paragraph's own margin: 1 em between blocks and
			// half that again as a heading's extra lead-in.
			if scale.BlockGap != tc.want.gap {
				t.Fatalf("%s: block gap = %v, want the step's 1 em of %v", tc.name, scale.BlockGap, tc.want.gap)
			}
			if scale.HeadingGap != tc.want.lead {
				t.Fatalf("%s: heading lead-in = %v, want %v", tc.name, scale.HeadingGap, tc.want.lead)
			}
		})
	}

	wantSizes := []float32{14, 16, 18, 20, 22}
	if len(ArticleSizes) != len(wantSizes) || len(articleTypes) != len(wantSizes) {
		t.Fatalf("ArticleSizes = %v over %d rungs, want the five steps %v", ArticleSizes, len(articleTypes), wantSizes)
	}
	for i, want := range wantSizes {
		if ArticleSizes[i] != want {
			t.Fatalf("ArticleSizes[%d] = %v, want %v", i, ArticleSizes[i], want)
		}
		if got := articleTypes[i].Body.Size; got != want {
			t.Fatalf("rung %d: body %v, want %v", i, got, want)
		}
		if got := ArticleStep(want); got != i {
			t.Fatalf("rung %d maps to step %d", i, got)
		}
		if i > 0 {
			prev := articleTypes[i-1]
			if articleTypes[i].BlockGap <= prev.BlockGap || articleTypes[i].HeadingGap <= prev.HeadingGap {
				t.Fatalf("rung %d: the gaps do not ladder: %v/%v after %v/%v",
					i, articleTypes[i].BlockGap, articleTypes[i].HeadingGap, prev.BlockGap, prev.HeadingGap)
			}
		}
	}
	// The default step is the stylesheet's medium step, not the middle of five:
	// a reader who never chose starts at 16 pt.
	if DefaultArticleSize != 16 {
		t.Fatalf("DefaultArticleSize = %v, want the 16 pt medium step", DefaultArticleSize)
	}
	mid := articleTypes[1]
	if mid.Title != ArticleTitle || mid.Heading1 != ArticleHeading1 || mid.Heading2 != ArticleHeading2 ||
		mid.Heading3 != ArticleHeading3 || mid.Heading4 != ArticleHeading4 ||
		mid.Heading5 != ArticleHeading5 || mid.Heading6 != ArticleHeading6 ||
		mid.Body != ArticleBody || mid.Quote != ArticleQuote || mid.Code != ArticleCode {
		t.Fatalf("the default rung is not the published Article tokens: %+v", mid)
	}
}

// TestArticleHeadingLevels pins which role each heading level draws with: one
// role per level from 1 to 6, and the sixth for a deeper level a caller did not
// clamp, so a body never loses a heading's styling.
func TestArticleHeadingLevels(t *testing.T) {
	scale := ArticleTypeForSize(DefaultArticleSize)
	for _, tc := range []struct {
		level int
		want  TextStyle
	}{
		{1, scale.Heading1},
		{2, scale.Heading2},
		{3, scale.Heading3},
		{4, scale.Heading4},
		{5, scale.Heading5},
		{6, scale.Heading6},
		{7, scale.Heading6},
	} {
		if got := scale.HeadingFor(tc.level); got != tc.want {
			t.Errorf("level %d draws with %+v, want %+v", tc.level, got, tc.want)
		}
	}
	// A scale carries the whole page, so no role is left at zero.
	for _, scale := range articleTypes {
		if scale.Title.Size == 0 || scale.Heading1.Size == 0 || scale.Heading2.Size == 0 ||
			scale.Heading3.Size == 0 || scale.Heading4.Size == 0 || scale.Heading5.Size == 0 ||
			scale.Heading6.Size == 0 || scale.Body.Size == 0 || scale.Quote.Size == 0 ||
			scale.Code.Size == 0 || scale.BlockGap == 0 || scale.HeadingGap == 0 {
			t.Fatalf("a rung leaves a role unset: %+v", scale)
		}
	}
}

// TestArticleTypeForSize pins which step a stored size reads as: any offered
// size keeps its own rung, a size between two takes the nearer one and a tie
// the larger, and a size that names nothing, as a first launch stores, takes
// the default (medium) step - not the middle of the five.
func TestArticleTypeForSize(t *testing.T) {
	for _, tc := range []struct {
		name  string
		size  float32
		index int
		want  float32
	}{
		{"first launch", 0, 1, 16},
		{"smallest", 14, 0, 14},
		{"just under a step", 13, 0, 14},
		{"tie rounds up", 15, 1, 16},
		{"medium", 16, 1, 16},
		{"tie above the medium", 17, 2, 18},
		{"x-large", 20, 3, 20},
		{"xx-large", 22, 4, 22},
		{"past the top", 30, 4, 22},
		{"below the floor", 4, 0, 14},
		{"a negative size", -3, 1, 16},
	} {
		scale := ArticleTypeForSize(tc.size)
		if scale.Body.Size != tc.want || ArticleStep(scale.Body.Size) != tc.index {
			t.Errorf("%s: ArticleTypeForSize(%v) = step %d at %v, want step %d at %v",
				tc.name, tc.size, ArticleStep(scale.Body.Size), scale.Body.Size, tc.index, tc.want)
		}
		if got := NormalizeArticleSize(tc.size); got != tc.want {
			t.Errorf("%s: NormalizeArticleSize(%v) = %v, want %v", tc.name, tc.size, got, tc.want)
		}
	}
}
