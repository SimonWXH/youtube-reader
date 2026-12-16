package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A distinctive stand-in. It is never a real credential and never leaves the
// test process: it only exists so the log assertion can prove it is absent.
const testWereadKey = "wrk-FAKE-DO-NOT-USE-7c1e9a"

// newWereadFetchTestGateway points the client at a local server. It also
// checks the parts of every gateway request that the Skill contract fixes:
// POST to the gateway path, bearer auth, JSON, and no real host.
func newWereadFetchTestGateway(t *testing.T, respond func(body map[string]any) (int, string)) (*wereadGateway, *strings.Builder) {
	t.Helper()
	var logs strings.Builder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/agent/gateway" {
			t.Errorf("path = %s, want /api/agent/gateway", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testWereadKey {
			t.Errorf("Authorization header was not the injected bearer value")
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode gateway request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		status, payload := respond(body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if _, err := io.WriteString(w, payload); err != nil {
			t.Errorf("write gateway reply: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	gw := newWereadGateway()
	gw.endpoint = server.URL + "/api/agent/gateway"
	gw.client = server.Client()
	gw.logf = func(format string, args ...any) {
		logs.WriteString(fmt.Sprintf(format, args...))
		logs.WriteString("\n")
	}
	return gw, &logs
}

func assertWereadBody(t *testing.T, body map[string]any, api string) {
	t.Helper()
	if got := body["api_name"]; got != api {
		t.Errorf("api_name = %v, want %s", got, api)
	}
	if got := body["skill_version"]; got != wereadSkillVersion {
		t.Errorf("skill_version = %v, want %s", got, wereadSkillVersion)
	}
	for _, name := range []string{"params", "offset", "limit"} {
		if value, ok := body[name]; ok {
			t.Errorf("body must not nest or use %s, got %v", name, value)
		}
	}
}

func assertWereadInt(t *testing.T, body map[string]any, name string, want int64) {
	t.Helper()
	value, ok := body[name].(float64)
	if !ok {
		t.Errorf("%s missing or not a number: %v", name, body[name])
		return
	}
	if int64(value) != want {
		t.Errorf("%s = %d, want %d", name, int64(value), want)
	}
}

func assertWereadLogsHideKey(t *testing.T, logs *strings.Builder) {
	t.Helper()
	text := logs.String()
	if text == "" {
		t.Error("no gateway log lines were captured")
	}
	if strings.Contains(text, testWereadKey) {
		t.Error("gateway log contains the injected key")
	}
}

// Source: task goal — /user/notebooks pages with flattened count + lastSort.
func TestWereadFetchNotebooksPagination(t *testing.T) {
	page1 := string(wereadFixture(t, "notebooks_page1.json"))
	page2 := string(wereadFixture(t, "notebooks_page2.json"))
	calls := 0
	gw, logs := newWereadFetchTestGateway(t, func(body map[string]any) (int, string) {
		calls++
		switch calls {
		case 1:
			assertWereadBody(t, body, "/user/notebooks")
			assertWereadInt(t, body, "count", wereadNotebookPageSize)
			if _, ok := body["lastSort"]; ok {
				t.Errorf("first page sent lastSort: %v", body["lastSort"])
			}
			return http.StatusOK, page1
		case 2:
			assertWereadBody(t, body, "/user/notebooks")
			assertWereadInt(t, body, "lastSort", 1778200000)
			return http.StatusOK, page2
		default:
			t.Errorf("unexpected gateway call %d", calls)
			return http.StatusOK, page2
		}
	})

	ctx := context.Background()
	store := openTestStore(t)
	result, err := gw.fetchAndStore(ctx, store, testWereadKey, 0)
	if err != nil {
		t.Fatalf("fetchAndStore: %v", err)
	}
	if calls != 2 {
		t.Fatalf("gateway calls = %d, want 2", calls)
	}
	if result.Books != 3 {
		t.Errorf("result.Books = %d, want 3", result.Books)
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 3 {
		t.Fatalf("stored books = %d, want 3", len(books))
	}
	assertWereadLogsHideKey(t, logs)
}

// Source: task goal — per book call /book/bookmarklist and paged
// /review/list/mine with lowercase bookid and synckey.
func TestWereadFetchBookDetail(t *testing.T) {
	notebooks := string(wereadFixture(t, "notebooks.json"))
	bookmarks := string(wereadFixture(t, "bookmarks.json"))
	reviewPage1 := string(wereadFixture(t, "reviews_page1.json"))
	reviewPage2 := string(wereadFixture(t, "reviews_page2.json"))
	reviewCalls := 0
	gw, logs := newWereadFetchTestGateway(t, func(body map[string]any) (int, string) {
		switch body["api_name"] {
		case "/user/notebooks":
			assertWereadBody(t, body, "/user/notebooks")
			return http.StatusOK, notebooks
		case "/book/bookmarklist":
			assertWereadBody(t, body, "/book/bookmarklist")
			if got := body["bookId"]; got != "BK-FICTION-001" {
				t.Errorf("bookmarklist bookId = %v, want BK-FICTION-001", got)
			}
			if _, ok := body["bookid"]; ok {
				t.Errorf("bookmarklist must use bookId, not bookid")
			}
			return http.StatusOK, bookmarks
		case "/review/list/mine":
			assertWereadBody(t, body, "/review/list/mine")
			if got := body["bookid"]; got != "BK-FICTION-001" {
				t.Errorf("review bookid = %v, want BK-FICTION-001", got)
			}
			if _, ok := body["bookId"]; ok {
				t.Errorf("review/list/mine must use bookid, not bookId")
			}
			reviewCalls++
			if reviewCalls == 1 {
				if _, ok := body["synckey"]; ok {
					t.Errorf("first review page sent synckey: %v", body["synckey"])
				}
				return http.StatusOK, reviewPage1
			}
			assertWereadInt(t, body, "synckey", 777)
			return http.StatusOK, reviewPage2
		default:
			t.Errorf("unexpected api_name %v", body["api_name"])
			return http.StatusOK, `{}`
		}
	})

	ctx := context.Background()
	store := openTestStore(t)
	result, err := gw.fetchAndStore(ctx, store, testWereadKey, 1)
	if err != nil {
		t.Fatalf("fetchAndStore: %v", err)
	}
	if reviewCalls != 2 {
		t.Fatalf("review calls = %d, want 2", reviewCalls)
	}
	if result.Highlights != 2 || result.Thoughts != 1 || result.Reviews != 1 {
		t.Errorf("result counts = %+v, want 2/1/1", result)
	}
	notes, err := store.ListWereadNotes(ctx, "BK-FICTION-001", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 4 {
		t.Fatalf("stored notes = %d, want 4", len(notes))
	}
	for _, n := range notes {
		if n.ID == "rv:RV-3001" && n.Content != "这是第一页的脱敏想法。" {
			t.Errorf("thought kept the duplicate page's content: %+v", n)
		}
	}
	assertWereadLogsHideKey(t, logs)
}

// Source: task goal — dedup, and the YOR-49 rule that reviewCount already
// includes thoughts so they must not be counted twice.
func TestWereadFetchDeduplicates(t *testing.T) {
	page1 := string(wereadFixture(t, "notebooks_page1.json"))
	page2 := string(wereadFixture(t, "notebooks_page2.json"))
	bookmarks := string(wereadFixture(t, "bookmarks.json"))
	reviewPage1 := string(wereadFixture(t, "reviews_page1.json"))
	reviewPage2 := string(wereadFixture(t, "reviews_page2.json"))
	gw, _ := newWereadFetchTestGateway(t, func(body map[string]any) (int, string) {
		switch body["api_name"] {
		case "/user/notebooks":
			if _, paged := body["lastSort"]; paged {
				return http.StatusOK, page2
			}
			return http.StatusOK, page1
		case "/book/bookmarklist":
			return http.StatusOK, bookmarks
		case "/review/list/mine":
			if _, paged := body["synckey"]; paged {
				return http.StatusOK, reviewPage2
			}
			return http.StatusOK, reviewPage1
		default:
			return http.StatusOK, `{}`
		}
	})

	ctx := context.Background()
	store := openTestStore(t)
	result, err := gw.fetchAndStore(ctx, store, testWereadKey, 1)
	if err != nil {
		t.Fatalf("fetchAndStore: %v", err)
	}
	if result.Books != 3 || result.Highlights != 2 || result.Thoughts != 1 || result.Reviews != 1 {
		t.Errorf("deduplicated result = %+v, want 3/2/1/1", result)
	}
	books, err := store.ListWereadBooks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range books {
		if b.BookID != "BK-FICTION-001" {
			continue
		}
		if b.Title != "测试小说" || b.NoteCount != 2 {
			t.Errorf("duplicate page overwrote the first-seen book: %+v", b)
		}
	}
	notes, err := store.ListWereadNotes(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 4 {
		t.Fatalf("deduplicated notes = %d, want 4", len(notes))
	}
}

// Source: task goal — a failed pass must not overwrite or clear old data.
func TestWereadFetchFailureKeepsStoredData(t *testing.T) {
	seed := func(t *testing.T) *Store {
		store := openTestStore(t)
		ctx := context.Background()
		book := WereadBook{ID: NewWereadBookID("OLD-BOOK"), BookID: "OLD-BOOK", Title: "旧书名", NoteCount: 7, UpdatedAt: 10}
		note := WereadNote{ID: NewWereadHighlightID("OLD-HL"), BookID: "OLD-BOOK", Kind: WereadHighlight, Content: "旧划线", UpdatedAt: 10}
		if err := store.SaveWereadBooks(ctx, []WereadBook{book}); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveWereadNotes(ctx, []WereadNote{note}); err != nil {
			t.Fatal(err)
		}
		return store
	}
	assertIntact := func(t *testing.T, store *Store) {
		t.Helper()
		ctx := context.Background()
		books, err := store.ListWereadBooks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != 1 || books[0].Title != "旧书名" || books[0].NoteCount != 7 {
			t.Errorf("books changed after a failed pass: %+v", books)
		}
		notes, err := store.ListWereadNotes(ctx, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if len(notes) != 1 || notes[0].Content != "旧划线" {
			t.Errorf("notes changed after a failed pass: %+v", notes)
		}
	}

	t.Run("notebooks error", func(t *testing.T) {
		errorReply := string(wereadFixture(t, "error.json"))
		gw, _ := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
			return http.StatusOK, errorReply
		})
		store := seed(t)
		_, err := gw.fetchAndStore(context.Background(), store, testWereadKey, 1)
		if err == nil || !strings.Contains(err.Error(), "errcode=401") {
			t.Fatalf("err = %v, want gateway errcode 401", err)
		}
		assertIntact(t, store)
	})

	t.Run("detail error saves no partial books", func(t *testing.T) {
		notebooks := string(wereadFixture(t, "notebooks.json"))
		errorReply := string(wereadFixture(t, "error.json"))
		gw, _ := newWereadFetchTestGateway(t, func(body map[string]any) (int, string) {
			if body["api_name"] == "/user/notebooks" {
				return http.StatusOK, notebooks
			}
			return http.StatusOK, errorReply
		})
		store := seed(t)
		_, err := gw.fetchAndStore(context.Background(), store, testWereadKey, 1)
		if err == nil {
			t.Fatal("detail failure unexpectedly succeeded")
		}
		assertIntact(t, store)
	})
}

// Source: approved plan's verification method — empty replies and error codes.
func TestWereadFetchEmptyAndError(t *testing.T) {
	t.Run("empty overview writes nothing", func(t *testing.T) {
		empty := string(wereadFixture(t, "empty_notebooks.json"))
		gw, logs := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
			return http.StatusOK, empty
		})
		ctx := context.Background()
		store := openTestStore(t)
		result, err := gw.fetchAndStore(ctx, store, testWereadKey, 5)
		if err != nil {
			t.Fatalf("empty overview: %v", err)
		}
		if result != (WereadFetchResult{}) {
			t.Errorf("result = %+v, want zero", result)
		}
		books, _ := store.ListWereadBooks(ctx)
		notes, _ := store.ListWereadNotes(ctx, "", "")
		if len(books) != 0 || len(notes) != 0 {
			t.Errorf("empty reply wrote data: books=%d notes=%d", len(books), len(notes))
		}
		assertWereadLogsHideKey(t, logs)
	})

	t.Run("malformed reply is an error", func(t *testing.T) {
		gw, _ := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
			return http.StatusOK, `{not json`
		})
		store := openTestStore(t)
		if _, err := gw.fetchAndStore(context.Background(), store, testWereadKey, 5); err == nil {
			t.Fatal("malformed reply unexpectedly succeeded")
		}
	})

	t.Run("http failure is an error", func(t *testing.T) {
		gw, _ := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
			return http.StatusInternalServerError, `{}`
		})
		store := openTestStore(t)
		if _, err := gw.fetchAndStore(context.Background(), store, testWereadKey, 5); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
			t.Fatalf("err = %v, want HTTP 500", err)
		}
	})
}

// Source: task goal — the key is injected by the caller, never read by core
// and never written to a log or an error message.
func TestWereadFetchLogsNeverContainKey(t *testing.T) {
	notebooks := string(wereadFixture(t, "notebooks.json"))
	bookmarks := string(wereadFixture(t, "bookmarks.json"))
	reviews := string(wereadFixture(t, "reviews.json"))
	errorReply := string(wereadFixture(t, "error.json"))
	var fail atomic.Bool
	gw, logs := newWereadFetchTestGateway(t, func(body map[string]any) (int, string) {
		if fail.Load() {
			return http.StatusOK, errorReply
		}
		switch body["api_name"] {
		case "/user/notebooks":
			return http.StatusOK, notebooks
		case "/book/bookmarklist":
			return http.StatusOK, bookmarks
		case "/review/list/mine":
			return http.StatusOK, reviews
		default:
			return http.StatusOK, `{}`
		}
	})

	// A same-named environment variable must not be picked up by core.
	t.Setenv("WEREAD_API_KEY", testWereadKey)
	ctx := context.Background()
	store := openTestStore(t)
	if _, err := gw.fetchAndStore(ctx, store, testWereadKey, 1); err != nil {
		t.Fatalf("success pass: %v", err)
	}
	fail.Store(true)
	if _, err := gw.fetchAndStore(ctx, store, testWereadKey, 1); err == nil {
		t.Fatal("error pass unexpectedly succeeded")
	} else if strings.Contains(err.Error(), testWereadKey) || strings.Contains(err.Error(), "Bearer") {
		t.Errorf("error text leaked the credential: %v", err)
	}
	if _, err := gw.fetchAndStore(ctx, store, "", 1); err == nil {
		t.Fatal("empty injected key unexpectedly succeeded")
	}
	assertWereadLogsHideKey(t, logs)
}

// Source: task goal — cursor pagination must terminate when the gateway does
// not advance lastSort.
func TestWereadFetchCursorStopsOnRepeatedSort(t *testing.T) {
	stuck := string(wereadFixture(t, "notebooks_page1.json"))
	calls := 0
	gw, _ := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
		calls++
		return http.StatusOK, stuck
	})
	store := openTestStore(t)
	_, err := gw.fetchAndStore(context.Background(), store, testWereadKey, 0)
	if err == nil || !strings.Contains(err.Error(), "cursor stuck") {
		t.Fatalf("err = %v, want a stopped cursor", err)
	}
	if calls >= wereadMaxPages {
		t.Errorf("pagination ran %d calls before stopping", calls)
	}
}

// Source: review finding weread-fetch-missing-sync-timestamp — a completed
// pass must record weread_last_synced_at, including an empty overview.
func TestWereadFetchRecordsSyncStamp(t *testing.T) {
	ctx := context.Background()
	const stampKey = "weread_last_synced_at"

	t.Run("successful pass", func(t *testing.T) {
		notebooks := string(wereadFixture(t, "notebooks.json"))
		bookmarks := string(wereadFixture(t, "bookmarks.json"))
		reviews := string(wereadFixture(t, "reviews.json"))
		gw, _ := newWereadFetchTestGateway(t, func(body map[string]any) (int, string) {
			switch body["api_name"] {
			case "/user/notebooks":
				return http.StatusOK, notebooks
			case "/book/bookmarklist":
				return http.StatusOK, bookmarks
			case "/review/list/mine":
				return http.StatusOK, reviews
			default:
				return http.StatusOK, `{}`
			}
		})
		store := openTestStore(t)
		if _, err := gw.fetchAndStore(ctx, store, testWereadKey, 1); err != nil {
			t.Fatalf("successful pass: %v", err)
		}
		assertRecentWereadStamp(t, store, stampKey)
	})

	t.Run("empty overview", func(t *testing.T) {
		empty := string(wereadFixture(t, "empty_notebooks.json"))
		gw, _ := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
			return http.StatusOK, empty
		})
		store := openTestStore(t)
		if _, err := gw.fetchAndStore(ctx, store, testWereadKey, 5); err != nil {
			t.Fatalf("empty overview: %v", err)
		}
		assertRecentWereadStamp(t, store, stampKey)
	})

	t.Run("failed pass leaves no stamp", func(t *testing.T) {
		errorReply := string(wereadFixture(t, "error.json"))
		gw, _ := newWereadFetchTestGateway(t, func(map[string]any) (int, string) {
			return http.StatusOK, errorReply
		})
		store := openTestStore(t)
		if _, err := gw.fetchAndStore(ctx, store, testWereadKey, 1); err == nil {
			t.Fatal("failed pass unexpectedly succeeded")
		}
		if got := store.Meta(ctx, stampKey); got != "" {
			t.Errorf("sync stamp written on a failed pass: %q", got)
		}
	})
}

func assertRecentWereadStamp(t *testing.T, store *Store, key string) {
	t.Helper()
	raw := store.Meta(context.Background(), key)
	if raw == "" {
		t.Fatalf("%s was not recorded", key)
	}
	stamp, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("%s = %q, want epoch milliseconds: %v", key, raw, err)
	}
	now := time.Now().UnixMilli()
	if stamp <= 0 || stamp > now {
		t.Errorf("%s = %d, want a past positive millisecond stamp (now %d)", key, stamp, now)
	}
}
