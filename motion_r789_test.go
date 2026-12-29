package main

import (
	"testing"
	"time"

	mui "github.com/simon/youtube-reader/ui"
)

func TestR7ThemeRevealRadius(t *testing.T) {
	// Source: R7 theme radial wipe (420ms ease-out from click origin, instant on Reduce Motion).
	r0, p0, active0 := mui.ThemeRevealRadius(0, 100, 100, 1000, 800, false)
	if !active0 || r0 != 0 || p0 != 0 {
		t.Fatalf("at 0ms got r=%v p=%v active=%v; want 0, 0, true", r0, p0, active0)
	}
	rMid, _, activeMid := mui.ThemeRevealRadius(mui.MotionThemeReveal/2, 100, 100, 1000, 800, false)
	rEnd, _, activeEnd := mui.ThemeRevealRadius(mui.MotionThemeReveal, 100, 100, 1000, 800, false)
	if !activeMid || rMid <= 0 || rMid >= rEnd {
		t.Fatalf("at 50%% got r=%v end=%v active=%v; want 0 < r < end, true", rMid, rEnd, activeMid)
	}
	if activeEnd {
		t.Fatal("at 100% theme reveal should be inactive")
	}
	_, _, activeReduce := mui.ThemeRevealRadius(50*time.Millisecond, 100, 100, 1000, 800, true)
	if activeReduce {
		t.Fatal("Reduce Motion must skip theme radial reveal")
	}
}

func TestR8CollapseMotion(t *testing.T) {
	// Source: R8 collapseAndRun (fade 150ms, scale 0.96 180ms, height shut 68ms+200ms).
	s0, o0, h0, done0 := mui.CollapseMotion(0, false)
	if done0 || s0 != 1 || o0 != 1 || h0 != 1 {
		t.Fatalf("at 0ms got s=%v o=%v h=%v done=%v", s0, o0, h0, done0)
	}
	sMid, oMid, hMid, doneMid := mui.CollapseMotion(180*time.Millisecond, false)
	if doneMid || oMid != 0 || sMid > 0.97 || hMid >= 1 || hMid <= 0 {
		t.Fatalf("at 180ms got s=%v o=%v h=%v done=%v", sMid, oMid, hMid, doneMid)
	}
	_, _, _, doneEnd := mui.CollapseMotion(mui.MotionCollapseTotal, false)
	if !doneEnd {
		t.Fatal("at 350ms collapse should be done")
	}
	sRed, oRed, hRed, doneRed := mui.CollapseMotion(55*time.Millisecond, true)
	if doneRed || sRed != 1 || hRed != 1 || oRed <= 0 || oRed >= 1 {
		t.Fatalf("Reduce Motion 55ms got s=%v o=%v h=%v done=%v", sRed, oRed, hRed, doneRed)
	}
	_, _, _, doneRedEnd := mui.CollapseMotion(mui.MotionCollapseReduce, true)
	if !doneRedEnd {
		t.Fatal("Reduce Motion at 110ms should be done")
	}
}

func TestR8CopySwapMotion(t *testing.T) {
	// Source: R8 .copy-swap-host (old icon blurs out to 0.62x, check blurs in from 0.7x + stroke draw).
	oldS, oldOp, oldB, chkS, chkOp, chkB, stroke := mui.CopySwapMotion(0, false)
	if oldS != 1 || oldOp != 1 || oldB != 0 || chkOp != 0 || chkB != 3 || chkS != 0.7 || stroke != 0 {
		t.Fatalf("at 0ms got old=(%v,%v,%v) chk=(%v,%v,%v,%v)", oldS, oldOp, oldB, chkS, chkOp, chkB, stroke)
	}
	oldS2, oldOp2, _, chkS2, chkOp2, chkB2, stroke2 := mui.CopySwapMotion(mui.MotionCopySwap+mui.MotionCheckDelay+mui.MotionCheckDraw, false)
	if oldOp2 != 0 || oldS2 > 0.63 || chkOp2 != 1 || chkS2 != 1 || chkB2 != 0 || stroke2 != 1 {
		t.Fatalf("at end got old=(%v,%v) chk=(%v,%v,%v,%v)", oldS2, oldOp2, chkS2, chkOp2, chkB2, stroke2)
	}
}

func TestR9SidebarToggleMotion(t *testing.T) {
	// Source: R9 sidebar show/hide (220ms EaseDrawer width, 140ms linear opacity, instant on Reduce Motion).
	w0, o0, anim0 := mui.SidebarToggleMotion(0, false, false)
	if !anim0 || w0 != 1 || o0 != 1 {
		t.Fatalf("closing 0ms got w=%v o=%v anim=%v", w0, o0, anim0)
	}
	wMid, oMid, animMid := mui.SidebarToggleMotion(110*time.Millisecond, false, false)
	if !animMid || wMid <= 0 || wMid >= 1 || oMid <= 0 || oMid >= 1 {
		t.Fatalf("closing 110ms got w=%v o=%v anim=%v", wMid, oMid, animMid)
	}
	wEnd, oEnd, animEnd := mui.SidebarToggleMotion(mui.MotionSidebarToggle, false, false)
	if animEnd || wEnd != 0 || oEnd != 0 {
		t.Fatalf("closing 220ms got w=%v o=%v anim=%v", wEnd, oEnd, animEnd)
	}
	wRed, oRed, animRed := mui.SidebarToggleMotion(10*time.Millisecond, true, true)
	if animRed || wRed != 1 || oRed != 1 {
		t.Fatalf("Reduce Motion opening got w=%v o=%v anim=%v", wRed, oRed, animRed)
	}
}
