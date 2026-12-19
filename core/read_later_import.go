package core

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// ReadLaterImportEntry is one saved page read from a Raindrop export file. It
// is the common shape both Raindrop formats produce: the CSV export carries a
// header row with the columns id,title,note,excerpt,url,folder,tags,created,
// cover,highlights,favorite, and the HTML export is the Netscape bookmark list
// Raindrop writes, with ADD_DATE in Unix seconds and TAGS as a comma list.
type ReadLaterImportEntry struct {
	Title     string
	URL       string
	CoverURL  string
	Excerpt   string
	Note      string
	Folder    string
	Tags      []string
	CreatedAt int64 // milliseconds; zero when the export names no usable date
	Starred   bool
}

// ReadLaterImport is what one dropped export file yields. Rows without an
// http(s) URL are counted in Skipped instead of failing the whole file, the
// way Raindrop's own exports contain folder separators and other non-links.
type ReadLaterImport struct {
	Format  string // "csv" or "html"
	Entries []ReadLaterImportEntry
	Skipped int
}

// ParseReadLaterExport reads a Raindrop CSV or HTML export. The format comes
// from the file name when it names one, and from the content otherwise, so a
// dropped export keeps working when it was saved under another extension.
func ParseReadLaterExport(filename string, data []byte) (ReadLaterImport, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(data)) == 0 {
		return ReadLaterImport{}, errors.New("the file is empty")
	}
	format := readLaterExportFormat(filename, data)
	switch format {
	case "html":
		return parseRaindropHTML(data)
	case "csv":
		return parseRaindropCSV(data)
	}
	return ReadLaterImport{}, errors.New("not a Raindrop CSV or bookmarks HTML export")
}

func readLaterExportFormat(filename string, data []byte) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".html", ".htm":
		return "html"
	case ".csv", ".tsv":
		return "csv"
	}
	head := strings.ToLower(strings.TrimSpace(string(data[:min(len(data), 512)])))
	switch {
	case strings.HasPrefix(head, "<!doctype netscape") || strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html") || strings.Contains(head, "<a href="):
		return "html"
	}
	// An unnamed CSV export is recognised by its header row naming the URL
	// column beside another known Raindrop column; an unrelated text file
	// with no such header stays unsupported.
	if line, _, _ := strings.Cut(head, "\n"); strings.Contains(line, ",") {
		cols := map[string]bool{}
		for _, name := range strings.Split(line, ",") {
			cols[strings.Trim(strings.TrimSpace(name), `"`)] = true
		}
		if cols["url"] && (cols["title"] || cols["id"] || cols["created"]) {
			return "csv"
		}
	}
	return ""
}

// parseRaindropCSV reads Raindrop's CSV export by column name, so a column
// order change or an extra column from a newer export does not shift the
// fields. A quoted field may hold commas and line breaks, which encoding/csv
// already handles; LazyQuotes tolerates the stray quote Raindrop exports
// sometimes write in notes and excerpts.
func parseRaindropCSV(data []byte) (ReadLaterImport, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true

	header, err := r.Read()
	if err != nil {
		return ReadLaterImport{}, fmt.Errorf("read the CSV header: %w", err)
	}
	col := map[string]int{}
	for i, name := range header {
		key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\uFEFF")))
		if key != "" {
			if _, exists := col[key]; !exists {
				col[key] = i
			}
		}
	}
	urlIdx, hasURL := col["url"]
	if !hasURL {
		return ReadLaterImport{}, errors.New("the CSV has no url column")
	}
	titleIdx := col["title"]
	coverIdx, hasCover := col["cover"]
	excerptIdx := col["excerpt"]
	noteIdx := col["note"]
	folderIdx := col["folder"]
	tagsIdx := col["tags"]
	createdIdx := col["created"]
	favIdx := col["favorite"]

	result := ReadLaterImport{Format: "csv"}
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ReadLaterImport{}, fmt.Errorf("read the CSV export: %w", err)
		}
		field := func(idx int) string {
			if idx < 0 || idx >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[idx])
		}
		rawURL := field(urlIdx)
		if !isHTTPURL(rawURL) {
			result.Skipped++
			continue
		}
		cover := ""
		if hasCover {
			if rawCover := field(coverIdx); isHTTPURL(rawCover) {
				cover = rawCover
			}
		}
		entry := ReadLaterImportEntry{
			Title:     field(titleIdx),
			URL:       rawURL,
			CoverURL:  cover,
			Excerpt:   field(excerptIdx),
			Note:      field(noteIdx),
			Folder:    field(folderIdx),
			CreatedAt: parseRaindropTime(field(createdIdx)),
			Starred:   parseRaindropBool(field(favIdx)),
		}
		for _, tag := range strings.Split(field(tagsIdx), ",") {
			if tag = strings.TrimSpace(tag); tag != "" {
				entry.Tags = append(entry.Tags, tag)
			}
		}
		result.Entries = append(result.Entries, entry)
	}
	return result, nil
}

func parseRaindropBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes":
		return true
	}
	return false
}

// parseRaindropTime reads a Raindrop export date: ISO 8601 with milliseconds
// and Z in the CSV export, and other common layouts if a hand-edited file
// carries them. It returns milliseconds, or zero when the value is unusable.
func parseRaindropTime(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UnixMilli()
		}
	}
	if secs, err := strconv.ParseInt(raw, 10, 64); err == nil && secs > 0 {
		return secs * 1000
	}
	return 0
}

// parseRaindropHTML reads the Netscape bookmark file Raindrop exports. Each
// <A HREF> is one saved page; ADD_DATE is Unix seconds, TAGS a comma list, and
// a following <DD> holds the description Raindrop writes as the note. Folder
// headings are not links and are counted as skipped only when a row looks
// like a bookmark without a usable address.
func parseRaindropHTML(data []byte) (ReadLaterImport, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(data))
	if err != nil {
		return ReadLaterImport{}, fmt.Errorf("read the bookmarks HTML: %w", err)
	}
	result := ReadLaterImport{Format: "html"}
	anchors := doc.Find("a")
	if anchors.Length() == 0 {
		return ReadLaterImport{}, errors.New("the bookmarks HTML has no links")
	}
	anchors.Each(func(_ int, sel *goquery.Selection) {
		href, _ := sel.Attr("href")
		href = strings.TrimSpace(href)
		if !isHTTPURL(href) {
			if href != "" {
				result.Skipped++
			}
			return
		}
		entry := ReadLaterImportEntry{
			Title: strings.TrimSpace(sel.Text()),
			URL:   href,
		}
		if raw, ok := sel.Attr("add_date"); ok {
			if secs, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && secs > 0 {
				entry.CreatedAt = secs * 1000
			}
		}
		if raw, ok := sel.Attr("tags"); ok {
			for _, tag := range strings.Split(raw, ",") {
				if tag = strings.TrimSpace(tag); tag != "" {
					entry.Tags = append(entry.Tags, tag)
				}
			}
		}
		if raw, ok := sel.Attr("data-favorite"); ok {
			entry.Starred = parseRaindropBool(raw)
		}
		entry.Note = htmlAnchorDescription(sel)
		result.Entries = append(result.Entries, entry)
	})
	return result, nil
}

// htmlAnchorDescription returns the <DD> description that follows a Netscape
// bookmark entry. Go's HTML parser closes the <DT> around the anchor before a
// <DD>, but a document that leaves the anchor loose puts the <DD> beside it,
// so both shapes are checked.
func htmlAnchorDescription(sel *goquery.Selection) string {
	parent := sel.Parent()
	if parent.Is("dt") {
		if next := parent.Next(); next.Is("dd") {
			return strings.TrimSpace(next.Text())
		}
		return ""
	}
	if next := sel.Next(); next.Is("dd") {
		return strings.TrimSpace(next.Text())
	}
	return ""
}

// ReadLaterItemsFromImport turns parsed rows into savable items, all carrying
// the Raindrop source. The first row for a canonical URL wins within one file,
// and a row with both no title and no URL cannot become an item. The list
// keeps the export's order, so an import repeated after another file does not
// reorder what the list already sorted.
func ReadLaterItemsFromImport(entries []ReadLaterImportEntry, now int64) []ReadLaterItem {
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	seen := map[string]bool{}
	items := make([]ReadLaterItem, 0, len(entries))
	for _, entry := range entries {
		rawURL := strings.TrimSpace(entry.URL)
		canonical := CanonicalURL(rawURL)
		if canonical == "" || seen[canonical] {
			continue
		}
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = strings.TrimSpace(entry.Excerpt)
		}
		if title == "" {
			if u, err := url.Parse(canonical); err == nil {
				title = u.Host
			}
		}
		created := entry.CreatedAt
		if created <= 0 {
			created = now
		}
		item, ok := NewReadLaterItem(canonical, title, ReadLaterSourceRaindrop, "", created)
		if !ok {
			continue
		}
		if cover := strings.TrimSpace(entry.CoverURL); isHTTPURL(cover) {
			item.ThumbnailURL = cover
		}
		if entry.Starred {
			item.Starred = true
			item.StarredAt = created
		}
		seen[canonical] = true
		items = append(items, item)
	}
	return items
}
