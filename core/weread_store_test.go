package core

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

func TestWereadStoreDedupesNotesBySourceID(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	first := WereadNote{ID: NewWereadHighlightID("BM-1001"), BookID: "BK", Kind: WereadHighlight, Content: "旧内容", UpdatedAt: 100}
	if err := store.SaveWereadNotes(ctx, []WereadNote{first}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	updated := first
	updated.Content = "新内容"
	updated.UpdatedAt = 200
	if err := store.SaveWereadNotes(ctx, []WereadNote{updated}); err != nil {
		t.Fatalf("repeat save: %v", err)
	}

	notes, err := store.ListWereadNotes(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("len(notes) = %d, want 1 after a repeated sync", len(notes))
	}
	if notes[0].Content != "新内容" || notes[0].UpdatedAt != 200 {
		t.Errorf("stored note did not take the newer value: %+v", notes[0])
	}
}

func TestWereadStoreFailedParseNeverClearsStoredNotes(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	notes := []WereadNote{
		{ID: NewWereadHighlightID("BM-A"), BookID: "BK", Kind: WereadHighlight, Content: "划线一", UpdatedAt: 1},
		{ID: NewWereadReviewID("RV-B"), BookID: "BK", Kind: WereadReview, Content: "书评一", UpdatedAt: 1},
	}
	if err := store.SaveWereadNotes(ctx, notes); err != nil {
		t.Fatal(err)
	}

	// A bad network reply parses to an error. No save happens on that path.
	if _, _, _, err := ParseWereadReviews("BK", []byte("{not json")); err == nil {
		t.Fatal("malformed fixture unexpectedly parsed")
	}
	if err := store.SaveWereadNotes(ctx, nil); err != nil {
		t.Fatal(err)
	}

	got, err := store.ListWereadNotes(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2 after a failed pass", len(got))
	}
}

func TestWereadStorePartialReplyKeepsEarlierFields(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	full := WereadBook{
		ID: NewWereadBookID("BK"), BookID: "BK", Title: "原书名", Author: "原作者",
		CoverURL: "https://example.invalid/cover.jpg", NoteCount: 3, UpdatedAt: 10,
	}
	if err := store.SaveWereadBooks(ctx, []WereadBook{full}); err != nil {
		t.Fatal(err)
	}
	partial := WereadBook{ID: full.ID, BookID: "BK", NoteCount: 4, UpdatedAt: 20}
	if err := store.SaveWereadBooks(ctx, []WereadBook{partial}); err != nil {
		t.Fatal(err)
	}

	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 {
		t.Fatalf("len(books) = %d, want 1", len(books))
	}
	if books[0].Title != "原书名" || books[0].Author != "原作者" || books[0].CoverURL != full.CoverURL {
		t.Errorf("partial reply blanked stored fields: %+v", books[0])
	}
	if books[0].NoteCount != 4 || books[0].UpdatedAt != 20 {
		t.Errorf("count or stamp did not advance: %+v", books[0])
	}
}

func TestWereadStoreNotesSurviveReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "weread.sqlite")
	store, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	book := WereadBook{ID: NewWereadBookID("BK"), BookID: "BK", Title: "离线书名", UpdatedAt: 1}
	note := WereadNote{ID: NewWereadHighlightID("BM-X"), BookID: "BK", Kind: WereadHighlight, Content: "离线可读内容", UpdatedAt: 1}
	if err := store.SaveWereadBooks(ctx, []WereadBook{book}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWereadNotes(ctx, []WereadNote{note}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	books, err := reopened.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 || books[0].Title != "离线书名" {
		t.Errorf("book not readable offline: %+v", books)
	}
	notes, err := reopened.ListWereadNotes(ctx, "BK", WereadHighlight)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Content != "离线可读内容" {
		t.Errorf("note not readable offline: %+v", notes)
	}
}

func TestWereadStoreTablesMigrateIntoOldStore(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.sqlite")
	old, err := sqlite.Open(ctx, path, sqlite.OpenOptions{BusyTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Execute(ctx, `CREATE TABLE channels (id TEXT PRIMARY KEY, title TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := OpenStore(ctx, path)
	if err != nil {
		t.Fatalf("OpenStore on a pre-weread store: %v", err)
	}
	defer store.Close()
	if err := store.SaveWereadBooks(ctx, []WereadBook{{ID: "weread:BK", BookID: "BK", Title: "迁移后新增", UpdatedAt: 1}}); err != nil {
		t.Fatalf("write to migrated table: %v", err)
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 || books[0].Title != "迁移后新增" {
		t.Errorf("migrated store did not round-trip: %+v", books)
	}
}

func TestWereadSyncConfigDefaultsAndNormalizes(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if got := store.GetWereadSyncConfig(ctx); got.IntervalMins != WereadSyncOnLaunch {
		t.Errorf("default interval = %d, want %d", got.IntervalMins, WereadSyncOnLaunch)
	}
	if err := store.SetWereadSyncConfig(ctx, WereadSyncConfig{IntervalMins: 60}); err != nil {
		t.Fatal(err)
	}
	if got := store.GetWereadSyncConfig(ctx); got.IntervalMins != 60 {
		t.Errorf("stored interval = %d, want 60", got.IntervalMins)
	}
	if err := store.SetWereadSyncConfig(ctx, WereadSyncConfig{IntervalMins: -5}); err != nil {
		t.Fatal(err)
	}
	if got := store.GetWereadSyncConfig(ctx); got.IntervalMins != WereadSyncOnLaunch {
		t.Errorf("negative interval = %d, want launch default", got.IntervalMins)
	}
	if got := WereadIntervalFromMeta("not-a-number"); got.IntervalMins != WereadSyncOnLaunch {
		t.Errorf("bad meta value = %+v, want launch default", got)
	}
}

func TestWereadOfflineRoundTripFromFixtures(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	books, hasMore, err := ParseWereadNotebooks(wereadFixture(t, "notebooks.json"))
	if err != nil || hasMore || len(books) != 2 {
		t.Fatalf("notebooks fixture: books=%d hasMore=%v err=%v", len(books), hasMore, err)
	}
	highlights, err := ParseWereadBookmarks(books[0].BookID, wereadFixture(t, "bookmarks.json"))
	if err != nil || len(highlights) != 2 {
		t.Fatalf("bookmarks fixture: notes=%d err=%v", len(highlights), err)
	}
	reviews, _, _, err := ParseWereadReviews(books[0].BookID, wereadFixture(t, "reviews.json"))
	if err != nil || len(reviews) != 2 {
		t.Fatalf("reviews fixture: notes=%d err=%v", len(reviews), err)
	}
	if err := store.SaveWereadBooks(ctx, books); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWereadNotes(ctx, append(highlights, reviews...)); err != nil {
		t.Fatal(err)
	}

	gotBooks, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBooks) != 2 {
		t.Fatalf("len(gotBooks) = %d, want 2", len(gotBooks))
	}
	gotHighlights, err := store.ListWereadNotes(ctx, books[0].BookID, WereadHighlight)
	if err != nil || len(gotHighlights) != 2 {
		t.Fatalf("highlights: %d, err=%v", len(gotHighlights), err)
	}
	gotThoughts, err := store.ListWereadNotes(ctx, books[0].BookID, WereadThought)
	if err != nil || len(gotThoughts) != 1 {
		t.Fatalf("thoughts: %d, err=%v", len(gotThoughts), err)
	}
	gotReviews, err := store.ListWereadNotes(ctx, books[0].BookID, WereadReview)
	if err != nil || len(gotReviews) != 1 {
		t.Fatalf("reviews: %d, err=%v", len(gotReviews), err)
	}
	if gotReviews[0].Star != 5 || gotReviews[0].Content != "这是一条整本书评的脱敏内容。" {
		t.Errorf("book review round-trip: %+v", gotReviews[0])
	}
}
