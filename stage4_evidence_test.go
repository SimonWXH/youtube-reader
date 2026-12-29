package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
)

// stage4EvidenceApp builds one deterministic app state for a named screen,
// appearance and locale. All screens use the same local fixtures and an inline
// AI client, so no network or saved credentials are involved.
func stage4EvidenceApp(t *testing.T, screen string, dark bool, locale string) (*App, *Window, *ui.Tester) {
	t.Helper()
	a, w, _ := aiRootTestApp(t)
	a.Settings.AI.AutoTranslateTitles = boolPtr(false)
	a.Settings.AI.AutoTranslateBody = boolPtr(false)
	a.Settings.APIKey = "test-api-key"
	a.Settings.LastRefresh = core.FormatRFC3339(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if dark {
		a.Settings.ReadingTheme = "night"
	} else {
		a.Settings.ReadingTheme = "soft"
	}
	// Videos: three channels and five videos with local metadata.
	channels := []core.Channel{
		{ID: "channel-1", Title: "The Long Read", UploadedAt: "2026-11-30T09:00:00Z", UpdatedAt: 1000},
		{ID: "channel-2", Title: "Design Details", UploadedAt: "2026-11-28T09:00:00Z", UpdatedAt: 900},
		{ID: "channel-3", Title: "Systems Weekly", UploadedAt: "2026-11-26T09:00:00Z", UpdatedAt: 800},
	}
	videos := []core.Video{
		{ID: "video-1", ChannelID: "channel-1", ChannelTitle: "The Long Read", Title: "Building a calmer reading workspace", PublishedAt: "2026-11-30T09:00:00Z", Duration: "12:22", Width: 1280, Height: 720},
		{ID: "video-2", ChannelID: "channel-1", ChannelTitle: "The Long Read", Title: "The case for local-first apps", PublishedAt: "2026-11-29T09:00:00Z", Duration: "19:48", Width: 1280, Height: 720},
		{ID: "video-3", ChannelID: "channel-2", ChannelTitle: "Design Details", Title: "Polish is a thousand small decisions", PublishedAt: "2026-11-28T09:00:00Z", Duration: "15:36", Width: 1280, Height: 720},
		{ID: "video-4", ChannelID: "channel-2", ChannelTitle: "Design Details", Title: "Typography for dense interfaces", PublishedAt: "2026-11-27T09:00:00Z", Duration: "8:25", Width: 1280, Height: 720},
		{ID: "video-5", ChannelID: "channel-3", ChannelTitle: "Systems Weekly", Title: "How feeds should remember you", PublishedAt: "2026-11-26T09:00:00Z", Duration: "13:32", Width: 1280, Height: 720},
	}
	a.Sync.Channels = map[string]core.Channel{}
	for _, ch := range channels {
		a.Sync.Channels[ch.ID] = ch
	}
	a.Channels = channels
	a.Videos = videos
	a.Selected = "all"

	ctx := context.Background()
	if err := a.Store.CommitRefresh(ctx, core.RefreshCommit{Channels: channels, Videos: videos, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
	feed := core.RSSFeed{ID: "feed-evidence", FeedURL: "https://feeds.example.com/evidence.xml", Title: "The Long Read", SiteURL: "https://feeds.example.com", UpdatedAt: now}
	feed2 := core.RSSFeed{ID: "feed-evidence-2", FeedURL: "https://feeds.example.com/notes.xml", Title: "Design Notes", SiteURL: "https://notes.example.com", UpdatedAt: now}
	if err := a.Store.SaveRSSFeed(ctx, feed); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SaveRSSFeed(ctx, feed2); err != nil {
		t.Fatal(err)
	}
	rssArticles := []core.RSSArticle{
		{
			ID: "art-evidence-1", FeedID: feed.ID, Title: "The Quiet Return of the Open Feed",
			Link:        "https://feeds.example.com/1",
			PublishedAt: "2026-11-30T09:00:00Z",
			Snippet:     "For a decade the open web's newsreading protocol was treated as plumbing. Now it is being polished again.",
			ContentHTML: "<p>For a decade the open web's newsreading protocol was treated as plumbing.</p><p>" + longSummaryEnglishBody() + "</p>",
			IsFullText:  true,
			Blocks: []core.ArticleBlock{
				{Type: core.BlockParagraph, Text: "For a decade the open web's newsreading protocol was treated as plumbing."},
				{Type: core.BlockParagraph, Text: longSummaryEnglishBody()},
			},
			UpdatedAt: now,
		},
		{ID: "art-evidence-2", FeedID: feed.ID, Title: "A Summary Only Post", Link: "https://feeds.example.com/2", PublishedAt: "2026-11-29T09:00:00Z", Snippet: "The feed carried only this sentence, because the site refuses to give up its full text.", UpdatedAt: now},
		{ID: "art-evidence-3", FeedID: feed.ID, Title: "Notes on reading slowly", Link: "https://feeds.example.com/3", PublishedAt: "2026-11-28T09:00:00Z", Snippet: "Small habits that keep long articles from blurring together.", UpdatedAt: now},
		{ID: "art-evidence-4", FeedID: feed2.ID, Title: "Dense interfaces can still breathe", Link: "https://feeds.example.com/4", PublishedAt: "2026-11-27T09:00:00Z", Snippet: "A short design note on spacing, rhythm and restrained contrast.", UpdatedAt: now},
		{ID: "art-evidence-5", FeedID: feed2.ID, Title: "Why local storage is a promise", Link: "https://feeds.example.com/5", PublishedAt: "2026-11-26T09:00:00Z", Snippet: "Offline should never mean empty.", UpdatedAt: now},
	}
	if err := a.Store.SaveRSSArticles(ctx, rssArticles); err != nil {
		t.Fatal(err)
	}
	_ = a.Store.MarkRSSArticleRead(ctx, "art-evidence-3", a.DeviceID, true, now)
	if err := a.ReloadRSS(); err != nil {
		t.Fatal(err)
	}

	readLaterItems := []core.ReadLaterItem{
		{ID: "later:0001", URL: "https://example.com/polish", Title: "Polish Your Product", Source: core.ReadLaterSourceManual, CreatedAt: now - 7200_000, UpdatedAt: now - 7200_000},
		{ID: "later:0002", URL: "https://example.com/reading", Title: "Reading on a small screen", Source: core.ReadLaterSourceRaindrop, CreatedAt: now - 86400_000, UpdatedAt: now - 86400_000},
		{ID: "later:0003", URL: "https://example.com/feeds", Title: "A feed reader that remembers", Source: core.ReadLaterSourceRSS, SourceRef: "art-evidence-1", Starred: true, StarredAt: now - 3600_000, CreatedAt: now - 172800_000, UpdatedAt: now - 3600_000},
	}
	if err := a.Store.SaveReadLaterItems(ctx, readLaterItems); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadReadLater(); err != nil {
		t.Fatal(err)
	}

	a.WereadLoggedIn = true
	a.WereadBooks = []core.WereadBook{
		{ID: core.NewWereadBookID("book-1"), BookID: "book-1", Title: "穷查理宝典", Author: "彼得·考夫曼", ReadingProgress: 34, ReadingTime: 18200, NoteCount: 12, ReviewCount: 3, LastReadDate: 20261130, UpdatedAt: now},
		{ID: core.NewWereadBookID("book-2"), BookID: "book-2", Title: "思考，快与慢", Author: "丹尼尔·卡尼曼", ReadingProgress: 61, ReadingTime: 9600, NoteCount: 5, LastReadDate: 20261128, UpdatedAt: now},
		{ID: core.NewWereadBookID("book-3"), BookID: "book-3", Title: "The Design of Everyday Things", Author: "Don Norman", ReadingProgress: 100, Finished: true, MarkedStatus: 1, ReadingTime: 12800, LastReadDate: 20261120, UpdatedAt: now},
	}
	days := make([]core.WereadReadingDay, 0, 14)
	for i := 0; i < 14; i++ {
		day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).AddDate(0, 0, -i)
		sec := int64(900 + (i*7)%5*900)
		days = append(days, core.WereadReadingDay{BookID: "book-1", Day: wereadDayFromTime(day), Seconds: sec})
	}
	a.WereadReadDays = days

	w.selectWorkspace(WorkspaceVideos)
	switch screen {
	case "videos":
		w.selectWorkspace(WorkspaceVideos)
	case "rss":
		w.selectWorkspace(WorkspaceRSS)
		w.selectRSSArticle("art-evidence-1")
	case "readlater":
		w.selectWorkspace(WorkspaceReadLater)
	case "weread":
		w.selectWorkspace(WorkspaceWeChatNotes)
	case "settings":
		w.selectWorkspace(WorkspaceVideos)
		w.openSettingsWindow()
	case "palette":
		w.selectWorkspace(WorkspaceRSS)
		w.selectRSSArticle("art-evidence-1")
	}
	if screen == "readlater" {
		w.readLaterFetch = func(_ context.Context, id string) (core.ReadLaterExtraction, error) {
			for _, it := range readLaterItems {
				if it.ID == id {
					return readLaterTestExtraction(it), nil
				}
			}
			return core.ReadLaterExtraction{}, fmt.Errorf("not full text")
		}
		a.SelectReadLaterItem("later:0001")
	}
	tt := ui.NewTesterWith(w.shell, 1360, 900, ui.TesterOptions{Dark: dark})
	tt.SetLocale(locale)
	tt.Frame()
	if screen == "palette" {
		w.openCommandPalette()
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	if screen == "settings" {
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	// Settle any inline AI/fetch pass.
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	return a, w, tt
}

func TestStage4Evidence(t *testing.T) {
	dir := os.Getenv("MYGO_STAGE4_DIR")
	motionDir := os.Getenv("MYGO_STAGE4_MOTION_DIR")
	framesDir := os.Getenv("MYGO_STAGE4_FRAMES_DIR")
	if dir == "" && motionDir == "" && framesDir == "" {
		t.Skip("MYGO_STAGE4_DIR, MYGO_STAGE4_MOTION_DIR and MYGO_STAGE4_FRAMES_DIR are unset")
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		seen := map[string]string{}
		for _, screen := range []string{"videos", "rss", "readlater", "weread", "settings", "palette"} {
			for _, dark := range []bool{false, true} {
				for _, locale := range []string{"en", "zh"} {
					a, _, tt := stage4EvidenceApp(t, screen, dark, locale)
					appearance := "light"
					if dark {
						appearance = "dark"
					}
					name := fmt.Sprintf("stage4-%s-%s-%s.png", screen, appearance, locale)
					writeEvidencePNG(t, dir, name, tt)
					data, err := os.ReadFile(filepath.Join(dir, name))
					if err != nil {
						t.Fatal(err)
					}
					sum := fmt.Sprintf("%x", md5.Sum(data))
					if prev, dup := seen[sum]; dup {
						t.Fatalf("duplicate screenshot %s matches %s", name, prev)
					}
					seen[sum] = name
					a.Close()
				}
			}
		}
	}

	if motionDir != "" {
		if err := os.MkdirAll(motionDir, 0o755); err != nil {
			t.Fatal(err)
		}
		captureKeyframes(t, motionDir, false)
		captureKeyframes(t, motionDir, true)
	}

	if framesDir != "" {
		if err := os.MkdirAll(framesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		captureMotionFrames(t, framesDir)
	}
}

func writeImagePNG(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// captureKeyframes writes 0%/50%/100% frames for each key Stage-4 motion, plus
// Reduce Motion pairs when reduce is true.
func captureKeyframes(t *testing.T, dir string, reduce bool) {
	t.Helper()
	suffix := ""
	if reduce {
		suffix = "-reduce"
	}
	opts := ui.TesterOptions{}
	if reduce {
		opts.Preferences = ui.Preferences{ReduceMotion: true}
	}
	writeFrame := func(tt *ui.Tester, name string) {
		t.Helper()
		writeImagePNG(t, dir, name+suffix+".png", tt.Image())
	}
	at := func(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }

	// 1. Command palette open (0/120/240ms) and close (0/80/160ms).
	{
		_, w, tt := stage4EvidenceApp(t, "rss", false, "en")
		tt.Advance(10 * time.Millisecond)
		w.openCommandPalette()
		tt.Frame()
		writeFrame(tt, "palette-open-0")
		tt.Advance(at(120))
		tt.Frame()
		writeFrame(tt, "palette-open-50")
		tt.Advance(at(130))
		tt.Frame()
		writeFrame(tt, "palette-open-100")
		w.closeCommandPalette()
		tt.Frame()
		writeFrame(tt, "palette-close-0")
		tt.Advance(at(80))
		tt.Frame()
		writeFrame(tt, "palette-close-50")
		tt.Advance(at(90))
		tt.Frame()
		writeFrame(tt, "palette-close-100")
	}
	// 2. Add link open/close and invalid URL shake.
	{
		_, w, tt := stage4EvidenceApp(t, "readlater", false, "en")
		tt.Advance(10 * time.Millisecond)
		w.openAddLinkDialog()
		tt.Frame()
		writeFrame(tt, "addlink-open-0")
		tt.Advance(at(120))
		tt.Frame()
		writeFrame(tt, "addlink-open-50")
		tt.Advance(at(130))
		tt.Frame()
		writeFrame(tt, "addlink-open-100")
		w.addLinkDialog.input = "ftp://not-web"
		tt.Click("Add")
		tt.Frame()
		writeFrame(tt, "addlink-shake-0")
		tt.Advance(at(160))
		tt.Frame()
		writeFrame(tt, "addlink-shake-50")
		tt.Advance(at(170))
		tt.Frame()
		writeFrame(tt, "addlink-shake-100")
		tt.Advance(at(400))
		tt.Frame()
		tt.Click("Cancel")
		tt.Frame()
		writeFrame(tt, "addlink-close-0")
		tt.Advance(at(80))
		tt.Frame()
		writeFrame(tt, "addlink-close-50")
		tt.Advance(at(90))
		tt.Frame()
		writeFrame(tt, "addlink-close-100")
	}
	// 3. Aa popover open/close.
	{
		_, w, tt := stage4EvidenceApp(t, "rss", false, "en")
		tt.Advance(10 * time.Millisecond)
		w.ai.aaOpen = true
		tt.Frame()
		writeFrame(tt, "aa-open-0")
		tt.Advance(at(90))
		tt.Frame()
		writeFrame(tt, "aa-open-50")
		tt.Advance(at(100))
		tt.Frame()
		writeFrame(tt, "aa-open-100")
		w.ai.aaOpen = false
		tt.Frame()
		writeFrame(tt, "aa-close-0")
		tt.Advance(at(65))
		tt.Frame()
		writeFrame(tt, "aa-close-50")
		tt.Advance(at(75))
		tt.Frame()
		writeFrame(tt, "aa-close-100")
	}
	// 4. AI streaming token fade + caret.
	{
		_, w, tt := stage4EvidenceApp(t, "rss", false, "en")
		key := aiSourceKey(aiSourceRSS, "art-evidence-1")
		e := w.ai.summaries[key]
		if e == nil {
			t.Fatalf("evidence fixture has no summary entry for %s", key)
		}
		e.loading = true
		e.text += " Fresh tokens arrive here."
		tt.Advance(10 * time.Millisecond)
		tt.Frame()
		writeFrame(tt, "ai-stream-0")
		tt.Advance(at(55))
		tt.Frame()
		writeFrame(tt, "ai-stream-50")
		tt.Advance(at(55))
		tt.Frame()
		writeFrame(tt, "ai-stream-100")
		e.loading = false
		tt.Frame()
	}
	// 5. Star favPop + ring.
	{
		_, _, tt := stage4EvidenceApp(t, "rss", false, "en")
		btn, ok := tt.AccessByRole(ui.RoleButton, "Star article (S)")
		if !ok {
			t.Fatalf("star button missing in evidence fixture: %v", tt.AccessAll())
		}
		tt.Advance(10 * time.Millisecond)
		tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
		tt.Frame()
		writeFrame(tt, "star-pop-0")
		tt.Advance(at(140))
		tt.Frame()
		writeFrame(tt, "star-pop-50")
		tt.Advance(at(140))
		tt.Frame()
		writeFrame(tt, "star-pop-100")
	}
	// 6. Top progress bar sweep.
	{
		_, w, tt := stage4EvidenceApp(t, "rss", false, "en")
		tt.Advance(10 * time.Millisecond)
		w.railRefresh.rss = true
		tt.Frame()
		writeFrame(tt, "progress-0")
		tt.Advance(at(575))
		tt.Frame()
		writeFrame(tt, "progress-50")
		tt.Advance(at(575))
		tt.Frame()
		writeFrame(tt, "progress-100")
		w.railRefresh.rss = false
		tt.Frame()
	}
	// 7. Workspace entrance.
	{
		_, w, tt := stage4EvidenceApp(t, "videos", false, "en")
		tt.Advance(10 * time.Millisecond)
		w.selectWorkspace(WorkspaceRSS)
		tt.Frame()
		writeFrame(tt, "ws-enter-0")
		tt.Advance(at(120))
		tt.Frame()
		writeFrame(tt, "ws-enter-50")
		tt.Advance(at(130))
		tt.Frame()
		writeFrame(tt, "ws-enter-100")
	}
}

// captureMotionFrames writes 24fps sequences of the command palette opening,
// pausing and closing, and of the AI stream and star pop, so each can be
// encoded into a 1.5s clip.
func captureMotionFrames(t *testing.T, dir string) {
	t.Helper()
	const step = 41 * time.Millisecond
	seq := func(frames int, tick func()) {
		for i := 0; i < frames; i++ {
			tick()
		}
	}
	// Sequence 1: command palette opens (240ms), holds, closes (160ms).
	{
		_, w, tt := stage4EvidenceApp(t, "rss", false, "en")
		tt.Advance(10 * time.Millisecond)
		tt.Frame()
		frame := 0
		write := func() {
			writeImagePNG(t, dir, fmt.Sprintf("palette-%03d.png", frame), tt.Image())
			frame++
		}
		tick := func() {
			tt.Frame()
			write()
			tt.Advance(step)
		}
		seq(4, tick)
		w.openCommandPalette()
		seq(14, tick)
		w.closeCommandPalette()
		seq(18, tick)
	}
	// Sequence 2: streaming tokens then a star press.
	{
		_, w, tt := stage4EvidenceApp(t, "rss", false, "en")
		key := aiSourceKey(aiSourceRSS, "art-evidence-1")
		e := w.ai.summaries[key]
		if e == nil {
			t.Fatalf("evidence fixture has no summary entry for %s", key)
		}
		tt.Advance(10 * time.Millisecond)
		tt.Frame()
		frame := 0
		write := func() {
			writeImagePNG(t, dir, fmt.Sprintf("reading-%03d.png", frame), tt.Image())
			frame++
		}
		tick := func() {
			tt.Frame()
			write()
			tt.Advance(step)
		}
		seq(4, tick)
		e.loading = true
		e.text += " Fresh tokens arrive here."
		seq(10, tick)
		btn, ok := tt.AccessByRole(ui.RoleButton, "Star article (S)")
		if ok {
			tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
		}
		e.loading = false
		seq(10, tick)
		seq(12, tick)
	}
}
