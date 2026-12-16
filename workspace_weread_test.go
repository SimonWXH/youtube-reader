package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// The sync button cannot fetch without an approved Secrets key, so pressing it
// only explains that. The explanation must follow the interface language, as
// the rest of the WeChat Notes page does.
func TestWereadSyncExplanationIsBilingual(t *testing.T) {
	_, w := setupWorkspaceTestApp(t)
	w.app.WereadSyncBlocked = true
	w.selectWorkspace(WorkspaceWeChatNotes)

	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	if !tt.HasText("Syncing needs an approved WeRead key in Secrets (weread/api-key). Nothing was fetched.") {
		t.Fatal("English interface is missing the English sync explanation")
	}

	tt.SetLocale("zh-CN")
	tt.Frame()
	if !tt.HasText("同步需要先在 Secrets 中批准微信读书密钥（weread/api-key），本次没有抓取。") {
		t.Fatal("Chinese interface is missing the Chinese sync explanation")
	}
	if tt.HasText("Syncing needs an approved WeRead key in Secrets (weread/api-key). Nothing was fetched.") {
		t.Fatal("Chinese interface still shows the English sync explanation")
	}
}

// The page reads the local library, so books and their notes saved earlier must
// appear without any network, and the tabs must filter by their local meaning:
// favorites keep finished or starred books, stats count what is stored.
func TestWereadPageShowsStoredBooksAndNotes(t *testing.T) {
	_, w := setupWorkspaceTestApp(t)
	ctx := context.Background()
	books := []core.WereadBook{
		{ID: core.NewWereadBookID("b1"), BookID: "b1", Title: "深入理解计算机系统", Author: "Randal", NoteCount: 1, ReviewCount: 1, MarkedStatus: 1, UpdatedAt: 100},
		{ID: core.NewWereadBookID("b2"), BookID: "b2", Title: "Go 语言设计与实现", Author: "左书祺", NoteCount: 1, UpdatedAt: 200},
	}
	if err := w.app.Store.SaveWereadBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	notes := []core.WereadNote{
		{ID: core.NewWereadHighlightID("h1"), BookID: "b1", Kind: core.WereadHighlight, Content: "程序的本质是状态机", UpdatedAt: 1},
		{ID: core.NewWereadReviewID("r1"), BookID: "b1", Kind: core.WereadThought, Content: "这一章讲缓存", UpdatedAt: 2},
	}
	if err := w.app.Store.SaveWereadNotes(ctx, notes); err != nil {
		t.Fatal(err)
	}
	if err := w.app.ReloadWeread(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceWeChatNotes)

	tt := ui.NewTester(w.view, 1280, 808)
	tt.Frame()
	for _, want := range []string{"深入理解计算机系统", "Go 语言设计与实现", "程序的本质是状态机", "这一章讲缓存"} {
		if !tt.HasText(want) {
			t.Fatalf("shelf view is missing %q", want)
		}
	}

	w.app.WereadSelectedBookID = "b2"
	tt.Frame()
	if tt.HasText("程序的本质是状态机") {
		t.Fatal("b2 has no notes, so its pane should show none")
	}
	if err := tt.Click("Favorites"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("程序的本质是状态机") {
		t.Fatal("favorites tab should fall back to the finished book's notes")
	}

	if err := tt.Click("Stats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wantCounts := []struct {
		label string
		value string
	}{
		{"Books", "2"},
		{"Total notes", "3"}, // b1 has 1 highlight + 1 thought, b2 has 1 highlight
		{"Highlights", "1"},
		{"Thoughts", "1"},
	}
	texts := tt.Texts()
	for _, want := range wantCounts {
		found := false
		for i := 0; i+1 < len(texts); i++ {
			if texts[i] == want.label && texts[i+1] == want.value {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("stats view should show %s = %s, texts: %v", want.label, want.value, texts)
		}
	}
}
