package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// aiReadingFake is a local OpenAI-compatible stub that records each request
// and answers with whatever the test queues, so translation and summary tests
// exercise the real client, prompt and cache without a provider or a real key.
type aiReadingFake struct {
	mu       sync.Mutex
	requests []map[string]any
	answer   func(user string) string
}

func newAIReadingFake(t *testing.T, answer func(user string) string) (*aiReadingFake, *AIClient) {
	t.Helper()
	fake := &aiReadingFake{answer: answer}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		user := ""
		if messages, ok := payload["messages"].([]any); ok {
			for _, m := range messages {
				msg, _ := m.(map[string]any)
				if role, _ := msg["role"].(string); role == "user" {
					user, _ = msg["content"].(string)
				}
			}
		}
		fake.mu.Lock()
		fake.requests = append(fake.requests, payload)
		answerText := fake.answer(user)
		fake.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"model": "fake-model",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": answerText},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(ts.Close)
	client := NewAIClient(WithAIHTTPClient(ts.Client()), WithAIEndpoint(AIProviderDeepSeek, ts.URL))
	return fake, client
}

func (f *aiReadingFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

const fakeReadingAPIKey = "test-fake-reading-key-not-real"

// TestTranslateTextsCachesAndReusesParagraphs covers the translation path: a
// batch is sent as a JSON array, the array answer maps back in order,
// repeated paragraphs and cached ones cost no request, and changing the custom
// prompt leaves the new prompt's translation under its own cache key.
func TestTranslateTextsCachesAndReusesParagraphs(t *testing.T) {
	ctx := context.Background()
	store, err := OpenStore(ctx, filepath.Join(t.TempDir(), "ai.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	fake, client := newAIReadingFake(t, func(user string) string {
		var texts []string
		_ = json.Unmarshal([]byte(user), &texts)
		out := make([]string, len(texts))
		for i, s := range texts {
			out[i] = "译：" + s
		}
		raw, _ := json.Marshal(out)
		return "```json\n" + string(raw) + "\n```"
	})
	settings := AISettings{Provider: string(AIProviderDeepSeek), DeepSeekAPIKey: fakeReadingAPIKey}

	texts := []string{"First paragraph.", "Second paragraph.", "First paragraph.", ""}
	got, err := TranslateTexts(ctx, client, store, settings, "", texts)
	if err != nil {
		t.Fatalf("TranslateTexts: %v", err)
	}
	want := []string{"译：First paragraph.", "译：Second paragraph.", "译：First paragraph.", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("translation[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if fake.count() != 1 {
		t.Fatalf("requests = %d, want 1 (duplicates collapse into one batch)", fake.count())
	}
	// The system prompt carries the built-in technology translator and the
	// output rule; the user message is the JSON array of distinct texts.
	fake.mu.Lock()
	first := fake.requests[0]
	fake.mu.Unlock()
	messages, _ := first["messages"].([]any)
	sys, _ := messages[0].(map[string]any)["content"].(string)
	if !strings.Contains(sys, "科技文章译者") || !strings.Contains(sys, "JSON 字符串数组") {
		t.Fatalf("system prompt missing built-in translator or output rule: %q", sys)
	}
	user := messages[1].(map[string]any)["content"].(string)
	if !strings.Contains(user, `"First paragraph."`) || !strings.Contains(user, `"Second paragraph."`) {
		t.Fatalf("user message is not the JSON array of texts: %q", user)
	}

	// A second call with one cached paragraph and one new one sends only the new
	// one.
	got, err = TranslateTexts(ctx, client, store, settings, "", []string{"Second paragraph.", "Third paragraph."})
	if err != nil {
		t.Fatalf("second TranslateTexts: %v", err)
	}
	if got[0] != "译：Second paragraph." || got[1] != "译：Third paragraph." {
		t.Fatalf("second translations = %v", got)
	}
	if fake.count() != 2 {
		t.Fatalf("requests = %d, want 2 (cached paragraph skipped)", fake.count())
	}
	fake.mu.Lock()
	secondUser := fake.requests[1]["messages"].([]any)[1].(map[string]any)["content"].(string)
	fake.mu.Unlock()
	if strings.Contains(secondUser, "Second paragraph.") || !strings.Contains(secondUser, "Third paragraph.") {
		t.Fatalf("second request should carry only the missing paragraph: %q", secondUser)
	}

	// A different custom prompt is a different instruction and must not reuse
	// the built-in prompt's cache.
	got, err = TranslateTexts(ctx, client, store, settings, "把我翻译得更口语一些。", []string{"Third paragraph."})
	if err != nil {
		t.Fatalf("custom prompt TranslateTexts: %v", err)
	}
	if got[0] != "译：Third paragraph." || fake.count() != 3 {
		t.Fatalf("custom prompt reused the old cache: %v, requests %d", got, fake.count())
	}
	fake.mu.Lock()
	customSys := fake.requests[2]["messages"].([]any)[0].(map[string]any)["content"].(string)
	fake.mu.Unlock()
	if !strings.Contains(customSys, "把我翻译得更口语一些。") {
		t.Fatalf("custom prompt not used: %q", customSys)
	}
}

// TestTranslateTextsRetriesMalformedArrayOnce covers a provider that wraps the
// array in prose or returns the wrong count: the batch is asked once more with
// a reminder, and a usable second answer succeeds.
func TestTranslateTextsRetriesMalformedArrayOnce(t *testing.T) {
	ctx := context.Background()
	fake, client := newAIReadingFake(t, func(user string) string {
		if strings.Contains(user, "上一次的回答无法解析") {
			return `["第一次尝试失败后的正确译文"]`
		}
		return `Here you go: ["译文"` // broken JSON
	})
	settings := AISettings{Provider: string(AIProviderDeepSeek), DeepSeekAPIKey: fakeReadingAPIKey}
	got, err := TranslateTexts(ctx, client, nil, settings, "", []string{"One paragraph."})
	if err != nil {
		t.Fatalf("TranslateTexts: %v", err)
	}
	if len(got) != 1 || got[0] != "第一次尝试失败后的正确译文" {
		t.Fatalf("translations = %v", got)
	}
	if fake.count() != 2 {
		t.Fatalf("requests = %d, want 2 (one retry)", fake.count())
	}

	// Two unusable answers report ErrAITranslationFormat instead of guessing.
	_, bad := newAIReadingFake(t, func(string) string { return `not json at all` })
	_, err = TranslateTexts(ctx, bad, nil, settings, "", []string{"One paragraph."})
	if !strings.Contains(err.Error(), "translation array") {
		t.Fatalf("err = %v, want the format error", err)
	}
}

// TestSummarizeArticleCachesAndRegenerates covers the summary cache: the first
// open asks the provider once, the next call returns the cached summary with
// no request, Regenerate asks again and replaces it, a changed body gets a new
// summary, and a provider with no key errors without sending anything.
func TestSummarizeArticleCachesAndRegenerates(t *testing.T) {
	ctx := context.Background()
	store, err := OpenStore(ctx, filepath.Join(t.TempDir(), "ai.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	calls := 0
	fake, client := newAIReadingFake(t, func(user string) string {
		calls++
		if calls == 1 {
			return "第一版摘要。"
		}
		return "重新生成的摘要。"
	})
	settings := AISettings{Provider: string(AIProviderDeepSeek), DeepSeekAPIKey: fakeReadingAPIKey}

	rec, cached, err := SummarizeArticle(ctx, client, store, settings, "rss", "art-1", "A Title", "Body paragraph one.\n\nBody paragraph two.", false)
	if err != nil || cached || rec.Summary != "第一版摘要。" {
		t.Fatalf("first summary = %+v cached=%v err=%v", rec, cached, err)
	}
	if fake.count() != 1 {
		t.Fatalf("requests = %d, want 1", fake.count())
	}
	stored, _ := store.GetAISummary(ctx, "rss", "art-1")
	if stored == nil || stored.Summary != "第一版摘要。" || stored.Provider != string(AIProviderDeepSeek) || stored.Model != "fake-model" || stored.CreatedAt <= 0 {
		t.Fatalf("stored summary = %+v", stored)
	}

	rec, cached, err = SummarizeArticle(ctx, client, store, settings, "rss", "art-1", "A Title", "Body paragraph one.\n\nBody paragraph two.", false)
	if err != nil || !cached || rec.Summary != "第一版摘要。" || fake.count() != 1 {
		t.Fatalf("second call hit the provider: cached=%v summary=%q requests=%d err=%v", cached, rec.Summary, fake.count(), err)
	}

	rec, cached, err = SummarizeArticle(ctx, client, store, settings, "rss", "art-1", "A Title", "Body paragraph one.\n\nBody paragraph two.", true)
	if err != nil || cached || rec.Summary != "重新生成的摘要。" || fake.count() != 2 {
		t.Fatalf("regenerate = %+v cached=%v requests=%d err=%v", rec, cached, fake.count(), err)
	}
	stored, _ = store.GetAISummary(ctx, "rss", "art-1")
	if stored == nil || stored.Summary != "重新生成的摘要。" {
		t.Fatalf("regenerated summary not stored: %+v", stored)
	}

	// A changed body invalidates the cached summary even without force.
	rec, cached, err = SummarizeArticle(ctx, client, store, settings, "rss", "art-1", "A Title", "A revised body.", false)
	if err != nil || cached || fake.count() != 3 {
		t.Fatalf("changed body = %+v cached=%v requests=%d err=%v", rec, cached, fake.count(), err)
	}

	// Missing key: no request leaves the machine, and the error names the
	// provider instead of any key value.
	missing := AISettings{Provider: string(AIProviderDeepSeek)}
	if _, _, err := SummarizeArticle(ctx, client, store, missing, "rss", "art-2", "T", "B", false); err == nil {
		t.Fatal("missing key did not fail")
	} else if strings.Contains(err.Error(), fakeReadingAPIKey) {
		t.Fatalf("error leaked a key: %v", err)
	}
	if fake.count() != 3 {
		t.Fatalf("requests = %d, want 3 (missing key sends nothing)", fake.count())
	}
}

// TestParseTranslatedArrayRejectsWrongCountAndEmpty pins the answer check: a
// wrong length or a blank translation is refused so a shifted paragraph never
// lands under the wrong original.
func TestParseTranslatedArrayRejectsWrongCountAndEmpty(t *testing.T) {
	if got, err := parseTranslatedArray("Sure! [\"一\", \"二\"] Hope that helps.", 2); err != nil || got[1] != "二" {
		t.Fatalf("prose-wrapped array = %v, %v", got, err)
	}
	if _, err := parseTranslatedArray(`["一"]`, 2); err == nil {
		t.Fatal("wrong count accepted")
	}
	if _, err := parseTranslatedArray(`["一", " "]`, 2); err == nil {
		t.Fatal("empty translation accepted")
	}
}
