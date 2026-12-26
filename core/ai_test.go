package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type aiCapturedRequest struct {
	Path    string
	Header  http.Header
	Payload map[string]any
}

func newAITestServer(t *testing.T, status int, response string) (*httptest.Server, *[]aiCapturedRequest) {
	t.Helper()
	var captured []aiCapturedRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		captured = append(captured, aiCapturedRequest{
			Path:    r.URL.Path,
			Header:  r.Header.Clone(),
			Payload: payload,
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(ts.Close)
	return ts, &captured
}

const aiOKResponse = `{
  "id": "chatcmpl-test",
  "model": "answered-model",
  "choices": [{"index": 0, "message": {"role": "assistant", "content": "Hello from the fake server."}, "finish_reason": "stop"}],
  "usage": {"prompt_tokens": 12, "completion_tokens": 5, "total_tokens": 17}
}`

func TestAIClientSendsOpenCodeGoRequest(t *testing.T) {
	ts, captured := newAITestServer(t, http.StatusOK, aiOKResponse)
	const fakeKey = "test-opencode-go-key-not-real"
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderOpenCodeGo, ts.URL))

	temp := 0.2
	resp, err := client.Chat(context.Background(), AISettings{
		Provider:         string(AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: fakeKey,
	}, AIChatRequest{
		Messages:    []AIMessage{{Role: "system", Content: "Be brief."}, {Role: "user", Content: "Say hi"}},
		Temperature: &temp,
		MaxTokens:   64,
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Provider != AIProviderOpenCodeGo || resp.Model != "answered-model" ||
		resp.Content != "Hello from the fake server." || resp.FinishReason != "stop" {
		t.Fatalf("response = %+v", resp)
	}
	if resp.Usage.TotalTokens != 17 || resp.Usage.PromptTokens != 12 || resp.Usage.CompletionTokens != 5 {
		t.Fatalf("usage = %+v", resp.Usage)
	}
	if len(*captured) != 1 {
		t.Fatalf("requests = %d, want 1", len(*captured))
	}
	got := (*captured)[0]
	if got.Path != "/openai/v1/chat/completions" {
		t.Fatalf("path = %q, want the Go OpenAI-compatible chat completions path", got.Path)
	}
	if auth := got.Header.Get("Authorization"); auth != "Bearer "+fakeKey {
		t.Fatalf("Authorization = %q, want the bearer key", auth)
	}
	if session := got.Header.Get("x-opencode-session"); !strings.HasPrefix(session, "ses_") || len(session) < 8 {
		t.Fatalf("x-opencode-session = %q, want a generated ses_ session id", session)
	}
	if got.Payload["model"] != defaultOpenCodeGoModel {
		t.Fatalf("model = %v, want default %q", got.Payload["model"], defaultOpenCodeGoModel)
	}
	if got.Payload["stream"] != false {
		t.Fatalf("stream = %v, want false", got.Payload["stream"])
	}
	if got.Payload["max_tokens"] != float64(64) || got.Payload["temperature"] != 0.2 {
		t.Fatalf("sampling options were not forwarded: %v", got.Payload)
	}
	messages, ok := got.Payload["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("messages = %v, want two turns", got.Payload["messages"])
	}
}

func TestAIClientSendsDeepSeekRequestAndHonorsActiveProvider(t *testing.T) {
	ts, captured := newAITestServer(t, http.StatusOK, aiOKResponse)
	const fakeKey = "test-deepseek-key-not-real"
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderDeepSeek, ts.URL))

	settings := AISettings{
		Provider:       string(AIProviderDeepSeek),
		DeepSeekAPIKey: fakeKey,
	}
	resp, err := client.Chat(context.Background(), settings, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "Hello"}},
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Provider != AIProviderDeepSeek {
		t.Fatalf("provider = %q, want deepseek", resp.Provider)
	}
	got := (*captured)[0]
	if got.Path != "/chat/completions" {
		t.Fatalf("path = %q, want DeepSeek's /chat/completions", got.Path)
	}
	if auth := got.Header.Get("Authorization"); auth != "Bearer "+fakeKey {
		t.Fatalf("Authorization = %q, want the bearer key", auth)
	}
	if session := got.Header.Get("x-opencode-session"); session != "" {
		t.Fatalf("DeepSeek request carried OpenCode session header %q", session)
	}
	if got.Payload["model"] != defaultDeepSeekModel {
		t.Fatalf("model = %v, want default %q", got.Payload["model"], defaultDeepSeekModel)
	}
	if len(*captured) != 1 {
		t.Fatalf("requests = %d, want 1", len(*captured))
	}
}

func TestAIClientExplicitProviderOverridesActiveSetting(t *testing.T) {
	ts, captured := newAITestServer(t, http.StatusOK, aiOKResponse)
	client := NewAIClient(WithAIHTTPClient(ts.Client()),
		WithAIEndpoint(AIProviderDeepSeek, ts.URL),
		WithAIEndpoint(AIProviderOpenCodeGo, ts.URL+"/go-base"),
	)
	settings := AISettings{
		Provider:         string(AIProviderDeepSeek),
		DeepSeekAPIKey:   "test-deepseek-key-not-real",
		OpenCodeGoAPIKey: "test-opencode-go-key-not-real",
	}
	if _, err := client.Chat(context.Background(), settings, AIChatRequest{
		Provider: AIProviderOpenCodeGo,
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	}); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	got := (*captured)[0]
	if got.Path != "/go-base/openai/v1/chat/completions" {
		t.Fatalf("path = %q, want the overridden OpenCode Go base", got.Path)
	}
	if auth := got.Header.Get("Authorization"); auth != "Bearer test-opencode-go-key-not-real" {
		t.Fatalf("Authorization = %q, want the OpenCode key, not DeepSeek's", auth)
	}
}

func TestAIClientReportsMissingKeyWithoutRequesting(t *testing.T) {
	ts, captured := newAITestServer(t, http.StatusOK, aiOKResponse)
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderDeepSeek, ts.URL))

	_, err := client.Chat(context.Background(), AISettings{Provider: string(AIProviderDeepSeek)}, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	})
	if !errors.Is(err, ErrAIMissingAPIKey) {
		t.Fatalf("err = %v, want ErrAIMissingAPIKey", err)
	}
	if len(*captured) != 0 {
		t.Fatalf("a missing key still made %d requests", len(*captured))
	}
	if strings.Contains(err.Error(), "DeepSeek") == false {
		t.Fatalf("error %q should name the provider", err)
	}
}

func TestAIClientRedactsKeyFromProviderError(t *testing.T) {
	const fakeKey = "test-secret-key-value-not-real"
	ts, _ := newAITestServer(t, http.StatusUnauthorized,
		`{"error":{"message":"Incorrect API key provided: `+fakeKey+`","type":"invalid_request_error"}}`)
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderDeepSeek, ts.URL))

	_, err := client.Chat(context.Background(), AISettings{
		Provider:       string(AIProviderDeepSeek),
		DeepSeekAPIKey: fakeKey,
	}, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	})
	if err == nil {
		t.Fatal("expected an error for HTTP 401")
	}
	if strings.Contains(err.Error(), fakeKey) {
		t.Fatalf("error echoed the API key: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "[redacted]") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("error = %q, want HTTP status and redacted message", err.Error())
	}
}

func TestAIClientRejectsUnknownProvider(t *testing.T) {
	client := NewAIClient()
	_, err := client.Chat(context.Background(), AISettings{
		Provider:         string(AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: "test-opencode-go-key-not-real",
	}, AIChatRequest{
		Provider: "mystery",
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	})
	if !errors.Is(err, ErrAIUnknownProvider) {
		t.Fatalf("err = %v, want ErrAIUnknownProvider", err)
	}
}

func TestAISettingsActiveDefaultsAndKeys(t *testing.T) {
	var empty AISettings
	if got := empty.ActiveProvider(); got != AIProviderOpenCodeGo {
		t.Fatalf("empty active provider = %q, want opencode-go fallback", got)
	}
	settings := AISettings{
		Provider:         string(AIProviderDeepSeek),
		OpenCodeGoAPIKey: "  test-opencode-go-key-not-real  ",
		DeepSeekAPIKey:   "test-deepseek-key-not-real",
	}
	if got := settings.ActiveProvider(); got != AIProviderDeepSeek {
		t.Fatalf("active provider = %q, want deepseek", got)
	}
	if !settings.Configured(AIProviderOpenCodeGo) || !settings.Configured(AIProviderDeepSeek) {
		t.Fatal("both configured providers should report configured")
	}
	if got := settings.APIKeyFor(AIProviderOpenCodeGo); got != "test-opencode-go-key-not-real" {
		t.Fatalf("OpenCode key = %q, want trimmed key", got)
	}
}

// TestAITranslationDisplayCompatibility checks the Reading pane's translation
// display preference: an older settings file without the field reads as
// bilingual, the translated-only value is honoured, and an unknown value falls
// back to bilingual instead of hiding the original.
func TestAITranslationDisplayCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want bool
	}{
		{"older file", `{}`, false},
		{"bilingual", `{"translationDisplay":"bilingual"}`, false},
		{"translated only", `{"translationDisplay":"translated"}`, true},
		{"unknown value", `{"translationDisplay":"other"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s AISettings
			if err := json.Unmarshal([]byte(tc.raw), &s); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.raw, err)
			}
			if got := s.TranslationOnly(); got != tc.want {
				t.Fatalf("TranslationOnly() = %v, want %v for %s", got, tc.want, tc.raw)
			}
		})
	}
}

// TestAIClientListModelsUsesProviderEndpointsAndKeepsChatModels covers the
// Settings model selector's source: OpenCode Go serves its catalog under the
// OpenAI-compatible prefix, DeepSeek at /models, and OpenCode Go's embedding
// and decision entries never reach a chat selector.
func TestAIClientListModelsUsesProviderEndpointsAndKeepsChatModels(t *testing.T) {
	const fakeKey = "test-opencode-go-key-not-real"
	var gotPath, gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/openai/v1/models":
			_, _ = io.WriteString(w, `{"object":"list","data":[
				{"id":"deepseek-v4.1-flash","type":"chat"},
				{"id":"text-embedding-4","type":"embedding"},
				{"id":"kimi-k3","type":"chat"},
				{"id":"deepseek-v4.1-flash","type":"chat"},
				{"id":"router-v2","type":"decision"}]}`)
		case "/models":
			_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	client := NewAIClient(WithAIHTTPClient(ts.Client()),
		WithAIEndpoint(AIProviderOpenCodeGo, ts.URL),
		WithAIEndpoint(AIProviderDeepSeek, ts.URL),
	)
	settings := AISettings{
		Provider:         string(AIProviderOpenCodeGo),
		OpenCodeGoAPIKey: fakeKey,
		DeepSeekAPIKey:   fakeKey,
	}

	oc, err := client.ListModels(context.Background(), settings, "")
	if err != nil {
		t.Fatalf("OpenCode Go ListModels: %v", err)
	}
	if gotPath != "/openai/v1/models" || gotAuth != "Bearer "+fakeKey {
		t.Fatalf("OpenCode Go models request = %q auth %q", gotPath, gotAuth)
	}
	if want := []string{"deepseek-v4.1-flash", "kimi-k3"}; strings.Join(oc, ",") != strings.Join(want, ",") {
		t.Fatalf("OpenCode Go models = %v, want %v", oc, want)
	}

	ds, err := client.ListModels(context.Background(), settings, AIProviderDeepSeek)
	if err != nil {
		t.Fatalf("DeepSeek ListModels: %v", err)
	}
	if gotPath != "/models" || gotAuth != "Bearer "+fakeKey {
		t.Fatalf("DeepSeek models request = %q auth %q", gotPath, gotAuth)
	}
	if want := []string{"deepseek-chat", "deepseek-reasoner"}; strings.Join(ds, ",") != strings.Join(want, ",") {
		t.Fatalf("DeepSeek models = %v, want %v", ds, want)
	}
}

// TestAIClientListModelsReportsErrorsWithoutKeyOrWithRedaction keeps the
// selector's failure state safe: no key sends nothing, and a provider error
// that echoes the key never reaches the interface with it.
func TestAIClientListModelsReportsErrorsWithoutKeyOrWithRedaction(t *testing.T) {
	const fakeKey = "test-secret-key-value-not-real"
	requests := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"Incorrect API key provided: `+fakeKey+`"}}`)
	}))
	t.Cleanup(ts.Close)
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderDeepSeek, ts.URL))

	if _, err := client.ListModels(context.Background(), AISettings{Provider: string(AIProviderDeepSeek)}, ""); !errors.Is(err, ErrAIMissingAPIKey) {
		t.Fatalf("err = %v, want ErrAIMissingAPIKey", err)
	}
	if requests != 0 {
		t.Fatalf("a missing key still made %d model requests", requests)
	}
	_, err := client.ListModels(context.Background(), AISettings{DeepSeekAPIKey: fakeKey}, AIProviderDeepSeek)
	if err == nil {
		t.Fatal("expected an error for HTTP 401")
	}
	if strings.Contains(err.Error(), fakeKey) || !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("error = %q, want the key redacted", err.Error())
	}
	if _, err := client.ListModels(context.Background(), AISettings{OpenCodeGoAPIKey: fakeKey}, "mystery"); !errors.Is(err, ErrAIUnknownProvider) {
		t.Fatalf("err = %v, want ErrAIUnknownProvider", err)
	}
}

// TestAIChatUsesSelectedModelThenDefault covers the model choice precedence:
// the request's own model wins, else the provider's selected model from
// settings, else the built-in default.
func TestAIChatUsesSelectedModelThenDefault(t *testing.T) {
	ts, captured := newAITestServer(t, http.StatusOK, aiOKResponse)
	const fakeKey = "test-deepseek-key-not-real"
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderDeepSeek, ts.URL))
	base := AISettings{
		Provider:       string(AIProviderDeepSeek),
		DeepSeekAPIKey: fakeKey,
		DeepSeekModel:  " deepseek-reasoner ",
	}

	if _, err := client.Chat(context.Background(), base, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	}); err != nil {
		t.Fatalf("Chat with selected model: %v", err)
	}
	if got := (*captured)[0].Payload["model"]; got != "deepseek-reasoner" {
		t.Fatalf("model = %v, want the selected deepseek-reasoner", got)
	}
	if _, err := client.Chat(context.Background(), base, AIChatRequest{
		Model:    "deepseek-chat",
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	}); err != nil {
		t.Fatalf("Chat with explicit model: %v", err)
	}
	if got := (*captured)[1].Payload["model"]; got != "deepseek-chat" {
		t.Fatalf("model = %v, want the explicit deepseek-chat", got)
	}
	base.DeepSeekModel = "   "
	if _, err := client.Chat(context.Background(), base, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	}); err != nil {
		t.Fatalf("Chat with blank selected model: %v", err)
	}
	if got := (*captured)[2].Payload["model"]; got != defaultDeepSeekModel {
		t.Fatalf("model = %v, want default %q", got, defaultDeepSeekModel)
	}
}

// TestAITranslationRequestsCarrySelectedModel checks the reading paths, not
// just Chat: a translation request built by core/ai_reading.go names the
// model selected in settings.
func TestAITranslationRequestsCarrySelectedModel(t *testing.T) {
	fake, client := newAIReadingFake(t, func(string) string { return `["译文"]` })
	settings := AISettings{
		Provider:       string(AIProviderDeepSeek),
		DeepSeekAPIKey: fakeReadingAPIKey,
		DeepSeekModel:  "deepseek-reasoner",
	}
	if _, err := TranslateTexts(context.Background(), client, nil, settings, "", []string{"Hello world"}); err != nil {
		t.Fatalf("TranslateTexts: %v", err)
	}
	if len(fake.requests) == 0 || fake.requests[0]["model"] != "deepseek-reasoner" {
		t.Fatalf("translation request model = %v, want deepseek-reasoner", fake.requests)
	}
}

func TestAIClientStream(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("Accept = %q, want text/event-stream", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`data: {"model":"gpt-4o-mini","choices":[{"delta":{"content":"Hello"}}]}`,
			`data: {"model":"gpt-4o-mini","choices":[{"delta":{"content":" world"}}]}`,
			`data: {"model":"gpt-4o-mini","choices":[{"delta":{},"finish_reason":"stop"}]}`,
			`data: [DONE]`,
		}
		for _, ch := range chunks {
			_, _ = w.Write([]byte(ch + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer ts.Close()

	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderOpenAI, ts.URL))
	settings := AISettings{Provider: string(AIProviderOpenAI), OpenAIAPIKey: "sk-test-openai-secret"}
	var gotChunks []string
	resp, err := client.ChatStream(context.Background(), settings, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	}, func(chunk string) {
		gotChunks = append(gotChunks, chunk)
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if resp.Content != "Hello world" || resp.FinishReason != "stop" || resp.Provider != AIProviderOpenAI {
		t.Fatalf("resp = %+v", resp)
	}
	if len(gotChunks) != 2 || gotChunks[0] != "Hello" || gotChunks[1] != " world" {
		t.Fatalf("chunks = %q, want [Hello  world]", gotChunks)
	}
}

func TestAIClientStreamCancelAndRedaction(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte(`data: {"model":"gemini-2.5-flash","choices":[{"delta":{"content":"part1"}}]}` + "\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer ts.Close()

	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderGemini, ts.URL))
	settings := AISettings{Provider: string(AIProviderGemini), GeminiAPIKey: "gemini-secret-key"}
	_, err := client.ChatStream(ctx, settings, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "hi"}},
	}, func(chunk string) {
		if chunk == "part1" {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("expected cancellation error, got nil")
	}
	if strings.Contains(err.Error(), "gemini-secret-key") {
		t.Fatalf("error leaked API key: %v", err)
	}
}

func TestAIProviderPresetsAndCustomBaseURL(t *testing.T) {
	var seenPath, seenAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"custom-model","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer ts.Close()

	client := NewAIClient(WithAIHTTPClient(ts.Client()))

	// OpenAI preset via CustomBaseURL
	oaSettings := AISettings{
		Provider:      string(AIProviderOpenAI),
		OpenAIAPIKey:  "sk-openai-1",
		CustomBaseURL: ts.URL + "/",
	}
	resp, err := client.Chat(context.Background(), oaSettings, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("OpenAI custom base chat: %v", err)
	}
	if seenPath != openAIPath || seenAuth != "Bearer sk-openai-1" || resp.Content != "ok" {
		t.Fatalf("OpenAI got path=%q auth=%q content=%q", seenPath, seenAuth, resp.Content)
	}

	// Gemini preset via CustomBaseURL
	gmSettings := AISettings{
		Provider:      string(AIProviderGemini),
		GeminiAPIKey:  "gm-key-1",
		CustomBaseURL: ts.URL,
	}
	resp, err = client.Chat(context.Background(), gmSettings, AIChatRequest{
		Messages: []AIMessage{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("Gemini custom base chat: %v", err)
	}
	if seenPath != geminiPath || seenAuth != "Bearer gm-key-1" || resp.Content != "ok" {
		t.Fatalf("Gemini got path=%q auth=%q content=%q", seenPath, seenAuth, resp.Content)
	}
}
