package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Architecture decision (MyGo v0.10.0): there is no public dynamic semantic
// colour API. ui.Color holds sRGB bytes; MyGo snapshots
// NSColor.controlAccentColor into ui.Preferences.Accent and Increase Contrast
// into Preferences.HighContrast, which its own default theme follows, but it
// exposes no NSColor object, dynamic-colour constructor, or resolved values
// for labelColor, secondaryLabelColor, separatorColor,
// selectedContentBackgroundColor, windowBackgroundColor or
// keyboardFocusIndicatorColor. The internal AppKit calls are not importable.
// This hex ramp is the design board's own palette for chrome and content, so
// these Tokens carry no system accent and no native increased-contrast
// response: taking the available accent/contrast snapshots into the board's
// fixed colours would change the agreed appearance and its documentation,
// outside this file. Connecting the missing semantic colours would need a
// native module or a framework change.

// Motion durations. Animations use the shared easing curves defined below
// (Ease, EaseSpatialDecel, EaseJelly, EaseDrawer, EaseExit, EaseEffectsFast).
// Under Reduce Motion MyGo skips movement and width transitions but keeps
// colour transitions smooth.
const (
	// MotionInteraction is hover, press, and selection colour changes (--dur-hover).
	MotionInteraction = 120 * time.Millisecond
	// MotionPopover is a popover or overflow menu appearing and resizing (--dur-popover-in).
	MotionPopover = 180 * time.Millisecond
	// MotionPopoverOut is a popover or overflow menu dismissing (--dur-popover-out).
	MotionPopoverOut = 130 * time.Millisecond
	// MotionDetailIn is the detail pane opening (--dur-detail-in).
	MotionDetailIn = 420 * time.Millisecond
	// MotionDetailOut is the detail pane closing (--dur-detail-out).
	MotionDetailOut = 220 * time.Millisecond
	// MotionModalIn is an L2 modal panel opening (--dur-modal-in).
	MotionModalIn = 240 * time.Millisecond
	// MotionModalOut is an L2 modal panel closing (--dur-modal-out).
	MotionModalOut = 160 * time.Millisecond
	// MotionFast is a crisp state transition (--dur-fast).
	MotionFast = 160 * time.Millisecond
	// MotionMed is a standard layout or panel transition (--dur-med).
	MotionMed = 240 * time.Millisecond
	// MotionChart is chart bar and heatmap growth (--dur-chart).
	MotionChart = 380 * time.Millisecond
	// MotionLayout is the detail pane's width-only open and close.
	MotionLayout = 240 * time.Millisecond
)

// Motion easing curves matched to folio-macos-clean.html.
// Under Reduce Motion MyGo skips movement and width transitions while keeping
// colour transitions smooth.
var (
	// Ease is the default deceleration curve (cubic-bezier(.22, 1, .36, 1)).
	Ease = ui.CubicBezier(0.22, 1, 0.36, 1)
	// EaseSpatialDecel is used for chart and bar growth animations.
	EaseSpatialDecel = ui.CubicBezier(0, 0, 0.2, 1)
	// EaseJelly gives interactive pills and dots a subtle overshoot.
	EaseJelly = ui.CubicBezier(0.22, 1.24, 0.36, 1)
	// EaseDrawer drives sidebars, inspector drawers, and split panes.
	EaseDrawer = ui.CubicBezier(0.32, 0.72, 0, 1)
	// EaseExit accelerates dismissing popovers, sheets, and detail panes.
	EaseExit = ui.CubicBezier(0.3, 0, 1, 1)
	// EaseEffectsFast is the crisp curve for hover, border, and color shifts.
	EaseEffectsFast = ui.CubicBezier(0.2, 0, 0, 1)
	// EaseLinear is a constant-rate curve for opacity fades (--ease-linear).
	EaseLinear = func(t float32) float32 { return t }
)

// Lerp linearly interpolates between a and b at progress t (clamped to [0, 1]).
func Lerp(a, b, t float32) float32 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return a + (b-a)*t
}

// EaseProgress evaluates an easing curve at progress t (clamped to [0, 1]).
func EaseProgress(ease func(float32) float32, t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	if ease == nil {
		return t
	}
	return ease(t)
}

// ShadowSpec encapsulates the MyGo single-layer shadow approximation for L1/L2
// panels: a hairline stroke (0.5 pt) paired with one diffuse glow shadow.
type ShadowSpec struct {
	StrokeWidth float32
	StrokeColor ui.Color
	OffsetY     float32
	Blur        float32
	Spread      float32
	Color       ui.Color
}

// L1Shadow returns the popover / overflow menu elevation spec matched to
// folio-macos-clean.html (--l1-shadow).
func L1Shadow(dark bool) ShadowSpec {
	if dark {
		return ShadowSpec{
			StrokeWidth: 0.5,
			StrokeColor: ui.RGBA(255, 255, 255, 0.10),
			OffsetY:     16,
			Blur:        38,
			Spread:      -10,
			Color:       ui.RGBA(0, 0, 0, 0.65),
		}
	}
	return ShadowSpec{
		StrokeWidth: 0.5,
		StrokeColor: ui.RGBA(0, 0, 0, 0.12),
		OffsetY:     ElevationOffsetY,
		Blur:        ElevationBlur,
		Spread:      ElevationSpread,
		Color:       ui.RGBA(24, 26, 28, 0.24),
	}
}

// L2Shadow returns the in-window modal panel elevation spec matched to
// folio-macos-clean.html (--l2-shadow).
func L2Shadow(dark bool) ShadowSpec {
	if dark {
		return ShadowSpec{
			StrokeWidth: 0.5,
			StrokeColor: ui.RGBA(255, 255, 255, 0.14),
			OffsetY:     32,
			Blur:        72,
			Spread:      -16,
			Color:       ui.RGBA(0, 0, 0, 0.78),
		}
	}
	return ShadowSpec{
		StrokeWidth: 0.5,
		StrokeColor: ui.RGBA(0, 0, 0, 0.16),
		OffsetY:     ElevationModalOffsetY,
		Blur:        ElevationModalBlur,
		Spread:      ElevationModalSpread,
		Color:       ui.RGBA(20, 22, 26, 0.34),
	}
}

// Layout dimension tokens matched to folio-macos-clean.html (:root).
const (
	TopbarHeight   float32 = 40  // --topbar-h
	RailWidth      float32 = 48  // --rail-w
	SidebarWidth   float32 = 252 // --sidebar-w
	RSSListWidth   float32 = 332 // --rss-list-w
	DetailWidth    float32 = 348 // --detail-w
	ReaderBaseSize float32 = 16  // --reader-size
	ReaderAISize   float32 = 13  // --reader-ai-size
	VideoGridCols          = 4   // --video-cols
)

// Fade is the colour transition shared by buttons, rows, and cards. MyGo
// keeps colour transitions smooth under Reduce Motion.
var Fade = ui.ElementTransition{
	Duration: MotionInteraction,
	Ease:     Ease,
	Colors:   true,
}

// Layout is the detail pane's open and close transition: width only, so the
// grid reflows between frames. The framework makes it instant under Reduce
// Motion.
var Layout = ui.ElementTransition{
	Duration: MotionLayout,
	Ease:     Ease,
	Width:    true,
}

// Tokens are the single source of truth for surface, text, and accent colors.
// Values are tuned per appearance rather than generated by inversion. Each
// field names one role so surfaces consume a token instead of a literal color.
type Tokens struct {
	// Dark records whether the palette is the dark appearance, so painted
	// illustrations can pick their light or dark ink set without a second
	// theme query.
	Dark       bool
	App        ui.Color // App is the content and detail background.
	Sidebar    ui.Color // Sidebar is the navigation column behind its rows.
	Surface      ui.Color // Surface is cards, inputs, and popover panels.
	SurfaceAlt   ui.Color // SurfaceAlt is one step lower: hover, disabled, segmented slots.
	SurfaceHover ui.Color // SurfaceHover is the hovered row or chip fill.
	Border       ui.Color // Border is a 1 pt panel rule and control outline.
	BorderSoft   ui.Color // BorderSoft is the lighter card outline and in-group rule.
	Text         ui.Color // Text is body copy and titles.
	Muted        ui.Color // Muted is secondary copy and metadata.
	Faint        ui.Color // Faint is the disabled-state label only: in light it clears 4.5:1 on a flat Surface but not on SurfaceAlt, the sidebar, or the app background, while in dark it passes on all of them, so secondary and metadata text uses Muted.
	Accent       ui.Color // Accent is the only highlight: primary fill, selection, links, the unwatched dot.
	AccentText   ui.Color // AccentText sits on an Accent fill.
	AccentSoft   ui.Color // AccentSoft is the selected-row and segmented-control fill.
	OnAccentSoft ui.Color // OnAccentSoft is text/icon ink sitting on AccentSoft.
	PillActive   ui.Color // PillActive is the elevated rounded pill fill for selected sidebar rows.
	Danger       ui.Color // Danger is destructive actions and failure copy, always with an icon or words.
	DangerSoft   ui.Color // DangerSoft is the tinted backdrop for destructive notices.
	Warning      ui.Color // Warning is quota-paused and offline notices.
	WarningSoft  ui.Color // WarningSoft is the tinted backdrop for warning notices.
	Success      ui.Color // Success is the up-to-date mark.
	SuccessSoft  ui.Color // SuccessSoft is the tinted backdrop for success notices.
	Focus      ui.Color // Focus draws the 2 pt ring.
	Shadow     ui.Color // Shadow is a legacy shadow ink; the L1 popover ink is specified with the elevation geometry.
	// ModalScrim is the L2 backdrop over the window behind an in-window
	// modal panel. It is ink, not a surface: a modal never replaces the
	// window's surfaces with an opaque colour.
	ModalScrim ui.Color
	// ModalShadow is the L2 panel's shadow ink, drawn with the
	// ElevationModal geometry below.
	ModalShadow ui.Color
	// The workspace dock's active glyph keeps its own brand colour while the
	// three unselected glyphs step back to WorkspaceDockIdle; hover and press
	// draw a 1 pt outline so no state dims or covers the ink with a plate.
	// Dark mode lifts the warm inks while RSS keeps #2bb24c in both
	// appearances.
	WorkspaceVideo     ui.Color // WorkspaceVideo is the Video dock glyph.
	WorkspaceRSS       ui.Color // WorkspaceRSS is the RSS dock glyph.
	WorkspaceReadLater ui.Color // WorkspaceReadLater is the 稍后读 dock glyph.
	WorkspaceWeChat    ui.Color // WorkspaceWeChat is the 微信读书 dock glyph.
	// WorkspaceDockIdle is the muted colour of an unselected dock glyph.
	WorkspaceDockIdle ui.Color
	// WorkspaceDockHoverOutline marks the dock slot under the pointer: a
	// 1 pt outline that reads on the sidebar without tinting any ink.
	WorkspaceDockHoverOutline ui.Color
	// Quiet channel illustration tokens (--quiet-*).
	QuietCard    ui.Color
	QuietBorder  ui.Color
	QuietInk     ui.Color
	QuietSoft    ui.Color
	QuietSurface ui.Color
	QuietYellow  ui.Color
	QuietGreen   ui.Color
	QuietCoral   ui.Color
	QuietBlue    ui.Color
}

// NewTokens derives a palette from the system theme. Dark mode uses its own
// elevation steps and softer accent instead of inverted light-mode colors.
func NewTokens(base *ui.Theme, prefersDark bool) Tokens {
	if prefersDark {
		return Tokens{
			Dark:        true,
			App:         ui.Hex("#191a1c"),
			Sidebar:     ui.Hex("#1f2023"),
			Surface:      ui.Hex("#25272b"),
			SurfaceAlt:   ui.Hex("#2c2e33"),
			SurfaceHover: ui.Hex("#34373e"),
			Border:       ui.Hex("#3a3d43"),
			BorderSoft:   ui.Hex("#303237"),
			Text:         ui.Hex("#f2f2f3"),
			Muted:        ui.Hex("#a8acb3"),
			Faint:        ui.Hex("#9a9ea6"),
			Accent:       ui.Hex("#7fb1e8"),
			AccentText:   ui.Hex("#101820"),
			AccentSoft:   ui.Hex("#26384c"),
			OnAccentSoft: ui.Hex("#c9e1fa"),
			PillActive:   ui.Hex("#2e3137"),
			Danger:       ui.Hex("#e78a8a"),
			DangerSoft:   ui.RGBA(231, 138, 138, 0.14),
			Warning:      ui.Hex("#d4ab6a"),
			WarningSoft:  ui.RGBA(212, 171, 106, 0.15),
			Success:      ui.Hex("#8dc7a9"),
			SuccessSoft:  ui.RGBA(141, 199, 169, 0.14),
			Focus:       ui.Hex("#9cc7f5"),
			Shadow:      ui.RGBA(0, 0, 0, 0.36),
			ModalScrim:  ui.RGBA(0, 0, 0, 0.48),
			ModalShadow: ui.RGBA(0, 0, 0, 0.78),

			WorkspaceVideo:            ui.Hex("#ff5b74"),
			WorkspaceRSS:              ui.Hex("#2bb24c"),
			WorkspaceReadLater:        ui.Hex("#ff8b52"),
			WorkspaceWeChat:           ui.Hex("#6cc3ff"),
			WorkspaceDockIdle:         ui.Hex("#919294"),
			WorkspaceDockHoverOutline: ui.Hex("#3f4249"),
			QuietCard:                 ui.Hex("#222326"),
			QuietBorder:               ui.Hex("#34373d"),
			QuietInk:                  ui.Hex("#e8e6e1"),
			QuietSoft:                 ui.Hex("#9d9991"),
			QuietSurface:              ui.Hex("#2a2c30"),
			QuietYellow:               ui.Hex("#f2c879"),
			QuietGreen:                ui.Hex("#bfd8c2"),
			QuietCoral:                ui.Hex("#e9a178"),
			QuietBlue:                 ui.Hex("#9bb7d4"),
		}
	}
	return Tokens{
		App:         ui.Hex("#f7f7f5"),
		Sidebar:     ui.Hex("#f1f1ee"),
		Surface:      ui.Hex("#ffffff"),
		SurfaceAlt:   ui.Hex("#f5f5f3"),
		SurfaceHover: ui.Hex("#eaeae6"),
		Border:       ui.Hex("#d9d9d4"),
		BorderSoft:   ui.Hex("#e6e6e1"),
		Text:         ui.Hex("#1f2023"),
		Muted:        ui.Hex("#666970"),
		// Deviation: folio-macos-clean.html specifies #767980 (4.36:1 on #fff),
		// kept at #6f7278 (4.82:1) to satisfy WCAG AA 4.5:1 on Surface.
		Faint:        ui.Hex("#6f7278"),
		// Deviation: folio-macos-clean.html specifies #4F7A8A (4.14:1 on Sidebar #f1f1ee,
		// 2.62:1 against hovered dock outline), kept at #2f6699 to satisfy WCAG AA 4.5:1
		// on Sidebar and 3:1 focus/press outline contrast.
		Accent:       ui.Hex("#2f6699"),
		AccentText:   ui.Hex("#ffffff"),
		AccentSoft:   ui.Hex("#e3edf1"),
		OnAccentSoft: ui.Hex("#1f3b45"),
		PillActive:   ui.Hex("#ffffff"),
		Danger:       ui.Hex("#a94b4b"),
		DangerSoft:   ui.Hex("#f9ecec"),
		Warning:      ui.Hex("#8a6224"),
		WarningSoft:  ui.Hex("#f7f0e2"),
		Success:      ui.Hex("#397a5b"),
		SuccessSoft:  ui.Hex("#e6f2ec"),
		Focus:       ui.Hex("#2f6699"),
		Shadow:      ui.RGBA(28, 30, 33, 0.12),
		ModalScrim:  ui.RGBA(20, 22, 26, 0.28),
		ModalShadow: ui.RGBA(20, 22, 26, 0.34),

		WorkspaceVideo:            ui.Hex("#ff0033"),
		WorkspaceRSS:              ui.Hex("#2bb24c"),
		WorkspaceReadLater:        ui.Hex("#f46b26"),
		WorkspaceWeChat:           ui.Hex("#35a8ff"),
		WorkspaceDockIdle:         ui.Hex("#7a7a7a"),
		WorkspaceDockHoverOutline: ui.Hex("#c2c2bc"),
		QuietCard:                 ui.Hex("#f7f4ee"),
		QuietBorder:               ui.Hex("#e5ded2"),
		QuietInk:                  ui.Hex("#3e3a35"),
		QuietSoft:                 ui.Hex("#8f877b"),
		QuietSurface:              ui.Hex("#fffdf8"),
		QuietYellow:               ui.Hex("#f2c879"),
		QuietGreen:                ui.Hex("#bfd8c2"),
		QuietCoral:                ui.Hex("#e9a178"),
		QuietBlue:                 ui.Hex("#9bb7d4"),
	}
}

// Space maps to the app's 4 pt baseline grid: 4 inline, 8 tight, 12 item,
// 16 panel, 20 section, 24 block, 32 margin, 40 large, 48 wide. New work uses
// only these steps.
func Space(n float32) float32 { return 4 * n }

// Radii. New work keeps corners to these five values. The 50% circles in the
// tree are avatars and the unwatched dot, and are the only exceptions.
const (
	RadiusCheck   float32 = 3  // check boxes and tiny marks
	RadiusControl float32 = 6  // buttons, inputs, selects, and sidebar rows
	RadiusNotice  float32 = 8  // inline notices
	RadiusPill    float32 = 9  // selected sidebar pills (--r-pill)
	RadiusCard    float32 = 10 // cards, thumbnails, and detail media
	RadiusWindow  float32 = 12 // windows and popovers
)

// Hairline and focus widths. Rules and the grid-card selection stroke are 1 pt.
// The grid card adds a 2 pt 24% accent halo outside that stroke and sets the
// 2 pt keyboard focus ring FocusRingGap outside the card. Sidebar rows set the
// same 2 pt ring 3 pt outside their bounds, while StatefulButton still draws
// only the 1 pt stroke and passes a 2 pt focus offset. Sidebar rows and
// segmented controls show selection as a tinted background with accent text.
const (
	Hairline     float32 = 1
	FocusRing    float32 = 2
	FocusRingGap float32 = 3
)

// Elevation. Cards, rows, and forms stay flat (L0); only popovers and overflow
// menus are raised (L1) with offset 14 pt, blur 34 pt, spread -10 pt. L2 is the
// in-window modal panel: macOS draws a system alert, but a panel the app draws
// itself over the window - the add-subscription dialog, and every modal that
// follows it - is a surface at Modal elevation over Tokens.ModalScrim. The L1
// shadow ink is owned by design board B3 and must be painted exactly as: light
// 0 0 0 0.5px rgba(0,0,0,.12) plus 0 14px 34px -10px rgba(24,26,28,.28); dark
// 0 0 0 0.5px rgba(0,0,0,.5) plus 0 14px 34px -10px rgba(0,0,0,.65); with a
// 0.5 pt stroke. Tokens.Shadow is not the L1 ink.
const (
	ElevationOffsetY float32 = 14
	ElevationBlur    float32 = 34
	ElevationSpread  float32 = -10
	// The L2 panel rises higher than a popover so that it separates from
	// the scrimmed window it covers, and keeps a wider spread so its ink
	// spreads into the scrim instead of ending in a hard band.
	ElevationModalOffsetY float32 = 28
	ElevationModalBlur    float32 = 64
	ElevationModalSpread  float32 = -16
)

// State is one of the eight defined interactive states.
type State uint8

const (
	Default State = iota
	Hover
	Focus
	Active
	Disabled
	Loading
	Error
	Success
)

// ControlFace describes the visual treatment of an interactive element.
type ControlFace struct {
	Background ui.Color
	Border     ui.Color
	Text       ui.Color
}

// Face returns the token-driven appearance for one control state.
// "Quiet" controls (toolbar, sidebar rows) stay neutral except for focus and
// the active selection, while primary controls reserve the accent color.
func (t Tokens) Face(state State, primary, quiet bool) ControlFace {
	switch {
	case state == Disabled:
		return ControlFace{t.SurfaceAlt, t.Border, t.Faint}
	case state == Loading:
		return ControlFace{t.SurfaceAlt, t.Border, t.Muted}
	case state == Error:
		return ControlFace{t.SurfaceAlt, t.Danger.Alpha(0.45), t.Danger}
	case state == Success:
		return ControlFace{t.SurfaceAlt, t.Success.Alpha(0.45), t.Success}
	case state == Focus:
		f := ControlFace{t.Surface, t.Focus, t.Text}
		if primary {
			f.Background, f.Border, f.Text = t.Accent, t.Focus, t.AccentText
		}
		return f
	case state == Active:
		if primary {
			return ControlFace{t.Accent.Mix(t.Text, 0.12), t.Accent, t.AccentText}
		}
		if quiet {
			return ControlFace{t.AccentSoft, t.AccentSoft, t.Accent}
		}
		return ControlFace{t.AccentSoft, t.Accent, t.Accent}
	case state == Hover:
		if primary {
			return ControlFace{t.Accent.Mix(t.Surface, 0.12), t.Accent, t.AccentText}
		}
		return ControlFace{t.SurfaceAlt, t.Border, t.Text}
	default:
		if primary {
			return ControlFace{t.Accent, t.Accent, t.AccentText}
		}
		if quiet {
			return ControlFace{t.Sidebar, t.Sidebar, t.Text}
		}
		return ControlFace{t.Surface, t.Border, t.Text}
	}
}
