package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
	if !tt.HasText("Data APIs (Local only)") || !tt.HasText("LLM Provider") {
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
	if words.aiModel != "模型" || !strings.Contains(words.aiModelDefaultFmt, "默认") ||
		!strings.Contains(words.aiModelsLoading, "正在获取") || !strings.Contains(words.aiModelsErrorFmt, "获取模型失败") ||
		!strings.Contains(words.aiModelsEmpty, "未返回") || words.aiModelsRetry != "重试" || !strings.Contains(words.aiModelsNeedKey, "可选模型") {
		t.Fatalf("Chinese AI model copy is incomplete: %+v", words)
	}
	if got := settingsAPI.titleIn("zh-Hans"); got != "AI 与接口" {
		t.Fatalf("API pane title in Chinese = %q", got)
	}
	// The pane draws in the test context's English locale; both provider names
	// and the missing-key helper appear there.
	if !tt.HasText("No API key saved yet.") || !tt.HasText("OpenCode Go") || !tt.HasText("DeepSeek") {
		t.Fatalf("AI pane copy missing: %v", tt.Texts())
	}
}

// settingsScrollIntoView wheels the API pane until the named control is fully
// inside the 740 x 560 settings sheet, as a reader scrolling to the model selector does.
func settingsScrollIntoView(t *testing.T, tt *ui.Tester, name string, role ui.Role) ui.AccessInfo {
	t.Helper()
	var last ui.AccessInfo
	var lastOK bool
	for range 80 {
		if role != 0 {
			last, lastOK = tt.AccessByRole(role, name)
		} else {
			last, lastOK = tt.Access(name)
		}
		if lastOK && last.Bounds.Y >= 0 && last.Bounds.Y+last.Bounds.H <= settingsWindowHeight &&
			last.Bounds.X >= 0 && last.Bounds.X+last.Bounds.W <= settingsWindowWidth {
			return last
		}
		tt.Wheel(settingsWindowWidth/2, settingsWindowHeight/2, 0, 80)
		tt.Frame()
	}
	t.Fatalf("control %q never scrolled into the settings window: ok=%v bounds=%+v", name, lastOK, last.Bounds)
	return ui.AccessInfo{}
}

// waitAIModels waits for the background model fetch to leave provider's
// selector in the wanted state and returns that state.
func waitAIModels(t *testing.T, w *Window, provider core.AIProviderID, cond func(aiModelState) bool) aiModelState {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		state := w.aiModelState(provider)
		if cond(state) {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("AI model state for %s = %+v, condition not met in time", provider, state)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func clickSettingsControl(t *testing.T, tt *ui.Tester, name string, role ui.Role) {
	t.Helper()
	info := settingsScrollIntoView(t, tt, name, role)
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

// TestSettingsAIModelSelectorFetchesAndSavesChoice covers the API pane's model
// selector: leaving a provider's key field fetches its OpenAI-compatible model
// list, chat models are offered while embedding models are not, and a choice
// saves to settings.json and reopens selected.
func TestSettingsAIModelSelectorFetchesAndSavesChoice(t *testing.T) {
	previousDebounce := aiModelDebounce
	aiModelDebounce = 0
	t.Cleanup(func() { aiModelDebounce = previousDebounce })

	const key = "test-opencode-go-key-not-real"
	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/openai/v1/models" {
			_, _ = io.WriteString(w, `{"data":[{"id":"text-embedding-4","type":"embedding"},{"id":"deepseek-v4.1-flash","type":"chat"},{"id":"kimi-k3","type":"chat"}]}`)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(ts.Close)
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{Provider: string(core.AIProviderOpenCodeGo), OpenCodeGoAPIKey: key}
	a.aiClient = core.NewAIClient(core.WithAIHTTPClient(ts.Client()), core.WithAIEndpoint(core.AIProviderOpenCodeGo, ts.URL))
	w, tt := settingsTester(t, a, settingsAPI)

	if !tt.HasText("Fetching available models…") {
		t.Fatalf("the saved key's selector does not show the fetching state: %v", tt.Texts())
	}
	if !tt.HasText("Add an API key to choose a model.") {
		t.Fatalf("the keyless provider does not ask for a key: %v", tt.Texts())
	}

	clickSettingsControl(t, tt, "OpenCode Go API key", ui.RoleTextField)
	clickSettingsControl(t, tt, "DeepSeek API key", ui.RoleTextField)
	waitAIModels(t, w, core.AIProviderOpenCodeGo, func(s aiModelState) bool { return s.loaded })
	tt.Frame()
	if gotPath != "/openai/v1/models" || gotAuth != "Bearer "+key {
		t.Fatalf("model fetch = %q auth %q, want /openai/v1/models with the key", gotPath, gotAuth)
	}

	clickSettingsControl(t, tt, "Default (kimi-k3)", ui.RolePopUpButton)
	if _, ok := tt.AccessByRole(ui.RoleOption, "text-embedding-4"); ok {
		t.Fatal("an embedding model was offered in the chat model selector")
	}
	if _, ok := tt.AccessByRole(ui.RoleOption, "deepseek-v4.1-flash"); !ok {
		t.Fatalf("fetched chat model missing from the selector: %v", tt.AccessAll())
	}
	if err := tt.Click("deepseek-v4.1-flash"); err != nil {
		t.Fatalf("choosing a model: %v", err)
	}
	tt.Frame()
	if saved := loadSettingsFile(t, a.Dir); saved.AI.OpenCodeGoModel != "deepseek-v4.1-flash" {
		t.Fatalf("saved OpenCode Go model = %q, want deepseek-v4.1-flash", saved.AI.OpenCodeGoModel)
	}

	w2, reopened := settingsTester(t, a, settingsAPI)
	w2.prefetchAIModels()
	waitAIModels(t, w2, core.AIProviderOpenCodeGo, func(s aiModelState) bool { return s.loaded })
	reopened.Frame()
	if _, ok := reopened.AccessByRole(ui.RolePopUpButton, "deepseek-v4.1-flash"); !ok {
		t.Fatalf("the reopened selector does not show the saved model: %v", reopened.AccessAll())
	}
}

// TestSettingsAIModelSelectorErrorRetryAndEmpty covers the selector's failure
// states: a provider error shows redacted text with Retry, Retry fetches again,
// and an empty list says so instead of offering an empty popup.
func TestSettingsAIModelSelectorErrorRetryAndEmpty(t *testing.T) {
	previousDebounce := aiModelDebounce
	aiModelDebounce = 0
	t.Cleanup(func() { aiModelDebounce = previousDebounce })

	const key = "test-opencode-go-key-not-real"
	attempts := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		if attempts == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"Incorrect API key provided: `+key+`"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[]}`)
	}))
	t.Cleanup(ts.Close)
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{Provider: string(core.AIProviderOpenCodeGo), OpenCodeGoAPIKey: key}
	a.aiClient = core.NewAIClient(core.WithAIHTTPClient(ts.Client()), core.WithAIEndpoint(core.AIProviderOpenCodeGo, ts.URL))
	w, tt := settingsTester(t, a, settingsAPI)
	w.prefetchAIModels()
	waitAIModels(t, w, core.AIProviderOpenCodeGo, func(s aiModelState) bool { return s.loaded })
	tt.Frame()
	if !tt.HasText("Could not fetch models:") || !tt.HasText("HTTP 401") {
		t.Fatalf("the selector does not show the fetch error: %v", tt.Texts())
	}
	if !tt.HasText("[redacted]") {
		t.Fatalf("the fetch error does not redact the key: %v", tt.Texts())
	}

	clickSettingsControl(t, tt, "Retry · OpenCode Go", ui.RoleButton)
	waitAIModels(t, w, core.AIProviderOpenCodeGo, func(s aiModelState) bool { return s.loaded && s.errText == "" })
	tt.Frame()
	if attempts != 2 {
		t.Fatalf("retry made %d requests in total, want 2", attempts)
	}
	if !tt.HasText("This provider returned no models.") {
		t.Fatalf("an empty model list is not reported: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RolePopUpButton, "Default (kimi-k3)"); ok {
		t.Fatal("an empty model list still drew a selector")
	}
}

// TestSettingsAIModelFetchAfterKeyEdit covers typing a key into an empty
// provider: the debounced edit fetches its model list, and erasing the key
// returns the row to the ask-for-a-key state.
func TestSettingsAIModelFetchAfterKeyEdit(t *testing.T) {
	previousDebounce := aiModelDebounce
	aiModelDebounce = 0
	t.Cleanup(func() { aiModelDebounce = previousDebounce })

	const key = "test-deepseek-key-not-real"
	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`)
	}))
	t.Cleanup(ts.Close)
	a := settingsTestApp(t)
	a.Settings.AI = core.AISettings{Provider: string(core.AIProviderDeepSeek)}
	a.aiClient = core.NewAIClient(core.WithAIHTTPClient(ts.Client()), core.WithAIEndpoint(core.AIProviderDeepSeek, ts.URL))
	w, tt := settingsTester(t, a, settingsAPI)

	info := settingsScrollIntoView(t, tt, "DeepSeek API key", ui.RoleTextField)
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Type(key)
	tt.Frame()
	waitAIModels(t, w, core.AIProviderDeepSeek, func(s aiModelState) bool { return s.loaded && len(s.models) == 2 })
	tt.Frame()
	if gotPath != "/models" || gotAuth != "Bearer "+key {
		t.Fatalf("model fetch = %q auth %q, want /models with the typed key", gotPath, gotAuth)
	}
	if _, ok := tt.AccessByRole(ui.RolePopUpButton, "Default (deepseek-chat)"); !ok {
		t.Fatalf("the fetched DeepSeek selector is missing: %v", tt.AccessAll())
	}
	if err := tt.Click("Default (deepseek-chat)"); err != nil {
		t.Fatalf("opening the DeepSeek model selector: %v", err)
	}
	tt.Frame()
	if err := tt.Click("deepseek-reasoner"); err != nil {
		t.Fatalf("choosing deepseek-reasoner: %v", err)
	}
	tt.Frame()
	if saved := loadSettingsFile(t, a.Dir); saved.AI.DeepSeekModel != "deepseek-reasoner" {
		t.Fatalf("saved DeepSeek model = %q, want deepseek-reasoner", saved.AI.DeepSeekModel)
	}

	info = settingsScrollIntoView(t, tt, "DeepSeek API key", ui.RoleTextField)
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Command("selectAll")
	tt.Type("")
	tt.Frame()
	wantCleared := waitAIModels(t, w, core.AIProviderDeepSeek, func(s aiModelState) bool { return s.loaded == false && s.fetching == false })
	if wantCleared.key != "" {
		t.Fatalf("erasing the key kept catalog state %+v", wantCleared)
	}
	tt.Frame()
	if !tt.HasText("Add an API key to choose a model.") {
		t.Fatalf("erasing the key did not return to the ask-for-key state: %v", tt.Texts())
	}
}
