package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDedupeVideos(t *testing.T) {
	v := []Video{
		{ID: "a", Title: "old", PublishedAt: "2026-01-01T00:00:00Z"},
		{ID: "b", Title: "other", PublishedAt: "2026-01-03T00:00:00Z"},
		{ID: "a", Title: "new", PublishedAt: "2026-01-02T00:00:00Z"},
	}
	got := DedupeVideos(v)
	if len(got) != 2 || got[0].Title != "other" || got[1].Title != "new" {
		t.Fatalf("dedupe: %+v", got)
	}
}

func TestApplyRetention(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	v := []Video{
		{ID: "old", PublishedAt: "2026-01-01T00:00:00Z"},
		{ID: "new", PublishedAt: "2026-03-01T00:00:00Z"},
		{ID: "protected", PublishedAt: "2026-01-01T00:00:00Z"},
	}
	got := ApplyRetention(v, func(v Video) bool { return v.ID == "protected" }, now, DefaultRetention())
	if len(got) != 2 || got[0].ID != "new" || got[1].ID != "protected" {
		t.Fatalf("retention: %+v", got)
	}
}

func TestIsShortAndDuration(t *testing.T) {
	cases := []struct {
		d    string
		w, h int
		want bool
	}{
		{"PT2M30S", 1920, 1080, true},
		{"PT4M0S", 1920, 1080, false},
		{"PT10M0S", 1080, 1920, true},
		{"", 1080, 1920, true},
	}
	for _, c := range cases {
		if got := IsShort(c.d, c.w, c.h); got != c.want {
			t.Errorf("IsShort(%s,%d,%d)=%v want %v", c.d, c.w, c.h, got, c.want)
		}
	}
	if s, ok := DurationSeconds("PT1H2M3S"); !ok || s != 3723 {
		t.Fatalf("duration %d %v", s, ok)
	}
}

func TestRefreshQuota(t *testing.T) {
	if got := RefreshQuota(89, 2, 3); got != 272 {
		t.Fatalf("quota = %d", got)
	}
	if got := RefreshQuota(1, 0, 0); got != 2 {
		t.Fatalf("quota = %d", got)
	}
}

func TestRelativeDate(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct{ raw, want string }{
		{"2026-03-01T11:59:30Z", "just now"},
		{"2026-03-01T11:58:00Z", "2m ago"},
		{"2026-03-01T09:00:00Z", "3h ago"},
		{"2026-02-27T12:00:00Z", "2d ago"},
		{"2026-01-20T12:00:00Z", "5w ago"},
	}
	for _, c := range cases {
		if got := RelativeDate(c.raw, now); got != c.want {
			t.Errorf("relative(%s)=%s want %s", c.raw, got, c.want)
		}
	}
}

func TestParseOPML(t *testing.T) {
	data := []byte(`<?xml version="1.0"?><opml><body>
	<outline text="News"><outline text="Tech" title="Tech"><outline text="Ch A" title="Ch A" type="rss" xmlUrl="https://www.youtube.com/feeds/videos.xml?channel_id=UC_A"/></outline></outline>
	<outline text="Other"><outline text="Ch A" title="Ch A" type="rss" xmlUrl="https://www.youtube.com/feeds/videos.xml?channel_id=UC_A"/></outline>
	</body></opml>`)
	groups, channels, err := ParseOPML(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 {
		t.Fatalf("groups: %+v", groups)
	}
	if len(channels) != 1 || channels[0].ID != "UC_A" || len(channels[0].GroupIDs) != 3 {
		t.Fatalf("channels: %+v", channels)
	}
	for _, g := range groups {
		if g.Name == "News" {
			continue
		}
		if len(g.ChannelIDs) != 1 || g.ChannelIDs[0] != "UC_A" {
			t.Fatalf("group membership: %+v", g)
		}
	}

}

func TestSyncMerge(t *testing.T) {
	a := newSyncState("A")
	b := newSyncState("B")
	a.Groups["g"] = ChannelGroup{ID: "g", Name: "old", UpdatedAt: 10}
	b.Groups["g"] = ChannelGroup{ID: "g", Name: "new", UpdatedAt: 20}
	a.ReadStates["v"] = map[string]ReadRecord{"A": {Read: false, UpdatedAt: 30}}
	b.ReadStates["v"] = map[string]ReadRecord{"B": {Read: true, UpdatedAt: 5}}
	merged := MergeSync(a, b)
	if merged.Groups["g"].Name != "new" {
		t.Fatalf("group LWW: %+v", merged.Groups)
	}
	if !merged.IsRead("v") {
		t.Fatalf("any device read wins: %+v", merged.ReadStates)
	}
}

func TestSyncMergeRSSReads(t *testing.T) {
	a := newSyncState("A")
	b := newSyncState("B")
	a.MarkRSSReads([]string{"art:1"}, 10)
	// A newer unread record from B must never take a read back, and a stale
	// record from B must not replace A's newer read either.
	b.RSS.ReadStates["art:1"] = map[string]RSSReadRecord{
		"B": {Read: false, UpdatedAt: 999},
	}
	b.MarkRSSReads([]string{"art:2"}, 20)

	merged := MergeSync(a, b)
	for _, id := range []string{"art:1", "art:2"} {
		if !merged.IsRSSRead(id) {
			t.Fatalf("merged RSS state lost %q: %+v", id, merged.RSS.ReadStates)
		}
	}
	if got := merged.RSS.ReadStates["art:1"]["A"].UpdatedAt; got != 10 {
		t.Fatalf("device A's read stamp = %d, want 10", got)
	}
	if merged.IsRSSRead("art:never-seen") {
		t.Fatal("an unknown article must not read as read")
	}

	merged.MarkRSSReads([]string{"art:only-merged"}, 30)
	if a.IsRSSRead("art:only-merged") || b.IsRSSRead("art:only-merged") {
		t.Fatal("MergeSync shared an RSS map with its inputs")
	}
}

func TestSyncFileWithoutRSSSectionLoadsAndSavesReads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "youtube-reader-sync.json")
	legacy := `{"schemaVersion":1,"deviceID":"A","updatedAt":7,"groups":{},"channels":{},"readStates":{},"favorites":{}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := LoadSyncWithConflicts(path, "A")
	if err != nil {
		t.Fatal(err)
	}
	if state.RSS == nil || len(state.RSS.ReadStates) != 0 {
		t.Fatalf("legacy file did not load with an empty RSS vector: %+v", state.RSS)
	}
	state.MarkRSSReads([]string{"art:shared"}, 100)
	if err := SaveSyncAtomic(path, state); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadSyncWithConflicts(path, "B")
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.IsRSSRead("art:shared") {
		t.Fatalf("second device did not absorb the read: %+v", reloaded.RSS.ReadStates)
	}
}

func TestSyncConflictMergeIncludesRSSReads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sync.json")
	main := newSyncState("A")
	main.MarkRSSReads([]string{"art:main"}, 10)
	if err := SaveSyncAtomic(path, main); err != nil {
		t.Fatal(err)
	}
	conflict := newSyncState("B")
	conflict.MarkRSSReads([]string{"art:conflict"}, 20)
	data, err := json.Marshal(conflict)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".sync-conflict-1", data, 0o600); err != nil {
		t.Fatal(err)
	}
	merged, err := LoadSyncWithConflicts(path, "A")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"art:main", "art:conflict"} {
		if !merged.IsRSSRead(id) {
			t.Fatalf("conflict merge lost %q: %+v", id, merged.RSS.ReadStates)
		}
	}
}

func TestSyncLoadAttributesRSSReadsToTheLoadingDevice(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "youtube-reader-sync.json")
	a := newSyncState("A")
	a.MarkRSSReads([]string{"art:from-a"}, 10)
	if err := SaveSyncAtomic(path, a); err != nil {
		t.Fatal(err)
	}

	b, err := LoadSyncWithConflicts(path, "B")
	if err != nil {
		t.Fatal(err)
	}
	if b.RSS.DeviceID != "B" {
		t.Fatalf("the loaded RSS device id = %q, want the loading device %q", b.RSS.DeviceID, "B")
	}
	b.MarkRSSReads([]string{"art:from-b"}, 20)
	if err := SaveSyncAtomic(path, b); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		RSS struct {
			ReadStates map[string]map[string]RSSReadRecord `json:"readStates"`
		} `json:"rss"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload.RSS.ReadStates["art:from-b"]["B"]; !ok {
		t.Fatalf("the second device's read is recorded as %+v, want it under %q", payload.RSS.ReadStates["art:from-b"], "B")
	}
	if _, ok := payload.RSS.ReadStates["art:from-a"]["A"]; !ok {
		t.Fatalf("the first device's read left its own key: %+v", payload.RSS.ReadStates["art:from-a"])
	}

	again, err := LoadSyncWithConflicts(path, "A")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"art:from-a", "art:from-b"} {
		if !again.IsRSSRead(id) {
			t.Fatalf("the round trip lost %q: %+v", id, again.RSS.ReadStates)
		}
	}
}

// TestSyncFileRSSShapeMatchesTheAndroidContract pins the `rss` object to the
// shape docs/android/parity.md 9.1 freezes for Android: the keys the contract
// documents, `feeds` only when a device published a subscription list, and no
// always-empty sections beside them.
func TestSyncFileRSSShapeMatchesTheAndroidContract(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "youtube-reader-sync.json")
	state := newSyncState("A")
	state.MarkRSSReads([]string{"art:shape"}, 10)
	if err := SaveSyncAtomic(path, state); err != nil {
		t.Fatal(err)
	}
	readRSSKeys := func() map[string]bool {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			RSS map[string]json.RawMessage `json:"rss"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatal(err)
		}
		got := make(map[string]bool, len(payload.RSS))
		for key := range payload.RSS {
			got[key] = true
		}
		return got
	}

	want := map[string]bool{"schemaVersion": true, "deviceId": true, "updatedAt": true, "readStates": true}
	if got := readRSSKeys(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the rss object carries %v, want the contract's %v", got, want)
	}

	// A published subscription list adds exactly the one key the contract names
	// for it.
	state.RSS.PublishSubscriptions([]RSSFeed{{ID: "feed:mine", FeedURL: "https://feeds.example.com/mine.xml", Title: "Mine", UpdatedAt: 5}})
	if err := SaveSyncAtomic(path, state); err != nil {
		t.Fatal(err)
	}
	want["feeds"] = true
	if got := readRSSKeys(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the rss object carries %v, want the contract's %v", got, want)
	}

	// A section a peer filled in is carried unchanged by this device's save.
	peer := newSyncState("B")
	peer.RSS.Feeds["feed:peer"] = RSSFeed{ID: "feed:peer", FeedURL: "https://feeds.example.com/peer.xml", UpdatedAt: 5}
	if err := SaveSyncAtomic(path, peer); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadSyncWithConflicts(path, "A")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.RSS.Feeds["feed:peer"]; !ok {
		t.Fatalf("the peer's feed did not round trip: %+v", reloaded.RSS.Feeds)
	}
}

func TestSyncRenameGroup(t *testing.T) {
	s := newSyncState("A")
	s.Groups["g"] = ChannelGroup{ID: "g", Name: "Tech", ChannelIDs: []string{"UC_1"}, UpdatedAt: 10}
	if !s.RenameGroup("g", "Technology", 50) {
		t.Fatal("rename existing group should return true")
	}
	if s.Groups["g"].Name != "Technology" || s.Groups["g"].UpdatedAt != 50 {
		t.Fatalf("renamed group state: %+v", s.Groups["g"])
	}
	if s.UpdatedAt != 50 {
		t.Fatalf("sync UpdatedAt = %d, want 50", s.UpdatedAt)
	}
	if s.RenameGroup("nonexistent", "Tech", 60) {
		t.Fatal("rename nonexistent group should return false")
	}
	if s.RenameGroup("g", "   ", 60) {
		t.Fatal("rename group to blank should return false")
	}
	if s.Groups["g"].Name != "Technology" {
		t.Fatalf("blank rename modified group name: %+v", s.Groups["g"])
	}
}

func TestSyncAtomicAndConflictMerge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sync.json")
	s := newSyncState("A")
	s.Groups["g"] = ChannelGroup{ID: "g", Name: "main", UpdatedAt: 10}
	if err := SaveSyncAtomic(path, s); err != nil {
		t.Fatal(err)
	}
	conflict := newSyncState("B")
	conflict.Groups["h"] = ChannelGroup{ID: "h", Name: "conflict", UpdatedAt: 20}
	data, _ := json.Marshal(conflict)
	if err := os.WriteFile(path+".sync-conflict-1", data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSyncWithConflicts(path, "A")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Groups) != 2 {
		t.Fatalf("merged groups: %+v", got.Groups)
	}
	cleaned := false
	CleanupSyncConflicts(path, func(p string) bool { cleaned = strings.Contains(p, "sync-conflict"); return cleaned })
	if !cleaned {
		t.Fatal("conflict copy cleanup not invoked")
	}
}

func TestFavoritePreservesTime(t *testing.T) {
	s := newSyncState("A")
	v := Video{ID: "v", Title: "one"}
	now := time.Now().UnixMilli()
	s.SetFavorite(v, true, now)
	first := s.Favorites["v"].FavoritedAt
	v.Title = "two"
	s.SetFavorite(v, true, now+100)
	if s.Favorites["v"].FavoritedAt != first || s.Favorites["v"].Video.Title != "two" {
		t.Fatalf("favorite upsert: %+v", s.Favorites["v"])
	}
}

func TestStableGroupID(t *testing.T) {
	if !strings.HasPrefix(StableGroupID("News"), "group-") || StableGroupID("News") == StableGroupID("Sports") {
		t.Fatal("unstable group id")
	}
	if !reflect.DeepEqual(StableGroupID("News"), StableGroupID("News")) {
		t.Fatal("nondeterministic group id")
	}
}
