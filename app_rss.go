package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/simon/youtube-reader/core"
)

// orderRSSGroups arranges the groups in the order specified by storedOrder,
// followed by any groups not in storedOrder sorted by SortOrder and name.
func orderRSSGroups(groups []core.RSSGroup, storedOrder []string) []core.RSSGroup {
	if len(groups) <= 1 {
		return groups
	}
	byID := make(map[string]core.RSSGroup, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}
	ordered := make([]core.RSSGroup, 0, len(groups))
	seen := make(map[string]bool, len(groups))
	for _, id := range storedOrder {
		if g, ok := byID[id]; ok && !seen[id] {
			ordered = append(ordered, g)
			seen[id] = true
		}
	}
	var remaining []core.RSSGroup
	for _, g := range groups {
		if !seen[g.ID] {
			remaining = append(remaining, g)
		}
	}
	sort.SliceStable(remaining, func(i, j int) bool {
		if remaining[i].SortOrder != remaining[j].SortOrder {
			return remaining[i].SortOrder < remaining[j].SortOrder
		}
		return strings.ToLower(remaining[i].Name) < strings.ToLower(remaining[j].Name)
	})
	return append(ordered, remaining...)
}

// orderRSSFeeds orders feeds based on storedOrder, followed by any remaining feeds sorted by display name.
func orderRSSFeeds(feeds []core.RSSFeed, storedOrder []string) []core.RSSFeed {
	if len(feeds) <= 1 {
		return feeds
	}
	byID := make(map[string]core.RSSFeed, len(feeds))
	for _, f := range feeds {
		byID[f.ID] = f
	}
	ordered := make([]core.RSSFeed, 0, len(feeds))
	seen := make(map[string]bool, len(feeds))
	for _, id := range storedOrder {
		if f, ok := byID[id]; ok && !seen[id] {
			ordered = append(ordered, f)
			seen[id] = true
		}
	}
	var remaining []core.RSSFeed
	for _, f := range feeds {
		if !seen[f.ID] {
			remaining = append(remaining, f)
		}
	}
	sort.SliceStable(remaining, func(i, j int) bool {
		return strings.ToLower(remaining[i].DisplayName()) < strings.ToLower(remaining[j].DisplayName())
	})
	return append(ordered, remaining...)
}

// ReloadRSS refreshes all in-memory RSS feeds, groups, articles, and counts from SQLite.
func (a *App) ReloadRSS() error {
	if a.Store == nil {
		return nil
	}
	ctx := context.Background()
	feeds, err := a.Store.ListRSSFeeds(ctx, false)
	if err != nil {
		return err
	}
	groups, err := a.Store.ListRSSGroups(ctx, false)
	if err != nil {
		return err
	}
	articles, err := a.Store.ListRSSArticleSummaries(ctx, core.RSSArticleFilter{})
	if err != nil {
		return err
	}

	a.RSSFeeds = feeds
	a.RSSGroups = orderRSSGroups(groups, a.settingsSnapshot().RSSGroupOrder)
	a.RSSArticles = articles
	a.selectedRSSCache = nil
	a.applySyncedRSSReads(a.clockNow().UnixMilli())
	// A reload follows a fetch settling or a refresh rather than the reader
	// changing the view, so the unread column keeps the rows it already has and
	// gains the articles the library has gained.
	a.mergeRSSUnreadMembership()
	a.reloadRSSCounts()
	return nil
}

// applySyncedRSSReads makes the merged sync file's read vector visible in the
// local store, the article column and the sidebar's unread counts. Only the
// reads the library still shows unread are written, which is the whole diff a
// sync load can add, so a reload never rewrites the read history it already
// holds. It only marks articles read, so a stale or older file can never bring
// one back unread. A store that refuses the write is logged: the read stays in
// the merged state and the next pass takes it in, so it never fails the work
// that asked for it.
func (a *App) applySyncedRSSReads(now int64) {
	if a.Store == nil || a.Sync.RSS == nil {
		return
	}
	synced := make(map[string]bool, 8)
	ids := make([]string, 0, 8)
	for _, art := range a.RSSArticles {
		if art.Read || !a.Sync.IsRSSRead(art.ID) {
			continue
		}
		synced[art.ID] = true
		ids = append(ids, art.ID)
	}
	if art := a.selectedRSSCache; art != nil && !art.Read && !synced[art.ID] && a.Sync.IsRSSRead(art.ID) {
		synced[art.ID] = true
		ids = append(ids, art.ID)
	}
	if len(ids) == 0 {
		return
	}
	if _, err := a.Store.MarkRSSArticlesRead(context.Background(), core.RSSReadScope{ArticleIDs: ids}, a.DeviceID, true, now); err != nil {
		log.Printf("apply synced RSS reads: %v", err)
		return
	}
	for i := range a.RSSArticles {
		if !synced[a.RSSArticles[i].ID] {
			continue
		}
		a.RSSArticles[i].Read = true
		a.RSSArticles[i].ReadAt = now
		a.RSSArticles[i].UpdatedAt = now
	}
	if art := a.selectedRSSCache; art != nil && synced[art.ID] && !art.Read {
		art.Read = true
		art.ReadAt = now
		art.UpdatedAt = now
	}
	a.reloadRSSCounts()
}

// reloadRSSCounts reloads the unread and starred totals the RSS sidebar shows.
// Every writer of an article's read or starred state calls it so those counts
// never disagree with the article column.
func (a *App) reloadRSSCounts() {
	if a.Store == nil {
		return
	}
	a.RSCCountReloads++
	ctx := context.Background()
	unreadMap, _ := a.Store.RSSUnreadCounts(ctx)
	if unreadMap == nil {
		unreadMap = make(map[string]int)
	}
	a.RSSUnreadMap = unreadMap
	a.RSSTotalUnread, _ = a.Store.RSSTotalUnreadCount(ctx)
	a.RSSStarredTotal, _ = a.Store.RSSStarredCount(ctx)
}

// RSSTodayUnreadCount returns the unread articles the Today destination holds
// at the app's current clock, so the sidebar row, the column header and the
// filtered list always read the same moment.
func (a *App) RSSTodayUnreadCount() int {
	return rssTodayUnread(a.RSSArticles, a.clockNow())
}

// rssTodayUnread counts the unread articles the Today destination holds: the
// summaries it filters, so the row's count is never wider than its list.
func rssTodayUnread(articles []core.RSSArticle, now time.Time) int {
	count := 0
	for _, art := range articles {
		if !art.Read && rssPublishedWithin(art, now) {
			count++
		}
	}
	return count
}

// RSSGroupCollapsed reports whether an RSS group is folded in the sidebar.
func (a *App) RSSGroupCollapsed(id string) bool {
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	return a.Settings.RSSExpandedGroups != nil && a.Settings.RSSExpandedGroups[id]
}

// SetRSSGroupCollapsed stores the fold state of an RSS group in local settings.
func (a *App) SetRSSGroupCollapsed(id string, collapsed bool) error {
	_, err := a.updateSettings(func(s *core.Settings) bool {
		if s.RSSExpandedGroups == nil {
			s.RSSExpandedGroups = make(map[string]bool)
		}
		if s.RSSExpandedGroups[id] == collapsed {
			return false
		}
		s.RSSExpandedGroups[id] = collapsed
		return true
	})
	return err
}

// HasRSSFeed reports whether a feed with feedID is already subscribed.
func (a *App) HasRSSFeed(feedID string) bool {
	for _, f := range a.RSSFeeds {
		if f.ID == feedID {
			return true
		}
	}
	return false
}

// rssFeedsByID returns each loaded RSS feed keyed by its ID, so list and
// reader rows can draw the feed's icon and display name in one lookup.
func (a *App) rssFeedsByID() map[string]core.RSSFeed {
	feeds := make(map[string]core.RSSFeed, len(a.RSSFeeds))
	for _, f := range a.RSSFeeds {
		feeds[f.ID] = f
	}
	return feeds
}

// RSSFeedByID returns the feed matching feedID, or an empty RSSFeed if not found.
func (a *App) RSSFeedByID(feedID string) core.RSSFeed {
	for _, f := range a.RSSFeeds {
		if f.ID == feedID {
			return f
		}
	}
	return core.RSSFeed{}
}

// RSSGroupByID returns the group matching groupID, or an empty RSSGroup if not found.
func (a *App) RSSGroupByID(groupID string) core.RSSGroup {
	for _, g := range a.RSSGroups {
		if g.ID == groupID {
			return g
		}
	}
	return core.RSSGroup{}
}

// uniqueRSSGroupName returns name, or name with the first free numeric suffix,
// so no two active groups share a name case-insensitively. The names come from
// the store, so a stale in-memory snapshot cannot let a duplicate through.
func (a *App) uniqueRSSGroupName(ctx context.Context, name, exceptID string) (string, error) {
	name = strings.TrimSpace(name)
	var groups []core.RSSGroup
	if a.Store != nil {
		stored, err := a.Store.ListRSSGroups(ctx, false)
		if err != nil {
			return "", err
		}
		groups = stored
	} else {
		groups = a.RSSGroups
	}
	taken := make(map[string]bool, len(groups))
	for _, g := range groups {
		if g.ID != exceptID {
			taken[strings.ToLower(strings.TrimSpace(g.Name))] = true
		}
	}
	candidate := name
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		candidate = fmt.Sprintf("%s %d", name, n)
	}
	return candidate, nil
}

// activeRSSGroupByName returns the active group whose name matches name
// case-insensitively, read from the store.
func (a *App) activeRSSGroupByName(ctx context.Context, name string) (*core.RSSGroup, error) {
	groups, err := a.Store.ListRSSGroups(ctx, false)
	if err != nil {
		return nil, err
	}
	for i := range groups {
		if strings.EqualFold(strings.TrimSpace(groups[i].Name), strings.TrimSpace(name)) {
			return &groups[i], nil
		}
	}
	return nil, nil
}

// CreateRSSGroup creates a new RSS group with the given name, appends it to the group order,
// and persists it to the local store.
func (a *App) CreateRSSGroup(name string) (core.RSSGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return core.RSSGroup{}, errors.New("group name cannot be empty")
	}
	ctx := context.Background()
	unique, err := a.uniqueRSSGroupName(ctx, name, "")
	if err != nil {
		return core.RSSGroup{}, err
	}
	name = unique

	groupID := "rss-group-" + core.NewGroupID()
	now := time.Now().UnixMilli()
	group := core.RSSGroup{
		ID:        groupID,
		Name:      name,
		SortOrder: len(a.RSSGroups),
		UpdatedAt: now,
	}

	if a.Store != nil {
		if err := a.Store.SaveRSSGroup(ctx, group); err != nil {
			return core.RSSGroup{}, err
		}
	}

	// Update stored group order
	var newOrder []string
	for _, g := range a.RSSGroups {
		newOrder = append(newOrder, g.ID)
	}
	newOrder = append(newOrder, groupID)
	_ = a.SetRSSGroupOrder(newOrder)

	_ = a.ReloadRSS()
	return group, nil
}

// RenameRSSGroup updates an RSS group's name in SQLite and in-memory state.
func (a *App) RenameRSSGroup(id, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("group name cannot be empty")
	}

	if a.Store != nil {
		ctx := context.Background()
		g, err := a.Store.GetRSSGroup(ctx, id)
		if err != nil {
			return err
		}
		if g == nil {
			return fmt.Errorf("group %q not found", id)
		}
		unique, err := a.uniqueRSSGroupName(ctx, newName, id)
		if err != nil {
			return err
		}
		g.Name = unique
		g.UpdatedAt = time.Now().UnixMilli()
		if err := a.Store.SaveRSSGroup(ctx, *g); err != nil {
			return err
		}
	}

	return a.ReloadRSS()
}

// DeleteRSSGroup removes an RSS group from the store and ungroups every feed it
// held - the ones its own FeedIDs name and the ones whose GroupIDs name the
// group - so no feed is left pointing at a group the sidebar no longer draws.
func (a *App) DeleteRSSGroup(id string) error {
	if a.Store != nil {
		ctx := context.Background()
		g, err := a.Store.GetRSSGroup(ctx, id)
		if err == nil && g != nil {
			// Ungroup any feeds in this group
			for _, feedID := range a.RSSGroupFeedIDs(id) {
				if feed, fErr := a.Store.GetRSSFeed(ctx, feedID); fErr == nil && feed != nil {
					newGroups := make([]string, 0, len(feed.GroupIDs))
					for _, gid := range feed.GroupIDs {
						if gid != id {
							newGroups = append(newGroups, gid)
						}
					}
					feed.GroupIDs = newGroups
					_ = a.Store.SaveRSSFeed(ctx, *feed)
				}
			}
		}

		if err := a.Store.DeleteRSSGroup(ctx, id, false); err != nil {
			return err
		}
	}

	// Remove from Settings.RSSGroupOrder
	_, _ = a.updateSettings(func(s *core.Settings) bool {
		var kept []string
		for _, gid := range s.RSSGroupOrder {
			if gid != id {
				kept = append(kept, gid)
			}
		}
		s.RSSGroupOrder = kept
		return true
	})

	return a.ReloadRSS()
}

// SetRSSGroupOrder persists the sidebar's RSS group order to settings and updates group sort orders in SQLite.
func (a *App) SetRSSGroupOrder(ids []string) error {
	_, err := a.updateSettings(func(s *core.Settings) bool {
		s.RSSGroupOrder = append([]string(nil), ids...)
		return true
	})
	if a.Store != nil {
		ctx := context.Background()
		_ = a.Store.UpdateRSSGroupSortOrder(ctx, ids)
	}
	a.RSSGroups = orderRSSGroups(a.RSSGroups, ids)
	return err
}

// SubscribeRSSFeed inserts an RSS feed into SQLite, associates it with groupID (if non-empty),
// and updates in-memory state.
func (a *App) SubscribeRSSFeed(feed core.RSSFeed, groupID string) error {
	feed.ID = strings.TrimSpace(feed.ID)
	if feed.ID == "" {
		feed.ID = core.FeedID(feed.FeedURL)
	}
	feed.Title = strings.TrimSpace(feed.Title)
	if feed.Title == "" {
		feed.Title = feed.FeedURL
	}
	now := time.Now().UnixMilli()
	feed.UpdatedAt = now
	groupID = strings.TrimSpace(groupID)
	if groupID != "" {
		feed.GroupIDs = []string{groupID}
	} else {
		feed.GroupIDs = nil
	}

	if a.Store != nil {
		ctx := context.Background()
		if feed.CustomTitle == "" {
			if existing, err := a.Store.GetRSSFeed(ctx, feed.ID); err == nil && existing != nil {
				feed.CustomTitle = existing.CustomTitle
			}
		}
		if err := a.Store.SubscribeRSSFeed(ctx, feed); err != nil {
			return err
		}
		groups, _ := a.Store.ListRSSGroups(ctx, false)
		for _, g := range groups {
			if g.ID != groupID && slices.Contains(g.FeedIDs, feed.ID) {
				var kept []string
				for _, fid := range g.FeedIDs {
					if fid != feed.ID {
						kept = append(kept, fid)
					}
				}
				g.FeedIDs = kept
				g.UpdatedAt = now
				_ = a.Store.SaveRSSGroup(ctx, g)
			}
		}
		if groupID != "" {
			if g, err := a.Store.GetRSSGroup(ctx, groupID); err == nil && g != nil {
				if !slices.Contains(g.FeedIDs, feed.ID) {
					g.FeedIDs = append(g.FeedIDs, feed.ID)
					g.UpdatedAt = now
					_ = a.Store.SaveRSSGroup(ctx, *g)
				}
			}
		}
	}

	if err := a.ReloadRSS(); err != nil {
		return err
	}
	a.publishSubscriptionChange()
	return nil
}

// RenameRSSFeed sets a feed's custom display title and persists it to SQLite.
func (a *App) RenameRSSFeed(id, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("feed name cannot be empty")
	}

	if a.Store != nil {
		ctx := context.Background()
		f, err := a.Store.GetRSSFeed(ctx, id)
		if err != nil {
			return err
		}
		if f == nil {
			return fmt.Errorf("feed %q not found", id)
		}
		f.CustomTitle = newName
		f.UpdatedAt = time.Now().UnixMilli()
		if err := a.Store.SaveRSSFeed(ctx, *f); err != nil {
			return err
		}
	}

	if err := a.ReloadRSS(); err != nil {
		return err
	}
	a.publishSubscriptionChange()
	return nil
}

// DeleteRSSFeed soft-deletes a feed from the local store and removes it from its group's FeedIDs.
func (a *App) DeleteRSSFeed(id string) error {
	if a.Store != nil {
		ctx := context.Background()
		f, err := a.Store.GetRSSFeed(ctx, id)
		if err == nil && f != nil {
			for _, gid := range f.GroupIDs {
				if g, gErr := a.Store.GetRSSGroup(ctx, gid); gErr == nil && g != nil {
					var kept []string
					for _, fid := range g.FeedIDs {
						if fid != id {
							kept = append(kept, fid)
						}
					}
					g.FeedIDs = kept
					g.UpdatedAt = time.Now().UnixMilli()
					_ = a.Store.SaveRSSGroup(ctx, *g)
				}
			}
		}

		if err := a.Store.DeleteRSSFeed(ctx, id, false); err != nil {
			return err
		}
	}

	// Remove from Settings.RSSUngroupedOrder
	_, _ = a.updateSettings(func(s *core.Settings) bool {
		var kept []string
		for _, fid := range s.RSSUngroupedOrder {
			if fid != id {
				kept = append(kept, fid)
			}
		}
		s.RSSUngroupedOrder = kept
		return true
	})

	if err := a.ReloadRSS(); err != nil {
		return err
	}
	// An unsubscribe is the one feed change a peer acts on by stopping work, so
	// the tombstone reaches the shared file right away rather than at whatever
	// save happens next.
	a.publishSubscriptionChange()
	return nil
}

// MoveRSSFeedToGroup moves feedID to targetGroupID (or to ungrouped if targetGroupID is empty).
// It updates both the feed's GroupIDs and the groups' FeedIDs, persisting all changes.
func (a *App) MoveRSSFeedToGroup(feedID string, targetGroupID string) error {
	feedID = strings.TrimSpace(feedID)
	targetGroupID = strings.TrimSpace(targetGroupID)
	if feedID == "" {
		return errors.New("empty feed ID")
	}

	if a.Store != nil {
		ctx := context.Background()
		feed, err := a.Store.GetRSSFeed(ctx, feedID)
		if err != nil {
			return err
		}
		if feed == nil {
			return fmt.Errorf("feed %q not found", feedID)
		}

		now := time.Now().UnixMilli()

		// Remove from old groups
		groups, _ := a.Store.ListRSSGroups(ctx, false)
		for _, g := range groups {
			if g.ID != targetGroupID && slices.Contains(g.FeedIDs, feedID) {
				var kept []string
				for _, fid := range g.FeedIDs {
					if fid != feedID {
						kept = append(kept, fid)
					}
				}
				g.FeedIDs = kept
				g.UpdatedAt = now
				_ = a.Store.SaveRSSGroup(ctx, g)
			}
		}

		// Add to target group
		if targetGroupID != "" {
			tg, err := a.Store.GetRSSGroup(ctx, targetGroupID)
			if err != nil {
				return err
			}
			if tg == nil {
				return fmt.Errorf("target group %q not found", targetGroupID)
			}
			if !slices.Contains(tg.FeedIDs, feedID) {
				tg.FeedIDs = append(tg.FeedIDs, feedID)
				tg.UpdatedAt = now
				_ = a.Store.SaveRSSGroup(ctx, *tg)
			}
			feed.GroupIDs = []string{targetGroupID}
		} else {
			feed.GroupIDs = nil
		}

		if err := a.Store.SaveRSSFeed(ctx, *feed); err != nil {
			return err
		}
	}

	return a.ReloadRSS()
}

// ReorderRSSFeedsInGroup updates the ordered FeedIDs of a group.
func (a *App) ReorderRSSFeedsInGroup(groupID string, feedIDs []string) error {
	if a.Store != nil {
		ctx := context.Background()
		g, err := a.Store.GetRSSGroup(ctx, groupID)
		if err != nil {
			return err
		}
		if g == nil {
			return fmt.Errorf("group %q not found", groupID)
		}
		g.FeedIDs = append([]string(nil), feedIDs...)
		g.UpdatedAt = time.Now().UnixMilli()
		if err := a.Store.SaveRSSGroup(ctx, *g); err != nil {
			return err
		}
	}
	return a.ReloadRSS()
}

// SetRSSUngroupedOrder stores the order of ungrouped feeds in settings.
func (a *App) SetRSSUngroupedOrder(feedIDs []string) error {
	_, err := a.updateSettings(func(s *core.Settings) bool {
		s.RSSUngroupedOrder = append([]string(nil), feedIDs...)
		return true
	})
	return err
}

// FetchRSSFeed fetches a single feed from the web, parses entries, saves them to SQLite,
// and updates the feed's failure/error status.
func (a *App) FetchRSSFeed(ctx context.Context, feedID string) (*core.FetchFeedResult, error) {
	if a.Store == nil {
		return nil, errors.New("store not initialized")
	}
	feed, err := a.Store.GetRSSFeed(ctx, feedID)
	if err != nil {
		return nil, err
	}
	if feed == nil {
		return nil, fmt.Errorf("feed %q not found", feedID)
	}

	fetcher := core.NewRSSFetcher(a.Store,
		core.WithCoverFetch(true),
		core.WithCoverHTTPClient(a.rssArticleClient()),
	)
	return fetcher.FetchFeed(ctx, *feed)
}

// FetchAllRSSFeeds fetches all subscribed feeds with bounded concurrency.
func (a *App) FetchAllRSSFeeds(ctx context.Context, force bool) ([]core.FetchFeedResult, error) {
	if a.Store == nil {
		return nil, errors.New("store not initialized")
	}
	fetcher := core.NewRSSFetcher(a.Store,
		core.WithCoverFetch(true),
		core.WithCoverHTTPClient(a.rssArticleClient()),
	)
	return fetcher.FetchAllFeeds(ctx, force)
}

// rssCoverBackfillStarted keeps the old-library cover backfill to one run per
// App, so later subscription publishes neither repeat it nor spawn extra
// workers.
var rssCoverBackfillStarted sync.Map

// StartRSSCoverBackfill queues the one-time old-library backfill off the main
// thread. Articles saved before covers were fetched have an empty hero_image
// and cover_checked at zero, which is exactly the queue BackfillRSSCovers
// drains in bounded batches; a second launch resumes any article the first
// could not reach or fetch.
func (a *App) StartRSSCoverBackfill() {
	if a == nil || a.Store == nil {
		return
	}
	if _, loaded := rssCoverBackfillStarted.LoadOrStore(a, struct{}{}); loaded {
		return
	}
	go func() {
		_ = a.BackfillRSSCovers(context.Background())
	}()
}

// BackfillRSSCovers checks every stored article that has no cover yet and has
// not been checked, feed by feed, in batches of at most 20 articles with 4
// concurrent page reads. A transient failure stays unchecked for a later
// launch or refresh.
func (a *App) BackfillRSSCovers(ctx context.Context) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	feeds, err := a.Store.ListRSSFeeds(ctx, false)
	if err != nil {
		return err
	}
	client := a.rssArticleClient()
	for _, feed := range feeds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := core.BackfillRSSCovers(ctx, a.Store, feed, core.RSSCoverOptions{Client: client}); err != nil {
			log.Printf("rss cover backfill for %s: %v", feed.ID, err)
		}
	}
	return nil
}

var sharedRSSHTTPClient = &http.Client{Timeout: core.DefaultRSSTimeout}

// rssArticleClient is the client the reader's full-text fetch reads article
// pages with.
func (a *App) rssArticleClient() *http.Client {
	if a.rssHTTPClient != nil {
		return a.rssHTTPClient
	}
	return sharedRSSHTTPClient
}

// rssRefetchNoFullText is the error kind a manual refetch records when the
// page gave no usable article text, so a later attempt can tell a degraded
// extraction from one that never ran.
const rssRefetchNoFullText = "not-full-text"

// RefetchRSSArticleContent re-extracts one article's full text from its
// original page and keeps it in the extraction record beside the article. The
// feed's own body, original copy and summary are never written: the reader's
// original/full-text toggle needs them exactly as the feed delivered them. It
// returns the article as the store now holds it, without touching read or
// starred state.
func (a *App) RefetchRSSArticleContent(ctx context.Context, articleID string) (core.RSSArticle, error) {
	if a.Store == nil {
		return core.RSSArticle{}, errors.New("store not initialized")
	}
	art, err := a.Store.GetRSSArticle(ctx, articleID)
	if err != nil {
		return core.RSSArticle{}, err
	}
	if art == nil {
		return core.RSSArticle{}, fmt.Errorf("article %q not found", articleID)
	}
	if strings.TrimSpace(art.Link) == "" {
		return *art, errors.New("article has no link to fetch")
	}

	extraction, _ := core.ExtractFullText(ctx, a.rssArticleClient(), art.Link, art.ContentHTML, art.Snippet)
	if strings.TrimSpace(extraction.ContentHTML) == "" {
		return *art, errors.New("the article page returned no content")
	}

	// A degraded attempt stores no body: the record keeps only its error kind,
	// and the article keeps the body it already showed.
	sanitized := ""
	errorKind := rssRefetchNoFullText
	if extraction.IsFullText {
		sanitized = core.SanitizeArticleHTML(extraction.ContentHTML, extraction.BaseURL)
		errorKind = ""
	}
	record := core.NewRSSArticleExtraction(articleID, extraction.Article, sanitized, time.Now().UnixMilli(), errorKind, 0)
	if err := a.Store.SaveRSSArticleExtraction(ctx, record); err != nil {
		return core.RSSArticle{}, err
	}
	// Read back what the store kept: a degraded attempt never downgrades an
	// article that already holds full text, so the caller's feedback follows
	// the stored state rather than this attempt's.
	if stored, err := a.Store.GetRSSArticle(ctx, articleID); err == nil && stored != nil {
		return *stored, nil
	}
	return *art, nil
}

// SetRSSFeedAutoFullText turns one feed's automatic full-text fetching on or
// off and saves it beside the feed's other preferences. A feed that has never
// had the choice stored fetches its articles' text, which is the default.
func (a *App) SetRSSFeedAutoFullText(feedID string, fetch bool) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	ctx := context.Background()
	feed, err := a.Store.GetRSSFeed(ctx, feedID)
	if err != nil {
		return err
	}
	if feed == nil {
		return fmt.Errorf("feed %q not found", feedID)
	}
	feed.FetchFullText = &fetch
	if err := a.Store.SaveRSSFeed(ctx, *feed); err != nil {
		return err
	}
	return a.ReloadRSS()
}

// RSSOPMLImportResult summarizes the outcome of importing one or more OPML files.
// GroupsImported counts the groups the import created or brought back from a
// tombstone, so a restore is reported rather than silently passing as no change.
type RSSOPMLImportResult struct {
	FeedsImported  int
	FeedsSkipped   int
	GroupsImported int
	NewFeedIDs     []string
}

// ImportRSSOPMLPaths batch imports RSS subscriptions and folders from one or more OPML files.
// Existing feeds with identical canonical URLs are automatically deduplicated.
// It is safe to run off the main thread: it writes only the SQLite store and
// settings, and the caller reloads on the main thread so the frames that read
// the app never see a half-applied library.
func (a *App) ImportRSSOPMLPaths(ctx context.Context, paths []string) (RSSOPMLImportResult, error) {
	if a.Store == nil {
		return RSSOPMLImportResult{}, errors.New("store not initialized")
	}

	var allGroups []core.RSSGroup
	var allFeeds []core.RSSFeed

	for _, p := range paths {
		parsed, err := core.ParseRSSOPMLFile(p)
		if err != nil {
			return RSSOPMLImportResult{}, fmt.Errorf("failed to parse OPML %s: %w", p, err)
		}
		allGroups = append(allGroups, parsed.Groups...)
		allFeeds = append(allFeeds, parsed.Feeds...)
	}

	if len(allFeeds) == 0 && len(allGroups) == 0 {
		return RSSOPMLImportResult{}, nil
	}

	now := time.Now().UnixMilli()
	var result RSSOPMLImportResult

	// 1. Fetch current groups and map them by normalized name
	existingGroups, err := a.Store.ListRSSGroups(ctx, true)
	if err != nil {
		return result, err
	}
	groupByName := make(map[string]*core.RSSGroup)
	activeGroupCount := 0
	for i := range existingGroups {
		if existingGroups[i].Deleted {
			continue
		}
		groupByName[strings.ToLower(strings.TrimSpace(existingGroups[i].Name))] = &existingGroups[i]
		activeGroupCount++
	}
	for i := range existingGroups {
		if !existingGroups[i].Deleted {
			continue
		}
		normName := strings.ToLower(strings.TrimSpace(existingGroups[i].Name))
		if _, exists := groupByName[normName]; !exists {
			groupByName[normName] = &existingGroups[i]
		}
	}

	// Map parsed group IDs to existing or newly created group IDs
	groupIDMap := make(map[string]string)
	var newGroupIDs []string

	for _, g := range allGroups {
		normName := strings.ToLower(strings.TrimSpace(g.Name))
		if normName == "" {
			continue
		}
		existing, exists := groupByName[normName]
		if !exists || existing.Deleted {
			raced, err := a.activeRSSGroupByName(ctx, g.Name)
			if err != nil {
				return result, err
			}
			if raced != nil {
				groupByName[normName] = raced
				groupIDMap[g.ID] = raced.ID
				continue
			}
		}
		if exists {
			// Reuse existing group and revive if soft-deleted. Deleting a group
			// removes it from every feed but leaves its own FeedIDs behind, so a
			// revived group starts from the memberships this import carries.
			if existing.Deleted {
				existing.Deleted = false
				existing.DeletedAt = 0
				existing.FeedIDs = nil
				existing.UpdatedAt = now
				if err := a.Store.SaveRSSGroup(ctx, *existing); err != nil {
					return result, err
				}
				result.GroupsImported++
			}
			groupIDMap[g.ID] = existing.ID
		} else {
			// Create new group
			newID := g.ID
			if newID == "" {
				newID = "rss-group-" + core.NewGroupID()
			}
			if oldG, _ := a.Store.GetRSSGroup(ctx, newID); oldG != nil {
				newID = "rss-group-" + core.NewGroupID()
			}
			newGroup := core.RSSGroup{
				ID:        newID,
				Name:      g.Name,
				SortOrder: activeGroupCount,
				UpdatedAt: now,
			}
			if err := a.Store.SaveRSSGroup(ctx, newGroup); err != nil {
				return result, err
			}
			activeGroupCount++
			groupByName[normName] = &newGroup
			groupIDMap[g.ID] = newID
			newGroupIDs = append(newGroupIDs, newID)
			result.GroupsImported++
		}
	}

	if len(newGroupIDs) > 0 {
		_, _ = a.updateSettings(func(s *core.Settings) bool {
			s.RSSGroupOrder = append(s.RSSGroupOrder, newGroupIDs...)
			return true
		})
	}

	// 2. Fetch existing feeds to check for duplicates
	existingFeeds, err := a.Store.ListRSSFeeds(ctx, true)
	if err != nil {
		return result, err
	}
	existingFeedMap := make(map[string]core.RSSFeed)
	for _, f := range existingFeeds {
		existingFeedMap[f.ID] = f
		existingFeedMap[core.CanonicalURL(f.FeedURL)] = f
	}

	importOrder := make([]string, 0, len(allFeeds))
	importFeeds := make(map[string]*core.RSSFeed)
	for _, f := range allFeeds {
		canonicalURL := core.CanonicalURL(f.FeedURL)
		if canonicalURL == "" {
			continue
		}
		entry, ok := importFeeds[canonicalURL]
		if !ok {
			merged := f
			merged.FeedURL = canonicalURL
			entry = &merged
			importFeeds[canonicalURL] = entry
			importOrder = append(importOrder, canonicalURL)
		}
		for _, gid := range f.GroupIDs {
			if gid != "" && !slices.Contains(entry.GroupIDs, gid) {
				entry.GroupIDs = append(entry.GroupIDs, gid)
			}
		}
	}

	for _, canonicalURL := range importOrder {
		f := *importFeeds[canonicalURL]
		fid := f.ID
		if fid == "" {
			fid = core.FeedID(canonicalURL)
		}

		var mappedGroupIDs []string
		for _, gid := range f.GroupIDs {
			targetGID := gid
			if mapped, ok := groupIDMap[gid]; ok {
				targetGID = mapped
			}
			if targetGID != "" && !slices.Contains(mappedGroupIDs, targetGID) {
				mappedGroupIDs = append(mappedGroupIDs, targetGID)
			}
		}

		existing, subscribed := existingFeedMap[fid]
		if !subscribed {
			existing, subscribed = existingFeedMap[canonicalURL]
		}
		if subscribed && !existing.Deleted {
			result.FeedsSkipped++
			if err := a.addRSSFeedToGroups(ctx, existing.ID, mappedGroupIDs, now); err != nil {
				return result, err
			}
			continue
		}

		feedToSave := core.RSSFeed{
			ID:                  fid,
			FeedURL:             canonicalURL,
			SiteURL:             f.SiteURL,
			Title:               f.Title,
			GroupIDs:            mappedGroupIDs,
			RefreshIntervalMins: core.DefaultRSSRefreshIntervalMins,
			UpdatedAt:           now,
		}

		if err := a.Store.SubscribeRSSFeed(ctx, feedToSave); err != nil {
			return result, err
		}
		if err := a.addRSSFeedToGroups(ctx, feedToSave.ID, mappedGroupIDs, now); err != nil {
			return result, err
		}

		result.NewFeedIDs = append(result.NewFeedIDs, fid)
		result.FeedsImported++
	}

	return result, nil
}

// addRSSFeedToGroups makes the feed a member of every group in groupIDs on both
// membership records, the feed's GroupIDs and each group's FeedIDs, so no
// active group lists a feed whose own GroupIDs omit it. It reads the row here
// instead of taking a copy the caller listed earlier, so a folder move or a
// rename the reader made while an import runs is not written back.
func (a *App) addRSSFeedToGroups(ctx context.Context, feedID string, groupIDs []string, now int64) error {
	if len(groupIDs) == 0 {
		return nil
	}
	feed, err := a.Store.GetRSSFeed(ctx, feedID)
	if err != nil {
		return err
	}
	if feed == nil {
		return nil
	}

	feedChanged := false
	for _, gid := range groupIDs {
		if !slices.Contains(feed.GroupIDs, gid) {
			feed.GroupIDs = append(feed.GroupIDs, gid)
			feedChanged = true
		}
	}
	if feedChanged {
		if err := a.Store.SaveRSSFeed(ctx, *feed); err != nil {
			return err
		}
	}

	for _, gid := range groupIDs {
		grp, err := a.Store.GetRSSGroup(ctx, gid)
		if err != nil {
			return err
		}
		if grp == nil || slices.Contains(grp.FeedIDs, feed.ID) {
			continue
		}
		grp.FeedIDs = append(grp.FeedIDs, feed.ID)
		grp.UpdatedAt = now
		if err := a.Store.SaveRSSGroup(ctx, *grp); err != nil {
			return err
		}
	}
	return nil
}

// ExportRSSOPMLToFile exports all active RSS subscriptions and groups to a local OPML file.
func (a *App) ExportRSSOPMLToFile(path string) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	ctx := context.Background()
	groups, err := a.Store.ListRSSGroups(ctx, false)
	if err != nil {
		return err
	}
	feeds, err := a.Store.ListRSSFeeds(ctx, false)
	if err != nil {
		return err
	}
	orderedGroups := orderRSSGroups(groups, a.settingsSnapshot().RSSGroupOrder)
	return core.ExportRSSOPMLFile(path, orderedGroups, feeds, "folio RSS Subscriptions")
}

// PublishRSSReadHistory publishes this device's pre-existing RSS read history:
// the articles its store holds as read that the merged sync state does not
// record as read on any device, published under this device's id with the read
// timestamp the store already holds. It is monotonic (never downgrades an
// existing record) and completes itself - once the shared file carries a read,
// nothing is left to publish - so it runs once without a separate completion
// marker, and a sync file that is replaced or repointed is filled again on the
// next launch. It returns an error when the publish could not be written, so a
// later launch retries.
func (a *App) PublishRSSReadHistory() error {
	reads, err := a.Store.ListRSSReadStamps(context.Background())
	if err != nil {
		return err
	}
	missing := make([]core.RSSReadStamp, 0, len(reads))
	for _, read := range reads {
		if !a.Sync.IsRSSRead(read.ID) {
			missing = append(missing, read)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if a.Sync.RSS == nil {
		rss := core.NewRSSSyncState(a.DeviceID)
		a.Sync.RSS = &rss
	}
	a.Sync.RSS.DeviceID = a.DeviceID
	a.Sync.RSS.Normalize()
	for _, read := range missing {
		ts := read.ReadAt
		if ts == 0 {
			ts = read.UpdatedAt
		}
		a.Sync.RSS.PublishRead(read.ID, ts)
	}
	return a.SaveSync()
}

// publishRSSSubscriptions copies this device's subscription list into the sync
// payload - every feed the store holds, live or tombstoned, with the stamp the
// store already keeps for it - so a peer client knows which feeds to fetch
// itself and which one was unsubscribed. It only adds a record or supersedes an
// older one: feeds a peer published stay in the list, and a record this
// device's stamp does not beat is left alone, so republishing can never undo
// another device's unsubscribe. It reports whether the list changed.
func (a *App) publishRSSSubscriptions() (bool, error) {
	if a.Store == nil {
		return false, nil
	}
	feeds, err := a.Store.ListRSSFeeds(context.Background(), true)
	if err != nil {
		return false, err
	}
	if a.Sync.RSS == nil {
		rss := core.NewRSSSyncState(a.DeviceID)
		a.Sync.RSS = &rss
	}
	a.Sync.RSS.DeviceID = a.DeviceID
	return a.Sync.RSS.PublishSubscriptions(feeds), nil
}

// PublishRSSSubscriptions publishes the subscription list into the shared sync
// file, so a launch of an install whose feeds predate the list fills it in
// without waiting for the next save. A file that already carries this device's
// list is left alone.
func (a *App) PublishRSSSubscriptions() error {
	// The launch that publishes the subscription list is also the moment the
	// old library's cover-less articles are queued once for their backfill.
	a.StartRSSCoverBackfill()
	changed, err := a.publishRSSSubscriptions()
	if err != nil || !changed {
		return err
	}
	return a.SaveSync()
}

// PublishRSSFavorites fills in stars a device held before the shared favorites
// map existed. It publishes each live local star at the time the store already
// keeps, without reviving a star another device has since unstarred, and it
// completes itself: once the file carries a live record nothing is left to
// publish.
func (a *App) PublishRSSFavorites() error {
	if a.Store == nil {
		return nil
	}
	favorites, err := a.Store.RSSFavorites(context.Background())
	if err != nil {
		return err
	}
	if a.Sync.RSS == nil {
		rss := core.NewRSSSyncState(a.DeviceID)
		a.Sync.RSS = &rss
	}
	a.Sync.RSS.DeviceID = a.DeviceID
	a.Sync.RSS.Normalize()
	changed := false
	for articleID, starredAt := range favorites {
		old, exists := a.Sync.RSS.Favorites[articleID]
		if exists && (!old.Deleted || old.UpdatedAt >= starredAt) {
			continue
		}
		a.Sync.RSS.SetFavorite(articleID, true, starredAt)
		changed = true
	}
	if !changed {
		return nil
	}
	return a.SaveSync()
}

// publishRSSFavorite records one article's star in rss.favorites and saves the
// shared file at once, so a peer reads the same star without waiting for the
// next save. With no sync file configured the local star has still landed, and
// a later save publishes it through the same operation.
func (a *App) publishRSSFavorite(articleID string, starred bool, now int64) {
	if a.settingsSnapshot().SyncPath == "" || articleID == "" {
		return
	}
	a.Sync.SetRSSFavorite(articleID, starred, now)
	if err := a.SaveSync(); err != nil {
		log.Printf("publish RSS favorite: %v", err)
	}
}

// publishSubscriptionChange makes a subscription change visible in the shared
// sync file at once, because a peer keeps fetching a feed the file still lists.
// It is best effort: the local change has landed, and the next save - or the
// next launch, which publishes a list that is out of date - takes it in anyway.
func (a *App) publishSubscriptionChange() {
	if a.settingsSnapshot().SyncPath == "" {
		return
	}
	if err := a.PublishRSSSubscriptions(); err != nil {
		log.Printf("publish RSS subscriptions: %v", err)
	}
}

// SendRSSArticleToReadLater saves one RSS article as a read-later item and
// publishes the item's metadata to the shared sync file, so the saved page
// reaches other devices with its URL, title, source and star. The reader's
// button is not part of this action yet: it lands with the read-later
// workspace's interface design, and calls this data-layer action.
func (a *App) SendRSSArticleToReadLater(articleID string) (*core.ReadLaterItem, error) {
	if a.Store == nil {
		return nil, errors.New("store not initialized")
	}
	item, err := a.Store.SendRSSArticleToReadLater(context.Background(), articleID, a.clockNow().UnixMilli())
	if err != nil {
		return nil, err
	}
	a.publishReadLaterItem(*item)
	return item, nil
}

// publishReadLaterItem records one saved page's metadata in the sync
// payload's read-later section and writes the shared file, so a star or a
// save made here reaches a peer without waiting for the next save. It is
// best effort when no sync file is configured: the local item has landed,
// and a later launch or save takes it into the file anyway.
func (a *App) publishReadLaterItem(item core.ReadLaterItem) {
	if a.settingsSnapshot().SyncPath == "" {
		return
	}
	if a.Sync.ReadLater == nil {
		rl := core.NewReadLaterSyncState()
		a.Sync.ReadLater = &rl
	}
	a.Sync.ReadLater.PublishItem(item)
	if err := a.SaveSync(); err != nil {
		log.Printf("publish read-later item: %v", err)
	}
}

// ReloadWeread refreshes in-memory WeRead books and notes from SQLite.
func (a *App) ReloadWeread() error {
	if a.Store == nil {
		return nil
	}
	ctx := context.Background()
	books, err := a.Store.ListWereadBooks(ctx)
	if err != nil {
		return err
	}
	a.WereadBooks = books
	switch a.WereadTab {
	case "today", "review", "shelf", "stats":
	default:
		a.WereadTab = "today"
	}
	if a.WereadDetailTab == "" {
		a.WereadDetailTab = "highlights"
	}
	if a.WereadStatsRange == "" {
		a.WereadStatsRange = "month"
	}
	if a.WereadSelectedBookID == "" && len(books) > 0 {
		a.WereadSelectedBookID = books[0].BookID
	}
	// keep selected valid
	found := false
	for _, b := range books {
		if b.BookID == a.WereadSelectedBookID {
			found = true
			break
		}
	}
	if !found && len(books) > 0 {
		a.WereadSelectedBookID = books[0].BookID
	}
	a.WereadLoggedIn = strings.TrimSpace(a.Store.GetWereadCookie(ctx)) != ""
	if days, err := a.Store.ListWereadReadingDays(ctx, ""); err == nil {
		a.WereadReadDays = days
	} else {
		a.WereadReadDays = nil
	}
	if allNotes, err := a.Store.ListWereadNotes(ctx, "", ""); err == nil {
		a.WereadAllNotes = allNotes
	} else {
		a.WereadAllNotes = nil
	}
	if a.WereadSelectedBookID != "" {
		if popular, err := a.Store.ListWereadPopularHighlights(ctx, a.WereadSelectedBookID); err == nil {
			a.WereadPopularHighlights = popular
		} else {
			a.WereadPopularHighlights = nil
		}
	} else {
		a.WereadPopularHighlights = nil
	}
	// last synced
	if raw := a.Store.Meta(ctx, "weread_last_synced_at"); raw != "" {
		var v int64
		fmt.Sscan(raw, &v)
		a.WereadLastSyncedAt = v
	}
	return nil
}

// WereadNotesFor returns stored notes for a book, optionally by kind.
func (a *App) WereadNotesFor(bookID string, kind core.WereadNoteKind) []core.WereadNote {
	if a.Store == nil {
		return nil
	}
	notes, err := a.Store.ListWereadNotes(context.Background(), bookID, kind)
	if err != nil {
		return nil
	}
	return notes
}

// SyncWereadManual reports that a real sync requires an approved Secrets key.
func (a *App) SyncWereadManual() string {
	return "weread/api-key"
}
