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

// NewTokensForPalette derives a full Tokens set for one of the 8 preset
// palettes × 4 scheme styles across light and dark appearances. The default
// Nordic + Tonal Spot combination preserves the exact baseline tokens; other
// combinations tint the prototype's warm neutrals with the preset color and
// derive accent roles with OKLch color-mix math.
func NewTokensForPalette(base *ui.Theme, prefersDark bool, paletteID, schemeStyle string) Tokens {
	if (paletteID == "" || paletteID == DefaultPaletteID) && (schemeStyle == "" || schemeStyle == DefaultSchemeStyle) {
		return NewTokens(base, prefersDark)
	}
	pal := PaletteByID(paletteID)
	st := SchemeStyleByID(schemeStyle)
	seedColor := ui.Hex(pal.Hex)
	seed := srgbToOKLch(seedColor)

	t := NewTokens(base, prefersDark)
	if prefersDark {
		tint := clamp01(st.NSat*0.80, 0.02, 0.10)
		t.App = mixOklch(seedColor, ui.Hex("#191a1c"), tint)
		t.Sidebar = mixOklch(seedColor, ui.Hex("#1f2023"), clamp01(tint*1.1, 0, 0.11))
		t.Surface = mixOklch(seedColor, ui.Hex("#25272b"), clamp01(tint*1.25, 0, 0.12))
		t.SurfaceAlt = mixOklch(seedColor, ui.Hex("#2c2e33"), clamp01(tint*1.25, 0, 0.12))
		t.SurfaceHover = mixOklch(seedColor, ui.Hex("#34373e"), clamp01(tint*1.35, 0, 0.13))
		t.PillActive = mixOklch(seedColor, ui.Hex("#2e3137"), clamp01(tint*1.25, 0, 0.12))
		t.Border = mixOklch(seedColor, ui.Hex("#3a3d43"), clamp01(tint*1.6, 0, 0.16))
		t.BorderSoft = mixOklch(seedColor, ui.Hex("#303237"), clamp01(tint*1.3, 0, 0.13))
		t.Accent = paletteAccent(seed, true, st, t.AccentText)
		t.Focus = t.Accent
		t.AccentSoft = mixOklch(t.Accent, t.Surface, 0.18)
		t.OnAccentSoft = mixOklch(t.Text, t.Accent, 0.70)
		return t
	}

	tint := clamp01(st.NSat*0.24, 0.008, 0.03)
	t.App = mixOklch(seedColor, ui.Hex("#f7f7f5"), tint)
	t.Sidebar = mixOklch(seedColor, ui.Hex("#f1f1ee"), clamp01(tint*1.1, 0, 0.035))
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceAlt = mixOklch(seedColor, ui.Hex("#f5f5f3"), tint)
	t.SurfaceHover = mixOklch(seedColor, ui.Hex("#eaeae6"), clamp01(tint*1.1, 0, 0.035))
	t.PillActive = ui.Hex("#ffffff")
	t.Border = mixOklch(seedColor, ui.Hex("#d9d9d4"), clamp01(tint*1.8, 0, 0.06))
	t.BorderSoft = mixOklch(seedColor, ui.Hex("#e6e6e1"), clamp01(tint*1.4, 0, 0.045))
	t.Accent = paletteAccent(seed, false, st, t.AccentText)
	t.Focus = t.Accent
	t.AccentSoft = mixOklch(t.Accent, t.Surface, 0.12)
	t.OnAccentSoft = mixOklch(t.Accent, t.Text, 0.55)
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
