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
