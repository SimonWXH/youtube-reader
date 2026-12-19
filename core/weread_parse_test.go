package core

import (
	"os"
	"path/filepath"
	"testing"
)

func wereadFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "weread", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestParseWereadNotebooks(t *testing.T) {
	books, hasMore, err := ParseWereadNotebooks(wereadFixture(t, "notebooks.json"))
	if err != nil {
		t.Fatalf("ParseWereadNotebooks: %v", err)
	}
	if hasMore {
		t.Error("hasMore = true, want false")
	}
	if len(books) != 2 {
		t.Fatalf("len(books) = %d, want 2", len(books))
	}
	first := books[0]
	if first.BookID != "BK-FICTION-001" || first.ID != NewWereadBookID(first.BookID) {
		t.Errorf("book identity: %+v", first)
	}
	if first.Title != "测试小说" || first.Author != "测试作者" || first.CoverURL != "https://example.invalid/cover-fiction.jpg" {
		t.Errorf("book info: %+v", first)
	}
	if first.NoteCount != 2 || first.ReviewCount != 2 || first.BookmarkCount != 1 || first.TotalNoteCount() != 5 {
		t.Errorf("counts: %+v", first)
	}
	if first.ReadingProgress != 78 || first.MarkedStatus != 0 || first.Sort != 1778312777 {
		t.Errorf("progress/state: %+v", first)
	}
}

func TestParseWereadBookmarksSkipsBookmarksAndKeepsAnchors(t *testing.T) {
	notes, err := ParseWereadBookmarks("BK-FALLBACK", wereadFixture(t, "bookmarks.json"))
	if err != nil {
		t.Fatalf("ParseWereadBookmarks: %v", err)
	}
	if len(notes) != 2 {
		t.Fatalf("len(notes) = %d, want 2 after skipping the type-0 bookmark", len(notes))
	}
	first := notes[0]
	if first.ID != "hl:BM-1001" || first.Kind != WereadHighlight {
		t.Errorf("first identity: %+v", first)
	}
	if first.BookID != "BK-FICTION-001" || first.Content != "这是第一段脱敏划线原文。" {
		t.Errorf("first content: %+v", first)
	}
	if first.ChapterUID != "23" || first.ChapterName != "第三章" || first.Range != "2959-3007" || first.ColorStyle != "1" {
		t.Errorf("first anchors: %+v", first)
	}
	second := notes[1]
	if second.BookID != "BK-FALLBACK" || second.ChapterUID != "24" || second.ColorStyle != "yellow" {
		t.Errorf("second fallback/flex fields: %+v", second)
	}
}

func TestParseWereadReviewsSplitsThoughtFromBookReview(t *testing.T) {
	notes, hasMore, syncKey, err := ParseWereadReviews("BK-FICTION-001", wereadFixture(t, "reviews.json"))
	if err != nil {
		t.Fatalf("ParseWereadReviews: %v", err)
	}
	if hasMore || syncKey != 0 {
		t.Errorf("paging: hasMore=%v syncKey=%d", hasMore, syncKey)
	}
	if len(notes) != 2 {
		t.Fatalf("len(notes) = %d, want 2", len(notes))
	}
	thought := notes[0]
	if thought.ID != "rv:RV-2001" || thought.Kind != WereadThought {
		t.Errorf("thought identity/kind: %+v", thought)
	}
	if thought.Abstract != "这是第一段脱敏划线原文。" || thought.Range != "2959-3007" || thought.ChapterName != "第三章" {
		t.Errorf("thought anchors: %+v", thought)
	}
	if thought.Star != -1 || thought.IsFinish {
		t.Errorf("thought state: %+v", thought)
	}
	review := notes[1]
	if review.ID != "rv:RV-2002" || review.Kind != WereadReview || review.BookID != "BK-FICTION-001" {
		t.Errorf("review identity/kind/book: %+v", review)
	}
	if review.Star != 5 || !review.IsFinish || review.Abstract != "" {
		t.Errorf("review state: %+v", review)
	}
}

func TestParseWereadRejectsMalformedJSON(t *testing.T) {
	bad := []byte("{not json")
	if _, _, err := ParseWereadNotebooks(bad); err == nil {
		t.Error("ParseWereadNotebooks accepted malformed JSON")
	}
	if _, err := ParseWereadBookmarks("BK", bad); err == nil {
		t.Error("ParseWereadBookmarks accepted malformed JSON")
	}
	if _, _, _, err := ParseWereadReviews("BK", bad); err == nil {
		t.Error("ParseWereadReviews accepted malformed JSON")
	}
}

// Web bookmarklist replies can omit type on real highlights and send numeric
// fields as strings; only an explicit type 0 marks a bookmark to skip.
func TestParseWereadBookmarksKeepsHighlightsWithoutType(t *testing.T) {
	notes, err := ParseWereadBookmarks("BK-TYPE", []byte(`{"updated":[
		{"bookmarkId":"BM-NO-TYPE","chapterUid":1,"markText":"没有 type 的划线"},
		{"bookmarkId":"BM-TYPE-1","type":1,"chapterUid":1,"markText":"type 为 1 的划线"},
		{"bookmarkId":"BM-TYPE-STR","type":"1","chapterUid":1,"markText":"type 为字符串的划线"},
		{"bookmarkId":"BM-BOOKMARK","type":0,"chapterUid":1,"markText":"书签"}
	],"chapters":[{"chapterUid":1,"title":"第一章"}]}`))
	if err != nil {
		t.Fatalf("ParseWereadBookmarks: %v", err)
	}
	if len(notes) != 3 {
		t.Fatalf("len(notes) = %d, want 3 highlights (explicit type 0 skipped): %+v", len(notes), notes)
	}
	byID := map[string]WereadNote{}
	for _, n := range notes {
		byID[n.ID] = n
	}
	for _, id := range []string{"hl:BM-NO-TYPE", "hl:BM-TYPE-1", "hl:BM-TYPE-STR"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("highlight %q missing: %+v", id, notes)
		}
	}
	if _, ok := byID["hl:BM-BOOKMARK"]; ok {
		t.Fatal("explicit type 0 bookmark was stored as a highlight")
	}
}
