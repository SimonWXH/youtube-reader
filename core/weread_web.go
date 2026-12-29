package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// The web-cookie source talks to the same public endpoints the web reader
// uses. Tests override these two package variables with an httptest server;
// production keeps weread.qq.com.
var (
	wereadWebBaseURL    = "https://weread.qq.com"
	wereadWebHTTPClient = &http.Client{Timeout: 30 * time.Second}
)

const (
	WereadWebUserAgent       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
	wereadWebMaxReplyBytes   = 8 << 20
	wereadCookieDetailLimit  = 60
	wereadCookieConcurrency  = 4
	wereadCookieMaxDayReads  = 100000
	wereadPopularDefaultSize = 20
)

// ErrWereadCookieExpired reports a rejected or expired web cookie so the UI
// can ask the reader to sign in again instead of showing a generic failure.
var ErrWereadCookieExpired = errors.New("weread cookie expired")

// SetWereadWebEndpoint points the web-cookie source at another base URL and
// HTTP client, for tests and local proxies. The returned function restores
// the production endpoint.
func SetWereadWebEndpoint(baseURL string, client *http.Client) func() {
	oldURL, oldClient := wereadWebBaseURL, wereadWebHTTPClient
	if baseURL != "" {
		wereadWebBaseURL = baseURL
	}
	if client != nil {
		wereadWebHTTPClient = client
	}
	return func() {
		wereadWebBaseURL = oldURL
		wereadWebHTTPClient = oldClient
	}
}

// WereadPopularHighlight is one book-wide popular highlight (what many
// readers marked), separate from the reader's own highlights.
type WereadPopularHighlight struct {
	ID           string `json:"id"`
	BookID       string `json:"bookId"`
	ChapterUID   string `json:"chapterUid,omitempty"`
	ChapterTitle string `json:"chapterTitle,omitempty"`
	MarkText     string `json:"markText"`
	TotalCount   int    `json:"totalCount"`
	Range        string `json:"range,omitempty"`
	UpdatedAt    int64  `json:"updatedAt,omitempty"`
}

type wereadWebClient struct {
	baseURL string
	client  *http.Client

	mu     sync.Mutex
	cookie string
}

func newWereadWebClient(cookie string) *wereadWebClient {
	return &wereadWebClient{
		baseURL: strings.TrimRight(wereadWebBaseURL, "/"),
		client:  wereadWebHTTPClient,
		cookie:  strings.TrimSpace(cookie),
	}
}

// currentCookie returns the request header value after any server rotation.
// The value is personal data and must never be logged.
func (c *wereadWebClient) currentCookie() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cookie
}

// applySetCookieHeaders rotates the in-memory cookie from the response's
// Set-Cookie headers so later requests in the same pass use the renewed
// session instead of a stale snapshot.
func (c *wereadWebClient) applySetCookieHeaders(headers []string) {
	if len(headers) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if next, changed := mergeWereadCookie(c.cookie, headers); changed {
		c.cookie = next
	}
}

// mergeWereadCookie folds Set-Cookie name=value pairs into a Cookie header
// value. Existing names are replaced in place, new names join at the end,
// attributes are dropped, and empty or malformed values are ignored.
func mergeWereadCookie(current string, setCookies []string) (string, bool) {
	order := make([]string, 0)
	values := make(map[string]string)
	for _, part := range strings.Split(current, ";") {
		part = strings.TrimSpace(part)
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:eq])
		value := strings.TrimSpace(part[eq+1:])
		if name == "" || value == "" || strings.ContainsAny(name, " \t\r\n;=") || strings.ContainsAny(value, "\r\n;") {
			continue
		}
		if _, ok := values[name]; !ok {
			order = append(order, name)
		}
		values[name] = value
	}
	changed := false
	for _, header := range setCookies {
		if i := strings.IndexByte(header, ';'); i >= 0 {
			header = header[:i]
		}
		header = strings.TrimSpace(header)
		eq := strings.IndexByte(header, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(header[:eq])
		value := strings.TrimSpace(header[eq+1:])
		if name == "" || value == "" || strings.ContainsAny(name, " \t\r\n;=") || strings.ContainsAny(value, "\r\n;") {
			continue
		}
		if old, ok := values[name]; ok {
			if old == value {
				continue
			}
			values[name] = value
			changed = true
			continue
		}
		order = append(order, name)
		values[name] = value
		changed = true
	}
	if !changed {
		return current, false
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+values[name])
	}
	return strings.Join(parts, "; "), true
}

// rawGet sends one request with the current cookie and records any Set-Cookie
// rotation before returning the body and status. It performs no expiry
// classification, so the probe may call it without recursing. refererPath is
// the page path the web reader would send; empty uses "/".
func (c *wereadWebClient) rawGet(ctx context.Context, path string, query url.Values, refererPath string) ([]byte, int, error) {
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("weread web request %s: %w", path, err)
	}
	req.Header.Set("Cookie", c.currentCookie())
	req.Header.Set("User-Agent", WereadWebUserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	if refererPath == "" {
		refererPath = "/"
	}
	req.Header.Set("Referer", c.baseURL+refererPath)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("weread web %s: %w", path, err)
	}
	defer resp.Body.Close()
	c.applySetCookieHeaders(resp.Header.Values("Set-Cookie"))
	raw, err := io.ReadAll(io.LimitReader(resp.Body, wereadWebMaxReplyBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("weread web read %s: %w", path, err)
	}
	if len(raw) > wereadWebMaxReplyBytes {
		return nil, resp.StatusCode, fmt.Errorf("weread web reply %s exceeds %d bytes", path, wereadWebMaxReplyBytes)
	}
	return raw, resp.StatusCode, nil
}

// wereadEnvelopeCode reads the errcode shared by web replies and reports
// whether the body decoded as JSON at all.
func wereadEnvelopeCode(raw []byte) (code int, msg string, ok bool) {
	var envelope struct {
		ErrCode      int    `json:"errcode"`
		ErrCodeCamel int    `json:"errCode"`
		ErrMsg       string `json:"errmsg"`
		ErrMsgCamel  string `json:"errMsg"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return 0, "", false
	}
	code = envelope.ErrCode
	if code == 0 {
		code = envelope.ErrCodeCamel
	}
	msg = envelope.ErrMsg
	if msg == "" {
		msg = envelope.ErrMsgCamel
	}
	return code, msg, true
}

// probeCookieExpired makes one lightweight notebook request to decide whether
// a 401/403 means the cookie is truly expired or only that one endpoint
// refused the request. It never clears the stored cookie.
func (c *wereadWebClient) probeCookieExpired(ctx context.Context) (bool, error) {
	if strings.TrimSpace(c.currentCookie()) == "" {
		return true, nil
	}
	raw, status, err := c.rawGet(ctx, "/api/user/notebook", nil, "")
	if err != nil {
		return false, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return true, nil
	}
	if code, _, ok := wereadEnvelopeCode(raw); ok && code != 0 {
		return code == -2012 || code == -2010, nil
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return false, fmt.Errorf("HTTP %d", status)
	}
	return false, nil
}

func (c *wereadWebClient) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	return c.getWithReferer(ctx, path, query, "")
}

func (c *wereadWebClient) getWithReferer(ctx context.Context, path string, query url.Values, refererPath string) ([]byte, error) {
	raw, status, err := c.rawGet(ctx, path, query, refererPath)
	if err != nil {
		return nil, err
	}
	if code, msg, ok := wereadEnvelopeCode(raw); ok && code != 0 {
		if code == -2012 || code == -2010 {
			return nil, fmt.Errorf("%w: errcode=%d", ErrWereadCookieExpired, code)
		}
		return nil, fmt.Errorf("weread web %s errcode=%d errmsg=%s", path, code, clipWereadErrMsg(msg))
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		expired, probeErr := c.probeCookieExpired(ctx)
		if expired {
			return nil, fmt.Errorf("%w: HTTP %d", ErrWereadCookieExpired, status)
		}
		if probeErr != nil {
			return nil, fmt.Errorf("weread web %s returned HTTP %d; cookie probe could not confirm expiry: %v", path, status, probeErr)
		}
		return nil, fmt.Errorf("weread web %s returned HTTP %d", path, status)
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("weread web %s returned HTTP %d", path, status)
	}
	return raw, nil
}

// VerifyWereadCookie checks that the web cookie can read the notebook list.
// The cookie never leaves this package except on that request's header.
func VerifyWereadCookie(ctx context.Context, cookie string) error {
	if strings.TrimSpace(cookie) == "" {
		return fmt.Errorf("%w: empty cookie", ErrWereadCookieExpired)
	}
	raw, err := newWereadWebClient(cookie).get(ctx, "/api/user/notebook", nil)
	if err != nil {
		return err
	}
	var payload struct {
		Books *[]json.RawMessage `json:"books"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Books == nil {
		return fmt.Errorf("weread web notebook reply did not include books")
	}
	return nil
}

// wereadFlexInt accepts JSON numbers, numeric strings and booleans so a field
// that changes spelling between web builds still parses.
type wereadFlexInt int64

func (v *wereadFlexInt) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*v = 0
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		if s == "" || s == "null" {
			*v = 0
			return nil
		}
		var n json.Number
		if err := json.Unmarshal([]byte(s), &n); err != nil {
			return err
		}
		i, err := n.Int64()
		if err != nil {
			f, ferr := n.Float64()
			if ferr != nil {
				return err
			}
			i = int64(f)
		}
		*v = wereadFlexInt(i)
		return nil
	}
	if string(data) == "true" {
		*v = 1
		return nil
	}
	if string(data) == "false" {
		*v = 0
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	i, err := n.Int64()
	if err != nil {
		f, ferr := n.Float64()
		if ferr != nil {
			return err
		}
		i = int64(f)
	}
	*v = wereadFlexInt(i)
	return nil
}

type wereadShelfBookRaw struct {
	BookID          wereadFlexString `json:"bookId"`
	Title           string           `json:"title"`
	Author          string           `json:"author"`
	Cover           string           `json:"cover"`
	Category        string           `json:"category"`
	Publisher       string           `json:"publisher"`
	ReadingProgress wereadFlexInt    `json:"readingProgress"`
	MarkedStatus    wereadFlexInt    `json:"markedStatus"`
	FinishReading   wereadFlexInt    `json:"finishReading"`
	Finished        wereadFlexInt    `json:"finished"`
	ReadUpdateTime  wereadFlexInt    `json:"readUpdateTime"`
	UpdateTime      wereadFlexInt    `json:"updateTime"`
	Sort            wereadFlexInt    `json:"sort"`
	Book            *struct {
		Title     string `json:"title"`
		Author    string `json:"author"`
		Cover     string `json:"cover"`
		Publisher string `json:"publisher"`
	} `json:"book"`
}

type wereadShelfPayload struct {
	Books []wereadShelfBookRaw `json:"books"`
}

// wereadPrimaryCategory keeps the first segment of the shelf's dashed
// category path, the same primary classification the web shelf shows.
func wereadPrimaryCategory(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if i := strings.Index(value, "-"); i >= 0 {
		value = value[:i]
	}
	return strings.TrimSpace(value)
}

// ParseWereadShelf decodes /web/shelf/sync books into local book rows. Public
// account entries (MP_WXS_...) are skipped because they are not books.
func ParseWereadShelf(data []byte) ([]WereadBook, error) {
	var payload wereadShelfPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse weread shelf: %w", err)
	}
	out := make([]WereadBook, 0, len(payload.Books))
	for _, b := range payload.Books {
		bookID := string(b.BookID)
		if bookID == "" || strings.HasPrefix(bookID, "MP_WXS_") {
			continue
		}
		title := b.Title
		author := b.Author
		cover := b.Cover
		if b.Book != nil {
			if title == "" {
				title = b.Book.Title
			}
			if author == "" {
				author = b.Book.Author
			}
			if cover == "" {
				cover = b.Book.Cover
			}
		}
		sortValue := int64(b.Sort)
		if int64(b.ReadUpdateTime) > sortValue {
			sortValue = int64(b.ReadUpdateTime)
		}
		if int64(b.UpdateTime) > sortValue {
			sortValue = int64(b.UpdateTime)
		}
		publisher := strings.TrimSpace(b.Publisher)
		if publisher == "" && b.Book != nil {
			publisher = strings.TrimSpace(b.Book.Publisher)
		}
		finished := int64(b.FinishReading) != 0 || int64(b.Finished) != 0 || int64(b.MarkedStatus) == 1
		out = append(out, WereadBook{
			ID:              NewWereadBookID(bookID),
			BookID:          bookID,
			Title:           title,
			Author:          author,
			CoverURL:        cover,
			Category:        wereadPrimaryCategory(b.Category),
			Publisher:       publisher,
			ReadingProgress: int(b.ReadingProgress),
			MarkedStatus:    int(b.MarkedStatus),
			Sort:            sortValue,
			Finished:        finished,
		})
	}
	return out, nil
}

// mergeWereadBooks combines shelf rows with notebook rows: the shelf supplies
// the full library and categories, the notebook list supplies note counts and
// the last-note sort value. Neither source can blank a field the other has.
func mergeWereadBooks(shelf, notebooks []WereadBook) []WereadBook {
	byID := make(map[string]int, len(shelf)+len(notebooks))
	out := make([]WereadBook, 0, len(shelf)+len(notebooks))
	add := func(b WereadBook) int {
		if b.BookID == "" {
			return -1
		}
		if b.ID == "" {
			b.ID = NewWereadBookID(b.BookID)
		}
		if idx, ok := byID[b.BookID]; ok {
			cur := &out[idx]
			if cur.Title == "" {
				cur.Title = b.Title
			}
			if cur.Author == "" {
				cur.Author = b.Author
			}
			if cur.CoverURL == "" {
				cur.CoverURL = b.CoverURL
			}
			if cur.Category == "" {
				cur.Category = b.Category
			}
			if cur.Publisher == "" {
				cur.Publisher = b.Publisher
			}
			if b.ReadingProgress > cur.ReadingProgress {
				cur.ReadingProgress = b.ReadingProgress
			}
			if b.MarkedStatus > cur.MarkedStatus {
				cur.MarkedStatus = b.MarkedStatus
			}
			if b.NoteCount > cur.NoteCount {
				cur.NoteCount = b.NoteCount
			}
			if b.ReviewCount > cur.ReviewCount {
				cur.ReviewCount = b.ReviewCount
			}
			if b.BookmarkCount > cur.BookmarkCount {
				cur.BookmarkCount = b.BookmarkCount
			}
			if b.Sort > cur.Sort {
				cur.Sort = b.Sort
			}
			if b.ReadingTime > cur.ReadingTime {
				cur.ReadingTime = b.ReadingTime
			}
			if b.TotalReadDay > cur.TotalReadDay {
				cur.TotalReadDay = b.TotalReadDay
			}
			if b.LastReadDate > cur.LastReadDate {
				cur.LastReadDate = b.LastReadDate
			}
			cur.Finished = cur.Finished || b.Finished
			return idx
		}
		idx := len(out)
		byID[b.BookID] = idx
		out = append(out, b)
		return idx
	}
	for _, b := range shelf {
		add(b)
	}
	for _, b := range notebooks {
		add(b)
	}
	return out
}

type wereadReadInfoPayload struct {
	ReadingTime     wereadFlexInt `json:"readingTime"`
	TotalReadDay    wereadFlexInt `json:"totalReadDay"`
	ReadingProgress wereadFlexInt `json:"readingProgress"`
	MarkedStatus    wereadFlexInt `json:"markedStatus"`
	FinishedDate    wereadFlexInt `json:"finishedDate"`
	ReadDetail      struct {
		Data []struct {
			ReadDate wereadFlexInt `json:"readDate"`
			ReadTime wereadFlexInt `json:"readTime"`
		} `json:"data"`
	} `json:"readDetail"`
}

// wereadDayKey turns the several date spellings the read-info endpoint uses
// into YYYYMMDD: an 8-digit date, Unix seconds or Unix milliseconds.
func wereadDayKey(v int64) int {
	if v >= 19000101 && v <= 29991231 {
		return int(v)
	}
	var t time.Time
	switch {
	case v > 1e12:
		t = time.UnixMilli(v)
	case v > 1e9:
		t = time.Unix(v, 0)
	default:
		return 0
	}
	return t.Year()*10000 + int(t.Month())*100 + t.Day()
}

// ParseWereadReadInfo decodes /web/book/readinfo into the book's total seconds,
// days and per-day reading rows. The days list is bounded so a malformed
// reply cannot grow memory without limit.
func ParseWereadReadInfo(bookID string, data []byte) (readingTime int64, totalReadDay int, progress int, finished bool, lastReadDate int64, days []WereadReadingDay, err error) {
	var payload wereadReadInfoPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return 0, 0, 0, false, 0, nil, fmt.Errorf("parse weread read info: %w", err)
	}
	readingTime = int64(payload.ReadingTime)
	totalReadDay = int(payload.TotalReadDay)
	progress = int(payload.ReadingProgress)
	finished = int64(payload.FinishedDate) > 0 || int64(payload.MarkedStatus) == 1
	seen := make(map[int]bool, len(payload.ReadDetail.Data))
	for _, row := range payload.ReadDetail.Data {
		if len(days) >= wereadCookieMaxDayReads {
			break
		}
		day := wereadDayKey(int64(row.ReadDate))
		if day <= 0 {
			continue
		}
		seconds := int64(row.ReadTime)
		if seconds < 0 {
			seconds = 0
		}
		if seen[day] {
			for i := range days {
				if days[i].Day == day {
					days[i].Seconds += seconds
					break
				}
			}
		} else {
			seen[day] = true
			days = append(days, WereadReadingDay{BookID: bookID, Day: day, Seconds: seconds})
		}
		if int64(day) > lastReadDate {
			lastReadDate = int64(day)
		}
	}
	return readingTime, totalReadDay, progress, finished, lastReadDate, days, nil
}

type wereadPopularRaw struct {
	BookmarkID   string           `json:"bookmarkId"`
	ChapterUID   wereadFlexString `json:"chapterUid"`
	ChapterTitle string           `json:"chapterTitle"`
	MarkText     string           `json:"markText"`
	TotalCount   wereadFlexInt    `json:"totalCount"`
	Range        string           `json:"range"`
}

type wereadPopularPayload struct {
	Items         []wereadPopularRaw `json:"items"`
	Chapters      []wereadChapter    `json:"chapters"`
	BestBookMarks *struct {
		Items    []wereadPopularRaw `json:"items"`
		Chapters []wereadChapter    `json:"chapters"`
	} `json:"bestBookMarks"`
}

// ParseWereadPopularHighlights decodes /web/book/bestbookmarks. Both the
// nested bestBookMarks object and a flat items array are accepted.
func ParseWereadPopularHighlights(bookID string, data []byte, limit int) ([]WereadPopularHighlight, error) {
	var payload wereadPopularPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse weread popular highlights: %w", err)
	}
	rawItems := payload.Items
	chapters := payload.Chapters
	if payload.BestBookMarks != nil {
		if len(payload.BestBookMarks.Items) > 0 {
			rawItems = payload.BestBookMarks.Items
		}
		if len(payload.BestBookMarks.Chapters) > 0 {
			chapters = payload.BestBookMarks.Chapters
		}
	}
	chapterNames := make(map[string]string, len(chapters))
	for _, c := range chapters {
		chapterNames[string(c.ChapterUID)] = c.Title
	}
	out := make([]WereadPopularHighlight, 0, len(rawItems))
	for i, item := range rawItems {
		if strings.TrimSpace(item.MarkText) == "" {
			continue
		}
		id := item.BookmarkID
		if id == "" {
			id = fmt.Sprintf("%s:%d:%s", bookID, i, item.Range)
		}
		title := item.ChapterTitle
		if title == "" {
			title = chapterNames[string(item.ChapterUID)]
		}
		out = append(out, WereadPopularHighlight{
			ID:           "pop:" + bookID + ":" + id,
			BookID:       bookID,
			ChapterUID:   string(item.ChapterUID),
			ChapterTitle: title,
			MarkText:     item.MarkText,
			TotalCount:   int(item.TotalCount),
			Range:        item.Range,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TotalCount == out[j].TotalCount {
			return out[i].ID < out[j].ID
		}
		return out[i].TotalCount > out[j].TotalCount
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// FetchWereadPopularHighlights fetches and caches one book's popular
// highlights through the web cookie source. A server-side cookie rotation is
// stored locally so the next sync keeps the renewed session.
func FetchWereadPopularHighlights(ctx context.Context, store *Store, cookie, bookID string, limit int) ([]WereadPopularHighlight, error) {
	if store == nil {
		return nil, fmt.Errorf("weread popular: nil store")
	}
	if strings.TrimSpace(bookID) == "" {
		return nil, fmt.Errorf("weread popular: empty book id")
	}
	if limit <= 0 {
		limit = wereadPopularDefaultSize
	}
	q := url.Values{}
	q.Set("bookId", bookID)
	q.Set("count", fmt.Sprintf("%d", limit))
	client := newWereadWebClient(cookie)
	raw, err := client.get(ctx, "/web/book/bestbookmarks", q)
	if err != nil {
		return nil, err
	}
	items, err := ParseWereadPopularHighlights(bookID, raw, limit)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	for i := range items {
		items[i].UpdatedAt = now
	}
	if err := store.SaveWereadPopularHighlights(ctx, bookID, items); err != nil {
		return nil, fmt.Errorf("weread popular store: %w", err)
	}
	if final := client.currentCookie(); final != "" && final != cookie {
		if err := store.SetWereadCookie(ctx, final); err != nil {
			return nil, fmt.Errorf("weread popular cookie store: %w", err)
		}
	}
	return items, nil
}

type wereadBookDetail struct {
	book        WereadBook
	notes       []WereadNote
	days        []WereadReadingDay
	haveDetails bool
}

func (c *wereadWebClient) fetchNotebooks(ctx context.Context) ([]WereadBook, error) {
	raw, err := c.get(ctx, "/api/user/notebook", nil)
	if err != nil {
		return nil, err
	}
	books, _, err := ParseWereadNotebooks(raw)
	return books, err
}

func (c *wereadWebClient) fetchShelf(ctx context.Context) ([]WereadBook, error) {
	raw, err := c.get(ctx, "/web/shelf/sync", nil)
	if err != nil {
		return nil, err
	}
	return ParseWereadShelf(raw)
}

// wereadBookInfoPayload is the /web/book/info reply. Some replies put the
// metadata at the top level and some under a nested book object.
type wereadBookInfoPayload struct {
	BookID string `json:"bookId"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Cover  string `json:"cover"`
	Book   *struct {
		Title  string `json:"title"`
		Author string `json:"author"`
		Cover  string `json:"cover"`
	} `json:"book"`
}

// ParseWereadBookInfo decodes /web/book/info into the title, author and cover
// the shelf reply may have omitted.
func ParseWereadBookInfo(data []byte) (title, author, cover string, err error) {
	var payload wereadBookInfoPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", "", "", fmt.Errorf("parse weread book info: %w", err)
	}
	title, author, cover = payload.Title, payload.Author, payload.Cover
	if payload.Book != nil {
		if title == "" {
			title = payload.Book.Title
		}
		if author == "" {
			author = payload.Book.Author
		}
		if cover == "" {
			cover = payload.Book.Cover
		}
	}
	return title, author, cover, nil
}

func (c *wereadWebClient) fetchBookInfo(ctx context.Context, bookID string) (title, author, cover string, err error) {
	q := url.Values{}
	q.Set("bookId", bookID)
	raw, err := c.get(ctx, "/web/book/info", q)
	if err != nil {
		return "", "", "", err
	}
	return ParseWereadBookInfo(raw)
}

// fillMissingCovers asks /web/book/info for books whose shelf reply carried
// no cover. A per-book lookup failure only leaves that cover empty; a
// confirmed expired cookie aborts the rest and is returned so the pass can
// stop before hammering the endpoint.
func (c *wereadWebClient) fillMissingCovers(ctx context.Context, books []WereadBook, onlyBookID string) error {
	positions := make([]int, 0)
	for i := range books {
		if strings.TrimSpace(books[i].CoverURL) != "" {
			continue
		}
		if onlyBookID != "" && books[i].BookID != onlyBookID {
			continue
		}
		positions = append(positions, i)
	}
	if len(positions) == 0 {
		return nil
	}
	var (
		wg           sync.WaitGroup
		mu           sync.Mutex
		cancelOnce   sync.Once
		expiredError error
	)
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, wereadCookieConcurrency)
	for _, idx := range positions {
		idx := idx
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			title, author, cover, err := c.fetchBookInfo(workCtx, books[idx].BookID)
			if err != nil {
				if errors.Is(err, ErrWereadCookieExpired) {
					mu.Lock()
					if expiredError == nil {
						expiredError = err
					}
					mu.Unlock()
					cancelOnce.Do(cancel)
				}
				return
			}
			mu.Lock()
			if strings.TrimSpace(books[idx].Title) == "" {
				books[idx].Title = title
			}
			if strings.TrimSpace(books[idx].Author) == "" {
				books[idx].Author = author
			}
			if strings.TrimSpace(books[idx].CoverURL) == "" {
				books[idx].CoverURL = cover
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	return expiredError
}

func (c *wereadWebClient) fetchBookDetail(ctx context.Context, bookID string) (wereadBookDetail, error) {
	var detail wereadBookDetail
	detail.book = WereadBook{ID: NewWereadBookID(bookID), BookID: bookID}

	infoQuery := url.Values{}
	infoQuery.Set("bookId", bookID)
	infoQuery.Set("readingDetail", "1")
	infoQuery.Set("readingBookIndex", "1")
	infoQuery.Set("finishedDate", "1")
	rawInfo, err := c.get(ctx, "/web/book/readinfo", infoQuery)
	if err != nil {
		// A book without a read-info record still keeps its notes; only an
		// expired sign-in stops the pass.
		if errors.Is(err, ErrWereadCookieExpired) {
			return detail, err
		}
	} else {
		readingTime, totalReadDay, progress, finished, lastReadDate, days, parseErr := ParseWereadReadInfo(bookID, rawInfo)
		if parseErr != nil {
			return detail, parseErr
		}
		detail.book.ReadingTime = readingTime
		detail.book.TotalReadDay = totalReadDay
		detail.book.ReadingProgress = progress
		detail.book.Finished = finished
		detail.book.LastReadDate = lastReadDate
		detail.days = days
	}

	bmQuery := url.Values{}
	bmQuery.Set("bookId", bookID)
	bmQuery.Set("type", "1")
	// bookmarklist answers with an empty JSON object when Referer is the site
	// root; the reader page referer returns the real highlight payload.
	rawBookmarks, err := c.getWithReferer(ctx, "/web/book/bookmarklist", bmQuery, "/web/reader/"+url.PathEscape(bookID))
	if err != nil {
		return detail, err
	}
	highlights, err := ParseWereadBookmarks(bookID, rawBookmarks)
	if err != nil {
		return detail, err
	}
	detail.notes = append(detail.notes, highlights...)

	var syncKey int64
	for page := 0; page < wereadMaxPages; page++ {
		rq := url.Values{}
		rq.Set("bookId", bookID)
		rq.Set("listType", "11")
		rq.Set("mine", "1")
		rq.Set("count", "100")
		rq.Set("listMode", "2")
		rq.Set("maxIdx", "0")
		rq.Set("synckey", fmt.Sprintf("%d", syncKey))
		rawReviews, err := c.get(ctx, "/web/review/list", rq)
		if err != nil {
			return detail, err
		}
		pageNotes, hasMore, nextKey, err := ParseWereadReviews(bookID, rawReviews)
		if err != nil {
			return detail, err
		}
		detail.notes = append(detail.notes, pageNotes...)
		if !hasMore {
			break
		}
		if page > 0 && nextKey == syncKey {
			return detail, fmt.Errorf("weread web reviews synckey stuck at %d for %s", syncKey, bookID)
		}
		syncKey = nextKey
	}
	detail.notes = dedupWereadNotes(detail.notes)
	detail.haveDetails = true
	return detail, nil
}

// WereadWebSyncOutcome reports one web-cookie sync pass. Cookie is the
// request cookie after any Set-Cookie rotation and is personal data: callers
// store it locally and never log or sync it. FailedBooks counts books whose
// detail fetch failed while the rest of the pass was still saved.
type WereadWebSyncOutcome struct {
	Result      WereadFetchResult
	Cookie      string
	FailedBooks int
}

// SyncWereadWeb syncs the shelf, notebooks and recent books' highlights,
// thoughts, reading time and daily reading records through the web cookie
// source. detailLimit limits how many books get the per-book detail calls:
// books with highlights, thoughts or bookmarks are chosen first, then the most
// recently read books fill the rest. Zero uses wereadCookieDetailLimit and a
// negative limit fetches every book. A non-empty targetBookID syncs only that
// book's details while refreshing the shelf and notebook metadata. A failed
// book is skipped and the rest of the pass is still saved, and a confirmed
// expired cookie never clears the stored cookie.
func SyncWereadWeb(ctx context.Context, store *Store, cookie, targetBookID string, detailLimit int) (out WereadWebSyncOutcome, err error) {
	if store == nil {
		return out, fmt.Errorf("weread web fetch: nil store")
	}
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return out, fmt.Errorf("%w: empty cookie", ErrWereadCookieExpired)
	}
	targetBookID = strings.TrimSpace(targetBookID)
	client := newWereadWebClient(cookie)
	out.Cookie = cookie
	defer func() { out.Cookie = client.currentCookie() }()

	notebooks, err := client.fetchNotebooks(ctx)
	if err != nil {
		return out, fmt.Errorf("weread web notebooks: %w", err)
	}
	shelf, err := client.fetchShelf(ctx)
	if err != nil {
		return out, fmt.Errorf("weread web shelf: %w", err)
	}
	books := mergeWereadBooks(shelf, notebooks)
	targetIdx := -1
	if targetBookID != "" {
		for i := range books {
			if books[i].BookID == targetBookID {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			books = append(books, WereadBook{ID: NewWereadBookID(targetBookID), BookID: targetBookID})
			targetIdx = len(books) - 1
		}
	}
	if len(books) == 0 {
		if err := store.TouchWereadSync(ctx); err != nil {
			return out, fmt.Errorf("weread store sync stamp: %w", err)
		}
		return out, nil
	}

	coverScope := ""
	if targetBookID != "" {
		coverScope = targetBookID
	}
	coverExpired := client.fillMissingCovers(ctx, books, coverScope)

	order := make([]int, 0, len(books))
	if targetBookID != "" {
		order = append(order, targetIdx)
	} else {
		if detailLimit == 0 {
			detailLimit = wereadCookieDetailLimit
		}
		ids := make([]int, len(books))
		for i := range ids {
			ids[i] = i
		}
		sort.SliceStable(ids, func(i, j int) bool {
			a, b := books[ids[i]], books[ids[j]]
			if a.Sort == b.Sort {
				return a.BookID < b.BookID
			}
			return a.Sort > b.Sort
		})
		if detailLimit > 0 && len(ids) > detailLimit {
			selected := make([]int, 0, detailLimit)
			picked := make([]bool, len(books))
			for _, idx := range ids {
				b := books[idx]
				if b.NoteCount > 0 || b.ReviewCount > 0 || b.BookmarkCount > 0 {
					selected = append(selected, idx)
					picked[idx] = true
					if len(selected) == detailLimit {
						break
					}
				}
			}
			for _, idx := range ids {
				if len(selected) == detailLimit {
					break
				}
				if !picked[idx] {
					selected = append(selected, idx)
				}
			}
			ids = selected
		}
		order = ids
	}

	details := make([]wereadBookDetail, len(order))
	errs := make([]error, len(order))
	if coverExpired == nil {
		sem := make(chan struct{}, wereadCookieConcurrency)
		var wg sync.WaitGroup
		var cancelOnce sync.Once
		workCtx, cancel := context.WithCancel(ctx)
		for pos, idx := range order {
			pos, idx := pos, idx
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				d, err := client.fetchBookDetail(workCtx, books[idx].BookID)
				details[pos] = d
				errs[pos] = err
				if errors.Is(err, ErrWereadCookieExpired) {
					cancelOnce.Do(cancel)
				}
			}()
		}
		wg.Wait()
		cancel()
	}

	var (
		notes        []WereadNote
		days         []WereadReadingDay
		failed       int
		firstBookErr error
		expiredErr   = coverExpired
	)
	for pos, idx := range order {
		if errs[pos] != nil {
			failed++
			if errors.Is(errs[pos], ErrWereadCookieExpired) && expiredErr == nil {
				expiredErr = errs[pos]
			}
			if firstBookErr == nil {
				firstBookErr = fmt.Errorf("weread web detail for %s: %w", books[idx].BookID, errs[pos])
			}
			continue
		}
		d := details[pos]
		if !d.haveDetails {
			continue
		}
		b := &books[idx]
		if d.book.ReadingTime > b.ReadingTime {
			b.ReadingTime = d.book.ReadingTime
		}
		if d.book.TotalReadDay > b.TotalReadDay {
			b.TotalReadDay = d.book.TotalReadDay
		}
		if d.book.ReadingProgress > b.ReadingProgress {
			b.ReadingProgress = d.book.ReadingProgress
		}
		if d.book.LastReadDate > b.LastReadDate {
			b.LastReadDate = d.book.LastReadDate
		}
		b.Finished = b.Finished || d.book.Finished
		notes = append(notes, d.notes...)
		days = append(days, d.days...)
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
	if err := store.SaveWereadBooks(ctx, books); err != nil {
		return out, fmt.Errorf("weread store books: %w", err)
	}
	if err := store.SaveWereadNotes(ctx, notes); err != nil {
		return out, fmt.Errorf("weread store notes: %w", err)
	}
	if err := store.SaveWereadReadingDays(ctx, days); err != nil {
		return out, fmt.Errorf("weread store reading days: %w", err)
	}
	if err := store.TouchWereadSync(ctx); err != nil {
		return out, fmt.Errorf("weread store sync stamp: %w", err)
	}
	out.Result = WereadFetchResult{Books: len(books)}
	out.FailedBooks = failed
	for _, n := range notes {
		switch n.Kind {
		case WereadHighlight:
			out.Result.Highlights++
		case WereadThought:
			out.Result.Thoughts++
		case WereadReview:
			out.Result.Reviews++
		}
	}
	if expiredErr != nil {
		return out, fmt.Errorf("weread web detail: %w", expiredErr)
	}
	if failed > 0 && failed == len(order) {
		return out, firstBookErr
	}
	return out, nil
}

// FetchAndStoreWereadCookie keeps the older result-only signature, and stores
// any cookie rotation locally after a successful pass.
func FetchAndStoreWereadCookie(ctx context.Context, store *Store, cookie string, detailLimit int) (WereadFetchResult, error) {
	out, err := SyncWereadWeb(ctx, store, cookie, "", detailLimit)
	if err == nil && store != nil && out.Cookie != "" && out.Cookie != strings.TrimSpace(cookie) {
		if saveErr := store.SetWereadCookie(ctx, out.Cookie); saveErr != nil {
			return out.Result, fmt.Errorf("weread store cookie: %w", saveErr)
		}
	}
	return out.Result, err
}
