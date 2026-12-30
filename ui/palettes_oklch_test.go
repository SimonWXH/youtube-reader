package ui

import (
	"math"
	"testing"

	muic "github.com/egoist/mygo/ui"
)

// TestOKLchColorMixMatchesCSS checks the OKLch conversion and the CSS
// color-mix(in oklch, a pct%, b) interpolation against published reference
// results: neutral lightness interpolation, hue following the shorter arc,
// and achromatic endpoints keeping the chromatic side's hue.
func TestOKLchColorMixMatchesCSS(t *testing.T) {
	got := srgbToOKLch(muic.Hex("#4F7A8A"))
	if math.Abs(got.L-0.554) > 0.002 || math.Abs(got.C-0.054) > 0.002 || math.Abs(got.H-223.458) > 0.5 {
		t.Fatalf("srgbToOKLch(#4F7A8A) = %+v, want L 0.554 C 0.054 H 223.458", got)
	}
	for _, hex := range []string{"#4F7A8A", "#3F51B5", "#C75B39", "#ffffff"} {
		want := muic.Hex(hex)
		if round := oklchToColor(srgbToOKLch(want)); round != want {
			t.Fatalf("OKLch round trip of %s = %+v, want %+v", hex, round, want)
		}
	}
	for _, tc := range []struct {
		name string
		a, b muic.Color
		pctA float64
		want muic.Color
	}{
		{"mid gray in OKLch is 50% lightness, not sRGB gray", muic.Hex("#000000"), muic.Hex("#ffffff"), 0.5, muic.Hex("#636363")},
		{"red and blue mix through the shorter hue arc", muic.Hex("#ff0000"), muic.Hex("#0000ff"), 0.5, muic.Hex("#b200b8")},
		{"white keeps the accent hue", muic.Hex("#4F7A8A"), muic.Hex("#ffffff"), 0.12, muic.Hex("#e9eef0")},
		{"full weight returns the first color", muic.Hex("#4F7A8A"), muic.Hex("#ffffff"), 1, muic.Hex("#4F7A8A")},
		{"zero weight returns the second color", muic.Hex("#4F7A8A"), muic.Hex("#ffffff"), 0, muic.Hex("#ffffff")},
	} {
		if got := mixOklch(tc.a, tc.b, tc.pctA); got != tc.want {
			t.Fatalf("%s: mixOklch(%v, %v, %.2f) = %v, want %v", tc.name, tc.a, tc.b, tc.pctA, got, tc.want)
		}
	}
}

// TestPaletteDerivationUsesOKLch checks that non-default palette tokens keep
// the preset seed's hue after OKLch derivation, that scheme styles scale
// chroma, and that Nordic + Tonal Spot keeps the exact baseline tokens.
func TestPaletteDerivationUsesOKLch(t *testing.T) {
	base := NewTokens(nil, false)
	if def := NewTokensForPalette(nil, false, DefaultPaletteID, DefaultSchemeStyle); def != base {
		t.Fatalf("default palette pair = %+v, want baseline tokens %+v", def, base)
	}
	vibrant := NewTokensForPalette(nil, false, "ocean", "vibrant")
	neutral := NewTokensForPalette(nil, false, "ocean", "neutral")
	if vibrant.Accent == base.Accent {
		t.Fatalf("ocean vibrant accent = %+v, want a derived palette accent", vibrant.Accent)
	}
	seed := srgbToOKLch(muic.Hex(PaletteByID("ocean").Hex))
	accent := srgbToOKLch(vibrant.Accent)
	if diff := math.Abs(math.Mod(accent.H-seed.H+540, 360) - 180); diff > 4 {
		t.Fatalf("ocean vibrant accent hue %.1f drifted from seed hue %.1f", accent.H, seed.H)
	}
	if neutralAccent := srgbToOKLch(neutral.Accent); neutralAccent.C >= accent.C {
		t.Fatalf("neutral accent chroma %.3f >= vibrant chroma %.3f, want neutral to desaturate", neutralAccent.C, accent.C)
	}
	soft := srgbToOKLch(vibrant.AccentSoft)
	if soft.L <= 0.85 {
		t.Fatalf("light AccentSoft lightness = %.2f, want a light tint mixed with Surface", soft.L)
	}
	if diff := math.Abs(math.Mod(soft.H-accent.H+540, 360) - 180); diff > 12 {
		t.Fatalf("AccentSoft hue %.1f drifted from accent hue %.1f", soft.H, accent.H)
	}
	dark := NewTokensForPalette(nil, true, "forest", "expressive")
	if dark.Accent == base.Accent {
		t.Fatalf("forest expressive dark accent = %+v, want a derived dark accent", dark.Accent)
	}
}
