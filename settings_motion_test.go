package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func muiMotionIn() time.Duration  { return 240 * time.Millisecond }
func muiMotionOut() time.Duration { return 160 * time.Millisecond }

func frameSignature(tt *ui.Tester) []byte {
	img := tt.Image()
	b := img.Bounds()
	out := make([]byte, 0, b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			c := img.RGBAAt(x, y)
			out = append(out, c.R, c.G, c.B, c.A)
		}
	}
	return out
}

// TestSettingsOverlayMotionKeyframes covers the YOR-228 modal motion rule:
// opening and closing progress over 240 ms / 160 ms with visible intermediate
// frames, and Reduce Motion snaps between endpoints with no moving frames.
func TestSettingsOverlayMotionKeyframes(t *testing.T) {
	a := settingsTestApp(t)
	a.Settings.LastSettingsPane = settingsAppearance.name()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.shell, 1360, 930)
	tt.Frame()

	w.openSettingsWindow()
	tt.Frame()
	if !w.settingsWindow.open || !w.settingsWindow.animating {
		t.Fatalf("open state: open=%v animating=%v", w.settingsWindow.open, w.settingsWindow.animating)
	}
	start := frameSignature(tt)
	if w.settingsWindow.animProgress >= 0.05 {
		t.Fatalf("opening starts at progress %v, want near 0", w.settingsWindow.animProgress)
	}
	tt.Advance(muiMotionIn() / 2)
	tt.Frame()
	mid := frameSignature(tt)
	if bytes.Equal(start, mid) {
		t.Fatal("the 50% opening frame is identical to the 0% frame")
	}
	if p := w.settingsWindow.animProgress; p <= 0.05 || p >= 0.99 {
		t.Fatalf("mid-opening progress = %v, want between 0 and 1", p)
	}
	tt.Advance(muiMotionIn()/2 + 10*time.Millisecond)
	tt.Frame()
	end := frameSignature(tt)
	if bytes.Equal(mid, end) || bytes.Equal(start, end) {
		t.Fatal("the 100% opening frame is not distinct from earlier frames")
	}
	if w.settingsWindow.animating || w.settingsWindow.animProgress != 1 {
		t.Fatalf("after opening animation: animating=%v progress=%v", w.settingsWindow.animating, w.settingsWindow.animProgress)
	}

	w.closeSettingsWindow()
	tt.Frame()
	if !w.settingsWindow.closing || !w.settingsWindow.animating {
		t.Fatalf("close state: closing=%v animating=%v", w.settingsWindow.closing, w.settingsWindow.animating)
	}
	tt.Advance(muiMotionOut() / 2)
	tt.Frame()
	closeMid := frameSignature(tt)
	if bytes.Equal(mid, closeMid) && w.settingsWindow.animProgress <= 0.05 {
		t.Fatal("the 50% closing frame did not animate")
	}
	if p := w.settingsWindow.animProgress; p <= 0.05 || p >= 0.99 {
		t.Fatalf("mid-closing progress = %v, want between 0 and 1", p)
	}
	tt.Advance(muiMotionOut()/2 + 10*time.Millisecond)
	tt.Frame()
	if w.settingsWindow.open || w.settingsWindow.closing || w.settingsWindow.animating {
		t.Fatalf("after closing: open=%v closing=%v animating=%v", w.settingsWindow.open, w.settingsWindow.closing, w.settingsWindow.animating)
	}

	// Reduce Motion: opening and closing happen at once, no in-between progress.
	a.Settings.ReduceMotion = true
	w.openSettingsWindow()
	tt.Frame()
	if w.settingsWindow.animating || w.settingsWindow.animProgress != 1 {
		t.Fatalf("Reduce Motion opening: animating=%v progress=%v", w.settingsWindow.animating, w.settingsWindow.animProgress)
	}
	w.closeSettingsWindow()
	tt.Frame()
	if w.settingsWindow.open || w.settingsWindow.closing {
		t.Fatalf("Reduce Motion closing left open=%v closing=%v", w.settingsWindow.open, w.settingsWindow.closing)
	}
}

// TestSettingsOverlayOpenSwitchClose covers the in-window sheet's real
// interaction paths: it opens over the shell, switches pane from the sidebar,
// closes from the X button, Escape, and a scrim click.
func TestSettingsOverlayOpenSwitchClose(t *testing.T) {
	a := settingsTestApp(t)
	a.Settings.LastSettingsPane = settingsGeneral.name()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.shell, 1360, 930)
	tt.Frame()
	w.openSettingsWindow()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !w.settingsWindow.open {
		t.Fatal("settings sheet did not open in the shell")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, settingsCloseLabel("en")); !ok {
		// The sheet's panel carries the close label as its dialog name.
		if !tt.HasText("Refresh & Sync") {
			t.Fatalf("settings sheet content missing: %v", tt.Texts())
		}
	}
	// Switch to Appearance from the icon sidebar.
	if btn, ok := tt.AccessByRole(ui.RoleTab, "Appearance"); ok {
		tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
	} else if err := tt.Click("Appearance"); err != nil {
		t.Fatalf("Appearance tab: %v", err)
	}
	tt.Frame()
	if w.settingsWindow.pane != settingsAppearance {
		t.Fatalf("pane = %v, want Appearance", w.settingsWindow.pane)
	}

	// Close from the header X.
	if err := tt.Click(settingsCloseLabel("en")); err != nil {
		t.Fatalf("close X: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if w.settingsWindow.open || w.settingsWindow.closing {
		t.Fatalf("after X close: open=%v closing=%v", w.settingsWindow.open, w.settingsWindow.closing)
	}

	// Reopen and close with Escape.
	w.openSettingsWindow()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if w.settingsWindow.open {
		t.Fatal("Escape did not close the settings sheet")
	}

	// Reopen and close by clicking the scrim outside the 740 x 560 sheet.
	w.openSettingsWindow()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(80, 450)
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if w.settingsWindow.open {
		t.Fatal("clicking the scrim did not close the settings sheet")
	}
}
