package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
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
