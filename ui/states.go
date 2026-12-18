package ui

import (
	"strings"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
)

// The shared empty, loading, error, and offline states. One pane decides its
// state from PaneInput alone, so the tests drive every state without a window,
// and every surface draws the copy this file defines.
//
// The rules the components keep:
//   - An empty pane is a 32 pt SF Symbol, a 15 pt Semibold title, one 13 pt
//     secondary sentence, and one 28 pt primary action. The quiet channel
//     pane (a channel with no recent uploads) replaces the symbol with one
//     light or dark illustration card holding the same title, sentence and
//     backfill action; every other state stays symbol-only.
//   - A sidebar with no channels says "No channels yet" and offers "Add
//     channel..."; it is never blank. The detail pane is absent until a video
//     is selected, so it never shows a blank or fallback column.
//   - The content pane's first load is a skeleton of 12 neutral cards. The
//     toolbar's refresh control holds the pane's only spinner, so a load never
//     moves its progress indicator and never shows two.
//   - Activity is determinate only with real progress. A refresh reports none,
//     so every activity sign is an unlabeled spinner rather than an invented
//     percentage.
//   - An error says what failed, why when known, and the next action, inside
//     the affected pane, with Retry. Only a critical or irreversible failure
//     (a quota pause) uses an alert.
//   - Offline keeps cached content visible and disables refresh with the "You
//     are offline" tooltip; the status surface keeps its own Retry.
//   - Nothing here animates, so Reduce Motion changes nothing: a skeleton is a
//     rest, not a pulse.

// SkeletonCards is the number of neutral cards the first load shows. The
// board's count is 12, enough to fill the grid at the default window without
// promising how many videos will arrive.
const SkeletonCards = 12

// PaneState is what the content pane shows.
type PaneState uint8

const (
	// PaneContent shows the grid, cached or fresh.
	PaneContent PaneState = iota
	// PaneLoading shows the initial-load skeleton: a refresh is running and
	// the library has no videos to keep on screen.
	PaneLoading
	// PaneOffline shows the offline state: there is no cached video to keep
	// visible, so the pane names the reason instead of an empty library.
	PaneOffline
	// PaneError shows the last refresh's failure inside the pane, because
	// there is no cached content for the status surface to sit behind.
	PaneError
	// PaneEmpty shows the pane's empty state for its destination.
	PaneEmpty
)

// PaneInput is everything the content pane's state depends on. The window
// fills it from the app, and the tests fill it directly, so a state that
// cannot be reached through the app cannot be shipped by accident.
type PaneInput struct {
	HasAPIKey    bool // a YouTube Data API key is stored
	ChannelCount int  // channels in the synced subscription list
	// LibraryVideos is how many videos the library holds at all, before the
	// destination and the filter bar. Zero is what lets an empty pane explain
	// offline or a failed refresh; when the library has videos, an empty
	// destination is simply empty and its own state explains it.
	LibraryVideos int
	// DestinationVideos is how many videos the selected destination holds
	// before the filter bar: All videos, Favorites, a group, or a channel.
	DestinationVideos int
	// VisibleVideos is how many videos the filter bar leaves.
	VisibleVideos int
	Refreshing    bool // a refresh is in flight
	Online        bool // macOS reports a usable network
	// Failure is the newest recorded refresh failure, empty when the last
	// refresh did not fail. The pane reads it for the cause and the reason it
	// shows; the reason is redacted at display time.
	Failure string
	// Selected is the destination: "all", "favorites", "group:<id>", or
	// "channel:<id>".
	Selected string
	// The filter bar, applied within the destination.
	Search        string
	ChannelFilter string
	UnreadOnly    bool
}

// FiltersActive reports whether the filter bar hides anything.
func (in PaneInput) FiltersActive() bool {
	return in.Search != "" || in.ChannelFilter != "" || in.UnreadOnly
}

// ContentPaneState is the pane's one state decision. Cached content always
// wins over a refresh, a failure, or offline, so nothing reloads a pane that
// already has something to show: that activity belongs to the toolbar control
// and the status surface. A refresh with an empty library shows the skeleton,
// even while offline, because the attempt the user just started is the one the
// pane reports. A destination whose videos the filter bar hides is empty in
// its own right, so offline and a failed refresh do not replace it: the
// library still has cached content, and only the pane's destinations with
// nothing cached at all get those two states.
func ContentPaneState(in PaneInput) PaneState {
	switch {
	case !in.HasAPIKey, in.ChannelCount == 0:
		return PaneEmpty
	case in.Refreshing && in.LibraryVideos == 0:
		return PaneLoading
	case in.VisibleVideos > 0:
		return PaneContent
	case in.DestinationVideos > 0:
		return PaneEmpty
	case in.LibraryVideos == 0 && !in.Online:
		return PaneOffline
	case in.LibraryVideos == 0 && in.Failure != "":
		return PaneError
	default:
		return PaneEmpty
	}
}

// EmptyVariant names the empty state a pane shows, so the copy fits the
// situation instead of repeating one sentence everywhere.
type EmptyVariant uint8

const (
	// EmptySetup is the first launch: no API key yet.
	EmptySetup EmptyVariant = iota
	// EmptyImportChannels is a key with no subscriptions imported.
	EmptyImportChannels
	// EmptyNoVideos is a destination with no videos and no filter hiding any.
	EmptyNoVideos
	// EmptyChannel is one channel with no videos in the retained window.
	EmptyChannel
	// EmptyFavorites is Favorites with nothing favorited.
	EmptyFavorites
	// EmptyFiltered is a destination with videos that the filter bar hides.
	EmptyFiltered
)

// EmptyVariantFor picks the empty state the pane's situation calls for.
func EmptyVariantFor(in PaneInput) EmptyVariant {
	switch {
	case !in.HasAPIKey:
		return EmptySetup
	case in.ChannelCount == 0:
		return EmptyImportChannels
	case in.DestinationVideos == 0 && in.Selected == "favorites":
		return EmptyFavorites
	case in.DestinationVideos == 0 && strings.HasPrefix(in.Selected, "channel:"):
		return EmptyChannel
	case in.DestinationVideos == 0:
		return EmptyNoVideos
	case in.FiltersActive():
		return EmptyFiltered
	default:
		return EmptyNoVideos
	}
}

// EmptyStateCopy is one empty state's words. Symbol is the SF Symbol name a
// symbol-only state draws at 32 pt (the quiet channel card draws its
// illustration instead); Action is the 28 pt primary button's label, or empty
// for a state that has no next step.
type EmptyStateCopy struct {
	Symbol   string
	Title    string
	Sentence string
	Action   string
}

// The empty states' copy. Each states the situation, says what to do next, and
// never blames the reader.
var (
	emptyCopySetup = EmptyStateCopy{
		Symbol:   "key.fill",
		Title:    "Set up YouTube Reader",
		Sentence: "Add a YouTube Data API key in Settings to start following channels.",
		Action:   "Open Settings…",
	}
	emptyCopyImportChannels = EmptyStateCopy{
		Symbol:   "tray.and.arrow.down",
		Title:    "Import your channels",
		Sentence: "Choose an OPML file from your Mac to import channel groups.",
		Action:   "Import OPML",
	}
	emptyCopyNoVideos = EmptyStateCopy{
		Symbol:   "play.rectangle",
		Title:    "No videos yet",
		Sentence: "Refresh to check your subscriptions for new videos.",
		Action:   "Refresh now",
	}
	emptyCopyFavorites = EmptyStateCopy{
		Symbol:   "star",
		Title:    "No favorites yet",
		Sentence: "Choose Favorite on a video to keep it here.",
		Action:   "Browse videos",
	}
	emptyCopyFiltered = EmptyStateCopy{
		Symbol:   "magnifyingglass",
		Title:    "No videos match your filters",
		Sentence: "Clear the search and filters to see every video here.",
		Action:   "Clear filters",
	}
)

// CopyForEmpty returns one empty state's words. The empty channel pane is the one
// state whose words depend on the reader's language and on how far the channel's
// history was read, so it reads ChannelEmptyCopy; the words here are that
// function's English answer for a channel whose history nobody has loaded yet.
func CopyForEmpty(v EmptyVariant) EmptyStateCopy {
	return CopyForEmptyIn("en", v)
}

// CopyForEmptyIn is CopyForEmpty in the reader's language. The empty channel
// state's words already follow the language through ChannelEmptyCopy.
func CopyForEmptyIn(locale string, v EmptyVariant) EmptyStateCopy {
	if !strings.HasPrefix(strings.ToLower(locale), "zh") {
		switch v {
		case EmptySetup:
			return emptyCopySetup
		case EmptyImportChannels:
			return emptyCopyImportChannels
		case EmptyChannel:
			return ChannelEmptyCopy("en", false)
		case EmptyFavorites:
			return emptyCopyFavorites
		case EmptyFiltered:
			return emptyCopyFiltered
		default:
			return emptyCopyNoVideos
		}
	}
	switch v {
	case EmptySetup:
		return EmptyStateCopy{Symbol: "key.fill", Title: "设置 YouTube Reader", Sentence: "在设置中添加 YouTube Data API 密钥，即可开始关注频道。", Action: "打开设置…"}
	case EmptyImportChannels:
		return EmptyStateCopy{Symbol: "tray.and.arrow.down", Title: "导入你的频道", Sentence: "选择 Mac 上的 OPML 文件，导入频道分组。", Action: "导入 OPML"}
	case EmptyChannel:
		return ChannelEmptyCopy(locale, false)
	case EmptyFavorites:
		return EmptyStateCopy{Symbol: "star", Title: "暂无收藏", Sentence: "在视频上点「收藏」，它就会留在这里。", Action: "浏览视频"}
	case EmptyFiltered:
		return EmptyStateCopy{Symbol: "magnifyingglass", Title: "没有符合筛选的视频", Sentence: "清除搜索与筛选，即可在这里看到全部视频。", Action: "清除筛选"}
	default:
		return EmptyStateCopy{Symbol: "play.rectangle", Title: "暂无视频", Sentence: "刷新以查看订阅的新视频。", Action: "立即刷新"}
	}
}

// LoadingCancelLabelIn is LoadingCancelLabel in the reader's language.
func LoadingCancelLabelIn(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "取消"
	}
	return LoadingCancelLabel
}

// OfflineTooltipIn is OfflineTooltip in the reader's language.
func OfflineTooltipIn(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "当前离线"
	}
	return OfflineTooltip
}

// EmptySidebarCopyIn is the sidebar empty state's words in the reader's
// language.
func EmptySidebarCopyIn(locale string) (title, sentence, action string) {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "暂无频道", "导入 OPML 文件，添加你关注的频道。", "添加频道…"
	}
	return EmptySidebarTitle, EmptySidebarSentence, EmptySidebarAction
}

// The sidebar's empty copy and the strings the loading and offline states
// share.
const (
	// EmptySidebarTitle heads the sidebar when no channel is imported.
	EmptySidebarTitle = "No channels yet"
	// EmptySidebarSentence says how channels get here.
	EmptySidebarSentence = "Import an OPML file to add the channels you follow."
	// EmptySidebarAction opens the OPML importer.
	EmptySidebarAction = "Add channel…"
	// LoadingCancelLabel ends a refresh that has nothing on screen yet.
	LoadingCancelLabel = "Cancel"
	// LoadingGridLabel names the skeleton for assistive technology. The cards
	// themselves are decoration: the toolbar control already says the refresh
	// is running, so a screen reader hears one group, not twelve placeholders.
	LoadingGridLabel = "Loading videos"
	// OfflineTitle heads the content pane when it has no cached video.
	OfflineTitle = "You are offline"
	// OfflineSentence explains what survives without a network.
	OfflineSentence = "Videos you loaded before stay available. Reconnect to refresh."
	// OfflineTooltip is the refresh control's reason while offline.
	OfflineTooltip = "You are offline"
	// OfflineActionLabel is the pane's retry face while offline. It stays
	// visible and disabled, so the way back is named even when it cannot run;
	// the status surface keeps the action that works.
	OfflineActionLabel = "Retry"
)

// ErrorCause is why a refresh failed, as far as the app can tell. The pane
// turns it into the sentence that says what to check, and the raw recorded
// message is shown beside it when it adds information.
type ErrorCause uint8

const (
	// CauseConnection is a transport failure or an unknown cause.
	CauseConnection ErrorCause = iota
	// CauseRejectedKey is the API rejecting the stored key.
	CauseRejectedKey
	// CauseQuota is the API quota that paused refreshes.
	CauseQuota
	// CauseQuotaExpired is the stored pause that has since ended, so Retry
	// can run and the copy must not tell the reader to wait.
	CauseQuotaExpired
)

// RefreshErrorCopy is the inline error's words: what failed, and the next
// action. The recorded reason travels separately, so the sentence stays short
// and never quotes a full request URL.
func RefreshErrorCopy(cause ErrorCause) (title, sentence string) {
	return RefreshErrorCopyIn("en", cause)
}

// RefreshErrorCopyIn is RefreshErrorCopy in the reader's language.
func RefreshErrorCopyIn(locale string, cause ErrorCause) (title, sentence string) {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		title = "无法刷新订阅"
		switch cause {
		case CauseRejectedKey:
			sentence = "YouTube API 拒绝了该密钥。请在设置中检查后重试。"
		case CauseQuota:
			sentence = "YouTube API 配额已用尽。暂停结束后再试。"
		case CauseQuotaExpired:
			sentence = "YouTube API 配额已用尽。重试以再次刷新。"
		default:
			sentence = "请检查网络连接，然后重试。"
		}
		return title, sentence
	}
	title = "Could not refresh subscriptions"
	switch cause {
	case CauseRejectedKey:
		sentence = "The YouTube API rejected the key. Check it in Settings, then try again."
	case CauseQuota:
		sentence = "YouTube API quota reached. Try again after the pause ends."
	case CauseQuotaExpired:
		sentence = "YouTube API quota reached. Retry to refresh again."
	default:
		sentence = "Check your connection, then try again."
	}
	return title, sentence
}

// StateCopy is every word this file draws. The tests walk it, so a new state
// cannot ship an em dash, a fake percentage, or an exclamation.
func StateCopy() []string {
	out := []string{
		EmptySidebarTitle, EmptySidebarSentence, EmptySidebarAction,
		LoadingCancelLabel,
		OfflineTitle, OfflineSentence, OfflineTooltip, OfflineActionLabel,
	}
	for _, v := range []EmptyVariant{EmptySetup, EmptyImportChannels, EmptyNoVideos, EmptyChannel, EmptyFavorites, EmptyFiltered} {
		c := CopyForEmpty(v)
		out = append(out, c.Title, c.Sentence, c.Action)
	}
	for _, cause := range []ErrorCause{CauseConnection, CauseRejectedKey, CauseQuota, CauseQuotaExpired} {
		title, sentence := RefreshErrorCopy(cause)
		out = append(out, title, sentence)
	}
	return out
}

// EmptySpec is one empty pane to draw. Copy carries the words, so a caller
// never retypes them; OnAction is the 28 pt primary action, or nil for a state
// that has no next step.
type EmptySpec struct {
	Key  string
	Copy EmptyStateCopy
	// Art picks an illustration card instead of the plain symbol pane;
	// EmptyArtNone keeps the symbol-only state.
	Art            EmptyArt
	ActionDisabled bool
	ActionTooltip  string
	// Reason is the failure the pane's own action reported, redacted and
	// empty when it adds nothing: the same note box the error state draws, so a
	// failed action is never silent.
	Reason   string
	OnAction func()
}

// EmptyArt names an empty state's illustration, if any.
type EmptyArt uint8

const (
	// EmptyArtNone is the plain symbol state.
	EmptyArtNone EmptyArt = iota
	// EmptyArtQuietChannel is the playful card for a channel with no recent
	// uploads: a small resting character and the backfill action below it.
	EmptyArtQuietChannel
)

// EmptyPane draws an empty state in the pane it belongs to: one symbol, one
// title, one sentence, one action, centered in a 320 pt measure. An Art state
// draws its illustration card instead.
func EmptyPane(c *ui.Context, tokens Tokens, spec EmptySpec) ui.Element {
	if spec.Art != EmptyArtNone {
		return emptyArtCard(c, tokens, spec)
	}
	return statePane(c, tokens, statePaneSpec{
		Key:            spec.Key,
		Symbol:         spec.Copy.Symbol,
		SymbolColor:    tokens.Muted,
		Title:          spec.Copy.Title,
		Sentence:       spec.Copy.Sentence,
		Reason:         spec.Reason,
		Action:         spec.Copy.Action,
		ActionDisabled: spec.ActionDisabled,
		ActionTooltip:  spec.ActionTooltip,
		OnAction:       spec.OnAction,
	})
}

// quietArtPalette is the light or dark ink set for the quiet channel card.
type quietArtPalette struct {
	card, border, ink, soft, surface ui.Color
	yellow, green, coral, blue, deep ui.Color
}

func quietArtColors(dark bool) quietArtPalette {
	if dark {
		return quietArtPalette{
			card: ui.Hex("#1c1b1a"), border: ui.Hex("#383431"), ink: ui.Hex("#ede7dc"),
			soft: ui.Hex("#a8a096"), surface: ui.Hex("#272421"),
			yellow: ui.Hex("#6e5a35"), green: ui.Hex("#3d5a46"), coral: ui.Hex("#a85e42"),
			blue: ui.Hex("#46617e"), deep: ui.Hex("#e9a178"),
		}
	}
	return quietArtPalette{
		card: ui.Hex("#f7f4ee"), border: ui.Hex("#e5ded2"), ink: ui.Hex("#3e3a35"),
		soft: ui.Hex("#8f877b"), surface: ui.Hex("#fffdf8"),
		yellow: ui.Hex("#f2c879"), green: ui.Hex("#bfd8c2"), coral: ui.Hex("#e9a178"),
		blue: ui.Hex("#9bb7d4"), deep: ui.Hex("#e9a178"),
	}
}

// emptyArtCard draws the quiet channel state as one rounded card: a resting
// character illustration, the title and sentence, the optional reason, and
// the same backfill action the plain pane offers.
func emptyArtCard(c *ui.Context, tokens Tokens, spec EmptySpec) ui.Element {
	pal := quietArtColors(tokens.Dark)
	pane := ui.Column(c).Grow(1).Center().AlignItems(ui.Center).Padding(Space(8)).Role(ui.RoleGroup).Label(spec.Copy.Title)
	pane.Children(func() {
		card := ui.Column(c).Key(spec.Key + "-card").Width(Space(90)).Shrink(0).AlignItems(ui.Center).
			Padding(Space(5)).Gap(Space(3)).Radius(RadiusWindow).Background(pal.card).Clip()
		card.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(r, pal.border, RadiusWindow, Hairline)
		})
		card.Children(func() {
			ui.Box(c).Key(spec.Key + "-art").Width(Space(80)).Height(Space(35)).Shrink(0).
				Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
				drawQuietChannelArt(p, r, pal)
			})
			EmptyTitle.Apply(ui.Text(c, spec.Copy.Title)).TextColor(tokens.Text).
				TextAlign(ui.Center).Wrap().Role(ui.RoleHeading).Level(2)
			EmptyBody.Apply(ui.Text(c, spec.Copy.Sentence)).TextColor(tokens.Muted).
				TextAlign(ui.Center).Wrap()
			if spec.Reason != "" {
				ui.Column(c).Padding(Space(2), Space(3)).Radius(RadiusNotice).
					Background(tokens.SurfaceAlt).Children(func() {
					Secondary.Apply(ui.Text(c, spec.Reason)).TextColor(tokens.Muted).
						MaxLines(3).Wrap()
				})
			}
			if spec.Copy.Action != "" {
				PaneAction(c, tokens, spec.Key+"-action", spec.Copy.Action, true, spec.ActionDisabled, spec.ActionTooltip, spec.OnAction)
			}
		})
	})
	return pane
}

// drawQuietChannelArt paints the resting character in r's coordinates. The
// illustration is sized for an 80 x 35 spacing step box (320 x 140 pt) and
// scales with the box it is given.
func drawQuietChannelArt(p *ui.Painter, r ui.Rect, pal quietArtPalette) {
	sx, sy := r.W/320, r.H/140
	x := func(v float32) float32 { return r.X + v*sx }
	y := func(v float32) float32 { return r.Y + v*sy }
	s := (sx + sy) / 2
	circle := func(cx, cy, rad float32, col ui.Color) {
		path := &ui.Path{}
		path.Circle(x(cx), y(cy), rad*s)
		p.FillPath(path, col)
	}
	stroke := func(path *ui.Path, width float32, col ui.Color) {
		path.Cap(ui.RoundCap).Join(ui.RoundJoin)
		p.StrokePath(path, width*s, col)
	}
	// Soft confetti behind the character.
	circle(66, 62, 34, pal.yellow.Alpha(0.55))
	circle(268, 42, 18, pal.green.Alpha(0.7))
	circle(288, 106, 8, pal.coral.Alpha(0.85))
	circle(46, 108, 6, pal.blue.Alpha(0.9))

	// Antenna above the head, with a coral dot.
	antenna := &ui.Path{}
	antenna.MoveTo(x(150), y(42)).LineTo(x(160), y(30)).LineTo(x(170), y(42))
	stroke(antenna, 3, pal.ink)
	circle(160, 28, 5, pal.deep)

	// Face: a rounded rectangle with a surface fill and ink outline.
	face := ui.Rect{X: x(124), Y: y(42), W: 72 * sx, H: 56 * sy}
	p.Fill(face, pal.surface, 14*s)
	p.Stroke(face, pal.ink, 14*s, 3*s)
	// Eyes, a small smile, and the frame's restful marks.
	circle(144, 66, 4.2, pal.ink)
	circle(176, 66, 4.2, pal.ink)
	smile := &ui.Path{}
	smile.MoveTo(x(150), y(78))
	smile.QuadTo(x(160), y(88), x(170), y(78))
	stroke(smile, 3, pal.ink)
	// Short side strokes and the little feet.
	leftArm := &ui.Path{}
	leftArm.MoveTo(x(106), y(74)).LineTo(x(120), y(68))
	stroke(leftArm, 3, pal.ink)
	rightArm := &ui.Path{}
	rightArm.MoveTo(x(200), y(68)).LineTo(x(214), y(74))
	stroke(rightArm, 3, pal.ink)
	leftFoot := &ui.Path{}
	leftFoot.MoveTo(x(114), y(42)).LineTo(x(106), y(32))
	stroke(leftFoot, 2.5, pal.ink)
	rightFoot := &ui.Path{}
	rightFoot.MoveTo(x(206), y(42)).LineTo(x(214), y(32))
	stroke(rightFoot, 2.5, pal.ink)
	// A sleepy closed mark under the face, echoing a resting upload window.
	bar := ui.Rect{X: x(150), Y: y(102), W: 20 * sx, H: 7 * sy}
	p.Fill(bar, pal.ink.Alpha(0.9), 3.5*s)
	// Ground shadow dots.
	circle(122, 126, 2.5, pal.soft.Alpha(0.5))
	circle(198, 126, 2.5, pal.soft.Alpha(0.5))
}

// OfflineSpec is the content pane's offline state.
type OfflineSpec struct {
	Key string
}

// OfflinePane explains an empty pane while offline. Cached content is kept by
// the callers that have it, so this state only appears when there is nothing
// to keep: the refresh face stays visible and disabled, with the reason, while
// the status surface holds the Retry that can run.
func OfflinePane(c *ui.Context, tokens Tokens, spec OfflineSpec) ui.Element {
	locale := c.Locale()
	title, sentence, action, tooltip := OfflineTitle, OfflineSentence, OfflineActionLabel, OfflineTooltip
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		title, sentence, action, tooltip = "当前离线", "先前加载的视频仍可查看。重新联网后即可刷新。", "重试", OfflineTooltipIn(locale)
	}
	return statePane(c, tokens, statePaneSpec{
		Key:            spec.Key,
		Symbol:         "wifi.slash",
		SymbolColor:    tokens.Warning,
		Title:          title,
		Sentence:       sentence,
		Action:         action,
		ActionDisabled: true,
		ActionTooltip:  tooltip,
	})
}

// ErrorSpec is an inline error in the pane it concerns.
type ErrorSpec struct {
	Key            string
	Cause          ErrorCause
	Reason         string // the recorded failure, redacted; empty when it adds nothing
	ActionDisabled bool
	ActionTooltip  string
	OnRetry        func()
}

// ErrorPane draws an error inline: the symbol and title say what failed, the
// sentence says what to do, the reason box shows the recorded failure when it
// helps, and Retry is the next action. It is a live region, so assistive
// technology reads it when it appears; it is not an alert dialog, because a
// refresh failure loses nothing.
func ErrorPane(c *ui.Context, tokens Tokens, spec ErrorSpec) ui.Element {
	locale := c.Locale()
	title, sentence := RefreshErrorCopyIn(locale, spec.Cause)
	action := "Retry"
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		action = "重试"
	}
	return statePane(c, tokens, statePaneSpec{
		Key:            spec.Key,
		Symbol:         "exclamationmark.triangle",
		SymbolColor:    tokens.Danger,
		Title:          title,
		Sentence:       sentence,
		Reason:         spec.Reason,
		Action:         action,
		ActionDisabled: spec.ActionDisabled,
		ActionTooltip:  spec.ActionTooltip,
		OnAction:       spec.OnRetry,
		Role:           ui.RoleAlert,
	})
}

// statePaneSpec is the one layout the empty, offline, and error states share.
type statePaneSpec struct {
	Key            string
	Symbol         string
	SymbolColor    ui.Color
	Title          string
	Sentence       string
	Reason         string
	Action         string
	ActionDisabled bool
	ActionTooltip  string
	OnAction       func()
	Role           ui.Role
}

// statePane centers a state in its pane: the symbol, the title, the sentence,
// the optional reason box, and the optional action, in a 320 pt measure so no
// sentence runs the width of the window.
func statePane(c *ui.Context, tokens Tokens, spec statePaneSpec) ui.Element {
	pane := ui.Column(c).Grow(1).Center().AlignItems(ui.Center).Padding(Space(8))
	if spec.Role != ui.RoleAuto {
		pane = pane.Role(spec.Role)
	}
	pane.Children(func() {
		ui.Column(c).Width(Space(80)).AlignItems(ui.Center).Gap(Space(3)).Children(func() {
			if spec.Symbol != "" {
				// The symbol is decoration: the title carries the state, so it
				// stays out of the accessible tree.
				sfsymbols.Symbol(c, spec.Symbol).Size(Space(8)).Color(spec.SymbolColor).Element.Role(ui.RoleNone)
			}
			if spec.Title != "" {
				EmptyTitle.Apply(ui.Text(c, spec.Title)).TextColor(tokens.Text).
					TextAlign(ui.Center).Wrap().Role(ui.RoleHeading).Level(2)
			}
			if spec.Sentence != "" {
				EmptyBody.Apply(ui.Text(c, spec.Sentence)).TextColor(tokens.Muted).
					TextAlign(ui.Center).Wrap()
			}
			if spec.Reason != "" {
				ui.Column(c).Padding(Space(2), Space(3)).Radius(RadiusNotice).
					Background(tokens.SurfaceAlt).Children(func() {
					Secondary.Apply(ui.Text(c, spec.Reason)).TextColor(tokens.Muted).
						MaxLines(3).Wrap()
				})
			}
			if spec.Action != "" {
				PaneAction(c, tokens, spec.Key+"-action", spec.Action, true, spec.ActionDisabled, spec.ActionTooltip, spec.OnAction)
			}
		})
	})
	return pane
}

// PaneAction is a 28 pt button drawn from the tokens: the accent fill for a
// pane's one primary action, a neutral face for a secondary one. It takes the
// keyboard focus with the shared 2 pt ring at 3 pt, and a disabled action
// keeps its label and tooltip so the reason it cannot run stays readable.
func PaneAction(c *ui.Context, tokens Tokens, key, label string, primary, disabled bool, tooltip string, onClick func()) ui.Element {
	state := Default
	if disabled {
		state = Disabled
	}
	face := tokens.Face(state, primary, false)
	el := ui.ButtonBase(c).Key(key).Height(Space(7)).Padding(0, Space(3)).
		Radius(RadiusControl).Border(Hairline, face.Border).
		Background(face.Background).TextColor(face.Text).Label(label).
		Transition(Fade).FocusRingColor(tokens.Focus).FocusRingOffset(FocusRingGap)
	if disabled {
		el = el.Disabled(true)
	} else {
		el = el.Cursor(ui.CursorPointer)
	}
	if tooltip != "" {
		el = el.Tooltip(tooltip)
	}
	el.Children(func() {
		text := Control
		if primary {
			text.Weight = Medium
		}
		text.Apply(ui.Text(c, label)).SingleLine()
	})
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if disabled {
			return
		}
		// The hover and press faces paint the button's hairline too, so the
		// face changes as one shape instead of leaving a 1 pt ring behind.
		hover := ui.Rect{X: r.X - Hairline, Y: r.Y - Hairline, W: r.W + 2*Hairline, H: r.H + 2*Hairline}
		switch {
		case el.Pressed():
			p.Fill(hover, tokens.Face(Active, primary, false).Background, RadiusControl)
		case el.Hovered():
			p.Fill(hover, tokens.Face(Hover, primary, false).Background, RadiusControl)
		}
	})
	if !disabled && el.Clicked() && onClick != nil {
		onClick()
	}
	return el
}

// SidebarEmpty fills the sidebar's channel section when no channel is
// imported: a 13 pt Semibold title, one 12 pt secondary sentence, and a 28 pt
// quiet "Add channel…" action, so the sidebar is never a blank column.
func SidebarEmpty(c *ui.Context, tokens Tokens, onAdd func()) ui.Element {
	title, sentence, actionLabel := EmptySidebarCopyIn(c.Locale())
	el := ui.Column(c).Padding(Space(2)).Gap(Space(1))
	el.Children(func() {
		SectionHeader.Apply(ui.Text(c, title)).TextColor(tokens.Text).SingleLine()
		Secondary.Apply(ui.Text(c, sentence)).TextColor(tokens.Muted).Wrap()
		add := ui.ButtonBase(c).Key("sidebar-add-channel").Height(SidebarRowHeight).
			FillWidth().Gap(Space(2)).Padding(0, Space(2)).Radius(RadiusControl).
			Background(tokens.Sidebar).TextColor(tokens.Accent).Label(actionLabel).
			Justify(ui.Start).Transition(Fade).FocusRingColor(tokens.Focus).
			FocusRingOffset(FocusRingGap).Cursor(ui.CursorPointer)
		add.Children(func() {
			sfsymbols.Symbol(c, "plus").Size(Space(4)).Color(tokens.Accent).Element.Role(ui.RoleNone)
			Control.Apply(ui.Text(c, actionLabel)).SingleLine()
		})
		add.Draw(func(p *ui.Painter, r ui.Rect) {
			switch {
			case add.Pressed():
				p.Fill(r, tokens.Face(Active, false, true).Background, RadiusControl)
			case add.Hovered():
				p.Fill(r, tokens.Face(Hover, false, true).Background, RadiusControl)
			}
		})
		if add.Clicked() && onAdd != nil {
			onAdd()
		}
	})
	return el
}

// SkeletonSpec is the skeleton grid's geometry. The caller passes the same
// card metrics the real grid computes, so the skeleton and the cards that
// replace it share one layout and the pane does not jump.
type SkeletonSpec struct {
	Count       int     // cards; zero means SkeletonCards
	Columns     int     // columns; at least one
	CardWidth   float32 // one card's width
	CardHeight  float32 // one card's height, thumbnail plus text block
	ThumbHeight float32 // the 16:9 thumbnail's height
	Gap         float32 // the grid's gap
}

// SkeletonGrid draws the first load: 12 neutral cards with the real cards'
// geometry. It carries no spinner and no animation. The toolbar's refresh
// control is the pane's one activity sign, and a static skeleton respects
// Reduce Motion by resting rather than pulsing.
func SkeletonGrid(c *ui.Context, tokens Tokens, spec SkeletonSpec) ui.Element {
	count := spec.Count
	if count <= 0 {
		count = SkeletonCards
	}
	columns := max(spec.Columns, 1)
	rows := (count + columns - 1) / columns
	grid := ui.Column(c).Gap(spec.Gap).Shrink(0).Role(ui.RoleGroup).Label(LoadingGridLabel)
	grid.Children(func() {
		for row := 0; row < rows; row++ {
			ui.Row(c).Gap(spec.Gap).Shrink(0).Children(func() {
				for col := 0; col < columns; col++ {
					if row*columns+col >= count {
						break
					}
					skeletonCard(c, tokens, spec)
				}
			})
		}
	})
	return grid
}

// skeletonCard is one neutral card: a 16:9 surface where the thumbnail will
// be, and the text block's two lines as neutral bars.
func skeletonCard(c *ui.Context, tokens Tokens, spec SkeletonSpec) ui.Element {
	card := ui.Column(c).Width(spec.CardWidth).Height(spec.CardHeight).Shrink(0).
		Radius(RadiusCard).Background(tokens.Surface).Clip()
	// The outline paints over the thumbnail band, so the card keeps one rounded
	// silhouette instead of the band's square corners cutting through it.
	card.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.Stroke(r, tokens.BorderSoft, RadiusCard, Hairline)
	})
	card.Children(func() {
		ui.Row(c).Height(spec.ThumbHeight).FillWidth().Background(tokens.SurfaceAlt)
		ui.Column(c).Grow(1).Padding(Space(2)).Gap(Space(1)).Children(func() {
			skeletonBar(c, tokens, spec.CardWidth-2*Space(2), Space(2))
			skeletonBar(c, tokens, (spec.CardWidth-2*Space(2))*0.6, Space(2))
		})
	})
	return card
}

// skeletonBar is one neutral text line.
func skeletonBar(c *ui.Context, tokens Tokens, width, height float32) ui.Element {
	return ui.Row(c).Width(width).Height(height).Shrink(0).
		Radius(RadiusCheck).Background(tokens.SurfaceAlt)
}
