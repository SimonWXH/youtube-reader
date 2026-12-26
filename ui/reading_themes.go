package ui

import "github.com/egoist/mygo/ui"

// ReadingTheme defines the surface, text, highlight, and same-hue AI card
// tokens for the RSS and Read Later reading views.
type ReadingTheme struct {
	ID             string
	NameZh         string
	NameEn         string
	Dark           bool
	Bg             ui.Color
	Fg             ui.Color
	Muted          ui.Color
	Border         ui.Color
	Highlight      ui.Color
	AIBg           ui.Color
	AIBorder       ui.Color
	AIAccent       ui.Color
	AIBadgeBg      ui.Color
	AIChipOnBg     ui.Color
	AIChipOnBorder ui.Color
	AIChipOnFg     ui.Color
	AIDivider      ui.Color
}

// DefaultReadingThemeID is the reading theme used before the user chooses one.
const DefaultReadingThemeID = "soft"

// ReadingThemes lists the four reading themes from folio-macos-clean.html:
// Soft (柔和), Slate (青灰), Ink (墨白), and Night (夜间).
var ReadingThemes = []ReadingTheme{
	{
		ID:             "soft",
		NameZh:         "柔和",
		NameEn:         "Soft",
		Bg:             ui.Hex("#F4EFE4"),
		Fg:             ui.Hex("#2B2620"),
		Muted:          ui.RGBA(38, 34, 30, 0.62),
		Border:         ui.Hex("#E1D8C5"),
		Highlight:      ui.RGBA(242, 198, 72, 0.45),
		AIBg:           ui.Hex("#EAE1CE"),
		AIBorder:       ui.Hex("#D8CBB2"),
		AIAccent:       ui.Hex("#7D5324"),
		AIBadgeBg:      ui.RGBA(125, 83, 36, 0.13),
		AIChipOnBg:     ui.Hex("#E6DAC2"),
		AIChipOnBorder: ui.Hex("#CEBE9E"),
		AIChipOnFg:     ui.Hex("#5E3D18"),
		AIDivider:      ui.RGBA(98, 69, 34, 0.13),
	},
	{
		ID:             "slate",
		NameZh:         "青灰",
		NameEn:         "Slate",
		Bg:             ui.Hex("#EBF0F3"),
		Fg:             ui.Hex("#1E2930"),
		Muted:          ui.RGBA(38, 34, 30, 0.62),
		Border:         ui.Hex("#D2DCE2"),
		Highlight:      ui.RGBA(242, 198, 72, 0.45),
		AIBg:           ui.Hex("#DFE8EE"),
		AIBorder:       ui.Hex("#C4D3DC"),
		AIAccent:       ui.Hex("#335C72"),
		AIBadgeBg:      ui.RGBA(51, 92, 114, 0.13),
		AIChipOnBg:     ui.Hex("#D5E2EA"),
		AIChipOnBorder: ui.Hex("#B4C8D4"),
		AIChipOnFg:     ui.Hex("#234556"),
		AIDivider:      ui.RGBA(35, 69, 86, 0.12),
	},
	{
		ID:             "ink",
		NameZh:         "墨白",
		NameEn:         "Ink",
		Bg:             ui.Hex("#FFFFFF"),
		Fg:             ui.Hex("#16181A"),
		Muted:          ui.RGBA(38, 34, 30, 0.62),
		Border:         ui.Hex("#E4E7EB"),
		Highlight:      ui.RGBA(255, 224, 102, 0.55),
		AIBg:           ui.Hex("#F5F6F8"),
		AIBorder:       ui.Hex("#E2E5EA"),
		AIAccent:       ui.Hex("#2f6699"),
		AIBadgeBg:      ui.RGBA(47, 102, 153, 0.10),
		AIChipOnBg:     ui.Hex("#e7f0f8"),
		AIChipOnBorder: ui.Hex("#b8d1e6"),
		AIChipOnFg:     ui.Hex("#1f4970"),
		AIDivider:      ui.RGBA(22, 24, 26, 0.08),
	},
	{
		ID:             "night",
		NameZh:         "夜间",
		NameEn:         "Night",
		Dark:           true,
		Bg:             ui.Hex("#141619"),
		Fg:             ui.Hex("#DDE1E6"),
		Muted:          ui.RGBA(221, 225, 230, 0.62),
		Border:         ui.Hex("#2A2F36"),
		Highlight:      ui.RGBA(255, 214, 70, 0.28),
		AIBg:           ui.Hex("#1C2026"),
		AIBorder:       ui.Hex("#2D333C"),
		AIAccent:       ui.Hex("#8FB5C6"),
		AIBadgeBg:      ui.RGBA(143, 181, 198, 0.15),
		AIChipOnBg:     ui.RGBA(143, 181, 198, 0.16),
		AIChipOnBorder: ui.RGBA(143, 181, 198, 0.34),
		AIChipOnFg:     ui.Hex("#B8D6E3"),
		AIDivider:      ui.RGBA(221, 225, 230, 0.10),
	},
}

// ReadingThemeByID returns the matching reading theme, falling back to Soft.
func ReadingThemeByID(id string) ReadingTheme {
	for _, rt := range ReadingThemes {
		if rt.ID == id {
			return rt
		}
	}
	return ReadingThemes[0]
}
