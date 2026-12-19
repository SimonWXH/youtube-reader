package core

import (
	"encoding/json"
	"fmt"
)

// The raw shapes below map only the fields the official WeRead Skill documents.
// Unknown fields are ignored, so an added API field cannot break parsing.
// Everything is decoded locally; no network call is made in this file.

type wereadNotebooksPayload struct {
	TotalBookCount int               `json:"totalBookCount"`
	TotalNoteCount int               `json:"totalNoteCount"`
	HasMore        int               `json:"hasMore"`
	Books          []wereadBookEntry `json:"books"`
}

type wereadBookInfo struct {
	Title  string `json:"title"`
	Author string `json:"author"`
	Cover  string `json:"cover"`
}

type wereadBookEntry struct {
	BookID          string         `json:"bookId"`
	Book            wereadBookInfo `json:"book"`
	ReviewCount     int            `json:"reviewCount"`
	NoteCount       int            `json:"noteCount"`
	BookmarkCount   int            `json:"bookmarkCount"`
	ReadingProgress int            `json:"readingProgress"`
	MarkedStatus    int            `json:"markedStatus"`
	Sort            int64          `json:"sort"`
}

// ParseWereadNotebooks decodes a /user/notebooks reply. hasMore reports whether
// the next page must be requested with the last book's Sort as lastSort.
func ParseWereadNotebooks(data []byte) ([]WereadBook, bool, error) {
	var payload wereadNotebooksPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, false, fmt.Errorf("parse weread notebooks: %w", err)
	}
	books := make([]WereadBook, 0, len(payload.Books))
	for _, b := range payload.Books {
		if b.BookID == "" {
			continue
		}
		books = append(books, WereadBook{
			ID:              NewWereadBookID(b.BookID),
			BookID:          b.BookID,
			Title:           b.Book.Title,
			Author:          b.Book.Author,
			CoverURL:        b.Book.Cover,
			ReadingProgress: b.ReadingProgress,
			MarkedStatus:    b.MarkedStatus,
			NoteCount:       b.NoteCount,
			ReviewCount:     b.ReviewCount,
			BookmarkCount:   b.BookmarkCount,
			Sort:            b.Sort,
		})
	}
	return books, payload.HasMore == 1, nil
}

// wereadFlexString reads an identifier the gateway may return as either a JSON
// string or a number, keeping both forms as the same stable text.
type wereadFlexString string

func (v *wereadFlexString) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*v = ""
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*v = wereadFlexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err == nil {
		*v = wereadFlexString(n.String())
		return nil
	}
	return fmt.Errorf("weread identifier is neither string nor number: %s", data)
}

type wereadBookmarksPayload struct {
	Updated  []wereadBookmarkEntry `json:"updated"`
	Chapters []wereadChapter       `json:"chapters"`
}

type wereadBookmarkEntry struct {
	BookmarkID string           `json:"bookmarkId"`
	BookID     string           `json:"bookId"`
	ChapterUID wereadFlexString `json:"chapterUid"`
	MarkText   string           `json:"markText"`
	CreateTime int64            `json:"createTime"`
	Type       *wereadFlexInt   `json:"type"`
	Range      string           `json:"range"`
	ColorStyle wereadFlexString `json:"colorStyle"`
}

type wereadChapter struct {
	ChapterUID wereadFlexString `json:"chapterUid"`
	ChapterIdx int              `json:"chapterIdx"`
	Title      string           `json:"title"`
}

// ParseWereadBookmarks decodes a /book/bookmarklist reply into highlight notes.
// Some web replies omit type on real highlights, so only an explicit type 0
// (a bookmark) is skipped; a missing or non-zero type is kept.
func ParseWereadBookmarks(bookID string, data []byte) ([]WereadNote, error) {
	var payload wereadBookmarksPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse weread bookmarks: %w", err)
	}
	chapterNames := make(map[string]string, len(payload.Chapters))
	for _, c := range payload.Chapters {
		chapterNames[string(c.ChapterUID)] = c.Title
	}
	notes := make([]WereadNote, 0, len(payload.Updated))
	for _, b := range payload.Updated {
		if b.BookmarkID == "" || (b.Type != nil && int(*b.Type) == 0) {
			continue
		}
		if b.BookID == "" {
			b.BookID = bookID
		}
		notes = append(notes, WereadNote{
			ID:          NewWereadHighlightID(b.BookmarkID),
			BookID:      b.BookID,
			Kind:        WereadHighlight,
			Content:     b.MarkText,
			ChapterUID:  string(b.ChapterUID),
			ChapterName: chapterNames[string(b.ChapterUID)],
			Range:       b.Range,
			ColorStyle:  string(b.ColorStyle),
			CreateTime:  b.CreateTime,
		})
	}
	return notes, nil
}

type wereadReviewsPayload struct {
	Reviews    []wereadReviewEntry `json:"reviews"`
	TotalCount int                 `json:"totalCount"`
	HasMore    int                 `json:"hasMore"`
	SyncKey    int64               `json:"synckey"`
}

type wereadReviewEntry struct {
	Review wereadReview `json:"review"`
}

type wereadReview struct {
	ReviewID    string           `json:"reviewId"`
	Content     string           `json:"content"`
	Abstract    string           `json:"abstract"`
	Range       string           `json:"range"`
	ChapterUID  wereadFlexString `json:"chapterUid"`
	ChapterIdx  int              `json:"chapterIdx"`
	ChapterName string           `json:"chapterName"`
	CreateTime  int64            `json:"createTime"`
	Star        *int             `json:"star"`
	IsFinish    bool             `json:"isFinish"`
}

// wereadReviewKind anchors a thought to a passage when the reply gives source
// text, a position, or a chapter name; a bare content-only entry is a review
// of the whole book.
func wereadReviewKind(r wereadReview) WereadNoteKind {
	if r.Abstract != "" || r.Range != "" || r.ChapterName != "" {
		return WereadThought
	}
	return WereadReview
}

// ParseWereadReviews decodes a /review/list/mine reply into thoughts and book
// reviews. hasMore and syncKey let a caller page with a later synckey request.
// The book ID comes from the request, since individual reviews do not carry it.
func ParseWereadReviews(bookID string, data []byte) (notes []WereadNote, hasMore bool, syncKey int64, err error) {
	var payload wereadReviewsPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, false, 0, fmt.Errorf("parse weread reviews: %w", err)
	}
	notes = make([]WereadNote, 0, len(payload.Reviews))
	for _, entry := range payload.Reviews {
		r := entry.Review
		if r.ReviewID == "" {
			continue
		}
		star := -1
		if r.Star != nil {
			star = *r.Star
		}
		notes = append(notes, WereadNote{
			ID:          NewWereadReviewID(r.ReviewID),
			BookID:      bookID,
			Kind:        wereadReviewKind(r),
			Content:     r.Content,
			Abstract:    r.Abstract,
			ChapterUID:  string(r.ChapterUID),
			ChapterIdx:  r.ChapterIdx,
			ChapterName: r.ChapterName,
			Range:       r.Range,
			Star:        star,
			IsFinish:    r.IsFinish,
			CreateTime:  r.CreateTime,
		})
	}
	return notes, payload.HasMore == 1, payload.SyncKey, nil
}
