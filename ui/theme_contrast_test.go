package ui

import (
	"math"
	"strings"
	"testing"

	muic "github.com/egoist/mygo/ui"
)

// contrastRatio is the WCAG 2.1 contrast ratio for two opaque sRGB colors
// (https://www.w3.org/TR/WCAG21/#dfn-contrast-ratio). It is computed here from
// the published formula instead of using any value from the token layer.
func contrastRatio(fg, bg muic.Color) float64 {
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func relativeLuminance(c muic.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

// TestTokenContrastContracts checks the contrast promises the token comments
// make. The minimum is WCAG 2.1 AA for normal text, 4.5:1, and the expected
// colors come from the prototype, not from the implementations. The prototype's
// light Faint #767980 measures 4.36:1 on Surface, so it is pinned exactly in
// TestBaselineTokensMatchPrototype rather than held to the 4.5 floor.
func TestTokenContrastContracts(t *testing.T) {
	light := NewTokens(nil, false)
	dark := NewTokens(nil, true)
	const min = 4.5

	for _, tc := range []struct {
		name string
		fg   muic.Color
		bg   muic.Color
	}{
		{"light Muted on SurfaceAlt", light.Muted, light.SurfaceAlt},
		{"light Muted on Sidebar", light.Muted, light.Sidebar},
		{"light Muted on App", light.Muted, light.App},
		{"light Warning on Surface", light.Warning, light.Surface},
		{"light Warning on SurfaceAlt", light.Warning, light.SurfaceAlt},
		{"light Warning on App", light.Warning, light.App},
		{"dark Faint on Surface", dark.Faint, dark.Surface},
		{"dark Faint on SurfaceAlt", dark.Faint, dark.SurfaceAlt},
		{"dark Faint on Sidebar", dark.Faint, dark.Sidebar},
		{"dark Faint on App", dark.Faint, dark.App},
		{"dark Muted on SurfaceAlt", dark.Muted, dark.SurfaceAlt},
		{"dark Warning on Surface", dark.Warning, dark.Surface},
		{"dark Warning on SurfaceAlt", dark.Warning, dark.SurfaceAlt},
		{"light Text on PillActive", light.Text, light.PillActive},
		{"light Accent on PillActive", light.Accent, light.PillActive},
		{"dark Text on PillActive", dark.Text, dark.PillActive},
		{"dark Accent on PillActive", dark.Accent, dark.PillActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := contrastRatio(tc.fg, tc.bg)
			if got < min {
				t.Fatalf("contrast ratio %.2f:1, want at least %.1f:1", got, min)
			}
		})
	}

	// The prototype's light Faint is intentionally below AA on white; keep
	// the contrast assertion scoped to the pairs that promise AA.
	if got := contrastRatio(light.Faint, light.Surface); got >= min {
		t.Fatalf("prototype light Faint #767980 contrast %.2f:1 unexpectedly passes AA; update its pinned token", got)
	}
	if got := contrastRatio(muic.Hex("#956c2e"), light.SurfaceAlt); got >= min {
		t.Fatalf("old light Warning contrast ratio %.2f:1 unexpectedly passes; the test no longer proves the correction", got)
	}
}

// TestDisabledFaceUsesAgreedTokens checks the agreed disabled state: the
// SurfaceAlt fill and the Faint label are unchanged, and the edge is Border
// (the gap table's "底改 SurfaceAlt + Border"), not the softer card rule.
func TestDisabledFaceUsesAgreedTokens(t *testing.T) {
	tokens := NewTokens(nil, false)
	face := tokens.Face(Disabled, false, false)
	if face.Background != tokens.SurfaceAlt {
		t.Fatalf("disabled background = %+v, want SurfaceAlt %+v", face.Background, tokens.SurfaceAlt)
	}
	if face.Border != tokens.Border {
		t.Fatalf("disabled border = %+v, want Border %+v", face.Border, tokens.Border)
	}
	if face.Text != tokens.Faint {
		t.Fatalf("disabled text = %+v, want Faint %+v", face.Text, tokens.Faint)
	}
}

// TestPaletteMatrixContrast checks all 8 preset palettes × 4 scheme styles
// across both light and dark appearances against WCAG 2.1 AA (4.5:1) for body
// and accent text, and verifies unknown IDs fall back cleanly to defaults.
func TestPaletteMatrixContrast(t *testing.T) {
	if len(PresetPalettes) != 8 {
		t.Fatalf("PresetPalettes count = %d, want 8", len(PresetPalettes))
	}
	if len(SchemeStyles) != 4 {
		t.Fatalf("SchemeStyles count = %d, want 4", len(SchemeStyles))
	}
	const min = 4.5
	for _, pal := range PresetPalettes {
		for _, st := range SchemeStyles {
			for _, dark := range []bool{false, true} {
				name := pal.ID + "/" + st.ID
				if dark {
					name += "/dark"
				} else {
					name += "/light"
				}
				t.Run(name, func(t *testing.T) {
					tok := NewTokensForPalette(nil, dark, pal.ID, st.ID)
					for _, pair := range []struct {
						label string
						fg    muic.Color
						bg    muic.Color
					}{
						{"Text on App", tok.Text, tok.App},
						{"Text on Surface", tok.Text, tok.Surface},
						{"Text on Sidebar", tok.Text, tok.Sidebar},
						{"Text on PillActive", tok.Text, tok.PillActive},
						{"AccentText on Accent", tok.AccentText, tok.Accent},
						{"OnAccentSoft on AccentSoft", tok.OnAccentSoft, tok.AccentSoft},
						{"Warning on Surface", tok.Warning, tok.Surface},
					} {
						if got := contrastRatio(pair.fg, pair.bg); got < min {
							t.Fatalf("%s contrast %.2f:1, want >= %.1f:1", pair.label, got, min)
						}
					}
				})
			}
		}
	}

	if got := PaletteByID("missing"); got.ID != DefaultPaletteID {
		t.Fatalf("PaletteByID(missing) = %q, want %q", got.ID, DefaultPaletteID)
	}
	if got := SchemeStyleByID("missing"); got.ID != DefaultSchemeStyle {
		t.Fatalf("SchemeStyleByID(missing) = %q, want %q", got.ID, DefaultSchemeStyle)
	}
	if ResolveThemeDark("light", true) {
		t.Fatal("ResolveThemeDark(light, true) = true, want false")
	}
	if !ResolveThemeDark("dark", false) {
		t.Fatal("ResolveThemeDark(dark, false) = false, want true")
	}
	if !ResolveThemeDark("system", true) || ResolveThemeDark("system", false) {
		t.Fatal("ResolveThemeDark(system) did not follow system preference")
	}
}

// TestReadingThemesContrast checks all four reading themes and fallback lookup.
func TestReadingThemesContrast(t *testing.T) {
	if len(ReadingThemes) != 4 {
		t.Fatalf("ReadingThemes count = %d, want 4", len(ReadingThemes))
	}
	for _, rt := range ReadingThemes {
		t.Run(rt.ID, func(t *testing.T) {
			if got := contrastRatio(rt.Fg, rt.Bg); got < 4.5 {
				t.Fatalf("Fg on Bg contrast %.2f:1, want >= 4.5:1", got)
			}
			if got := contrastRatio(rt.AIAccent, rt.AIBg); got < 3.0 {
				t.Fatalf("AIAccent on AIBg contrast %.2f:1, want >= 3.0:1", got)
			}
		})
	}
	if got := ReadingThemeByID("missing"); got.ID != DefaultReadingThemeID {
		t.Fatalf("ReadingThemeByID(missing) = %q, want %q", got.ID, DefaultReadingThemeID)
	}
}

// TestMotionCurvesAndUIFont verifies the exported easing curves and that
// SFFont leads with bundled Geist.
func TestMotionCurvesAndUIFont(t *testing.T) {
	if !strings.HasPrefix(SFFont, GeistFont) {
		t.Fatalf("SFFont = %q, want prefix %q", SFFont, GeistFont)
	}
	for _, curve := range []struct {
		name string
		fn   interface{}
	}{
		{"Ease", Ease},
		{"EaseSpatialDecel", EaseSpatialDecel},
		{"EaseJelly", EaseJelly},
		{"EaseDrawer", EaseDrawer},
		{"EaseExit", EaseExit},
		{"EaseEffectsFast", EaseEffectsFast},
	} {
		if curve.fn == nil {
			t.Fatalf("easing curve %s is nil", curve.name)
		}
	}
}

// TestBaselineTokensMatchPrototype pins the exact light/dark baseline tokens
// and motion durations derived from folio-macos-clean.html (L30–160).
func TestBaselineTokensMatchPrototype(t *testing.T) {
	light := NewTokens(nil, false)
	dark := NewTokens(nil, true)

	for _, tc := range []struct {
		name string
		got  muic.Color
		want muic.Color
	}{
		{"light SurfaceHover", light.SurfaceHover, muic.Hex("#eaeae6")},
		{"light BorderSoft", light.BorderSoft, muic.Hex("#e6e6e1")},
		{"light Accent", light.Accent, muic.Hex("#4F7A8A")},
		{"light Focus", light.Focus, muic.Hex("#4F7A8A")},
		{"light Faint", light.Faint, muic.Hex("#767980")},
		{"light AccentSoft", light.AccentSoft, muic.Hex("#e3edf1")},
		{"light OnAccentSoft", light.OnAccentSoft, muic.Hex("#1f3b45")},
		{"light ModalScrim", light.ModalScrim, muic.RGBA(20, 22, 26, 0.28)},
		{"light ModalShadow", light.ModalShadow, muic.RGBA(20, 22, 26, 0.34)},
		{"dark ModalScrim", dark.ModalScrim, muic.RGBA(0, 0, 0, 0.48)},
		{"dark ModalShadow", dark.ModalShadow, muic.RGBA(0, 0, 0, 0.78)},
		{"light WorkspaceVideo", light.WorkspaceVideo, muic.Hex("#ff0033")},
		{"light WorkspaceRSS", light.WorkspaceRSS, muic.Hex("#2bb24c")},
		{"light WorkspaceReadLater", light.WorkspaceReadLater, muic.Hex("#f46b26")},
		{"light WorkspaceWeChat", light.WorkspaceWeChat, muic.Hex("#35a8ff")},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}

	if ElevationModalOffsetY != 28 || ElevationModalBlur != 64 || ElevationModalSpread != -16 {
		t.Errorf("L2 elevation = (%.0f, %.0f, %.0f), want (28, 64, -16)", ElevationModalOffsetY, ElevationModalBlur, ElevationModalSpread)
	}
	if MotionPopoverOut.Milliseconds() != 130 || MotionDetailIn.Milliseconds() != 420 || MotionDetailOut.Milliseconds() != 220 || MotionModalIn.Milliseconds() != 240 || MotionModalOut.Milliseconds() != 160 || MotionChart.Milliseconds() != 380 {
		t.Errorf("motion durations mismatch prototype values")
	}

	// Quiet illustration tokens
	if light.QuietCard != muic.Hex("#f7f4ee") || dark.QuietCard != muic.Hex("#222326") {
		t.Errorf("QuietCard mismatch: light=%+v dark=%+v", light.QuietCard, dark.QuietCard)
	}
	if light.QuietYellow != muic.Hex("#f2c879") || light.QuietBlue != muic.Hex("#9bb7d4") {
		t.Errorf("Quiet accent tokens mismatch")
	}

	// Layout dimensions and radii
	if TopbarHeight != 40 || RailWidth != 48 || SidebarWidth != 252 || RSSListWidth != 332 || DetailWidth != 348 || RadiusPill != 9 || VideoGridCols != 4 {
		t.Errorf("layout dimension tokens mismatch prototype values")
	}

	// L1/L2 elevation specs
	l1L, l1D := L1Shadow(false), L1Shadow(true)
	l2L, l2D := L2Shadow(false), L2Shadow(true)
	if l1L.StrokeWidth != 0.5 || l1L.Blur != 34 || l1D.Blur != 38 {
		t.Errorf("L1Shadow mismatch: light=%+v dark=%+v", l1L, l1D)
	}
	if l2L.StrokeWidth != 0.5 || l2L.Blur != 64 || l2D.Blur != 72 {
		t.Errorf("L2Shadow mismatch: light=%+v dark=%+v", l2L, l2D)
	}

	// Frame interpolation helpers
	if got := Lerp(10, 20, 0.5); got != 15 {
		t.Errorf("Lerp(10, 20, 0.5) = %v, want 15", got)
	}
	if got := EaseProgress(EaseLinear, 0.25); got != 0.25 {
		t.Errorf("EaseProgress(EaseLinear, 0.25) = %v, want 0.25", got)
	}

	// Soft reading theme muted ink matches prototype rgba(43, 38, 32, 0.62)
	if got := ReadingThemeByID("soft").Muted; got != muic.RGBA(43, 38, 32, 0.62) {
		t.Errorf("soft Muted = %+v, want rgba(43,38,32,0.62)", got)
	}
}
