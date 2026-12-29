package core

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// SaveWereadBooks upserts book rows from one sync pass. An empty title, author
// or cover keeps the stored value, so a partial reply cannot blank the shelf.
// Stamps only move forward, and an empty batch is a no-op.
func (s *Store) SaveWereadBooks(ctx context.Context, books []WereadBook) error {
	if len(books) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(books))
	for _, b := range books {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO weread_books(
				id, book_id, title, author, cover_url, reading_progress, marked_status,
				note_count, review_count, bookmark_count, sort_value, updated_at,
				category, publisher, reading_time, total_read_day, finished, last_read_date
			) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
				book_id=excluded.book_id,
				title=COALESCE(NULLIF(excluded.title, ''), weread_books.title),
				author=COALESCE(NULLIF(excluded.author, ''), weread_books.author),
				cover_url=COALESCE(NULLIF(excluded.cover_url, ''), weread_books.cover_url),
				reading_progress=MAX(weread_books.reading_progress, excluded.reading_progress),
				marked_status=MAX(weread_books.marked_status, excluded.marked_status),
				note_count=excluded.note_count,
				review_count=excluded.review_count,
				bookmark_count=excluded.bookmark_count,
				sort_value=MAX(weread_books.sort_value, excluded.sort_value),
				updated_at=MAX(weread_books.updated_at, excluded.updated_at),
				category=COALESCE(NULLIF(excluded.category, ''), weread_books.category),
				publisher=COALESCE(NULLIF(excluded.publisher, ''), weread_books.publisher),
				reading_time=MAX(weread_books.reading_time, excluded.reading_time),
				total_read_day=MAX(weread_books.total_read_day, excluded.total_read_day),
				finished=MAX(weread_books.finished, excluded.finished),
				last_read_date=MAX(weread_books.last_read_date, excluded.last_read_date)`,
			Args: []any{
				b.ID, b.BookID, b.Title, b.Author, b.CoverURL, b.ReadingProgress,
				b.MarkedStatus, b.NoteCount, b.ReviewCount, b.BookmarkCount, b.Sort, b.UpdatedAt,
				b.Category, b.Publisher, b.ReadingTime, b.TotalReadDay, boolInt(b.Finished), b.LastReadDate,
			},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

// SaveWereadNotes upserts notes keyed by their source-prefixed ID. Repeating a
// sync updates the row instead of adding a second one, and a failed pass that
// yields no notes changes nothing, so earlier notes stay readable offline.
// Empty fields keep a stored non-empty value for the same reason.
func (s *Store) SaveWereadNotes(ctx context.Context, notes []WereadNote) error {
	if len(notes) == 0 {
		return nil
	}
	stmts := make([]sqlite.Statement, 0, len(notes))
	for _, n := range notes {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT INTO weread_notes(
				id, book_id, kind, content, abstract, chapter_uid, chapter_idx,
				chapter_name, range_text, color_style, star, is_finish, create_time,
				updated_at
			) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
				book_id=excluded.book_id,
				kind=excluded.kind,
				content=COALESCE(NULLIF(excluded.content, ''), weread_notes.content),
				abstract=COALESCE(NULLIF(excluded.abstract, ''), weread_notes.abstract),
				chapter_uid=COALESCE(NULLIF(excluded.chapter_uid, ''), weread_notes.chapter_uid),
				chapter_idx=excluded.chapter_idx,
				chapter_name=COALESCE(NULLIF(excluded.chapter_name, ''), weread_notes.chapter_name),
				range_text=COALESCE(NULLIF(excluded.range_text, ''), weread_notes.range_text),
				color_style=COALESCE(NULLIF(excluded.color_style, ''), weread_notes.color_style),
				star=excluded.star,
				is_finish=excluded.is_finish,
				create_time=excluded.create_time,
				updated_at=MAX(weread_notes.updated_at, excluded.updated_at)`,
			Args: []any{
				n.ID, n.BookID, string(n.Kind), n.Content, n.Abstract, n.ChapterUID,
				n.ChapterIdx, n.ChapterName, n.Range, n.ColorStyle, n.Star,
				boolInt(n.IsFinish), n.CreateTime, n.UpdatedAt,
			},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

// ListWereadBooks returns the locally stored books in last-note order. It is
// the offline shelf: no network state is consulted.
func (s *Store) ListWereadBooks(ctx context.Context) ([]WereadBook, error) {
	rows, err := s.db.Query(ctx, `SELECT id, book_id, title, author, cover_url,
		reading_progress, marked_status, note_count, review_count, bookmark_count,
		sort_value, updated_at, category, publisher, reading_time, total_read_day, finished,
		last_read_date FROM weread_books ORDER BY sort_value DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	out := make([]WereadBook, 0, len(rows.Values))
	for _, r := range rows.Values {
		var b WereadBook
		b.ID, _ = r[0].(string)
		b.BookID, _ = r[1].(string)
		b.Title, _ = r[2].(string)
		b.Author, _ = r[3].(string)
		b.CoverURL, _ = r[4].(string)
		b.ReadingProgress, _ = intFromAny(r[5])
		b.MarkedStatus, _ = intFromAny(r[6])
		b.NoteCount, _ = intFromAny(r[7])
		b.ReviewCount, _ = intFromAny(r[8])
		b.BookmarkCount, _ = intFromAny(r[9])
		b.Sort, _ = int64FromAny(r[10])
		b.UpdatedAt, _ = int64FromAny(r[11])
		b.Category, _ = r[12].(string)
		b.Publisher, _ = r[13].(string)
		b.ReadingTime, _ = int64FromAny(r[14])
		b.TotalReadDay, _ = intFromAny(r[15])
		b.Finished = intFromAnyBool(r[16])
		b.LastReadDate, _ = int64FromAny(r[17])
		out = append(out, b)
	}
	return out, nil
}

// ListWereadNotes returns stored notes, optionally narrowed to one book and
// one kind. Tombstones are excluded; an empty book or kind means no filter.
func (s *Store) ListWereadNotes(ctx context.Context, bookID string, kind WereadNoteKind) ([]WereadNote, error) {
	sql := `SELECT id, book_id, kind, content, abstract, chapter_uid, chapter_idx,
		chapter_name, range_text, color_style, star, is_finish, create_time, updated_at
		FROM weread_notes WHERE deleted = 0`
	args := []any{}
	if bookID != "" {
		sql += ` AND book_id = ?`
		args = append(args, bookID)
	}
	if kind != "" {
		sql += ` AND kind = ?`
		args = append(args, string(kind))
	}
	sql += ` ORDER BY create_time DESC, id ASC`
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]WereadNote, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, rowToWereadNote(r))
	}
	return out, nil
}

func rowToWereadNote(r []any) WereadNote {
	var n WereadNote
	n.ID, _ = r[0].(string)
	n.BookID, _ = r[1].(string)
	n.Kind = WereadNoteKind(wereadStr(r[2]))
	n.Content = wereadStr(r[3])
	n.Abstract = wereadStr(r[4])
	n.ChapterUID = wereadStr(r[5])
	n.ChapterIdx, _ = intFromAny(r[6])
	n.ChapterName = wereadStr(r[7])
	n.Range = wereadStr(r[8])
	n.ColorStyle = wereadStr(r[9])
	n.Star, _ = intFromAny(r[10])
	n.IsFinish = intFromAnyBool(r[11])
	n.CreateTime, _ = int64FromAny(r[12])
	n.UpdatedAt, _ = int64FromAny(r[13])
	return n
}

func wereadStr(v any) string {
	s, _ := v.(string)
	return s
}

// GetWereadSyncConfig reads the local policy. A store that never set it starts
// at sync-on-launch.
func (s *Store) GetWereadSyncConfig(ctx context.Context) WereadSyncConfig {
	return WereadIntervalFromMeta(s.Meta(ctx, wereadSyncIntervalKey))
}

// SetWereadSyncConfig stores the local policy only. No fetch client reads it
// yet; a future sync layer will.
func (s *Store) SetWereadSyncConfig(ctx context.Context, cfg WereadSyncConfig) error {
	return s.SetMeta(ctx, wereadSyncIntervalKey, strconv.Itoa(cfg.Normalize().IntervalMins))
}

// TouchWereadSync records a completed pass locally. It is bookkeeping only,
// and is kept separate from note data so a failed pass cannot undo notes.
func (s *Store) TouchWereadSync(ctx context.Context) error {
	return s.SetMeta(ctx, "weread_last_synced_at", strconv.FormatInt(time.Now().UnixMilli(), 10))
}
