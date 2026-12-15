package core

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
)

// ReadLaterSource identifies where a saved item came from. The value is kept in
// the sync payload, so an Android client can show the same origin.
type ReadLaterSource string

const (
	ReadLaterSourceRaindrop ReadLaterSource = "raindrop"
	ReadLaterSourceRSS      ReadLaterSource = "rss"
	ReadLaterSourceManual   ReadLaterSource = "manual"
)

// IsReadLaterSource reports whether s is one of the sources this app produces.
func IsReadLaterSource(s ReadLaterSource) bool {
	switch s {
	case ReadLaterSourceRaindrop, ReadLaterSourceRSS, ReadLaterSourceManual:
		return true
	}
	return false
}

// ReadLaterItem is one saved page. The canonical URL is the identity: the same
// page sent twice from different sources is one item, and its URL survives the
// source (an RSS article may later disappear from its feed). Full page bodies
// are local-only and loaded on demand; only the metadata below is synchronized.
type ReadLaterItem struct {
	ID        string          `json:"id"`                  // "later:" + sha256(canonicalURL)[:16]
	URL       string          `json:"url"`                 // Canonical URL that identifies the page
	Title     string          `json:"title"`               // Title shown in the local list
	Source    ReadLaterSource `json:"source"`              // raindrop, rss or manual
	SourceRef string          `json:"sourceRef,omitempty"` // Origin's own id: Raindrop link, RSS article id, or empty
	Starred   bool            `json:"starred"`             // Star / favorite, no read or archive state exists
	StarredAt int64           `json:"starredAt,omitempty"` // Milliseconds, kept across devices
	CreatedAt int64           `json:"createdAt"`           // Milliseconds, first save time
	UpdatedAt int64           `json:"updatedAt"`           // Milliseconds, last metadata change
	Deleted   bool            `json:"deleted,omitempty"`   // Tombstone, so an older peer cannot revive the item
	DeletedAt int64           `json:"deletedAt,omitempty"` // Milliseconds
}

// SyncRecord is the row put in the sync file: the metadata a peer needs to
// show, star or delete the item. No article body or parsed block is ever added.
func (i ReadLaterItem) SyncRecord() ReadLaterItem {
	return ReadLaterItem{
		ID:        i.ID,
		URL:       i.URL,
		Title:     i.Title,
		Source:    i.Source,
		SourceRef: i.SourceRef,
		Starred:   i.Starred,
		StarredAt: i.StarredAt,
		CreatedAt: i.CreatedAt,
		UpdatedAt: i.UpdatedAt,
		Deleted:   i.Deleted,
		DeletedAt: i.DeletedAt,
	}
}

// NewReadLaterItem builds an item from a page URL. Both the stored URL and the
// id come from the canonical form, so equivalent URLs deduplicate to one item.
// The source reference stays whatever the caller's system uses; it is never
// used as the identity, since the same page can arrive from several sources.
func NewReadLaterItem(rawURL, title string, source ReadLaterSource, sourceRef string, now int64) (ReadLaterItem, bool) {
	canonical := CanonicalURL(rawURL)
	if canonical == "" || !IsReadLaterSource(source) {
		return ReadLaterItem{}, false
	}
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	return ReadLaterItem{
		ID:        ReadLaterItemID(canonical),
		URL:       canonical,
		Title:     strings.TrimSpace(title),
		Source:    source,
		SourceRef: strings.TrimSpace(sourceRef),
		CreatedAt: now,
		UpdatedAt: now,
	}, true
}

// ReadLaterItemID produces a stable id from a canonical URL.
// Example: "later:a1b2c3d4e5f60718".
func ReadLaterItemID(canonicalURL string) string {
	h := sha256.Sum256([]byte(canonicalURL))
	return fmt.Sprintf("later:%x", h[:8])
}

// ApplyStar returns a copy with the star flag set. A second star keeps the
// first star's time, and an unchanged write is a no-op on the stored stamp.
func (i ReadLaterItem) ApplyStar(starred bool, now int64) ReadLaterItem {
	out := i
	if starred == i.Starred {
		return out
	}
	out.Starred = starred
	out.UpdatedAt = max(now, i.UpdatedAt)
	if starred {
		out.StarredAt = out.UpdatedAt
	} else {
		out.StarredAt = 0
	}
	return out
}

// ApplyDelete returns a copy marked deleted. A tombstone is never cleared by
// saving an older record; re-saving the same page starts a new item only after
// the caller explicitly clears the tombstone.
func (i ReadLaterItem) ApplyDelete(now int64) ReadLaterItem {
	out := i
	out.Deleted = true
	out.UpdatedAt = max(now, i.UpdatedAt)
	if i.DeletedAt != 0 {
		out.DeletedAt = min(i.DeletedAt, out.UpdatedAt)
	} else {
		out.DeletedAt = out.UpdatedAt
	}
	return out
}

// ReadLaterSyncState is the lightweight cross-device metadata for saved items.
// It deliberately has no read, archive or body fields.
type ReadLaterSyncState struct {
	SchemaVersion int                      `json:"schemaVersion"`
	UpdatedAt     int64                    `json:"updatedAt,omitempty"`
	Items         map[string]ReadLaterItem `json:"items,omitempty"`
}

func NewReadLaterSyncState() ReadLaterSyncState {
	return ReadLaterSyncState{SchemaVersion: 1, Items: make(map[string]ReadLaterItem)}
}

// Normalize initializes maps an older or hand-edited sync file left out.
func (s *ReadLaterSyncState) Normalize() {
	if s.SchemaVersion == 0 {
		s.SchemaVersion = 1
	}
	if s.Items == nil {
		s.Items = make(map[string]ReadLaterItem)
	}
}

// PublishItem records one item's metadata under its id. A caller republishing
// an unchanged item cannot move its stamp backwards or clear a tombstone.
func (s *ReadLaterSyncState) PublishItem(item ReadLaterItem) bool {
	s.Normalize()
	rec := item.SyncRecord()
	old, exists := s.Items[rec.ID]
	if exists && !readLaterRecordWins(rec, old) {
		return false
	}
	s.Items[rec.ID] = rec
	if rec.UpdatedAt > s.UpdatedAt {
		s.UpdatedAt = rec.UpdatedAt
	}
	return true
}

// MergeReadLaterSync unions several states by last write, with a tombstone
// winning an equal stamp. An old peer's copy of a deleted item stays deleted.
func MergeReadLaterSync(states ...ReadLaterSyncState) ReadLaterSyncState {
	merged := NewReadLaterSyncState()
	for _, s := range states {
		s.Normalize()
		if s.UpdatedAt > merged.UpdatedAt {
			merged.UpdatedAt = s.UpdatedAt
		}
		for id, item := range s.Items {
			old, exists := merged.Items[id]
			if !exists || readLaterRecordWins(item, old) {
				merged.Items[id] = item.SyncRecord()
			}
		}
	}
	return merged
}

func readLaterRecordWins(incoming, existing ReadLaterItem) bool {
	if incoming.UpdatedAt != existing.UpdatedAt {
		return incoming.UpdatedAt > existing.UpdatedAt
	}
	return incoming.Deleted && !existing.Deleted
}
