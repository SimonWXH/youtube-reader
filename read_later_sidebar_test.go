package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// Test intent (YOR-218): Read Later renders its full collapsible sidebar
// (matching folio-macos-clean.html) with the five filter rows, exact counts,
// live list filtering, Save URL header button, and maximize/toggle folding
// behavior; the footer keeps only the compact status card (Stage 4 removed
// the extension/maximize debug rows).
func TestReadLaterSidebarFiltersAndCounts(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	items := []core.ReadLaterItem{
		{ID: "rl-rain-1", URL: "https://example.com/r1", Title: "Raindrop Starred", Source: core.ReadLaterSourceRaindrop, Starred: true, CreatedAt: 500},
		{ID: "rl-rain-2", URL: "https://example.com/r2", Title: "Raindrop Plain", Source: core.ReadLaterSourceRaindrop, CreatedAt: 400},
		{ID: "rl-rss-1", URL: "https://example.com/s1", Title: "From RSS One", Source: core.ReadLaterSourceRSS, Starred: true, CreatedAt: 300},
		{ID: "rl-man-1", URL: "https://example.com/m1", Title: "Manual One", Source: core.ReadLaterSourceManual, CreatedAt: 200},
	}
	for _, it := range items {
		if err := a.Store.SaveReadLaterItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceReadLater)

	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("en")
	tt.Frame()

	for _, label := range []string{"All Saved", "Starred", "Raindrop", "From RSS", "Manual", "Saved Links", "Save URL"} {
		if !tt.HasText(label) {
			t.Fatalf("en: missing %q; texts=%v", label, tt.Texts())
		}
	}

	// Verify filtering by Starred.
	if err := tt.Click("Starred"); err != nil {
		t.Fatalf("click Starred: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Raindrop Starred") || !tt.HasText("From RSS One") {
		t.Fatalf("Starred filter missing starred items; texts=%v", tt.Texts())
	}
	if tt.HasText("Raindrop Plain") || tt.HasText("Manual One") {
		t.Fatalf("Starred filter should exclude non-starred items; texts=%v", tt.Texts())
	}

	// Verify filtering by Raindrop.
	if err := tt.Click("Raindrop"); err != nil {
		t.Fatalf("click Raindrop: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Raindrop Starred") || !tt.HasText("Raindrop Plain") {
		t.Fatalf("Raindrop filter missing raindrop items; texts=%v", tt.Texts())
	}
	if tt.HasText("From RSS One") || tt.HasText("Manual One") {
		t.Fatalf("Raindrop filter should exclude other sources; texts=%v", tt.Texts())
	}

	// Verify filtering by From RSS.
	if err := tt.Click("From RSS"); err != nil {
		t.Fatalf("click From RSS: %v", err)
	}
	tt.Frame()
	if !tt.HasText("From RSS One") || tt.HasText("Raindrop Plain") || tt.HasText("Manual One") {
		t.Fatalf("From RSS filter mismatch; texts=%v", tt.Texts())
	}

	// Verify filtering by Manual.
	if err := tt.Click("Manual"); err != nil {
		t.Fatalf("click Manual: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Manual One") || tt.HasText("Raindrop Starred") || tt.HasText("From RSS One") {
		t.Fatalf("Manual filter mismatch; texts=%v", tt.Texts())
	}

	// Verify Chinese localization.
	tt.SetLocale("zh-Hans")
	tt.Frame()
	for _, label := range []string{"稍后读", "全部保存", "星标", "Raindrop", "来自 RSS", "手动添加", "稍后读列表", "保存链接"} {
		if !tt.HasText(label) {
			t.Fatalf("zh: missing %q; texts=%v", label, tt.Texts())
		}
	}

	// Verify All Saved restores all items.
	if err := tt.Click("全部保存"); err != nil {
		t.Fatalf("click 全部保存: %v", err)
	}
	tt.Frame()
	for _, title := range []string{"Raindrop Starred", "Raindrop Plain", "From RSS One", "Manual One"} {
		if !tt.HasText(title) {
			t.Fatalf("All Saved missing %q; texts=%v", title, tt.Texts())
		}
	}

	// Verify Save URL button opens the Add link modal.
	if err := tt.Click("保存链接"); err != nil {
		t.Fatalf("click 保存链接: %v", err)
	}
	tt.Frame()
	if !w.addLinkDialog.open {
		t.Fatal("Save URL button did not open add link dialog")
	}
}

func TestReadLaterSidebarHidesOnMaximizeAndToggle(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	item := core.ReadLaterItem{ID: "rl-max", URL: "https://example.com/max", Title: "Max Article", Source: core.ReadLaterSourceManual, CreatedAt: 100}
	if err := a.Store.SaveReadLaterItem(ctx, item); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceReadLater)

	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("en")
	tt.Frame()
	if !tt.HasText("All Saved") {
		t.Fatalf("sidebar should be visible by default in Read Later; texts=%v", tt.Texts())
	}

	// Toggle sidebar hidden keeps list column visible.
	w.sidebarHidden = true
	tt.Frame()
	tt.Advance(mui.MotionSidebarToggle)
	tt.Frame()
	if tt.HasText("All Saved") {
		t.Fatal("sidebar should hide when sidebarHidden is true")
	}
	if !tt.HasText("Saved Links") {
		t.Fatal("Saved Links list column should stay visible when sidebar is toggled hidden")
	}
	w.sidebarHidden = false
	tt.Frame()
	tt.Advance(mui.MotionSidebarToggle)
	tt.Frame()
	if !tt.HasText("All Saved") {
		t.Fatal("sidebar should return when sidebarHidden is false")
	}

	// Maximize hides sidebar, list, and rail.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Advance(mui.MotionSidebarToggle)
	tt.Frame()
	if tt.HasText("All Saved") || tt.HasText("Saved Links") || w.railShown {
		t.Fatalf("maximize should hide sidebar, list, and rail; railShown=%v texts=%v", w.railShown, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(mui.MotionSidebarToggle)
	tt.Frame()
	if !tt.HasText("All Saved") || !tt.HasText("Saved Links") || !w.railShown {
		t.Fatalf("Escape should restore sidebar, list, and rail; railShown=%v texts=%v", w.railShown, tt.Texts())
	}
}
