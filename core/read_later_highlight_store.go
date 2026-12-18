package core

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

const readLaterHighlightColumns = `id, item_id, ranges_json, quote, color, created_at, updated_at, deleted, deleted_at`

// SaveReadLaterHighlight writes one highlight. The local save is a deliberate
// user action, so it revives a tombstone with the same id: selecting the same
// sentence again after removing it brings the highlight back with a newer
// stamp, which a peer then picks up.
func (s *Store) SaveReadLaterHighlight(ctx context.Context, h ReadLaterHighlight) error {
	if h.ID == "" || h.ItemID == "" || len(h.Ranges) == 0 {
		return errors.New("a highlight needs an id, an item and at least one range")
	}
	ranges, err := json.Marshal(h.Ranges)
	if err != nil {
		return err
	}
	_, err = s.db.Execute(ctx, `INSERT INTO read_later_highlights(
		id, item_id, ranges_json, quote, color, created_at, updated_at, deleted, deleted_at
	) VALUES(?,?,?,?,?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET
		item_id=excluded.item_id,
		ranges_json=excluded.ranges_json,
		quote=excluded.quote,
		color=excluded.color,
		created_at=MIN(read_later_highlights.created_at, excluded.created_at),
		updated_at=MAX(read_later_highlights.updated_at, excluded.updated_at),
		deleted=excluded.deleted,
		deleted_at=excluded.deleted_at`,
		h.ID, h.ItemID, string(ranges), h.Quote, h.Color, h.CreatedAt, h.UpdatedAt,
		boolInt(h.Deleted), h.DeletedAt)
	return err
}

// SaveReadLaterHighlights writes a batch of sync records in one transaction.
// It keeps a local tombstone over a live copy whose stamp is not newer, so a
// peer's stale list cannot resurrect a removed highlight.
func (s *Store) SaveReadLaterHighlights(ctx context.Context, highlights []ReadLaterHighlight) error {
	stmts := make([]sqlite.Statement, 0, len(highlights))
	for _, h := range highlights {
		if h.ID == "" || h.ItemID == "" || len(h.Ranges) == 0 {
			continue
		}
		ranges, err := json.Marshal(h.Ranges)
		if err != nil {
			continue
		}
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO read_later_highlights(
				id, item_id, ranges_json, quote, color, created_at, updated_at, deleted, deleted_at
			) VALUES(?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
				item_id=excluded.item_id,
				ranges_json=excluded.ranges_json,
				quote=excluded.quote,
				color=excluded.color,
				created_at=MIN(read_later_highlights.created_at, excluded.created_at),
				updated_at=MAX(read_later_highlights.updated_at, excluded.updated_at),
				deleted=CASE WHEN excluded.updated_at > read_later_highlights.updated_at
					THEN excluded.deleted ELSE MAX(read_later_highlights.deleted, excluded.deleted) END,
				deleted_at=CASE WHEN MAX(read_later_highlights.deleted, excluded.deleted) = 1
					THEN CASE WHEN read_later_highlights.deleted_at = 0 OR read_later_highlights.deleted_at > excluded.deleted_at
						THEN excluded.deleted_at ELSE read_later_highlights.deleted_at END
					ELSE 0 END`,
			Args: []any{h.ID, h.ItemID, string(ranges), h.Quote, h.Color, h.CreatedAt, h.UpdatedAt,
				boolInt(h.Deleted), h.DeletedAt},
		})
	}
	if len(stmts) == 0 {
		return nil
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func rowToReadLaterHighlight(r []any) ReadLaterHighlight {
	var h ReadLaterHighlight
	h.ID, _ = r[0].(string)
	h.ItemID, _ = r[1].(string)
	if raw, _ := r[2].(string); raw != "" {
		_ = json.Unmarshal([]byte(raw), &h.Ranges)
	}
	h.Quote, _ = r[3].(string)
	h.Color, _ = r[4].(string)
	h.CreatedAt, _ = int64FromAny(r[5])
	h.UpdatedAt, _ = int64FromAny(r[6])
	h.Deleted = intFromAnyBool(r[7])
	h.DeletedAt, _ = int64FromAny(r[8])
	return h
}

// GetReadLaterHighlight returns one highlight, including its tombstone, or
// nil when the id is unknown.
func (s *Store) GetReadLaterHighlight(ctx context.Context, id string) (*ReadLaterHighlight, error) {
	rows, err := s.db.Query(ctx, `SELECT `+readLaterHighlightColumns+` FROM read_later_highlights WHERE id = ?`, id)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	h := rowToReadLaterHighlight(rows.Values[0])
	return &h, nil
}

// ListReadLaterHighlights returns live highlights, oldest first so a page's
// list reads in the order they were made. An empty itemID lists every page.
func (s *Store) ListReadLaterHighlights(ctx context.Context, itemID string) ([]ReadLaterHighlight, error) {
	sql := `SELECT ` + readLaterHighlightColumns + ` FROM read_later_highlights WHERE deleted = 0`
	args := []any{}
	if itemID != "" {
		sql += ` AND item_id = ?`
		args = append(args, itemID)
	}
	sql += ` ORDER BY created_at ASC, id ASC`
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]ReadLaterHighlight, 0, len(rows.Values))
	for _, row := range rows.Values {
		h := rowToReadLaterHighlight(row)
		if len(h.Ranges) == 0 {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}

// ListReadLaterHighlightTombstones returns removed highlights' records so a
// peer learns about the removal.
func (s *Store) ListReadLaterHighlightTombstones(ctx context.Context, itemID string) ([]ReadLaterHighlight, error) {
	sql := `SELECT ` + readLaterHighlightColumns + ` FROM read_later_highlights WHERE deleted = 1`
	args := []any{}
	if itemID != "" {
		sql += ` AND item_id = ?`
		args = append(args, itemID)
	}
	sql += ` ORDER BY updated_at DESC, id ASC`
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]ReadLaterHighlight, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, rowToReadLaterHighlight(row))
	}
	return out, nil
}

// DeleteReadLaterHighlight marks one highlight deleted. The row stays for
// sync; listing excludes it at once.
func (s *Store) DeleteReadLaterHighlight(ctx context.Context, id string, now int64) (*ReadLaterHighlight, error) {
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	existing, err := s.GetReadLaterHighlight(ctx, id)
	if err != nil || existing == nil {
		return existing, err
	}
	deleted := existing.ApplyDelete(now)
	_, err = s.db.Execute(ctx, `UPDATE read_later_highlights SET
		deleted = 1,
		deleted_at = CASE WHEN deleted_at = 0 OR deleted_at > ? THEN ? ELSE deleted_at END,
		updated_at = MAX(updated_at, ?)
	WHERE id = ?`, now, now, now, id)
	if err != nil {
		return nil, err
	}
	return &deleted, nil
}

// DeleteReadLaterHighlightsForItem marks every live highlight of a saved page
// deleted and returns the tombstones for publishing.
func (s *Store) DeleteReadLaterHighlightsForItem(ctx context.Context, itemID string, now int64) ([]ReadLaterHighlight, error) {
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	live, err := s.ListReadLaterHighlights(ctx, itemID)
	if err != nil || len(live) == 0 {
		return nil, err
	}
	tombstones := make([]ReadLaterHighlight, 0, len(live))
	stmts := make([]sqlite.Statement, 0, len(live))
	for _, h := range live {
		d := h.ApplyDelete(now)
		tombstones = append(tombstones, d)
		stmts = append(stmts, sqlite.Statement{
			SQL:  `UPDATE read_later_highlights SET deleted = 1, deleted_at = ?, updated_at = MAX(updated_at, ?) WHERE id = ?`,
			Args: []any{d.DeletedAt, d.UpdatedAt, h.ID},
		})
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return nil, err
	}
	return tombstones, nil
}
