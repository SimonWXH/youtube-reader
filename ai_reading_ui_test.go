package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

const fakeRootReadingKey = "test-fake-reading-key-not-real"

// rootAIStub is a local OpenAI-compatible endpoint for the window tests. It
// answers summary requests with a fixed Chinese summary and translation
// requests with a fixed Chinese translation for each input string, so the
// tests exercise the real client, prompts and caches without a provider.
type rootAIStub struct {
	mu          sync.Mutex
	summaryN    int
	translateN  int
	translated  []string
	systems     []string
	summaryText string
	// translateFn, when set, overrides rootTranslationFor for translation
	// requests, letting a test answer in the requested target language.
	translateFn func(system, text string) string
}

func newRootAIStub(t *testing.T) (*rootAIStub, *core.AIClient) {
	t.Helper()
	stub := &rootAIStub{summaryText: "这是测试摘要：核心观点与关键事实。"}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		var system, user string
		if messages, ok := payload["messages"].([]any); ok {
			for _, m := range messages {
				msg, _ := m.(map[string]any)
				role, _ := msg["role"].(string)
				content, _ := msg["content"].(string)
				if role == "system" {
					system = content
				}
				if role == "user" {
					user = content
				}
			}
		}
		var answer string
		if strings.Contains(system, "输出格式") {
			var texts []string
			_ = json.Unmarshal([]byte(user), &texts)
			stub.mu.Lock()
			translateFn := stub.translateFn
			stub.translateN++
			stub.translated = append(stub.translated, texts...)
			stub.systems = append(stub.systems, system)
			stub.mu.Unlock()
			out := make([]string, len(texts))
			for i, text := range texts {
				if translateFn != nil {
					out[i] = translateFn(system, text)
				} else {
					out[i] = rootTranslationFor(text)
				}
			}
			raw, _ := json.Marshal(out)
			answer = string(raw)
		} else {
			answer = stub.summaryText
			stub.mu.Lock()
			stub.summaryN++
			stub.mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "fake-model",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": answer},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
	}))
	t.Cleanup(ts.Close)
	client := core.NewAIClient(core.WithAIHTTPClient(ts.Client()), core.WithAIEndpoint(core.AIProviderDeepSeek, ts.URL))
	return stub, client
}

func rootTranslationFor(text string) string {
	switch text {
	case "Polish Your Product":
		return "打磨你的产品"
	case "Most apps do not fail because they are broken.":
		return "大多数应用并不是因为坏了才失败。"
	case "They fail because nobody looks carefully.":
		return "而是因为没人认真看过。"
	case "Designing Calm Interfaces":
		return "设计沉静的界面"
	case "How Small Engines Read":
		return "小型引擎如何阅读"
	}
	if strings.HasPrefix(text, "The reading assistant only summarizes") {
		return "阅读助手只会总结足够长的文章。"
	}
	return "中文译文：" + text
}

func (s *rootAIStub) counts() (summary, translate int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.summaryN, s.translateN
}

func (s *rootAIStub) requestSystems() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.systems...)
}

func withInlineRootAI(t *testing.T) {
	t.Helper()
	oldStart, oldDeliver := aiStart, aiDeliver
	aiStart = func(job func()) { job() }
	aiDeliver = func(fn func()) { fn() }
	t.Cleanup(func() { aiStart, aiDeliver = oldStart, oldDeliver })
}

func withInlineReadLaterFetches(t *testing.T) {
	t.Helper()
	oldStart, oldDeliver := readLaterFetchStart, readLaterFetchDeliver
	readLaterFetchStart = func(job func()) { job() }
	readLaterFetchDeliver = func(fn func()) { fn() }
	t.Cleanup(func() { readLaterFetchStart, readLaterFetchDeliver = oldStart, oldDeliver })
}

func boolPtr(b bool) *bool { return &b }

func aiRootTestApp(t *testing.T) (*App, *Window, *rootAIStub) {
	t.Helper()
	stubNetImages(t)
	a := newTestApp(t, t.TempDir())
	t.Cleanup(a.Close)
	stub, client := newRootAIStub(t)
	a.aiClient = client
	a.Settings.AI = core.AISettings{
		Provider:            string(core.AIProviderDeepSeek),
		DeepSeekAPIKey:      fakeRootReadingKey,
		AutoTranslateTitles: boolPtr(true),
		AutoTranslateBody:   boolPtr(true),
	}
	w := &Window{app: a, selectedIndex: new(int)}
	withInlineRootAI(t)
	withInlineReadLaterFetches(t)
	return a, w, stub
}

// longSummaryBody returns prose well past the automatic summary floor (800
// tokens under core.ShouldAutoSummarize): Chinese characters count one token
// each, so this paragraph opens the summary card under the default threshold.
func longSummaryBody() string {
	return strings.Repeat("本地优先的阅读器让订阅列表和已读状态留在设备上，断网时界面也不会变成空白。", 24)
}

// longSummaryEnglishBody is the English counterpart for tests that also check
// paragraph translation: an all-Chinese filler would make the joined article
// read as Simplified Chinese and skip translation altogether.
func longSummaryEnglishBody() string {
	return strings.Repeat("The reading assistant only summarizes articles long enough to need it, and this filler sentence carries the test body past the automatic threshold. ", 60)
}

// seedRSSArticle saves one feed and article, reloads the RSS library, and
// returns the article as stored so a test can open it or address its summary.
func seedRSSArticle(t *testing.T, a *App, art core.RSSArticle) core.RSSArticle {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feedID := art.FeedID
	if feedID == "" {
		feedID = "feed-ai-test"
	}
	if existing, err := a.Store.GetRSSFeed(ctx, feedID); err != nil || existing == nil {
		feed := core.RSSFeed{ID: feedID, FeedURL: "https://feeds.example.com/ai.xml", Title: "AI Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
		if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
			t.Fatal(err)
		}
	}
	art.FeedID = feedID
	if art.UpdatedAt == 0 {
		art.UpdatedAt = now
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	stored, err := a.Store.GetRSSArticle(ctx, art.ID)
	if err != nil || stored == nil {
		t.Fatalf("seeded article %s not found: %v", art.ID, err)
	}
	return *stored
}

func readLaterTestExtraction(item core.ReadLaterItem) core.ReadLaterExtraction {
	return core.ReadLaterExtraction{
		ItemID:        item.ID,
		URL:           item.URL,
		Title:         "Polish Your Product",
		SanitizedHTML: "<p>Most apps do not fail because they are broken.</p><p>They fail because nobody looks carefully.</p>",
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "Most apps do not fail because they are broken."},
			{Type: core.BlockParagraph, Text: "They fail because nobody looks carefully."},
			{Type: core.BlockCode, Language: "go", Text: "fmt.Println(\"hi\")"},
		},
		Dek:           "A five-step workflow for polishing an app.",
		Author:        "Ada Lovelace",
		DatePublished: "2026-12-04T00:00:00Z",
		WordCount:     1200,
	}
}

// Test intent (YOR-86, 稍后读阅读界面 + AI 总结/翻译): opening a saved page
// fetches its body once, shows the metadata, the AI summary card, and each
// paragraph with its translation; the reading header switches between
// bilingual, translation-only and original-only; reopening costs no new
// summary request.
func TestReadLaterReaderShowsSummaryAndTranslationModes(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	ctx := context.Background()
	item, ok := core.NewReadLaterItem("https://example.com/calm", "Polish Your Product", core.ReadLaterSourceRaindrop, "", time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC).UnixMilli())
	if !ok {
		t.Fatal("NewReadLaterItem rejected the test URL")
	}
	if err := a.Store.SaveReadLaterItem(ctx, item); err != nil {
		t.Fatalf("save item: %v", err)
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatalf("reload read later: %v", err)
	}
	fetches := 0
	ex := readLaterTestExtraction(item)
	w.readLaterFetch = func(context.Context, string) (core.ReadLaterExtraction, error) {
		fetches++
		return ex, nil
	}
	w.selectWorkspace(WorkspaceReadLater)
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	w.selectReadLaterItem(nil, item.ID)
	tt.Frame()
	tt.Frame()

	if fetches != 1 {
		t.Fatalf("body fetched %d times, want once", fetches)
	}
	if err := tt.Click("Summary"); err != nil {
		t.Fatalf("expanding AI summary pill: %v", err)
	}
	tt.Frame()
	tt.Frame()
	for _, want := range []string{
		"example.com",
		"Polish Your Product",
		"打磨你的产品",
		"6 min read",
		"36 em comfortable reading column · hidden system scrollbar",
		"raindrop",
		"AI Summary",
		stub.summaryText,
		"Most apps do not fail because they are broken.",
		"而是因为没人认真看过。",
		"Read the original · example.com",
	} {
		if !tt.HasText(want) {
			t.Fatalf("read later reader is missing %q; texts = %v", want, tt.Texts())
		}
	}
	if tt.HasText("中文译文：fmt.Println") {
		t.Fatal("the code block was sent for translation")
	}

	summary, translate := stub.counts()
	if summary != 1 {
		t.Fatalf("summary requests = %d, want 1", summary)
	}
	if translate == 0 {
		t.Fatal("no translation request was made")
	}
	rec, err := a.Store.GetAISummary(ctx, aiSourceReadLater, item.ID)
	if err != nil || rec == nil || rec.Summary != stub.summaryText {
		t.Fatalf("cached summary = %+v, %v, want %q", rec, err, stub.summaryText)
	}

	// Reopen and switch views: no new summary request. Verify the Read Later
	// header uses the quiet pill matching RSS with the single translation
	// toggle in position 2 (right after Star), and verify toggling off shows
	// original only while Settings' translated-only preference replaces original
	// text when the toggle is back on.
	tt.Frame()
	if s, _ := stub.counts(); s != 1 {
		t.Fatalf("summary requests after more frames = %d, want the cached 1", s)
	}
	originalBox, ok := tt.Find("Most apps do not fail because they are broken.")
	translatedBox, okTranslated := tt.Find("大多数应用并不是因为坏了才失败。")
	if !ok || !okTranslated {
		t.Fatalf("missing paragraph boxes: original=%v translated=%v", ok, okTranslated)
	}
	if translatedBox.X < originalBox.X+12 {
		t.Fatalf("translation text starts at x=%v, original at x=%v; want the accent bar separated by 12 pt",
			translatedBox.X, originalBox.X)
	}
	actions := rssHeaderActionNames(t, tt)
	wantActions := []string{"Star", "Delete", "Open in Browser"}
	if len(actions) != len(wantActions) {
		t.Fatalf("Read Later header actions = %q, want %q", actions, wantActions)
	}
	for i := range wantActions {
		if actions[i] != wantActions[i] {
			t.Fatalf("Read Later header actions = %q, want %q", actions, wantActions)
		}
	}
	if box, ok := tt.Find("Translate"); !ok || box.H != 24 {
		t.Fatalf("Read Later translate pill = %v ok=%v, want 24 pt tall", box, ok)
	}
	if err := tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate toggle off: %v", err)
	}
	tt.Frame()
	if tt.HasText("大多数应用并不是因为坏了才失败。") || tt.HasText("而是因为没人认真看过。") {
		t.Fatalf("original-only mode still shows translations: %v", tt.Texts())
	}
	if !tt.HasText("Most apps do not fail because they are broken.") {
		t.Fatal("original-only mode dropped the original paragraph")
	}
	a.Settings.AI.TranslationDisplay = core.TranslationDisplayTranslatedOnly
	if err := tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate toggle on: %v", err)
	}
	tt.Frame()
	if tt.HasText("Most apps do not fail because they are broken.") {
		t.Fatalf("translated-only mode still shows the original paragraph: %v", tt.Texts())
	}
	if !tt.HasText("大多数应用并不是因为坏了才失败。") {
		t.Fatal("translated-only mode does not show the translation")
	}
	a.Settings.AI.TranslationDisplay = core.TranslationDisplayBilingual
	tt.Frame()
	if !tt.HasText("Most apps do not fail because they are broken.") || !tt.HasText("大多数应用并不是因为坏了才失败。") {
		t.Fatal("bilingual mode does not show both the original and its translation")
	}
}

// Test intent (YOR-86, AI 翻译限流): with many unread articles, only the
// newest 25 titles are translated automatically; older titles stay untranslated.
func TestRSSListTranslatesOnlyNewestUnreadTitles(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-ai-limit", FeedURL: "https://feeds.example.com/ai.xml", Title: "AI Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	articles := make([]core.RSSArticle, 0, 30)
	for i := 0; i < 30; i++ {
		articles = append(articles, core.RSSArticle{
			ID:          core.ArticleID(feed.ID, fmt.Sprintf("title-%02d", i)),
			FeedID:      feed.ID,
			Title:       fmt.Sprintf("Article title %02d", i),
			Link:        fmt.Sprintf("https://feeds.example.com/article-%02d", i),
			PublishedAt: time.UnixMilli(now - int64(i)*int64(time.Hour/time.Millisecond)).UTC().Format(time.RFC3339),
			Snippet:     "Snippet text.",
			UpdatedAt:   now,
		})
	}
	if err := a.Store.SaveRSSArticles(ctx, articles); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	w.selectWorkspace(WorkspaceRSS)
	for _, art := range a.VisibleRSSArticles() {
		t.Logf("visible: %s %s %s read=%v", art.ID, art.PublishedAt, art.Title, art.Read)
	}
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	promptHash := core.TranslationPromptHash(w.aiSettings().TranslationPrompt)
	allTitles := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		allTitles = append(allTitles, fmt.Sprintf("Article title %02d", i))
	}
	cached, missing, err := a.Store.GetAITranslations(ctx, promptHash, allTitles)
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != aiAutoTitleLimit || len(missing) != 30-aiAutoTitleLimit {
		t.Fatalf("cached titles = %d, missing = %d; want %d cached and %d not requested", len(cached), len(missing), aiAutoTitleLimit, 30-aiAutoTitleLimit)
	}
	if cached[0] != rootTranslationFor(allTitles[0]) {
		t.Fatalf("first cached title translation = %q, want %q", cached[0], rootTranslationFor(allTitles[0]))
	}
	for _, idx := range missing {
		if idx < aiAutoTitleLimit {
			t.Fatalf("title %d was not translated although it is among the newest %d", idx, aiAutoTitleLimit)
		}
	}
	if _, translate := stub.counts(); translate == 0 {
		t.Fatal("no title translation request was made")
	}
	// The subtitle line for a translated title is on screen in the list.
	if !tt.HasText(rootTranslationFor("Article title 00")) {
		t.Fatalf("the newest article's translated title is not shown: %v", tt.Texts())
	}

	// Turning the switch off asks for nothing at all, even under a different
	// prompt whose translations are not cached yet.
	a.Settings.AI.AutoTranslateTitles = boolPtr(false)
	a.Settings.AI.TranslationPrompt = "Another translation prompt."
	a.SelectRSSArticle("")
	_, before := stub.counts()
	tt.Frame()
	if _, after := stub.counts(); after != before {
		t.Fatalf("translation requests went from %d to %d while auto-translate-titles is off", before, after)
	}
}

// Test intent (YOR-86, AI 总结 + 翻译): opening an RSS article shows the same
// summary card and bilingual paragraphs, stores the summary under the rss
// source, and the header title is translated too.
func TestRSSReaderShowsSummaryAndTranslatedBody(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-ai-reader", FeedURL: "https://feeds.example.com/reader.xml", Title: "Reader Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	art := core.RSSArticle{
		ID:          "art-ai-reader",
		FeedID:      feed.ID,
		Title:       "Polish Your Product",
		Link:        "https://feeds.example.com/reader",
		Author:      "Ada Lovelace",
		PublishedAt: "2026-11-30T09:00:00Z",
		ContentHTML: "<p>Most apps do not fail because they are broken.</p><p>They fail because nobody looks carefully.</p><p>" + longSummaryEnglishBody() + "</p>",
		Snippet:     "Most apps do not fail because they are broken.",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "Most apps do not fail because they are broken."},
			{Type: core.BlockParagraph, Text: "They fail because nobody looks carefully."},
			{Type: core.BlockParagraph, Text: longSummaryEnglishBody()},
		},
		UpdatedAt: now,
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	w.onRefetchRSSArticle = func(context.Context, string) (core.RSSArticle, error) { return art, nil }
	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	for _, want := range []string{
		"Summary",
		stub.summaryText,
		"Most apps do not fail because they are broken.",
		"大多数应用并不是因为坏了才失败。",
		"而是因为没人认真看过。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("RSS reader is missing %q; texts = %v", want, tt.Texts())
		}
	}
	rec, err := a.Store.GetAISummary(ctx, aiSourceRSS, art.ID)
	if err != nil || rec == nil || rec.Summary != stub.summaryText {
		t.Fatalf("cached RSS summary = %+v, %v", rec, err)
	}
	// The RSS top bar keeps the prototype's four icon actions even when AI is
	// configured; Summary and Translate live in the meta row's pills.
	wantActions := []string{"Mark as Read (M)", "Star article (S)", "Send to Read Later", "Open in Browser"}
	gotActions := rssHeaderActionNames(t, tt)
	if len(gotActions) != len(wantActions) {
		t.Fatalf("RSS header actions = %q, want %q", gotActions, wantActions)
	}
	for i := range wantActions {
		if gotActions[i] != wantActions[i] {
			t.Fatalf("RSS header actions = %q, want %q", gotActions, wantActions)
		}
	}
	if err := tt.Click("Translate"); err != nil {
		t.Fatalf("click RSS Translate pill off: %v", err)
	}
	tt.Frame()
	if tt.HasText("大多数应用并不是因为坏了才失败。") {
		t.Fatalf("RSS original-only mode still shows translation: %v", tt.Texts())
	}
}

// Test intent (YOR-86, Raindrop 拖放导入): dropping a CSV file on the window
// imports it into Read Later, switches to that workspace, and shows the new
// pages in the list with a result toast.
func TestDropRaindropCSVOnWindowImportsIntoReadLater(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	csv := "id,title,url,folder,tags,created,favorite\n" +
		"1,Designing Calm Software,https://example.com/calm,,,2026-12-01T08:00:00Z,true\n" +
		"2,No Link Here,,,,2026-12-02T09:00:00Z,\n"
	path := filepath.Join(t.TempDir(), "Articles.csv")
	if err := os.WriteFile(path, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	if !tt.DropFiles(640, 300, path) {
		t.Fatal("the window did not accept the dropped file")
	}
	tt.Frame()

	if got := w.activeWorkspaceName(); got != WorkspaceReadLater {
		t.Fatalf("workspace after drop = %q, want Read Later", got)
	}
	if len(a.ReadLaterItems) != 1 || a.ReadLaterItems[0].Title != "Designing Calm Software" {
		t.Fatalf("read later items = %+v, want the imported page", a.ReadLaterItems)
	}
	if !tt.HasText("Designing Calm Software") {
		t.Fatalf("the imported page is not in the list: %v", tt.Texts())
	}
	if !tt.HasText("Imported 1 into Read Later") {
		t.Fatalf("the import result toast is missing: %v", tt.Texts())
	}
}

// Test intent (YOR-86, AI 翻译设置): the API pane shows the translation
// prompt and the two auto-translation switches; editing the prompt and turning
// a switch off save to settings, and Reset restores the built-in prompt.
func TestSettingsTranslationPromptAndSwitches(t *testing.T) {
	a := settingsTestApp(t)
	_, tt := settingsTester(t, a, settingsAPI)

	// The translation controls sit below the API keys; scroll the pane until
	// the named control is fully inside the settings window before clicking.
	visible := func(name string, role ui.Role) ui.AccessInfo {
		t.Helper()
		var last ui.AccessInfo
		var lastOK bool
		for range 60 {
			if role != 0 {
				last, lastOK = tt.AccessByRole(role, name)
			} else {
				last, lastOK = tt.Access(name)
			}
			if lastOK &&
				last.Bounds.Y >= 0 && last.Bounds.Y+last.Bounds.H <= settingsWindowHeight &&
				last.Bounds.X >= 0 && last.Bounds.X+last.Bounds.W <= settingsWindowWidth {
				return last
			}
			tt.Wheel(settingsWindowWidth/2, settingsWindowHeight/2, 0, 100)
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
		t.Fatalf("control %q never scrolled into the settings window: ok=%v bounds=%+v", name, lastOK, last.Bounds)
		return ui.AccessInfo{}
	}
	click := func(name string, role ui.Role) {
		t.Helper()
		info := visible(name, role)
		tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		tt.Frame()
	}

	field := visible("Translation prompt", ui.RoleTextField)
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Command("selectAll")
	tt.Type("Translate calmly into Chinese.")
	tt.Frame()
	if saved := loadSettingsFile(t, a.Dir); saved.AI.TranslationPrompt != "Translate calmly into Chinese." {
		t.Fatalf("saved prompt = %q, want the edited prompt", saved.AI.TranslationPrompt)
	}

	click("Auto-translate titles", ui.RoleSwitch)
	if saved := loadSettingsFile(t, a.Dir); saved.AI.AutoTranslateTitles == nil || *saved.AI.AutoTranslateTitles {
		t.Fatalf("auto-translate titles = %v, want saved false", saved.AI.AutoTranslateTitles)
	}

	click("Translate on open", ui.RoleSwitch)
	if saved := loadSettingsFile(t, a.Dir); saved.AI.AutoTranslateBody == nil || *saved.AI.AutoTranslateBody {
		t.Fatalf("auto-translate body = %v, want saved false", saved.AI.AutoTranslateBody)
	}

	click("Reset to Default", ui.RoleButton)
	if saved := loadSettingsFile(t, a.Dir); saved.AI.TranslationPrompt != "" {
		t.Fatalf("prompt after Reset = %q, want empty (built-in default)", saved.AI.TranslationPrompt)
	}
}

// Test intent (YOR-86, Read Later add link): the rail's quick add on Read
// Later opens the Add Link dialog, saving a valid URL adds and selects the
// page, and a bad URL shows an error inside the dialog.
func TestReadLaterAddLinkDialogAddsSelectedPage(t *testing.T) {
	a, w := setupWorkspaceTestApp(t)
	w.selectWorkspace(WorkspaceReadLater)
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()

	w.openAddLinkDialog()
	tt.Frame()
	if !tt.HasText("Save to Read Later") {
		t.Fatalf("the add link dialog did not open: %v", tt.Texts())
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "Article URL")
	if !ok {
		t.Fatalf("the link field is missing: %v", tt.AccessAll())
	}
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Type("ftp://not-web")
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("click Add: %v", err)
	}
	tt.Frame()
	if len(a.ReadLaterItems) != 0 {
		t.Fatalf("an invalid link was added: %+v", a.ReadLaterItems)
	}
	if !tt.HasText("Save to Read Later") || !tt.HasText("http") {
		t.Fatalf("the invalid link did not keep the dialog with an http error: %v", tt.Texts())
	}

	field, ok = tt.AccessByRole(ui.RoleTextField, "Article URL")
	if !ok {
		t.Fatalf("the link field is missing after the error: %v", tt.AccessAll())
	}
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Command("selectAll")
	tt.Type("https://example.com/new-page")
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("click Add after fixing URL: %v", err)
	}
	tt.Frame()
	if len(a.ReadLaterItems) != 1 || a.ReadLaterItems[0].URL != "https://example.com/new-page" {
		t.Fatalf("read later items = %+v, want the added link", a.ReadLaterItems)
	}
	if a.ReadLaterItems[0].Source != core.ReadLaterSourceManual {
		t.Fatalf("added item source = %q, want manual", a.ReadLaterItems[0].Source)
	}
	if got := a.SelectedReadLaterID; got != a.ReadLaterItems[0].ID {
		t.Fatalf("selected read later item = %q, want the added %q", got, a.ReadLaterItems[0].ID)
	}
	if tt.HasText("Save to Read Later") {
		t.Fatal("the add link dialog stayed open after a successful add")
	}
}

// TestRSSReaderSkipsTranslatingSimplifiedChineseArticleAndTitle covers Other-2
// in the window: a Simplified Chinese article and title make no translation
// request while the summary card still loads as normal.
func TestRSSReaderSkipsTranslatingSimplifiedChineseArticleAndTitle(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-zh-reader", FeedURL: "https://feeds.example.com/zh.xml", Title: "中文频道", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	art := core.RSSArticle{
		ID:          "art-zh-reader",
		FeedID:      feed.ID,
		Title:       "如何理解新的阅读体验",
		Link:        "https://feeds.example.com/zh",
		Author:      "作者",
		PublishedAt: "2026-11-30T09:00:00Z",
		ContentHTML: "<p>这是一个关于软件开发和阅读的文章，我们会讨论网络应用和视频频道的设计问题。</p><p>本地优先的阅读器让订阅列表和已读状态留在设备上。</p><p>" + longSummaryBody() + "</p>",
		Snippet:     "这是一个关于软件开发和阅读的文章。",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "这是一个关于软件开发和阅读的文章，我们会讨论网络应用和视频频道的设计问题。"},
			{Type: core.BlockParagraph, Text: "本地优先的阅读器让订阅列表和已读状态留在设备上。"},
			{Type: core.BlockParagraph, Text: longSummaryBody()},
		},
		UpdatedAt: now,
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	a.Settings.AI.TranslationLanguage = core.TranslationLanguageSimplifiedChinese
	w.onRefetchRSSArticle = func(context.Context, string) (core.RSSArticle, error) { return art, nil }
	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	if summary, translate := stub.counts(); summary != 1 || translate != 0 {
		t.Fatalf("AI requests summary=%d translate=%d, want 1 summary and 0 translations", summary, translate)
	}
	for _, want := range []string{art.Title, stub.summaryText, "这是一个关于软件开发和阅读的文章，我们会讨论网络应用和视频频道的设计问题。", "本地优先的阅读器让订阅列表和已读状态留在设备上。"} {
		if !tt.HasText(want) {
			t.Fatalf("the Simplified Chinese reader is missing %q; texts = %v", want, tt.Texts())
		}
	}
}

// TestRSSReaderTranslationOnlyShowsEnglishTranslationForChineseArticle covers
// the prototype's mac-rss-reader-tr-only direction: with the default English
// target, a Simplified Chinese article's title and paragraphs are actually
// requested and shown as English translations instead of being skipped as
// already Chinese.
func TestRSSReaderTranslationOnlyShowsEnglishTranslationForChineseArticle(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-zh-en", FeedURL: "https://feeds.example.com/zh-en.xml", Title: "中文频道", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	titleZH := "如何理解新的阅读体验"
	bodyOne := "这是一个关于软件开发和阅读的文章，我们会讨论网络应用和视频频道的设计问题。"
	bodyTwo := "本地优先的阅读器让订阅列表和已读状态留在设备上。"
	english := map[string]string{
		titleZH: "How to Understand a New Reading Experience",
		bodyOne: "This is an article about software development and reading that discusses web apps and video channels.",
		bodyTwo: "A local-first reader keeps subscriptions and read state on the device.",
	}
	stub.translateFn = func(system, text string) string {
		if strings.Contains(system, "目标语言："+core.TranslationLanguageEnglish) {
			if tr, ok := english[text]; ok {
				return tr
			}
			return "English: " + text
		}
		return rootTranslationFor(text)
	}
	art := core.RSSArticle{
		ID:          "art-zh-en",
		FeedID:      feed.ID,
		Title:       titleZH,
		Link:        "https://feeds.example.com/zh-en",
		Author:      "作者",
		PublishedAt: "2026-11-30T09:00:00Z",
		ContentHTML: "<p>" + bodyOne + "</p><p>" + bodyTwo + "</p>",
		Snippet:     "Snippet",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: bodyOne},
			{Type: core.BlockParagraph, Text: bodyTwo},
		},
		UpdatedAt: now,
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	a.Settings.AI.TranslationLanguage = core.TranslationLanguageEnglish
	a.Settings.AI.TranslationDisplay = core.TranslationDisplayTranslatedOnly
	a.Settings.AI.SummaryEnabled = boolPtr(false)
	w.onRefetchRSSArticle = func(context.Context, string) (core.RSSArticle, error) { return art, nil }
	w.selectWorkspace(WorkspaceRSS)
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	systems := stub.requestSystems()
	if len(systems) == 0 {
		t.Fatal("no translation request was sent for the Chinese article")
	}
	foundEnglishTarget := false
	for _, sys := range systems {
		if strings.Contains(sys, "目标语言："+core.TranslationLanguageEnglish) {
			foundEnglishTarget = true
			break
		}
	}
	if !foundEnglishTarget {
		t.Fatalf("translation requests did not ask for English: %q", systems)
	}
	for _, want := range []string{
		"已开启翻译 · English (仅译文)",
		titleZH,
		english[bodyOne],
		english[bodyTwo],
	} {
		if !tt.HasText(want) {
			t.Fatalf("translation-only reader is missing %q; texts = %v", want, tt.Texts())
		}
	}
	// The prototype keeps the headline in the article's own language even when
	// the body switches to translation only.
	if tt.HasText(english[titleZH]) {
		t.Fatalf("translation-only reader replaced the original headline with %q", english[titleZH])
	}
	if tt.HasText(bodyOne) || tt.HasText(bodyTwo) {
		t.Fatalf("translation-only mode still shows the Chinese original paragraphs: %v", tt.Texts())
	}
}

// TestTranslationBannerCyclesTargetLanguageAndPersists checks the banner's
// Switch lang control walks the prototype's cycle (English / 日本語 / 繁體中文 /
// 简体中文) and persists each target, instead of writing the default English
// back onto itself. Chinese remains selectable from the banner.
func TestTranslationBannerCyclesTargetLanguageAndPersists(t *testing.T) {
	a, w, _ := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-lang", FeedURL: "https://feeds.example.com/lang.xml", Title: "Lang Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	art := core.RSSArticle{
		ID:          "art-lang",
		FeedID:      feed.ID,
		Title:       "Polish Your Product",
		Link:        "https://feeds.example.com/lang",
		PublishedAt: "2026-11-30T09:00:00Z",
		ContentHTML: "<p>Most apps do not fail because they are broken.</p>",
		Snippet:     "Snippet",
		IsFullText:  true,
		Blocks:      []core.ArticleBlock{{Type: core.BlockParagraph, Text: "Most apps do not fail because they are broken."}},
		UpdatedAt:   now,
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	a.Settings.AI.TranslationDisplay = core.TranslationDisplayTranslatedOnly
	a.Settings.AI.SummaryEnabled = boolPtr(false)
	w.onRefetchRSSArticle = func(context.Context, string) (core.RSSArticle, error) { return art, nil }
	w.selectWorkspace(WorkspaceRSS)
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("已开启翻译 · English (仅译文)") {
		t.Fatalf("default banner missing English target: %v", tt.Texts())
	}
	wantCycle := []string{
		core.TranslationLanguageJapanese,
		core.TranslationLanguageTraditionalChinese,
		core.TranslationLanguageSimplifiedChinese,
		core.TranslationLanguageEnglish,
	}
	for _, want := range wantCycle {
		if _, ok := tt.AccessByRole(ui.RoleButton, "切换语言"); !ok {
			t.Fatalf("switch language button missing before step to %q: %v", want, tt.AccessAll())
		}
		if err := tt.Click("切换语言"); err != nil {
			t.Fatalf("click switch language: %v", err)
		}
		tt.Frame()
		tt.Frame()
		if got := loadSettingsFile(t, a.Dir).AI.TranslationLanguage; got != want {
			t.Fatalf("saved target language = %q, want %q", got, want)
		}
		if !tt.HasText("已开启翻译 · " + want + " (仅译文)") {
			t.Fatalf("banner did not show target %q: %v", want, tt.Texts())
		}
	}
}

// TestRSSReaderSummaryAndTranslationFontSizesFollowSettings covers the
// Reading pane's independent text sizes: the summary card prints larger by
// default than the old 12 pt text, and raising the summary and translation
// settings grows their rendered lines without changing the article text.
func TestRSSReaderSummaryAndTranslationFontSizesFollowSettings(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-font-reader", FeedURL: "https://feeds.example.com/font.xml", Title: "Font Feed", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	art := core.RSSArticle{
		ID:          "art-font-reader",
		FeedID:      feed.ID,
		Title:       "Polish Your Product",
		Link:        "https://feeds.example.com/font",
		PublishedAt: "2026-11-30T09:00:00Z",
		ContentHTML: "<p>Most apps do not fail because they are broken.</p><p>" + longSummaryEnglishBody() + "</p>",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "Most apps do not fail because they are broken."},
			{Type: core.BlockParagraph, Text: longSummaryEnglishBody()},
		},
		UpdatedAt: now,
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{art}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}
	w.onRefetchRSSArticle = func(context.Context, string) (core.RSSArticle, error) { return art, nil }
	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	if got := w.aiSummaryFontSize(); got != defaultAISummaryFontSize {
		t.Fatalf("default summary size = %v pt, want %v", got, defaultAISummaryFontSize)
	}
	if got := w.aiTranslationFontSize(); got != defaultAITranslationFontSize {
		t.Fatalf("default translation size = %v pt, want %v", got, defaultAITranslationFontSize)
	}
	summaryBefore, ok := tt.Find(stub.summaryText)
	if !ok {
		t.Fatalf("summary text not found: %v", tt.Texts())
	}
	translation := rootTranslationFor("Most apps do not fail because they are broken.")
	translationBefore, ok := tt.Find(translation)
	if !ok {
		t.Fatalf("translated paragraph not found: %v", tt.Texts())
	}
	if _, err := a.updateSettings(func(s *core.Settings) bool {
		s.AISummaryFontSize = 22
		s.AITranslationFontSize = 22
		return true
	}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	summaryAfter, ok := tt.Find(stub.summaryText)
	if !ok {
		t.Fatalf("summary text missing after size change: %v", tt.Texts())
	}
	translationAfter, ok := tt.Find(translation)
	if !ok {
		t.Fatalf("translated paragraph missing after size change: %v", tt.Texts())
	}
	if summaryAfter.H <= summaryBefore.H {
		t.Fatalf("summary line height did not grow: before %v, after %v", summaryBefore.H, summaryAfter.H)
	}
	if translationAfter.H <= translationBefore.H {
		t.Fatalf("translation line height did not grow: before %v, after %v", translationBefore.H, translationAfter.H)
	}
}

// Test intent (YOR-133, 短文默认不总结): an RSS article whose body stays below
// the 800-token floor makes no summary request and shows no summary panel,
// keeps a quiet AI Summary button in the header (AI 总结 in Chinese), and
// pressing it asks for the summary once and shows the panel.
func TestRSSReaderShortArticleSkipsSummaryUntilAsked(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	art := seedRSSArticle(t, a, core.RSSArticle{
		ID:          "art-short-note",
		Title:       "A Short Note",
		Link:        "https://feeds.example.com/short",
		ContentHTML: "<p>A short note stays below the automatic summary floor.</p>",
		Snippet:     "A short note stays below the automatic summary floor.",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "A short note stays below the automatic summary floor."},
		},
	})
	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	if summary, _ := stub.counts(); summary != 0 {
		t.Fatalf("short article sent %d summary requests, want none", summary)
	}
	if tt.HasText(stub.summaryText) {
		t.Fatalf("short article shows a summary panel: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, "AI Summary"); ok {
		t.Fatal("short article shows the AI summary card without being asked")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Summary"); !ok {
		t.Fatal("short article has no Summary pill to ask for one manually")
	}

	tt.SetLocale("zh-Hans")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "AI 总结"); !ok {
		t.Fatal("short article has no 中文 AI 总结 pill")
	}
	if err := tt.Click("AI 总结"); err != nil {
		t.Fatalf("click the manual summary pill: %v", err)
	}
	tt.Frame()

	if summary, _ := stub.counts(); summary != 1 {
		t.Fatalf("manual summary sent %d requests, want once", summary)
	}
	if !tt.HasText(stub.summaryText) {
		t.Fatalf("manual summary is missing from the panel: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, "AI 总结"); !ok {
		t.Fatal("the summary card is missing after the manual request")
	}
	rec, err := a.Store.GetAISummary(context.Background(), aiSourceRSS, art.ID)
	if err != nil || rec == nil || rec.Summary != stub.summaryText {
		t.Fatalf("cached manual summary = %+v, %v", rec, err)
	}
}

// Test intent (YOR-133, 缓存短文默认隐藏): a short article that already has a
// cached summary stays hidden and unrequested when opened; the cache is kept,
// and pressing the manual summary button reveals it without a new request.
func TestRSSReaderCachedShortSummaryStaysHiddenUntilAsked(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	art := seedRSSArticle(t, a, core.RSSArticle{
		ID:          "art-short-cached",
		Title:       "Another Short Note",
		Link:        "https://feeds.example.com/cached",
		ContentHTML: "<p>Another short note whose summary was cached earlier.</p>",
		Snippet:     "Another short note whose summary was cached earlier.",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: "Another short note whose summary was cached earlier."},
		},
	})
	ctx := context.Background()
	body := articleBlocksPlainText(art.Blocks)
	const cachedText = "本机已有的短文摘要。"
	if err := a.Store.SaveAISummary(ctx, core.AISummary{
		SourceKind:  aiSourceRSS,
		SourceID:    art.ID,
		ContentHash: core.AISummaryContentHash(art.Title, body),
		Summary:     cachedText,
		Provider:    string(core.AIProviderDeepSeek),
		Model:       "fake-model",
		CreatedAt:   time.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}

	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	if summary, _ := stub.counts(); summary != 0 {
		t.Fatalf("cached short article sent %d summary requests, want none", summary)
	}
	if tt.HasText(cachedText) {
		t.Fatalf("cached short summary is shown by default: %v", tt.Texts())
	}
	rec, err := a.Store.GetAISummary(ctx, aiSourceRSS, art.ID)
	if err != nil || rec == nil || rec.Summary != cachedText {
		t.Fatalf("short article's cache was changed or deleted: %+v, %v", rec, err)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Summary"); !ok {
		t.Fatal("short article has no Summary pill for the cached summary")
	}

	if err := tt.Click("Summary"); err != nil {
		t.Fatalf("click the Summary pill: %v", err)
	}
	tt.Frame()

	if summary, _ := stub.counts(); summary != 0 {
		t.Fatalf("showing the cached summary sent %d requests, want the cache only", summary)
	}
	if !tt.HasText(cachedText) {
		t.Fatalf("cached short summary did not appear after asking: %v", tt.Texts())
	}
}

// Test intent (YOR-133, 达到阈值自动总结): an RSS article at or above the
// 800-token floor still requests and shows its summary when opened, without a
// manual summary control in the header.
func TestRSSReaderLongArticleAutoSummarizesAtThreshold(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	body := longSummaryBody()
	if !core.ShouldAutoSummarize(body) {
		t.Fatalf("fixture body is below the automatic summary floor: %d tokens", core.AISummaryMinTokens)
	}
	art := seedRSSArticle(t, a, core.RSSArticle{
		ID:          "art-long-read",
		Title:       "A Long Read",
		Link:        "https://feeds.example.com/long",
		ContentHTML: "<p>" + body + "</p>",
		Snippet:     "A long read.",
		IsFullText:  true,
		Blocks: []core.ArticleBlock{
			{Type: core.BlockParagraph, Text: body},
		},
	})
	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	if summary, _ := stub.counts(); summary != 1 {
		t.Fatalf("long article sent %d summary requests, want one", summary)
	}
	if !tt.HasText(stub.summaryText) {
		t.Fatalf("long article did not show its summary: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, "AI Summary"); !ok {
		t.Fatal("long article's summary card is missing")
	}
}

// Test intent (YOR-133, 全文抓回后跨越阈值自动补总结): opening a short
// summary-only article asks for no summary; when the full-text fetch brings
// in a body past the floor, the next frame asks for the summary and shows it.
func TestRSSReaderFullTextCrossingThresholdAutoSummarizes(t *testing.T) {
	a, w, stub := aiRootTestApp(t)
	art := seedRSSArticle(t, a, core.RSSArticle{
		ID:          "art-short-fulltext",
		Title:       "Short Summary Only",
		Link:        "https://feeds.example.com/fulltext",
		Snippet:     "The feed carried only this short sentence.",
		IsFullText:  false,
		ContentHTML: "",
	})
	deliveries := withAsyncRSSFullText(t)
	longBody := longSummaryBody()
	w.onRefetchRSSArticle = func(ctx context.Context, articleID string) (core.RSSArticle, error) {
		stored, err := a.Store.GetRSSArticle(ctx, articleID)
		if err != nil || stored == nil {
			t.Fatalf("article %s not found: %v", articleID, err)
		}
		stored.IsFullText = true
		stored.ContentHTML = "<p>" + longBody + "</p>"
		stored.Blocks = []core.ArticleBlock{{Type: core.BlockParagraph, Text: longBody}}
		stored.UpdatedAt = time.Now().UnixMilli()
		if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{*stored}); err != nil {
			t.Fatal(err)
		}
		return *stored, nil
	}

	w.selectWorkspace(WorkspaceRSS)
	w.readingAa().summarySet = true
	w.readingAa().summaryOn = true
	w.aiTranslationOn = true
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	w.selectRSSArticle(art.ID)
	tt.Frame()
	tt.Frame()

	if summary, _ := stub.counts(); summary != 0 {
		t.Fatalf("short article sent %d summary requests before full text, want none", summary)
	}
	if tt.HasText(stub.summaryText) {
		t.Fatalf("short article shows a summary before full text: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Summary"); !ok {
		t.Fatal("short article has no Summary pill before full text")
	}

	select {
	case deliver := <-deliveries:
		deliver()
	case <-time.After(2 * time.Second):
		t.Fatal("the full-text fetch never finished")
	}
	tt.Frame()
	tt.Frame()

	if summary, _ := stub.counts(); summary != 1 {
		t.Fatalf("article crossing the floor sent %d summary requests, want one", summary)
	}
	if !tt.HasText(stub.summaryText) {
		t.Fatalf("article crossing the floor did not show its summary: %v", tt.Texts())
	}
}
