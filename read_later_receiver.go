package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/simon/youtube-reader/core"
)

// defaultReadLaterReceiverAddr is the loopback address the Firefox extension
// posts a saved page to. It binds only to 127.0.0.1: the extension runs on the
// same Mac and no other machine can reach the channel.
const (
	defaultReadLaterReceiverAddr = "127.0.0.1:17832"
	readLaterReceiverMaxBody     = 64 << 10
)

// readLaterReceiver is the local HTTP channel behind the Firefox extension's
// one-click save. It accepts a JSON POST at /read-later with the page's URL
// and title, saves it through the same manual source as a pasted link, and
// answers 200 with the saved item. Only the extension's own origin is
// reflected in CORS; a request with a web page Origin is refused so an
// arbitrary site cannot quietly add links to Read Later.
type readLaterReceiver struct {
	server   *http.Server
	listener net.Listener
	addr     string
	add      func(rawURL, title string) (core.ReadLaterItem, error)
}

func startReadLaterReceiver(add func(rawURL, title string) (core.ReadLaterItem, error), addr string) (*readLaterReceiver, error) {
	if add == nil {
		return nil, errors.New("read later receiver needs an add callback")
	}
	if strings.TrimSpace(addr) == "" {
		addr = defaultReadLaterReceiverAddr
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	r := &readLaterReceiver{listener: ln, addr: ln.Addr().String(), add: add}
	mux := http.NewServeMux()
	mux.HandleFunc("/read-later", r.serveReadLater)
	mux.HandleFunc("/health", r.serveHealth)
	r.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = r.server.Serve(ln)
	}()
	return r, nil
}

// Addr is the bound loopback address, useful when the port was chosen as 0.
func (r *readLaterReceiver) Addr() string { return r.addr }

// Close stops the receiver and releases its port.
func (r *readLaterReceiver) Close() error {
	if r == nil || r.server == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.server.Shutdown(ctx)
}

func (r *readLaterReceiver) serveHealth(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "read-later"})
}

func (r *readLaterReceiver) allowedOrigin(origin string) bool {
	return origin == "" || strings.HasPrefix(origin, "moz-extension://")
}

func (r *readLaterReceiver) setCORS(w http.ResponseWriter, req *http.Request) bool {
	origin := req.Header.Get("Origin")
	if !r.allowedOrigin(origin) {
		return false
	}
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	}
	return true
}

func (r *readLaterReceiver) serveReadLater(w http.ResponseWriter, req *http.Request) {
	if !r.setCORS(w, req) {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "origin not allowed"})
		return
	}
	if req.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if req.Method != http.MethodPost {
		w.Header().Set("Allow", "POST, OPTIONS")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, readLaterReceiverMaxBody+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "could not read the request"})
		return
	}
	if len(body) > readLaterReceiverMaxBody {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "request too large"})
		return
	}
	var payload struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "expected JSON with url and title"})
		return
	}
	payload.URL = strings.TrimSpace(payload.URL)
	payload.Title = strings.TrimSpace(payload.Title)
	parsed, err := url.Parse(payload.URL)
	if payload.URL == "" || err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "url must be an http or https address"})
		return
	}
	item, err := r.add(payload.URL, payload.Title)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"id":    item.ID,
		"url":   item.URL,
		"title": item.Title,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
