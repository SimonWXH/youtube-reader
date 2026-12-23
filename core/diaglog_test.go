package core

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestDiagLogRingBufferAndClear(t *testing.T) {
	l := NewDiagLog(3)
	l.Record("rss", "refresh_done", "", map[string]int{"feeds": 4, "added": 2})
	l.Record("yt", "refresh_done", "", map[string]int{"videos": 5})
	l.Record("weread", "sync_done", "", map[string]int{"books": 12})
	l.Record("readlater", "reload_done", "", map[string]int{"items": 7})

	entries := l.Entries()
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if entries[0].Module != "yt" || entries[1].Module != "weread" || entries[2].Module != "readlater" {
		t.Fatalf("unexpected ring order: %+v", entries)
	}

	text := l.FormatText()
	if !strings.Contains(text, "[yt] refresh_done") || !strings.Contains(text, "books=12") {
		t.Fatalf("unexpected formatted text: %q", text)
	}

	l.Clear()
	if l.Len() != 0 || l.FormatText() != "" {
		t.Fatalf("expected empty log after Clear")
	}
}

func TestDiagLogSanitizesSensitiveKeysAndValues(t *testing.T) {
	l := NewDiagLog(10)
	l.RecordSafe("auth", "sync_check", "http_401", map[string]string{
		"cookie":        "wr_skey=secret123; wr_vid=999",
		"api_key":       "AIzaSyDummySecretKeyValue123456789",
		"ai_key":        "sk-1234567890abcdef123456",
		"token":         "Bearer eyJhbGciOiJIUzI1NiJ9.payload",
		"authorization": "Bearer super-secret-token",
		"note":          "这是一段私人微信读书笔记正文",
		"highlight":     "这是一段划线内容",
		"body":          "article full body text should never appear",
		"prompt":        "custom translation prompt",
		"items_count":   "3",
		"status":        "ok",
		"leak_bearer":   "Bearer secret-value-xyz",
		"leak_cookie":   "wr_skey=abc123def456",
		"leak_sk":       "sk-abcdef1234567890",
		"leak_opaque":   "abcdefghijklmnopqrstuvwxyz0123456789",
	})

	text := l.FormatText()
	forbidden := []string{
		"secret123",
		"AIzaSyDummySecretKeyValue123456789",
		"sk-1234567890abcdef123456",
		"eyJhbGciOiJIUzI1NiJ9",
		"super-secret-token",
		"私人微信读书笔记正文",
		"这是一段划线内容",
		"article full body text",
		"custom translation prompt",
		"secret-value-xyz",
		"abc123def456",
		"sk-abcdef1234567890",
		"abcdefghijklmnopqrstuvwxyz0123456789",
	}
	for _, bad := range forbidden {
		if strings.Contains(text, bad) {
			t.Errorf("sanitized log leaked sensitive value %q in %q", bad, text)
		}
	}
	if !strings.Contains(text, "items_count=3") || !strings.Contains(text, "status=ok") {
		t.Errorf("expected safe diagnostic fields to remain, got %q", text)
	}
	if !strings.Contains(text, "[redacted]") {
		t.Errorf("expected sensitive value patterns to be redacted, got %q", text)
	}
}

func TestDiagLogConcurrentAccess(t *testing.T) {
	l := NewDiagLog(50)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				l.Record("worker", fmt.Sprintf("ev_%d", j), "", map[string]int{"id": id})
				_ = l.Entries()
			}
		}(i)
	}
	wg.Wait()
	if l.Len() != 50 {
		t.Fatalf("expected full ring buffer (50), got %d", l.Len())
	}
}
