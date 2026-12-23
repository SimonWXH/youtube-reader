package core

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const DefaultDiagLogCapacity = 200

// DiagEntry is a single sanitized diagnostic log event.
// It is memory-only and must never carry cookies, tokens, keys, or user content.
type DiagEntry struct {
	Time      time.Time
	Module    string
	Event     string
	ErrorType string
	Fields    map[string]string
}

func (e DiagEntry) FormatLine() string {
	var b strings.Builder
	b.WriteString(e.Time.Format("15:04:05"))
	b.WriteString(" [")
	b.WriteString(e.Module)
	b.WriteString("] ")
	b.WriteString(e.Event)
	if e.ErrorType != "" {
		b.WriteString(" err=")
		b.WriteString(e.ErrorType)
	}
	if len(e.Fields) > 0 {
		keys := make([]string, 0, len(e.Fields))
		for k := range e.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteByte(' ')
			b.WriteString(k)
			b.WriteByte('=')
			b.WriteString(e.Fields[k])
		}
	}
	return b.String()
}

// DiagLog is a bounded, thread-safe, strictly sanitized ring buffer for runtime diagnostics.
type DiagLog struct {
	mu       sync.Mutex
	capacity int
	entries  []DiagEntry
	next     int
	full     bool
}

// DefaultDiagLog is the process-local diagnostic log ring buffer.
// It is never persisted into sync files.
var DefaultDiagLog = NewDiagLog(DefaultDiagLogCapacity)

func NewDiagLog(capacity int) *DiagLog {
	if capacity <= 0 {
		capacity = DefaultDiagLogCapacity
	}
	return &DiagLog{
		capacity: capacity,
		entries:  make([]DiagEntry, capacity),
	}
}

var diagForbiddenKeySubstrings = []string{
	"cookie",
	"token",
	"apikey",
	"api_key",
	"aikey",
	"ai_key",
	"secret",
	"password",
	"passwd",
	"authorization",
	"bearer",
	"session",
	"credential",
	"highlight",
	"note",
	"quote",
	"content",
	"body",
	"article",
	"excerpt",
	"summary",
	"prompt",
	"key",
	"email",
}

var diagSensitiveValuePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(bearer|basic)\s+\S+`),
	regexp.MustCompile(`(?i)\b(wr_skey|wr_vid|wr_rt|set-cookie|cookie)\s*[:=]\s*[^;\s]+`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{8,}\b`),
	regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{16,}\b`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{16,}\b`),
}

func isForbiddenDiagKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return true
	}
	for _, sub := range diagForbiddenKeySubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

func sanitizeDiagToken(raw string, maxLen int) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	if s == "" {
		return ""
	}
	for _, re := range diagSensitiveValuePatterns {
		if re.MatchString(s) {
			return "[redacted]"
		}
	}
	if len(s) >= 32 && !strings.Contains(s, " ") {
		return "[redacted]"
	}
	if maxLen > 0 && len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}

// Record appends a diagnostic event with integer count fields.
func (l *DiagLog) Record(module, event, errType string, counts map[string]int) {
	if l == nil {
		return
	}
	var fields map[string]string
	if len(counts) > 0 {
		fields = make(map[string]string, len(counts))
		for k, v := range counts {
			if isForbiddenDiagKey(k) {
				continue
			}
			fields[sanitizeDiagToken(k, 32)] = fmt.Sprintf("%d", v)
		}
	}
	l.append(module, event, errType, fields)
}

// RecordSafe appends a diagnostic event with strictly sanitized string fields.
// Forbidden keys are dropped and sensitive-looking values are redacted.
func (l *DiagLog) RecordSafe(module, event, errType string, fields map[string]string) {
	if l == nil {
		return
	}
	var clean map[string]string
	if len(fields) > 0 {
		clean = make(map[string]string, len(fields))
		for k, v := range fields {
			if isForbiddenDiagKey(k) {
				continue
			}
			ck := sanitizeDiagToken(k, 32)
			if ck == "" {
				continue
			}
			clean[ck] = sanitizeDiagToken(v, 48)
		}
	}
	l.append(module, event, errType, clean)
}

func (l *DiagLog) append(module, event, errType string, fields map[string]string) {
	entry := DiagEntry{
		Time:      time.Now(),
		Module:    sanitizeDiagToken(module, 24),
		Event:     sanitizeDiagToken(event, 48),
		ErrorType: sanitizeDiagToken(errType, 48),
		Fields:    fields,
	}
	if entry.Module == "" {
		entry.Module = "app"
	}
	if entry.Event == "" {
		entry.Event = "event"
	}

	l.mu.Lock()
	l.entries[l.next] = entry
	l.next = (l.next + 1) % l.capacity
	if l.next == 0 {
		l.full = true
	}
	l.mu.Unlock()
}

// Entries returns a snapshot of entries in chronological order (oldest first).
func (l *DiagLog) Entries() []DiagEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.full {
		out := make([]DiagEntry, l.next)
		copy(out, l.entries[:l.next])
		return out
	}
	out := make([]DiagEntry, l.capacity)
	n := copy(out, l.entries[l.next:])
	copy(out[n:], l.entries[:l.next])
	return out
}

// FormatText formats all buffered entries as newline-separated plain text.
func (l *DiagLog) FormatText() string {
	entries := l.Entries()
	if len(entries) == 0 {
		return ""
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = e.FormatLine()
	}
	return strings.Join(lines, "\n")
}

// Len returns the number of buffered entries.
func (l *DiagLog) Len() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.full {
		return l.capacity
	}
	return l.next
}

// Clear removes all buffered diagnostic entries.
func (l *DiagLog) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.entries {
		l.entries[i] = DiagEntry{}
	}
	l.next = 0
	l.full = false
}
