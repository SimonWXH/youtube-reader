package ui

import (
	"embed"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// GeistFont is the bundled Latin reading family. Geist is Copyright (c) 2023
// Vercel, in collaboration with basement.studio, licensed under SIL OFL 1.1;
// its license ships beside the font files in ui/fonts/LICENSE.txt.
const GeistFont = "Geist"

// DefaultReadingFont is the reading font chain used before the reader picks
// one: bundled Geist for Latin, then the two CJK reading faces named in the
// design direction when they are installed, and the system's own fallback
// after them. MyGo resolves a comma-separated family list per glyph, so a
// missing Chinese face falls through without leaving tofu.
const DefaultReadingFont = GeistFont + ", LXGW WenKai, Sarasa UI SC"

//go:embed fonts/Geist-Regular.ttf fonts/Geist-Medium.ttf fonts/Geist-SemiBold.ttf
var geistFontFiles embed.FS

// init registers the three Geist weights before any window is built. MyGo's
// RegisterFont matches a weight among the faces registered under one family, so
// all three share GeistFont rather than appearing as three unrelated families.
func init() {
	for _, file := range []string{
		"fonts/Geist-Regular.ttf",
		"fonts/Geist-Medium.ttf",
		"fonts/Geist-SemiBold.ttf",
	} {
		data, err := geistFontFiles.ReadFile(file)
		if err != nil {
			panic(fmt.Sprintf("ui: read bundled Geist font %s: %v", file, err))
		}
		if err := ui.RegisterFont(data, GeistFont); err != nil {
			panic(fmt.Sprintf("ui: register bundled Geist font %s: %v", file, err))
		}
	}
}

// ReadingFontFamily returns the family chain for reading text when the reader
// picked selected in Settings. An empty selection is the default chain; any
// other family leads and the default chain remains as its fallback, so a font
// that lacks Han or Latin glyphs still resolves instead of dropping them.
func ReadingFontFamily(selected string) string {
	selected = strings.TrimSpace(selected)
	if selected == "" || selected == DefaultReadingFont {
		return DefaultReadingFont
	}
	return selected + ", " + DefaultReadingFont
}

// ReadingFontChoices lists the installed system families a reader can pick as
// the reading font, excluding the app's own bundled family. MyGo already
// returns the system's list deduplicated and sorted without regard to case.
func ReadingFontChoices() []string {
	families := ui.FontFamilies()
	out := make([]string, 0, len(families))
	for _, f := range families {
		if f.Registered || strings.TrimSpace(f.Name) == "" {
			continue
		}
		out = append(out, f.Name)
	}
	return out
}
