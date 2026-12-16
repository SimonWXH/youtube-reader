package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// The WeRead Skill documents one read-only entry point. This package builds
// requests for that URL only; tests swap the endpoint and HTTP client locally
// so no test ever reaches the real service.
const wereadGatewayURL = "https://i.weread.qq.com/api/agent/gateway"

// Every gateway request must report the Skill version in the flattened body.
const wereadSkillVersion = "1.0.6"

const (
	wereadNotebookPageSize = 20
	wereadReviewPageSize   = 20
	wereadMaxPages         = 100
	wereadMaxReplyBytes    = 8 << 20
)

// WereadFetchResult reports what one pass handed to the local store. Book and
// note counts are unique source IDs, so a repeated page cannot inflate them.
type WereadFetchResult struct {
	Books      int
	Highlights int
	Thoughts   int
	Reviews    int
}

// wereadGateway is a read-only client for the official Agent Gateway. It owns
// no credential: the caller injects one on each approved call. It reads no
// Secrets, environment variables or config files, and does no network I/O
// until a caller invokes a fetch. Tests set endpoint and client to an
// httptest server; production leaves them at the gateway defaults.
type wereadGateway struct {
	endpoint string
	client   *http.Client
	logf     func(string, ...any)
}

func newWereadGateway() *wereadGateway {
	return &wereadGateway{
		endpoint: wereadGatewayURL,
		client:   &http.Client{Timeout: 30 * time.Second},
		logf:     func(string, ...any) {},
	}
}

// FetchAndStoreWeread fetches the reader's notebook overview through the
// official Agent Gateway and saves it with the detail of the most recent
// books to the local store. detailLimit is how many recent books get their
// highlights, thoughts and reviews fetched; zero fetches the overview only.
//
// key comes from the caller, which obtains it from Secrets after approval.
// This package never stores it, reads it from disk or the environment, or
// writes it to a log. Any failed request aborts before the first save, so a
// partial pass cannot replace data that is already readable offline.
func FetchAndStoreWeread(ctx context.Context, store *Store, key string, detailLimit int) (WereadFetchResult, error) {
	return newWereadGateway().fetchAndStore(ctx, store, key, detailLimit)
}

func (g *wereadGateway) fetchAndStore(ctx context.Context, store *Store, key string, detailLimit int) (WereadFetchResult, error) {
	var zero WereadFetchResult
	if store == nil {
		return zero, fmt.Errorf("weread fetch: nil store")
	}
	if key == "" {
		return zero, fmt.Errorf("weread fetch: caller supplied an empty key")
	}

	books, err := g.fetchNotebooks(ctx, key)
	if err != nil {
		return zero, fmt.Errorf("weread fetch notebooks: %w", err)
	}
	if len(books) == 0 {
		if err := store.TouchWereadSync(ctx); err != nil {
			return zero, fmt.Errorf("weread store sync stamp: %w", err)
		}
		g.logf("weread fetch: empty notebook overview, store untouched")
		return zero, nil
	}

	notes := make([]WereadNote, 0)
	for _, book := range recentWereadBooks(books, detailLimit) {
		bookNotes, err := g.fetchBookNotes(ctx, key, book.BookID)
		if err != nil {
			// Return before the save block: an incomplete pass changes nothing.
			return zero, fmt.Errorf("weread fetch notes for %s: %w", book.BookID, err)
		}
		notes = append(notes, bookNotes...)
	}
	notes = dedupWereadNotes(notes)

	stamp := time.Now().UnixMilli()
	for i := range books {
		if books[i].UpdatedAt == 0 {
			books[i].UpdatedAt = stamp
		}
	}
	for i := range notes {
		if notes[i].UpdatedAt == 0 {
			notes[i].UpdatedAt = stamp
		}
	}

	// Both store methods upsert and never delete. Saving only after every
	// request succeeded keeps an offline shelf intact on a failed pass.
	if err := store.SaveWereadBooks(ctx, books); err != nil {
		return zero, fmt.Errorf("weread store books: %w", err)
	}
	if err := store.SaveWereadNotes(ctx, notes); err != nil {
		return zero, fmt.Errorf("weread store notes: %w", err)
	}
	// Record the completed pass only after the data is safely stored. The
	// stamp is bookkeeping, separate from note rows, as the store intends.
	if err := store.TouchWereadSync(ctx); err != nil {
		return zero, fmt.Errorf("weread store sync stamp: %w", err)
	}

	result := WereadFetchResult{Books: len(books)}
	for _, n := range notes {
		switch n.Kind {
		case WereadHighlight:
			result.Highlights++
		case WereadThought:
			result.Thoughts++
		case WereadReview:
			result.Reviews++
		}
	}
	g.logf("weread fetch: books=%d highlights=%d thoughts=%d reviews=%d",
		result.Books, result.Highlights, result.Thoughts, result.Reviews)
	return result, nil
}

// call posts one request with flattened business parameters and returns the
// raw reply for the local parsers. It checks both the HTTP status and the
// gateway's errcode envelope. No credential or request body is ever logged.
func (g *wereadGateway) call(ctx context.Context, key, apiName string, params map[string]any) ([]byte, error) {
	body := make(map[string]any, len(params)+2)
	body["api_name"] = apiName
	body["skill_version"] = wereadSkillVersion
	for name, value := range params {
		body[name] = value
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("weread encode %s: %w", apiName, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint, bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("weread request %s: %w", apiName, err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("weread gateway %s: %w", apiName, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, wereadMaxReplyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("weread read %s: %w", apiName, err)
	}
	if len(raw) > wereadMaxReplyBytes {
		return nil, fmt.Errorf("weread reply %s exceeds %d bytes", apiName, wereadMaxReplyBytes)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("weread gateway %s returned HTTP %d", apiName, resp.StatusCode)
	}

	var envelope struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("weread decode %s: %w", apiName, err)
	}
	if envelope.ErrCode != 0 {
		return nil, fmt.Errorf("weread gateway %s errcode=%d errmsg=%s",
			apiName, envelope.ErrCode, clipWereadErrMsg(envelope.ErrMsg))
	}
	g.logf("weread gateway %s: %d bytes", apiName, len(raw))
	return raw, nil
}

// fetchNotebooks pages with the last book's sort value until hasMore clears.
// A repeated book ID is kept once, and a cursor that stops advancing fails
// instead of looping forever.
func (g *wereadGateway) fetchNotebooks(ctx context.Context, key string) ([]WereadBook, error) {
	books := make([]WereadBook, 0)
	seen := make(map[string]bool)
	var cursor int64
	haveCursor := false
	for page := 0; page < wereadMaxPages; page++ {
		params := map[string]any{"count": wereadNotebookPageSize}
		if haveCursor {
			params["lastSort"] = cursor
		}
		raw, err := g.call(ctx, key, "/user/notebooks", params)
		if err != nil {
			return nil, err
		}
		pageBooks, hasMore, err := ParseWereadNotebooks(raw)
		if err != nil {
			return nil, err
		}
		for _, b := range pageBooks {
			if seen[b.BookID] {
				continue
			}
			seen[b.BookID] = true
			books = append(books, b)
		}
		if !hasMore {
			return books, nil
		}
		if len(pageBooks) == 0 {
			return nil, fmt.Errorf("weread notebooks page %d hasMore=1 but no books", page+1)
		}
		next := pageBooks[len(pageBooks)-1].Sort
		if haveCursor && next == cursor {
			return nil, fmt.Errorf("weread notebooks cursor stuck at %d", cursor)
		}
		cursor = next
		haveCursor = true
	}
	return nil, fmt.Errorf("weread notebooks exceeded %d pages", wereadMaxPages)
}

// fetchBookNotes reads highlights from /book/bookmarklist and pages thoughts
// and reviews from /review/list/mine with the returned synckey. The two detail
// APIs spell the book ID differently, so each request uses its own name.
func (g *wereadGateway) fetchBookNotes(ctx context.Context, key, bookID string) ([]WereadNote, error) {
	raw, err := g.call(ctx, key, "/book/bookmarklist", map[string]any{"bookId": bookID})
	if err != nil {
		return nil, err
	}
	highlights, err := ParseWereadBookmarks(bookID, raw)
	if err != nil {
		return nil, err
	}
	notes := make([]WereadNote, 0, len(highlights))
	notes = append(notes, highlights...)

	var syncKey int64
	for page := 0; page < wereadMaxPages; page++ {
		params := map[string]any{"bookid": bookID, "count": wereadReviewPageSize}
		if page > 0 {
			params["synckey"] = syncKey
		}
		raw, err := g.call(ctx, key, "/review/list/mine", params)
		if err != nil {
			return nil, err
		}
		pageNotes, hasMore, nextKey, err := ParseWereadReviews(bookID, raw)
		if err != nil {
			return nil, err
		}
		notes = append(notes, pageNotes...)
		if !hasMore {
			return dedupWereadNotes(notes), nil
		}
		if page > 0 && nextKey == syncKey {
			return nil, fmt.Errorf("weread reviews synckey stuck at %d for %s", syncKey, bookID)
		}
		syncKey = nextKey
	}
	return nil, fmt.Errorf("weread reviews exceeded %d pages for %s", wereadMaxPages, bookID)
}

// recentWereadBooks returns at most limit books in last-note order. Zero means
// the overview only; a negative limit keeps every book.
func recentWereadBooks(books []WereadBook, limit int) []WereadBook {
	if limit == 0 || len(books) == 0 {
		return nil
	}
	sorted := make([]WereadBook, len(books))
	copy(sorted, books)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Sort == sorted[j].Sort {
			return sorted[i].BookID < sorted[j].BookID
		}
		return sorted[i].Sort > sorted[j].Sort
	})
	if limit > 0 && limit < len(sorted) {
		sorted = sorted[:limit]
	}
	return sorted
}

func dedupWereadNotes(notes []WereadNote) []WereadNote {
	seen := make(map[string]bool, len(notes))
	out := make([]WereadNote, 0, len(notes))
	for _, n := range notes {
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	return out
}

// clipWereadErrMsg bounds a server-supplied message before it enters an error.
// No credential is ever part of that message.
func clipWereadErrMsg(s string) string {
	const maxRunes = 120
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}
