# Android Parity Specification (v1)

This document is the platform-independent behavioral specification for the native Android client (`Kotlin + Jetpack Compose`). It is derived directly from the macOS Go/MyGo implementation in `core/` and the root application files.

> **Scope & Design Boundary**
> - **Workspaces**: `Videos`, `RSS`, `Read Later` (`稍后读`) and `WeRead` (`微信读书`) are functional in the four-tab floating bottom bar.
> - **v1 Form Factor**: Phone only.
> - **v1 Sync**: Both platforms share only `youtube-reader-sync.json` via a user-selected SAF directory on Android.
> - **No Visual Spec**: Visual tokens, M3E styling, spacing, and component appearance are out of scope here.
> - **Checklist Format**: Every rule is a checkable assertion with its macOS source citation (`file:line` and/or test name) and an explicit **Android delta** where mobile behavior differs.

---

## 1. YouTube Data Plane

### 1.1 API Endpoints & Call Sequence
- [ ] **Channel metadata (`channels.list`)**: Request `GET /channels` with `part=snippet,contentDetails`, `maxResults=50`, `key=<APIKey>`, batched up to 50 channel IDs per call (`core/youtube.go:124-177`).
  - Extracts `id`, `snippet.title`, `snippet.thumbnails.default.url` (`AvatarURL`), and `contentDetails.relatedPlaylists.uploads` (`UploadedAt` playlist ID).
- [ ] **Channel reference resolution (`ResolveChannelRef`)**: Maps user input by kind (`core/youtube.go:184-254`):
  - `ChannelRefID` -> `channels.list?id=<id>`
  - `ChannelRefHandle` -> `channels.list?forHandle=<handle>`
  - `ChannelRefUsername` -> `channels.list?forUsername=<username>`
  - `ChannelRefName` -> tries `forHandle` first; falls back to `forUsername` **only** on `ErrChannelNotFound` (`core/youtube.go:192-197`).
  - `ChannelRefVideo` -> `videos.list?part=snippet&id=<videoID>&maxResults=1` to read `snippet.channelId`, then `channels.list?id=<channelId>` (`core/youtube.go:220-254`).
  - Rejects channels with blank `Title` as `ErrChannelNotFound` (`core/youtube.go:211-216`).
- [ ] **Uploads listing (`playlistItems.list`)**: Request `GET /playlistItems` with `part=snippet,contentDetails`, `playlistId=<uploads>`, `maxResults=50` (`PlaylistPageSize = 50`, `core/youtube.go:267-302`).
  - Initial video `ThumbnailURL` defaults to `https://i.ytimg.com/vi/<videoID>/hqdefault.jpg` (`core/youtube.go:319`).
- [ ] **30-day refresh window & pagination**: `PlaylistVideos` reads up to `maxPages = 3` pages per channel during refresh (`core/refresh.go:128`), with `cutoff = now - 30 * 24h` (`core/youtube.go:325-352`).
  - Iterates pages using `nextPageToken`; stops at the first page that encounters any item with `publishedAt < cutoff`, or when `nextPageToken == ""`.
- [ ] **Duration & thumbnail hydration (`videos.list`)**: `Hydrate` / `hydrateDurations` (`core/youtube.go:373-423`, `core/refresh.go:198-232`) queries `GET /videos?part=snippet,contentDetails&maxResults=50` **only** for videos where `Duration == ""`, batched 50 IDs per request.
  - Replaces `ThumbnailURL` with `snippet.thumbnails.high.url` (fallback `medium.url`, keeping playlist thumbnail if both empty).
  - Preserves `ChannelID`, `ChannelTitle`, `AvatarURL`, and `IsBackfilled` (`hv.IsBackfilled = hv.IsBackfilled || v.IsBackfilled`, `core/refresh.go:219-227`).
  - On refresh, if hydration fails with a non-quota error, the listing is kept and a failure entry is recorded (`core/refresh.go:170-176`).

### 1.2 Quota Rules & 24-Hour Pause
- [ ] **Quota unit cost**: `RefreshQuota(channelCount, pagesPerChannel, hydrationRequests) = ceil(channelCount / 50) + channelCount * (1 + pagesPerChannel) + hydrationRequests` (`core/core.go:642-653`, `TestRefreshQuota`). Each `playlistItems.list` and `videos.list` call costs 1 unit (`core/youtube.go:263-267`).
- [ ] **Quota error detection**: HTTP `403`, HTTP `429`, or any API error message containing `"quota"` (case-insensitive) maps to `ErrQuota` (`core/youtube.go:113-118`).
- [ ] **24-hour pause**: On `ErrQuota` during `ChannelInfo`, `PlaylistVideos`, or `hydrateDurations`, `RefreshYoutube` aborts immediately (`core/refresh.go:53-57,89-92,129-132,170-174`, `TestRefreshYoutubeQuotaFailurePauses`).
  - Sets failure message `"quota paused until <RFC3339(now + 24h)>"` (`core/refresh.go:55-56`).
  - `FailedOnQuota` detects prefix `"quota paused"` on `failures[0]` (`core/refresh.go:299-301`); caller persists `QuotaPausedUntil = now + 24h` (`app.go:1458-1460`).
  - While `now < QuotaPausedUntil`, both automatic and manual refreshes are blocked and report `"Quota paused until <timestamp>"` (`core/refresh.go:73-75`, `app.go:1417-1419`).
- [ ] **API key redaction**: `RedactKey` strips `([?&]key=)[^&\s"]*` -> `${1}[redacted]` before storing or displaying any error message (`core/refresh.go:306-313`, `TestRefreshYoutubeRedactsAPIKeyFromFailedRefresh`).

### 1.3 Shorts Filtering
- [ ] **Shorts definition**: `IsShort(duration, width, height)` returns `true` if `(height > width && height > 0)` **or** ISO-8601 duration `<= 180` seconds (`core/core.go:662-706`, `TestIsShortAndDuration`).
- [ ] **Android delta**: Identical API sequence, batching, 30-day window, 24h quota pause, and Shorts rules. `APIKey`, `LastRefresh`, `RecentFailures`, and `QuotaPausedUntil` are stored locally (e.g., DataStore/EncryptedSharedPreferences) and never synced.

---

## 2. Refresh & Retention

- [ ] **Preconditions**: `RefreshYoutube` skips network calls if `APIKey == ""`, if `!force && now - LastRefresh < RefreshMinutes`, or if `now < QuotaPausedUntil` (`core/refresh.go:65-75`).
- [ ] **Per-channel resilience**: Non-quota errors on a single channel (or missing uploads playlist) append to `RecentFailures` (capped at 5 most recent) and continue refreshing remaining channels (`core/refresh.go:59-62,124-135`).
- [ ] **Deduplication**: `DedupeVideos` deduplicates by `Video.ID` (keeping the entry with newer `PublishedAt`) and sorts descending by `PublishedAt` (`core/core.go:587-600`, `TestDedupeVideos`).
- [ ] **Retention policy (`DefaultRetention`)**: `Hours = 30`, `MaxVideos = 400` (`core/core.go:602-607`). `ApplyRetention` (`core/core.go:614-640`, `TestApplyRetention`):
  - Keeps a video if `v.IsBackfilled || protected(v) || publishedAt >= now - 30h`, where `protected(v)` is `!state.IsRead(v.ID) || state.IsFavorite(v.ID)` (`core/refresh.go:177-178`).
  - If kept count `> 400`, `IsBackfilled` videos are exempt from the cap; only the newest 400 non-backfilled videos are retained.
- [ ] **Transaction boundary**: `Store.CommitRefresh` (`core/refresh.go:185-189`, `core/store.go:269-296`) commits `channels`, `videos` (with `is_backfilled = MAX(COALESCE(videos.is_backfilled,0), excluded.is_backfilled)`), `DeleteIDs`, `notified`, 45-day `notified` pruning, and `meta.revision` in **one SQLite transaction**.
- [ ] **Post-commit notifications**: `NotificationPlan` items are dispatched to the OS **only after** `CommitRefresh` succeeds (`core/refresh.go:185-190`, `main.go:446-465`).
- [ ] **Android delta**: Use Room `@Transaction` for the single-transaction commit and emit Android notifications only after the transaction commits.

---

## 3. Channel History Backfill

- [x] **Page size & cost (Android phase one)**: `YouTubeRefresh.backfillChannel` fetches 1 page of `BACKFILL_PAGE_SIZE` (50) uploads with no 30-day cutoff and filters Shorts. The uploads playlist is derived from the channel id (`UC…` -> `UU…`, `uploadsPlaylistId`), so one page costs 2 quota units; the channel video page exposes it from the empty-state art card and under the last grid row, disables the control while loading, shows inline errors, and persists the per-channel cursor in `ChannelHistoryStore` (`channel_history` SharedPreferences).
- [ ] **Page size & cost**: `BackfillChannel` (`core/backfill.go:56-99`) fetches 1 page of `PlaylistPageSize` (50) uploads with no 30-day cutoff (`core/youtube.go:359-371`). Costs 2 quota units (`playlistItems.list` + `videos.list`), or 3 if `channel.UploadedAt == ""` (`TestBackfillChannelResolvesAnUnknownUploadsPlaylist`).
- [ ] **Shorts exclusion**: Backfilled pages discard `IsShort == true` videos (`core/backfill.go:90-98`, `TestBackfillChannelKeepsOnlyLongVideos`).
- [ ] **Cursor persistence**: `channels.next_page_token` in SQLite (`core/store.go:179-207`, `TestBackfillCursorRoundTrip`). `BackfillCursor{Started: true, Token: ""}` marks the channel exhausted (`ErrBackfillExhausted`, `core/backfill.go:15-30`).
- [ ] **Commit-before-cursor idempotency**: `LoadEarlierVideos` commits `result.Videos` via `CommitRefresh` **before** updating `SetBackfillCursor` (`backfill.go:83-88`). If hydration or DB commit fails, the cursor is not advanced so retry re-reads the same page without duplicating rows or altering read/favorite state (`core/backfill.go:50-52`, `TestBackfillChannelFailsWithoutLosingThePage`).
- [x] **Retention exemption (Android phase one)**: Backfilled `VideoItem` rows carry `isBackfilled = true`, persisted in `youtube_videos.json`; `videosToCacheAfterRefresh` keeps cached backfilled rows on every successful or partial refresh, and `selectCachedVideos` keeps up to `DEFAULT_MAX_VIDEOS` recent plus up to `DEFAULT_MAX_VIDEOS` backfilled rows (bounded at twice the cap).
- [ ] **Retention exemption**: Backfilled videos are marked `IsBackfilled = true` (`core/backfill.go:84`), which is preserved across `CommitRefresh` (`core/store.go:278`, `TestRefreshCommitKeepsABackfilledVideoMarked`) and exempt from both the 30h window and 400-video cap in `ApplyRetention` (`core/core.go:619,628`, `TestBackfilledVideosSurviveRetention`).
- [ ] **Concurrency & duplicate-click guard**: `startBackfill` ignores triggers when another backfill is in flight (`BackfillBusy != ""`), offline, `refreshBlocked`, or `cursor.Complete()` (`backfill.go:108-125`).
- [ ] **Empty non-terminal page feedback**: If a page returns 0 long videos (all Shorts) and `!result.Complete()`, show a transient toast (`mui.ChannelHistoryCopy(locale).EmptyPage`, `backfill.go:157-159`).
- [ ] **Android delta**: Same 50-item paging, commit-before-token order, `IsBackfilled` exemption, and in-flight guard in the channel ViewModel.

---

## 4. RSS Fetching & Parsing

### 4.1 Discovery, Normalization & Fetching
- [ ] **Feed discovery (`ResolveRSSSource` / `DiscoverFeedURL`)**: (`core/rss_resolve.go:28-130`, `core/rss_fetch.go:478-545`, `TestResolveRSSSourceDirectRSS`, `TestResolveRSSSourceHTMLAutoDiscovery`):
  - Probes canonical URL; if `Content-Type` contains `xml` or `json`, treats it as a direct feed.
  - Otherwise parses HTML for `<link rel="alternate">` whose `type` contains `rss`, `atom`, or `json`, resolving relative `href` against the page URL.
- [ ] **URL canonicalization & `feed://` scheme**: `CanonicalURL` (`core/rss_model.go:518-555`, `TestCanonicalURL`) prepends `https://` if missing, converts `//` -> `https://`, lowercases scheme & host, strips `:80`/`:443`, strips trailing `/`, removes `utm_*`, `fbclid`, `gclid`, `msclkid`, and drops `#fragment`.
  - `normalizeRawURL` (`core/opml.go:172-187`) converts `feed:http://` -> `http://`, `feed:https://` -> `https://`, `feed://` -> `http://`.
  - **Android requirement**: Add RSS input MUST normalize `feed://`, `feed:http://`, and `feed:https://` via `normalizeRawURL` before `CanonicalURL`. (macOS `add_rss_dialog.go:209` currently passes input through unnormalized; this is a **mac-side follow-up fix**, not behavior to copy.)
- [x] **HTTP fetching & conditional requests**: `RSSFetcher.FetchFeed` (`core/rss_fetch.go:149-389`) uses timeout `25s`, max body `10MB`, concurrency `4`, up to `2` retries (`50ms * 2^attempt` backoff), `If-None-Match` (`ETag`), and `If-Modified-Since` (`Last-Modified`). Android `RssFetcher` / `RssRepository` fetches subscribed feeds from `rss.feeds` with `If-None-Match` / `If-Modified-Since`, 15s/20s timeouts, 10 MB body cap, 4-way concurrency, 15-minute resume-refresh gating, and a 200-article-per-feed local cache.
  - `304 Not Modified` resets `FailureCount = 0`, clears `LastError`, updates `LastFetchedAt`, and skips parsing/DB writes (`core/rss_fetch.go:207-214`, `TestFetch304NotModifiedNoParsing`).
- [x] **Supported formats**: macOS supports RSS, Atom, and JSON Feed (`gofeed.NewParser()`, `core/rss_fetch.go:227-228`, `TestFetchRSS20`, `TestFetchAtom`, `TestFetchJSONFeed`). Android v1 supports RSS 2.0, RSS 1.0/RDF, and Atom; JSON Feed is detected and surfaced as an unsupported format rather than parsed in v1.
- [ ] **Stable IDs & deduplication**:
  - `FeedID = "feed:" + sha256(CanonicalURL)[:8 bytes hex]` (`core/rss_model.go:577-580`).
  - `ArticleDeduplicationKey`: `TrimSpace(GUID)` -> `CanonicalURL(Link)` -> `TrimSpace(Title)` -> `"empty"` (`core/rss_model.go:584-598`, `TestArticleDeduplicationKey`).
  - `ArticleID = "art:" + feedID + ":" + sha256(dedupKey)[:8 bytes hex]` (`core/rss_model.go:602-605`, `TestFeedIDAndArticleIDDeterministic`).
  - `SaveRSSArticles` (`core/rss_store.go:294-339`) preserves `read`, `read_at`, `starred`, `starred_at` on conflict.
  - `CleanOldRSSArticles` (`core/rss_store.go:819-848`) purges cached bodies (never rows, read state, or starred articles) per feed: when a feed's read, unstarred cached count exceeds `500`, it purges only the oldest `count - 500` excess rows (by `published_at ASC, id ASC`) with `published_at < now - 30d`.
- [ ] **Failure visual marker**: `recordFeedFailure` increments `FailureCount`, sets `LastError`, `LastErrorAt`, `LastFetchedAt` (`core/rss_fetch.go:454-461`, `TestFetchFailureRecordsError`). Cleared on 2xx or 304. Sidebar shows an error indicator when `FailureCount > 0` with tooltip:
  - EN: `"Fetch failed (%d attempts): %s"` (or `LastError` for 1 failure) (`workspace_rss.go:135-137`)
  - 简体中文: `"抓取失败（连续失败 %d 次）：%s"` (`workspace_rss.go:130-132`)

### 4.2 Full-Text Extraction
- [ ] **macOS full-text queue behavior**: `rssFullTextFetcher` (`rss_fulltext.go:15-196`) runs with concurrency `3` (`rssFullTextWorkers = 3`), timeout `45s`, deduplicates `pending` (queued/in-flight) jobs, drops unstarted queued jobs via `keepOnly` when selection moves, and `ExtractFullText` (`core/rss_extract.go:370-420`) degrades to feed summary/snippet if extraction fails or extracted text has `< 100` runes (`MinFullTextLength = 100`, `core/rss_extract.go:24,387`, `TestExtractFullTextFailureDegradation`).
- [x] **Android: one-shot extraction from the reader**: `RssRepository.extractAndPersist` (`data/RssRepository.kt`) fetches the article's own link, runs the local Mercury-style extractor (`data/MercuryExtractor.kt`) and persists the sanitised fragment through `RssLocalStore.saveExtraction`, which keeps it beside - never inside - the cached feed record. The article screen's action shows exactly one of three states - fetching, failed with a retry, or fetched (the article then renders `renderedSource = "extracted"`); a failure persists nothing and the reader keeps the feed rendering, so the feed text is always the fallback. Extraction stays on the phone: the persisted extraction never enters `youtube-reader-sync.json`. `FullTextFetch.outcomePhase` (`data/ArticleContentState.kt`) is the single mapping from an attempt's outcome to its phase.
- [x] **Android: per-feed default-full-text switch**: `RssLocalStore.fullTextEnabled` / `setFullTextEnabled` store the choice per feed id in the local `rss_cache.json` (`feedPrefs`), defaulting to on for a feed that has never been configured. It is local-only state, like macOS `RSSFeed.FetchFullText` (`core/rss_model.go:56-69`): it is never written to `youtube-reader-sync.json` and it never moves `rss.feeds[].updatedAt`, so a toggle cannot republish or resurrect a subscription. The choice survives a restart (`RssFullTextTest.switchDefaultsOnAndSurvivesARestart`) and leaves the cached articles and their fetch stamp untouched (`RssFullTextTest.switchingFullTextLeavesCachedArticlesAndTheirFetchStampAlone`).
- [ ] **Android v1 / `v2` backlog**:
  - **Still deferred to `v2`**: The automatic background queue behind the macOS reader (`rss_fulltext.go` worker pool) and OPML import/export (`core/opml.go`, `app_rss.go:ImportRSSOPMLPaths`, `ExportRSSOPMLToFile`). Android extracts on the reader's explicit action; a feed with the switch on stores the preference for that action rather than starting hidden fetches.
  - **Android v1**: Renders the extracted fragment when one is stored, else the feed-provided `content_html` / `snippet` (plus `hero_image` and HTML rendering).

---

## 5. Read State & Smart Feeds

- [ ] **Local read records**:
  - Videos: `SyncState.MarkRead` writes `ReadStates[videoID][deviceID] = ReadRecord{VideoID, DeviceID, Read: true, UpdatedAt}` (`core/core.go:138-143,311-318`).
  - RSS: `Store.MarkRSSArticleRead` updates `rss_articles(read, read_at, updated_at)` and `rss_read_states(article_id, device_id, read, updated_at)` in one transaction; touching an article already in the target state preserves `read_at` (`core/rss_store.go:546-564`, `TestRSSMarkingAnArticleAlreadyInItsStateKeepsItsStamp`).
- [ ] **Read on any device = read everywhere**: `IsRead` returns `true` if any device record has `Read == true` (`core/core.go:302-309`, `core/rss_model.go:331-338`). `MergeSync` / `MergeRSSSync` applies monotonic absorption: `(rec.Read && !old.Read) || (rec.Read == old.Read && rec.UpdatedAt >= old.UpdatedAt)` (`core/core.go:233`, `core/rss_model.go:287`, `TestRSSSyncStateMonotonicReadAbsorption`).
- [ ] **Bulk read**: `MarkRSSArticlesRead` (`core/rss_store.go:699-737`, `TestRSSBulkMarkReadIsOneTransactionForTheLargestFeed`) + `MarkRSSReadScope` (`app.go:2109-2144`) executes in **one transaction** (chunked at `rssReadScopeChunk = 200` IDs), skips deleted feeds, returns exact count of rows whose `read` state actually flipped, and triggers **one** `reloadRSSCounts()` call after the transaction.
  - Scope rules (`RSSBulkReadScope`, `app.go:2055-2069`): feed -> `FeedIDs`; group -> `RSSGroupFeedIDs`; smart feeds (`Today`, `All Unread`, `Starred`) -> `ArticleIDs` of currently visible articles.
- [ ] **RSS Smart Feeds & Unread Counts**:
  - Bilingual labels (`workspace_rss.go:241-245`): `Smart Feeds` / `智能订阅`, `Today` / `今天`, `All Unread` / `全部未读`, `Starred` / `标星`.
  - **Today (`today`)**: Unread count and list include articles whose `PublishedAt` (RFC3339) falls in rolling 24h `[now - 24h, now]` (`app_rss.go:180-194`, `app.go:1733-1764`). Articles without a valid `PublishedAt` are excluded.
  - **All Unread (`all`)**: Count is `RSSTotalUnreadCount` across all non-deleted feeds (`core/rss_store.go:786-794`). List freezes unread membership on view entry (`rssUnreadMembership`, `app.go:1789-1819`) so marking an article read while reading does not immediately remove its row until navigating away.
  - **Starred (`starred`)**: Sidebar badge shows `RSSStarredTotal` (all starred articles in non-deleted feeds, `core/rss_store.go:797-805`, `workspace_rss.go:270`); column header unread count shows `art.Starred && !art.Read` (`workspace.go:619-627`).
- [ ] **Android delta**: Identical Smart Feed definitions, count queries, and single-transaction bulk read.
- [x] **Android: smart feed capsules, bulk read, favicons, AI summary & bilingual translation (phase two)**: `RssScreen` renders top filter capsules (All / Today / Unread / Starred + RSS groups), article excerpts, unread dots, discovered site favicons with deterministic 8-color/5-shape geometric fallbacks (`FaviconFetcher`, `FeedIcon`), and 72dp article thumbnails with feed-icon fallback. `ArticleDetailScreen` orders the header as feed icon → feed name → author → relative time, triggers a collapsible AI summary card (`AiSummaryCard`) on article open with permanent device-local caching (`AiCacheStore`) until purge and a Regenerate button, renders WebView-native CSS justified prose (`ArticleTemplate`, `ReadingWidth`: Narrow/Medium/Wide + 12–26sp font size), and supports Original / Bilingual / Translation modes with OpenCode Go and DeepSeek (`AiClient`, `AiSettingsStore`), each provider offering a model selector fed by its OpenAI-compatible `/models` endpoint (OpenCode Go `/openai/v1/models`, DeepSeek `/models`) once its key is saved, with loading, failure-with-Retry, empty-list and no-key states; the selected model is used for every chat request and falls back to the provider default, and both keys and selected models are kept strictly local and never written to `youtube-reader-sync.json`, rate-limiting automatic list-title translation to the 25 newest unread articles.
- [x] **RSS cross-device read sync (macOS contract landed)**: `rss.readStates` in `youtube-reader-sync.json` carries `articleID -> deviceID -> {read, updatedAt}`. `SyncState.MarkRSSReads` records this device's read in memory and `SaveSync` writes it out on the existing save path; `MergeSync` / `MergeRSSSync` union by stable article id with monotonic absorption; `ReloadRSS` applies the merged reads to SQLite and the article column. Android reads and writes the same shape (§9.1).

---

## 6. Groups & Sorting

- [ ] **Single group membership**: A YouTube channel or RSS feed belongs to at most 1 group (`GroupIDs` length 0 or 1). `MoveChannelToGroup` (`app.go:587-734`) and `MoveRSSFeedToGroup` (`app_rss.go:561-621`) remove the source from all other groups and update both the source's `GroupIDs` and the group's `ChannelIDs`/`FeedIDs`.
- [ ] **Case-insensitive title sorting**: `ChannelSortKey(title, id)` lowercases trimmed title (falling back to lowercased `id` if blank), leaving CJK/symbols in Unicode code-point order, breaking ties by raw `id` (`core/order.go:20-59`, `TestSortChannelIDsOrdersTitlesCaseInsensitively`). `SortAllGroupChannels()` runs on load without bumping `UpdatedAt` (`core/order.go:64-85`, `app.go:419`). Unordered RSS feeds sort by `strings.ToLower(DisplayName())` (`app_rss.go:73-75`).
- [ ] **New group duplicate naming**:
  - **Unified rule (YouTube & RSS)**: Both workspaces enforce case-insensitive unique group names using the `" 2"`, `" 3"` suffix rule (`"<name> <n>"`, matching `uniqueRSSGroupName`, `app_rss.go:251-274`).
  - **macOS divergence (do not copy)**: macOS YouTube `CreateGroup` (`app.go:739-767`) currently allows duplicate group names via random `NewGroupID()`; this is a **mac-side follow-up fix**, not behavior to copy.
- [ ] **Drag-and-drop move/reorder drop rules (macOS)**:
  - Group drag: midpoint check (`y >= H/2` -> `index + 1`, else `index`; no-op if `to == from || to == from+1`) (`sidebar.go:645-735`, `workspace_rss.go:822-887`).
  - Channel/feed drop onto group -> moves into group; drop onto ungrouped area -> ungroups (`""`); RSS feed-on-feed drop -> inserts before target (`workspace_rss.go:776-816`).
- [ ] **Order persistence**:
  - YouTube `GroupOrder` is local-only in `Settings.GroupOrder` (`app.go:464-472`); groups not in `GroupOrder` (e.g., synced from another device) append at end sorted by `Name`, then `ID` (`app.go:431-453`).
  - RSS `RSSGroupOrder` and `RSSUngroupedOrder` are local-only in `Settings`, plus `rss_groups.sort_order` in SQLite (`app_rss.go:406-417,644-650`, `core/rss_store.go:254-268`).
- [ ] **Android delta**: Phone UI replaces pointer drag-and-drop with touch long-press drag reorder and a "Move to Group" bottom sheet/menu, preserving the same single-group membership, sorting, and order persistence rules.
- [x] **Android: single-group membership from the source sheet**: A feed moves into at most one group through the sheet's group menu, which removes it from its previous group and adds it to the chosen one by publishing both `rss.groups` records.
- [x] **Android: WeRead four tabs and one-time font folder authorization (phase four)**: `WereadScreen` ports the macOS Today / Review / Shelf with book detail / Stats pages (reading duration, daily reading bars, top books, category preference, highlights, thoughts, reviews, popular highlights, local notes) using the web-cookie sync endpoints, local cache and non-backed-up cookie storage; expired cookies prompt for a fresh cookie while keeping the cached shelf. `SettingsScreen` asks for the font folder once through the system folder picker, keeps the persisted folder grant for rescans, copies `.ttf`/`.otf` files into app storage and feeds the same reading-font injection as the bundled Geist default.

---

## 7. Favorites

- [ ] **Stable ID merge**: `SyncState.Favorites` is keyed by `videoID`. `MergeSync` keeps the record with higher `UpdatedAt` (`core/core.go:222-226`, `TestSyncMerge`). `SetFavorite` preserves the original `FavoritedAt` when already favorited (`core/core.go:320-335`, `TestFavoritePreservesTime`).
- [ ] **Backup export & restore**:
  - `ExportFavorites` (`app.go:1262-1294`) writes `favoritesBackup{schemaVersion: 1, exportedAt, favorites: [...]}` sorted by `favoritedAt DESC, videoID ASC` via atomic write.
  - `ApplyFavoritesBackup` (`app.go:1327-1372`) validates `schemaVersion == 1`, non-nil `favorites`, and unique non-empty `videoID`; merges into `SyncState.Favorites`, skipping entries where `existing.UpdatedAt > backup.UpdatedAt` and preserving `existing.FavoritedAt` if non-zero (falling back to `favoriteTime` RFC3339 or `now`).
- [ ] **Permanent retention on unsubscribe**: `UnsubscribeChannel` (`app.go:884-983`) collects all favorited `videoID`s for the channel and passes them as `keepVideoIDs` to `Store.DeleteChannel` (`core/store.go:314-338`), deleting the channel and non-favorited videos while permanently keeping favorited videos in SQLite and `SyncState.Favorites`. Similarly, hard-deleting an RSS feed preserves `starred = 1` articles (`core/rss_store.go:149`).
- [ ] **Android delta**: Same `Favorites` map, merge semantics, and unsubscribe retention. Backup export/import uses Android SAF document picker if exposed.

---

## 8. Notifications

- [ ] **Per-channel opt-in (default off)**: `Settings.NotificationIDs` defaults to `[]` (`app.go:255`). `notificationEnabled(settings, id)` returns `true` only if `id` is in `NotificationIDs` (`core/refresh.go:315-322`).
- [ ] **One notification per enabled channel per refresh**: `RefreshYoutube` produces at most one `NotificationPlan{ChannelID, ChannelName, Count, NewestTitle}` per enabled channel when `newCount > 0` (`core/refresh.go:162-167`, `main.go:411-427`).
- [ ] **Definition of "new"**: A video is new iff `!existingIDs[v.ID] && !notifiedIDs[v.ID] && !state.IsRead(v.ID)` — never stored in SQLite, never recorded in `notified`, and never marked read (`core/refresh.go:150-159`, `TestRefreshDoesNotNotifyReadVideos`).
- [ ] **Announced record retention**: `notified` table (`core/store.go:45,244-256,283-292`) retains announced `videoID`s for `45 * 24h` (`notifiedVideoRetention`, `core/refresh.go:34`), exceeding the 30-day upload window so retention-evicted videos are never re-announced (`TestRefreshDoesNotRenotifyRetentionDroppedVideos`). Older DBs without `notified` seed it from existing `videos` on first open (`core/store.go:35,83-88`, `TestOpenStoreSeedsAnnouncedVideosFromAnOlderStore`).
- [ ] **Click routing ID**: `ChannelNotificationID(channelID) = "ytreader-channel-" + channelID` (`core/notification.go:8-26`, `TestChannelNotificationIDRoundTrip`).
- [ ] **Android delta**: `NotificationIDs` is local-only (not synced). Android v1 implements periodic background refresh via `WorkManager` (subject to Android's system minimum 15-minute periodic interval), including `NotificationChannel` setup, runtime `POST_NOTIFICATIONS` permission (API 33+), and deep-linking to the channel on notification tap.

---

## 9. Sync Contract (`youtube-reader-sync.json`)

### 9.1 Schema & Non-Synced State
- [ ] **`SyncState` JSON schema** (`core/core.go:21-57,131-156`):
  ```json
  {
    "schemaVersion": 1,
    "deviceID": "<string>",
    "updatedAt": 0,
    "groups": {
      "<groupID>": { "id": "", "name": "", "channelIDs": [""], "updatedAt": 0 }
    },
    "channels": {
      "<channelID>": { "id": "", "title": "", "groupIDs": [""], "avatarURL": "", "uploadedAt": "", "updatedAt": 0 }
    },
    "readStates": {
      "<videoID>": {
        "<deviceID>": { "videoID": "", "deviceID": "", "read": true, "updatedAt": 0 }
      }
    },
    "favorites": {
      "<videoID>": { "videoID": "", "favoritedAt": 0, "video": { "...Video..." }, "updatedAt": 0 }
    },
    "rss": {
      "schemaVersion": 1,
      "deviceId": "<string>",
      "updatedAt": 0,
      "feeds": {
        "<feedID>": { "id": "", "title": "", "feedUrl": "", "updatedAt": 0, "deleted": false, "deletedAt": 0 }
      },
      "readStates": {
        "<articleID>": {
          "<deviceID>": { "read": true, "updatedAt": 0 }
        }
      },
      "favorites": {
        "<articleID>": {
          "articleId": "", "favoritedAt": 0, "updatedAt": 0,
          "deleted": false, "deletedAt": 0
        }
      }
    }
  }
  ```
- [x] **RSS read records in `youtube-reader-sync.json`**: The `rss` object is optional for compatibility with files written by older builds; a file without it loads with an empty read vector. Its `readStates` map is keyed first by the stable RSS article id (`art:feed:...`) and then by a stable device id. A record holds only `read` and `updatedAt`; article and device ids are the map keys. On save, macOS unconditionally unions the loaded file's `rss.readStates` into the state, independently of the timestamp gate, and `MergeSync(current, a.Sync)` runs when the file's `UpdatedAt` is newer than the in-memory state; the merged reads are then applied to SQLite before `UpdatedAt` is bumped and the file written. Android can rely on this: read records from any device are absorbed monotonically and carried forward on every save. `rss.deviceId` names the device that last wrote the merged payload and always equals the top-level `deviceID`, so a device attributes the reads it makes to itself even when the file it loaded was written elsewhere. Only `read: true` is ever a valid synced write: unread is never written, so no device can take a read back. The same object is written by macOS and must be read and written unchanged by Android.
  - **Ordering note**: The macOS contract has landed; Android RSS-sync items (reading/merging/writing `rss.readStates`) can use this shape now.
- [x] **RSS subscription list in `youtube-reader-sync.json` (macOS contract landed)**: `rss.feeds` is the published subscription list a peer client fetches the feeds from itself. One record per subscription, keyed by the stable feed id (`feed:...`, §4.1), holding `id`, `title` (the title the reader shows: the user's custom name when set, else the feed's own title, else the feed URL), `feedUrl`, `updatedAt` and - for an unsubscribe - `deleted: true` with `deletedAt`. The section appears only once a device publishes a list, so a reader must treat a missing `feeds` as empty. Nothing else is published: the HTTP validators (`etag`, `lastModified`), `lastFetchedAt`, `failureCount`, `lastError`, `avatarUrl`, `siteUrl`, `groupIds` and `refreshIntervalMins` are the fetching device's own state and stay out of the file.
  - **Publish**: `App.SaveSync` publishes this device's list on every save (`app.go:1112`, `app_rss.go:1094`, `core/rss_model.go:473`), reading every `rss_feeds` row - live or tombstoned - so `updatedAt` is the stamp the store already keeps for that feed, never the save's own time. A launch of an install whose feeds predate the list publishes it once (`App.PublishRSSSubscriptions`, `app_rss.go:1114`), and every main-thread completion that changes a published field publishes at once (`publishSubscriptionChange`): a subscribe/unsubscribe (`app_rss.go:477`, `app_rss.go:555`), a rename (`app_rss.go:507`), an OPML import (`workspace_rss.go:1030`), and a fetch that learned a feed's title (`workspace_rss.go:619`, `workspace_rss.go:1069`, `add_rss_dialog.go:327`). Publishing is a union that reports whether anything changed, so these completions write the file only when the list really moved.
  - **Union, never replace**: publishing only adds a record or supersedes an older one, so a feed the peer published stays in the file even when this device does not subscribe it. A save also unconditionally unions the file's whole `rss.feeds` into the state (`SyncState.MergeRSSFeeds`, `core/core.go:268`), so the saved list is the union of both devices' lists regardless of the payload's `updatedAt`.
  - **Unsubscribe resolution (unsubscribe wins over any older copy)**: per feed the record with the newer `updatedAt` wins (`core/rss_model.go:460`); on an equal stamp the tombstone wins. Because the stamp is the feed's own last change, only a change to a published field moves it: a refresh that publishes nothing new does not (`core/rss_fetch.go:265`, `TestFetchKeepsTheFeedStampWhenNothingTheRecordPublishesChanged`), and neither does a local-only change such as moving the feed into a folder, deleting a folder, or toggling its automatic full-text switch (`TestSyncFeedStampIgnoresLocalOnlyChanges`). So a device that merely republishes an unchanged list - or a stale copy of the file a cloud folder puts back - can never revive a feed another device unsubscribed (`TestSyncSaveKeepsALocalUnsubscribeOverAStalePeerCopy`). A genuinely newer record wins, so subscribing again is expressible by subscribing again.
  - **The store's stamp only moves forward**: `SaveRSSFeed`'s upsert keeps `updated_at=MAX(rss_feeds.updated_at, excluded.updated_at)` (`core/rss_store.go:45`, `TestSaveRSSFeedKeepsTheFeedStampMovingForward`), so a save whose row was read before a rename or an unsubscribe cannot hand the older stamp back and leave that change - or the tombstone - unable to win the file's ordering. `Store.DeleteRSSFeed` stamps its own tombstone, and every subscribe path stamps the revival it saves (`App.SubscribeRSSFeed`, the OPML import), so both always move forward.
  - **A fetch cannot undo a newer reader change**: a refresh holds the copy of the row it loaded before the request, so `Store.SaveRSSFeedFetchState` (`core/rss_store.go:62`, `TestFetchKeepsWhatTheReaderChangedWhileItWasRunning`) writes only what a fetch owns - the learned title, site and avatar URLs, the HTTP validators and its own fetch bookkeeping - and leaves the reader's grouping, automatic full-text choice and custom title at their stored values. The OPML import holds a copy the same way, so `addRSSFeedToGroups` re-reads the row before filing the feed under the OPML's folders: a folder move or a rename the reader made while the import ran survives, and the feed's group ids still agree with the folders' membership (`TestRSSOPMLImportKeepsChangesMadeWhileItRuns`). `SaveRSSFeed` itself writes the row it is given, so its callers save a row they read just before the change (`TestSaveRSSFeedAppliesARowReadBeforeATitleFlush`).
  - **Android delta**: Android publishes and merges `rss.feeds` by the same rules: union by feed id, resolve per record by the record's own `updatedAt` with the tombstone winning ties, keep `updatedAt` at the feed's last subscription change rather than the save time, never move that stamp backwards when a fetch saves a row it loaded earlier, and fetch only the live records. Reading a peer's list never subscribes a feed the user did not add, and never deletes a local subscription.
- [x] **Read Later items and highlights in `youtube-reader-sync.json`**: `readLater` is an optional section with `schemaVersion: 1`, `updatedAt`, `items` (keyed by `later:<sha256(canonicalURL)[:16]>`) and `highlights` (keyed by `hl:<sha256(itemID|block:start-end...)[:16]>`). Items carry `url`, `title`, `source` (`raindrop`, `rss` or `manual`), optional `sourceRef`, `starred`, `starredAt`, `createdAt`, `updatedAt`, and `deleted`/`deletedAt` tombstones. Highlights carry `itemId`, normalized `ranges` with block index plus Unicode rune offsets, optional `quote` and `color`, timestamps and tombstones. A record wins by newer `updatedAt`, with a tombstone winning equal stamps; an older peer copy never revives a deleted item or highlight. Full page bodies, extracted HTML and highlight notes stay local-only in the app cache (`read_later_cache.json`) and never enter the sync file. A file without `readLater` loads as empty.
  - **Android delta**: `SyncFile` reads, merges and publishes `readLater` with the same LWW/tombstone rules; the pending-write journal carries Read Later metadata and highlight changes alongside read state and RSS records. Manual links, RSS articles sent to Read Later, Raindrop CSV/Netscape HTML imports and highlight create/edit/delete all go through the same serialized write cycle.
- [x] **RSS article stars in `youtube-reader-sync.json`**: `rss.favorites` is keyed by the stable article id and holds `articleId`, `favoritedAt`, `updatedAt`, and a `deleted`/`deletedAt` tombstone for an unstar. An article is starred only when its latest record is live. Both clients write a star at the moment the reader changes it, and an older file without the section loads as no stars. Merging resolves each record by its own stamp with the tombstone winning a tie, so neither a stale live copy nor a same-time republish can revive an unstarred article. The macOS client also publishes stars that predate the section on launch, at the times its local store already holds.
  - **Android delta**: `SyncFile.markArticleStarred` writes the same record shape; `SyncSnapshot.starredArticleIds` exposes the live stars to the RSS page. Star changes join the serialized pending-write journal, so a failed SAF write is retried against a freshly merged file rather than dropped.
- [x] **Android subscription publishing**: `SyncRepository.subscribeFeed` and `unsubscribeFeed` publish `rss.feeds` records with the feed id derived by `RssIdentity.feedId`, matching the macOS hash. Publishing is a union: a peer's newer record and a same-stamp tombstone are never replaced. Merging resolves per record by `updatedAt` with the tombstone winning a tie; a tombstone hides the feed from the visible list without deleting another device's subscription. Every star and subscription write uses the same in-process `Mutex` and pending journal as read-state writes, so a failed write leaves the change queued for a fresh read-merge-write cycle.
  - `rss.groups` and `rss.notes` are not written by macOS v1 and stay reserved: a reader must tolerate their absence and must not treat an unknown section as a change.
- [ ] **Never synced**:
  - Local SQLite database (`videos.sqlite`: `videos`, `notified`, `next_page_token`, `queue`, `rss_articles` content/bodies, `rss_notes`).
  - `settings.json` (`apiKey`, `refreshMinutes`, `syncPath`, `backupPath`, `showShorts`, `notificationChannelIDs`, `lastRefresh`, `recentFailures`, `quotaPausedUntil`, `lastHandoffID`, `groupOrder`, `rssGroupOrder`, `rssUngroupedOrder`, `expandedGroups`, `rssExpandedGroups`, `lastSelectedDestination`, `activeWorkspace`, `workspaceOrder`, and all window/pane dimensions).

### 9.2 Read-Modify-Write, IDs, Atomicity & Conflict Merge (macOS)
- [ ] **Read-modify-write**: `SaveSync` (`app.go:1107-1135`) publishes this device's RSS subscription list, then loads `LoadSyncWithConflicts(syncPath, deviceID)` first; its `rss.readStates` and `rss.feeds` are unioned into the state on every save, independently of the timestamp gate, and `MergeSync(current, a.Sync)` runs when `current.UpdatedAt > a.Sync.UpdatedAt`; the merged reads are then applied to SQLite before `UpdatedAt` is bumped and the file written.
- [ ] **Stable IDs**: `StableDeviceID` (`sha256(hostname + "|" + USER)[:8]` on macOS, `core/core.go:737-741`), `NewGroupID` (`"group-" + 4 random bytes`, `core/core.go:456-464`), `StableGroupID` (FNV-64a for OPML, `core/core.go:444-448`), YouTube `Channel.ID` & `Video.ID`.
- [ ] **Atomic write**: `SaveSyncAtomic` (`core/core.go:777-820`) writes to a temp file in the same directory -> `chmod 0600` -> `tmp.Sync()` -> `tmp.Close()` -> `os.Rename(tmp, path)` -> `dir.Sync()`.
- [ ] **Conflict file merge**: `LoadSyncWithConflicts` (`core/core.go:822-853`, `TestSyncAtomicAndConflictMerge`) globs `youtube-reader-sync.json`, `*.sync-conflict-*`, and `base~*.json`, unmarshals valid payloads, normalizes maps, and merges via `MergeSync` (LWW by `UpdatedAt` for `groups`, `channels`, `favorites`; monotonic read absorption for `readStates` and `rss.readStates`). `CleanupSyncConflicts` removes `sync-conflict` files after load (`app.go:303`, `core/core.go:855-862`).
- [ ] **`flock` scope**: `AcquireLock` / `TryLockDir` (`core/core.go:748-775`, `core/flock_darwin.go:11-39`) locks `.youtube-reader.lock` in `YouTubeReaderLocalLock` — **strictly local** to processes on the same macOS host (app vs helper); it does not coordinate across devices or cloud/Syncthing folders.

### 9.3 Android SAF Guarantees & Required Safeguards
Because Android accesses `youtube-reader-sync.json` inside a user-authorized **Storage Access Framework (SAF)** directory (`ACTION_OPEN_DOCUMENT_TREE` + `takePersistableUriPermission`):
- [ ] **What degrades under SAF**:
  1. **No cross-process `flock`**: SAF `DocumentFile` / `ContentResolver` provides no advisory file locking across apps (e.g., Syncthing) or background services.
  2. **No atomic `rename` + `fsync(dir)`**: `ContentResolver.openOutputStream(uri, "wt")` truncates in place, and SAF `DocumentFile` lacks POSIX atomic temp-file-rename-over-target semantics.
  3. **Slower directory enumeration**: Listing `youtube-reader-sync.json`, `*.sync-conflict-*`, and `base~*.json` requires scanning `DocumentFile.listFiles()`.
- [ ] **What Android MUST do**:
  1. **Single-writer in-process serialization**: Serialize all sync read-modify-write cycles behind an in-process `Mutex` / single-threaded dispatcher.
  2. **Never overwrite blindly**: Before every write, read `youtube-reader-sync.json`, all `*.sync-conflict-*`, and all `base~*.json` from the SAF directory, and merge with in-memory/local state via `MergeSync` before writing, including `rss.feeds` and `rss.readStates`.
  3. **Write-failure recovery**: If writing to SAF fails (transient provider error, permission revoked, or concurrent Syncthing edit), **re-read** the full SAF state, re-merge with local pending changes, and retain the dirty flag for retry — never discard local mutations or overwrite remote changes.
  4. **Conflict file cleanup**: Merge `*.sync-conflict-*` on every load and write cycle, and delete conflict files **only after** the merged `youtube-reader-sync.json` write succeeds.
  5. **Persistent Android `deviceID`**: Generate a stable random/installation `deviceID` once and store it locally (e.g., DataStore) for `ReadRecord` attribution.

---

## 10. v1 Scope & Exclusions

Explicitly **excluded** from Android v1 (phone form factor):
- **`WeChat Notes` (`wechat_notes`) workspace**: A placeholder destination on Android until its own phase; `Read Later` is implemented with the sync and highlight rules in §9.1.
- **Tablets, foldables, Android Auto, Wear OS, Android TV**: v1 targets phone layout and navigation only.
- **Menu bar, global/keyboard shortcuts**: Desktop-only input & chrome (`rss_shortcuts.go`, `toolbar.go`).
- **Login-item background helper (`ytreader-helper`)**: macOS-specific LaunchAgent/helper binary (`helper_install.go`); Android v1 uses `WorkManager` periodic background refresh (15-minute system minimum interval) instead.
- **Window geometry & desktop pane persistence**: `WindowWidth/Height/X/Y`, `SidebarWidth`, `DetailsWidth`, `RSSListWidth`, `MaxGridColumns` (`core/core.go:77-89,119`) do not apply to single-window phone UI.
- **RSS automatic full-text queue & OPML import/export**: Deferred to `v2` (see §4.2). On reader full-text and the per-feed switch, see §4.2.
