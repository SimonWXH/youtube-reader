package main

import (
	"math"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo/ui"
	mui "github.com/simon/youtube-reader/ui"
)

// The prototype balances its three wrapping headline roles (video card
// titles, RSS/Read Later list titles, and the article headline) with
// text-wrap: balance. MyGo wraps greedily, so the last line would hold a
// couple of characters and the break would not match the design board. This
// finds the narrowest width that keeps the same line count as the full
// measure, which is the split CSS balance produces for short titles: both
// lines end up about equally full while the block stays left aligned.
var balancedWidthCache sync.Map

func balancedWrapWidth(c *ui.Context, style mui.TextStyle, text string, maxWidth float32) float32 {
	if maxWidth <= 0 || strings.TrimSpace(text) == "" {
		return maxWidth
	}
	family := style.Family
	if family == "" {
		family = mui.SFFont
	}
	key := struct {
		family   string
		size     float32
		weight   int
		tracking float32
		max      float32
		text     string
	}{family, style.Size, int(style.Weight), style.Tracking, maxWidth, text}
	if cached, ok := balancedWidthCache.Load(key); ok {
		return cached.(float32)
	}
	tokens := balancedTokens(text)
	widths := make([]float32, len(tokens))
	var total float32
	for i, token := range tokens {
		span := ui.Span{Text: token, Font: family, Size: style.Size, Weight: int(style.Weight), LetterSpacing: style.Tracking}
		w, _ := c.MeasureText(0, span)
		widths[i] = w
		total += w
	}
	result := maxWidth
	if total > maxWidth {
		lines := balancedLineCount(widths, maxWidth)
		if lines > 1 {
			lo := maxWidth / float32(lines)
			hi := maxWidth
			for i := 0; i < 18; i++ {
				mid := (lo + hi) / 2
				if balancedLineCount(widths, mid) <= lines {
					hi = mid
				} else {
					lo = mid
				}
			}
			if hi < maxWidth {
				result = hi + 0.5
			}
		}
	}
	balancedWidthCache.Store(key, result)
	return result
}

// balancedTitleLines splits a two-line card title at the point that minimises
// the wider line's measured width, then returns the text with an explicit
// newline. The explicit break keeps the engine's greedy wrapper from turning
// a balanced two-line title into three clipped lines, which happened when the
// engine's line-breaking rules disagreed with the token model by a few points.
func balancedTitleLines(c *ui.Context, style mui.TextStyle, text string, maxWidth float32) string {
	if maxWidth <= 0 || strings.TrimSpace(text) == "" {
		return text
	}
	family := style.Family
	if family == "" {
		family = mui.SFFont
	}
	tokens := balancedTokens(text)
	widths := make([]float32, len(tokens))
	var total float32
	for i, token := range tokens {
		span := ui.Span{Text: token, Font: family, Size: style.Size, Weight: int(style.Weight), LetterSpacing: style.Tracking}
		w, _ := c.MeasureText(0, span)
		widths[i] = w
		total += w
	}
	if total <= maxWidth || len(tokens) < 2 {
		return text
	}
	// Leave a small margin for shaping differences between isolated token
	// measurement and full-line rendering.
	limit := maxWidth * 0.96
	best := -1
	bestMax := float32(math.MaxFloat32)
	for i := 1; i < len(tokens); i++ {
		var left, right float32
		for _, w := range widths[:i] {
			left += w
		}
		for _, w := range widths[i:] {
			right += w
		}
		if left > limit || right > limit {
			continue
		}
		if w := max(left, right); w < bestMax {
			bestMax = w
			best = i
		}
	}
	if best < 0 {
		return text
	}
	line1 := strings.TrimRight(strings.Join(tokens[:best], ""), " \t")
	line2 := strings.TrimLeft(strings.Join(tokens[best:], ""), " \t")
	if line1 == "" || line2 == "" {
		return text
	}
	return line1 + "\n" + line2
}

// balancedTokens splits text at the break opportunities a browser uses for
// CJK and Latin titles: each CJK glyph is a break opportunity, while Latin
// words keep their letters (and trailing space) together.
func balancedTokens(text string) []string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case r == ' ' || r == '\t':
			cur.WriteRune(r)
			flush()
		case r >= 0x2E80 || unicode.Is(unicode.Han, r):
			if isClosingCJK(r) && len(tokens) > 0 {
				tokens[len(tokens)-1] += string(r)
				continue
			}
			flush()
			tokens = append(tokens, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return tokens
}

func isClosingCJK(r rune) bool {
	switch r {
	case '，', '。', '、', '；', '：', '？', '！', '）', '》', '」', '』', '】', '”', '’':
		return true
	}
	return false
}

func balancedLineCount(widths []float32, maxWidth float32) int {
	lines := 1
	var used float32
	for _, w := range widths {
		if used > 0 && used+w > maxWidth+0.01 {
			lines++
			used = 0
		}
		used += w
	}
	return lines
}
