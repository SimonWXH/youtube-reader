package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The reading assistant translates and summarizes what the reader opens. Its
// output depends only on the text sent and the instruction, so both live in
// local cache tables keyed by content hashes: a summary stays until the page
// itself is gone (or the reader regenerates it), and a translated paragraph is
// reused across articles, provider switches and relaunches. Neither table is
// ever synced: they are this device's cache of a paid request.

const (
	// DefaultTranslationPrompt is the built-in technology-article translator
	// instruction. The reader can replace it in Settings with their own
	// prompt; an empty custom prompt selects this one.
	DefaultTranslationPrompt = "你是一名专业的科技文章译者，请把输入文本翻译成简体中文。要求：\n" +
		"- 准确、忠实原文，不添加原文没有的信息，不遗漏句子；\n" +
		"- 语气自然流畅，符合中文科技媒体的阅读习惯，避免机翻腔；\n" +
		"- AI、API、GPU、Rust 这类常见技术术语与大写缩写保留英文原样，首次出现时可在中文后括号保留原文；\n" +
		"- 人名、产品名、公司名保留原文；\n" +
		"- 保留原有段落与标点，不翻译网址、邮箱和代码；\n" +
		"- 只输出译文，不要解释。"
	// DefaultTranslationLanguage is the language translations are produced in.
	DefaultTranslationLanguage = "Simplified Chinese (简体中文)"

	translationOutputRule = "\n\n输出格式：输入是一个 JSON 字符串数组；请逐项翻译，按相同顺序返回一个 JSON 字符串数组，元素个数必须与输入完全一致，不要输出数组以外的任何文字、代码块标记或解释。"
	summaryInstruction    = "你是一名严谨的编辑，请用简体中文为下面的文章写一段摘要。要求：2 到 4 句话，直接说明文章的核心观点与关键事实；不编造、不夸张；不使用列表、标题或 Markdown；只输出摘要正文。"
	// aiSummaryMaxRunes bounds the article text sent for a summary so a long
	// essay still fits one request; the opening holds the thesis in almost
	// every article.
	aiSummaryMaxRunes = 12000
	// aiTranslateBatchRunes and aiTranslateBatchCount bound one translation
	// request: small batches keep the returned array aligned with the input
	// and a single malformed paragraph from costing a long article.
	aiTranslateBatchRunes = 3600
	aiTranslateBatchCount = 16
)

// AISummary is one cached article summary. SourceKind names the workspace
// ("rss" or "read_later") and SourceID the article or saved page; ContentHash
// fingerprints the title and body the summary was made from, so a changed body
// replaces an old summary while anything else keeps the cache forever.
type AISummary struct {
	SourceKind  string `json:"sourceKind"`
	SourceID    string `json:"sourceId"`
	ContentHash string `json:"contentHash"`
	Summary     string `json:"summary"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
}

// AISummaryContentHash fingerprints the text a summary describes.
func AISummaryContentHash(title, body string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(title) + "\x00" + strings.TrimSpace(body)))
	return hex.EncodeToString(h[:])
}

// ResolveTranslationPrompt returns the instruction used for translation:
// the reader's custom prompt when one is set, otherwise the built-in
// technology translator. The target language and output rule follow it, so a
// custom prompt keeps the structured per-paragraph answer the reader needs.
func ResolveTranslationPrompt(custom string) string {
	base := strings.TrimSpace(custom)
	if base == "" {
		base = DefaultTranslationPrompt
	}
	return base + "\n\n目标语言：" + DefaultTranslationLanguage + "。" + translationOutputRule
}

// TranslationPromptHash fingerprints the resolved prompt so a changed custom
// prompt starts a fresh translation instead of showing old output.
func TranslationPromptHash(custom string) string {
	h := sha256.Sum256([]byte(ResolveTranslationPrompt(custom)))
	return hex.EncodeToString(h[:])
}

// AITranslationKey is the cache row key for one source paragraph under one
// prompt: the same paragraph shared by two articles is translated once, and a
// changed prompt leaves the previous translation in place for switching back.
func AITranslationKey(promptHash, text string) string {
	h := sha256.Sum256([]byte(promptHash + "\x00" + strings.TrimSpace(text)))
	return hex.EncodeToString(h[:])
}

// GetAISummary returns the cached summary for a source, or nil.
func (s *Store) GetAISummary(ctx context.Context, sourceKind, sourceID string) (*AISummary, error) {
	if sourceKind == "" || sourceID == "" {
		return nil, nil
	}
	rows, err := s.db.Query(ctx, `SELECT source_kind, source_id, content_hash, summary, provider, model, created_at FROM ai_summaries WHERE source_kind = ? AND source_id = ?`, sourceKind, sourceID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	return rowToAISummary(rows.Values[0]), nil
}

func rowToAISummary(r []any) *AISummary {
	rec := &AISummary{}
	rec.SourceKind, _ = r[0].(string)
	rec.SourceID, _ = r[1].(string)
	rec.ContentHash, _ = r[2].(string)
	rec.Summary, _ = r[3].(string)
	rec.Provider, _ = r[4].(string)
	rec.Model, _ = r[5].(string)
	rec.CreatedAt, _ = int64FromAny(r[6])
	return rec
}

// SaveAISummary writes one summary, replacing an older one for the same source.
func (s *Store) SaveAISummary(ctx context.Context, rec AISummary) error {
	if rec.SourceKind == "" || rec.SourceID == "" || strings.TrimSpace(rec.Summary) == "" {
		return errors.New("a summary needs a source and text")
	}
	if rec.CreatedAt <= 0 {
		rec.CreatedAt = time.Now().UnixMilli()
	}
	_, err := s.db.Execute(ctx, `INSERT INTO ai_summaries(source_kind, source_id, content_hash, summary, provider, model, created_at)
		VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(source_kind, source_id) DO UPDATE SET
			content_hash=excluded.content_hash,
			summary=excluded.summary,
			provider=excluded.provider,
			model=excluded.model,
			created_at=excluded.created_at`,
		rec.SourceKind, rec.SourceID, rec.ContentHash, rec.Summary, rec.Provider, rec.Model, rec.CreatedAt)
	return err
}

// DeleteAISummary removes the cached summary of one source.
func (s *Store) DeleteAISummary(ctx context.Context, sourceKind, sourceID string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM ai_summaries WHERE source_kind = ? AND source_id = ?`, sourceKind, sourceID)
	return err
}

// DeleteAISummariesFor removes the cached summaries of a list of sources, used
// when articles or saved pages are purged from the library.
func (s *Store) DeleteAISummariesFor(ctx context.Context, sourceKind string, sourceIDs []string) error {
	if len(sourceIDs) == 0 {
		return nil
	}
	for _, id := range sourceIDs {
		if _, err := s.db.Execute(ctx, `DELETE FROM ai_summaries WHERE source_kind = ? AND source_id = ?`, sourceKind, id); err != nil {
			return err
		}
	}
	return nil
}

// GetAITranslation returns the cached translation for text under promptHash.
func (s *Store) GetAITranslation(ctx context.Context, promptHash, text string) (string, bool, error) {
	if strings.TrimSpace(text) == "" {
		return "", true, nil
	}
	key := AITranslationKey(promptHash, text)
	rows, err := s.db.Query(ctx, `SELECT translated FROM ai_translations WHERE key = ?`, key)
	if err != nil || len(rows.Values) == 0 {
		return "", false, err
	}
	translated, _ := rows.Values[0][0].(string)
	return translated, translated != "", nil
}

// GetAITranslations returns the cached translations for a list of texts, with
// the missing ones listed by their index. Only the keys asked for are read, so
// a frame's cache lookup never walks every translation ever stored.
func (s *Store) GetAITranslations(ctx context.Context, promptHash string, texts []string) (map[int]string, []int, error) {
	out := make(map[int]string, len(texts))
	var missing []int
	if len(texts) == 0 {
		return out, missing, nil
	}
	keyAt := make([]string, len(texts))
	known := map[string]string{}
	var keys []any
	seen := map[string]bool{}
	for i, text := range texts {
		if strings.TrimSpace(text) == "" {
			out[i] = ""
			continue
		}
		key := AITranslationKey(promptHash, text)
		keyAt[i] = key
		if seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	if s == nil || len(keys) == 0 {
		for i, text := range texts {
			if _, ok := out[i]; !ok && strings.TrimSpace(text) != "" {
				missing = append(missing, i)
			}
		}
		return out, missing, nil
	}
	const chunk = 100
	for start := 0; start < len(keys); start += chunk {
		end := min(start+chunk, len(keys))
		placeholders := strings.TrimSuffix(strings.Repeat("?,", end-start), ",")
		args := make([]any, 0, end-start+1)
		args = append(args, keys[start:end]...)
		rows, err := s.db.Query(ctx, `SELECT key, translated FROM ai_translations WHERE key IN (`+placeholders+`)`, args...)
		if err != nil {
			return out, missing, err
		}
		for _, row := range rows.Values {
			key, _ := row[0].(string)
			tr, _ := row[1].(string)
			if key != "" && tr != "" {
				known[key] = tr
			}
		}
	}
	for i, text := range texts {
		if strings.TrimSpace(text) == "" {
			continue
		}
		if tr, ok := known[keyAt[i]]; ok {
			out[i] = tr
		} else {
			missing = append(missing, i)
		}
	}
	return out, missing, nil
}

// SaveAITranslations writes translated paragraphs keyed under promptHash. An
// empty translation is skipped: a failed paragraph is better requested again
// next time than cached blank forever.
func (s *Store) SaveAITranslations(ctx context.Context, promptHash string, pairs map[string]string, provider, model string, now int64) error {
	if len(pairs) == 0 {
		return nil
	}
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	for text, translated := range pairs {
		if strings.TrimSpace(text) == "" || strings.TrimSpace(translated) == "" {
			continue
		}
		key := AITranslationKey(promptHash, text)
		sourceHash := AITranslationKey("", text)
		if _, err := s.db.Execute(ctx, `INSERT INTO ai_translations(key, source_hash, prompt_hash, translated, provider, model, created_at)
			VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(key) DO UPDATE SET
				translated=excluded.translated,
				provider=excluded.provider,
				model=excluded.model,
				created_at=excluded.created_at`,
			key, sourceHash, promptHash, translated, provider, model, now); err != nil {
			return err
		}
	}
	return nil
}

// TranslateTexts returns one translation per input text under the resolved
// prompt. Texts already cached are returned without a request; the rest are
// deduplicated, sent in small JSON-array batches, and written to the cache as
// each batch answers. Provider and model are recorded from the response so the
// cache names which source produced it. The returned slice matches texts in
// length and order.
func TranslateTexts(ctx context.Context, client *AIClient, store *Store, settings AISettings, customPrompt string, texts []string) ([]string, error) {
	out := make([]string, len(texts))
	prompt := ResolveTranslationPrompt(customPrompt)
	promptHash := TranslationPromptHash(customPrompt)

	var missing []int
	if store != nil {
		cached, gaps, err := store.GetAITranslations(ctx, promptHash, texts)
		if err != nil {
			return nil, err
		}
		for i, tr := range cached {
			out[i] = tr
		}
		missing = gaps
	} else {
		missing = make([]int, 0, len(texts))
		for i, text := range texts {
			if strings.TrimSpace(text) != "" {
				missing = append(missing, i)
			}
		}
	}
	if len(missing) == 0 {
		return out, nil
	}

	// Distinct missing texts, each holding every index it fills.
	pending := make([]string, 0, len(missing))
	slots := map[string][]int{}
	for _, i := range missing {
		text := texts[i]
		if strings.TrimSpace(text) == "" {
			continue
		}
		if _, exists := slots[text]; !exists {
			pending = append(pending, text)
		}
		slots[text] = append(slots[text], i)
	}

	for start := 0; start < len(pending); {
		end := start
		runes := 0
		for end < len(pending) && end-start < aiTranslateBatchCount {
			n := len([]rune(pending[end]))
			if end > start && runes+n > aiTranslateBatchRunes {
				break
			}
			runes += n
			end++
		}
		batch := pending[start:end]
		results, resp, err := translateBatch(ctx, client, settings, prompt, batch)
		if err != nil {
			return nil, err
		}
		if store != nil && resp != nil {
			pairs := make(map[string]string, len(batch))
			for i, text := range batch {
				pairs[text] = results[i]
			}
			if err := store.SaveAITranslations(ctx, promptHash, pairs, string(resp.Provider), resp.Model, time.Now().UnixMilli()); err != nil {
				return nil, err
			}
		}
		for i, text := range batch {
			for _, idx := range slots[text] {
				out[idx] = results[i]
			}
		}
		start = end
	}
	return out, nil
}

// translateBatch sends one batch of distinct texts and returns one
// translation per text in order. The model is asked for a JSON array of the
// same length; a malformed or miscounted answer is tried once more with an
// explicit reminder before it is reported as a failure, since a single bad
// quote in one paragraph must not leave the reader without the rest.
func translateBatch(ctx context.Context, client *AIClient, settings AISettings, prompt string, batch []string) ([]string, *AIChatResponse, error) {
	if len(batch) == 0 {
		return nil, nil, nil
	}
	payload, err := json.Marshal(batch)
	if err != nil {
		return nil, nil, err
	}
	temperature := 0.2
	req := AIChatRequest{
		Messages: []AIMessage{
			{Role: "system", Content: prompt},
			{Role: "user", Content: string(payload)},
		},
		Temperature: &temperature,
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := client.Chat(ctx, settings, req)
		if err != nil {
			return nil, nil, err
		}
		results, parseErr := parseTranslatedArray(resp.Content, len(batch))
		if parseErr == nil {
			return results, resp, nil
		}
		lastErr = parseErr
		req.Messages = append(req.Messages,
			AIMessage{Role: "assistant", Content: resp.Content},
			AIMessage{Role: "user", Content: fmt.Sprintf("上一次的回答无法解析为 %d 个字符串的 JSON 数组。请只返回包含 %d 个译文字符串的 JSON 数组，顺序与输入一致。", len(batch), len(batch))},
		)
	}
	return nil, nil, fmt.Errorf("%w: %v", ErrAITranslationFormat, lastErr)
}

// ErrAITranslationFormat is returned when the provider's answer cannot be read
// as one translation per paragraph, so the caller offers a retry instead of
// placing the wrong text under a paragraph.
var ErrAITranslationFormat = errors.New("the AI answer was not a usable translation array")

// parseTranslatedArray reads the JSON array of strings from a model answer.
// Models occasionally wrap it in a code fence or say one sentence around it;
// the first bracketed array that parses as exactly want strings wins, and a
// result with the wrong count or an empty translation for a non-empty input is
// rejected.
func parseTranslatedArray(content string, want int) ([]string, error) {
	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "```") {
		if nl := strings.IndexByte(trimmed, '\n'); nl >= 0 {
			trimmed = trimmed[nl+1:]
		}
		trimmed = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(trimmed), "```"))
	}
	candidates := [][2]int{}
	if open := strings.IndexByte(trimmed, '['); open >= 0 {
		// Try the whole span first, then shorter closing brackets from the end.
		for close := strings.LastIndexByte(trimmed, ']'); close > open; close = strings.LastIndexByte(trimmed[:close], ']') {
			candidates = append(candidates, [2]int{open, close + 1})
			if len(candidates) >= 8 {
				break
			}
		}
	}
	for _, span := range candidates {
		var parsed []string
		if err := json.Unmarshal([]byte(trimmed[span[0]:span[1]]), &parsed); err != nil {
			continue
		}
		if len(parsed) != want {
			continue
		}
		empty := false
		for _, s := range parsed {
			if strings.TrimSpace(s) == "" {
				empty = true
				break
			}
		}
		if empty {
			continue
		}
		return parsed, nil
	}
	return nil, fmt.Errorf("expected a JSON array of %d non-empty strings", want)
}

// SummarizeArticle returns the cached summary for sourceKind/sourceID when it
// was made from the same content, or asks the active provider for a new one.
// force skips the cache (the reader's Regenerate button) and replaces it. The
// bool reports whether the answer came from the cache. A missing key or a
// provider error is returned as is and never leaves a half summary cached.
func SummarizeArticle(ctx context.Context, client *AIClient, store *Store, settings AISettings, sourceKind, sourceID, title, body string, force bool) (AISummary, bool, error) {
	hash := AISummaryContentHash(title, body)
	if !force && store != nil {
		if cached, err := store.GetAISummary(ctx, sourceKind, sourceID); err == nil && cached != nil &&
			cached.ContentHash == hash && strings.TrimSpace(cached.Summary) != "" {
			return *cached, true, nil
		}
	}
	text := strings.TrimSpace(body)
	if runes := []rune(text); len(runes) > aiSummaryMaxRunes {
		text = string(runes[:aiSummaryMaxRunes])
	}
	user := "标题：" + strings.TrimSpace(title) + "\n\n正文：\n" + text
	temperature := 0.3
	resp, err := client.Chat(ctx, settings, AIChatRequest{
		Messages: []AIMessage{
			{Role: "system", Content: summaryInstruction},
			{Role: "user", Content: user},
		},
		Temperature: &temperature,
	})
	if err != nil {
		return AISummary{}, false, err
	}
	summary := strings.TrimSpace(resp.Content)
	if summary == "" {
		return AISummary{}, false, errors.New("the AI returned an empty summary")
	}
	rec := AISummary{
		SourceKind:  sourceKind,
		SourceID:    sourceID,
		ContentHash: hash,
		Summary:     summary,
		Provider:    string(resp.Provider),
		Model:       resp.Model,
		CreatedAt:   time.Now().UnixMilli(),
	}
	if store != nil {
		if err := store.SaveAISummary(ctx, rec); err != nil {
			return AISummary{}, false, err
		}
	}
	return rec, false, nil
}
