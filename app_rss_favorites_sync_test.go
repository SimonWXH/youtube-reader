package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/simon/youtube-reader/core"
)

func sharedRSSFavorite(t *testing.T, path, articleID string) core.RSSFavoriteRecord {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the shared sync file: %v", err)
	}
	var payload struct {
		RSS struct {
			Favorites map[string]core.RSSFavoriteRecord `json:"favorites"`
		} `json:"rss"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("the shared sync file is not readable JSON: %v", err)
	}
	return payload.RSS.Favorites[articleID]
}

func TestSetRSSArticleStarredPublishesTheSharedFavorite(t *testing.T) {
	syncPath := filepath.Join(t.TempDir(), "youtube-reader-sync.json")
	a := newSyncTestApp(t, "device-mac", syncPath)
	ctx := context.Background()
	now := time.Now().UnixMilli()
	feed := core.RSSFeed{ID: "feed-fav", FeedURL: "https://feeds.example.com/fav.xml", Title: "Favorites", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatalf("save the feed: %v", err)
	}
	if err := a.Store.SaveRSSArticles(ctx, []core.RSSArticle{{
		ID: "art-fav", FeedID: feed.ID, Title: "Star me", Link: "https://feeds.example.com/fav/1",
		PublishedAt: time.Now().Format(time.RFC3339), UpdatedAt: now,
	}}); err != nil {
		t.Fatalf("save the article: %v", err)
	}

	if err := a.SetRSSArticleStarred("art-fav", true); err != nil {
		t.Fatalf("star the article: %v", err)
	}
	rec := sharedRSSFavorite(t, syncPath, "art-fav")
	if rec.ArticleID != "art-fav" || rec.Deleted || rec.FavoritedAt == 0 || rec.UpdatedAt == 0 {
		t.Fatalf("the shared file did not gain a live star record: %+v", rec)
	}

	// A peer's older live copy cannot revive an unstar once the tombstone has
	// reached the file, even through a later save of the whole payload.
	if err := a.SetRSSArticleStarred("art-fav", false); err != nil {
		t.Fatalf("unstar the article: %v", err)
	}
	removed := sharedRSSFavorite(t, syncPath, "art-fav")
	if !removed.Deleted || removed.DeletedAt == 0 || removed.UpdatedAt == 0 {
		t.Fatalf("the shared file did not keep the unstar tombstone: %+v", removed)
	}
	stale := core.NewRSSSyncState("device-peer")
	stale.SetFavorite("art-fav", true, removed.UpdatedAt-1000)
	a.Sync.MergeRSSFavorites(&stale)
	if err := a.SaveSync(); err != nil {
		t.Fatalf("save after the peer republished: %v", err)
	}
	if got := sharedRSSFavorite(t, syncPath, "art-fav"); !got.Deleted || got.UpdatedAt != removed.UpdatedAt {
		t.Fatalf("a stale live star revived the article: %+v", got)
	}
}

func TestLaunchPublishesStarsPredatingTheSharedFavoritesMap(t *testing.T) {
	dir := launchHome(t)
	writeLaunchSettings(t, dir, core.Settings{LastSelectedDestination: "all"})
	syncPath := filepath.Join(dir, "youtube-reader-sync.json")
	ctx := context.Background()
	state := core.SyncState{
		SchemaVersion: 1,
		DeviceID:      "device-mac",
		Groups:        map[string]core.ChannelGroup{},
		Channels:      map[string]core.Channel{},
		ReadStates:    map[string]map[string]core.ReadRecord{},
		Favorites:     map[string]core.FavoriteRecord{},
	}
	if err := core.SaveSyncAtomic(syncPath, state); err != nil {
		t.Fatalf("write a legacy sync file: %v", err)
	}
	store, err := core.OpenStore(ctx, filepath.Join(dir, "videos.sqlite"))
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	now := time.Now().UnixMilli()
	starredAt := now - 10_000
	feed := core.RSSFeed{ID: "feed-legacy-star", FeedURL: "https://feeds.example.com/legacy.xml", Title: "Legacy", UpdatedAt: now}
	if err := store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatalf("save the feed: %v", err)
	}
	if err := store.SaveRSSArticles(ctx, []core.RSSArticle{{
		ID: "art-legacy-star", FeedID: feed.ID, Title: "Starred before sync", Link: "https://feeds.example.com/legacy/1",
		PublishedAt: time.Now().Format(time.RFC3339), Starred: true, StarredAt: starredAt, UpdatedAt: now,
	}}); err != nil {
		t.Fatalf("save the starred article: %v", err)
	}
	store.Close()

	a, err := LoadApp()
	if err != nil {
		t.Fatalf("LoadApp: %v", err)
	}
	defer a.Close()
	rec := sharedRSSFavorite(t, syncPath, "art-legacy-star")
	if rec.Deleted || rec.FavoritedAt != starredAt {
		t.Fatalf("the legacy star was not published at its stored time: %+v", rec)
	}
}
