package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const testWereadFakeCookie = "wr_skey=FAKE-DO-NOT-USE; wr_vid=1"

func TestWereadWebCookieSyncStoresShelfStatsNotesAndPopular(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	var sawNotebook, sawShelf, sawReadInfo, sawBookmarks, sawReviews, sawPopular bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Cookie"); got != testWereadFakeCookie {
			t.Errorf("Cookie header = %q, want the fake cookie", got)
		}
		if got := r.Header.Get("User-Agent"); !strings.Contains(got, "Mozilla") {
			t.Errorf("User-Agent = %q, want browser-like", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/user/notebook":
			sawNotebook = true
			io.WriteString(w, `{"books":[
				{"bookId":"b1","book":{"title":"书名一","author":"作者一","cover":"https://img.example/1.jpg"},"reviewCount":2,"noteCount":3,"bookmarkCount":1,"readingProgress":10,"markedStatus":0,"sort":100},
				{"bookId":"b2","book":{"title":"书名二","author":"作者二","cover":"https://img.example/2.jpg"},"reviewCount":0,"noteCount":0,"bookmarkCount":0,"readingProgress":0,"markedStatus":0,"sort":200}
			]}`)
		case "/web/shelf/sync":
			sawShelf = true
			io.WriteString(w, `{"books":[
				{"bookId":"b1","title":"书名一","author":"作者一","cover":"https://img.example/1.jpg","category":"个人成长-励志","readingProgress":5,"finishReading":0,"readUpdateTime":100},
				{"bookId":"b2","title":"书名二","author":"作者二","cover":"https://img.example/2.jpg","category":"文学-小说","readingProgress":100,"finishReading":1,"readUpdateTime":200},
				{"bookId":"MP_WXS_1","title":"公众号","category":"公众号"}
			]}`)
		case "/web/book/readinfo":
			sawReadInfo = true
			switch r.URL.Query().Get("bookId") {
			case "b1":
				io.WriteString(w, `{"readingTime":22440,"totalReadDay":18,"readingProgress":34,"markedStatus":0,"readDetail":{"data":[{"readDate":20261217,"readTime":600},{"readDate":20261218,"readTime":300}]}}`)
			case "b2":
				io.WriteString(w, `{"readingTime":1620,"totalReadDay":2,"readingProgress":100,"markedStatus":1,"finishedDate":20261218,"readDetail":{"data":[{"readDate":20261218,"readTime":1620}]}}`)
			default:
				http.Error(w, "bad book", http.StatusBadRequest)
			}
		case "/web/book/bookmarklist":
			sawBookmarks = true
			bookID := r.URL.Query().Get("bookId")
			fmt.Fprintf(w, `{"updated":[{"bookmarkId":"bm-%s","bookId":"%s","chapterUid":1,"markText":"划线内容 %s","createTime":1797590000000,"type":1,"range":"100-120"}],"chapters":[{"chapterUid":1,"chapterIdx":1,"title":"第一章"}]}`, bookID, bookID, bookID)
		case "/web/review/list":
			sawReviews = true
			bookID := r.URL.Query().Get("bookId")
			fmt.Fprintf(w, `{"totalCount":1,"hasMore":0,"synckey":0,"reviews":[{"review":{"reviewId":"rv-%s","content":"想法 %s","abstract":"原文","chapterUid":1,"chapterIdx":1,"chapterName":"第一章","createTime":1797590000000}}]}`, bookID, bookID)
		case "/web/book/bestbookmarks":
			sawPopular = true
			if r.URL.Query().Get("bookId") != "b1" {
				t.Errorf("popular bookId = %q, want b1", r.URL.Query().Get("bookId"))
			}
			io.WriteString(w, `{"bestBookMarks":{"chapters":[{"chapterUid":1,"title":"第一章"}],"items":[
				{"bookmarkId":"p1","chapterUid":1,"markText":"热门一","totalCount":12,"range":"1-2"},
				{"bookmarkId":"p2","chapterUid":1,"markText":"热门二","totalCount":30,"range":"3-4"}
			]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	if err := VerifyWereadCookie(ctx, testWereadFakeCookie); err != nil {
		t.Fatalf("VerifyWereadCookie: %v", err)
	}
	result, err := FetchAndStoreWereadCookie(ctx, store, testWereadFakeCookie, -1)
	if err != nil {
		t.Fatalf("FetchAndStoreWereadCookie: %v", err)
	}
	if !sawNotebook || !sawShelf || !sawReadInfo || !sawBookmarks || !sawReviews {
		t.Fatalf("missing endpoint calls: notebook=%v shelf=%v readinfo=%v bookmarks=%v reviews=%v",
			sawNotebook, sawShelf, sawReadInfo, sawBookmarks, sawReviews)
	}
	if result.Books != 2 {
		t.Fatalf("result.Books = %d, want 2 (MP_WXS_ skipped)", result.Books)
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]WereadBook{}
	for _, b := range books {
		byID[b.BookID] = b
	}
	if len(byID) != 2 {
		t.Fatalf("stored books = %d, want 2", len(byID))
	}
	b1 := byID["b1"]
	if b1.Category != "个人成长" {
		t.Errorf("b1.Category = %q, want 个人成长", b1.Category)
	}
	if b1.ReadingTime != 22440 || b1.TotalReadDay != 18 || b1.ReadingProgress != 34 || b1.LastReadDate != 20261218 {
		t.Errorf("b1 stats = %+v", b1)
	}
	if b1.NoteCount != 3 || b1.ReviewCount != 2 {
		t.Errorf("notebook counts not merged: note=%d review=%d", b1.NoteCount, b1.ReviewCount)
	}
	if !byID["b2"].Finished {
		t.Errorf("b2 should be finished: %+v", byID["b2"])
	}
	days, err := store.ListWereadReadingDays(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 3 {
		t.Fatalf("reading days = %d, want 3: %+v", len(days), days)
	}
	notes, err := store.ListWereadNotes(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	highlights, thoughts := 0, 0
	for _, n := range notes {
		switch n.Kind {
		case WereadHighlight:
			highlights++
		case WereadThought:
			thoughts++
		}
	}
	if highlights != 2 || thoughts != 2 {
		t.Fatalf("notes highlights=%d thoughts=%d, want 2 and 2", highlights, thoughts)
	}

	items, err := FetchWereadPopularHighlights(ctx, store, testWereadFakeCookie, "b1", 0)
	if err != nil {
		t.Fatalf("FetchWereadPopularHighlights: %v", err)
	}
	if !sawPopular || len(items) != 2 || items[0].MarkText != "热门二" || items[0].TotalCount != 30 {
		t.Fatalf("popular items = %+v", items)
	}
	stored, err := store.ListWereadPopularHighlights(ctx, "b1")
	if err != nil || len(stored) != 2 || stored[0].ID != "pop:b1:p2" {
		t.Fatalf("stored popular = %+v err=%v", stored, err)
	}

	if err := store.SetWereadCookie(ctx, testWereadFakeCookie); err != nil {
		t.Fatal(err)
	}
	if got := store.GetWereadCookie(ctx); got != testWereadFakeCookie {
		t.Fatal("saved cookie did not read back")
	}
	if err := store.ClearWereadCookie(ctx); err != nil {
		t.Fatal(err)
	}
	if got := store.GetWereadCookie(ctx); got != "" {
		t.Fatalf("cookie after clear = %q, want empty", got)
	}
}

func TestWereadWebCookieExpiredNeverEchoesCookieOrChangesStore(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	before := WereadBook{ID: NewWereadBookID("old"), BookID: "old", Title: "旧书", UpdatedAt: 1}
	if err := store.SaveWereadBooks(ctx, []WereadBook{before}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"errcode":-2012,"errmsg":"登录超时"}`)
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	_, err := FetchAndStoreWereadCookie(ctx, store, testWereadFakeCookie, -1)
	if !errors.Is(err, ErrWereadCookieExpired) {
		t.Fatalf("error = %v, want ErrWereadCookieExpired", err)
	}
	if strings.Contains(err.Error(), "FAKE-DO-NOT-USE") {
		t.Fatal("error echoed the cookie value")
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 || books[0].BookID != "old" {
		t.Fatalf("failed sync changed stored books: %+v", books)
	}
	if err := VerifyWereadCookie(ctx, testWereadFakeCookie); !errors.Is(err, ErrWereadCookieExpired) {
		t.Fatalf("VerifyWereadCookie error = %v, want expired", err)
	}
}

func TestWereadShelfReadInfoAndPopularParsers(t *testing.T) {
	shelf, err := ParseWereadShelf([]byte(`{"books":[
		{"bookId":"x1","title":"甲","category":"文学-小说","readUpdateTime":123},
		{"bookId":"MP_WXS_9","title":"号"},
		{"bookId":"x2","book":{"title":"乙","author":"作者"},"finishReading":true}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(shelf) != 2 {
		t.Fatalf("shelf len = %d, want 2", len(shelf))
	}
	if shelf[0].Category != "文学" || shelf[0].Sort != 123 {
		t.Errorf("x1 = %+v", shelf[0])
	}
	if shelf[1].Title != "乙" || shelf[1].Author != "作者" || !shelf[1].Finished {
		t.Errorf("x2 = %+v", shelf[1])
	}

	if got := wereadDayKey(20261218); got != 20261218 {
		t.Errorf("wereadDayKey(8-digit) = %d, want 20261218", got)
	}
	if got := wereadDayKey(0); got != 0 {
		t.Errorf("wereadDayKey(0) = %d, want 0", got)
	}

	readingTime, days, progress, finished, lastDay, rows, err := ParseWereadReadInfo("b1", []byte(`{
		"readingTime":3600,"totalReadDay":3,"readingProgress":42,"markedStatus":1,
		"readDetail":{"data":[{"readDate":20261218,"readTime":120},{"readDate":20261218,"readTime":60},{"readDate":20261217,"readTime":30}]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if readingTime != 3600 || days != 3 || progress != 42 || !finished || lastDay != 20261218 {
		t.Fatalf("read info = %d %d %d %v %d", readingTime, days, progress, finished, lastDay)
	}
	if len(rows) != 2 || rows[0].Seconds != 180 || rows[0].Day != 20261218 || rows[1].Seconds != 30 || rows[1].Day != 20261217 {
		t.Fatalf("rows = %+v", rows)
	}

	popular, err := ParseWereadPopularHighlights("b1", []byte(`{"items":[
		{"bookmarkId":"a","markText":"低","totalCount":2},
		{"bookmarkId":"b","markText":"高","totalCount":9}
	]}`), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(popular) != 1 || popular[0].MarkText != "高" || popular[0].ID != "pop:b1:b" {
		t.Fatalf("popular = %+v", popular)
	}
}

func TestWereadWebSyncRotatesSetCookieAndKeepsItLocal(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const initial = "wr_skey=ROT-OLD-1; wr_vid=VID-1; wr_rt=RT-1"
	const rotated = "wr_skey=ROT-NEW-2; wr_vid=VID-1; wr_rt=RT-1"
	var mu sync.Mutex
	var firstHits, rotatedHits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		gotCookie := r.Header.Get("Cookie")
		if r.URL.Path != "/api/user/notebook" {
			if gotCookie != rotated {
				t.Errorf("%s request did not use the rotated cookie", r.URL.Path)
			} else {
				rotatedHits++
			}
		}
		switch r.URL.Path {
		case "/api/user/notebook":
			if gotCookie != initial {
				t.Errorf("notebook request did not carry the initial cookie")
			} else {
				firstHits++
			}
			w.Header().Set("Set-Cookie", "wr_skey=ROT-NEW-2; Path=/; HttpOnly; Max-Age=3600")
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"books":[{"bookId":"b1","book":{"title":"书一","author":"作者一","cover":"https://img.example/1.jpg"},"noteCount":1,"sort":10}]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","category":"文学-小说"}]}`)
		case "/web/book/readinfo":
			io.WriteString(w, `{"readingTime":60,"totalReadDay":1,"readingProgress":5}`)
		case "/web/book/bookmarklist":
			io.WriteString(w, `{"updated":[{"bookmarkId":"bm-1","bookId":"b1","chapterUid":1,"markText":"划线一","type":1,"range":"1-2"}],"chapters":[]}`)
		case "/web/review/list":
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	if err := store.SetWereadCookie(ctx, initial); err != nil {
		t.Fatal(err)
	}
	result, err := FetchAndStoreWereadCookie(ctx, store, initial, -1)
	if err != nil {
		t.Fatalf("FetchAndStoreWereadCookie: %v", err)
	}
	mu.Lock()
	gotFirst, gotRotated := firstHits, rotatedHits
	mu.Unlock()
	if gotFirst != 1 || gotRotated != 4 {
		t.Fatalf("request cookie counts first=%d rotated=%d, want 1 and 4", gotFirst, gotRotated)
	}
	if result.Books != 1 || result.Highlights != 1 {
		t.Fatalf("result = %+v, want 1 book and 1 highlight", result)
	}
	if got := store.GetWereadCookie(ctx); got != rotated {
		t.Fatal("stored cookie was not updated to the rotated value")
	}
}

func TestWereadWebForbiddenUsesLightweightProbeAndNeverClearsCookie(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const saved = "wr_skey=PROBE-KEY; wr_vid=VID-P"
	if err := store.SetWereadCookie(ctx, saved); err != nil {
		t.Fatal(err)
	}

	// A single forbidden endpoint while the notebook probe succeeds is a
	// transient refusal, not an expired cookie.
	var mu sync.Mutex
	notebookHits := 0
	transient := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/notebook":
			mu.Lock()
			notebookHits++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"books":[]}`)
		case "/web/shelf/sync":
			http.Error(w, "forbidden", http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	restore := SetWereadWebEndpoint(transient.URL, transient.Client())
	_, err := SyncWereadWeb(ctx, store, saved, "", 0)
	restore()
	transient.Close()
	if err == nil {
		t.Fatal("forbidden shelf reply should return an error")
	}
	if errors.Is(err, ErrWereadCookieExpired) {
		t.Fatalf("transient 403 classified as expired: %v", err)
	}
	mu.Lock()
	hits := notebookHits
	mu.Unlock()
	if hits != 2 {
		t.Fatalf("notebook probe hits = %d, want 2 (initial fetch plus one probe)", hits)
	}
	if got := store.GetWereadCookie(ctx); got != saved {
		t.Fatal("stored cookie changed after a transient refusal")
	}

	// A 401 that the lightweight notebook probe also rejects is expired, and
	// the stored cookie still stays on disk.
	var mu2 sync.Mutex
	rejectHits := 0
	rejecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu2.Lock()
		rejectHits++
		mu2.Unlock()
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	restore = SetWereadWebEndpoint(rejecting.URL, rejecting.Client())
	_, err = SyncWereadWeb(ctx, store, saved, "", 0)
	restore()
	rejecting.Close()
	if !errors.Is(err, ErrWereadCookieExpired) {
		t.Fatalf("error = %v, want ErrWereadCookieExpired after failed probe", err)
	}
	mu2.Lock()
	gotHits := rejectHits
	mu2.Unlock()
	if gotHits != 2 {
		t.Fatalf("expired probe hits = %d, want 2 (initial request plus probe)", gotHits)
	}
	if strings.Contains(err.Error(), "PROBE-KEY") {
		t.Fatal("error echoed the cookie value")
	}
	if got := store.GetWereadCookie(ctx); got != saved {
		t.Fatal("stored cookie was cleared or changed on expiry")
	}
}

func TestWereadWebPartialBookFailureSavesOtherBooks(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const fakeCookie = "wr_skey=PARTIAL-KEY; wr_vid=VID-P"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		bookID := r.URL.Query().Get("bookId")
		switch r.URL.Path {
		case "/api/user/notebook":
			io.WriteString(w, `{"books":[
				{"bookId":"b1","book":{"title":"书一","author":"作者一","cover":"https://img.example/1.jpg"},"noteCount":1,"sort":30},
				{"bookId":"b2","book":{"title":"书二","author":"作者二","cover":"https://img.example/2.jpg"},"noteCount":1,"sort":20},
				{"bookId":"b3","book":{"title":"书三","author":"作者三","cover":"https://img.example/3.jpg"},"noteCount":1,"sort":10}
			]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[
				{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","category":"文学-小说","readUpdateTime":30},
				{"bookId":"b2","title":"书二","author":"作者二","cover":"https://img.example/2.jpg","category":"文学-小说","readUpdateTime":20},
				{"bookId":"b3","title":"书三","author":"作者三","cover":"https://img.example/3.jpg","category":"文学-小说","readUpdateTime":10}
			]}`)
		case "/web/book/readinfo":
			seconds := map[string]int{"b1": 100, "b2": 200, "b3": 300}[bookID]
			fmt.Fprintf(w, `{"readingTime":%d,"totalReadDay":1,"readingProgress":5}`, seconds)
		case "/web/book/bookmarklist":
			if bookID == "b2" {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			fmt.Fprintf(w, `{"updated":[{"bookmarkId":"bookmark-%s","bookId":"%s","chapterUid":1,"markText":"划线 %s","type":1,"range":"1-2"}],"chapters":[]}`, bookID, bookID, bookID)
		case "/web/review/list":
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	if err := store.SaveWereadBooks(ctx, []WereadBook{{ID: NewWereadBookID("old"), BookID: "old", Title: "旧书", UpdatedAt: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWereadNotes(ctx, []WereadNote{
		{ID: NewWereadHighlightID("old-note"), BookID: "old", Kind: WereadHighlight, Content: "保留笔记", UpdatedAt: 1},
		{ID: NewWereadHighlightID("b2-prev"), BookID: "b2", Kind: WereadHighlight, Content: "书二旧笔记", UpdatedAt: 1},
	}); err != nil {
		t.Fatal(err)
	}

	out, err := SyncWereadWeb(ctx, store, fakeCookie, "", -1)
	if err != nil {
		t.Fatalf("partial failure should not fail the whole pass: %v", err)
	}
	if out.FailedBooks != 1 {
		t.Fatalf("FailedBooks = %d, want 1", out.FailedBooks)
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]WereadBook{}
	for _, b := range books {
		byID[b.BookID] = b
	}
	if len(byID) != 4 {
		t.Fatalf("stored books = %d, want 4 (three shelf books plus old)", len(byID))
	}
	if byID["b1"].ReadingTime != 100 || byID["b3"].ReadingTime != 300 {
		t.Fatalf("successful books lost stats: b1=%+v b3=%+v", byID["b1"], byID["b3"])
	}
	if byID["b2"].Title != "书二" {
		t.Fatalf("failed book lost its shelf metadata: %+v", byID["b2"])
	}
	notes, err := store.ListWereadNotes(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	byNote := map[string]WereadNote{}
	for _, n := range notes {
		byNote[n.ID] = n
	}
	if byNote["hl:bookmark-b1"].Content != "划线 b1" || byNote["hl:bookmark-b3"].Content != "划线 b3" {
		t.Fatalf("successful books' highlights missing: %+v", byNote)
	}
	if _, ok := byNote["hl:bookmark-b2"]; ok {
		t.Fatal("failed book's highlight should not be stored")
	}
	if byNote["hl:old-note"].Content != "保留笔记" || byNote["hl:b2-prev"].Content != "书二旧笔记" {
		t.Fatalf("previous local notes were rolled back: %+v", byNote)
	}
}

func TestWereadWebBackfillsCoverAndMetadataFromBookInfo(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const fakeCookie = "wr_skey=COVER-KEY; wr_vid=VID-C"
	var sawInfo bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/user/notebook":
			io.WriteString(w, `{"books":[{"bookId":"b1","book":{"title":"","author":"","cover":""},"noteCount":1,"sort":10}]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[{"bookId":"b1","title":"","author":"","cover":"","category":"文学-小说","readUpdateTime":10}]}`)
		case "/web/book/info":
			sawInfo = true
			if r.URL.Query().Get("bookId") != "b1" {
				t.Errorf("book info bookId = %q, want b1", r.URL.Query().Get("bookId"))
			}
			io.WriteString(w, `{"bookId":"b1","title":"补全书名","author":"补全作者","cover":"https://img.example/backfill.jpg"}`)
		case "/web/book/readinfo":
			io.WriteString(w, `{"readingTime":60,"totalReadDay":1,"readingProgress":5}`)
		case "/web/book/bookmarklist":
			io.WriteString(w, `{"updated":[],"chapters":[]}`)
		case "/web/review/list":
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	if _, err := SyncWereadWeb(ctx, store, fakeCookie, "", -1); err != nil {
		t.Fatalf("SyncWereadWeb: %v", err)
	}
	if !sawInfo {
		t.Fatal("missing cover did not trigger /web/book/info")
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 || books[0].CoverURL != "https://img.example/backfill.jpg" ||
		books[0].Title != "补全书名" || books[0].Author != "补全作者" {
		t.Fatalf("backfilled book = %+v", books)
	}

	title, author, cover, err := ParseWereadBookInfo([]byte(`{"book":{"title":"嵌套","author":"作者","cover":"https://img.example/nested.jpg"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if title != "嵌套" || author != "作者" || cover != "https://img.example/nested.jpg" {
		t.Fatalf("nested book info = %q %q %q", title, author, cover)
	}
}

func TestWereadWebTargetBookSyncsOnlySelectedBook(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const fakeCookie = "wr_skey=TARGET-KEY; wr_vid=VID-T"
	var mu sync.Mutex
	detailHits := map[string]int{}
	readInfoHits := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		bookID := r.URL.Query().Get("bookId")
		switch r.URL.Path {
		case "/api/user/notebook":
			io.WriteString(w, `{"books":[
				{"bookId":"b1","book":{"title":"书一","author":"作者一","cover":"https://img.example/1.jpg"},"noteCount":1,"sort":20},
				{"bookId":"b2","book":{"title":"书二","author":"作者二","cover":"https://img.example/2.jpg"},"noteCount":1,"sort":10}
			]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[
				{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","category":"文学-小说","readUpdateTime":20},
				{"bookId":"b2","title":"书二","author":"作者二","cover":"https://img.example/2.jpg","category":"文学-小说","readUpdateTime":10}
			]}`)
		case "/web/book/readinfo":
			mu.Lock()
			readInfoHits[bookID]++
			mu.Unlock()
			io.WriteString(w, `{"readingTime":120,"totalReadDay":2,"readingProgress":40}`)
		case "/web/book/bookmarklist":
			mu.Lock()
			detailHits[bookID]++
			mu.Unlock()
			fmt.Fprintf(w, `{"updated":[{"bookmarkId":"target-%s","bookId":"%s","chapterUid":1,"markText":"目标划线 %s","type":1,"range":"1-2"}],"chapters":[]}`, bookID, bookID, bookID)
		case "/web/review/list":
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	out, err := SyncWereadWeb(ctx, store, fakeCookie, "b2", 0)
	if err != nil {
		t.Fatalf("SyncWereadWeb target: %v", err)
	}
	if out.Result.Books != 2 {
		t.Fatalf("result books = %d, want 2 shelf books", out.Result.Books)
	}
	mu.Lock()
	gotDetail, gotReadInfo := detailHits, readInfoHits
	mu.Unlock()
	if gotDetail["b2"] != 1 || gotDetail["b1"] != 0 || gotReadInfo["b2"] != 1 || gotReadInfo["b1"] != 0 {
		t.Fatalf("target sync hit wrong books: detail=%v readinfo=%v", gotDetail, gotReadInfo)
	}
	notes, err := store.ListWereadNotes(ctx, "b2", "")
	if err != nil || len(notes) != 1 || notes[0].Content != "目标划线 b2" {
		t.Fatalf("b2 notes = %+v err=%v", notes, err)
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 2 {
		t.Fatalf("stored books = %d, want 2", len(books))
	}
}

// Source: user request — real bookmarklist replies return an empty object when
// Referer is the site root and filter highlights only with type=1; the fetch
// must send the reader referer and type=1 so real highlights are stored.
func TestWereadWebBookmarkListUsesReaderRefererAndType(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const fakeCookie = "fake-session=TEST-ONLY-1; fake-vid=1"
	var mu sync.Mutex
	var bookmarkType, bookmarkReferer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/user/notebook":
			io.WriteString(w, `{"books":[{"bookId":"b1","book":{"title":"书一","author":"作者一","cover":"https://img.example/1.jpg"},"noteCount":2,"bookmarkCount":1,"sort":10}]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","category":"文学-小说","readUpdateTime":10}]}`)
		case "/web/book/readinfo":
			io.WriteString(w, `{"readingTime":60,"totalReadDay":1,"readingProgress":5}`)
		case "/web/book/bookmarklist":
			mu.Lock()
			bookmarkType = r.URL.Query().Get("type")
			bookmarkReferer = r.Header.Get("Referer")
			mu.Unlock()
			if r.URL.Query().Get("type") != "1" {
				http.Error(w, "missing type=1", http.StatusBadRequest)
				return
			}
			if !strings.HasSuffix(r.Header.Get("Referer"), "/web/reader/b1") {
				io.WriteString(w, `{}`)
				return
			}
			io.WriteString(w, `{"updated":[
				{"bookmarkId":"bm-1","bookId":"b1","chapterUid":1,"chapterIdx":1,"chapterName":"第一章","markText":"假划线一","type":1,"range":"1-2","createTime":1797590000000},
				{"bookmarkId":"bm-2","bookId":"b1","chapterUid":2,"chapterIdx":2,"chapterName":"第二章","markText":"假划线二","type":1,"range":"3-4","createTime":1797590000001}
			],"chapters":[{"chapterUid":1,"chapterIdx":1,"title":"第一章"},{"chapterUid":2,"chapterIdx":2,"title":"第二章"}]}`)
		case "/web/review/list":
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	out, err := SyncWereadWeb(ctx, store, fakeCookie, "", -1)
	if err != nil {
		t.Fatalf("SyncWereadWeb: %v", err)
	}
	if out.Result.Highlights != 2 {
		t.Fatalf("result highlights = %d, want 2", out.Result.Highlights)
	}
	mu.Lock()
	gotType, gotReferer := bookmarkType, bookmarkReferer
	mu.Unlock()
	if gotType != "1" {
		t.Fatalf("bookmarklist type = %q, want 1", gotType)
	}
	if !strings.HasSuffix(gotReferer, "/web/reader/b1") {
		t.Fatalf("bookmarklist referer = %q, want reader page suffix", gotReferer)
	}
	notes, err := store.ListWereadNotes(ctx, "b1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 {
		t.Fatalf("stored notes = %d, want 2: %+v", len(notes), notes)
	}
	for _, n := range notes {
		if n.Kind != WereadHighlight {
			t.Fatalf("stored note kind = %v, want highlight", n.Kind)
		}
	}
}

// Source: user request — every book with noteCount, reviewCount or
// bookmarkCount is fetched before recently read books fill the detail limit.
func TestWereadWebPrioritizesNoteBooksBeforeRecentBooks(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const fakeCookie = "fake-session=TEST-ONLY-2; fake-vid=1"
	var mu sync.Mutex
	detailHits := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		bookID := r.URL.Query().Get("bookId")
		switch r.URL.Path {
		case "/api/user/notebook":
			io.WriteString(w, `{"books":[
				{"bookId":"b6","book":{"title":"书六","author":"作者六","cover":"https://img.example/6.jpg"},"bookmarkCount":1,"sort":30},
				{"bookId":"b7","book":{"title":"书七","author":"作者七","cover":"https://img.example/7.jpg"},"reviewCount":1,"sort":20},
				{"bookId":"b8","book":{"title":"书八","author":"作者八","cover":"https://img.example/8.jpg"},"noteCount":1,"sort":10}
			]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[
				{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","readUpdateTime":80},
				{"bookId":"b2","title":"书二","author":"作者二","cover":"https://img.example/2.jpg","readUpdateTime":70},
				{"bookId":"b3","title":"书三","author":"作者三","cover":"https://img.example/3.jpg","readUpdateTime":60},
				{"bookId":"b4","title":"书四","author":"作者四","cover":"https://img.example/4.jpg","readUpdateTime":50},
				{"bookId":"b5","title":"书五","author":"作者五","cover":"https://img.example/5.jpg","readUpdateTime":40},
				{"bookId":"b6","title":"书六","author":"作者六","cover":"https://img.example/6.jpg","readUpdateTime":30},
				{"bookId":"b7","title":"书七","author":"作者七","cover":"https://img.example/7.jpg","readUpdateTime":20},
				{"bookId":"b8","title":"书八","author":"作者八","cover":"https://img.example/8.jpg","readUpdateTime":10}
			]}`)
		case "/web/book/readinfo":
			io.WriteString(w, `{"readingTime":60,"totalReadDay":1,"readingProgress":5}`)
		case "/web/book/bookmarklist":
			mu.Lock()
			detailHits[bookID]++
			mu.Unlock()
			if r.URL.Query().Get("type") != "1" || !strings.HasSuffix(r.Header.Get("Referer"), "/web/reader/"+bookID) {
				http.Error(w, "bad bookmark request", http.StatusBadRequest)
				return
			}
			if bookID == "b6" {
				io.WriteString(w, `{"updated":[{"bookmarkId":"bm-b6","bookId":"b6","chapterUid":1,"markText":"书六划线","type":1,"range":"1-2"}],"chapters":[]}`)
				return
			}
			io.WriteString(w, `{"updated":[],"chapters":[]}`)
		case "/web/review/list":
			if bookID == "b7" {
				io.WriteString(w, `{"reviews":[{"review":{"reviewId":"rv-b7","content":"书七想法","abstract":"书七原文","chapterUid":1,"chapterIdx":1,"chapterName":"第一章","createTime":1797590000000}}],"hasMore":0,"synckey":0}`)
				return
			}
			io.WriteString(w, `{"reviews":[],"hasMore":0,"synckey":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	const limit = 5
	out, err := SyncWereadWeb(ctx, store, fakeCookie, "", limit)
	if err != nil {
		t.Fatalf("SyncWereadWeb: %v", err)
	}
	if out.Result.Highlights != 1 || out.Result.Thoughts != 1 {
		t.Fatalf("result highlights=%d thoughts=%d, want 1 and 1", out.Result.Highlights, out.Result.Thoughts)
	}
	mu.Lock()
	gotHits := make(map[string]int, len(detailHits))
	for k, v := range detailHits {
		gotHits[k] = v
	}
	mu.Unlock()
	wantHit := map[string]bool{"b1": true, "b2": true, "b6": true, "b7": true, "b8": true}
	if len(gotHits) != len(wantHit) {
		t.Fatalf("bookmarklist hits = %v, want only %v", gotHits, wantHit)
	}
	for id := range wantHit {
		if gotHits[id] != 1 {
			t.Fatalf("bookmarklist hits = %v, want one hit for %s", gotHits, id)
		}
	}
	for id, n := range gotHits {
		if !wantHit[id] {
			t.Fatalf("unexpected detail fetch for %s: hits=%v", id, gotHits)
		}
		if n != 1 {
			t.Fatalf("detail fetch count for %s = %d, want 1", id, n)
		}
	}
	notes, err := store.ListWereadNotes(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 {
		t.Fatalf("stored notes = %d, want 2: %+v", len(notes), notes)
	}
	byID := map[string]WereadNote{}
	for _, n := range notes {
		byID[n.ID] = n
	}
	if byID["hl:bm-b6"].Kind != WereadHighlight {
		t.Fatalf("b6 highlight missing: %+v", notes)
	}
	if byID["rv:rv-b7"].Kind != WereadThought {
		t.Fatalf("b7 thought missing: %+v", notes)
	}
}

// Source: user request — thoughts pages advance synckey until hasMore is 0
// and merge every page into stored notes.
func TestWereadWebPagesThoughtsAndMergesPages(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	const fakeCookie = "fake-session=TEST-ONLY-3; fake-vid=1"
	var mu sync.Mutex
	var synckeys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/user/notebook":
			io.WriteString(w, `{"books":[{"bookId":"b1","book":{"title":"书一","author":"作者一","cover":"https://img.example/1.jpg"},"reviewCount":2,"sort":10}]}`)
		case "/web/shelf/sync":
			io.WriteString(w, `{"books":[{"bookId":"b1","title":"书一","author":"作者一","cover":"https://img.example/1.jpg","readUpdateTime":10}]}`)
		case "/web/book/readinfo":
			io.WriteString(w, `{"readingTime":60,"totalReadDay":1,"readingProgress":5}`)
		case "/web/book/bookmarklist":
			if r.URL.Query().Get("type") != "1" || !strings.HasSuffix(r.Header.Get("Referer"), "/web/reader/b1") {
				http.Error(w, "bad bookmark request", http.StatusBadRequest)
				return
			}
			io.WriteString(w, `{"updated":[{"bookmarkId":"bm-1","bookId":"b1","chapterUid":1,"markText":"假划线","type":1,"range":"1-2"}],"chapters":[]}`)
		case "/web/review/list":
			key := r.URL.Query().Get("synckey")
			mu.Lock()
			synckeys = append(synckeys, key)
			mu.Unlock()
			switch key {
			case "0":
				io.WriteString(w, `{"reviews":[{"review":{"reviewId":"rv-1","content":"想法一","abstract":"原文一","chapterUid":1,"chapterIdx":1,"chapterName":"第一章","createTime":1797590000000}}],"hasMore":1,"synckey":77}`)
			case "77":
				io.WriteString(w, `{"reviews":[{"review":{"reviewId":"rv-2","content":"想法二","abstract":"原文二","chapterUid":2,"chapterIdx":2,"chapterName":"第二章","createTime":1797590000001}}],"hasMore":0,"synckey":99}`)
			default:
				http.Error(w, "unexpected synckey", http.StatusBadRequest)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	restore := SetWereadWebEndpoint(server.URL, server.Client())
	defer restore()

	out, err := SyncWereadWeb(ctx, store, fakeCookie, "", -1)
	if err != nil {
		t.Fatalf("SyncWereadWeb: %v", err)
	}
	if out.Result.Highlights != 1 || out.Result.Thoughts != 2 {
		t.Fatalf("result highlights=%d thoughts=%d, want 1 and 2", out.Result.Highlights, out.Result.Thoughts)
	}
	mu.Lock()
	gotKeys := append([]string(nil), synckeys...)
	mu.Unlock()
	if len(gotKeys) != 2 || gotKeys[0] != "0" || gotKeys[1] != "77" {
		t.Fatalf("review synckey calls = %v, want [0 77]", gotKeys)
	}
	notes, err := store.ListWereadNotes(ctx, "b1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 3 {
		t.Fatalf("stored notes = %d, want 3: %+v", len(notes), notes)
	}
	byID := map[string]WereadNote{}
	for _, n := range notes {
		byID[n.ID] = n
	}
	for _, id := range []string{"hl:bm-1", "rv:rv-1", "rv:rv-2"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("stored note %q missing: %+v", id, notes)
		}
	}
}
