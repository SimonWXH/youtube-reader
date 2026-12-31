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

// oklch is a CSS oklch() color: lightness 0..1, chroma, and hue in degrees.
type oklch struct {
	L float64
	C float64
	H float64
}

func srgbChannelToLinear(v uint8) float64 {
	s := float64(v) / 255
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

func linearChannelToSRGB(v float64) uint8 {
	v = clamp01(v, 0, 1)
	if v <= 0.0031308 {
		return uint8(math.Round(12.92 * v * 255))
	}
	return uint8(math.Round((1.055*math.Pow(v, 1/2.4) - 0.055) * 255))
}

// srgbToOKLch converts an opaque sRGB color to OKLch using the published
// Ottosson matrices (https://bottosson.github.io/posts/oklab/).
func srgbToOKLch(c ui.Color) oklch {
	r := srgbChannelToLinear(c.R)
	g := srgbChannelToLinear(c.G)
	b := srgbChannelToLinear(c.B)
	l := 0.4122214708*r + 0.5363325363*g + 0.0514459929*b
	m := 0.2119034982*r + 0.6806995451*g + 0.1073969566*b
	s := 0.0883024619*r + 0.2817188376*g + 0.6299787005*b
	l_ := math.Cbrt(l)
	m_ := math.Cbrt(m)
	s_ := math.Cbrt(s)
	L := 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_
	a := 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_
	b_ := 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_
	h := math.Atan2(b_, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return oklch{L: L, C: math.Hypot(a, b_), H: h}
}

func oklchLinearRGB(o oklch) (r, g, b float64) {
	rad := o.H * math.Pi / 180
	a := o.C * math.Cos(rad)
	b_ := o.C * math.Sin(rad)
	l_ := o.L + 0.3963377774*a + 0.2158037573*b_
	m_ := o.L - 0.1055613458*a - 0.0638541728*b_
	s_ := o.L - 0.0894841775*a - 1.2914855480*b_
	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_
	return 4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s
}

func inSRGBGamut(r, g, b float64) bool {
	const eps = 1e-4
	return r >= -eps && r <= 1+eps && g >= -eps && g <= 1+eps && b >= -eps && b <= 1+eps
}

// oklchToColor converts OKLch to sRGB, reducing chroma only when the color
// falls outside the sRGB gamut (the CSS oklch() gamut behavior).
func oklchToColor(o oklch) ui.Color {
	o.L = clamp01(o.L, 0, 1)
	if o.C < 0 {
		o.C = 0
	}
	r, g, b := oklchLinearRGB(o)
	if !inSRGBGamut(r, g, b) {
		lo, hi := 0.0, o.C
		for range 18 {
			mid := (lo + hi) / 2
			rr, gg, bb := oklchLinearRGB(oklch{L: o.L, C: mid, H: o.H})
			if inSRGBGamut(rr, gg, bb) {
				lo = mid
			} else {
				hi = mid
			}
		}
		r, g, b = oklchLinearRGB(oklch{L: o.L, C: lo, H: o.H})
	}
	return ui.RGB(linearChannelToSRGB(r), linearChannelToSRGB(g), linearChannelToSRGB(b))
}

// mixOklch implements CSS color-mix(in oklch, a pctA%, b): lightness and
// chroma interpolate linearly and hue follows the shorter arc.
func mixOklch(a, b ui.Color, pctA float64) ui.Color {
	oa, ob := srgbToOKLch(a), srgbToOKLch(b)
	w := clamp01(pctA, 0, 1)
	// An achromatic endpoint has a powerless hue, so the chromatic side keeps
	// its hue instead of bending toward 0 degrees.
	var h float64
	switch {
	case oa.C < 1e-6 && ob.C < 1e-6:
		h = 0
	case oa.C < 1e-6:
		h = ob.H
	case ob.C < 1e-6:
		h = oa.H
	default:
		delta := math.Mod(ob.H-oa.H+540, 360) - 180
		h = math.Mod(oa.H+delta*(1-w)+360, 360)
	}
	return oklchToColor(oklch{
		L: oa.L*w + ob.L*(1-w),
		C: oa.C*w + ob.C*(1-w),
		H: h,
	})
}

// paletteAccent derives the accent from a preset's seed color in OKLch: the
// scheme style scales chroma between its bounds and lightness stays readable
// against AccentText.
func paletteAccent(seed oklch, dark bool, st SchemeStyle, ink ui.Color) ui.Color {
	l := clamp01(seed.L, 0.42, 0.56)
	c := clamp01(seed.C*st.PSatMul, st.PMin*0.12, st.PMax*0.16)
	if dark {
		l = clamp01(seed.L, 0.68, 0.78)
		c = clamp01(seed.C*st.PSatMul*0.85, st.PMin*0.10, st.PMax*0.14)
	}
	accent := oklchToColor(oklch{L: l, C: c, H: seed.H})
	step := -0.005
	if dark {
		step = 0.005
	}
	for range 60 {
		if srgbContrast(ink, accent) >= 4.5 {
			break
		}
		if !dark && l <= 0.25 {
			break
		}
		if dark && l >= 0.92 {
			break
		}
		l += step
		accent = oklchToColor(oklch{L: l, C: c, H: seed.H})
	}
	return accent
}

// hslToColor converts HSL (hue in degrees 0..360, sat/light in 0..1) to an
// opaque sRGB Color, matching applyAppearanceTokens() in folio-macos-clean.html.
func hslToColor(h, s, l float64) ui.Color {
	s = clamp01(s, 0, 1)
	l = clamp01(l, 0, 1)
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return ui.RGB(
		uint8(math.Round((r+m)*255)),
		uint8(math.Round((g+m)*255)),
		uint8(math.Round((b+m)*255)),
	)
}

// NewTokensForPalette derives a full Tokens set for one of the 8 preset
// palettes × 4 scheme styles across light and dark appearances, matching
// applyAppearanceTokens() in folio-macos-clean.html. The default Nordic +
// Tonal Spot combination preserves the exact baseline tokens.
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
		t.AccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.45, 0.14, 0.36), 0.24)
		t.OnAccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.55, 0.18, 0.48), 0.86)
		return t
	}

	lightNeutralSat := clamp01(st.NSat*0.5, 0.02, 0.08)
	if pal.ID == DefaultPaletteID && st.ID == DefaultSchemeStyle {
		lightNeutralSat = 0.06
	}
	if pal.ID == DefaultPaletteID {
		t.App = ui.Hex("#f7f7f5")
		t.Sidebar = ui.Hex("#f1f1ee")
		t.SurfaceAlt = ui.Hex("#f4f4f1")
		t.SurfaceHover = ui.Hex("#e9e9e5")
		t.Border = ui.Hex("#d9d9d4")
		t.BorderSoft = ui.Hex("#e6e6e1")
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
	if pal.ID == DefaultPaletteID && st.ID == DefaultSchemeStyle {
		t.Accent = ui.Hex("#2f6699")
		t.AccentSoft = ui.Hex("#e5eff7")
		t.OnAccentSoft = ui.Hex("#1c4469")
	} else {
		l := 0.36
		t.Accent = hslToColor(pal.Hue, pSat, l)
		for l > 0.20 && srgbContrast(t.AccentText, t.Accent) < 4.5 {
			l -= 0.01
			t.Accent = hslToColor(pal.Hue, pSat, l)
		}
		t.AccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.46, 0.14, 0.42), 0.91)
		t.OnAccentSoft = hslToColor(pal.Hue, clamp01(pSat*0.8, 0.25, 0.65), 0.22)
	}
	t.Focus = t.Accent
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

// MixOklch exposes CSS color-mix(in oklch, a pctA%, b) so app rendering uses
// the same hue interpolation as the design prototype's token blends.
func MixOklch(a, b ui.Color, pctA float64) ui.Color {
	return mixOklch(a, b, pctA)
}
