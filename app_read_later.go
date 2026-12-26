package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/simon/youtube-reader/core"
)

// ReadLaterImportSummary reports what one dropped Raindrop export did.
type ReadLaterImportSummary struct {
	File     string // base file name
	Format   string // "csv" or "html"
	Imported int    // new saved pages this drop added
	Existing int    // entries the library already knew, including deleted tombstones
	Skipped  int    // export rows without a usable web address
}

// readLaterImportMaxBytes bounds one dropped export so an accidental huge
// file cannot hold the window while it is read. Raindrop exports are far
// smaller even with thousands of links.
const readLaterImportMaxBytes = 32 * 1024 * 1024

// ReloadReadLater loads the saved pages' metadata from the local store. The
// list is metadata only: page bodies stay in the extraction table and load
// when an item opens, so the list stays fast offline.
func (a *App) ReloadReadLater() error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	items, err := a.Store.ListReadLaterItems(context.Background())
	if err != nil {
		return err
	}
	if thumbs := a.Store.ListReadLaterExtractionThumbnails(context.Background()); len(thumbs) > 0 {
		for i := range items {
			if strings.TrimSpace(items[i].ThumbnailURL) == "" {
				if u := thumbs[items[i].ID]; u != "" {
					items[i].ThumbnailURL = u
				}
			}
		}
	}
	a.ReadLaterItems = items
	highlights, err := a.Store.ListReadLaterHighlights(context.Background(), "")
	if err != nil {
		return err
	}
	grouped := make(map[string][]core.ReadLaterHighlight)
	for _, h := range highlights {
		grouped[h.ItemID] = append(grouped[h.ItemID], h)
	}
	a.ReadLaterHighlights = grouped
	if a.SelectedReadLaterID != "" && a.ReadLaterItemByID(a.SelectedReadLaterID) == nil {
		a.SelectedReadLaterID = ""
	}
	return nil
}

// ReadLaterHighlightsFor returns the live highlights of one saved page in the
// order they were made.
func (a *App) ReadLaterHighlightsFor(itemID string) []core.ReadLaterHighlight {
	if a.ReadLaterHighlights == nil {
		return nil
	}
	return append([]core.ReadLaterHighlight(nil), a.ReadLaterHighlights[itemID]...)
}

// SaveReadLaterHighlight stores one selection on a saved page, publishes it to
// the shared sync file and returns the stored record. The item must still be
// live: a deleted page cannot gain highlights.
func (a *App) SaveReadLaterHighlight(itemID string, ranges []core.ReadLaterHighlightRange, quote, color string) (*core.ReadLaterHighlight, error) {
	if a.Store == nil {
		return nil, errors.New("store not initialized")
	}
	item := a.ReadLaterItemByID(itemID)
	if item == nil {
		return nil, fmt.Errorf("read-later item %q not found", itemID)
	}
	now := a.clockNow().UnixMilli()
	h, ok := core.NewReadLaterHighlight(itemID, ranges, quote, color, now)
	if !ok {
		return nil, errors.New("select some text to highlight")
	}
	if err := a.Store.SaveReadLaterHighlight(context.Background(), h); err != nil {
		return nil, err
	}
	if err := a.ReloadReadLater(); err != nil {
		return nil, err
	}
	a.publishReadLaterHighlight(h)
	return &h, nil
}

// DeleteReadLaterHighlight removes one highlight and publishes its tombstone.
func (a *App) DeleteReadLaterHighlight(id string) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	deleted, err := a.Store.DeleteReadLaterHighlight(context.Background(), id, a.clockNow().UnixMilli())
	if err != nil {
		return err
	}
	if deleted == nil {
		return fmt.Errorf("highlight %q not found", id)
	}
	if err := a.ReloadReadLater(); err != nil {
		return err
	}
	a.publishReadLaterHighlight(*deleted)
	return nil
}

// publishReadLaterHighlight writes one highlight (or its tombstone) into the
// shared sync file beside the page metadata.
func (a *App) publishReadLaterHighlight(h core.ReadLaterHighlight) {
	if a.settingsSnapshot().SyncPath == "" {
		return
	}
	if a.Sync.ReadLater == nil {
		rl := core.NewReadLaterSyncState()
		a.Sync.ReadLater = &rl
	}
	a.Sync.ReadLater.PublishHighlight(h)
	if err := a.SaveSync(); err != nil {
		log.Printf("publish read-later highlight: %v", err)
	}
}

// ReadLaterItemByID returns one live saved page, or nil.
func (a *App) ReadLaterItemByID(id string) *core.ReadLaterItem {
	for i := range a.ReadLaterItems {
		if a.ReadLaterItems[i].ID == id {
			item := a.ReadLaterItems[i]
			return &item
		}
	}
	return nil
}

// SelectedReadLaterItem returns the open saved page, or nil.
func (a *App) SelectedReadLaterItem() *core.ReadLaterItem {
	if a.SelectedReadLaterID == "" {
		return nil
	}
	return a.ReadLaterItemByID(a.SelectedReadLaterID)
}

// SelectReadLaterItem opens one saved page in the reader.
func (a *App) SelectReadLaterItem(id string) {
	a.SelectedReadLaterID = id
}

// ReadLaterExtraction returns the stored body extraction for a saved page, or
// nil when none has been attempted.
func (a *App) ReadLaterExtraction(itemID string) (*core.ReadLaterExtraction, error) {
	if a.Store == nil {
		return nil, nil
	}
	return a.Store.GetReadLaterExtraction(context.Background(), itemID)
}

// FetchReadLaterContent fetches and stores one saved page's body, reusing a
// successful extraction of the same URL when one exists.
func (a *App) FetchReadLaterContent(ctx context.Context, itemID string) (core.ReadLaterExtraction, error) {
	if a.Store == nil {
		return core.ReadLaterExtraction{}, errors.New("store not initialized")
	}
	return a.Store.ExtractAndSaveReadLater(ctx, a.rssArticleClient(), itemID)
}

// ImportReadLaterFile reads one Raindrop export file (CSV or bookmarks HTML)
// and adds its pages to the read-later library. Pages already saved, including
// ones deleted locally, are left untouched. New pages' metadata is published to
// the shared sync file when one is configured.
func (a *App) ImportReadLaterFile(path string) (ReadLaterImportSummary, error) {
	summary := ReadLaterImportSummary{File: baseName(path)}
	if a.Store == nil {
		return summary, errors.New("store not initialized")
	}
	info, err := os.Stat(path)
	if err != nil {
		return summary, err
	}
	if info.Size() > readLaterImportMaxBytes {
		return summary, fmt.Errorf("the file is larger than %d MB", readLaterImportMaxBytes/(1024*1024))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return summary, err
	}
	parsed, err := core.ParseReadLaterExport(path, data)
	if err != nil {
		return summary, err
	}
	summary.Format = parsed.Format
	summary.Skipped = parsed.Skipped
	items := core.ReadLaterItemsFromImport(parsed.Entries, a.clockNow().UnixMilli())
	if len(items) == 0 {
		return summary, errors.New("the file has no web addresses to import")
	}
	created, existing, err := a.Store.ImportReadLaterItems(context.Background(), items)
	if err != nil {
		return summary, err
	}
	summary.Imported = created
	summary.Existing = existing
	if err := a.ReloadReadLater(); err != nil {
		return summary, err
	}
	if created > 0 {
		a.publishNewReadLaterItems(items)
	}
	return summary, nil
}

func baseName(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// publishNewReadLaterItems puts the newly imported pages' metadata in the
// shared sync file in one write, leaving pages the library already held to the
// file's own last write.
func (a *App) publishNewReadLaterItems(items []core.ReadLaterItem) {
	if a.settingsSnapshot().SyncPath == "" {
		return
	}
	if a.Sync.ReadLater == nil {
		rl := core.NewReadLaterSyncState()
		a.Sync.ReadLater = &rl
	}
	changed := false
	for _, item := range items {
		// An item the store kept as a tombstone stays deleted in the sync file
		// too; publishing the imported copy would not revive it, and skipping
		// keeps the file's stamps as they were.
		if stored, err := a.Store.GetReadLaterItem(context.Background(), item.ID); err == nil && stored != nil && stored.Deleted {
			continue
		}
		if a.Sync.ReadLater.PublishItem(item) {
			changed = true
		}
	}
	if !changed {
		return
	}
	// The local import has landed even when this write fails; the next launch
	// or successful save publishes the metadata again.
	_ = a.SaveSync()
}

// SetReadLaterStarred stars or unstars one saved page and publishes it.
func (a *App) SetReadLaterStarred(id string, starred bool) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	item := a.ReadLaterItemByID(id)
	if item == nil {
		return fmt.Errorf("read-later item %q not found", id)
	}
	next := item.ApplyStar(starred, a.clockNow().UnixMilli())
	if err := a.Store.SaveReadLaterItem(context.Background(), next); err != nil {
		return err
	}
	if err := a.ReloadReadLater(); err != nil {
		return err
	}
	a.publishReadLaterItem(next)
	return nil
}

// ReadLaterUndoWindow is how long a soft-deleted saved page stays recoverable
// via UndoDeleteReadLaterItem before its undo handle expires.
const ReadLaterUndoWindow = 5 * time.Second

type pendingReadLaterDelete struct {
	ItemID       string
	Title        string
	DeletedAt    time.Time
	ExpiresAt    time.Time
	HighlightIDs []string
}

// PendingReadLaterUndoTitle returns the title of the item available for undo,
// or empty when no item is inside the recovery window.
func (a *App) PendingReadLaterUndoTitle() string {
	u := a.pendingReadLaterUndo
	if u == nil || a.clockNow().After(u.ExpiresAt) {
		a.pendingReadLaterUndo = nil
		return ""
	}
	return u.Title
}

// DeleteReadLaterItem marks one saved page deleted and clears the summaries
// cached for it. The body extraction stays in the local store beside the
// tombstone, the way the item row does, so a sync cannot resurrect a page
// without its body. A short undo recovery window keeps the deleted item and
// its highlight IDs ready for UndoDeleteReadLaterItem without weakening the
// tombstone sync model.
func (a *App) DeleteReadLaterItem(id string) error {
	if a.Store == nil {
		return errors.New("store not initialized")
	}
	ctx := context.Background()
	nowTime := a.clockNow()
	now := nowTime.UnixMilli()
	var title string
	if existing := a.ReadLaterItemByID(id); existing != nil {
		title = existing.Title
	}
	if err := a.Store.DeleteReadLaterItem(ctx, id, now); err != nil {
		return err
	}
	_ = a.Store.DeleteAISummary(ctx, aiSourceReadLater, id)
	tombstones, err := a.Store.DeleteReadLaterHighlightsForItem(ctx, id, now)
	if err != nil {
		return err
	}
	highlightIDs := make([]string, 0, len(tombstones))
	for _, h := range tombstones {
		highlightIDs = append(highlightIDs, h.ID)
		a.publishReadLaterHighlight(h)
	}
	if err := a.ReloadReadLater(); err != nil {
		return err
	}
	if item, _ := a.Store.GetReadLaterItem(ctx, id); item != nil {
		a.publishReadLaterItem(*item)
	}
	a.pendingReadLaterUndo = &pendingReadLaterDelete{
		ItemID:       id,
		Title:        title,
		DeletedAt:    nowTime,
		ExpiresAt:    nowTime.Add(ReadLaterUndoWindow),
		HighlightIDs: highlightIDs,
	}
	return nil
}

// UndoDeleteReadLaterItem restores the most recently deleted saved page and
// its highlights when called inside ReadLaterUndoWindow. After the window
// expires, it clears the pending undo handle and returns (false, nil).
func (a *App) UndoDeleteReadLaterItem() (bool, error) {
	if a.Store == nil {
		return false, errors.New("store not initialized")
	}
	u := a.pendingReadLaterUndo
	if u == nil {
		return false, nil
	}
	nowTime := a.clockNow()
	if nowTime.After(u.ExpiresAt) {
		a.pendingReadLaterUndo = nil
		return false, nil
	}
	ctx := context.Background()
	now := nowTime.UnixMilli()
	if err := a.Store.RestoreReadLaterItem(ctx, u.ItemID, now); err != nil {
		return false, err
	}
	revived, err := a.Store.RestoreReadLaterHighlights(ctx, u.HighlightIDs, now)
	if err != nil {
		return false, err
	}
	if err := a.ReloadReadLater(); err != nil {
		return false, err
	}
	if item, _ := a.Store.GetReadLaterItem(ctx, u.ItemID); item != nil {
		a.publishReadLaterItem(*item)
	}
	for _, h := range revived {
		a.publishReadLaterHighlight(h)
	}
	a.pendingReadLaterUndo = nil
	return true, nil
}

// ReadLaterReadingMinutes estimates how long a saved page takes to read from
// its word count, at 200 words per minute, rounded up and never reporting an
// article with text as zero minutes.
func ReadLaterReadingMinutes(wordCount int) int {
	if wordCount <= 0 {
		return 0
	}
	return max(1, (wordCount+199)/200)
}

// readLaterHost returns the site name shown above a saved page's title: the
// host with its leading www. dropped, or an empty string when the saved URL
// cannot be parsed.
func readLaterHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// readLaterDisplayDate formats an extraction date for the reader's metadata
// line: the day it was published, with the year when it is not this year.
func readLaterDisplayDate(raw string, now time.Time) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return formatArticleDay(t.Local(), now.Local())
		}
	}
	return raw
}

// AddReadLaterLink saves one manually pasted link in Read Later under the
// manual source and selects it. The page body is fetched when the reader
// opens the item, which also fills in the real title.
func (a *App) AddReadLaterLink(rawURL string) (*core.ReadLaterItem, error) {
	return a.addReadLaterLink(rawURL, "")
}

// AddReadLaterLinkFromExtension saves a page sent by the browser extension.
// A title the extension supplies gives the page its name before the reader
// opens it; an empty one falls back to the host as a pasted link does.
func (a *App) AddReadLaterLinkFromExtension(rawURL, title string) (*core.ReadLaterItem, error) {
	return a.addReadLaterLink(rawURL, title)
}

func (a *App) addReadLaterLink(rawURL, title string) (*core.ReadLaterItem, error) {
	if a.Store == nil {
		return nil, errors.New("store not initialized")
	}
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return nil, errors.New("enter a web address")
	}
	now := a.clockNow().UnixMilli()
	savedTitle := strings.TrimSpace(title)
	if savedTitle == "" {
		savedTitle = readLaterHost(raw)
	}
	item, ok := core.NewReadLaterItem(raw, savedTitle, core.ReadLaterSourceManual, "", now)
	if !ok {
		return nil, errors.New("enter a valid http or https web address")
	}
	if parsed, err := url.Parse(item.URL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("enter a valid http or https web address")
	}
	ctx := context.Background()
	if err := a.Store.SaveReadLaterItem(ctx, item); err != nil {
		return nil, err
	}
	if err := a.ReloadReadLater(); err != nil {
		return nil, err
	}
	a.publishReadLaterItem(item)
	a.SelectReadLaterItem(item.ID)
	return &item, nil
}
