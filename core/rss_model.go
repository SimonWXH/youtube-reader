package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// BlockType identifies the structured content element type in an article.
type BlockType string

const (
	BlockHeading    BlockType = "heading"
	BlockParagraph  BlockType = "paragraph"
	BlockBlockquote BlockType = "blockquote"
	BlockCode       BlockType = "code"
	BlockImage      BlockType = "image"
	BlockLink       BlockType = "link"
	BlockList       BlockType = "list"
)

// ArticleBlock represents a structured block of content within an article,
// used for native reading view rendering and paragraph-level note anchoring.
type ArticleBlock struct {
	Type     BlockType `json:"type"`
	Text     string    `json:"text,omitempty"`
	HTML     string    `json:"html,omitempty"`
	URL      string    `json:"url,omitempty"`      // Image src or link href
	Alt      string    `json:"alt,omitempty"`      // Image alt text
	Caption  string    `json:"caption,omitempty"`  // Image caption
	Level    int       `json:"level,omitempty"`    // Heading level (1-6)
	Language string    `json:"language,omitempty"` // Code block language
	Hash     string    `json:"hash,omitempty"`     // Stable content hash for paragraph notes
}

// RSSFeed represents an RSS/Atom/JSON Feed subscription source.
// It is completely decoupled from YouTube Channel records.
type RSSFeed struct {
	ID                  string   `json:"id"`                            // Stable global ID: "feed:" + sha256(canonicalURL)[:16]
	FeedURL             string   `json:"feedUrl"`                       // Feed XML/JSON URL
	SiteURL             string   `json:"siteUrl,omitempty"`             // Site home URL
	Title               string   `json:"title"`                         // Fetched title
	CustomTitle         string   `json:"customTitle,omitempty"`         // User custom title
	GroupIDs            []string `json:"groupIds,omitempty"`            // Belonging group IDs
	AvatarURL           string   `json:"avatarUrl,omitempty"`           // Favicon / feed avatar
	ETag                string   `json:"etag,omitempty"`                // HTTP conditional request ETag
	LastModified        string   `json:"lastModified,omitempty"`        // HTTP conditional request Last-Modified
	LastFetchedAt       int64    `json:"lastFetchedAt,omitempty"`       // Last fetch timestamp (msec)
	FailureCount        int      `json:"failureCount,omitempty"`        // Consecutive failures
	LastError           string   `json:"lastError,omitempty"`           // Last error message
	LastErrorAt         int64    `json:"lastErrorAt,omitempty"`         // Last error timestamp (msec)
	RefreshIntervalMins int      `json:"refreshIntervalMins,omitempty"` // Refresh interval in minutes (default 30)
	// FetchFullText is the feed's answer to whether opening one of its
	// articles fetches the whole article. Nil means no answer has been
	// stored, which is the default: fetch it.
	FetchFullText *bool `json:"fetchFullText,omitempty"`
	UpdatedAt     int64 `json:"updatedAt"`           // Millisecond timestamp
	Deleted       bool  `json:"deleted,omitempty"`   // Tombstone flag for deletion propagation
	DeletedAt     int64 `json:"deletedAt,omitempty"` // Deletion millisecond timestamp
}

// AutoFetchFullText reports whether opening one of the feed's articles starts
// its full-text fetch. Every feed starts that way until the reader turns it off.
func (f RSSFeed) AutoFetchFullText() bool {
	return f.FetchFullText == nil || *f.FetchFullText
}

// DisplayName returns the user-chosen title if available, falling back to feed title or URL.
func (f RSSFeed) DisplayName() string {
	if f.CustomTitle != "" {
		return f.CustomTitle
	}
	if f.Title != "" {
		return f.Title
	}
	return f.FeedURL
}

// SubscriptionRecord returns the feed's record in the sync file's rss.feeds
// list: the stable feed id, the title the reader shows, the feed URL, and the
// record's own last-change stamp with its tombstone. That is what a peer needs
// to fetch the feed itself. The HTTP validators, fetch timestamps and error
// state stay on the device that fetched the feed, so a peer's copy of the list
// never carries another device's fetch bookkeeping.
func (f RSSFeed) SubscriptionRecord() RSSFeed {
	return RSSFeed{
		ID:        f.ID,
		FeedURL:   f.FeedURL,
		Title:     f.DisplayName(),
		UpdatedAt: f.UpdatedAt,
		Deleted:   f.Deleted,
		DeletedAt: f.DeletedAt,
	}
}

// RSSGroup represents a folder / category grouping RSS subscription feeds.
// It is completely decoupled from YouTube ChannelGroup records.
type RSSGroup struct {
	ID        string   `json:"id"`                  // Stable group ID, e.g. "rss-group-" + id
	Name      string   `json:"name"`                // Group name
	FeedIDs   []string `json:"feedIds,omitempty"`   // Feeds assigned to this group
	SortOrder int      `json:"sortOrder,omitempty"` // User-specified sort order
	UpdatedAt int64    `json:"updatedAt"`           // Millisecond timestamp
	Deleted   bool     `json:"deleted,omitempty"`   // Tombstone flag
	DeletedAt int64    `json:"deletedAt,omitempty"` // Deletion millisecond timestamp
}

// RSSArticle represents an article fetched from an RSS feed.
// It is stored exclusively in the local SQLite database.
//
// CRITICAL SYNCHRONIZATION BARRIER:
// Full article content (ContentHTML, Snippet, Blocks) MUST NEVER be placed into
// cross-device synchronization payloads (such as sync.json). Full text is kept
// local to each device. Cross-platform clients (e.g. Android) fetch content
// directly from the feed source and store it in their own local SQLite databases.
type RSSArticle struct {
	ID          string `json:"id"`               // Stable global ID: "art:" + feedID + ":" + sha256(dedupKey)[:16]
	FeedID      string `json:"feedId"`           // Associated feed ID
	Title       string `json:"title"`            // Article title
	Link        string `json:"link"`             // Web link
	GUID        string `json:"guid,omitempty"`   // Item GUID / ID from feed
	Author      string `json:"author,omitempty"` // Author name
	PublishedAt string `json:"publishedAt"`      // ISO8601 published date
	Snippet     string `json:"snippet"`          // 2-line plain-text snippet for list views
	ContentHTML string `json:"contentHtml"`      // Full HTML content (local SQLite only)
	// FeedContentHTML is the body the feed itself delivered, kept beside the
	// extracted full text so the reader can show either. It is empty for an
	// article the feed never supplied a body for, and for rows written before
	// this was kept: the reader falls back to the summary there. Local SQLite
	// only, and never loaded by the list queries.
	FeedContentHTML string `json:"feedContentHtml,omitempty"`
	// RenderedHTML is the sanitised article body prepared for the reader view,
	// persisted so an article opens offline. RenderedSource says whether it
	// came from the feed ("feed") or an extraction ("extracted").
	RenderedHTML     string         `json:"renderedHtml,omitempty"`
	RenderedSource   string         `json:"renderedSource,omitempty"`
	BaseURL          string         `json:"baseUrl,omitempty"`
	TemplateVersion  string         `json:"templateVersion,omitempty"`
	ExtractorVersion string         `json:"extractorVersion,omitempty"`
	IsFullText       bool           `json:"isFullText"`          // True if full text was extracted; false if degraded to summary
	HeroImage        string         `json:"heroImage,omitempty"` // Hero/lead image URL
	Blocks           []ArticleBlock `json:"blocks,omitempty"`    // Structured blocks for native reading view
	Read             bool           `json:"read"`                // Local read state
	ReadAt           int64          `json:"readAt,omitempty"`    // Timestamp when marked read (msec)
	Starred          bool           `json:"starred"`             // Local star / favorite state
	StarredAt        int64          `json:"starredAt,omitempty"` // Timestamp when starred (msec)
	UpdatedAt        int64          `json:"updatedAt"`           // Millisecond timestamp
}

// RSSArticleExtraction is one article's full-text extraction, kept locally
// beside the article. It never replaces the feed's body, plain text or
// summary: those stay exactly as the feed delivered them, so the reader can
// always show the original, and an article still opens offline when the page
// cannot be fetched again. This record is local SQLite data only, never part
// of the sync payload.
type RSSArticleExtraction struct {
	ArticleID        string `json:"articleId"`
	SanitizedHTML    string `json:"sanitizedHtml,omitempty"`
	Title            string `json:"title,omitempty"`
	Author           string `json:"author,omitempty"`
	DatePublished    string `json:"datePublished,omitempty"`
	Dek              string `json:"dek,omitempty"`
	LeadImageURL     string `json:"leadImageUrl,omitempty"`
	Excerpt          string `json:"excerpt,omitempty"`
	WordCount        int    `json:"wordCount,omitempty"`
	Direction        string `json:"direction,omitempty"`
	ExtractorName    string `json:"extractorName,omitempty"`
	ExtractorVersion string `json:"extractorVersion,omitempty"`
	FetchedAt        int64  `json:"fetchedAt,omitempty"`
	ContentHash      string `json:"contentHash,omitempty"`
	ErrorKind        string `json:"errorKind,omitempty"`
	RetryAfterAt     int64  `json:"retryAfterAt,omitempty"`
	BaseURL          string `json:"baseUrl,omitempty"`
}

// Succeeded reports whether the extraction holds a body the reader can show.
// A failed attempt keeps its metadata (error kind and retry time) without
// replacing the body already on screen.
func (e RSSArticleExtraction) Succeeded() bool {
	return e.ErrorKind == "" && strings.TrimSpace(e.SanitizedHTML) != ""
}

// NewRSSArticleExtraction copies the page reader's result into the record the
// store keeps. The content hash fingerprints the sanitized body, so a later
// fetch can tell whether the page changed without loading the old body.
func NewRSSArticleExtraction(articleID string, page ExtractedArticle, sanitizedHTML string, fetchedAt int64, errorKind string, retryAfterAt int64) RSSArticleExtraction {
	record := RSSArticleExtraction{
		ArticleID:        articleID,
		SanitizedHTML:    sanitizedHTML,
		Title:            page.Title,
		Author:           page.Author,
		DatePublished:    page.DatePublished,
		Dek:              page.Dek,
		LeadImageURL:     page.LeadImageURL,
		Excerpt:          page.Excerpt,
		WordCount:        page.WordCount,
		Direction:        page.Direction,
		ExtractorName:    page.ExtractorName,
		ExtractorVersion: page.ExtractorVersion,
		FetchedAt:        fetchedAt,
		ErrorKind:        errorKind,
		RetryAfterAt:     retryAfterAt,
		BaseURL:          page.URL,
	}
	if sanitizedHTML != "" {
		record.ContentHash = fmt.Sprintf("%x", sha256.Sum256([]byte(sanitizedHTML)))
	}
	return record
}

// RSSReadRecord holds cross-device read status for an article.
type RSSReadRecord struct {
	ArticleID string `json:"articleId,omitempty"`
	DeviceID  string `json:"deviceId,omitempty"`
	Read      bool   `json:"read,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

// RSSFavoriteRecord holds cross-device star/favorite status for an article.
type RSSFavoriteRecord struct {
	ArticleID   string `json:"articleId"`
	FavoritedAt int64  `json:"favoritedAt"`
	UpdatedAt   int64  `json:"updatedAt"`
	Deleted     bool   `json:"deleted,omitempty"`
	DeletedAt   int64  `json:"deletedAt,omitempty"`
}

// ArticleNoteRecord holds paragraph-level notes or annotations on an article.
type ArticleNoteRecord struct {
	ID             string `json:"id"`
	ArticleID      string `json:"articleId"`
	ParagraphIndex int    `json:"paragraphIndex"`
	ParagraphHash  string `json:"paragraphHash,omitempty"` // Hash of paragraph text for resilient anchoring
	SelectedText   string `json:"selectedText,omitempty"`
	NoteText       string `json:"noteText"`
	UpdatedAt      int64  `json:"updatedAt"`
	Deleted        bool   `json:"deleted,omitempty"`
	DeletedAt      int64  `json:"deletedAt,omitempty"`
}

// ======================================================================================
// SYNC ARCHITECTURE & METADATA DECOUPLING (同步分层与正文解耦)
// ======================================================================================
// RSSSyncState represents the lightweight synchronization payload shared across devices
// (macOS and future Android clients via Syncthing or cloud storage).
//
// CORE CONSTRAINTS:
//  1. Only lightweight metadata (feed configurations, group memberships, read state vectors,
//     favorites, and article notes) may be serialized into this synchronization payload.
//  2. ARTICLE FULL TEXT (HTML, snippets, and parsed blocks) MUST NEVER BE WRITTEN TO SYNC DATA.
//     Article bodies live strictly in each device's local SQLite store.
//  3. When Device A subscribes to a feed or marks an article as read, Device B receives
//     the updated metadata. Device B's own background fetch engine independently retrieves
//     the feed and articles from the web, populating its local SQLite database.
//  4. This separation ensures sync files stay tiny (kilobytes, not dozens of megabytes),
//     prevents Syncthing write conflicts, eliminates OOM risks on mobile, and guarantees
//     fast, smooth cross-platform sync.
type RSSSyncState struct {
	SchemaVersion int                                 `json:"schemaVersion"`
	DeviceID      string                              `json:"deviceId"`
	UpdatedAt     int64                               `json:"updatedAt"`
	Feeds         map[string]RSSFeed                  `json:"feeds,omitempty"`
	Groups        map[string]RSSGroup                 `json:"groups,omitempty"`
	ReadStates    map[string]map[string]RSSReadRecord `json:"readStates"`          // articleID -> deviceID -> record
	Favorites     map[string]RSSFavoriteRecord        `json:"favorites,omitempty"` // articleID -> record
	Notes         map[string]ArticleNoteRecord        `json:"notes,omitempty"`     // noteID -> record
}

// NewRSSSyncState initializes an empty RSSSyncState for the specified device ID.
func NewRSSSyncState(deviceID string) RSSSyncState {
	return RSSSyncState{
		SchemaVersion: 1,
		DeviceID:      deviceID,
		UpdatedAt:     time.Now().UnixMilli(),
		Feeds:         make(map[string]RSSFeed),
		Groups:        make(map[string]RSSGroup),
		ReadStates:    make(map[string]map[string]RSSReadRecord),
		Favorites:     make(map[string]RSSFavoriteRecord),
		Notes:         make(map[string]ArticleNoteRecord),
	}
}

// Normalize ensures map fields are initialized and valid.
func (s *RSSSyncState) Normalize() {
	if s.SchemaVersion == 0 {
		s.SchemaVersion = 1
	}
	if s.Feeds == nil {
		s.Feeds = make(map[string]RSSFeed)
	}
	if s.Groups == nil {
		s.Groups = make(map[string]RSSGroup)
	}
	if s.ReadStates == nil {
		s.ReadStates = make(map[string]map[string]RSSReadRecord)
	}
	if s.Favorites == nil {
		s.Favorites = make(map[string]RSSFavoriteRecord)
	}
	if s.Notes == nil {
		s.Notes = make(map[string]ArticleNoteRecord)
	}
}

// Clone returns a snapshot of the sync payload whose maps are independent of
// s. cloneSyncState takes it for the refresh snapshot and the channel
// rollback, both of which hold a state while the live one keeps changing.
func (s *RSSSyncState) Clone() *RSSSyncState {
	if s == nil {
		return nil
	}
	cloned := *s
	cloned.Feeds = make(map[string]RSSFeed, len(s.Feeds))
	for id, feed := range s.Feeds {
		cloned.Feeds[id] = feed
	}
	cloned.Groups = make(map[string]RSSGroup, len(s.Groups))
	for id, group := range s.Groups {
		copyGroup := group
		copyGroup.FeedIDs = append([]string(nil), group.FeedIDs...)
		cloned.Groups[id] = copyGroup
	}
	cloned.ReadStates = make(map[string]map[string]RSSReadRecord, len(s.ReadStates))
	for articleID, byDevice := range s.ReadStates {
		inner := make(map[string]RSSReadRecord, len(byDevice))
		for deviceID, record := range byDevice {
			inner[deviceID] = record
		}
		cloned.ReadStates[articleID] = inner
	}
	cloned.Favorites = make(map[string]RSSFavoriteRecord, len(s.Favorites))
	for id, favorite := range s.Favorites {
		cloned.Favorites[id] = favorite
	}
	cloned.Notes = make(map[string]ArticleNoteRecord, len(s.Notes))
	for id, note := range s.Notes {
		cloned.Notes[id] = note
	}
	return &cloned
}

// absorbRSSReads unions src's read records into dst, keeping every device's
// record monotonic: once read, no later record takes it back.
func absorbRSSReads(dst, src map[string]map[string]RSSReadRecord) {
	for articleID, byDevice := range src {
		records := dst[articleID]
		if records == nil {
			records = make(map[string]RSSReadRecord, len(byDevice))
			dst[articleID] = records
		}
		for deviceID, record := range byDevice {
			old, exists := records[deviceID]
			if !exists || (record.Read && !old.Read) || (record.Read == old.Read && record.UpdatedAt >= old.UpdatedAt) {
				records[deviceID] = record
			}
		}
	}
}

// PublishRead marks one article read under this state's device id using the
// timestamp the local store already holds for it. The record is never
// downgraded: a read already present with a newer (or equal) timestamp wins,
// and a read already present stays read even when the published timestamp is
// older. This makes a second publish a no-op.
func (s *RSSSyncState) PublishRead(articleID string, readAt int64) {
	if articleID == "" {
		return
	}
	s.Normalize()
	if readAt == 0 {
		readAt = time.Now().UnixMilli()
	}
	if s.ReadStates[articleID] == nil {
		s.ReadStates[articleID] = make(map[string]RSSReadRecord)
	}
	deviceID := s.DeviceID
	if deviceID == "" {
		deviceID = "local"
	}
	old, exists := s.ReadStates[articleID][deviceID]
	rec := RSSReadRecord{
		Read:      true,
		UpdatedAt: readAt,
	}
	if exists && old.Read {
		if old.UpdatedAt > readAt {
			rec.UpdatedAt = old.UpdatedAt
		}
	}
	s.ReadStates[articleID][deviceID] = rec
	if rec.UpdatedAt > s.UpdatedAt {
		s.UpdatedAt = rec.UpdatedAt
	}
}

// IsRead reports whether the given article has been marked read on any device.
func (s *RSSSyncState) IsRead(articleID string) bool {
	for _, rec := range s.ReadStates[articleID] {
		if rec.Read {
			return true
		}
	}
	return false
}

// MarkReads records a batch of articles in one map growth, so a bulk read of a
// large feed does not rehash the read vector once per article. The article and
// device IDs live in the map keys, so the serialized record only needs the read
// flag and its timestamp.
func (s *RSSSyncState) MarkReads(articleIDs []string, now int64) {
	if len(articleIDs) == 0 {
		return
	}
	s.Normalize()
	grown := make(map[string]map[string]RSSReadRecord, len(s.ReadStates)+len(articleIDs))
	for id, records := range s.ReadStates {
		grown[id] = records
	}
	s.ReadStates = grown
	for _, id := range articleIDs {
		s.markRead(id, now)
	}
	if now > s.UpdatedAt {
		s.UpdatedAt = now
	}
}

func (s *RSSSyncState) markRead(articleID string, now int64) {
	s.Normalize()
	if s.ReadStates[articleID] == nil {
		s.ReadStates[articleID] = make(map[string]RSSReadRecord)
	}
	s.ReadStates[articleID][s.DeviceID] = RSSReadRecord{
		Read:      true,
		UpdatedAt: now,
	}
}

// SetFavorite marks or unmarks an article as favorite. An unstar writes a
// tombstone with its own stamp, so a peer's older copy cannot revive it.
func (s *RSSSyncState) SetFavorite(articleID string, favorite bool, now int64) {
	s.Normalize()
	if !favorite {
		s.Favorites[articleID] = RSSFavoriteRecord{
			ArticleID: articleID,
			UpdatedAt: now,
			Deleted:   true,
			DeletedAt: now,
		}
	} else {
		if old, exists := s.Favorites[articleID]; exists && old.Deleted && old.UpdatedAt >= now {
			return
		}
		favAt := now
		if old, exists := s.Favorites[articleID]; exists && old.FavoritedAt != 0 {
			favAt = old.FavoritedAt
		}
		s.Favorites[articleID] = RSSFavoriteRecord{
			ArticleID:   articleID,
			FavoritedAt: favAt,
			UpdatedAt:   now,
			Deleted:     false,
		}
	}
	if now > s.UpdatedAt {
		s.UpdatedAt = now
	}
}

// MergeRSSSync merges multiple RSSSyncState instances using Last-Write-Wins (LWW)
// and monotonic absorption for read records.
func MergeRSSSync(states ...RSSSyncState) RSSSyncState {
	var merged RSSSyncState
	var primaryDevice string
	initialized := false

	for _, s := range states {
		s.Normalize()
		if !initialized {
			primaryDevice = s.DeviceID
			merged = NewRSSSyncState(primaryDevice)
			initialized = true
		}
		if s.UpdatedAt > merged.UpdatedAt {
			merged.UpdatedAt = s.UpdatedAt
		}

		// Merge Feeds (LWW with tombstone awareness)
		merged.MergeFeeds(&s)

		// Merge Groups (LWW with tombstone awareness)
		for id, grp := range s.Groups {
			old, exists := merged.Groups[id]
			if !exists || grp.UpdatedAt >= old.UpdatedAt {
				merged.Groups[id] = grp
			}
		}

		// Merge ReadStates (monotonic absorption: once read, stays read)
		absorbRSSReads(merged.ReadStates, s.ReadStates)

		// Merge Favorites (LWW with tombstone awareness)
		for artID, fav := range s.Favorites {
			old, exists := merged.Favorites[artID]
			if !exists || favoriteRecordWins(fav, old) {
				merged.Favorites[artID] = fav
			}
		}

		// Merge Notes (LWW with tombstone awareness)
		for noteID, note := range s.Notes {
			old, exists := merged.Notes[noteID]
			if !exists || note.UpdatedAt >= old.UpdatedAt {
				merged.Notes[noteID] = note
			}
		}
	}

	if primaryDevice == "" {
		primaryDevice = "local"
	}
	merged.DeviceID = primaryDevice
	return merged
}

// favoriteRecordWins resolves two copies of one article's star. The newer
// stamp wins, and a tombstone wins a tie so an unstar is never undone by a
// simultaneously written live copy.
func favoriteRecordWins(incoming, existing RSSFavoriteRecord) bool {
	if incoming.UpdatedAt != existing.UpdatedAt {
		return incoming.UpdatedAt > existing.UpdatedAt
	}
	return incoming.Deleted && !existing.Deleted
}

// feedRecordWins reports whether incoming should replace existing in the
// published subscription list: the record with the newer stamp wins, and on an
// equal stamp the tombstone wins, so an unsubscribe is never undone by a copy
// of the same age.
func feedRecordWins(incoming, existing RSSFeed) bool {
	if incoming.UpdatedAt != existing.UpdatedAt {
		return incoming.UpdatedAt > existing.UpdatedAt
	}
	return incoming.Deleted && !existing.Deleted
}

// PublishSubscriptions records this device's subscriptions, live feeds and
// their tombstones alike, as the record the sync file's rss.feeds list carries
// for each. It is a union: a feed a peer published that this device does not
// subscribe stays as it is, and a record already in the list is only replaced
// by a newer one, so a device that republishes an unchanged list can never
// outvote another device's unsubscribe. It reports whether it wrote anything.
func (s *RSSSyncState) PublishSubscriptions(feeds []RSSFeed) bool {
	s.Normalize()
	changed := false
	for _, feed := range feeds {
		rec := feed.SubscriptionRecord()
		if rec.ID == "" {
			continue
		}
		if old, exists := s.Feeds[rec.ID]; exists && !feedRecordWins(rec, old) {
			continue
		}
		s.Feeds[rec.ID] = rec
		changed = true
	}
	return changed
}

// MergeFeeds unions another state's published subscription list into s. A feed
// either side names survives, and the newer record wins, so a tombstone (an
// unsubscribe) stands unless a record newer than it arrives. Merging never
// drops a feed the other list does not know, which is what keeps a save from
// replacing a peer's subscriptions with this device's own.
func (s *RSSSyncState) MergeFeeds(other *RSSSyncState) {
	if s == nil || other == nil {
		return
	}
	s.Normalize()
	for id, feed := range other.Feeds {
		if id == "" {
			continue
		}
		if old, exists := s.Feeds[id]; exists && !feedRecordWins(feed, old) {
			continue
		}
		s.Feeds[id] = feed
	}
}

// ======================================================================================
// IDENTIFIERS & NORMALIZATION HELPERS
// ======================================================================================

// CanonicalURL normalizes a URL by trimming whitespace, prepending a default https://
// scheme when missing, lowercasing scheme and host, removing default ports, removing
// trailing slashes, stripping tracking query parameters, and discarding fragments.
func CanonicalURL(rawURL string) string {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	} else if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	// Strip default ports
	if parsed.Scheme == "http" && strings.HasSuffix(parsed.Host, ":80") {
		parsed.Host = strings.TrimSuffix(parsed.Host, ":80")
	} else if parsed.Scheme == "https" && strings.HasSuffix(parsed.Host, ":443") {
		parsed.Host = strings.TrimSuffix(parsed.Host, ":443")
	}
	// Normalize path trailing slash
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	// Strip common marketing / tracking query parameters
	if parsed.RawQuery != "" {
		values := parsed.Query()
		for key := range values {
			k := strings.ToLower(key)
			if strings.HasPrefix(k, "utm_") || k == "fbclid" || k == "gclid" || k == "msclkid" {
				values.Del(key)
			}
		}
		parsed.RawQuery = values.Encode()
	}
	parsed.Fragment = ""
	return parsed.String()
}

// resolveAssetURL resolves a relative asset reference (e.g. an image src) against base.
// Absolute references and empty inputs are returned unchanged.
func resolveAssetURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || base == "" {
		return ref
	}
	parsedRef, err := url.Parse(ref)
	if err != nil || parsedRef.IsAbs() {
		return ref
	}
	parsedBase, err := url.Parse(base)
	if err != nil || parsedBase.Scheme == "" {
		return ref
	}
	return parsedBase.ResolveReference(parsedRef).String()
}

// FeedID produces a deterministic, collision-resistant feed identifier from a canonical feed URL.
// Example: "feed:a1b2c3d4e5f60718"
func FeedID(canonicalFeedURL string) string {
	h := sha256.Sum256([]byte(canonicalFeedURL))
	return fmt.Sprintf("feed:%x", h[:8])
}

// ArticleDeduplicationKey determines the primary deduplication key for an item,
// prioritizing the feed's unique GUID, falling back to canonical Link, then Title.
func ArticleDeduplicationKey(guid, link, title string) string {
	g := strings.TrimSpace(guid)
	if g != "" {
		return g
	}
	l := strings.TrimSpace(link)
	if l != "" {
		return CanonicalURL(l)
	}
	t := strings.TrimSpace(title)
	if t != "" {
		return t
	}
	return "empty"
}

// ArticleID generates a deterministic, stable global identifier for an article.
// Example: "art:feed:a1b2c3d4e5f60718:9f8e7d6c5b4a3210"
func ArticleID(feedID, dedupKey string) string {
	h := sha256.Sum256([]byte(dedupKey))
	return fmt.Sprintf("art:%s:%x", feedID, h[:8])
}

// ParagraphHash generates a short content hash for an ArticleBlock to anchor notes.
func ParagraphHash(blockType BlockType, text, u string) string {
	h := sha256.Sum256([]byte(string(blockType) + ":" + strings.TrimSpace(text) + ":" + strings.TrimSpace(u)))
	return fmt.Sprintf("%x", h[:8])
}

// ParseBlocksJSON deserializes JSON-encoded blocks.
func ParseBlocksJSON(raw string) []ArticleBlock {
	if raw == "" || raw == "[]" {
		return nil
	}
	var blocks []ArticleBlock
	if err := json.Unmarshal([]byte(raw), &blocks); err != nil {
		return nil
	}
	return blocks
}

// EncodeBlocksJSON serializes blocks into a JSON string.
func EncodeBlocksJSON(blocks []ArticleBlock) string {
	if len(blocks) == 0 {
		return ""
	}
	data, err := json.Marshal(blocks)
	if err != nil {
		return ""
	}
	return string(data)
}
