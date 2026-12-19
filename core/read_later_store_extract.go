package core

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// SaveReadLaterExtraction keeps one saved page's extraction result. When the
// extraction succeeded the sanitized body and its structured blocks are stored
// so the page opens offline; a failed attempt keeps its error kind, URL and
// title without a body, and can be overwritten by a retry.
func (s *Store) SaveReadLaterExtraction(ctx context.Context, e ReadLaterExtraction) error {
	if e.ItemID == "" {
		return fmt.Errorf("an extraction needs an item id")
	}
	if _, err := s.db.Execute(ctx, `CREATE TABLE IF NOT EXISTS read_later_extractions (
		item_id TEXT PRIMARY KEY,
		url TEXT,
		title TEXT,
		sanitized_html TEXT,
		blocks_json TEXT,
		base_url TEXT,
		author TEXT,
		date_published TEXT,
		dek TEXT,
		lead_image_url TEXT,
		excerpt TEXT,
		word_count INTEGER NOT NULL DEFAULT 0,
		direction TEXT,
		extractor_name TEXT,
		extractor_version TEXT,
		fetched_at INTEGER NOT NULL DEFAULT 0,
		content_hash TEXT,
		error_kind TEXT,
		retry_after_at INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return err
	}
	blocksJSON := ""
	if len(e.Blocks) == 0 && strings.TrimSpace(e.SanitizedHTML) != "" {
		e.Blocks = ParseHTMLBlocksWithBase(e.SanitizedHTML, e.BaseURL)
	}
	if len(e.Blocks) > 0 {
		blocksJSON = EncodeBlocksJSON(e.Blocks)
	}
	if e.BaseURL == "" {
		e.BaseURL = e.URL
	}
	_, err := s.db.Execute(ctx, `INSERT INTO read_later_extractions(
		item_id, url, title, sanitized_html, blocks_json, base_url, author, date_published,
		dek, lead_image_url, excerpt, word_count, direction, extractor_name, extractor_version,
		fetched_at, content_hash, error_kind, retry_after_at
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(item_id) DO UPDATE SET
		url=COALESCE(NULLIF(excluded.url, ''), read_later_extractions.url),
		title=COALESCE(NULLIF(excluded.title, ''), read_later_extractions.title),
		sanitized_html=excluded.sanitized_html,
		blocks_json=excluded.blocks_json,
		base_url=COALESCE(NULLIF(excluded.base_url, ''), read_later_extractions.base_url),
		author=excluded.author,
		date_published=excluded.date_published,
		dek=excluded.dek,
		lead_image_url=excluded.lead_image_url,
		excerpt=excluded.excerpt,
		word_count=excluded.word_count,
		direction=excluded.direction,
		extractor_name=excluded.extractor_name,
		extractor_version=excluded.extractor_version,
		fetched_at=excluded.fetched_at,
		content_hash=excluded.content_hash,
		error_kind=excluded.error_kind,
		retry_after_at=excluded.retry_after_at`,
		e.ItemID, e.URL, e.Title, e.SanitizedHTML, blocksJSON, e.BaseURL, e.Author, e.DatePublished,
		e.Dek, e.LeadImageURL, e.Excerpt, e.WordCount, e.Direction, e.ExtractorName, e.ExtractorVersion,
		e.FetchedAt, e.ContentHash, e.ErrorKind, e.RetryAfterAt)
	return err
}

// GetReadLaterExtraction returns the extraction kept for itemID, or nil.
func (s *Store) GetReadLaterExtraction(ctx context.Context, itemID string) (*ReadLaterExtraction, error) {
	if itemID == "" {
		return nil, nil
	}
	rows, err := s.db.Query(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='read_later_extractions'`)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	rows, err = s.db.Query(ctx, `SELECT item_id, url, title, sanitized_html, blocks_json, base_url, author,
		date_published, dek, lead_image_url, excerpt, word_count, direction, extractor_name,
		extractor_version, fetched_at, content_hash, error_kind, retry_after_at
	FROM read_later_extractions WHERE item_id = ?`, itemID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	return rowToReadLaterExtraction(rows.Values[0]), nil
}

func rowToReadLaterExtraction(r []any) *ReadLaterExtraction {
	e := &ReadLaterExtraction{}
	e.ItemID, _ = r[0].(string)
	e.URL, _ = r[1].(string)
	e.Title, _ = r[2].(string)
	e.SanitizedHTML, _ = r[3].(string)
	if raw, _ := r[4].(string); raw != "" {
		e.Blocks = ParseBlocksJSON(raw)
	}
	e.BaseURL, _ = r[5].(string)
	e.Author, _ = r[6].(string)
	e.DatePublished, _ = r[7].(string)
	e.Dek, _ = r[8].(string)
	e.LeadImageURL, _ = r[9].(string)
	e.Excerpt, _ = r[10].(string)
	n,_ := intFromAny(r[11]); e.WordCount = n
	e.Direction, _ = r[12].(string)
	e.ExtractorName, _ = r[13].(string)
	e.ExtractorVersion, _ = r[14].(string)
	e.FetchedAt, _ = int64FromAny(r[15])
	e.ContentHash, _ = r[16].(string)
	e.ErrorKind, _ = r[17].(string)
	e.RetryAfterAt, _ = int64FromAny(r[18])
	if e.BaseURL == "" {
		e.BaseURL = e.URL
	}
	return e
}


// GetReadLaterExtractionByURL returns an extraction for any saved item whose
// canonical URL matches rawURL, so the same page is not fetched twice.
func (s *Store) GetReadLaterExtractionByURL(ctx context.Context, rawURL string) (*ReadLaterExtraction, error) {
	canonical := CanonicalURL(rawURL)
	if canonical == "" {
		return nil, nil
	}
	rows, err := s.db.Query(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='read_later_extractions'`)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	rows, err = s.db.Query(ctx, `SELECT item_id, url, title, sanitized_html, blocks_json, base_url, author,
		date_published, dek, lead_image_url, excerpt, word_count, direction, extractor_name,
		extractor_version, fetched_at, content_hash, error_kind, retry_after_at
	FROM read_later_extractions WHERE url = ?`, canonical)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	return rowToReadLaterExtraction(rows.Values[0]), nil
}

// ExtractAndSaveReadLater fetches one saved item's body unless a successful
// extraction for its URL already exists, stores the result, and returns it.
// A failed previous attempt is overwritten by the retry.
func (s *Store) ExtractAndSaveReadLater(ctx context.Context, client *http.Client, itemID string) (ReadLaterExtraction, error) {
	item, err := s.GetReadLaterItem(ctx, itemID)
	if err != nil || item == nil {
		if err == nil {
			err = fmt.Errorf("read-later item %q not found", itemID)
		}
		return ReadLaterExtraction{}, err
	}
	// Do not fetch the same URL again when a successful extraction exists.
	if existing, _ := s.GetReadLaterExtractionByURL(ctx, item.URL); existing != nil && existing.Succeeded() {
		// Reuse it under this item id too, so callers can find it by item.
		existing.ItemID = item.ID
		_ = s.SaveReadLaterExtraction(ctx, *existing)
		s.backfillReadLaterThumbnail(ctx, item.ID, *existing)
		return *existing, nil
	}
	record := ExtractReadLater(ctx, client, *item)
	if err := s.SaveReadLaterExtraction(ctx, record); err != nil {
		return record, err
	}
	if record.Succeeded() {
		s.backfillReadLaterThumbnail(ctx, item.ID, record)
	}
	return record, nil
}

func (s *Store) backfillReadLaterThumbnail(ctx context.Context, itemID string, e ReadLaterExtraction) {
	thumb := strings.TrimSpace(e.LeadImageURL)
	if thumb == "" {
		thumb = firstBlockImageURL(e.Blocks)
	}
	if thumb == "" {
		thumb = ExtractHeroImage(e.SanitizedHTML)
	}
	if thumb != "" && e.BaseURL != "" {
		thumb = resolveAssetURL(e.BaseURL, thumb)
	}
	if thumb == "" || !isHTTPURL(thumb) {
		return
	}
	_, _ = s.db.Execute(ctx,
		`UPDATE read_later_items SET thumbnail_url = COALESCE(NULLIF(thumbnail_url, ''), ?) WHERE id = ?`,
		thumb, itemID,
	)
}

// ListReadLaterExtractionThumbnails returns item_id -> lead_image_url for saved
// extractions so items saved before thumbnail_url existed still display covers.
func (s *Store) ListReadLaterExtractionThumbnails(ctx context.Context) map[string]string {
	rows, err := s.db.Query(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='read_later_extractions'`)
	if err != nil || len(rows.Values) == 0 {
		return nil
	}
	rows, err = s.db.Query(ctx, `SELECT item_id, lead_image_url, base_url FROM read_later_extractions WHERE COALESCE(lead_image_url, '') != ''`)
	if err != nil || len(rows.Values) == 0 {
		return nil
	}
	out := make(map[string]string, len(rows.Values))
	for _, r := range rows.Values {
		id, _ := r[0].(string)
		img, _ := r[1].(string)
		base, _ := r[2].(string)
		if id == "" {
			continue
		}
		img = resolveAssetURL(base, strings.TrimSpace(img))
		if img != "" && isHTTPURL(img) {
			out[id] = img
		}
	}
	return out
}

// HasReadLaterExtraction reports whether a successful extraction exists.
func (s *Store) HasReadLaterExtraction(ctx context.Context, itemID string) bool {
	e, _ := s.GetReadLaterExtraction(ctx, itemID)
	return e != nil && e.Succeeded()
}

// Aliases for callers that name the operation differently.
func (s *Store) FetchReadLater(ctx context.Context, client *http.Client, itemID string) (ReadLaterExtraction, error) {
	return s.ExtractAndSaveReadLater(ctx, client, itemID)
}
func (s *Store) ExtractReadLaterContent(ctx context.Context, client *http.Client, itemID string) (ReadLaterExtraction, error) {
	return s.ExtractAndSaveReadLater(ctx, client, itemID)
}
func (s *Store) ReadLaterExtract(ctx context.Context, client *http.Client, itemID string) (ReadLaterExtraction, error) {
	return s.ExtractAndSaveReadLater(ctx, client, itemID)
}
