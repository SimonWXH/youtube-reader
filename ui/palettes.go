package ui

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Palette defines one of the eight preset appearance palettes from the folio
// macOS design prototype.
type Palette struct {
	ID     string
	NameZh string
	NameEn string
	Hex    string
	Hue    float64
	Sat    float64
}

// SchemeStyle defines how strongly a palette's saturation colors the accent
// and neutral surfaces.
type SchemeStyle struct {
	ID      string
	NameZh  string
	NameEn  string
	PSatMul float64
	PMin    float64
	PMax    float64
	NSat    float64
}

// DefaultPaletteID and DefaultSchemeStyle match the warm Nordic light/dark
// baseline used by the app before the user picks another palette or style.
const (
	DefaultPaletteID   = "nordic"
	DefaultSchemeStyle = "tonal_spot"
)

// PresetPalettes lists the eight preset palettes in design-board order.
var PresetPalettes = []Palette{
	{ID: "nordic", NameZh: "北欧", NameEn: "Nordic", Hex: "#4F7A8A", Hue: 196, Sat: 0.27},
	{ID: "midnight", NameZh: "午夜", NameEn: "Midnight", Hex: "#3F51B5", Hue: 231, Sat: 0.48},
	{ID: "forest", NameZh: "森林", NameEn: "Forest", Hex: "#2E6F4E", Hue: 150, Sat: 0.42},
	{ID: "sunset", NameZh: "日落", NameEn: "Sunset", Hex: "#C75B39", Hue: 14, Sat: 0.55},
	{ID: "rose", NameZh: "玫瑰", NameEn: "Rose", Hex: "#B84A6A", Hue: 343, Sat: 0.43},
	{ID: "lavender", NameZh: "薰衣草", NameEn: "Lavender", Hex: "#6B5BA6", Hue: 253, Sat: 0.30},
	{ID: "slate", NameZh: "岩灰", NameEn: "Slate", Hex: "#52606D", Hue: 209, Sat: 0.18},
	{ID: "ocean", NameZh: "海洋", NameEn: "Ocean", Hex: "#0E6BA8", Hue: 204, Sat: 0.85},
}

// SchemeStyles lists the four derivation styles in design-board order.
var SchemeStyles = []SchemeStyle{
	{ID: "tonal_spot", NameZh: "色调聚焦", NameEn: "Tonal Spot", PSatMul: 1.0, PMin: 0.40, PMax: 0.65, NSat: 0.05},
	{ID: "vibrant", NameZh: "活泼", NameEn: "Vibrant", PSatMul: 1.22, PMin: 0.55, PMax: 0.86, NSat: 0.08},
	{ID: "expressive", NameZh: "鲜艳", NameEn: "Expressive", PSatMul: 1.15, PMin: 0.50, PMax: 0.80, NSat: 0.10},
	{ID: "neutral", NameZh: "中性", NameEn: "Neutral", PSatMul: 0.34, PMin: 0.10, PMax: 0.26, NSat: 0.02},
}

// PaletteByID returns the matching preset palette, falling back to Nordic.
func PaletteByID(id string) Palette {
	for _, p := range PresetPalettes {
		if p.ID == id {
			return p
		}
	}
	return PresetPalettes[0]
}

// SchemeStyleByID returns the matching scheme style, falling back to Tonal Spot.
func SchemeStyleByID(id string) SchemeStyle {
	for _, s := range SchemeStyles {
		if s.ID == id {
			return s
		}
	}
	return SchemeStyles[0]
}

// ResolveThemeDark resolves a saved ThemeMode ("system", "light", "dark")
// against the host system preference.
func ResolveThemeDark(mode string, systemPrefersDark bool) bool {
	switch mode {
	case "light":
		return false
	case "dark":
		return true
	default:
		return systemPrefersDark
	}
}

func clamp01(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// hslToColor converts hue [0, 360), saturation [0, 1], and lightness [0, 1]
// into an opaque sRGB ui.Color.
func hslToColor(h, s, l float64) ui.Color {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	s = clamp01(s, 0, 1)
	l = clamp01(l, 0, 1)
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	toByte := func(v float64) uint8 {
		return uint8(math.Round(clamp01(v+m, 0, 1) * 255))
	}
	return ui.RGB(toByte(r), toByte(g), toByte(b))
}

// NewTokensForPalette derives a full Tokens set for one of the 8 preset
// palettes × 4 scheme styles across light and dark appearances. The default
// Nordic + Tonal Spot combination preserves the exact baseline hex values.
func NewTokensForPalette(base *ui.Theme, prefersDark bool, paletteID, schemeStyle string) Tokens {
	if (paletteID == "" || paletteID == DefaultPaletteID) && (schemeStyle == "" || schemeStyle == DefaultSchemeStyle) {
		return NewTokens(base, prefersDark)
	}
	pal := PaletteByID(paletteID)
	st := SchemeStyleByID(schemeStyle)
	pSat := clamp01(pal.Sat*st.PSatMul, st.PMin, st.PMax)

	t := NewTokens(base, prefersDark)
	if prefersDark {
		t.App = hslToColor(pal.Hue, clamp01(st.NSat*0.6, 0, 0.06), 0.105)
		t.Sidebar = hslToColor(pal.Hue, clamp01(st.NSat*0.65, 0, 0.06), 0.125)
		t.Surface = hslToColor(pal.Hue, clamp01(st.NSat*0.6, 0, 0.06), 0.155)
		t.SurfaceAlt = hslToColor(pal.Hue, clamp01(st.NSat*0.6, 0, 0.06), 0.18)
		t.SurfaceHover = hslToColor(pal.Hue, clamp01(st.NSat*0.6, 0, 0.06), 0.22)
		t.PillActive = hslToColor(pal.Hue, clamp01(st.NSat*0.6, 0, 0.07), 0.195)
		t.Border = hslToColor(pal.Hue, 0.05, 0.24)
		t.BorderSoft = hslToColor(pal.Hue, 0.05, 0.195)
		t.Accent = hslToColor(pal.Hue, clamp01(pSat*0.85, 0.22, 0.72), 0.68)
		t.Focus = t.Accent
		t.AccentText = ui.Hex("#11161c")
		t.AccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.45, 0.14, 0.36), 0.24)
		t.OnAccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.55, 0.18, 0.48), 0.86)
		return t
	}

	lightNeutralSat := clamp01(st.NSat*0.5, 0.02, 0.08)
	if pal.ID == DefaultPaletteID {
		t.App = ui.Hex("#f7f7f5")
		t.Sidebar = ui.Hex("#f1f1ee")
		t.SurfaceAlt = ui.Hex("#f5f5f3")
		t.SurfaceHover = ui.Hex("#e9e9e5")
		t.Border = ui.Hex("#d9d9d4")
		t.BorderSoft = ui.Hex("#e8e8e4")
	} else {
		t.App = hslToColor(pal.Hue, lightNeutralSat, 0.968)
		t.Sidebar = hslToColor(pal.Hue, lightNeutralSat, 0.942)
		t.SurfaceAlt = hslToColor(pal.Hue, lightNeutralSat, 0.955)
		t.SurfaceHover = hslToColor(pal.Hue, lightNeutralSat, 0.91)
		t.Border = hslToColor(pal.Hue, 0.08, 0.85)
		t.BorderSoft = hslToColor(pal.Hue, 0.07, 0.90)
	}
	t.Surface = ui.Hex("#ffffff")
	t.PillActive = ui.Hex("#ffffff")
	accentL := 0.36
	t.Accent = hslToColor(pal.Hue, pSat, accentL)
	t.AccentText = ui.Hex("#ffffff")
	for srgbContrast(t.AccentText, t.Accent) < 4.5 && accentL > 0.20 {
		accentL -= 0.01
		t.Accent = hslToColor(pal.Hue, pSat, accentL)
	}
	t.Focus = t.Accent
	t.AccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.46, 0.14, 0.42), 0.91)
	t.OnAccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.8, 0.25, 0.65), 0.22)
	return t
}

func srgbContrast(fg, bg ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		ch := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= 0.04045 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
	}
	l1, l2 := lum(fg), lum(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}
