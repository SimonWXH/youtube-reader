package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// writePBG writes a tester frame as PNG for visual evidence.
func writeEvidencePNG(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSettingsStage3Evidence renders the seven settings panes and three compact
// dialogs for side-by-side comparison with folio-macos-clean.html when
// MYGO_STAGE3_DIR is set, and writes the motion keyframes when
// MYGO_STAGE3_MOTION_DIR is set.
func TestSettingsStage3Evidence(t *testing.T) {
	dir := os.Getenv("MYGO_STAGE3_DIR")
	motionDir := os.Getenv("MYGO_STAGE3_MOTION_DIR")
	framesDir := os.Getenv("MYGO_STAGE3_FRAMES_DIR")
	if dir == "" && motionDir == "" && framesDir == "" {
		t.Skip("MYGO_STAGE3_DIR, MYGO_STAGE3_MOTION_DIR and MYGO_STAGE3_FRAMES_DIR are unset")
	}

	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		panes := []struct {
			pane settingsPane
			name string
		}{
			{settingsGeneral, "settings-general"},
			{settingsAppearance, "settings-appearance"},
			{settingsAPI, "settings-api"},
			{settingsReading, "settings-reading"},
			{settingsBackups, "settings-backups"},
			{settingsNotifications, "settings-notifications"},
			{settingsAbout, "settings-about"},
		}
		for _, entry := range panes {
			for _, locale := range []string{"en", "zh-Hans"} {
				a := settingsTestApp(t)
				a.RSSFeeds = []core.RSSFeed{{ID: "feed-1", Title: "Example Feed"}}
				a.ReadLaterItems = []core.ReadLaterItem{{ID: "rl-1", Title: "Saved Article"}}
				a.Groups = []core.ChannelGroup{{ID: "grp-tech", Name: "Tech", ChannelIDs: []string{"ch-a"}}}
				a.Sync.Groups = map[string]core.ChannelGroup{"grp-tech": {ID: "grp-tech", Name: "Tech", ChannelIDs: []string{"ch-a"}}}
				a.Settings.LastSettingsPane = entry.pane.name()
				w := &Window{app: a, selectedIndex: new(int)}
				tt := ui.NewTester(w.shell, 1360, 930)
				tt.SetLocale(locale)
				tt.Frame()
				w.openSettingsWindow()
				tt.Frame()
				tt.Advance(400 * time.Millisecond)
				tt.Frame()
				suffix := ""
				if locale == "zh-Hans" {
					suffix = "-zh"
				}
				writeEvidencePNG(t, dir, entry.name+suffix+".png", tt)
				if entry.pane == settingsNotifications {
					// One expanded group shows the prototype's grouped channel rows.
					if btn, ok := tt.AccessByRole(ui.RoleButton, "Expand Tech"); ok {
						tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
						tt.Frame()
						tt.Advance(250 * time.Millisecond)
						tt.Frame()
						writeEvidencePNG(t, dir, entry.name+"-expanded"+suffix+".png", tt)
					} else if btn, ok := tt.AccessByRole(ui.RoleButton, "展开 Tech"); ok {
						tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
						tt.Frame()
						tt.Advance(250 * time.Millisecond)
						tt.Frame()
						writeEvidencePNG(t, dir, entry.name+"-expanded"+suffix+".png", tt)
					}
				}
			}
		}

		// Add subscription dialog.
		for _, locale := range []string{"en", "zh-Hans"} {
			_, w := addDialogTestApp(t)
			tt := ui.NewTester(w.shell, 1360, 930)
			tt.SetLocale(locale)
			tt.Frame()
			w.openAddDialog()
			tt.Frame()
			suffix := ""
			if locale == "zh-Hans" {
				suffix = "-zh"
			}
			writeEvidencePNG(t, dir, "add-sub"+suffix+".png", tt)
		}

		// Add RSS dialog.
		for _, locale := range []string{"en", "zh-Hans"} {
			_, w := setupRSSTestApp(t)
			tt := ui.NewTester(w.shell, 1360, 930)
			tt.SetLocale(locale)
			tt.Frame()
			w.openAddRSSDialog()
			tt.Frame()
			suffix := ""
			if locale == "zh-Hans" {
				suffix = "-zh"
			}
			writeEvidencePNG(t, dir, "add-rss"+suffix+".png", tt)
		}

		// Read Later Add Link dialog.
		for _, locale := range []string{"en", "zh-Hans"} {
			_, w := setupWorkspaceTestApp(t)
			w.selectWorkspace(WorkspaceReadLater)
			tt := ui.NewTester(w.shell, 1360, 930)
			tt.SetLocale(locale)
			tt.Frame()
			w.openAddLinkDialog()
			tt.Frame()
			suffix := ""
			if locale == "zh-Hans" {
				suffix = "-zh"
			}
			writeEvidencePNG(t, dir, "add-link"+suffix+".png", tt)
		}
	}

	if motionDir != "" {
		if err := os.MkdirAll(motionDir, 0o755); err != nil {
			t.Fatal(err)
		}
		a := settingsTestApp(t)
		a.Settings.LastSettingsPane = settingsAppearance.name()
		w := &Window{app: a, selectedIndex: new(int)}
		tt := ui.NewTester(w.shell, 1360, 930)
		tt.Frame()
		w.openSettingsWindow()
		tt.Frame()
		// 2 ms into the entrance keeps the 0% frame distinct from the bare
		// window that the closing end frame shows, so every evidence image has
		// a unique MD5.
		tt.Advance(2 * time.Millisecond)
		tt.Frame()
		writeEvidencePNG(t, motionDir, "open-0ms.png", tt)
		tt.Advance(muiMotionIn()/2 - 2*time.Millisecond)
		tt.Frame()
		writeEvidencePNG(t, motionDir, "open-50ms.png", tt)
		tt.Advance(muiMotionIn()/2 + 10*time.Millisecond)
		tt.Frame()
		writeEvidencePNG(t, motionDir, "open-100ms.png", tt)

		w.closeSettingsWindow()
		tt.Frame()
		tt.Advance(2 * time.Millisecond)
		tt.Frame()
		writeEvidencePNG(t, motionDir, "close-0ms.png", tt)
		tt.Advance(muiMotionOut()/2 - 2*time.Millisecond)
		tt.Frame()
		writeEvidencePNG(t, motionDir, "close-50ms.png", tt)
		tt.Advance(muiMotionOut()/2 + 10*time.Millisecond)
		tt.Frame()
		writeEvidencePNG(t, motionDir, "close-100ms.png", tt)
	}

	if framesDir != "" {
		if err := os.MkdirAll(framesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		a := settingsTestApp(t)
		a.Settings.LastSettingsPane = settingsGeneral.name()
		w := &Window{app: a, selectedIndex: new(int)}
		tt := ui.NewTester(w.shell, 1360, 930)
		tt.Frame()
		frame := 0
		writeFrame := func() {
			name := filepath.Join(framesDir, "frame-"+padFrame(frame)+".png")
			frame++
			var buf bytes.Buffer
			if err := png.Encode(&buf, tt.Image()); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		w.openSettingsWindow()
		tt.Frame()
		writeFrame()
		for i := 0; i < 8; i++ {
			tt.Advance(30 * time.Millisecond)
			tt.Frame()
			writeFrame()
		}
		for i := 0; i < 16; i++ {
			tt.Advance(30 * time.Millisecond)
			tt.Frame()
			writeFrame()
		}
		w.closeSettingsWindow()
		tt.Frame()
		writeFrame()
		for i := 0; i < 7; i++ {
			tt.Advance(30 * time.Millisecond)
			tt.Frame()
			writeFrame()
		}
	}
}

func padFrame(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	hi, lo := n/10, n%10
	return string([]rune{rune('0' + hi), rune('0' + lo)})
}
