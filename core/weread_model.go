package core

import (
	"strconv"
	"time"
)

// WereadNoteKind separates the three kinds of personal content the official
// WeRead Skill can export. Bookmarks only have a count in the API and never
// appear here, so a bookmark can never be mistaken for a highlight.
type WereadNoteKind string

const (
	WereadHighlight WereadNoteKind = "highlight" // highlighted source text
	WereadThought   WereadNoteKind = "thought"   // thought on a highlight or a chapter
	WereadReview    WereadNoteKind = "review"    // review of the whole book
)

// WereadBook mirrors one book that has notes in the reader's WeRead account.
// The three counts follow the Skill's statistics rule: the total is
// NoteCount (highlights) + ReviewCount (thoughts and reviews) + BookmarkCount.
// Bookmark content is not exported by the API, so only its count is kept.
type WereadBook struct {
	ID              string `json:"id"`
	BookID          string `json:"bookId"`
	Title           string `json:"title"`
	Author          string `json:"author,omitempty"`
	CoverURL        string `json:"coverUrl,omitempty"`
	ReadingProgress int    `json:"readingProgress,omitempty"`
	MarkedStatus    int    `json:"markedStatus,omitempty"` // 1 = finished, 0 = reading
	NoteCount       int    `json:"noteCount"`
	ReviewCount     int    `json:"reviewCount"`
	BookmarkCount   int    `json:"bookmarkCount"`
	Sort            int64  `json:"sort,omitempty"` // last-note time, the notebooks paging cursor
	UpdatedAt       int64  `json:"updatedAt"`

	// Filled by the web-cookie source: bookshelf classification and reading
	// time from the read-info endpoint.
	Category     string `json:"category,omitempty"`
	Publisher    string `json:"publisher,omitempty"`
	ReadingTime  int64  `json:"readingTime,omitempty"` // seconds
	TotalReadDay int    `json:"totalReadDay,omitempty"`
	Finished     bool   `json:"finished,omitempty"`
	LastReadDate int64  `json:"lastReadDate,omitempty"` // YYYYMMDD in the reader's local time
}

// TotalNoteCount is the Skill's statistics figure for this book. Thoughts on
// highlights are already inside ReviewCount, so they are not added twice.
func (b WereadBook) TotalNoteCount() int {
	return b.NoteCount + b.ReviewCount + b.BookmarkCount
}

// NewWereadBookID makes a stable local ID out of the account's book ID.
func NewWereadBookID(bookID string) string { return "weread:" + bookID }

// WereadNote is one locally stored note. Highlights carry the source text in
// Content; thoughts and reviews carry their own text in Content and, when they
// anchor to a passage, the passage in Abstract and its position in Range.
type WereadNote struct {
	ID          string         `json:"id"`
	BookID      string         `json:"bookId"`
	Kind        WereadNoteKind `json:"kind"`
	Content     string         `json:"content"`
	Abstract    string         `json:"abstract,omitempty"`
	ChapterUID  string         `json:"chapterUid,omitempty"`
	ChapterIdx  int            `json:"chapterIdx,omitempty"`
	ChapterName string         `json:"chapterName,omitempty"`
	Range       string         `json:"range,omitempty"`
	ColorStyle  string         `json:"colorStyle,omitempty"`
	Star        int            `json:"star,omitempty"` // -1 when unrated
	IsFinish    bool           `json:"isFinish,omitempty"`
	CreateTime  int64          `json:"createTime,omitempty"`
	UpdatedAt   int64          `json:"updatedAt"`
}

// The two ID spaces are prefixed so a bookmarkId and a reviewId that happen to
// be the same text cannot overwrite each other in the notes table.
func NewWereadHighlightID(bookmarkID string) string { return "hl:" + bookmarkID }
func NewWereadReviewID(reviewID string) string      { return "rv:" + reviewID }

// WereadTimestampTime converts a WeRead Unix timestamp (in seconds or
// milliseconds) into a time.Time. Returns zero time if ts <= 0.
func WereadTimestampTime(ts int64) time.Time {
	if ts <= 0 {
		return time.Time{}
	}
	if ts >= 1e12 {
		return time.UnixMilli(ts)
	}
	return time.Unix(ts, 0)
}

// WereadSyncConfig is a local policy only. IntervalMins of zero means sync on
// each launch, the default; a positive value is a repeating interval in
// minutes. No network client is wired in this layer.
type WereadSyncConfig struct {
	IntervalMins int `json:"intervalMins"`
}

// WereadSyncOnLaunch is the default: fetch the newest notes every launch.
const WereadSyncOnLaunch = 0

const wereadSyncIntervalKey = "weread_sync_interval_mins"

// Normalize keeps a negative or unparseable interval at the launch default.
func (c WereadSyncConfig) Normalize() WereadSyncConfig {
	if c.IntervalMins < 0 {
		c.IntervalMins = WereadSyncOnLaunch
	}
	return c
}

// IntervalFromMeta parses the value kept in the store's meta table.
func WereadIntervalFromMeta(value string) WereadSyncConfig {
	n, err := strconv.Atoi(value)
	if err != nil {
		return WereadSyncConfig{IntervalMins: WereadSyncOnLaunch}
	}
	return WereadSyncConfig{IntervalMins: n}.Normalize()
}
