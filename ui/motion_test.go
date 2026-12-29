package ui

import (
	"math"
	"testing"
	"time"
)

// Test intent (Stage 4 motion closeout): every prototype @keyframes curve and
// timing constant in folio-macos-clean.html is reproduced by the shared motion
// helpers, including their endpoints, signature keyframe stops and Reduce
// Motion snapping.
func TestStage4KeyframeCurves(t *testing.T) {
	near := func(name string, got, want float32) {
		if math.Abs(float64(got-want)) > 0.75 {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}

	// wsEnter/wsFade: 6px offset and 0 opacity at 0ms; both finish by 240ms.
	if dy, op := WsEnterMotion(0, false); dy != 6 || op != 0 {
		t.Fatalf("wsEnter start = (%v, %v), want (6, 0)", dy, op)
	}
	if dy, op := WsEnterMotion(MotionWsEnter, false); dy != 0 || op != 1 {
		t.Fatalf("wsEnter end = (%v, %v), want (0, 1)", dy, op)
	}
	if dy, op := WsEnterMotion(0, true); dy != 0 || op != 1 {
		t.Fatalf("wsEnter reduce = (%v, %v), want snapped (0, 1)", dy, op)
	}
	// reader-swap-in and set-pane-in style shared curve (200ms/160ms).
	if dy, op := ReaderSwapInMotion(0, false); dy != 6 || op != 0 {
		t.Fatalf("reader swap start = (%v, %v)", dy, op)
	}
	if dy, op := ReaderSwapInMotion(MotionReaderSwapIn, false); dy != 0 || op != 1 {
		t.Fatalf("reader swap end = (%v, %v)", dy, op)
	}
	// sbChildIn starts -4px above and snaps under reduce.
	if dy, op := SbChildInMotion(0, false); dy != -4 || op != 0 {
		t.Fatalf("sbChildIn start = (%v, %v), want (-4, 0)", dy, op)
	}
	if dy, op := SbChildInMotion(MotionSbChildIn, false); dy != 0 || op != 1 {
		t.Fatalf("sbChildIn end = (%v, %v)", dy, op)
	}

	// favPop: 1 → 1.24 at 40% → 1 at 280ms; reduce holds 1.
	if s := FavPopScale(0, false); s != 1 {
		t.Fatalf("favPop start = %v, want 1", s)
	}
	near("favPop peak", FavPopScale(MotionFavPop*2/5, false), 1.24)
	near("favPop end", FavPopScale(MotionFavPop, false), 1)
	if s := FavPopScale(0, true); s != 1 {
		t.Fatalf("favPop reduce = %v, want 1", s)
	}

	// macCardIn and hmPop entrances.
	if dy, op := CardInMotion(0, false); dy != 8 || op != 0 {
		t.Fatalf("macCardIn start = (%v, %v), want (8, 0)", dy, op)
	}
	if dy, op := CardInMotion(MotionCardIn, false); dy != 0 || op != 1 {
		t.Fatalf("macCardIn end = (%v, %v), want (0, 1)", dy, op)
	}
	if sc, op := HmPopMotion(0, false); sc != 0.76 || op != 0 {
		t.Fatalf("hmPop start = (%v, %v), want (0.76, 0)", sc, op)
	}
	if sc, op := HmPopMotion(220*time.Millisecond, false); sc != 1 || op != 1 {
		t.Fatalf("hmPop end = (%v, %v), want (1, 1)", sc, op)
	}

	// Chart bars grow from their origin edge over the 380ms chart duration.
	if sy, op := BarGrowYMotion(0, false); sy != 0.08 || op != 0.4 {
		t.Fatalf("barGrowY start = (%v, %v), want (0.08, 0.4)", sy, op)
	}
	if sx, op := BarGrowXMotion(0, false); sx != 0.06 || op != 0.4 {
		t.Fatalf("barGrowX start = (%v, %v), want (0.06, 0.4)", sx, op)
	}
	if sy, op := BarGrowYMotion(MotionChart, false); sy != 1 || op != 1 {
		t.Fatalf("barGrowY end = (%v, %v)", sy, op)
	}
	if sx, op := BarGrowXMotion(MotionChart, false); sx != 1 || op != 1 {
		t.Fatalf("barGrowX end = (%v, %v)", sx, op)
	}

	// macProgress: translateX -110% → 360% over a looping 1150ms cycle; reduce
	// stops the sweep and holds the static 60% pill.
	x0, _ := MacProgressX(0, false)
	if x0 != -110 {
		t.Fatalf("macProgress start = %v, want -110", x0)
	}
	xMid, _ := MacProgressX(MotionProgressCycle/2, false)
	if xMid <= x0 || xMid >= 360 {
		t.Fatalf("macProgress mid = %v, want between -110 and 360", xMid)
	}
	xEnd, _ := MacProgressX(MotionProgressCycle, false)
	if xEnd != -110 {
		t.Fatalf("macProgress loop = %v, want -110", xEnd)
	}
	if _, op := MacProgressX(0, true); op != 0.6 {
		t.Fatalf("macProgress reduce opacity = %v, want 0.6", op)
	}

	// spin (900ms linear) and macBtnSpin (720ms linear).
	if a := SpinAngle(0, false); a != 0 {
		t.Fatalf("spin start = %v", a)
	}
	near("spin half", SpinAngle(MotionSpin/2, false), 180)
	if a := SpinAngle(123, true); a != 0 {
		t.Fatalf("spin reduce = %v, want 0", a)
	}
	near("btn spin quarter", BtnSpinAngle(MotionBtnSpin/4, false), 90)

	// aiPanelIn: -6px at 0 and rest by 240ms.
	if dy, op := AIPanelInMotion(0, false); dy != -6 || op != 0 {
		t.Fatalf("aiPanelIn start = (%v, %v), want (-6, 0)", dy, op)
	}
	if dy, op := AIPanelInMotion(MotionAIPanelIn, false); dy != 0 || op != 1 {
		t.Fatalf("aiPanelIn end = (%v, %v)", dy, op)
	}
	// dotPulse: 0.35 at ends, 1 at midpoint; stagger via delay; reduce static 1.
	if op := DotPulseOpacity(0, 0, false); math.Abs(float64(op-0.35)) > 0.001 {
		t.Fatalf("dotPulse start = %v, want 0.35", op)
	}
	if op := DotPulseOpacity(MotionDotPulse/2, 0, false); math.Abs(float64(op-1)) > 0.001 {
		t.Fatalf("dotPulse mid = %v, want 1", op)
	}
	if op := DotPulseOpacity(0, 0, true); op != 1 {
		t.Fatalf("dotPulse reduce = %v, want 1", op)
	}
	// tokFade: 0→1 over 110ms linear; reduce is 1 at once.
	if op := TokFadeOpacity(0, false); op != 0 {
		t.Fatalf("tokFade start = %v, want 0", op)
	}
	near("tokFade half", TokFadeOpacity(MotionTokFade/2, false), 0.5)
	if op := TokFadeOpacity(0, true); op != 1 {
		t.Fatalf("tokFade reduce = %v, want 1", op)
	}
	// caretBlink: steps(2, end), opaque first half and 0.12 second half.
	if op := CaretBlinkOpacity(0, false); op != 1 {
		t.Fatalf("caret start = %v, want 1", op)
	}
	if op := CaretBlinkOpacity(MotionCaretBlink/2, false); op != 0.12 {
		t.Fatalf("caret second half = %v, want 0.12", op)
	}
	if op := CaretBlinkOpacity(MotionCaretBlink/2, true); op != 1 {
		t.Fatalf("caret reduce = %v, want 1", op)
	}
	// checkStrokeDraw: 60ms delay then 320ms ease-out; reduce complete.
	if p := CheckStrokeProgress(MotionCheckDelay, false); p != 0 {
		t.Fatalf("checkStroke before delay = %v, want 0", p)
	}
	near("checkStroke mid", CheckStrokeProgress(MotionCheckDelay+MotionCheckDraw/2, false), 0.5)
	if p := CheckStrokeProgress(MotionCheckDelay+MotionCheckDraw, false); p != 1 {
		t.Fatalf("checkStroke end = %v, want 1", p)
	}
	if p := CheckStrokeProgress(0, true); p != 1 {
		t.Fatalf("checkStroke reduce = %v, want 1", p)
	}

	// errShake: alternating offsets and zero at the end or under reduce.
	if x := ErrShakeX(0, false); x != 0 {
		t.Fatalf("errShake start = %v, want 0", x)
	}
	if x := ErrShakeX(time.Duration(float64(MotionErrShake)*0.12), false); x >= 0 || x < -6 {
		t.Fatalf("errShake left phase = %v, want between -6 and 0", x)
	}
	if x := ErrShakeX(time.Duration(float64(MotionErrShake)*0.30), false); x <= 0 || x > 6 {
		t.Fatalf("errShake right phase = %v, want between 0 and 6", x)
	}
	if x := ErrShakeX(MotionErrShake, false); x != 0 {
		t.Fatalf("errShake end = %v, want 0", x)
	}
	if x := ErrShakeX(time.Duration(float64(MotionErrShake)*0.16), true); x != 0 {
		t.Fatalf("errShake reduce = %v, want 0", x)
	}

	// numRollUp / numRollDown: up starts +6 below, down starts -6 above.
	if dy, op := NumRollMotion(0, true, false); dy != 6 || op != 0 {
		t.Fatalf("numRollUp start = (%v, %v), want (6, 0)", dy, op)
	}
	if dy, op := NumRollMotion(0, false, false); dy != -6 || op != 0 {
		t.Fatalf("numRollDown start = (%v, %v), want (-6, 0)", dy, op)
	}
	if dy, op := NumRollMotion(MotionNumRoll, true, false); dy != 0 || op != 1 {
		t.Fatalf("numRoll end = (%v, %v)", dy, op)
	}

	// ringConfirm: 0.88→1.45 scale, opacity 0.7→0, gone under reduce.
	if sc, op := RingConfirmMotion(0, false); sc != 0.88 || op != 0.7 {
		t.Fatalf("ring start = (%v, %v), want (0.88, 0.7)", sc, op)
	}
	if sc, op := RingConfirmMotion(MotionRingConfirm, false); sc != 1 || op != 0 {
		t.Fatalf("ring settled = (%v, %v), want (1, 0)", sc, op)
	}
	if sc, op := RingConfirmMotion(MotionRingConfirm-1, false); sc < 1.4 || op > 0.05 {
		t.Fatalf("ring last frame = (%v, %v), want approaching (1.45, 0)", sc, op)
	}
	if _, op := RingConfirmMotion(0, true); op != 0 {
		t.Fatalf("ring reduce opacity = %v, want 0", op)
	}

	// L2 modal sheet curve and shared L1/L2 shadow specs stay on the token ladder.
	sc, dy, op := ModalSheetMotion(1, true, false)
	if sc != 1 || dy != 0 || op != 1 {
		t.Fatalf("modal open end = (%v, %v, %v)", sc, dy, op)
	}
	sc, _, _ = ModalSheetMotion(0, true, false)
	if sc != 0.95 {
		t.Fatalf("modal open start scale = %v, want 0.95", sc)
	}
	if l1, l2 := L1Shadow(false), L2Shadow(false); !(l2.Blur > l1.Blur && l2.OffsetY > l1.OffsetY) {
		t.Fatalf("L2 shadow %+v is not deeper than L1 %+v", l2, l1)
	}
	if l2 := L2Shadow(true); l2.Blur <= L1Shadow(true).Blur {
		t.Fatalf("dark L2 shadow %+v is not deeper than L1", l2)
	}
}
