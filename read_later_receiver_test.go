package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/simon/youtube-reader/core"
)

// The Firefox extension talks to the receiver over loopback HTTP. This test
// starts the real receiver against the test app's store and drives it with
// the same JSON POST the extension sends, proving the full save path.
func TestReadLaterReceiverSavesExtensionPostToStore(t *testing.T) {
	a, _ := setupWorkspaceTestApp(t)
	receiver, err := startReadLaterReceiver(func(rawURL, title string) (core.ReadLaterItem, error) {
		saved, err := a.AddReadLaterLinkFromExtension(rawURL, title)
		if err != nil {
			return core.ReadLaterItem{}, err
		}
		return *saved, nil
	}, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("start receiver: %v", err)
	}
	defer receiver.Close()
	base := "http://" + receiver.Addr()

	// Health check used by the extension options page.
	resp, err := http.Get(base + "/health")
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", resp.StatusCode)
	}

	body := `{"url":"https://example.com/article/42","title":"Saved from Firefox"}`
	req, _ := http.NewRequest(http.MethodPost, base+"/read-later", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "moz-extension://11111111-2222-3333-4444-555555555555")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST status = %d body=%s", resp.StatusCode, raw)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "moz-extension://11111111-2222-3333-4444-555555555555" {
		t.Fatalf("CORS origin = %q", got)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.OK || payload.ID == "" || payload.Title != "Saved from Firefox" {
		t.Fatalf("reply = %+v raw=%s", payload, raw)
	}
	if len(a.ReadLaterItems) != 1 {
		t.Fatalf("saved items = %d, want 1", len(a.ReadLaterItems))
	}
	item := a.ReadLaterItems[0]
	if item.URL != "https://example.com/article/42" || item.Title != "Saved from Firefox" || item.Source != core.ReadLaterSourceManual {
		t.Fatalf("saved item = %+v", item)
	}

	// A web page origin must never be reflected or allowed to save.
	evilReq, _ := http.NewRequest(http.MethodPost, base+"/read-later", strings.NewReader(`{"url":"https://evil.example/x","title":"bad"}`))
	evilReq.Header.Set("Origin", "https://evil.example")
	resp, err = http.DefaultClient.Do(evilReq)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin status = %d body=%s, want 403", resp.StatusCode, raw)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("foreign origin should not be reflected, got %q", got)
	}
	if len(a.ReadLaterItems) != 1 {
		t.Fatalf("foreign origin saved an item: %d items", len(a.ReadLaterItems))
	}

	// Preflight, method and URL validation.
	optReq, _ := http.NewRequest(http.MethodOptions, base+"/read-later", nil)
	optReq.Header.Set("Origin", "moz-extension://abc")
	resp, _ = http.DefaultClient.Do(optReq)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d, want 204", resp.StatusCode)
	}
	getResp, _ := http.Get(base + "/read-later")
	io.Copy(io.Discard, getResp.Body)
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", getResp.StatusCode)
	}
	badReq, _ := http.NewRequest(http.MethodPost, base+"/read-later", strings.NewReader(`{"url":"javascript:alert(1)","title":"x"}`))
	resp, err = http.DefaultClient.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad URL status = %d, want 400", resp.StatusCode)
	}
	big := bytes.Repeat([]byte("a"), readLaterReceiverMaxBody+10)
	bigReq, _ := http.NewRequest(http.MethodPost, base+"/read-later", bytes.NewReader(big))
	resp, err = http.DefaultClient.Do(bigReq)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status = %d, want 413", resp.StatusCode)
	}
	if len(a.ReadLaterItems) != 1 {
		t.Fatalf("invalid requests changed saved items: %d", len(a.ReadLaterItems))
	}
}

// Without a title the receiver falls back to the page host, matching a
// pasted link.
func TestReadLaterReceiverEmptyTitleFallsBackToHost(t *testing.T) {
	a, _ := setupWorkspaceTestApp(t)
	receiver, err := startReadLaterReceiver(func(rawURL, title string) (core.ReadLaterItem, error) {
		saved, err := a.AddReadLaterLinkFromExtension(rawURL, title)
		if err != nil {
			return core.ReadLaterItem{}, err
		}
		return *saved, nil
	}, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	resp, err := http.Post("http://"+receiver.Addr()+"/read-later", "application/json", strings.NewReader(`{"url":"https://example.org/a","title":"  "}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body=%s", resp.StatusCode, raw)
	}
	if len(a.ReadLaterItems) != 1 || a.ReadLaterItems[0].Title != "example.org" {
		t.Fatalf("items = %+v", a.ReadLaterItems)
	}
}
