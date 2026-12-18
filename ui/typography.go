package ui

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// SFFont is the app's interface family: the system font, which is SF Pro on
// macOS with the matching CJK face for Han text. Reading text uses the bundled
// Geist chain from fonts.go instead, so chrome keeps the system's native feel.
const SFFont = "system-ui"

// MonoFont is the system monospace family, used only for file paths.
const MonoFont = "monospace"

// Weight names the three weights the type roles use. MyGo accepts 100-900, but
// new surfaces stay within Regular, Medium, and Semibold: hierarchy comes from
// a step in size and a step in weight, never from Light or Thin. The existing
// Bold call sites in main.go and settings.go are pre-migration and move to
// these roles with their zone.
type Weight int

// Weights.
const (
	Regular  Weight = 400
	Medium   Weight = 500
	Semibold Weight = 600
)

// TextStyle is one named role of the type scale. Family, size, weight, line
// height, tracking, and tabular figures travel together so a surface never
// sets them alone. An empty Family means SFFont. Colour stays a Tokens role.
// No size is below 11 pt; 10 pt is the absolute floor for any future role.
type TextStyle struct {
	Family     string
	Size       float32
	LineHeight float32
	Weight     Weight
	Tracking   float32 // DIPs between characters, as MyGo's LetterSpacing reads it
	Tabular    bool
}

// Apply sets the role's typography on el.
func (s TextStyle) Apply(el ui.Element) ui.Element {
	family := s.Family
	if family == "" {
		family = SFFont
	}
	el = el.Font(family).FontSize(s.Size).FixedLineHeight(s.LineHeight).FontWeight(int(s.Weight)).
		LetterSpacing(s.Tracking)
	if s.Tabular {
		return el.FontFeatures("tnum")
	}
	return el.FontFeatures()
}

// The type scale, the agreed target for every zone; each role's size and line
// height are the design board's values. The board's twelve rows map onto
// these roles: ToolbarTitle, DetailTitle, CardTitle, SectionHeader, Body and
// Control, Secondary, Metadata, Helper, SidebarGroupLabel, EmptyTitle and
// EmptyBody, and MonospacePath. PopoverTitle and PopoverBody are spec-derived
// additions alongside those roles: spec section 6 names a popover title at 13
// Semibold and a popover body at 12 Regular. Call sites that still draw other
// sizes or weights are pre-migration exceptions and do not change the roles.
var (
	// Body is the default reading size for detail descriptions and prose.
	Body = TextStyle{Size: 13, LineHeight: 18, Weight: Regular}
	// Control is button, text field, select, check box, and sidebar row labels.
	Control = TextStyle{Size: 13, LineHeight: 18, Weight: Regular}
	// Secondary is supporting copy such as a refresh stamp or subheading.
	Secondary = TextStyle{Size: 12, LineHeight: 16, Weight: Regular}
	// Metadata is third-level metadata and counts, with tabular figures.
	Metadata = TextStyle{Size: 11, LineHeight: 14, Weight: Medium, Tracking: 0.11, Tabular: true}
	// SectionHeader titles a group inside a panel or the sidebar.
	SectionHeader = TextStyle{Size: 13, LineHeight: 18, Weight: Semibold}
	// DetailTitle is the selected video's title in the detail pane.
	DetailTitle = TextStyle{Size: 15, LineHeight: 20, Weight: Semibold, Tracking: -0.15}
	// ToolbarTitle is the title in the window's toolbar.
	ToolbarTitle = TextStyle{Size: 13, LineHeight: 18, Weight: Semibold}
	// PopoverTitle is the status popover's heading.
	PopoverTitle = TextStyle{Size: 13, LineHeight: 18, Weight: Semibold}
	// PopoverBody is body copy inside the status popover.
	PopoverBody = TextStyle{Size: 12, LineHeight: 16, Weight: Regular}
	// CardTitle is a grid card's two-line title.
	CardTitle = TextStyle{Size: 13, LineHeight: 18, Weight: Semibold}
	// Helper is validation and explanatory copy under a control.
	Helper = TextStyle{Size: 11, LineHeight: 14, Weight: Regular}
	// SidebarGroupLabel names a collapsible sidebar group; never upper-cased
	// and never letter-spaced.
	SidebarGroupLabel = TextStyle{Size: 11, LineHeight: 14, Weight: Semibold}
	// EmptyTitle is an empty state's headline; pair it with EmptyBody.
	EmptyTitle = TextStyle{Size: 15, LineHeight: 20, Weight: Semibold}
	// EmptyBody is an empty state's explanation.
	EmptyBody = TextStyle{Size: 13, LineHeight: 18, Weight: Regular}
	// The reading view's roles follow the article stylesheet the reader is
	// aligned to: the headline at 1.85 em of the body, the six in-body heading
	// levels at 2, 1.5, 1.17, 1, 0.83 and 0.67 em, body and quote at 1 em, and
	// code at 0.9375 em in the mono face. The tokens below pin the default
	// (medium) step, 16 pt; ArticleTypeForSize builds the whole page for any of
	// the five offered steps, and every size is rounded to the half point.
	//
	// ArticleTitle is the page header's headline, never an in-body heading. It
	// sits between the body's first and second levels at every step, so a feed
	// that repeats its title as an in-body h1 draws above it and an h2 below.
	ArticleTitle = TextStyle{Family: DefaultReadingFont, Size: 29.5, LineHeight: 34, Weight: Semibold, Tracking: -0.2}
	// ArticleHeading1 is a first-level heading inside a reading view's body.
	ArticleHeading1 = TextStyle{Family: DefaultReadingFont, Size: 32, LineHeight: 37, Weight: Semibold}
	// ArticleHeading2 is a second-level heading inside a reading view's body.
	ArticleHeading2 = TextStyle{Family: DefaultReadingFont, Size: 24, LineHeight: 29, Weight: Semibold}
	// ArticleHeading3 is a third-level heading inside a reading view's body.
	ArticleHeading3 = TextStyle{Family: DefaultReadingFont, Size: 18.5, LineHeight: 23, Weight: Semibold}
	// ArticleHeading4 is a fourth-level heading inside a reading view's body:
	// at the stylesheet's 1 em it draws at the body's own size.
	ArticleHeading4 = TextStyle{Family: DefaultReadingFont, Size: 16, LineHeight: 21, Weight: Semibold}
	// ArticleHeading5 is a fifth-level heading inside a reading view's body,
	// under the body's size as the stylesheet's 0.83 em asks.
	ArticleHeading5 = TextStyle{Family: DefaultReadingFont, Size: 13.5, LineHeight: 18, Weight: Semibold}
	// ArticleHeading6 is a sixth-level heading inside a reading view's body:
	// the smallest level, held at the type scale's 11 pt floor.
	ArticleHeading6 = TextStyle{Family: DefaultReadingFont, Size: 11, LineHeight: 15.5, Weight: Semibold}
	// ArticleBody is long-form reading copy: the body's own 1 em size on the
	// stylesheet's 1.6 leading, so a long article reads loosely.
	ArticleBody = TextStyle{Family: DefaultReadingFont, Size: 16, LineHeight: 25.5, Weight: Regular}
	// ArticleQuote is a pull quote in a reading view's body, at the body's size.
	ArticleQuote = TextStyle{Family: DefaultReadingFont, Size: 16, LineHeight: 25.5, Weight: Regular}
	// ArticleCode is a code block in a reading view's body, a notch under the
	// body in the mono face.
	ArticleCode = TextStyle{Family: MonoFont, Size: 15, LineHeight: 21.5, Weight: Regular}
	// MonospacePath is a file path in the settings window.
	MonospacePath = TextStyle{Family: MonoFont, Size: 11.5, LineHeight: 16, Weight: Regular}
)

// ArticleType is the reading view's whole type scale for one body size: the
// headline, the six body heading levels, body, quote, and code roles, and the
// vertical rhythm the step sets. The body's size is the step, and one value
// carries the whole page, so a size change never leaves a role or a gap at the
// old step.
type ArticleType struct {
	Title TextStyle
	// Heading1 through Heading6 are the headings inside the body, one role per
	// level. Heading1 is never the article's headline, which is Title; the
	// headline a feed supplies as content draws with Heading1, and the
	// ArticleHeading tokens pin the sizes at the default step.
	Heading1 TextStyle
	Heading2 TextStyle
	Heading3 TextStyle
	Heading4 TextStyle
	Heading5 TextStyle
	Heading6 TextStyle
	Body     TextStyle
	Quote    TextStyle
	Code     TextStyle
	// BlockGap is the space between the body's blocks - a paragraph's own
	// margin at 1 em of the body, which lists and pictures keep too - and
	// HeadingGap the extra lead-in a section heading keeps above it.
	BlockGap   float32
	HeadingGap float32
}

// HeadingFor returns the heading role a body block at level draws with, one
// role per level from 1 to 6, so no level is left without a size of its own. A
// level outside 1 to 6 is the caller's to clamp; rssBlock folds it to level 2
// before asking.
func (a ArticleType) HeadingFor(level int) TextStyle {
	switch level {
	case 1:
		return a.Heading1
	case 2:
		return a.Heading2
	case 3:
		return a.Heading3
	case 4:
		return a.Heading4
	case 5:
		return a.Heading5
	default:
		return a.Heading6
	}
}

// articleTypes is the type ladder, one rung per offered body size: the
// stylesheet's five steps, 14, 16, 18, 20 and 22 pt, the default (medium) one
// in the middle of a reader's choice though not of the list. Every rung is
// built from one body size by articleRung, so a step is defined once and no
// role can be left at another step's size.
var articleTypes = [...]ArticleType{
	articleRung(14),
	articleRung(16),
	articleRung(18),
	articleRung(20),
	articleRung(22),
}

// The reading view's ratios, in em of the body, as the article stylesheet the
// reader follows sets them: the headline at 1.85, the six in-body heading
// levels at 2, 1.5, 1.17, 1, 0.83 and 0.67, the code block at 0.9375, a
// paragraph's margin at 1, and the extra lead above a section heading at half
// of that.
const (
	articleTitleEm  float32 = 1.85
	articleH1Em     float32 = 2
	articleH2Em     float32 = 1.5
	articleH3Em     float32 = 1.17
	articleH4Em     float32 = 1
	articleH5Em     float32 = 0.83
	articleH6Em     float32 = 0.67
	articleCodeEm   float32 = 0.9375
	articleBodyLead float32 = 1.6
	articleGapEm    float32 = 1
	articleLeadEm   float32 = 0.5
)

// articleRung builds one step's whole page from its body size: each role is
// its em ratio of the body with its own leading ratio, both rounded to the
// half point the reader lays out with, and no heading under the type scale's
// 11 pt floor, so the smallest levels stay legible at the smallest step.
func articleRung(body float32) ArticleType {
	return articleRungFor(body, DefaultReadingFont)
}

// articleRungFor builds the same page with family on every reading role. Code
// stays in the monospace face: a reader's chosen prose face never changes a
// code block or a path.
func articleRungFor(body float32, family string) ArticleType {
	heading := func(em, lead float32) TextStyle {
		size := articleEm(body, em)
		return TextStyle{Family: family, Size: size, LineHeight: roundHalf(size * lead), Weight: Semibold}
	}
	titleSize := articleEm(body, articleTitleEm)
	bodySize := roundHalf(body)
	codeSize := articleEm(body, articleCodeEm)
	return ArticleType{
		Title:      TextStyle{Family: family, Size: titleSize, LineHeight: roundHalf(titleSize * 1.15), Weight: Semibold, Tracking: -0.2},
		Heading1:   heading(articleH1Em, 1.15),
		Heading2:   heading(articleH2Em, 1.2),
		Heading3:   heading(articleH3Em, 1.25),
		Heading4:   heading(articleH4Em, 1.3),
		Heading5:   heading(articleH5Em, 1.35),
		Heading6:   heading(articleH6Em, 1.4),
		Body:       TextStyle{Family: family, Size: bodySize, LineHeight: roundHalf(bodySize * articleBodyLead), Weight: Regular},
		Quote:      TextStyle{Family: family, Size: bodySize, LineHeight: roundHalf(bodySize * articleBodyLead), Weight: Regular},
		Code:       TextStyle{Family: MonoFont, Size: codeSize, LineHeight: roundHalf(codeSize * 1.4286), Weight: Regular},
		BlockGap:   roundHalf(bodySize * articleGapEm),
		HeadingGap: roundHalf(bodySize * articleLeadEm),
	}
}

// articleEm is one role's size in em of the body, rounded to the half point
// and never under the type scale's 11 pt floor.
func articleEm(body, em float32) float32 {
	return max(roundHalf(body*em), 11)
}

// roundHalf rounds v to the nearest half point, the reader's layout step.
func roundHalf(v float32) float32 {
	return float32(math.Round(float64(v)*2) / 2)
}

// ArticleSizes are the body sizes the reading view offers, smallest first,
// read from the ladder so a step is defined once, and DefaultArticleSize is
// the medium step a reader starts on: the stylesheet's default, not the middle
// rung of the five.
var (
	ArticleSizes       = articleSizes()
	DefaultArticleSize = articleTypes[defaultArticleRung].Body.Size
)

// defaultArticleRung is the ladder's medium step: 16 pt, the size the article
// stylesheet gives a reader before they choose.
const defaultArticleRung = 1

// articleSizes lists the ladder's body sizes, smallest first.
func articleSizes() []float32 {
	sizes := make([]float32, len(articleTypes))
	for i, scale := range articleTypes {
		sizes[i] = scale.Body.Size
	}
	return sizes
}

// ArticleTypeForSize returns the scale of the offered body size nearest size.
// A size that names no rung, as a first launch's zero does, takes the default
// one, so the reading view always has a whole scale to draw with.
func ArticleTypeForSize(size float32) ArticleType {
	return articleTypes[articleStep(size)]
}

// ArticleTypeForSizeWithFamily returns the scale of the offered body size
// nearest size with family on every reading role. An empty family takes the
// default reading chain; code keeps MonoFont. The reading view passes the
// chain built from the reader's saved Reading font setting.
func ArticleTypeForSizeWithFamily(size float32, family string) ArticleType {
	if family == "" {
		family = DefaultReadingFont
	}
	step := articleStep(size)
	if articleTypes[step].Body.Family == family {
		return articleTypes[step]
	}
	return articleRungFor(articleTypes[step].Body.Size, family)
}

// NormalizeArticleSize turns a stored body size into the offered rung nearest
// it, for the settings file and the size control to agree on what is saved.
func NormalizeArticleSize(size float32) float32 {
	return articleTypes[articleStep(size)].Body.Size
}

// ArticleStep returns the place, from the smallest, of the offered size nearest
// size, so a control can tell which step its scale is on.
func ArticleStep(size float32) int {
	return articleStep(size)
}

// articleStep is the rung nearest size. A tie goes to the larger rung, and a
// size that names nothing, zero or below, takes the default rung.
func articleStep(size float32) int {
	if size <= 0 {
		return defaultArticleRung
	}
	step, best := 0, absFloat32(articleTypes[0].Body.Size-size)
	for i := 1; i < len(articleTypes); i++ {
		if diff := absFloat32(articleTypes[i].Body.Size - size); diff <= best {
			step, best = i, diff
		}
	}
	return step
}

// absFloat32 is size's distance from zero, for measuring which rung is nearest.
func absFloat32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
