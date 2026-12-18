package core

import (
	"context"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

const wereadCookieMetaKey = "weread_web_cookie"

// WereadReadingDay is one day of reading for one book, in seconds, as the
// web read-info endpoint reports it. Day is YYYYMMDD in local time.
type WereadReadingDay struct {
	BookID  string
	Day     int
	Seconds int64
}

// SaveWereadReadingDays upserts daily reading rows. A later fetch that carries
// the same day replaces its seconds instead of adding a second row.
func (s *Store) SaveWereadReadingDays(ctx context.Context, days []WereadReadingDay) error {
	if len(days) == 0 {
		return nil
	}
	now := time.Now().UnixMilli()
	stmts := make([]sqlite.Statement, 0, len(days))
	for _, d := range days {
		if d.BookID == "" || d.Day <= 0 {
			continue
		}
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO weread_read_days(book_id, day, seconds, updated_at)
				VALUES(?,?,?,?)
				ON CONFLICT(book_id, day) DO UPDATE SET
					seconds=excluded.seconds,
					updated_at=MAX(weread_read_days.updated_at, excluded.updated_at)`,
			Args: []any{d.BookID, d.Day, d.Seconds, now},
		})
	}
	if len(stmts) == 0 {
		return nil
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

// ListWereadReadingDays returns stored daily reading, optionally for one book.
func (s *Store) ListWereadReadingDays(ctx context.Context, bookID string) ([]WereadReadingDay, error) {
	sql := `SELECT book_id, day, seconds FROM weread_read_days`
	args := []any{}
	if bookID != "" {
		sql += ` WHERE book_id = ?`
		args = append(args, bookID)
	}
	sql += ` ORDER BY day ASC, book_id ASC`
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]WereadReadingDay, 0, len(rows.Values))
	for _, r := range rows.Values {
		var d WereadReadingDay
		d.BookID, _ = r[0].(string)
		d.Day, _ = intFromAny(r[1])
		d.Seconds, _ = int64FromAny(r[2])
		out = append(out, d)
	}
	return out, nil
}

// SaveWereadPopularHighlights replaces one book's cached popular highlights.
func (s *Store) SaveWereadPopularHighlights(ctx context.Context, bookID string, items []WereadPopularHighlight) error {
	if bookID == "" {
		return nil
	}
	now := time.Now().UnixMilli()
	stmts := []sqlite.Statement{{SQL: `DELETE FROM weread_popular_highlights WHERE book_id = ?`, Args: []any{bookID}}}
	for _, h := range items {
		if h.ID == "" || h.MarkText == "" {
			continue
		}
		updated := h.UpdatedAt
		if updated == 0 {
			updated = now
		}
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO weread_popular_highlights(
				id, book_id, chapter_uid, chapter_title, mark_text, total_count, range_text, updated_at
			) VALUES(?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
				chapter_uid=excluded.chapter_uid,
				chapter_title=excluded.chapter_title,
				mark_text=excluded.mark_text,
				total_count=excluded.total_count,
				range_text=excluded.range_text,
				updated_at=excluded.updated_at`,
			Args: []any{h.ID, bookID, h.ChapterUID, h.ChapterTitle, h.MarkText, h.TotalCount, h.Range, updated},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

// ListWereadPopularHighlights returns a book's cached popular highlights,
// most marked first.
func (s *Store) ListWereadPopularHighlights(ctx context.Context, bookID string) ([]WereadPopularHighlight, error) {
	rows, err := s.db.Query(ctx, `SELECT id, book_id, chapter_uid, chapter_title, mark_text,
		total_count, range_text, updated_at FROM weread_popular_highlights
		WHERE book_id = ? ORDER BY total_count DESC, id ASC`, bookID)
	if err != nil {
		return nil, err
	}
	out := make([]WereadPopularHighlight, 0, len(rows.Values))
	for _, r := range rows.Values {
		var h WereadPopularHighlight
		h.ID, _ = r[0].(string)
		h.BookID, _ = r[1].(string)
		h.ChapterUID, _ = r[2].(string)
		h.ChapterTitle, _ = r[3].(string)
		h.MarkText, _ = r[4].(string)
		h.TotalCount, _ = intFromAny(r[5])
		h.Range, _ = r[6].(string)
		h.UpdatedAt, _ = int64FromAny(r[7])
		out = append(out, h)
	}
	return out, nil
}

// GetWereadCookie reads the locally saved WeRead web cookie. It is personal
// data: callers must never log it, commit it or sync it.
func (s *Store) GetWereadCookie(ctx context.Context) string {
	return s.Meta(ctx, wereadCookieMetaKey)
}

// SetWereadCookie saves the WeRead web cookie locally for later syncs.
func (s *Store) SetWereadCookie(ctx context.Context, cookie string) error {
	return s.SetMeta(ctx, wereadCookieMetaKey, cookie)
}

// ClearWereadCookie removes the saved cookie, signing the page out.
func (s *Store) ClearWereadCookie(ctx context.Context) error {
	return s.SetMeta(ctx, wereadCookieMetaKey, "")
}
