package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCanonicalURL(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"", ""},
		{"  https://Example.COM/feed/  ", "https://example.com/feed"},
		{"http://example.com:80/rss", "http://example.com/rss"},
		{"https://example.com:443/atom.xml", "https://example.com/atom.xml"},
		{"https://example.com/feed/?utm_source=twitter&utm_medium=social&key=value#section", "https://example.com/feed?key=value"},
		{"https://example.com/blog/?fbclid=xyz123", "https://example.com/blog"},
		{"https://example.com/", "https://example.com"},
		{"daringfireball.net", "https://daringfireball.net"},
		{"tonsky.me/", "https://tonsky.me"},
		{"example.com//", "https://example.com"},
		{"//example.com/rss", "https://example.com/rss"},
		{"example.com/feed/", "https://example.com/feed"},
	}
	for _, c := range cases {
		got := CanonicalURL(c.input)
		if got != c.want {
			t.Errorf("CanonicalURL(%q) = %q; want %q", c.input, got, c.want)
		}
	}
}

func TestFeedIDAndArticleIDDeterministic(t *testing.T) {
	url1 := "https://example.com/feed.xml"
	url2 := "https://EXAMPLE.COM/feed.xml/"
	id1 := FeedID(CanonicalURL(url1))
	id2 := FeedID(CanonicalURL(url2))
	if id1 != id2 {
		t.Fatalf("FeedID should be deterministic for normalized URLs, got %q vs %q", id1, id2)
	}
	const expectedFeedID = "feed:7a775db75c1d6d17"
	if id1 != expectedFeedID {
		t.Fatalf("FeedID(%q) = %q; want %q from independent sha256 oracle", url1, id1, expectedFeedID)
	}

	dedupKey := "https://example.com/item/1"
	artID := ArticleID(id1, dedupKey)
	const expectedArticleID = "art:feed:7a775db75c1d6d17:5979e94e88f5d47b"
	if artID != expectedArticleID {
		t.Fatalf("ArticleID(%q, %q) = %q; want %q from independent sha256 oracle", id1, dedupKey, artID, expectedArticleID)
	}
}

func TestBlocksJSONEmptyHandling(t *testing.T) {
	if got := EncodeBlocksJSON(nil); got != "" {
		t.Fatalf("EncodeBlocksJSON(nil) = %q; want empty string", got)
	}
	if got := EncodeBlocksJSON([]ArticleBlock{}); got != "" {
		t.Fatalf("EncodeBlocksJSON([]) = %q; want empty string", got)
	}
	if got := ParseBlocksJSON(""); got != nil {
		t.Fatalf("ParseBlocksJSON(\"\") = %v; want nil", got)
	}
	if got := ParseBlocksJSON("[]"); got != nil {
		t.Fatalf("ParseBlocksJSON(\"[]\") = %v; want nil", got)
	}
}

func TestArticleDeduplicationKey(t *testing.T) {
	// GUID prioritized over link
	k1 := ArticleDeduplicationKey("unique-guid-123", "https://example.com/post/1", "Title 1")
	if k1 != "unique-guid-123" {
		t.Fatalf("dedup key should prioritize GUID, got %q", k1)
	}

	// Fallback to link when GUID is empty
	k2 := ArticleDeduplicationKey("", "https://EXAMPLE.COM/post/1/?utm_source=rss", "Title 1")
	if k2 != "https://example.com/post/1" {
		t.Fatalf("dedup key should fallback to canonical link, got %q", k2)
	}

	// Fallback to title when link and GUID are empty
	k3 := ArticleDeduplicationKey("", "", "Unique Title Here")
	if k3 != "Unique Title Here" {
		t.Fatalf("dedup key should fallback to title, got %q", k3)
	}

	// Final fallback
	k4 := ArticleDeduplicationKey("", "", "")
	if k4 != "empty" {
		t.Fatalf("dedup key should fallback to 'empty', got %q", k4)
	}
}

func TestParagraphHash(t *testing.T) {
	h1 := ParagraphHash(BlockParagraph, "Hello world", "")
	h2 := ParagraphHash(BlockParagraph, "Hello world", "")
	h3 := ParagraphHash(BlockParagraph, "Different text", "")
	h4 := ParagraphHash(BlockHeading, "Hello world", "")

	if h1 != h2 {
		t.Fatalf("ParagraphHash must be deterministic, got %q != %q", h1, h2)
	}
	if h1 == h3 {
		t.Fatalf("ParagraphHash must differ for different text, got %q == %q", h1, h3)
	}
	if h1 == h4 {
		t.Fatalf("ParagraphHash must differ for different block types, got %q == %q", h1, h4)
	}
}

func TestRSSSyncStateMonotonicReadAbsorption(t *testing.T) {
	now := time.Now().UnixMilli()

	// Device 1 marked article-1 as read
	s1 := NewRSSSyncState("device-mac")
	s1.MarkReads([]string{"art-1"}, now)

	// Device 2 has article-1 unread with a newer timestamp
	s2 := NewRSSSyncState("device-android")
	s2.ReadStates["art-1"] = map[string]RSSReadRecord{
		"device-android": {
			ArticleID: "art-1",
			DeviceID:  "device-android",
			Read:      false,
			UpdatedAt: now + 5000,
		},
	}

	merged := MergeRSSSync(s1, s2)
	if !merged.IsRead("art-1") {
		t.Fatalf("article must remain read under monotonic absorption, even if device 2 has newer unread record")
	}
}

func TestRSSSyncStateTombstoneLWW(t *testing.T) {
	t0 := int64(1000)
	t1 := int64(2000)

	// Device A created a feed at t0
	sA := NewRSSSyncState("devA")
	sA.Feeds["feed-1"] = RSSFeed{
		ID:        "feed-1",
		FeedURL:   "https://example.com/rss",
		Title:     "Old Title",
		UpdatedAt: t0,
		Deleted:   false,
	}

	// Device B deleted feed-1 at t1 with a tombstone
	sB := NewRSSSyncState("devB")
	sB.Feeds["feed-1"] = RSSFeed{
		ID:        "feed-1",
		FeedURL:   "https://example.com/rss",
		Title:     "Old Title",
		UpdatedAt: t1,
		Deleted:   true,
		DeletedAt: t1,
	}

	merged := MergeRSSSync(sA, sB)
	feed, ok := merged.Feeds["feed-1"]
	if !ok {
		t.Fatalf("tombstone feed should exist in merged state")
	}
	if !feed.Deleted || feed.DeletedAt != t1 {
		t.Fatalf("feed tombstone should be respected: deleted=%v, deletedAt=%d", feed.Deleted, feed.DeletedAt)
	}

	// Reverse order merge gives identical result
	mergedRev := MergeRSSSync(sB, sA)
	feedRev := mergedRev.Feeds["feed-1"]
	if !feedRev.Deleted || feedRev.DeletedAt != t1 {
		t.Fatalf("merge order must not affect tombstone resolution")
	}
}

func TestRSSSyncStateFavoritesUseTombstonesAndTieResolution(t *testing.T) {
	a := NewRSSSyncState("device-a")
	a.SetFavorite("art-1", true, 1000)
	if rec := a.Favorites["art-1"]; rec.Deleted || rec.FavoritedAt != 1000 || rec.UpdatedAt != 1000 {
		t.Fatalf("star record = %+v", rec)
	}
	a.SetFavorite("art-1", false, 2000)
	rec := a.Favorites["art-1"]
	if !rec.Deleted || rec.DeletedAt != 2000 || rec.UpdatedAt != 2000 {
		t.Fatalf("unstar record = %+v", rec)
	}
	a.SetFavorite("art-1", true, 2000)
	if rec := a.Favorites["art-1"]; !rec.Deleted || rec.UpdatedAt != 2000 {
		t.Fatalf("a same-time live copy undid the tombstone: %+v", rec)
	}

	stale := NewRSSSyncState("device-b")
	stale.SetFavorite("art-1", true, 1500)
	b := NewRSSSyncState("device-b")
	b.SetFavorite("art-1", false, 2000)
	merged := MergeRSSSync(stale, b)
	if rec := merged.Favorites["art-1"]; !rec.Deleted || rec.UpdatedAt != 2000 {
		t.Fatalf("stale live star revived the article: %+v", rec)
	}

	// A file that predates the favorites section still loads and gains one
	// only when a star is written.
	legacy := SyncState{
		SchemaVersion: 1,
		DeviceID:      "device-a",
		Groups:        map[string]ChannelGroup{},
		Channels:      map[string]Channel{},
		ReadStates:    map[string]map[string]ReadRecord{},
		Favorites:     map[string]FavoriteRecord{},
	}
	normalizeSync(&legacy)
	if len(legacy.RSS.Favorites) != 0 {
		t.Fatalf("a legacy file gained stars: %+v", legacy.RSS.Favorites)
	}
	legacy.SetRSSFavorite("art-new", true, 3000)
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var restored SyncState
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	normalizeSync(&restored)
	if rec := restored.RSS.Favorites["art-new"]; rec.Deleted || rec.FavoritedAt != 3000 {
		t.Fatalf("legacy file did not gain an explicit star record: %+v", rec)
	}
}

func TestRSSSyncStateExcludesArticleContent(t *testing.T) {
	// Verify that RSSSyncState only contains lightweight metadata and cannot serialize article bodies
	syncState := NewRSSSyncState("device-mac")
	syncState.Feeds["feed-1"] = RSSFeed{
		ID:        "feed-1",
		FeedURL:   "https://example.com/rss",
		Title:     "Tech Blog",
		UpdatedAt: 1000,
	}
	syncState.MarkReads([]string{"art-1"}, 1000)
	syncState.SetFavorite("art-1", true, 1000)

	raw, err := json.Marshal(syncState)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	jsonStr := string(raw)
	// Article content fields MUST NEVER appear in sync payload
	for _, forbidden := range []string{"contentHtml", "blocks", "snippet", "paragraphs"} {
		if strings.Contains(jsonStr, `"`+forbidden+`"`) {
			t.Fatalf("sync payload contains forbidden article body field: %q in %s", forbidden, jsonStr)
		}
	}
}

func TestMergeRSSSyncUnionAndUnknownArticleIDs(t *testing.T) {
	a := NewRSSSyncState("device-a")
	b := NewRSSSyncState("device-b")
	a.MarkReads([]string{"art:known"}, 100)
	b.ReadStates["art:unknown"] = map[string]RSSReadRecord{
		"device-b": {Read: true, UpdatedAt: 200},
	}

	merged := MergeRSSSync(a, b)
	for _, id := range []string{"art:known", "art:unknown"} {
		if !merged.IsRead(id) {
			t.Fatalf("merged state lost article %q: %+v", id, merged.ReadStates)
		}
	}
	// An article the local library has never seen is still carried, so a later
	// fetch that brings it in can draw it as already read.
	if got := merged.ReadStates["art:unknown"]["device-b"].UpdatedAt; got != 200 {
		t.Fatalf("unknown article's record = %+v", merged.ReadStates["art:unknown"])
	}
}

func TestMergeRSSSyncIsPure(t *testing.T) {
	a := NewRSSSyncState("device-a")
	b := NewRSSSyncState("device-b")
	a.MarkReads([]string{"art:1"}, 100)
	b.ReadStates["art:1"] = map[string]RSSReadRecord{
		"device-b": {Read: false, UpdatedAt: 999},
	}

	beforeA := len(a.ReadStates["art:1"])
	beforeB := b.ReadStates["art:1"]["device-b"]
	merged := MergeRSSSync(a, b)
	if !merged.IsRead("art:1") {
		t.Fatalf("a read must survive a newer unread record: %+v", merged.ReadStates)
	}
	if len(a.ReadStates["art:1"]) != beforeA {
		t.Fatalf("merge mutated the first input: %+v", a.ReadStates)
	}
	if got := b.ReadStates["art:1"]["device-b"]; got != beforeB {
		t.Fatalf("merge mutated the second input: %+v", got)
	}
	merged.MarkReads([]string{"art:only-merged"}, 1)
	if a.IsRead("art:only-merged") || b.IsRead("art:only-merged") {
		t.Fatal("merged state still shares an input map")
	}
}

func TestRSSReadRecordUsesMapKeys(t *testing.T) {
	s := NewRSSSyncState("device-a")
	s.MarkReads([]string{"art:stable"}, 42)
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		ReadStates map[string]map[string]map[string]any `json:"readStates"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	record, ok := payload.ReadStates["art:stable"]["device-a"]
	if !ok || record["read"] != true || record["updatedAt"] != float64(42) {
		t.Fatalf("read record = %+v", payload.ReadStates)
	}
	for _, redundant := range []string{"articleId", "deviceId"} {
		if _, found := record[redundant]; found {
			t.Fatalf("read record duplicates its map key %q: %+v", redundant, record)
		}
	}
}

// TestRSSSubscriptionRecordCarriesOnlyWhatAPeerNeeds pins the record a device
// publishes for one feed: the stable id, the title the reader shows, the feed
// URL and the record's own stamp. Everything else a feed row holds - the HTTP
// validators, the fetch timestamps, the error state, the local grouping - is
// this device's own fetching and reading, and a peer must not receive it.
func TestRSSSubscriptionRecordCarriesOnlyWhatAPeerNeeds(t *testing.T) {
	feed := RSSFeed{
		ID:                  "feed:a1b2c3d4e5f60718",
		FeedURL:             "https://feeds.example.com/tech.xml",
		SiteURL:             "https://feeds.example.com",
		Title:               "Fetched Title",
		CustomTitle:         "My Tech",
		GroupIDs:            []string{"rss-group-1"},
		AvatarURL:           "https://feeds.example.com/icon.png",
		ETag:                `"v1"`,
		LastModified:        "Wed, 21 Oct 2015 07:28:00 GMT",
		LastFetchedAt:       900,
		FailureCount:        3,
		LastError:           "boom",
		LastErrorAt:         950,
		RefreshIntervalMins: 60,
		UpdatedAt:           1000,
	}

	rec := feed.SubscriptionRecord()
	if rec.ID != feed.ID || rec.FeedURL != feed.FeedURL {
		t.Fatalf("record = %+v, want the feed's id and URL", rec)
	}
	if rec.Title != "My Tech" {
		t.Fatalf("record title = %q, want the title the reader shows", rec.Title)
	}
	if rec.UpdatedAt != feed.UpdatedAt {
		t.Fatalf("record stamp = %d, want the feed's own %d", rec.UpdatedAt, feed.UpdatedAt)
	}

	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"id": true, "title": true, "feedUrl": true, "updatedAt": true}
	for key := range fields {
		if !want[key] {
			t.Fatalf("the published record carries %q, which a peer does not need: %s", key, raw)
		}
	}
	if len(fields) != len(want) {
		t.Fatalf("the published record carries %v, want exactly %v", fields, want)
	}
}

// TestNewRSSArticleExtractionCopiesEveryField pins the mapping from the page
// reader's result to the record the store keeps: an omitted field here would
// silently lose metadata after a restart.
func TestNewRSSArticleExtractionCopiesEveryField(t *testing.T) {
	page := ExtractedArticle{
		Title:            "The headline",
		Author:           "The writer",
		DatePublished:    "2026-11-30T09:00:00Z",
		Dek:              "The standfirst",
		LeadImageURL:     "https://example.com/lead.png",
		Excerpt:          "The short description",
		WordCount:        1234,
		Direction:        "rtl",
		ExtractorName:    MercuryExtractorName,
		ExtractorVersion: MercuryExtractorVersion,
		URL:              "https://example.com/a-post",
	}
	sanitized := "<p>The sanitized whole article.</p>"
	record := NewRSSArticleExtraction("art-1", page, sanitized, 1700, "timeout", 1800)

	want := RSSArticleExtraction{
		ArticleID:        "art-1",
		SanitizedHTML:    sanitized,
		Title:            page.Title,
		Author:           page.Author,
		DatePublished:    page.DatePublished,
		Dek:              page.Dek,
		LeadImageURL:     page.LeadImageURL,
		Excerpt:          page.Excerpt,
		WordCount:        page.WordCount,
		Direction:        page.Direction,
		ExtractorName:    page.ExtractorName,
		ExtractorVersion: page.ExtractorVersion,
		FetchedAt:        1700,
		ContentHash:      fmt.Sprintf("%x", sha256.Sum256([]byte(sanitized))),
		ErrorKind:        "timeout",
		RetryAfterAt:     1800,
		BaseURL:          page.URL,
	}
	if record != want {
		t.Fatalf("extraction record = %+v, want %+v", record, want)
	}
	if record.Succeeded() {
		t.Fatal("an extraction with an error kind must not claim a usable body")
	}
	record.ErrorKind = ""
	if !record.Succeeded() {
		t.Fatal("an extraction with a sanitized body must be usable")
	}
	record.SanitizedHTML = "   "
	if record.Succeeded() {
		t.Fatal("an extraction with an empty body must not be usable")
	}
}

// TestRSSPublishSubscriptionsKeepsAPeersListAndItsTombstones covers the three
// rules the shared subscription list lives by: publishing unions this device's
// feeds into whatever the payload already holds, an unsubscribe is a tombstone
// that every older copy of the feed loses to, and a newer record - a genuine
// re-subscribe - brings the feed back.
func TestRSSPublishSubscriptionsKeepsAPeersListAndItsTombstones(t *testing.T) {
	state := NewRSSSyncState("device-mac")
	live := func(id string, stamp int64) RSSFeed {
		return RSSFeed{ID: id, FeedURL: "https://feeds.example.com/" + id + ".xml", Title: "Feed " + id, UpdatedAt: stamp}
	}

	if !state.PublishSubscriptions([]RSSFeed{live("a", 100)}) {
		t.Fatal("publishing into an empty list reported no change")
	}
	if rec, ok := state.Feeds["a"]; !ok || rec.Title != "Feed a" || rec.Deleted {
		t.Fatalf("published record = %+v, want a live feed", rec)
	}
	if state.PublishSubscriptions([]RSSFeed{live("a", 100)}) {
		t.Fatal("republishing an unchanged feed reported a change")
	}

	peer := NewRSSSyncState("device-android")
	peer.Feeds["b"] = live("b", 200)
	state.MergeFeeds(&peer)
	if _, ok := state.Feeds["b"]; !ok {
		t.Fatalf("the peer's feed did not survive the merge: %+v", state.Feeds)
	}
	if _, ok := state.Feeds["a"]; !ok {
		t.Fatalf("the merge dropped this device's own feed: %+v", state.Feeds)
	}

	// The user unsubscribes feed a on this device.
	tombstone := live("a", 300)
	tombstone.Deleted = true
	tombstone.DeletedAt = 300
	if !state.PublishSubscriptions([]RSSFeed{tombstone}) {
		t.Fatal("publishing the tombstone reported no change")
	}
	if rec := state.Feeds["a"]; !rec.Deleted || rec.DeletedAt != 300 {
		t.Fatalf("published record = %+v, want the unsubscribe", rec)
	}

	// A peer's stale copy of the same feed, republished on every one of its
	// saves, never brings it back.
	stale := NewRSSSyncState("device-android")
	stale.Feeds["a"] = live("a", 200)
	for i := 0; i < 3; i++ {
		state.MergeFeeds(&stale)
		state.PublishSubscriptions([]RSSFeed{stale.Feeds["a"]})
		if rec := state.Feeds["a"]; !rec.Deleted {
			t.Fatalf("save %d revived the unsubscribed feed: %+v", i+1, rec)
		}
	}

	// A copy of the same age loses to the tombstone too, so two devices that
	// stamp the same millisecond cannot undo an unsubscribe by accident.
	tie := NewRSSSyncState("device-ipad")
	tie.Feeds["a"] = live("a", 300)
	state.MergeFeeds(&tie)
	if rec := state.Feeds["a"]; !rec.Deleted {
		t.Fatalf("a live record of the same stamp undid the unsubscribe: %+v", rec)
	}

	// Subscribing again is a newer record, and it brings the feed back.
	if !state.PublishSubscriptions([]RSSFeed{live("a", 400)}) {
		t.Fatal("re-subscribing reported no change")
	}
	if rec := state.Feeds["a"]; rec.Deleted || rec.Title != "Feed a" {
		t.Fatalf("re-subscribed record = %+v, want the live feed", rec)
	}
}
