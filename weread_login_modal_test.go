package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The three tabs of the WeRead login / pairing sheet share the prototype's
// 460 pt compact-sheet width and stay put horizontally when switched.
func TestWereadLoginModalKeepsOneWidthAcrossTabs(t *testing.T) {
	_, w, tt, _ := setupWereadPairUI(t, false)
	w.openWereadLogin()
	tt.Frame()

	var first ui.Rect
	labels := []string{"", "QR Scan", "LAN Pair", "Manual"}
	for _, label := range labels {
		if label != "" {
			if err := tt.Click(label); err != nil {
				t.Fatalf("click %s: %v", label, err)
			}
			tt.Advance(segThumbDuration)
			tt.Frame()
		}
		panel, ok := tt.AccessByRole(ui.RoleDialog, "Connect WeRead")
		if !ok {
			t.Fatalf("%s tab: dialog missing; texts=%v", label, tt.Texts())
		}
		if panel.Bounds.W != wereadLoginModalWidth {
			t.Fatalf("%s tab: dialog width = %v, want %v (bounds=%v)", label, panel.Bounds.W, wereadLoginModalWidth, panel.Bounds)
		}
		if wereadLoginModalWidth != 460 {
			t.Fatalf("modal width = %v, want prototype compact-sheet width 460", wereadLoginModalWidth)
		}
		if label == "" {
			first = panel.Bounds
			qr, qrOK := tt.AccessByRole(ui.RoleRadio, "QR Scan")
			manual, manualOK := tt.AccessByRole(ui.RoleRadio, "Manual")
			pair, pairOK := tt.AccessByRole(ui.RoleRadio, "LAN Pair")
			if !qrOK || !manualOK || !pairOK {
				t.Fatalf("login tabs missing: qr=%v manual=%v pair=%v texts=%v", qrOK, manualOK, pairOK, tt.Texts())
			}
			// Prototype sheet-body inset 16 px + 1 px border = 17 pt, plus the
			// track border 1 pt and padding 2 pt: the 426 pt track holds three
			// 138.67 pt tabs, matching the rendered prototype's 139 px thumb.
			inset := qr.Bounds.X - panel.Bounds.X
			if inset < 19.5 || inset > 20.5 {
				t.Fatalf("first tab inset = %v, want 20 (17 sheet + 1 track border + 2 track padding)", inset)
			}
			span := pair.Bounds.X + pair.Bounds.W - qr.Bounds.X
			if span < 419.5 || span > 420.5 {
				t.Fatalf("tab strip inner span = %v, want 420 (prototype 426 pt track minus border and padding)", span)
			}
			wantSegW := (wereadLoginModalWidth - 2*17 - 2 - 4 - 4) / 3
			for _, seg := range []ui.Rect{qr.Bounds, manual.Bounds, pair.Bounds} {
				if seg.W < wantSegW-0.5 || seg.W > wantSegW+0.5 {
					t.Fatalf("tab width = %v, want %v", seg.W, wantSegW)
				}
			}
			continue
		}
		if panel.Bounds.X != first.X {
			t.Fatalf("%s tab: dialog x = %v, want %v (no horizontal jump)", label, panel.Bounds.X, first.X)
		}
	}
}

// Switching tabs slides the white thumb over 240 ms with the jelly/drawer
// easing, and Under Reduce Motion it jumps straight to the chosen segment.
func TestWereadLoginTabThumbSlidesAndSnapsUnderReduceMotion(t *testing.T) {
	a, w, tt, _ := setupWereadPairUI(t, false)
	w.openWereadLogin()
	tt.Frame()

	st := segThumbFor(wereadLoginTabsKey)
	if !st.init || st.selIdx != 1 || !st.start.IsZero() {
		t.Fatalf("initial thumb state = %+v, want settled on manual tab", st)
	}
	// Manual is the starting tab without a webview; QR is the first segment.
	if st.curX <= 0 {
		t.Fatalf("manual thumb x = %v, want after the QR segment", st.curX)
	}

	qrSeg, ok := tt.AccessByRole(ui.RoleRadio, "QR Scan")
	if !ok {
		t.Fatalf("QR segment missing; texts=%v", tt.Texts())
	}
	manualSeg, ok := tt.AccessByRole(ui.RoleRadio, "Manual")
	if !ok {
		t.Fatalf("Manual segment missing; texts=%v", tt.Texts())
	}
	img := tt.Image()
	bgAt := func(b ui.Rect) [3]uint32 {
		x, y := int(b.X+10), int(b.Y+b.H/2)
		c := img.RGBAAt(x, y)
		return [3]uint32{uint32(c.R), uint32(c.G), uint32(c.B)}
	}
	selectedRGB, unselectedRGB := bgAt(manualSeg.Bounds), bgAt(qrSeg.Bounds)
	if selectedRGB == unselectedRGB {
		t.Fatalf("selected and unselected segments share the same background %v", selectedRGB)
	}

	fromX := st.curX
	if err := tt.Click("QR Scan"); err != nil {
		t.Fatalf("click QR Scan: %v", err)
	}
	tt.Frame()
	if st.selIdx != 0 {
		t.Fatalf("thumb selIdx = %d, want 0", st.selIdx)
	}
	if st.start.IsZero() {
		t.Fatal("thumb did not start a slide animation")
	}
	if !tt.FramePending() {
		t.Fatal("thumb animation did not request another frame")
	}

	// EaseJelly reaches its endpoint early, so sample the first quarter where
	// the thumb is still strictly between its start and target positions.
	tt.Advance(segThumbDuration / 8)
	if st.start.IsZero() {
		t.Fatalf("early thumb state = %+v, expected a frame in flight", st)
	}
	if st.curX >= fromX || st.curX <= st.toX {
		t.Fatalf("early thumb x = %v (from %v to %v), want moving left", st.curX, fromX, st.toX)
	}

	tt.Advance(segThumbDuration)
	tt.Frame()
	if !st.start.IsZero() || st.curX != st.toX || st.curX >= fromX {
		t.Fatalf("settled thumb state = %+v, want at QR segment x=%v", st, st.toX)
	}
	if tt.FramePending() {
		t.Fatal("thumb kept requesting frames after settling")
	}

	// Pixel check: the white thumb now sits on QR and no longer on Manual.
	// Tab bodies differ in height, so re-read the segments' new positions.
	qrSeg, ok = tt.AccessByRole(ui.RoleRadio, "QR Scan")
	if !ok {
		t.Fatal("QR segment missing after slide")
	}
	manualSeg, ok = tt.AccessByRole(ui.RoleRadio, "Manual")
	if !ok {
		t.Fatal("Manual segment missing after slide")
	}
	after := tt.Image()
	pixelAt := func(b ui.Rect) [3]uint32 {
		c := after.RGBAAt(int(b.X+10), int(b.Y+b.H/2))
		return [3]uint32{uint32(c.R), uint32(c.G), uint32(c.B)}
	}
	if got := pixelAt(qrSeg.Bounds); got != selectedRGB {
		t.Fatalf("QR thumb pixel after slide = %v, want %v", got, selectedRGB)
	}
	if got := pixelAt(manualSeg.Bounds); got != unselectedRGB {
		t.Fatalf("Manual thumb pixel after slide = %v, want %v", got, unselectedRGB)
	}

	// Reduce Motion jumps straight to the target without in-flight frames.
	a.Settings.ReduceMotion = true
	if err := tt.Click("LAN Pair"); err != nil {
		t.Fatalf("click LAN Pair: %v", err)
	}
	tt.Frame()
	if st.selIdx != 2 || !st.start.IsZero() || st.curX != st.toX {
		t.Fatalf("Reduce Motion thumb state = %+v, want snapped to LAN Pair", st)
	}
	if tt.FramePending() {
		t.Fatal("Reduce Motion still requested animation frames")
	}
}
