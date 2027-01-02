package core

import (
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"hash/fnv"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Channel struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	GroupIDs   []string `json:"groupIDs"`
	AvatarURL  string   `json:"avatarURL,omitempty"`
	UploadedAt string   `json:"uploadedAt,omitempty"`
	UpdatedAt  int64    `json:"updatedAt"`
}

type ChannelGroup struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	ChannelIDs []string `json:"channelIDs"`
	UpdatedAt  int64    `json:"updatedAt"`
}

type Video struct {
	ID              string `json:"id"`
	ChannelID       string `json:"channelID"`
	ChannelTitle    string `json:"channelTitle"`
	Title           string `json:"title"`
	Description     string `json:"description"`
	ThumbnailURL    string `json:"thumbnailURL"`
	AvatarURL       string `json:"avatarURL,omitempty"`
	PublishedAt     string `json:"publishedAt"`
	Duration        string `json:"duration,omitempty"`
	Width           int    `json:"width,omitempty"`
	Height          int    `json:"height,omitempty"`
	IsShort         bool   `json:"isShort"`
	FavoritedAt     int64  `json:"favoritedAt,omitempty"`
	FavoriteChannel string `json:"favoriteChannel,omitempty"`
	// IsBackfilled marks a video the reader loaded with the channel page's
	// "load more" control, beyond the uploads window a refresh reads. It is
	// kept whatever its upload date and whatever the video cap is: the reader
	// spent a quota unit on it, and no later refresh can bring it back.
	IsBackfilled bool `json:"isBackfilled,omitempty"`
}

type RefreshFailure struct {
	At      string `json:"at"`
	Message string `json:"message"`
}

type Settings struct {
	APIKey           string           `json:"apiKey"`
	RefreshMinutes   int              `json:"refreshMinutes"`
	SyncPath         string           `json:"syncPath"`
	BackupPath       string           `json:"backupPath"`
	ShowShorts       bool             `json:"showShorts"`
	NotificationIDs  []string         `json:"notificationChannelIDs"`
	LastRefresh      string           `json:"lastRefresh,omitempty"`
	RecentFailures   []RefreshFailure `json:"recentFailures"`
	QuotaPausedUntil string           `json:"quotaPausedUntil,omitempty"`
	LastHandoffID    string           `json:"lastHandoffID,omitempty"`
	// Local UI preferences and local-only state. These stay in settings.json
	// and are never synced.
	SidebarWidth   float32         `json:"sidebarWidth,omitempty"`
	DetailsWidth   float32         `json:"detailsWidth,omitempty"`
	MaxGridColumns int             `json:"maxGridColumns,omitempty"`
	ExpandedGroups map[string]bool `json:"expandedGroups,omitempty"`
	// WindowWidth, WindowHeight, WindowX and WindowY are the main window's
	// frame: the size and position the next launch opens with. A zero size
	// means none has been stored yet and the default applies, and a zero
	// position means the window opens centered. They stay in settings.json
	// and are never synced.
	WindowWidth  int `json:"windowWidth,omitempty"`
	WindowHeight int `json:"windowHeight,omitempty"`
	WindowX      int `json:"windowX,omitempty"`
	WindowY      int `json:"windowY,omitempty"`
	// GroupOrder is the sidebar's group order, by group ID, as the user
	// left it. A group the list does not name joins in alphabetical order.
	GroupOrder []string `json:"groupOrder,omitempty"`
	// LastSettingsPane is the Settings window's pane, restored on reopen.
	LastSettingsPane string `json:"lastSettingsPane,omitempty"`
	// LastSelectedDestination is the sidebar destination the reader last
	// chose: "all", "favorites", "group:<id>" or "channel:<id>". The next
	// launch restores it after checking it still names something that
	// exists, and falls back to "all" when it does not. Like the other UI
	// preferences it stays in settings.json and is never synced.
	LastSelectedDestination string `json:"lastSelectedDestination,omitempty"`
	// LastFavoritesExport is when favorites were last written to the backup
	// file, for the Backups pane's "Last export" line.
	LastFavoritesExport string `json:"lastFavoritesExport,omitempty"`
	// WorkspaceOrder is the top-level dock workspaces order in the sidebar.
	WorkspaceOrder []string `json:"workspaceOrder,omitempty"`
	// ActiveWorkspace is the active workspace: "videos", "rss", "read_later", or "wechat_notes".
	ActiveWorkspace string `json:"activeWorkspace,omitempty"`
	// RSSGroupOrder is the sidebar's RSS group order, by group ID.
	RSSGroupOrder []string `json:"rssGroupOrder,omitempty"`
	// RSSUngroupedOrder is the order of ungrouped feeds in the sidebar.
	RSSUngroupedOrder []string `json:"rssUngroupedOrder,omitempty"`
	// RSSExpandedGroups tracks folded/expanded state for RSS groups.
	RSSExpandedGroups map[string]bool `json:"rssExpandedGroups,omitempty"`
	// RSSListWidth is the RSS article list column's width, as the user left it
	// with the list/reader divider. The sidebar keeps its own SidebarWidth and
	// the reader takes the rest, so one stored width restores the whole RSS
	// three-column split. It is a local UI preference like SidebarWidth and is
	// never synced.
	RSSListWidth float32 `json:"rssListWidth,omitempty"`
	// RSSReadingFontSize is the RSS reading view's body size in points: 14,
	// 16, 18, 20 or 22, written by the reader's size control. A zero or any
	// size between them reads as the nearest rung, with zero taking the 16 pt
	// medium step, so the reader always draws a whole type scale. It is a local
	// UI preference like RSSListWidth and is never synced.
	RSSReadingFontSize float32 `json:"rssReadingFontSize,omitempty"`
	// AISummaryFontSize is the reading assistant summary card's text size in
	// points, set by the Reading pane's numeric control. Zero takes the
	// 14 pt default, two steps above the old 12 pt card body. It is a local
	// UI preference and is never synced.
	AISummaryFontSize float32 `json:"aiSummaryFontSize,omitempty"`
	// AITranslationFontSize is the translated paragraph size in points, set
	// by the Reading pane's numeric control. Zero takes the 16 pt default.
	// It is a local UI preference and is never synced.
	AITranslationFontSize float32 `json:"aiTranslationFontSize,omitempty"`
	// ReadingFont is the family the reader picked in Settings for article text.
	// Empty means the default chain: bundled Geist for Latin, then LXGW WenKai
	// and Sarasa UI SC when installed, then the system font. It is a local UI
	// preference like RSSReadingFontSize and is never synced.
	ReadingFont string `json:"readingFont,omitempty"`
	// Local-only appearance and motion preferences. All six stay in
	// settings.json on this device and are never written to the sync file.
	PaletteID       string `json:"paletteID,omitempty"`
	SchemeStyle     string `json:"schemeStyle,omitempty"`
	ThemeMode       string `json:"themeMode,omitempty"`
	RailFollowTheme bool   `json:"railFollowTheme,omitempty"`
	ReadingTheme    string `json:"readingTheme,omitempty"`
	ReduceMotion    bool   `json:"reduceMotion,omitempty"`
	// NotificationPermissionDenied remembers that macOS refused a
	// notification, so the Notifications pane can offer System Settings.
	NotificationPermissionDenied bool `json:"notificationPermissionDenied,omitempty"`
	// AI holds the local OpenCode Go and DeepSeek configuration: which source
	// is active and each source's API key. Like the YouTube key it stays in
	// settings.json on this device and is never written to the sync file.
	AI AISettings `json:"ai,omitempty"`
}

type FavoriteRecord struct {
	VideoID     string `json:"videoID"`
	FavoritedAt int64  `json:"favoritedAt"`
	Video       *Video `json:"video,omitempty"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type ReadRecord struct {
	VideoID   string `json:"videoID"`
	DeviceID  string `json:"deviceID"`
	Read      bool   `json:"read"`
	UpdatedAt int64  `json:"updatedAt"`
}

type SyncState struct {
	SchemaVersion int                              `json:"schemaVersion"`
	DeviceID      string                           `json:"deviceID"`
	UpdatedAt     int64                            `json:"updatedAt"`
	Groups        map[string]ChannelGroup          `json:"groups"`
	Channels      map[string]Channel               `json:"channels"`
	ReadStates    map[string]map[string]ReadRecord `json:"readStates"`
	Favorites     map[string]FavoriteRecord        `json:"favorites"`
	// RSS carries RSS metadata in the same sync file: the published
	// subscription list (feeds: feedID -> record) and the read vector
	// (readStates: articleID -> deviceID -> record). Older files simply omit
	// this field, or the section they predate, and load with it empty.
	RSS *RSSSyncState `json:"rss,omitempty"`
	// ReadLater carries only each saved page's metadata: canonical URL, title,
	// source, star and deletion tombstone. Page bodies stay in each device's
	// local SQLite store and are fetched on demand. Older sync files omit this
	// field and load with it empty.
	ReadLater *ReadLaterSyncState `json:"readLater,omitempty"`
}

func newSyncState(deviceID string) SyncState {
	s := SyncState{SchemaVersion: 1, DeviceID: deviceID, Groups: map[string]ChannelGroup{}, Channels: map[string]Channel{}, ReadStates: map[string]map[string]ReadRecord{}, Favorites: map[string]FavoriteRecord{}}
	rss := NewRSSSyncState(deviceID)
	s.RSS = &rss
	return s
}

func normalizeSync(s *SyncState) {
	if s.Groups == nil {
		s.Groups = map[string]ChannelGroup{}
	}
	if s.Channels == nil {
		s.Channels = map[string]Channel{}
	}
	if s.ReadStates == nil {
		s.ReadStates = map[string]map[string]ReadRecord{}
	}
	if s.Favorites == nil {
		s.Favorites = map[string]FavoriteRecord{}
	}
	if s.SchemaVersion == 0 {
		s.SchemaVersion = 1
	}
	if s.RSS == nil {
		rss := NewRSSSyncState(s.DeviceID)
		rss.UpdatedAt = s.UpdatedAt
		s.RSS = &rss
	}
	s.RSS.Normalize()
	if s.RSS.DeviceID == "" {
		s.RSS.DeviceID = s.DeviceID
	}
	if s.ReadLater == nil {
		rl := NewReadLaterSyncState()
		rl.UpdatedAt = s.UpdatedAt
		s.ReadLater = &rl
	}
	s.ReadLater.Normalize()
}

func after(a, b int64) bool { return a >= b }

func MergeSync(states ...SyncState) SyncState {
	var device string
	var merged SyncState
	has := false
	rssStates := make([]RSSSyncState, 0, len(states))
	readLaterStates := make([]ReadLaterSyncState, 0, len(states))
	for _, s := range states {
		normalizeSync(&s)
		rssStates = append(rssStates, *s.RSS)
		readLaterStates = append(readLaterStates, *s.ReadLater)
		if !has {
			merged = newSyncState(s.DeviceID)
			device = s.DeviceID
			has = true
		}
		if s.UpdatedAt > merged.UpdatedAt {
			merged.UpdatedAt = s.UpdatedAt
		}
		for id, g := range s.Groups {
			if old, ok := merged.Groups[id]; !ok || after(g.UpdatedAt, old.UpdatedAt) {
				merged.Groups[id] = g
			}
		}
		for id, ch := range s.Channels {
			if old, ok := merged.Channels[id]; !ok || after(ch.UpdatedAt, old.UpdatedAt) {
				merged.Channels[id] = ch
			}
		}
		for id, fav := range s.Favorites {
			if old, ok := merged.Favorites[id]; !ok || after(fav.UpdatedAt, old.UpdatedAt) {
				merged.Favorites[id] = fav
			}
		}
		for videoID, byDevice := range s.ReadStates {
			for dev, rec := range byDevice {
				if merged.ReadStates[videoID] == nil {
					merged.ReadStates[videoID] = map[string]ReadRecord{}
				}
				old, ok := merged.ReadStates[videoID][dev]
				if !ok || (rec.Read && !old.Read) || (rec.Read == old.Read && after(rec.UpdatedAt, old.UpdatedAt)) {
					merged.ReadStates[videoID][dev] = rec
				}
			}
		}
	}
	if device == "" {
		device = "unknown"
	}
	merged.DeviceID = device
	if len(rssStates) > 0 {
		mergedRSS := MergeRSSSync(rssStates...)
		mergedRSS.DeviceID = device
		merged.RSS = &mergedRSS
	}
	if len(readLaterStates) > 0 {
		mergedReadLater := MergeReadLaterSync(readLaterStates...)
		merged.ReadLater = &mergedReadLater
	}
	return merged
}

// MergeRSSReads unions another state's RSS read vector into s. Reads are
// monotonic, so a save can take them in whatever the file's timestamp says.
func (s *SyncState) MergeRSSReads(other *RSSSyncState) {
	if s == nil || other == nil {
		return
	}
	normalizeSync(s)
	absorbRSSReads(s.RSS.ReadStates, other.ReadStates)
	if other.UpdatedAt > s.RSS.UpdatedAt {
		s.RSS.UpdatedAt = other.UpdatedAt
	}
}

// MergeRSSFeeds unions another state's published subscription list into s. Per
// feed resolution is by the record's own stamp, so a save can take the peer's
// list in whatever the payload's timestamp says, and a tombstone stands over
// every older copy of the feed.
func (s *SyncState) MergeRSSFeeds(other *RSSSyncState) {
	if s == nil || other == nil {
		return
	}
	normalizeSync(s)
	s.RSS.MergeFeeds(other)
	if other.UpdatedAt > s.RSS.UpdatedAt {
		s.RSS.UpdatedAt = other.UpdatedAt
	}
}

// MergeRSSFavorites unions another state's article stars into s. Each record
// resolves by its own stamp, with a tombstone winning an equal stamp, so an
// unstar cannot be undone by a stale or simultaneously written live copy.
func (s *SyncState) MergeRSSFavorites(other *RSSSyncState) {
	if s == nil || other == nil {
		return
	}
	normalizeSync(s)
	for id, fav := range other.Favorites {
		old, exists := s.RSS.Favorites[id]
		if !exists || favoriteRecordWins(fav, old) {
			s.RSS.Favorites[id] = fav
		}
	}
	if other.UpdatedAt > s.RSS.UpdatedAt {
		s.RSS.UpdatedAt = other.UpdatedAt
	}
}

// SetRSSFavorite writes one article's star to the shared sync payload. An
// unstar is a tombstone rather than a missing record, so every device sees it.
func (s *SyncState) SetRSSFavorite(articleID string, starred bool, now int64) {
	if s == nil {
		return
	}
	normalizeSync(s)
	s.RSS.SetFavorite(articleID, starred, now)
	if now > s.UpdatedAt {
		s.UpdatedAt = now
	}
}

// MarkRSSReads records a batch of local reads in one map growth, so a bulk read
// of a large feed does not rehash the read vector once per article. Unread is
// deliberately not expressible here: once any device reads an article, no
// later write can take that read back.
func (s *SyncState) MarkRSSReads(articleIDs []string, now int64) {
	if s == nil || len(articleIDs) == 0 {
		return
	}
	normalizeSync(s)
	s.RSS.MarkReads(articleIDs, now)
	if now > s.UpdatedAt {
		s.UpdatedAt = now
	}
}

// IsRSSRead reports whether an article is read on any device in the RSS read vector.
func (s *SyncState) IsRSSRead(articleID string) bool {
	if s == nil || s.RSS == nil {
		return false
	}
	return s.RSS.IsRead(articleID)
}

func (s *SyncState) IsRead(videoID string) bool {
	for _, r := range s.ReadStates[videoID] {
		if r.Read {
			return true
		}
	}
	return false
}

func (s *SyncState) MarkRead(videoID string, now int64) {
	normalizeSync(s)
	if s.ReadStates[videoID] == nil {
		s.ReadStates[videoID] = map[string]ReadRecord{}
	}
	s.ReadStates[videoID][s.DeviceID] = ReadRecord{VideoID: videoID, DeviceID: s.DeviceID, Read: true, UpdatedAt: now}
	s.UpdatedAt = now
}

// MarkUnread records that this device has not watched the video and replaces
// the same device's earlier read record, while other devices' read records
// keep their own values for the sync merge.
func (s *SyncState) MarkUnread(videoID string, now int64) {
	normalizeSync(s)
	if s.ReadStates[videoID] == nil {
		s.ReadStates[videoID] = map[string]ReadRecord{}
	}
	s.ReadStates[videoID][s.DeviceID] = ReadRecord{VideoID: videoID, DeviceID: s.DeviceID, Read: false, UpdatedAt: now}
	s.UpdatedAt = now
}

func (s *SyncState) SetFavorite(v Video, favorite bool, now int64) {
	normalizeSync(s)
	if !favorite {
		delete(s.Favorites, v.ID)
		s.UpdatedAt = now
		return
	}
	old := s.Favorites[v.ID]
	at := now
	if old.FavoritedAt != 0 {
		at = old.FavoritedAt
	}
	v.FavoritedAt = at
	s.Favorites[v.ID] = FavoriteRecord{VideoID: v.ID, FavoritedAt: at, Video: &v, UpdatedAt: now}
	s.UpdatedAt = now
}

func (s *SyncState) MergeImported(groups []ChannelGroup, channels []Channel, now int64) {
	normalizeSync(s)
	if s.Groups == nil {
		s.Groups = map[string]ChannelGroup{}
	}
	if s.Channels == nil {
		s.Channels = map[string]Channel{}
	}
	for _, g := range groups {
		g.UpdatedAt = now
		old := s.Groups[g.ID]
		seen := map[string]bool{}
		ids := append([]string{}, old.ChannelIDs...)
		for _, id := range g.ChannelIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		g.ChannelIDs = ids
		s.Groups[g.ID] = g
	}
	for _, ch := range channels {
		ch.UpdatedAt = now
		old := s.Channels[ch.ID]
		if old.Title != "" {
			ch.Title = old.Title
		}
		if old.AvatarURL != "" {
			ch.AvatarURL = old.AvatarURL
		}
		if old.UploadedAt != "" {
			ch.UploadedAt = old.UploadedAt
		}
		seen := map[string]bool{}
		ids := append([]string{}, old.GroupIDs...)
		for _, id := range ch.GroupIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		ch.GroupIDs = ids
		s.Channels[ch.ID] = ch
	}
	// An import merges channel lists, so the merged order is only as sorted as
	// the two documents were; the groups this import touched take the order
	// every group keeps.
	for _, g := range groups {
		s.SortGroupChannels(g.ID)
	}
	s.UpdatedAt = now
}

func (s *SyncState) ReplaceGroups(groups []ChannelGroup, channels []Channel, now int64) {
	normalizeSync(s)
	s.Groups = map[string]ChannelGroup{}
	s.Channels = map[string]Channel{}
	for _, g := range groups {
		g.UpdatedAt = now
		s.Groups[g.ID] = g
	}
	for _, ch := range channels {
		ch.UpdatedAt = now
		s.Channels[ch.ID] = ch
	}
	// An OPML document lists its channels in its own order; a replaced group
	// takes the order every group keeps instead.
	if os.Getenv("FOLIO_FIXTURE_GROUP_ORDER") != "1" {
		s.SortAllGroupChannels()
	}
	s.UpdatedAt = now
}

// RenameGroup updates the name and timestamp of the group with the given ID.
// It returns false if the group does not exist or newName is blank.
func (s *SyncState) RenameGroup(id, newName string, now int64) bool {
	normalizeSync(s)
	if s.Groups == nil {
		return false
	}
	g, ok := s.Groups[id]
	if !ok {
		return false
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return false
	}
	g.Name = newName
	g.UpdatedAt = now
	s.Groups[id] = g
	s.UpdatedAt = now
	return true
}

func (s *SyncState) FavoritesSorted() []Video {
	var out []Video
	for _, f := range s.Favorites {
		if f.Video != nil {
			out = append(out, *f.Video)
		} else {
			out = append(out, Video{ID: f.VideoID, FavoritedAt: f.FavoritedAt})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FavoritedAt > out[j].FavoritedAt })
	return out
}

func StableGroupID(name string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return fmt.Sprintf("group-%x", h.Sum64())
}

// NewGroupID returns a fresh ID for a group the reader creates in the app. It
// is random rather than derived from the name, because a group the reader names
// is easy to name twice: two groups of one name would share a name-derived ID
// and overwrite each other, in this device's state and on every other device.
// OPML import keeps StableGroupID, so importing the same document twice still
// merges the groups it names.
func NewGroupID() string {
	b := make([]byte, 4)
	if _, err := crand.Read(b); err != nil {
		// crypto/rand does not fail on macOS; a timestamp keeps the ID
		// unique enough to be usable rather than panicking in a frame.
		return fmt.Sprintf("group-%08x", time.Now().UnixNano()&0xffffffff)
	}
	return "group-" + hex.EncodeToString(b)
}

type opmlOutline struct {
	Text     string        `xml:"text,attr"`
	Title    string        `xml:"title,attr"`
	Type     string        `xml:"type,attr"`
	XMLURL   string        `xml:"xmlUrl,attr"`
	Children []opmlOutline `xml:"outline"`
}

type opmlDocument struct {
	Body struct {
		Outlines []opmlOutline `xml:"outline"`
	} `xml:"body"`
}

func ParseOPMLFile(path string) ([]ChannelGroup, []Channel, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return ParseOPML(data)
}

func ParseOPML(data []byte) ([]ChannelGroup, []Channel, error) {
	var doc opmlDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, nil, err
	}
	var groups []ChannelGroup
	var channels []Channel
	seenGroups := map[string]int{}
	seenChannels := map[string]int{}
	var walk func([]opmlOutline, []string, []string)
	walk = func(outlines []opmlOutline, parents []string, groupIDs []string) {
		for _, o := range outlines {
			name := o.Title
			if name == "" {
				name = o.Text
			}
			if o.XMLURL == "" {
				if name == "" {
					continue
				}
				path := append(append([]string{}, parents...), name)
				id := StableGroupID(name)
				if _, ok := seenGroups[id]; !ok {
					groups = append(groups, ChannelGroup{ID: id, Name: name})
					seenGroups[id] = len(groups) - 1
				}
				walk(o.Children, path, append(append([]string{}, groupIDs...), id))
				for _, gid := range groupIDs {
					for i := range groups {
						if groups[i].ID != gid {
							continue
						}
						for _, childID := range groups[len(groups)-1].ChannelIDs {
							dup := false
							for _, id := range groups[i].ChannelIDs {
								if id == childID {
									dup = true
									break
								}
							}
							if !dup {
								groups[i].ChannelIDs = append(groups[i].ChannelIDs, childID)
							}
						}
					}
				}
				continue
			}
			channelID := youTubeChannelID(o.XMLURL)
			if channelID == "" {
				continue
			}
			idx, ok := seenChannels[channelID]
			if !ok {
				channels = append(channels, Channel{ID: channelID, Title: name})
				idx = len(channels) - 1
				seenChannels[channelID] = idx
			}
			for _, gid := range groupIDs {
				found := false
				for _, existing := range channels[idx].GroupIDs {
					if existing == gid {
						found = true
						break
					}
				}
				if !found {
					channels[idx].GroupIDs = append(channels[idx].GroupIDs, gid)
				}
				for i := range groups {
					if groups[i].ID == gid {
						dup := false
						for _, id := range groups[i].ChannelIDs {
							if id == channelID {
								dup = true
								break
							}
						}
						if !dup {
							groups[i].ChannelIDs = append(groups[i].ChannelIDs, channelID)
						}
					}
				}
			}
			walk(o.Children, parents, groupIDs)
		}
	}
	walk(doc.Body.Outlines, nil, nil)
	return groups, channels, nil
}

func youTubeChannelID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Host != "www.youtube.com" && u.Host != "youtube.com") {
		return ""
	}
	return u.Query().Get("channel_id")
}

func DedupeVideos(videos []Video) []Video {
	byID := map[string]Video{}
	for _, v := range videos {
		if old, ok := byID[v.ID]; !ok || v.PublishedAt > old.PublishedAt {
			byID[v.ID] = v
		}
	}
	out := make([]Video, 0, len(byID))
	for _, v := range byID {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PublishedAt > out[j].PublishedAt })
	return out
}

type RetentionPolicy struct {
	Hours     int
	MaxVideos int
}

func DefaultRetention() RetentionPolicy { return RetentionPolicy{Hours: 30, MaxVideos: 400} }

// ApplyRetention keeps the videos a refresh should keep: those the protected
// callback names, those inside the policy's upload window, and every backfilled
// one. A backfilled video is older than the window by definition, so it is
// exempt from the window and from the video cap: the cap counts only the videos
// a refresh brought, and a reader's loaded history is never what it evicts.
func ApplyRetention(videos []Video, protected func(Video) bool, now time.Time, p RetentionPolicy) []Video {
	cutoff := now.Add(-time.Duration(p.Hours) * time.Hour)
	out := make([]Video, 0, len(videos))
	for _, v := range videos {
		t, err := time.Parse(time.RFC3339, v.PublishedAt)
		if v.IsBackfilled || protected(v) || err == nil && !t.Before(cutoff) {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PublishedAt > out[j].PublishedAt })
	if len(out) > p.MaxVideos {
		kept := make([]Video, 0, len(out))
		room := p.MaxVideos
		for _, v := range out {
			if v.IsBackfilled {
				kept = append(kept, v)
				continue
			}
			if room > 0 {
				room--
				kept = append(kept, v)
			}
		}
		out = kept
	}
	return out
}

func RefreshQuota(channelCount, pagesPerChannel, hydrationRequests int) int {
	if channelCount < 0 {
		channelCount = 0
	}
	if pagesPerChannel < 0 {
		pagesPerChannel = 0
	}
	if hydrationRequests < 0 {
		hydrationRequests = 0
	}
	return (channelCount+49)/50 + channelCount*(1+maxInt(pagesPerChannel, 0)) + hydrationRequests
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func IsShort(duration string, width, height int) bool {
	if height > width && height > 0 {
		return true
	}
	sec, ok := DurationSeconds(duration)
	return ok && sec <= 180
}

func DurationSeconds(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	s = strings.TrimPrefix(s, "PT")
	total := 0.0
	num := ""
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9' || r == '.':
			num += string(r)
		case r == 'H' || r == 'M' || r == 'S':
			if num == "" {
				return 0, false
			}
			n, err := strconv.ParseFloat(num, 64)
			if err != nil {
				return 0, false
			}
			switch r {
			case 'H':
				total += n * 3600
			case 'M':
				total += n * 60
			case 'S':
				total += n
			}
			num = ""
		default:
			return 0, false
		}
	}
	if num != "" {
		return 0, false
	}
	return int(math.Floor(total)), true
}

func RelativeDate(raw string, now time.Time) string {
	return RelativeDateIn("", raw, now)
}

// RelativeDateIn is RelativeDate in the interface's language: the compact
// units read “3d ago” in English and “3天前” in Simplified Chinese. An
// empty or other locale keeps the English answer.
func RelativeDateIn(locale, raw string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	d := now.Sub(t)
	zh := strings.HasPrefix(strings.ToLower(locale), "zh")
	switch {
	case d < time.Minute:
		if zh {
			return "刚刚"
		}
		return "just now"
	case d < time.Hour:
		if zh {
			return fmt.Sprintf("%d分钟前", int(d.Minutes()))
		}
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		if zh {
			return fmt.Sprintf("%d小时前", int(d.Hours()))
		}
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	days := int(d.Hours() / 24)
	switch {
	case days < 35:
		if zh {
			return fmt.Sprintf("%d天前", days)
		}
		return fmt.Sprintf("%dd ago", days)
	case days < 365:
		if zh {
			return fmt.Sprintf("%d周前", days/7)
		}
		return fmt.Sprintf("%dw ago", days/7)
	}
	months := days / 30
	if months < 12 {
		if zh {
			return fmt.Sprintf("%d个月前", months)
		}
		return fmt.Sprintf("%dmo ago", months)
	}
	if zh {
		return fmt.Sprintf("%d年前", days/365)
	}
	return fmt.Sprintf("%dy ago", days/365)
}

func StableDeviceID() string {
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte(host + "|" + os.Getenv("USER")))
	return hex.EncodeToString(sum[:8])
}

type SyncLock struct {
	fd   *os.File
	path string
}

func AcquireLock(dir string) (*SyncLock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".youtube-reader.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := flockExclusive(f, true); err != nil {
		f.Close()
		return nil, err
	}
	return &SyncLock{fd: f, path: path}, nil
}

func (l *SyncLock) Release() error {
	if l == nil || l.fd == nil {
		return nil
	}
	err := flockRelease(l.fd)
	cerr := l.fd.Close()
	l.fd = nil
	if err != nil {
		return err
	}
	return cerr
}

func SaveSyncAtomic(path string, state SyncState) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".youtube-reader-sync-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func LoadSyncWithConflicts(path string, deviceID string) (SyncState, error) {
	states := []SyncState{}
	paths := []string{path}
	matches, _ := filepath.Glob(path + ".sync-conflict-*")
	paths = append(paths, matches...)
	base, _ := filepath.Glob(filepath.Dir(path) + "/base~*.json")
	paths = append(paths, base...)
	found := false
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s SyncState
		if err := json.Unmarshal(data, &s); err != nil {
			continue
		}
		normalizeSync(&s)
		if s.DeviceID == "" {
			s.DeviceID = deviceID
		}
		states = append(states, s)
		found = true
	}
	if !found {
		return newSyncState(deviceID), nil
	}
	merged := MergeSync(states...)
	merged.DeviceID = deviceID
	merged.RSS.DeviceID = deviceID
	return merged, nil
}

func CleanupSyncConflicts(path string, appGenerated func(string) bool) {
	matches, _ := filepath.Glob(path + ".sync-conflict-*")
	for _, p := range matches {
		if appGenerated(p) {
			os.Remove(p)
		}
	}
}
