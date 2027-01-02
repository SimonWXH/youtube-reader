package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// The reading assistant covers two workspaces: RSS articles and saved pages.
// Both share one translation cache and one summary table; the source kind
// keeps an RSS article id and a read-later item id from colliding.
const (
	aiSourceRSS       = "rss"
	aiSourceReadLater = "read_later"

	// aiAutoTitleLimit caps how many titles of one list are translated
	// automatically: the newest unread articles (or newest items when nothing
	// is unread), so a subscription with hundreds of back articles never
	// spends the provider's quota on titles nobody is looking at.
	aiAutoTitleLimit = 25

	// aiSummaryRevealStagger delays each summary line's entrance so the card
	// unfolds and its lines arrive one after another instead of popping in.
	aiSummaryRevealStagger = 70 * time.Millisecond
	// aiRequestTimeout bounds one summary or translation worker's provider
	// calls, including the paragraph batches of a long article.
	aiRequestTimeout = 120 * time.Second
)

// aiStart runs provider work off the frame. aiDeliver hands its finish back
// to the thread that owns the window. Tests put both on the calling goroutine
// with an inline worker, so a request settles before the frame that started
// it returns. The app never replaces either.
var (
	aiStart   = func(job func()) { go job() }
	aiDeliver = mygo.RunOnMain
)

// aiTranslationMode is what an open article shows of its translation: the
// original paragraphs with each translation beneath (the default), the
// translation alone for continuous reading, or the original alone.
type aiTranslationMode int

const (
	aiTranslateBilingual aiTranslationMode = iota
	aiTranslateOnly
	aiTranslateOff
)

// aiSummaryEntry is what the reader knows about one source's summary this
// session: the content hash it describes, its text once cached or returned,
// and whether a request is running or failed for it.
type aiSummaryEntry struct {
	hash      string
	text      string
	provider  string
	model     string
	createdAt int64
	loaded    bool   // the store was checked for this hash
	loading   bool   // a provider request is under way
	err       string // last request failure, never containing a key
	errHash   string // the content hash err belongs to
}

// aiBodyState tracks one article's body translation under one prompt.
type aiBodyState struct {
	loading    bool
	err        string
	failedHash string // hash of the missing paragraph set that failed
}

// aiManagerState is the window's working memory for the reading assistant.
// It is only touched on the thread that builds frames: workers return their
// outcome through aiDeliver.
type aiManagerState struct {
	summaries          map[string]*aiSummaryEntry    // kind+"\x00"+source id
	manualSummaries    map[string]bool               // kind+"\x00"+id+"\x00"+content hash asked by hand
	collapsedSummaries map[string]bool               // kind+"\x00"+id collapsed by the user
	streamCancels      map[string]context.CancelFunc // kind+"\x00"+id active stream cancel funcs
	translations       map[string]string             // promptHash+"\x00"+source text
	titleChecked       map[string]bool               // promptHash+"\x00"+title looked up or requested
	titleLoading       map[string]bool
	titleFailed        map[string]bool
	body               map[string]*aiBodyState // kind+"\x00"+id+"\x00"+promptHash
	aaOpen             bool                    // Aa typography popover open in reader
	aaCopiedKey        string                  // summary key that was just copied
	aaCopiedUntil      time.Time               // deadline for "Copied" feedback
	rlSourceFilter     string                  // active host filter in Read Later list
}

func aiSourceKey(kind, id string) string { return kind + "\x00" + id }

func aiTextKey(promptHash, text string) string { return promptHash + "\x00" + text }

// aiSettings returns the AI configuration snapshot the frame reads.
func (w *Window) aiSettings() core.AISettings {
	if w.app == nil {
		return core.AISettings{}
	}
	return w.app.settingsSnapshot().AI
}

// aiDisplayMode is what the open article shows now: the original text while
// the reader's translation switch is off, otherwise the display preference
// saved in Settings (bilingual by default, translated only when chosen there).
func (w *Window) aiDisplayMode() aiTranslationMode {
	if !w.aiTranslationOn {
		return aiTranslateOff
	}
	if w.aiSettings().TranslationOnly() {
		return aiTranslateOnly
	}
	return aiTranslateBilingual
}

// aiConfigured reports whether the active provider has a key, which is what
// turns the assistant on: no key means no request and no spinner.
func (w *Window) aiConfigured() bool {
	cfg := w.aiSettings()
	return cfg.Configured(cfg.ActiveProvider())
}

// aiClientForWork returns the client the provider work uses. It holds no key;
// each request gets the settings snapshot taken when the work started.
func (w *Window) aiClientForWork() *core.AIClient {
	if w.app != nil && w.app.aiClient != nil {
		return w.app.aiClient
	}
	return core.NewAIClient()
}

func (w *Window) aiStore() *core.Store {
	if w.app == nil {
		return nil
	}
	return w.app.Store
}

// aiCurrentPromptHash is the translation cache namespace for the current
// custom prompt and target language: changing either starts fresh
// translations and keeps the old ones cached under their own hash.
func (w *Window) aiCurrentPromptHash() string {
	cfg := w.aiSettings()
	return core.TranslationPromptHashFor(cfg.TranslationPrompt, cfg.EffectiveTranslationLanguage())
}

// aiLookupTranslation returns the cached translation of text under promptHash,
// or "" while none has arrived.
func (w *Window) aiLookupTranslation(promptHash, text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return w.ai.translations[aiTextKey(promptHash, text)]
}

// aiManualSummary reports whether the reader asked by hand for this exact
// content's summary, which shows it even below the automatic length floor.
func (w *Window) aiManualSummary(kind, id, title, body string) bool {
	key := aiSourceKey(kind, id) + "\x00" + core.AISummaryContentHash(title, body)
	return w.ai.manualSummaries[key]
}

// promptAISettings explains why the reader's AI pills cannot run yet and opens
// the AI pane, so an unconfigured click never flips a pill with no effect.
func (w *Window) promptAISettings(c *ui.Context) {
	zh := localeIsChinese(c.Locale())
	w.toast(c, zhText(zh, "请先在设置中配置 AI 服务", "Set up an AI provider in Settings first"), true)
	w.openSettingsWindow()
	w.setSettingsPane(settingsAPI)
	w.invalidateMainWindow()
}

// requestManualAISummary shows the summary of content the reader asked for by
// hand, even when it is too short to summarize automatically. The next frame
// loads a matching cache or sends the request.
func (w *Window) requestManualAISummary(kind, id, title, body string) {
	if w.ai.manualSummaries == nil {
		w.ai.manualSummaries = map[string]bool{}
	}
	if w.ai.collapsedSummaries != nil {
		delete(w.ai.collapsedSummaries, aiSourceKey(kind, id))
	}
	aa := w.readingAa()
	aa.summarySet = true
	aa.summaryOn = true
	key := aiSourceKey(kind, id) + "\x00" + core.AISummaryContentHash(title, body)
	w.ai.manualSummaries[key] = true
	w.invalidateMainWindow()
}

// collapseAISummary folds an expanded summary card back to its trigger pill.
func (w *Window) collapseAISummary(kind, id string) {
	if w.ai.collapsedSummaries == nil {
		w.ai.collapsedSummaries = map[string]bool{}
	}
	sourceKey := aiSourceKey(kind, id)
	w.ai.collapsedSummaries[sourceKey] = true
	resetAICardMotion(w, sourceKey)
	prefix := sourceKey + "\x00"
	for k := range w.ai.manualSummaries {
		if strings.HasPrefix(k, prefix) {
			delete(w.ai.manualSummaries, k)
		}
	}
	w.invalidateMainWindow()
}

// ensureAISummary asks for the open source's summary unless one is already
// cached for its current content or a request is running. Opening a page is
// the only automatic trigger: nothing is summarized in the background while
// the list is browsed.
func (w *Window) ensureAISummary(c *ui.Context, kind, id, title, body string) {
	if w.app == nil || w.app.Store == nil || id == "" {
		return
	}
	hash := core.AISummaryContentHash(title, body)
	e := w.ensureSummaryEntry(kind, id, hash)
	if e.loading {
		return
	}
	if e.text != "" {
		return
	}
	if e.err != "" && e.errHash == hash {
		return
	}
	cfg := w.aiSettings()
	if !cfg.SummaryEnabledOn() || !cfg.Configured(cfg.ActiveProvider()) {
		return
	}
	w.startAISummary(kind, id, title, body, hash, false)
}

// regenerateAISummary replaces the cached summary with a fresh answer from
// the active provider, keeping the old one visible while the new one loads.
func (w *Window) regenerateAISummary(kind, id, title, body string) {
	if w.app == nil || w.app.Store == nil || id == "" {
		return
	}
	cfg := w.aiSettings()
	if !cfg.SummaryEnabledOn() || !cfg.Configured(cfg.ActiveProvider()) {
		return
	}
	hash := core.AISummaryContentHash(title, body)
	e := w.ensureSummaryEntry(kind, id, hash)
	if e.loading {
		return
	}
	w.startAISummary(kind, id, title, body, hash, true)
}

// ensureSummaryEntry returns the entry for kind/id, reset when the content
// hash changed and filled from the local cache the first time it is seen.
func (w *Window) ensureSummaryEntry(kind, id, hash string) *aiSummaryEntry {
	if w.ai.summaries == nil {
		w.ai.summaries = map[string]*aiSummaryEntry{}
	}
	key := aiSourceKey(kind, id)
	e := w.ai.summaries[key]
	if e == nil {
		e = &aiSummaryEntry{}
		w.ai.summaries[key] = e
	}
	if e.hash != hash {
		// Different text is a different summary: an old one never sits over a
		// revised body.
		*e = aiSummaryEntry{hash: hash}
	}
	if e.loaded {
		return e
	}
	e.loaded = true
	if rec, err := w.app.Store.GetAISummary(context.Background(), kind, id); err == nil && rec != nil &&
		rec.ContentHash == hash && strings.TrimSpace(rec.Summary) != "" {
		e.text = rec.Summary
		e.provider = rec.Provider
		e.model = rec.Model
		e.createdAt = rec.CreatedAt
	}
	return e
}

// startAISummary runs one streaming summary request and applies incremental
// chunks and its final outcome on the frame thread.
func (w *Window) startAISummary(kind, id, title, body, hash string, force bool) {
	key := aiSourceKey(kind, id)
	e := w.ai.summaries[key]
	if e == nil {
		return
	}
	if w.ai.streamCancels == nil {
		w.ai.streamCancels = map[string]context.CancelFunc{}
	}
	if prev, ok := w.ai.streamCancels[key]; ok && prev != nil {
		prev()
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiRequestTimeout)
	w.ai.streamCancels[key] = cancel
	e.loading = true
	e.err = ""
	if force {
		e.text = ""
	}
	cfg := w.aiSettings()
	client := w.aiClientForWork()
	store := w.aiStore()
	aiStart(func() {
		defer cancel()
		rec, _, err := core.SummarizeArticleStream(ctx, client, store, cfg, kind, id, title, body, force, func(chunk string) {
			if chunk == "" {
				return
			}
			aiDeliver(func() { w.applyAISummaryChunk(kind, id, hash, chunk) })
		})
		aiDeliver(func() { w.applyAISummary(kind, id, hash, rec, err) })
	})
}

// stopAISummary cancels an in-flight summary stream for kind/id.
func (w *Window) stopAISummary(kind, id string) {
	key := aiSourceKey(kind, id)
	if w.ai.streamCancels != nil {
		if cancel, ok := w.ai.streamCancels[key]; ok && cancel != nil {
			cancel()
			delete(w.ai.streamCancels, key)
		}
	}
	if e := w.ai.summaries[key]; e != nil {
		e.loading = false
	}
	w.invalidateMainWindow()
}

// applyAISummaryChunk appends one streamed delta chunk to the active summary.
func (w *Window) applyAISummaryChunk(kind, id, hash, chunk string) {
	e := w.ai.summaries[aiSourceKey(kind, id)]
	if e == nil || e.hash != hash || !e.loading {
		return
	}
	e.text += chunk
	w.invalidateMainWindow()
}

// applyAISummary records the outcome on the frame thread. A failure keeps an
// older summary visible when there was one and names itself for a retry; a
// success only lands when the open content still matches what was asked.
func (w *Window) applyAISummary(kind, id, hash string, rec core.AISummary, err error) {
	key := aiSourceKey(kind, id)
	if w.ai.streamCancels != nil {
		delete(w.ai.streamCancels, key)
	}
	e := w.ai.summaries[key]
	if e == nil || e.hash != hash {
		return
	}
	e.loading = false
	if err != nil {
		if err != context.Canceled {
			e.err = err.Error()
			e.errHash = hash
		}
	} else if rec.ContentHash == hash {
		e.text = rec.Summary
		e.provider = rec.Provider
		e.model = rec.Model
		e.createdAt = rec.CreatedAt
		e.err = ""
		e.errHash = ""
	}
	w.invalidateMainWindow()
}

// aiSummaryFor returns the current summary entry for kind/id when it describes
// the given text, or nil when none was requested for it.
func (w *Window) aiSummaryFor(kind, id, title, body string) *aiSummaryEntry {
	e := w.ai.summaries[aiSourceKey(kind, id)]
	if e == nil || e.hash != core.AISummaryContentHash(title, body) {
		return nil
	}
	return e
}

// aiTitleCandidate is one list row's title that may be translated.
type aiTitleCandidate struct {
	ID    string
	Title string
}

// ensureAITitleTranslations keeps the newest few titles of the current list
// translated. The candidate slice is already ordered newest first and capped
// here at aiAutoTitleLimit, so scrolling or a large library never queues more
// than one small batch. Cached titles are filled from the store once; missing
// ones are requested in one worker; a failed title waits for the next list
// change or relaunch instead of retrying on every frame.
func (w *Window) ensureAITitleTranslations(c *ui.Context, candidates []aiTitleCandidate) {
	if w.app == nil || w.app.Store == nil {
		return
	}
	cfg := w.aiSettings()
	if !cfg.AutoTranslateTitlesOn() || !cfg.Configured(cfg.ActiveProvider()) {
		return
	}
	if len(candidates) > aiAutoTitleLimit {
		candidates = candidates[:aiAutoTitleLimit]
	}
	if len(candidates) == 0 {
		return
	}
	if w.ai.translations == nil {
		w.ai.translations = map[string]string{}
	}
	if w.ai.titleChecked == nil {
		w.ai.titleChecked = map[string]bool{}
	}
	if w.ai.titleLoading == nil {
		w.ai.titleLoading = map[string]bool{}
	}
	if w.ai.titleFailed == nil {
		w.ai.titleFailed = map[string]bool{}
	}

	prompt := cfg.TranslationPrompt
	language := cfg.EffectiveTranslationLanguage()
	promptHash := core.TranslationPromptHashFor(prompt, language)
	skipSimplified := core.TargetsSimplifiedChinese(language)
	var lookedUp []string
	seen := map[string]bool{}
	for _, cand := range candidates {
		title := strings.TrimSpace(cand.Title)
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		key := aiTextKey(promptHash, title)
		if _, ok := w.ai.translations[key]; ok {
			continue
		}
		if w.ai.titleChecked[titleKeyFor(promptHash, title)] {
			continue
		}
		if skipSimplified && core.IsSimplifiedChineseText(title) {
			// A Simplified Chinese title is already in the target language:
			// never ask the provider to translate it onto itself.
			w.ai.titleChecked[titleKeyFor(promptHash, title)] = true
			continue
		}
		lookedUp = append(lookedUp, title)
	}
	var pending []string
	if len(lookedUp) > 0 {
		cached, missing, err := w.app.Store.GetAITranslations(context.Background(), promptHash, lookedUp)
		if err != nil {
			return
		}
		for i, tr := range cached {
			if tr != "" {
				w.ai.translations[aiTextKey(promptHash, lookedUp[i])] = tr
				w.ai.titleChecked[titleKeyFor(promptHash, lookedUp[i])] = true
			}
		}
		for _, i := range missing {
			title := lookedUp[i]
			tKey := titleKeyFor(promptHash, title)
			if w.ai.titleLoading[tKey] || w.ai.titleChecked[tKey] || w.ai.titleFailed[tKey] {
				continue
			}
			pending = append(pending, title)
		}
	}
	if len(pending) == 0 {
		return
	}
	for _, title := range pending {
		tKey := titleKeyFor(promptHash, title)
		w.ai.titleLoading[tKey] = true
		w.ai.titleChecked[tKey] = true
	}
	client := w.aiClientForWork()
	store := w.aiStore()
	aiStart(func() {
		ctx, cancel := context.WithTimeout(context.Background(), aiRequestTimeout)
		defer cancel()
		out, err := core.TranslateTexts(ctx, client, store, cfg, prompt, pending)
		aiDeliver(func() { w.applyAITitleTranslations(promptHash, pending, out, err) })
	})
}

func titleKeyFor(promptHash, title string) string { return aiTextKey(promptHash, title) }

func (w *Window) applyAITitleTranslations(promptHash string, pending, out []string, err error) {
	for i, title := range pending {
		tKey := titleKeyFor(promptHash, title)
		delete(w.ai.titleLoading, tKey)
		if err != nil {
			w.ai.titleFailed[tKey] = true
			continue
		}
		if i < len(out) && strings.TrimSpace(out[i]) != "" {
			if w.ai.translations == nil {
				w.ai.translations = map[string]string{}
			}
			w.ai.translations[aiTextKey(promptHash, title)] = out[i]
		} else {
			w.ai.titleFailed[tKey] = true
		}
	}
	w.invalidateMainWindow()
}

// translatableBlockText returns the text a body block contributes to
// translation, and whether the block is prose worth translating at all.
// Headings, paragraphs, lists, quotes and captions translate; code and images
// stay as they are.
func translatableBlockText(block core.ArticleBlock) (string, bool) {
	switch block.Type {
	case core.BlockParagraph, core.BlockHeading, core.BlockBlockquote, core.BlockList:
		if text := strings.TrimSpace(block.Text); text != "" {
			return text, true
		}
	}
	return "", false
}

// ensureAIBodyTranslation requests the open article's untranslated paragraphs
// once. The work starts when an article opens (or when the reader switches
// back from the original view), never for the whole list. Paragraphs already
// in the local cache are filled in before anything is sent.
func (w *Window) ensureAIBodyTranslation(c *ui.Context, kind, id string, blocks []core.ArticleBlock) {
	if w.app == nil || w.app.Store == nil || id == "" || w.aiDisplayMode() == aiTranslateOff {
		return
	}
	cfg := w.aiSettings()
	if !cfg.AutoTranslateBodyOn() || !cfg.Configured(cfg.ActiveProvider()) {
		return
	}
	prompt := cfg.TranslationPrompt
	language := cfg.EffectiveTranslationLanguage()
	promptHash := core.TranslationPromptHashFor(prompt, language)
	skipSimplified := core.TargetsSimplifiedChinese(language)
	if w.ai.translations == nil {
		w.ai.translations = map[string]string{}
	}
	if w.ai.body == nil {
		w.ai.body = map[string]*aiBodyState{}
	}
	stateKey := aiSourceKey(kind, id) + "\x00" + promptHash
	state := w.ai.body[stateKey]
	if state == nil {
		state = &aiBodyState{}
		w.ai.body[stateKey] = state
	}
	if state.loading {
		return
	}

	var texts []string
	seen := map[string]bool{}
	for _, block := range blocks {
		text, ok := translatableBlockText(block)
		if !ok || seen[text] {
			continue
		}
		seen[text] = true
		texts = append(texts, text)
	}
	if len(texts) == 0 {
		return
	}
	if skipSimplified && core.IsSimplifiedChineseText(strings.Join(texts, "\n")) {
		// The article is already in the target language; leave every paragraph
		// as it stands and spend no provider request on translating it.
		return
	}
	var missing []string
	for _, text := range texts {
		if skipSimplified && core.IsSimplifiedChineseText(text) {
			continue
		}
		if _, ok := w.ai.translations[aiTextKey(promptHash, text)]; !ok {
			missing = append(missing, text)
		}
	}
	if len(missing) == 0 {
		return
	}
	// Fill from the local cache first: a paragraph translated in any earlier
	// article costs no request here.
	cached, stillMissing, err := w.app.Store.GetAITranslations(context.Background(), promptHash, missing)
	if err != nil {
		return
	}
	for i, tr := range cached {
		if tr != "" {
			w.ai.translations[aiTextKey(promptHash, missing[i])] = tr
		}
	}
	_ = stillMissing
	missing = w.collectMissingBlockTexts(promptHash, skipSimplified, blocks)
	if len(missing) == 0 {
		return
	}
	missingHash := hashTexts(missing)
	if state.err != "" && state.failedHash == missingHash {
		return
	}
	state.loading = true
	state.err = ""
	state.failedHash = ""
	for _, text := range missing {
		// Marking as checked keeps the title path from requesting the same
		// paragraph again while the body worker runs.
		if w.ai.titleChecked == nil {
			w.ai.titleChecked = map[string]bool{}
		}
		w.ai.titleChecked[titleKeyFor(promptHash, text)] = true
	}
	client := w.aiClientForWork()
	store := w.aiStore()
	aiStart(func() {
		ctx, cancel := context.WithTimeout(context.Background(), aiRequestTimeout)
		defer cancel()
		out, err := core.TranslateTexts(ctx, client, store, cfg, prompt, missing)
		aiDeliver(func() { w.applyAIBodyTranslation(stateKey, promptHash, missing, missingHash, out, err) })
	})
}

// collectMissingBlockTexts lists the distinct prose paragraphs of blocks that
// are still absent from the translation cache under promptHash.
func (w *Window) collectMissingBlockTexts(promptHash string, skipSimplified bool, blocks []core.ArticleBlock) []string {
	var missing []string
	seen := map[string]bool{}
	for _, block := range blocks {
		text, ok := translatableBlockText(block)
		if !ok || seen[text] {
			continue
		}
		seen[text] = true
		if skipSimplified && core.IsSimplifiedChineseText(text) {
			continue
		}
		if _, ok := w.ai.translations[aiTextKey(promptHash, text)]; !ok {
			missing = append(missing, text)
		}
	}
	return missing
}

func hashTexts(texts []string) string {
	h := sha256.New()
	for _, text := range texts {
		h.Write([]byte(text))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (w *Window) applyAIBodyTranslation(stateKey, promptHash string, pending []string, pendingHash string, out []string, err error) {
	state := w.ai.body[stateKey]
	if state == nil {
		state = &aiBodyState{}
		w.ai.body[stateKey] = state
	}
	state.loading = false
	if err != nil {
		state.err = err.Error()
		state.failedHash = pendingHash
	} else {
		if w.ai.translations == nil {
			w.ai.translations = map[string]string{}
		}
		for i, text := range pending {
			if i < len(out) && strings.TrimSpace(out[i]) != "" {
				w.ai.translations[aiTextKey(promptHash, text)] = out[i]
			}
		}
		state.err = ""
		state.failedHash = ""
	}
	w.invalidateMainWindow()
}

// retryAIBodyTranslation clears the recorded failure so the next frame asks
// the provider for the paragraphs that are still missing.
func (w *Window) retryAIBodyTranslation(kind, id string) {
	if w.ai.body == nil {
		return
	}
	key := aiSourceKey(kind, id) + "\x00" + w.aiCurrentPromptHash()
	if state := w.ai.body[key]; state != nil {
		state.err = ""
		state.failedHash = ""
	}
}

// aiBodyTranslationError returns the body translation failure recorded for
// kind/id under the current prompt, or "".
func (w *Window) aiBodyTranslationError(kind, id string) string {
	promptHash := w.aiCurrentPromptHash()
	if w.ai.body == nil {
		return ""
	}
	if state := w.ai.body[aiSourceKey(kind, id)+"\x00"+promptHash]; state != nil {
		return state.err
	}
	return ""
}
