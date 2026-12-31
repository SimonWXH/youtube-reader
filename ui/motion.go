package ui

import (
	"math"
	"time"
)

// Keyframe timings matched to folio-macos-clean.html. Reduce Motion handling
// stays at each call site, which reads the setting through the window, so the
// curves here stay pure and testable.
const (
	MotionWsEnter           = 240 * time.Millisecond
	MotionWsFade            = 180 * time.Millisecond
	MotionReaderSwapIn      = 200 * time.Millisecond
	MotionReaderFadeIn      = 160 * time.Millisecond
	MotionSbChildIn         = 190 * time.Millisecond
	MotionFavPop            = 280 * time.Millisecond
	MotionCardIn            = 280 * time.Millisecond
	MotionProgressCycle     = 1150 * time.Millisecond
	MotionSpin              = 900 * time.Millisecond
	MotionBtnSpin           = 720 * time.Millisecond
	MotionCheckDraw         = 320 * time.Millisecond
	MotionCheckDelay        = 60 * time.Millisecond
	MotionErrShake          = 320 * time.Millisecond
	MotionNumRoll           = 240 * time.Millisecond
	MotionRingConfirm       = 400 * time.Millisecond
	MotionAIPanelIn         = 240 * time.Millisecond
	MotionDotPulse          = 900 * time.Millisecond
	MotionCaretBlink        = 720 * time.Millisecond
	MotionTokFade           = 110 * time.Millisecond
	MotionThemeReveal       = 420 * time.Millisecond
	MotionCollapseFade      = 150 * time.Millisecond
	MotionCollapseScale     = 180 * time.Millisecond
	MotionCollapseShutDelay = 68 * time.Millisecond
	MotionCollapseShut      = 200 * time.Millisecond
	MotionCollapseTotal     = 350 * time.Millisecond
	MotionCollapseReduce    = 110 * time.Millisecond
	MotionCopySwap          = 180 * time.Millisecond
	MotionCopyFade          = 150 * time.Millisecond
	MotionCopyReset         = 1400 * time.Millisecond
	MotionSidebarToggle     = 220 * time.Millisecond
	MotionSidebarOpacity    = 140 * time.Millisecond
	MotionToastFade         = 170 * time.Millisecond
	MotionToastJelly        = 260 * time.Millisecond
)

// WsEnter offsets and fade the incoming workspace: translateY 6px→0 over
// 240ms on EaseSpatialDecel and opacity 0→1 over 180ms linear.
func WsEnterMotion(elapsed time.Duration, reduce bool) (dy, opacity float32) {
	if reduce || elapsed >= MotionWsEnter {
		return 0, 1
	}
	elapsed = max(elapsed, 0)
	p := float32(elapsed) / float32(MotionWsEnter)
	dy = Lerp(6, 0, EaseProgress(EaseSpatialDecel, p))
	f := float32(elapsed) / float32(MotionWsFade)
	if f > 1 {
		f = 1
	}
	return dy, f
}

// ReaderSwapIn animates an article swap with the prototype's 200ms slide and
// 160ms fade.
func ReaderSwapInMotion(elapsed time.Duration, reduce bool) (dy, opacity float32) {
	if reduce || elapsed >= MotionReaderSwapIn {
		return 0, 1
	}
	elapsed = max(elapsed, 0)
	p := float32(elapsed) / float32(MotionReaderSwapIn)
	dy = Lerp(6, 0, EaseProgress(EaseSpatialDecel, p))
	f := float32(elapsed) / float32(MotionReaderFadeIn)
	if f > 1 {
		f = 1
	}
	return dy, f
}

// SbChildInMotion drops sidebar group children 4px into place over 190ms.
func SbChildInMotion(elapsed time.Duration, reduce bool) (dy, opacity float32) {
	if reduce || elapsed >= MotionSbChildIn {
		return 0, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseSpatialDecel, float32(elapsed)/float32(MotionSbChildIn))
	return Lerp(-4, 0, p), p
}

// FavPopScale is the 0%→40%→100% scale curve (1→1.24→1) on EaseJelly with
// keyframe stops matching the prototype's @keyframes favPop.
func FavPopScale(elapsed time.Duration, reduce bool) float32 {
	if reduce || elapsed >= MotionFavPop {
		return 1
	}
	elapsed = max(elapsed, 0)
	p := float32(elapsed) / float32(MotionFavPop)
	if p <= 0.4 {
		return Lerp(1, 1.24, EaseProgress(EaseJelly, p/0.4))
	}
	return Lerp(1.24, 1, EaseProgress(EaseJelly, (p-0.4)/0.6))
}

// CardInMotion is macCardIn: translateY 8px→0 and opacity 0→1 over 280ms.
func CardInMotion(elapsed time.Duration, reduce bool) (dy, opacity float32) {
	if reduce || elapsed >= MotionCardIn {
		return 0, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseSpatialDecel, float32(elapsed)/float32(MotionCardIn))
	return Lerp(8, 0, p), p
}

// HmPopMotion is hmPop: scale 0.76→1 and opacity 0→1 over 220ms.
func HmPopMotion(elapsed time.Duration, reduce bool) (scale, opacity float32) {
	if reduce || elapsed >= 220*time.Millisecond {
		return 1, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseSpatialDecel, float32(elapsed)/float32(220*time.Millisecond))
	return Lerp(0.76, 1, p), p
}

// BarGrowYMotion is barGrowY: scaleY 0.08→1 and opacity 0.4→1 over 380ms.
func BarGrowYMotion(elapsed time.Duration, reduce bool) (scaleY, opacity float32) {
	if reduce || elapsed >= MotionChart {
		return 1, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseSpatialDecel, float32(elapsed)/float32(MotionChart))
	return Lerp(0.08, 1, p), Lerp(0.4, 1, p)
}

// BarGrowXMotion is barGrowX: scaleX 0.06→1 and opacity 0.4→1 over 380ms.
func BarGrowXMotion(elapsed time.Duration, reduce bool) (scaleX, opacity float32) {
	if reduce || elapsed >= MotionChart {
		return 1, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseSpatialDecel, float32(elapsed)/float32(MotionChart))
	return Lerp(0.06, 1, p), Lerp(0.4, 1, p)
}

// MacProgressX is the indeterminate bar's translateX percent, sweeping from
// -110% to 360% every 1150ms with cubic-bezier(0.38, 0.12, 0.36, 0.94).
func MacProgressX(elapsed time.Duration, reduce bool) (xPercent, opacity float32) {
	if reduce {
		return 0, 0.6
	}
	period := float64(MotionProgressCycle)
	u := math.Mod(float64(elapsed), period) / period
	if u < 0 {
		u += 1
	}
	// Cubic-bezier(.38,.12,.36,.94): x(t) and y(t).
	curve := uiCubicBezierY(float64(u), 0.38, 0.12, 0.36, 0.94)
	return float32(Lerp(-110, 360, float32(curve))), 1
}

func uiCubicBezierY(x, x1, y1, x2, y2 float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	lo, hi := 0.0, 1.0
	t := x
	for range 24 {
		t = (lo + hi) / 2
		xt := 3*(1-t)*(1-t)*t*x1 + 3*(1-t)*t*t*x2 + t*t*t
		if xt < x {
			lo = t
		} else {
			hi = t
		}
	}
	return 3*(1-t)*(1-t)*t*y1 + 3*(1-t)*t*t*y2 + t*t*t
}

// SpinAngle rotates a spinning glyph over the prototype's 900ms linear cycle.
func SpinAngle(elapsed time.Duration, reduce bool) float32 {
	if reduce {
		return 0
	}
	period := float64(MotionSpin)
	u := math.Mod(float64(elapsed), period) / period
	if u < 0 {
		u += 1
	}
	return float32(u * 360)
}

// BtnSpinAngle rotates a button's spinner over 720ms linear.
func BtnSpinAngle(elapsed time.Duration, reduce bool) float32 {
	if reduce {
		return 0
	}
	period := float64(MotionBtnSpin)
	u := math.Mod(float64(elapsed), period) / period
	if u < 0 {
		u += 1
	}
	return float32(u * 360)
}

// AIPanelInMotion is aiPanelIn: translateY -6px→0 and opacity 0→1 over 240ms.
func AIPanelInMotion(elapsed time.Duration, reduce bool) (dy, opacity float32) {
	if reduce || elapsed >= MotionAIPanelIn {
		return 0, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseSpatialDecel, float32(elapsed)/float32(MotionAIPanelIn))
	return Lerp(-6, 0, p), p
}

// DotPulseOpacity is dotPulse: 0.35 at the ends and 1 at the midpoint of a
// 900ms ease-in-out cycle, optionally phase-delayed for a staggered dot row.
func DotPulseOpacity(elapsed, delay time.Duration, reduce bool) float32 {
	if reduce {
		return 1
	}
	period := float64(MotionDotPulse)
	u := math.Mod(float64(elapsed-delay), period) / period
	if u < 0 {
		u += 1
	}
	if u <= 0.5 {
		p := EaseProgress(Ease, float32(u/0.5))
		return Lerp(0.35, 1, p)
	}
	p := EaseProgress(Ease, float32((u-0.5)/0.5))
	return Lerp(1, 0.35, p)
}

// CaretBlinkOpacity is caretBlink with steps(2, end) on a 720ms cycle: opaque
// for the first half, 0.12 for the second.
func CaretBlinkOpacity(elapsed time.Duration, reduce bool) float32 {
	if reduce {
		return 1
	}
	period := int64(MotionCaretBlink)
	u := int64(elapsed) % period
	if u < 0 {
		u += period
	}
	if u < period/2 {
		return 1
	}
	return 0.12
}

// TokFadeOpacity ramps a freshly streamed token 0→1 over 110ms linear.
func TokFadeOpacity(elapsed time.Duration, reduce bool) float32 {
	if reduce || elapsed >= MotionTokFade {
		return 1
	}
	if elapsed < 0 {
		return 0
	}
	return float32(elapsed) / float32(MotionTokFade)
}

// CheckStrokeProgress returns the 0→1 stroke draw progress of checkStrokeDraw:
// 60ms delay, then 320ms ease-out.
func CheckStrokeProgress(elapsed time.Duration, reduce bool) float32 {
	if reduce {
		return 1
	}
	elapsed -= MotionCheckDelay
	if elapsed <= 0 {
		return 0
	}
	if elapsed >= MotionCheckDraw {
		return 1
	}
	return EaseProgress(Ease, float32(elapsed)/float32(MotionCheckDraw))
}

// ErrShakeX is errShake's 320ms horizontal offset: 0 → -6 → +6 → -4 → +4 →
// -2 → 0, each keyframe interval easing out as the prototype's CSS applies
// its timing function per keyframe pair.
func ErrShakeX(elapsed time.Duration, reduce bool) float32 {
	if reduce || elapsed >= MotionErrShake || elapsed < 0 {
		return 0
	}
	raw := float32(elapsed) / float32(MotionErrShake)
	stops := [...]struct {
		at float32
		v  float32
	}{
		{0, 0}, {0.16, -6}, {0.33, 6}, {0.50, -4}, {0.67, 4}, {0.83, -2}, {1, 0},
	}
	for i := 1; i < len(stops); i++ {
		if raw <= stops[i].at {
			local := (raw - stops[i-1].at) / (stops[i].at - stops[i-1].at)
			q := EaseProgress(EaseExit, local)
			return Lerp(stops[i-1].v, stops[i].v, q)
		}
	}
	return 0
}

// NumRollMotion is numRollUp or numRollDown: 6px slide with fade over 240ms
// on EaseJelly. A rising count rolls up from below (+6); a falling count
// rolls down from above (-6).
func NumRollMotion(elapsed time.Duration, rising bool, reduce bool) (dy, opacity float32) {
	if reduce || elapsed >= MotionNumRoll {
		return 0, 1
	}
	elapsed = max(elapsed, 0)
	p := EaseProgress(EaseJelly, float32(elapsed)/float32(MotionNumRoll))
	from := float32(6)
	if !rising {
		from = -6
	}
	return Lerp(from, 0, p), p
}

// RingConfirmMotion is ringConfirm: an expanding ring from scale 0.88 to 1.45
// whose opacity falls from 0.7 to 0 over 400ms ease-out.
func RingConfirmMotion(elapsed time.Duration, reduce bool) (scale, opacity float32) {
	if reduce || elapsed >= MotionRingConfirm || elapsed < 0 {
		return 1, 0
	}
	p := EaseProgress(Ease, float32(elapsed)/float32(MotionRingConfirm))
	return Lerp(0.88, 1.45, p), Lerp(0.7, 0, p)
}

// ModalSheetMotion is the .mac-sheet open/close curve: open scales 0.95→1
// and rises 8px→0 over 240ms Ease; close reverses over 160ms EaseExit.
func ModalSheetMotion(p float32, opening bool, reduce bool) (scale, dy, opacity float32) {
	if reduce {
		if p >= 1 {
			return 1, 0, 1
		}
		return 1, 0, 0
	}
	if opening {
		q := EaseProgress(Ease, p)
		return Lerp(0.95, 1, q), Lerp(8, 0, q), Lerp(0, 1, p)
	}
	q := EaseProgress(EaseExit, p)
	return Lerp(0.95, 1, q), Lerp(8, 0, q), Lerp(0, 1, p)
}

// ThemeRevealRadius returns the expanding circle radius from (originX, originY)
// to the farthest corner of a w×h surface over 420ms ease-out.
func ThemeRevealRadius(elapsed time.Duration, originX, originY, w, h float32, reduce bool) (radius float32, progress float32, active bool) {
	dx := max(originX, w-originX)
	dy := max(originY, h-originY)
	endR := float32(math.Hypot(float64(dx), float64(dy)))
	if reduce || elapsed >= MotionThemeReveal {
		return endR, 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	raw := float32(elapsed) / float32(MotionThemeReveal)
	p := EaseProgress(Ease, raw)
	return p * endR, raw, true
}

// CollapseMotion implements collapseAndRun: fade opacity 1→0 over 150ms linear,
// scale 1→0.96 over 180ms EaseExit, then collapse height 1→0 over 200ms
// EaseSpatialDecel starting at 68ms. Under Reduce Motion it fades opacity over
// 110ms linear without scaling or height collapse.
func CollapseMotion(elapsed time.Duration, reduce bool) (scale, opacity, heightFrac float32, done bool) {
	if elapsed < 0 {
		elapsed = 0
	}
	if reduce {
		if elapsed >= MotionCollapseReduce {
			return 1, 0, 1, true
		}
		return 1, 1 - float32(elapsed)/float32(MotionCollapseReduce), 1, false
	}
	if elapsed >= MotionCollapseTotal {
		return 0.96, 0, 0, true
	}
	fadeP := float32(elapsed) / float32(MotionCollapseFade)
	if fadeP > 1 {
		fadeP = 1
	}
	opacity = 1 - fadeP

	scaleP := float32(elapsed) / float32(MotionCollapseScale)
	if scaleP > 1 {
		scaleP = 1
	}
	scale = Lerp(1, 0.96, EaseProgress(EaseExit, scaleP))

	heightFrac = 1
	if elapsed > MotionCollapseShutDelay {
		shutP := float32(elapsed-MotionCollapseShutDelay) / float32(MotionCollapseShut)
		if shutP > 1 {
			shutP = 1
		}
		heightFrac = 1 - EaseProgress(EaseSpatialDecel, shutP)
	}
	return scale, opacity, heightFrac, false
}

// CopySwapMotion returns the blurred icon swap and checkmark draw states for
// .copy-swap-host. Old icon blurs out (0→3px) and scales 1→0.62 while the check
// blurs in (3→0px), scales 0.7→1, and draws its stroke over 60ms delay + 320ms.
func CopySwapMotion(elapsed time.Duration, reduce bool) (oldScale, oldOp, oldBlur, checkScale, checkOp, checkBlur, checkStroke float32) {
	if reduce || elapsed >= MotionCopySwap+MotionCheckDelay+MotionCheckDraw {
		return 0.62, 0, 3, 1, 1, 0, 1
	}
	if elapsed < 0 {
		elapsed = 0
	}
	fadeP := float32(elapsed) / float32(MotionCopyFade)
	if fadeP > 1 {
		fadeP = 1
	}
	swapP := float32(elapsed) / float32(MotionCopySwap)
	if swapP > 1 {
		swapP = 1
	}
	jellyP := EaseProgress(EaseJelly, swapP)
	easeP := EaseProgress(Ease, swapP)
	oldScale = Lerp(1, 0.62, jellyP)
	oldOp = 1 - fadeP
	oldBlur = Lerp(0, 3, easeP)
	checkScale = Lerp(0.7, 1, jellyP)
	checkOp = fadeP
	checkBlur = Lerp(3, 0, easeP)
	checkStroke = CheckStrokeProgress(elapsed, false)
	return oldScale, oldOp, oldBlur, checkScale, checkOp, checkBlur, checkStroke
}

// SidebarToggleMotion interpolates sidebar width over 220ms EaseDrawer and
// opacity over 140ms linear. Under Reduce Motion it jumps to the target.
func SidebarToggleMotion(elapsed time.Duration, opening, reduce bool) (widthFrac, opacity float32, animating bool) {
	target := float32(0)
	if opening {
		target = 1
	}
	if reduce || elapsed >= MotionSidebarToggle {
		return target, target, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	wP := EaseProgress(EaseDrawer, float32(elapsed)/float32(MotionSidebarToggle))
	oP := float32(elapsed) / float32(MotionSidebarOpacity)
	if oP > 1 {
		oP = 1
	}
	if opening {
		return wP, oP, true
	}
	return 1 - wP, 1 - oP, true
}

// ToastMotion is the notice's entrance: opacity 0→1 over 170ms and a jelly
// scale 0.95→1 with translateY 14pt→0 over 260ms.
func ToastMotion(elapsed time.Duration, reduce bool) (scale, dy, opacity float32) {
	if reduce || elapsed >= MotionToastJelly {
		return 1, 0, 1
	}
	elapsed = max(elapsed, 0)
	fade := float32(elapsed) / float32(MotionToastFade)
	if fade > 1 {
		fade = 1
	}
	p := EaseProgress(EaseJelly, float32(elapsed)/float32(MotionToastJelly))
	return Lerp(0.95, 1, p), Lerp(14, 0, p), fade
}
