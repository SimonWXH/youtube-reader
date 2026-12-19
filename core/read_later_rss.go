package core

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ReadLaterItemFromRSSArticle builds the saved-page item for one RSS article.
// The article's own id is kept as the source reference, so the saved page
// still names where it came from after the article leaves its feed; the
// article's link is copied into the item, so the item keeps the URL on its
// own. An article with no usable link cannot be sent and reports ok false.
func ReadLaterItemFromRSSArticle(article RSSArticle, now int64) (ReadLaterItem, bool) {
	ref := strings.TrimSpace(article.ID)
	if ref == "" {
		// Older rows always carry an id; a hand-built article may not. Fall
		// back to the feed-scoped dedup key so the reference still names the
		// article's own identity rather than the URL it shares with copies.
		ref = strings.TrimSpace(article.GUID)
	}
	if ref == "" && strings.TrimSpace(article.FeedID) != "" {
		ref = ArticleID(article.FeedID, ArticleDeduplicationKey(article.GUID, article.Link, article.Title))
	}
	item, ok := NewReadLaterItem(article.Link, article.Title, ReadLaterSourceRSS, ref, now)
	if !ok {
		return ReadLaterItem{}, false
	}
	if thumb := strings.TrimSpace(article.HeroImage); thumb != "" && isHTTPURL(thumb) {
		item.ThumbnailURL = thumb
	}
	return item, true
}

// SendRSSArticleToReadLater saves one stored RSS article as a read-later
// item and returns the item as stored. Sending the same page twice stays one
// item: the id comes from the canonical URL, so a second send from the same
// or another article with an equivalent link updates the one row, keeps its
// first-save time and never clears a star or a deletion tombstone. The item
// is copied field by field, so deleting the article afterwards — or the
// whole feed — leaves the item and its URL in place.
func (s *Store) SendRSSArticleToReadLater(ctx context.Context, articleID string, now int64) (*ReadLaterItem, error) {
	articleID = strings.TrimSpace(articleID)
	if articleID == "" {
		return nil, fmt.Errorf("an article id is needed to send it to read later")
	}
	article, err := s.GetRSSArticle(ctx, articleID)
	if err != nil {
		return nil, err
	}
	if article == nil {
		return nil, fmt.Errorf("article %q not found", articleID)
	}
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	item, ok := ReadLaterItemFromRSSArticle(*article, now)
	if !ok {
		return nil, fmt.Errorf("article %q has no link to save", articleID)
	}
	// A resend of a page already saved is not a fresh save: it keeps the
	// star and tombstone the reader already set, which the upsert would
	// otherwise overwrite with the new item's empty state.
	if existing, err := s.GetReadLaterItem(ctx, item.ID); err == nil && existing != nil {
		item.Starred = existing.Starred
		item.StarredAt = existing.StarredAt
		item.Deleted = existing.Deleted
		item.DeletedAt = existing.DeletedAt
		if existing.CreatedAt > 0 {
			item.CreatedAt = existing.CreatedAt
		}
	}
	if err := s.SaveReadLaterItem(ctx, item); err != nil {
		return nil, err
	}
	stored, err := s.GetReadLaterItem(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return &item, nil
	}
	return stored, nil
}
