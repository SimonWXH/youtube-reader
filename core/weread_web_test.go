package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
