package core

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

const readLaterUpsertSQL = `INSERT INTO read_later_items(
	id, url, title, thumbnail_url, source, source_ref, starred, starred_at,
	created_at, updated_at, deleted, deleted_at
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
	url=excluded.url,
	title=COALESCE(NULLIF(excluded.title, ''), read_later_items.title),
	thumbnail_url=COALESCE(NULLIF(excluded.thumbnail_url, ''), read_later_items.thumbnail_url),
	source=excluded.source,
	source_ref=COALESCE(NULLIF(excluded.source_ref, ''), read_later_items.source_ref),
	starred=excluded.starred,
	starred_at=excluded.starred_at,
	created_at=MIN(read_later_items.created_at, excluded.created_at),
	updated_at=MAX(read_later_items.updated_at, excluded.updated_at),
	deleted=MAX(read_later_items.deleted, excluded.deleted),
	deleted_at=CASE WHEN MAX(read_later_items.deleted, excluded.deleted) = 1
		THEN CASE WHEN read_later_items.deleted_at = 0 OR read_later_items.deleted_at > excluded.deleted_at
			THEN excluded.deleted_at ELSE read_later_items.deleted_at END
		ELSE 0 END`

// readLaterUpsert is shared by the single-item and batch paths. Stamps and a
// tombstone only ever move forward, so a stale peer copy cannot undo a delete.
func readLaterUpsert(item ReadLaterItem) sqlite.Statement {
	now := time.Now().UnixMilli()
	if item.CreatedAt <= 0 {
		item.CreatedAt = now
	}
	if item.UpdatedAt <= 0 {
		item.UpdatedAt = item.CreatedAt
	}
	return sqlite.Statement{SQL: readLaterUpsertSQL, Args: []any{
		item.ID, item.URL, item.Title, item.ThumbnailURL, string(item.Source), item.SourceRef,
		boolInt(item.Starred), item.StarredAt,
		item.CreatedAt, item.UpdatedAt, boolInt(item.Deleted), item.DeletedAt,
	}}
}

// SaveReadLaterItem inserts or updates one saved page. The id is the canonical
// URL's hash, so the same page arriving twice from different sources stays one
// item. A caller that loaded a row before a peer deleted it cannot bring it
// back: a tombstone is only ever cleared by RestoreReadLaterItem.
func (s *Store) SaveReadLaterItem(ctx context.Context, item ReadLaterItem) error {
	if item.ID == "" || item.URL == "" || !IsReadLaterSource(item.Source) {
		return errors.New("a saved page needs an id, a URL and a known source")
	}
	stmt := readLaterUpsert(item)
	_, err := s.db.Execute(ctx, stmt.SQL, stmt.Args...)
	return err
}

// SaveReadLaterItems writes a batch of sync records in one transaction. A peer
// republishing its whole list never clears a local tombstone.
func (s *Store) SaveReadLaterItems(ctx context.Context, items []ReadLaterItem) error {
	stmts := make([]sqlite.Statement, 0, len(items))
	for _, item := range items {
		if item.ID == "" || item.URL == "" || !IsReadLaterSource(item.Source) {
			continue
		}
		stmts = append(stmts, readLaterUpsert(item))
	}
	if len(stmts) == 0 {
		return nil
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

const readLaterColumns = `id, url, title, thumbnail_url, source, source_ref, starred, starred_at, created_at, updated_at, deleted, deleted_at`

func rowToReadLaterItem(r []any) ReadLaterItem {
	var item ReadLaterItem
	item.ID, _ = r[0].(string)
	item.URL, _ = r[1].(string)
	item.Title, _ = r[2].(string)
	item.ThumbnailURL, _ = r[3].(string)
	item.Source = ReadLaterSource(stringFromAny(r[4]))
	item.SourceRef, _ = r[5].(string)
	item.Starred = intFromAnyBool(r[6])
	item.StarredAt, _ = int64FromAny(r[7])
	item.CreatedAt, _ = int64FromAny(r[8])
	item.UpdatedAt, _ = int64FromAny(r[9])
	item.Deleted = intFromAnyBool(r[10])
	item.DeletedAt, _ = int64FromAny(r[11])
	return item
}

func stringFromAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// GetReadLaterItem returns one item by id, including its tombstone, or nil.
func (s *Store) GetReadLaterItem(ctx context.Context, id string) (*ReadLaterItem, error) {
	rows, err := s.db.Query(ctx, `SELECT `+readLaterColumns+` FROM read_later_items WHERE id = ?`, id)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	item := rowToReadLaterItem(rows.Values[0])
	return &item, nil
}

// GetReadLaterItemByURL finds an item from a raw URL. The URL is canonicalized
// first, so a pasted link with tracking parameters or a trailing slash still
// finds the same saved page. The id is derived from the same canonical form.
func (s *Store) GetReadLaterItemByURL(ctx context.Context, rawURL string) (*ReadLaterItem, error) {
	canonical := CanonicalURL(rawURL)
	if canonical == "" {
		return nil, nil
	}
	return s.GetReadLaterItem(ctx, ReadLaterItemID(canonical))
}

// ListReadLaterItems returns live items, newest first. Tombstones stay in the
// local table for sync but never reach a reading list.
func (s *Store) ListReadLaterItems(ctx context.Context) ([]ReadLaterItem, error) {
	rows, err := s.db.Query(ctx, `SELECT `+readLaterColumns+` FROM read_later_items WHERE deleted = 0 ORDER BY updated_at DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	return readLaterRows(rows.Values), nil
}

// ListDeletedReadLaterItems returns tombstones for publishing to a peer that
// has not seen the deletion yet.
func (s *Store) ListDeletedReadLaterItems(ctx context.Context) ([]ReadLaterItem, error) {
	rows, err := s.db.Query(ctx, `SELECT `+readLaterColumns+` FROM read_later_items WHERE deleted = 1 ORDER BY updated_at DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	return readLaterRows(rows.Values), nil
}

func readLaterRows(values [][]any) []ReadLaterItem {
	out := make([]ReadLaterItem, 0, len(values))
	for _, r := range values {
		out = append(out, rowToReadLaterItem(r))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// DeleteReadLaterItem marks an item deleted at now. The row stays so a later
// sync cannot resurrect it from an older copy. Listing excludes it at once.
func (s *Store) DeleteReadLaterItem(ctx context.Context, id string, now int64) error {
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	_, err := s.db.Execute(ctx, `UPDATE read_later_items SET
		deleted = 1,
		deleted_at = CASE WHEN deleted_at = 0 OR deleted_at > ? THEN ? ELSE deleted_at END,
		updated_at = MAX(updated_at, ?)
	WHERE id = ?`, now, now, now, id)
	return err
}

// RestoreReadLaterItem clears a tombstone. The item keeps its original created
// time; its updated time strictly advances past any tombstone so peers accept
// the revival even on a same-millisecond delete and undo.
func (s *Store) RestoreReadLaterItem(ctx context.Context, id string, now int64) error {
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	_, err := s.db.Execute(ctx, `UPDATE read_later_items SET deleted = 0, deleted_at = 0, updated_at = MAX(updated_at + 1, ?) WHERE id = ?`, now, id)
	return err
}

// RestoreReadLaterHighlights clears tombstones for the given highlight IDs in
// one transaction and returns the revived rows so callers can republish them
// to sync. updated_at strictly advances past any tombstone on ties.
func (s *Store) RestoreReadLaterHighlights(ctx context.Context, ids []string, now int64) ([]ReadLaterHighlight, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	valid := make([]string, 0, len(ids))
	stmts := make([]sqlite.Statement, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		valid = append(valid, id)
		stmts = append(stmts, sqlite.Statement{
			SQL:  `UPDATE read_later_highlights SET deleted = 0, deleted_at = 0, updated_at = MAX(updated_at + 1, ?) WHERE id = ?`,
			Args: []any{now, id},
		})
	}
	if len(stmts) == 0 {
		return nil, nil
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return nil, err
	}
	revived := make([]ReadLaterHighlight, 0, len(valid))
	for _, id := range valid {
		rows, err := s.db.Query(ctx, `SELECT id, item_id, ranges_json, quote, color, created_at, updated_at, deleted, deleted_at FROM read_later_highlights WHERE id = ?`, id)
		if err != nil {
			return nil, err
		}
		if len(rows.Values) == 0 {
			continue
		}
		revived = append(revived, rowToReadLaterHighlight(rows.Values[0]))
	}
	return revived, nil
}

// ImportReadLaterItems saves the items an import file produced and reports
// how many were new and how many the library already held. An existing item
// is left exactly as it was, tombstone and star included: importing the same
// export twice is a no-op, and an import never revives a deleted page or
// overwrites a title the library already shows. New rows are written in one
// transaction so a large export lands in one step.
func (s *Store) ImportReadLaterItems(ctx context.Context, items []ReadLaterItem) (created int, existing int, err error) {
	if len(items) == 0 {
		return 0, 0, nil
	}
	rows, err := s.db.Query(ctx, `SELECT id FROM read_later_items`)
	if err != nil {
		return 0, 0, err
	}
	known := make(map[string]bool, len(rows.Values))
	for _, row := range rows.Values {
		if id, _ := row[0].(string); id != "" {
			known[id] = true
		}
	}
	fresh := make([]ReadLaterItem, 0, len(items))
	for _, item := range items {
		if item.ID == "" || item.URL == "" || !IsReadLaterSource(item.Source) {
			continue
		}
		if known[item.ID] {
			existing++
			continue
		}
		known[item.ID] = true
		fresh = append(fresh, item)
		created++
	}
	if len(fresh) == 0 {
		return 0, existing, nil
	}
	stmts := make([]sqlite.Statement, 0, len(fresh))
	for _, item := range fresh {
		stmts = append(stmts, readLaterUpsert(item))
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return 0, 0, err
	}
	return created, existing, nil
}

// CountReadLaterItems counts live or deleted rows. It lets the sync publisher
// decide whether a section needs writing without loading every row.
func (s *Store) CountReadLaterItems(ctx context.Context, includeDeleted bool) int {
	sql := `SELECT COUNT(*) FROM read_later_items`
	if !includeDeleted {
		sql += ` WHERE deleted = 0`
	}
	rows, err := s.db.Query(ctx, sql)
	if err != nil || len(rows.Values) == 0 {
		return 0
	}
	n, _ := rows.Values[0][0].(int64)
	return int(n)
}
