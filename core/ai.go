package core

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AIProviderID names one of the AI sources the app talks to. All presets are
// OpenAI-compatible chat completion services; only their base URL, key and
// extra headers differ.
type AIProviderID string

const (
	AIProviderOpenCodeGo AIProviderID = "opencode-go"
	AIProviderDeepSeek   AIProviderID = "deepseek"
	AIProviderOpenAI     AIProviderID = "openai"
	AIProviderGemini     AIProviderID = "gemini"
)

const (
	// OpenCode Go and the pay-as-you-go Console don't share a base URL; a Go
	// subscription key is only accepted under the /go prefix. Its OpenAI
	// compatible Chat Completions endpoint translates every Go text model.
	opencodeGoBaseURL = "https://opencode.ai/inference/go"
	opencodeGoPath    = "/openai/v1/chat/completions"
	// The Go gateway lists its models under the same OpenAI-compatible prefix;
	// the bare /models path answers 404 there.
	opencodeGoModelsPath = "/openai/v1/models"
	// DeepSeek's OpenAI-compatible endpoint lives at the API root.
	deepSeekBaseURL    = "https://api.deepseek.com"
	deepSeekPath       = "/chat/completions"
	deepSeekModelsPath = "/models"
	// OpenAI's standard API endpoint.
	openAIBaseURL    = "https://api.openai.com"
	openAIPath       = "/v1/chat/completions"
	openAIModelsPath = "/v1/models"
	// Google Gemini's OpenAI-compatible endpoint.
	geminiBaseURL    = "https://generativelanguage.googleapis.com"
	geminiPath       = "/v1beta/openai/chat/completions"
	geminiModelsPath = "/v1beta/openai/models"

	defaultOpenCodeGoModel = "kimi-k3"
	defaultDeepSeekModel   = "deepseek-chat"
	defaultOpenAIModel     = "gpt-4o-mini"
	defaultGeminiModel     = "gemini-2.5-flash"
)

// Translation display preferences stored in AISettings.TranslationDisplay.
// Empty and unknown values read as bilingual, so older settings files need no
// migration.
const (
	TranslationDisplayBilingual      = "bilingual"
	TranslationDisplayTranslatedOnly = "translated"

	SummaryLengthShort    = "short"
	SummaryLengthMedium   = "medium"
	SummaryLengthDetailed = "detailed"
)

// AISettings is the local AI provider and translation configuration. It lives
// in settings.json beside the YouTube API key and is never part of the synced
// file, logs or fixtures.
type AISettings struct {
	Provider         string `json:"provider,omitempty"`
	OpenCodeGoAPIKey string `json:"openCodeGoApiKey,omitempty"`
	DeepSeekAPIKey   string `json:"deepSeekApiKey,omitempty"`
	OpenAIAPIKey     string `json:"openAiApiKey,omitempty"`
	GeminiAPIKey     string `json:"geminiApiKey,omitempty"`
	// OpenCodeGoModel, DeepSeekModel, OpenAIModel and GeminiModel are the model
	// ids chosen in Settings from each provider's fetched model list. Empty uses
	// DefaultAIModel.
	OpenCodeGoModel string `json:"openCodeGoModel,omitempty"`
	DeepSeekModel   string `json:"deepSeekModel,omitempty"`
	OpenAIModel     string `json:"openAiModel,omitempty"`
	GeminiModel     string `json:"geminiModel,omitempty"`
	// CustomBaseURL optionally overrides the active provider's base URL for
	// self-hosted or proxy OpenAI-compatible gateways.
	CustomBaseURL string `json:"customBaseUrl,omitempty"`
	// TranslationPrompt replaces the built-in technology translator
	// instruction when set; empty uses DefaultTranslationPrompt.
	TranslationPrompt string `json:"translationPrompt,omitempty"`
	// TranslationLanguage names the target language shown in the reader's
	// translation banner and switcher. Empty falls back to
	// DefaultTranslationLanguage.
	TranslationLanguage string `json:"translationLanguage,omitempty"`
	// AutoTranslateTitles turns on automatic title translation for the recent
	// unread titles in a list. Nil means on, the default.
	AutoTranslateTitles *bool `json:"autoTranslateTitles,omitempty"`
	// AutoTranslateBody turns on translating an opened article's body into
	// the translation cache. Nil means on, the default.
	AutoTranslateBody *bool `json:"autoTranslateBody,omitempty"`
	// TranslationDisplay is what the reader shows while the translation
	// switch is on: TranslationDisplayBilingual draws the original with its
	// translation beneath, TranslationDisplayTranslatedOnly draws only the
	// translation. Empty or unknown reads as bilingual, the default.
	TranslationDisplay string `json:"translationDisplay,omitempty"`
	// SummaryEnabled controls automatic AI summary generation. Nil means on,
	// the default. Turning it off only stops auto-generation and keeps cached
	// summaries visible.
	SummaryEnabled *bool `json:"summaryEnabled,omitempty"`
	// SummaryLength is "short", "medium" or "detailed"; empty or unknown reads
	// as "medium", the default.
	SummaryLength string `json:"summaryLength,omitempty"`
	// SummaryPrompt replaces the built-in summary instruction when set; empty
	// uses the built-in summary prompt.
	SummaryPrompt string `json:"summaryPrompt,omitempty"`
}

// SummaryEnabledOn reports whether automatic AI summaries are enabled; an unset
// setting means on.
func (s AISettings) SummaryEnabledOn() bool {
	return s.SummaryEnabled == nil || *s.SummaryEnabled
}

// EffectiveSummaryLength returns "short", "medium" or "detailed", defaulting to
// "medium" for empty or unknown values.
func (s AISettings) EffectiveSummaryLength() string {
	switch s.SummaryLength {
	case SummaryLengthShort:
		return SummaryLengthShort
	case SummaryLengthDetailed:
		return SummaryLengthDetailed
	default:
		return SummaryLengthMedium
	}
}

// EffectiveTranslationLanguage returns the normalized target language label
// for the reader's translation banner, prompt and cache namespace. An empty
// setting falls back to DefaultTranslationLanguage.
func (s AISettings) EffectiveTranslationLanguage() string {
	return NormalizeTranslationLanguage(s.TranslationLanguage)
}

// TranslationOnly reports whether translated paragraphs replace the original
// while translation is on; an unset or unknown preference means bilingual.
func (s AISettings) TranslationOnly() bool {
	return s.TranslationDisplay == TranslationDisplayTranslatedOnly
}

// AutoTranslateTitlesOn reports whether titles are translated automatically;
// an unset setting means on.
func (s AISettings) AutoTranslateTitlesOn() bool {
	return s.AutoTranslateTitles == nil || *s.AutoTranslateTitles
}

// AutoTranslateBodyOn reports whether opening an article starts translating
// its body; an unset setting means on.
func (s AISettings) AutoTranslateBodyOn() bool {
	return s.AutoTranslateBody == nil || *s.AutoTranslateBody
}

// ActiveProvider returns the provider a request goes to. An unset or unknown
// value falls back to OpenCode Go, the first source offered in Settings.
func (s AISettings) ActiveProvider() AIProviderID {
	switch AIProviderID(s.Provider) {
	case AIProviderDeepSeek:
		return AIProviderDeepSeek
	case AIProviderOpenAI:
		return AIProviderOpenAI
	case AIProviderGemini:
		return AIProviderGemini
	default:
		return AIProviderOpenCodeGo
	}
}

// EffectiveProvider returns req's provider when it names one, otherwise the
// configured active provider. An empty explicit provider follows the setting.
func (s AISettings) EffectiveProvider(explicit AIProviderID) AIProviderID {
	if explicit != "" {
		return explicit
	}
	return s.ActiveProvider()
}

// APIKeyFor returns the configured key for provider, trimmed; empty means the
// provider has not been configured yet.
func (s AISettings) APIKeyFor(provider AIProviderID) string {
	switch provider {
	case AIProviderDeepSeek:
		return strings.TrimSpace(s.DeepSeekAPIKey)
	case AIProviderOpenCodeGo:
		return strings.TrimSpace(s.OpenCodeGoAPIKey)
	case AIProviderOpenAI:
		return strings.TrimSpace(s.OpenAIAPIKey)
	case AIProviderGemini:
		return strings.TrimSpace(s.GeminiAPIKey)
	default:
		return ""
	}
}

// Configured reports whether provider has a key stored.
func (s AISettings) Configured(provider AIProviderID) bool {
	return s.APIKeyFor(provider) != ""
}

// ModelFor returns the model id chosen for provider, trimmed; empty means
// DefaultAIModel applies.
func (s AISettings) ModelFor(provider AIProviderID) string {
	switch provider {
	case AIProviderDeepSeek:
		return strings.TrimSpace(s.DeepSeekModel)
	case AIProviderOpenCodeGo:
		return strings.TrimSpace(s.OpenCodeGoModel)
	case AIProviderOpenAI:
		return strings.TrimSpace(s.OpenAIModel)
	case AIProviderGemini:
		return strings.TrimSpace(s.GeminiModel)
	default:
		return ""
	}
}

// ErrAIMissingAPIKey is returned when the selected provider has no key. It
// names the provider only, never a key value.
var ErrAIMissingAPIKey = errors.New("AI provider API key is missing")

// ErrAIUnknownProvider is returned for a provider this build does not know.
var ErrAIUnknownProvider = errors.New("unknown AI provider")

// AIMessage is one chat turn in a request.
type AIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AIChatRequest is the provider-neutral chat request. Provider empty follows
// the active provider in settings; Model empty uses that provider's model from
// settings, then its built-in default.
type AIChatRequest struct {
	Provider    AIProviderID `json:"-"`
	Model       string       `json:"model,omitempty"`
	Messages    []AIMessage  `json:"messages"`
	Temperature *float64     `json:"temperature,omitempty"`
	MaxTokens   int          `json:"max_tokens,omitempty"`
	SessionID   string       `json:"-"`
}

// AIUsage is the token usage the providers report.
type AIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// AIChatResponse is the normalized answer from either provider.
type AIChatResponse struct {
	Provider     AIProviderID
	Model        string
	Content      string
	FinishReason string
	Usage        AIUsage
}

// AIClient sends chat requests to the configured AI provider. It holds no keys:
// each call reads the key from the AISettings handed to it, so switching the
// active provider takes effect on the next request without rebuilding clients.
type AIClient struct {
	client         *http.Client
	openCodeGoBase string
	deepSeekBase   string
	openAIBase     string
	geminiBase     string
	newSessionID   func() string
}

// AIClientOption configures an AIClient.
type AIClientOption func(*AIClient)

// WithAIHTTPClient sets the HTTP client used for AI requests.
func WithAIHTTPClient(client *http.Client) AIClientOption {
	return func(c *AIClient) {
		if client != nil {
			c.client = client
		}
	}
}

// WithAIEndpoint overrides a provider's base URL. It exists for alternate
// deployments and local test servers; the request path for the provider is
// appended to the base.
func WithAIEndpoint(provider AIProviderID, baseURL string) AIClientOption {
	return func(c *AIClient) {
		baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if baseURL == "" {
			return
		}
		switch provider {
		case AIProviderOpenCodeGo:
			c.openCodeGoBase = baseURL
		case AIProviderDeepSeek:
			c.deepSeekBase = baseURL
		case AIProviderOpenAI:
			c.openAIBase = baseURL
		case AIProviderGemini:
			c.geminiBase = baseURL
		}
	}
}

// WithAISessionID sets the session ID generator, used for OpenCode Go's
// required x-opencode-session header.
func WithAISessionID(fn func() string) AIClientOption {
	return func(c *AIClient) {
		if fn != nil {
			c.newSessionID = fn
		}
	}
}

// NewAIClient creates a client with sensible network defaults.
func NewAIClient(opts ...AIClientOption) *AIClient {
	c := &AIClient{
		client:         &http.Client{Timeout: 60 * time.Second},
		openCodeGoBase: opencodeGoBaseURL,
		deepSeekBase:   deepSeekBaseURL,
		openAIBase:     openAIBaseURL,
		geminiBase:     geminiBaseURL,
		newSessionID:   randomAISessionID,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func randomAISessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("ses_%d", time.Now().UnixNano())
	}
	return "ses_" + hex.EncodeToString(b[:])
}

// DefaultAIBaseURL returns the default API base URL for provider.
func DefaultAIBaseURL(provider AIProviderID) string {
	switch provider {
	case AIProviderDeepSeek:
		return deepSeekBaseURL
	case AIProviderOpenAI:
		return openAIBaseURL
	case AIProviderGemini:
		return geminiBaseURL
	default:
		return opencodeGoBaseURL
	}
}

// DefaultAIModel returns the model id used when a request names none.
func DefaultAIModel(provider AIProviderID) string {
	switch provider {
	case AIProviderDeepSeek:
		return defaultDeepSeekModel
	case AIProviderOpenAI:
		return defaultOpenAIModel
	case AIProviderGemini:
		return defaultGeminiModel
	default:
		return defaultOpenCodeGoModel
	}
}

// AIProviderName returns the provider's display name.
func AIProviderName(provider AIProviderID) string {
	switch provider {
	case AIProviderDeepSeek:
		return "DeepSeek"
	case AIProviderOpenAI:
		return "OpenAI"
	case AIProviderGemini:
		return "Gemini"
	default:
		return "OpenCodeGo"
	}
}

func (c *AIClient) baseURL(provider AIProviderID) (string, string, error) {
	switch provider {
	case AIProviderOpenCodeGo:
		return c.openCodeGoBase, opencodeGoPath, nil
	case AIProviderDeepSeek:
		return c.deepSeekBase, deepSeekPath, nil
	case AIProviderOpenAI:
		return c.openAIBase, openAIPath, nil
	case AIProviderGemini:
		return c.geminiBase, geminiPath, nil
	default:
		return "", "", ErrAIUnknownProvider
	}
}

func (c *AIClient) modelsURL(provider AIProviderID) (string, string, error) {
	switch provider {
	case AIProviderOpenCodeGo:
		return c.openCodeGoBase, opencodeGoModelsPath, nil
	case AIProviderDeepSeek:
		return c.deepSeekBase, deepSeekModelsPath, nil
	case AIProviderOpenAI:
		return c.openAIBase, openAIModelsPath, nil
	case AIProviderGemini:
		return c.geminiBase, geminiModelsPath, nil
	default:
		return "", "", ErrAIUnknownProvider
	}
}

// aiModelsResponseBody is the OpenAI-compatible model list. OpenCode Go adds
// human names and a type per entry; its non-chat entries (embedding, decision)
// cannot answer a chat request and are left out.
type aiModelsResponseBody struct {
	Data []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// ListModels returns the chat model ids provider offers through its
// OpenAI-compatible /models endpoint, in the order the provider lists them.
// Provider empty asks the active provider. Errors never include the API key.
func (c *AIClient) ListModels(ctx context.Context, settings AISettings, provider AIProviderID) ([]string, error) {
	if c == nil {
		c = NewAIClient()
	}
	if provider == "" {
		provider = settings.ActiveProvider()
	}
	base, path, err := c.modelsURL(provider)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrAIUnknownProvider, provider)
	}
	if custom := strings.TrimRight(strings.TrimSpace(settings.CustomBaseURL), "/"); custom != "" && provider == settings.ActiveProvider() {
		base = custom
	}
	key := settings.APIKeyFor(provider)
	if key == "" {
		return nil, fmt.Errorf("%w: %s", ErrAIMissingAPIKey, AIProviderName(provider))
	}
	endpoint := strings.TrimRight(base, "/") + path
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build %s models request: %w", AIProviderName(provider), err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+key)

	client := c.client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%s models request failed: %s", AIProviderName(provider), redactAIKey(err.Error(), key))
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if readErr != nil {
		return nil, fmt.Errorf("read %s models response: %s", AIProviderName(provider), redactAIKey(readErr.Error(), key))
	}
	var parsed aiModelsResponseBody
	parseErr := json.Unmarshal(raw, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := ""
		if parseErr == nil && parsed.Error != nil {
			message = strings.TrimSpace(parsed.Error.Message)
		}
		if message == "" {
			message = strings.TrimSpace(string(raw))
		}
		if len(message) > 400 {
			message = message[:400]
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("%s models returned HTTP %d: %s", AIProviderName(provider), resp.StatusCode, redactAIKey(message, key))
	}
	if parseErr != nil {
		return nil, fmt.Errorf("decode %s models response: %s", AIProviderName(provider), redactAIKey(parseErr.Error(), key))
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("%s error: %s", AIProviderName(provider), redactAIKey(parsed.Error.Message, key))
	}
	models := make([]string, 0, len(parsed.Data))
	seen := make(map[string]bool, len(parsed.Data))
	for _, entry := range parsed.Data {
		id := strings.TrimSpace(entry.ID)
		kind := strings.ToLower(strings.TrimSpace(entry.Type))
		if id == "" || (kind != "" && kind != "chat") || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, id)
	}
	return models, nil
}

type aiChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatBody struct {
	Model       string          `json:"model"`
	Messages    []aiChatMessage `json:"messages"`
	Stream      bool            `json:"stream"`
	Temperature *float64        `json:"temperature,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
}

type aiChatResponseBody struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage AIUsage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"`
	} `json:"error"`
}

// Chat sends a chat completion request to the configured or requested provider
// and normalizes its answer. Errors never include the API key.
func (c *AIClient) Chat(ctx context.Context, settings AISettings, req AIChatRequest) (*AIChatResponse, error) {
	if c == nil {
		c = NewAIClient()
	}
	provider := settings.EffectiveProvider(req.Provider)
	base, path, err := c.baseURL(provider)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrAIUnknownProvider, req.Provider)
	}
	if custom := strings.TrimRight(strings.TrimSpace(settings.CustomBaseURL), "/"); custom != "" && provider == settings.ActiveProvider() {
		base = custom
	}
	key := settings.APIKeyFor(provider)
	if key == "" {
		return nil, fmt.Errorf("%w: %s", ErrAIMissingAPIKey, AIProviderName(provider))
	}
	if len(req.Messages) == 0 {
		return nil, errors.New("AI request has no messages")
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = settings.ModelFor(provider)
	}
	if model == "" {
		model = DefaultAIModel(provider)
	}
	body := aiChatBody{
		Model:       model,
		Stream:      false,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	}
	for _, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		if role == "" {
			role = "user"
		}
		body.Messages = append(body.Messages, aiChatMessage{Role: role, Content: m.Content})
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode AI request: %w", err)
	}

	endpoint := strings.TrimRight(base, "/") + path
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build AI request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+key)
	if provider == AIProviderOpenCodeGo {
		session := strings.TrimSpace(req.SessionID)
		if session == "" && c.newSessionID != nil {
			session = c.newSessionID()
		}
		if session != "" {
			// Go subscription requests require a stable session header; Chat
			// Completions have no per-request session field, so it travels here.
			httpReq.Header.Set("x-opencode-session", session)
		}
	}

	client := c.client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%s request failed: %s", AIProviderName(provider), redactAIKey(err.Error(), key))
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if readErr != nil {
		return nil, fmt.Errorf("read %s response: %s", AIProviderName(provider), redactAIKey(readErr.Error(), key))
	}

	var parsed aiChatResponseBody
	parseErr := json.Unmarshal(raw, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := ""
		if parseErr == nil && parsed.Error != nil {
			message = strings.TrimSpace(parsed.Error.Message)
		}
		if message == "" {
			message = strings.TrimSpace(string(raw))
		}
		if len(message) > 400 {
			message = message[:400]
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("%s returned HTTP %d: %s", AIProviderName(provider), resp.StatusCode, redactAIKey(message, key))
	}
	if parseErr != nil {
		return nil, fmt.Errorf("decode %s response: %s", AIProviderName(provider), redactAIKey(parseErr.Error(), key))
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("%s error: %s", AIProviderName(provider), redactAIKey(parsed.Error.Message, key))
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("%s returned no choices", AIProviderName(provider))
	}
	choice := parsed.Choices[0]
	answeredModel := parsed.Model
	if answeredModel == "" {
		answeredModel = model
	}
	return &AIChatResponse{
		Provider:     provider,
		Model:        answeredModel,
		Content:      choice.Message.Content,
		FinishReason: choice.FinishReason,
		Usage:        parsed.Usage,
	}, nil
}

// aiChatStreamChunk is one OpenAI-compatible Server-Sent Events delta payload.
type aiChatStreamChunk struct {
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *AIUsage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// ChatStream sends a streaming chat completion request using Server-Sent Events
// (SSE). Each non-empty text delta is passed to onDelta in order; cancelling
// ctx stops reading immediately and returns ctx.Err(). Errors never include the
// API key.
func (c *AIClient) ChatStream(ctx context.Context, settings AISettings, req AIChatRequest, onDelta func(chunk string)) (*AIChatResponse, error) {
	if c == nil {
		c = NewAIClient()
	}
	provider := settings.EffectiveProvider(req.Provider)
	base, path, err := c.baseURL(provider)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrAIUnknownProvider, req.Provider)
	}
	if custom := strings.TrimRight(strings.TrimSpace(settings.CustomBaseURL), "/"); custom != "" && provider == settings.ActiveProvider() {
		base = custom
	}
	key := settings.APIKeyFor(provider)
	if key == "" {
		return nil, fmt.Errorf("%w: %s", ErrAIMissingAPIKey, AIProviderName(provider))
	}
	if len(req.Messages) == 0 {
		return nil, errors.New("AI request has no messages")
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = settings.ModelFor(provider)
	}
	if model == "" {
		model = DefaultAIModel(provider)
	}
	body := aiChatBody{
		Model:       model,
		Stream:      true,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	}
	for _, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		if role == "" {
			role = "user"
		}
		body.Messages = append(body.Messages, aiChatMessage{Role: role, Content: m.Content})
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode AI request: %w", err)
	}

	endpoint := strings.TrimRight(base, "/") + path
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build AI request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+key)
	if provider == AIProviderOpenCodeGo {
		session := strings.TrimSpace(req.SessionID)
		if session == "" && c.newSessionID != nil {
			session = c.newSessionID()
		}
		if session != "" {
			httpReq.Header.Set("x-opencode-session", session)
		}
	}

	baseClient := c.client
	if baseClient == nil {
		baseClient = http.DefaultClient
	}
	// Clone without Client.Timeout so long SSE responses are bounded by ctx
	// rather than cut off mid-stream at 60s.
	client := &http.Client{
		Transport:     baseClient.Transport,
		CheckRedirect: baseClient.CheckRedirect,
		Jar:           baseClient.Jar,
		Timeout:       0,
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s stream request failed: %s", AIProviderName(provider), redactAIKey(err.Error(), key))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		message := strings.TrimSpace(string(raw))
		if len(message) > 400 {
			message = message[:400]
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("%s stream returned HTTP %d: %s", AIProviderName(provider), resp.StatusCode, redactAIKey(message, key))
	}

	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		if err != nil {
			return nil, fmt.Errorf("read AI response: %w", err)
		}
		var parsed struct {
			Model   string `json:"model"`
			Choices []struct {
				Message      aiChatMessage `json:"message"`
				FinishReason string        `json:"finish_reason"`
			} `json:"choices"`
			Usage AIUsage `json:"usage"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("decode AI response: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return nil, errors.New("AI response has no choices")
		}
		text := parsed.Choices[0].Message.Content
		if onDelta != nil && text != "" {
			onDelta(text)
		}
		answeredModel := model
		if parsed.Model != "" {
			answeredModel = parsed.Model
		}
		return &AIChatResponse{
			Content:      text,
			Model:        answeredModel,
			FinishReason: parsed.Choices[0].FinishReason,
			Usage:        parsed.Usage,
		}, nil
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var content strings.Builder
	answeredModel := model
	finishReason := ""
	var usage AIUsage

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk aiChatStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return nil, fmt.Errorf("%s stream error: %s", AIProviderName(provider), redactAIKey(chunk.Error.Message, key))
		}
		if chunk.Model != "" {
			answeredModel = chunk.Model
		}
		if chunk.Usage != nil {
			usage = *chunk.Usage
		}
		if len(chunk.Choices) > 0 {
			ch := chunk.Choices[0]
			if ch.FinishReason != "" {
				finishReason = ch.FinishReason
			}
			if ch.Delta.Content != "" {
				content.WriteString(ch.Delta.Content)
				if onDelta != nil {
					onDelta(ch.Delta.Content)
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s stream: %s", AIProviderName(provider), redactAIKey(err.Error(), key))
	}

	return &AIChatResponse{
		Provider:     provider,
		Model:        answeredModel,
		Content:      content.String(),
		FinishReason: finishReason,
		Usage:        usage,
	}, nil
}

// redactAIKey removes a key value from any text that could reach a log or the
// interface. Provider error bodies occasionally echo the rejected credential.
func redactAIKey(text, key string) string {
	if key == "" {
		return text
	}
	return strings.ReplaceAll(text, key, "[redacted]")
}
