package core

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

)

func readReadLaterFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "readlater", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(raw)
}

func TestReadLaterExtractionSubstack(t *testing.T) {
	html := readReadLaterFixture(t, "substack.html")
	client := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(html))}, nil
	}}}
	item, ok := NewReadLaterItem("https://example.substack.com/p/test", "Substack title", ReadLaterSourceManual, "", 1000)
	if !ok {
		t.Fatal("item")
	}
	store := openTestStore(t)
	if err := store.SaveReadLaterItem(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	rec := ExtractReadLater(context.Background(), client, item)
	if !rec.Succeeded() {
		t.Fatalf("extraction failed: %+v", rec)
	}
	if rec.Title != "Substack title" {
		t.Errorf("title = %q", rec.Title)
	}
	if len(rec.Blocks) == 0 {
		t.Fatal("no blocks")
	}
	if err := store.SaveReadLaterExtraction(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetReadLaterExtraction(context.Background(), item.ID)
	if err != nil || got == nil || !got.Succeeded() || len(got.Blocks) == 0 {
		t.Fatalf("stored extraction = %+v, %v", got, err)
	}
	// second call must not refetch (dedup by URL)
	if _, err := store.ExtractAndSaveReadLater(context.Background(), client, item.ID); err != nil {
		t.Fatal(err)
	}
	// ensure only one extraction row
	rows, _ := store.db.Query(context.Background(), `SELECT COUNT(*) FROM read_later_extractions`)
	if n, _ := rows.Values[0][0].(int64); n != 1 {
		t.Errorf("extraction rows = %d", n)
	}
}

func TestReadLaterExtractionPersonalBlog(t *testing.T) {
	html := readReadLaterFixture(t, "personal-blog.html")
	client := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(html))}, nil
	}}}
	item, _ := NewReadLaterItem("https://blog.example.com/post", "Blog", ReadLaterSourceRaindrop, "raindrop:1", 1000)
	store := openTestStore(t)
	store.SaveReadLaterItem(context.Background(), item)
	rec := ExtractReadLater(context.Background(), client, item)
	if !rec.Succeeded() {
		t.Fatalf("failed: %+v", rec)
	}
	store.SaveReadLaterExtraction(context.Background(), rec)
	got, _ := store.GetReadLaterExtractionByURL(context.Background(), "https://blog.example.com/post")
	if got == nil || !got.Succeeded() {
		t.Fatalf("by url = %+v", got)
	}
}

func TestReadLaterExtractionFailureKeepsURLAndTitle(t *testing.T) {
	client := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("nope"))}, nil
	}}}
	item, _ := NewReadLaterItem("https://example.com/missing", "Missing title", ReadLaterSourceManual, "", 1000)
	store := openTestStore(t)
	store.SaveReadLaterItem(context.Background(), item)
	rec := ExtractReadLater(context.Background(), client, item)
	if rec.Succeeded() {
		t.Fatal("should fail")
	}
	if rec.URL != item.URL || rec.Title != item.Title {
		t.Errorf("url/title lost: %+v", rec)
	}
	if rec.ErrorKind == "" {
		t.Error("no error kind")
	}
	store.SaveReadLaterExtraction(context.Background(), rec)
	got, _ := store.GetReadLaterExtraction(context.Background(), item.ID)
	if got == nil || got.Succeeded() || got.URL != item.URL || got.Title != item.Title {
		t.Fatalf("stored failure = %+v", got)
	}
	// retry overwrites
	client2 := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(readReadLaterFixture(t, "substack.html")))}, nil
	}}}
	rec2 := ExtractReadLater(context.Background(), client2, item)
	if !rec2.Succeeded() {
		t.Fatal("retry failed")
	}
	store.SaveReadLaterExtraction(context.Background(), rec2)
	got2, _ := store.GetReadLaterExtraction(context.Background(), item.ID)
	if got2 == nil || !got2.Succeeded() {
		t.Fatalf("retry not stored: %+v", got2)
	}
}

func TestReadLaterExtractionOfflineReopen(t *testing.T) {
	html := readReadLaterFixture(t, "substack.html")
	client := &http.Client{Transport: &mockTransport{roundTripFunc: func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader(html))}, nil
	}}}
	item, _ := NewReadLaterItem("https://example.com/offline", "Offline", ReadLaterSourceManual, "", 1000)
	path := filepath.Join(t.TempDir(), "later.sqlite")
	store, _ := OpenStore(context.Background(), path)
	store.SaveReadLaterItem(context.Background(), item)
	rec := ExtractReadLater(context.Background(), client, item)
	store.SaveReadLaterExtraction(context.Background(), rec)
	store.Close()
	reopened, _ := OpenStore(context.Background(), path)
	got, _ := reopened.GetReadLaterExtraction(context.Background(), item.ID)
	if got == nil || !got.Succeeded() || len(got.Blocks) == 0 {
		t.Fatalf("reopen = %+v", got)
	}
	reopened.Close()
}

