package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// TestSettingsAPIPaneShowsBothProvidersAndSavesKey covers the API pane's AI section
// job: both sources are visible, the active one is marked, and editing a key
// writes it to settings.json without touching the other provider's key.
func TestSettingsAPIPaneShowsBothProvidersAndSavesKey(t *testing.T) {
	a := settingsTestApp(t)
	const openCodeKey = "test-opencode-go-key-not-real"
	const deepSeekKey = "test-deepseek-key-not-real"
	a.Settings.AI = core.AISettings{
		Provider:         string(core.AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: openCodeKey,
		DeepSeekAPIKey:   deepSeekKey,
	}
	_, tt := settingsTester(t, a, settingsAPI)

	if !tt.HasText("OpenCode Go") || !tt.HasText("DeepSeek") {
		t.Fatalf("AI pane is missing a provider name: %v", tt.Texts())
	}
	if !tt.HasText("Active") {
		t.Fatalf("AI pane does not mark the active provider: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "DeepSeek API key"); !ok {
		t.Fatalf("DeepSeek API key field not found: %v", tt.Texts())
	}

	const newDeepSeekKey = "test-deepseek-key-replaced-not-real"
	clickField(t, tt, "DeepSeek API key")
	tt.Command("selectAll")
	tt.Type(newDeepSeekKey)
	tt.Frame()

	saved := loadSettingsFile(t, a.Dir)
	if saved.AI.DeepSeekAPIKey != newDeepSeekKey {
		t.Fatalf("DeepSeek key saved as %q, want the edited key", saved.AI.DeepSeekAPIKey)
	}
	if saved.AI.OpenCodeGoAPIKey != openCodeKey {
		t.Fatalf("editing DeepSeek changed the OpenCode Go key to %q", saved.AI.OpenCodeGoAPIKey)
	}
	if saved.AI.Provider != string(core.AIProviderOpenCodeGo) {
		t.Fatalf("active provider changed to %q while editing a key", saved.AI.Provider)
	}
}

// TestSettingsAPIPaneSwitchesActiveProvider drives the provider segmented
// control: choosing DeepSeek saves it as the active source, and the choice
// survives a rebuild of the pane.
func TestSettingsAPIPaneSwitchesActiveProvider(t *testing.T) {
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{
		Provider:         string(core.AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: "test-opencode-go-key-not-real",
		DeepSeekAPIKey:   "test-deepseek-key-not-real",
	}
	_, tt := settingsTester(t, a, settingsAPI)

	group, ok := tt.AccessByRole(ui.RoleRadioGroup, "Active AI provider")
	if !ok {
		t.Fatalf("AI provider switch has no accessible group: %v", tt.AccessAll())
	}
	var deepSeek ui.AccessInfo
	found := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleRadio && info.Name == "DeepSeek" && info.Bounds.X >= group.Bounds.X &&
			info.Bounds.X+info.Bounds.W <= group.Bounds.X+group.Bounds.W+1 {
			deepSeek = info
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("DeepSeek segment not found inside %v", group.Bounds)
	}
	tt.ClickAt(deepSeek.Bounds.X+deepSeek.Bounds.W/2, deepSeek.Bounds.Y+deepSeek.Bounds.H/2)
	tt.Frame()

	saved := loadSettingsFile(t, a.Dir)
	if saved.AI.Provider != string(core.AIProviderDeepSeek) {
		t.Fatalf("saved active provider = %q, want deepseek", saved.AI.Provider)
	}
	if !tt.HasText("Active") {
		t.Fatal("the active badge disappeared after switching")
	}
}

// TestSettingsAPIPaneRevealTogglesPasswordMask keeps both key fields masked by
// default and lets the eye button show one provider's key without exposing the
// other.
func TestSettingsAPIPaneRevealTogglesPasswordMask(t *testing.T) {
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{
		Provider:         string(core.AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: "test-opencode-go-key-not-real",
		DeepSeekAPIKey:   "test-deepseek-key-not-real",
	}
	_, tt := settingsTester(t, a, settingsAPI)
	for _, name := range []string{"OpenCode Go API key", "DeepSeek API key"} {
		info, ok := tt.AccessByRole(ui.RoleTextField, name)
		if !ok {
			t.Fatalf("field %q missing", name)
		}
		if !info.Password {
			t.Fatalf("field %q is not masked before revealing: %+v", name, info)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Reveal AI key · OpenCode Go"); !ok {
		t.Fatalf("no reveal button for OpenCode Go: %v", tt.Texts())
	}
	if err := tt.Click("Reveal AI key · OpenCode Go"); err != nil {
		t.Fatalf("reveal OpenCode Go key: %v", err)
	}
	tt.Frame()

	open, ok := tt.AccessByRole(ui.RoleTextField, "OpenCode Go API key")
	if !ok || open.Password {
		t.Fatalf("OpenCode Go field after reveal: %+v", open)
	}
	deep, ok := tt.AccessByRole(ui.RoleTextField, "DeepSeek API key")
	if !ok || !deep.Password {
		t.Fatalf("DeepSeek field should stay masked: %+v", deep)
	}
	if got := a.Settings.AI.OpenCodeGoAPIKey; got != "test-opencode-go-key-not-real" {
		t.Fatalf("revealing changed the stored key: %q", got)
	}
}

// TestSettingsAPIPaneIncludesYouTubeKeyBeforeAI keeps every API credential in
// one pane: the YouTube Data API key sits above the AI section, saves to the
// existing setting, and General no longer asks for it.
func TestSettingsAPIPaneIncludesYouTubeKeyBeforeAI(t *testing.T) {
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{
		Provider:         string(core.AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: "test-opencode-go-key-not-real",
		DeepSeekAPIKey:   "test-deepseek-key-not-real",
	}
	_, tt := settingsTester(t, a, settingsAPI)
	field, ok := tt.AccessByRole(ui.RoleTextField, "API key")
	if !ok {
		t.Fatalf("API pane has no YouTube API key field: %v", tt.Texts())
	}
	if !tt.HasText("YouTube API") || !tt.HasText("AI") {
		t.Fatalf("API pane does not show both sections: %v", tt.Texts())
	}
	group, ok := tt.AccessByRole(ui.RoleRadioGroup, "Active AI provider")
	if !ok {
		t.Fatalf("API pane has no AI provider switch: %v", tt.Texts())
	}
	if field.Bounds.Y >= group.Bounds.Y {
		t.Fatalf("YouTube API key at y=%v is not above the AI section at y=%v", field.Bounds.Y, group.Bounds.Y)
	}
	for _, name := range []string{"OpenCode Go API key", "DeepSeek API key"} {
		ai, ok := tt.AccessByRole(ui.RoleTextField, name)
		if !ok {
			t.Fatalf("API pane is missing %q", name)
		}
		if ai.Bounds.Y <= group.Bounds.Y {
			t.Fatalf("%q at y=%v is not below the AI provider switch at y=%v", name, ai.Bounds.Y, group.Bounds.Y)
		}
	}

	originalAI := a.Settings.AI
	clickField(t, tt, "API key")
	tt.Command("selectAll")
	tt.Type("test-youtube-key-not-real")
	tt.Frame()
	saved := loadSettingsFile(t, a.Dir)
	if saved.APIKey != "test-youtube-key-not-real" {
		t.Fatalf("YouTube API key saved as %q", saved.APIKey)
	}
	if saved.AI != originalAI {
		t.Fatalf("editing the YouTube key changed AI settings: %+v", saved.AI)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "API key"); !ok {
		t.Fatal("YouTube API key field disappeared from the API pane")
	}

	_, general := settingsTester(t, a, settingsGeneral)
	if _, ok := general.AccessByRole(ui.RoleTextField, "API key"); ok {
		t.Fatal("General still asks for the YouTube API key")
	}
	if got := settingsPaneFromName("AI"); got != settingsAPI {
		t.Fatalf("legacy AI pane name restored %v, want API pane", got)
	}
}

// TestSettingsAPIPaneBilingualCopy checks the pane's labels and helpers in
// Simplified Chinese, matching the app's other settings panes.
func TestSettingsAPIPaneBilingualCopy(t *testing.T) {
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{Provider: string(core.AIProviderDeepSeek)}
	_, tt := settingsTester(t, a, settingsAPI)
	words := settingsCopy("zh-Hans")
	if !strings.Contains(words.aiProvider, "AI") || !strings.Contains(words.aiKeyHelper, "不会同步") {
		t.Fatalf("Chinese AI copy is incomplete: %+v", words)
	}
	if got := settingsAPI.titleIn("zh-Hans"); got != "API" {
		t.Fatalf("API pane title in Chinese = %q", got)
	}
	// The pane draws in the test context's English locale; both provider names
	// and the missing-key helper appear there.
	if !tt.HasText("No API key saved yet.") || !tt.HasText("OpenCode Go") || !tt.HasText("DeepSeek") {
		t.Fatalf("AI pane copy missing: %v", tt.Texts())
	}
}
