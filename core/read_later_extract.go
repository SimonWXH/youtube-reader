package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

// ReadLaterExtraction is one saved page's extracted body, kept locally beside
// the read-later item. It never replaces the item's URL or title: those stay
// exactly as saved, and an extraction that failed keeps its error kind so a
// later attempt can tell it from one that never ran. Like the RSS extraction
// record it is local SQLite data only, never part of the sync payload.
type ReadLaterExtraction struct {
	ItemID           string         `json:"itemId"`
	URL              string         `json:"url,omitempty"`
	Title            string         `json:"title,omitempty"`
	SanitizedHTML    string         `json:"sanitizedHtml,omitempty"`
	Blocks           []ArticleBlock `json:"blocks,omitempty"`
	BaseURL          string         `json:"baseUrl,omitempty"`
	Author           string         `json:"author,omitempty"`
	DatePublished    string         `json:"datePublished,omitempty"`
	Dek              string         `json:"dek,omitempty"`
	LeadImageURL     string         `json:"leadImageUrl,omitempty"`
	Excerpt          string         `json:"excerpt,omitempty"`
	WordCount        int            `json:"wordCount,omitempty"`
	Direction        string         `json:"direction,omitempty"`
	ExtractorName    string         `json:"extractorName,omitempty"`
	ExtractorVersion string         `json:"extractorVersion,omitempty"`
	FetchedAt        int64          `json:"fetchedAt,omitempty"`
	ContentHash      string         `json:"contentHash,omitempty"`
	ErrorKind        string         `json:"errorKind,omitempty"`
	RetryAfterAt     int64          `json:"retryAfterAt,omitempty"`
}

// Succeeded reports whether the extraction holds a body the reader can show.
func (e ReadLaterExtraction) Succeeded() bool {
	return e.ErrorKind == "" && strings.TrimSpace(e.SanitizedHTML) != ""
}

// NewReadLaterExtraction copies the page reader's result into the record the
// store keeps. The content hash fingerprints the sanitized body, which is also
// split into structured blocks for the native reading view.
func NewReadLaterExtraction(itemID string, page ExtractedArticle, sanitizedHTML string, fetchedAt int64, errorKind string, retryAfterAt int64) ReadLaterExtraction {
	record := ReadLaterExtraction{
		ItemID:           itemID,
		URL:              page.URL,
		Title:            page.Title,
		SanitizedHTML:    sanitizedHTML,
		BaseURL:          page.URL,
		Author:           page.Author,
		DatePublished:    page.DatePublished,
		Dek:              page.Dek,
		LeadImageURL:     page.LeadImageURL,
		Excerpt:          page.Excerpt,
		WordCount:        page.WordCount,
		Direction:        page.Direction,
		ExtractorName:    page.ExtractorName,
		ExtractorVersion: page.ExtractorVersion,
		FetchedAt:        fetchedAt,
		ErrorKind:        errorKind,
		RetryAfterAt:     retryAfterAt,
	}
	if strings.TrimSpace(sanitizedHTML) != "" {
		sum := sha256.Sum256([]byte(sanitizedHTML))
		record.ContentHash = hex.EncodeToString(sum[:])
		record.Blocks = ParseHTMLBlocksWithBase(sanitizedHTML, page.URL)
		if record.BaseURL == "" {
			record.BaseURL = page.URL
		}
	}
	return record
}

// ExtractReadLater fetches pageURL for one saved item and returns the
// extraction record. It never returns an error for a page that could not be
// read: the failure is recorded in ErrorKind so the item's URL and title stay
// available and the attempt can be retried. A successful extraction carries
// the sanitized body split into structured blocks.
func ExtractReadLater(ctx context.Context, client *http.Client, item ReadLaterItem) ReadLaterExtraction {
	now := time.Now().UnixMilli()
	result, _ := ExtractFullText(ctx, client, item.URL, "", "")

	sanitized := ""
	errorKind := ""
	if result.IsFullText {
		sanitized = SanitizeArticleHTML(result.ContentHTML, result.BaseURL)
	} else {
		if strings.TrimSpace(result.ContentHTML) == "" {
			errorKind = "fetch-failed"
		} else {
			errorKind = "not-full-text"
		}
	}

	page := result.Article
	if strings.TrimSpace(page.Title) == "" {
		page.Title = item.Title
	}
	if strings.TrimSpace(page.URL) == "" {
		page.URL = item.URL
	}

	record := NewReadLaterExtraction(item.ID, page, sanitized, now, errorKind, 0)
	record.URL = item.URL
	if item.Title != "" {
		record.Title = item.Title
	}
	if sanitized == "" {
		record.SanitizedHTML = ""
		record.Blocks = nil
		record.ContentHash = ""
	}
	if result.IsFullText && sanitized != "" {
		record.Blocks = ParseHTMLBlocksWithBase(sanitized, result.BaseURL)
	}
	return record
}
