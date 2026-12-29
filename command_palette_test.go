package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func paletteSearchField(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTextField && a.Placeholder == "Search videos, articles, books or commands…" {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestCommandPaletteSearchFocusesAndRunsFilteredCommand drives the command
// palette the way Cmd+K does: the search input must take focus without a
// click, typing must narrow the commands, and a clicked row must run.
func TestCommandPaletteSearchFocusesAndRunsFilteredCommand(t *testing.T) {
	w := chromeWindow(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	w.openCommandPalette()
	tt.Frame()
	field, ok := paletteSearchField(tt)
	if !ok {
		t.Fatalf("palette did not render its search field: %+v", tt.AccessAll())
	}
	if !field.Focused {
		t.Fatalf("palette search field is not focused after opening: %+v", field)
	}

	tt.Type("rss")
	tt.Frame()
	if field, _ = paletteSearchField(tt); field.Value != "rss" {
		t.Fatalf("typed query reached the field as %q, want %q", field.Value, "rss")
	}
	if !tt.HasText("Go to RSS") {
		t.Fatalf("typed query did not keep the RSS command: %q", tt.Texts())
	}
	if tt.HasText("Open Settings") {
		t.Fatalf("typed query did not filter out unrelated commands: %q", tt.Texts())
	}

	if err := tt.Click("Go to RSS"); err != nil {
		t.Fatalf("click filtered command: %v", err)
	}
	tt.Frame()
	if got := w.activeWorkspaceName(); got != WorkspaceRSS {
		t.Fatalf("command switched to %q, want %q", got, WorkspaceRSS)
	}
	if w.cmdPalette().open {
		t.Fatal("palette stayed open after running its command")
	}
}
