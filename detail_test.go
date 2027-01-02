package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

func TestDetailDuration(t *testing.T) {
	cases := map[string]string{
		"PT27M26S": "27:26",
		"PT1H2M3S": "1:02:03",
		"PT4M0S":   "4:00",
		"PT45S":    "0:45",
		"":         "",
	}
	for raw, want := range cases {
		if got := detailDuration(raw); got != want {
			t.Fatalf("detailDuration(%q) = %q, want %q", raw, got, want)
		}
	}
	// An unknown shape is shown as stored instead of being dropped.
	if got := detailDuration("27:26"); got != "27:26" {
		t.Fatalf("detailDuration(27:26) = %q, want it unchanged", got)
	}
}

func detailTestApp(t *testing.T, videos []core.Video, selected string) *App {
	t.Helper()
	return &App{
		Dir:             t.TempDir(),
		Selected:        "all",
		SelectedVideoID: selected,
		Videos:          videos,
		Sync: core.SyncState{
			Favorites:  map[string]core.FavoriteRecord{},
			ReadStates: map[string]map[string]core.ReadRecord{},
			Channels:   map[string]core.Channel{},
		},
	}
}

// wrappedDescription returns a single paragraph without hard newlines that
// shapes to exactly the requested number of lines at width, so fixtures come
// from the wrap, not from newline characters.
func wrappedDescription(t *testing.T, width float32, lines int) string {
	t.Helper()
	words := strings.Fields(strings.Repeat("the quick brown fox jumps over a lazy dog while reading the list ", 200))
	font := ui.Font{Family: mui.SFFont, Size: mui.Body.Size, Weight: int(mui.Body.Weight)}
	for n := 1; n <= len(words); n++ {
		text := strings.Join(words[:n], " ")
		if len(ui.ShapeText(text, font, width).Lines()) == lines {
			return text
		}
	}
	t.Fatalf("no paragraph wraps to %d lines at %v", lines, width)
	return ""
}

// A description whose seventh wrapped line the six-line clamp hides must offer
// More, and one that wraps to exactly six lines must not: the shaped line count
// decides at the pane's settled width, not the animated one, so the button does
// not pop in while the pane opens.
func TestDescriptionMoreTracksRenderedLines(t *testing.T) {
	inner := defaultDetailsWidth - 2*mui.Space(4)
	short := core.Video{ID: "v-short", Title: "Short description", Description: wrappedDescription(t, inner, 6)}
	long := core.Video{ID: "v-long", Title: "Long description", Description: wrappedDescription(t, inner, 7)}

	a := detailTestApp(t, []core.Video{short, long}, "")
	defer a.Close()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()

	a.SelectedVideoID = short.ID
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if w.detail.progress <= 0 || w.detail.progress >= 1 {
		t.Fatalf("pane slide %v is not mid-animation", w.detail.progress)
	}
	if w.detail.shown != defaultDetailsWidth {
		t.Fatalf("pane width %v changed during the slide; want %v", w.detail.shown, defaultDetailsWidth)
	}
	if n := countText(tt, "More"); n != 0 {
		t.Fatalf("the opening pane offered More %d times for six rendered lines; want none", n)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if n := countText(tt, "More"); n != 0 {
		t.Fatalf("six rendered lines offer More %d times; want no More", n)
	}

	a.SelectedVideoID = long.ID
	tt.Frame()
	if n := countText(tt, "More"); n != 0 {
		t.Fatalf("stage 1 detail pane renders full description without More, got %d", n)
	}
	if !tt.HasText("Line 7") && !tt.HasText(long.Description) {
		t.Fatalf("full description should be rendered directly without folding: %q", tt.Texts())
	}
}

// The More disclosure measures the width the floating panel is fitted to:
// when the window is too narrow for the 480 pt maximum, a description that
// fits the clamp at the full width must still offer More at the fitted one.
func TestDescriptionMoreUsesTheFittedPaneWidth(t *testing.T) {
	const window float32 = 440
	fitted := detailWidthForRoom(maxDetailsWidth, window)
	inner := maxDetailsWidth - 2*mui.Space(4)
	narrow := fitted - 2*mui.Space(4)
	font := ui.Font{Family: mui.SFFont, Size: mui.Body.Size, Weight: int(mui.Body.Weight)}
	words := strings.Fields(strings.Repeat("the quick brown fox jumps over a lazy dog while reading the list ", 200))
	var desc string
	for n := 1; n <= len(words); n++ {
		text := strings.Join(words[:n], " ")
		lines := len(ui.ShapeText(text, font, inner).Lines())
		if lines == 6 && len(ui.ShapeText(text, font, narrow).Lines()) > 6 {
			desc = text
			break
		}
	}
	if desc == "" {
		t.Fatalf("no paragraph fits six lines at %v but overflows at %v", inner, narrow)
	}

	video := core.Video{ID: "v-folded", Title: "Narrow window", Description: desc}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()
	a.Settings.DetailsWidth = maxDetailsWidth

	w := &Window{app: a, selectedIndex: new(int), sidebarHidden: true}
	tt := ui.NewTester(w.view, int(window), 640)
	tt.Frame()
	a.SelectedVideoID = video.ID
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if w.detail.shown != fitted {
		t.Fatalf("pane shows %v; want the fitted %v", w.detail.shown, fitted)
	}
	if n := countText(tt, "More"); n != 0 {
		t.Fatalf("stage 1 detail pane renders full description without More at fitted %v width, got %d", fitted, n)
	}
	if !tt.HasText(desc) {
		t.Fatal("fitted pane did not render the full description")
	}
}

// A copy the system refuses must report the failure, not "Link copied".
func TestCopyLinkToastTracksTheClipboardResult(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, video.ID)
	defer a.Close()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.shell, 1280, 840)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	tt.FailClipboard(errors.New("clipboard busy"))
	if err := tt.Click("Copy link"); err != nil {
		t.Fatalf("click Copy link: %v", err)
	}
	tt.Frame()
	if tt.HasText("Link copied") {
		t.Fatalf("a refused clipboard write still reported success: %q", tt.Texts())
	}
	if !tt.HasText("Couldn't copy link") {
		t.Fatalf("a refused clipboard write showed no error: %q", tt.Texts())
	}

	tt.Advance(3 * time.Second)
	tt.Frame()
	tt.FailClipboard(nil)
	if err := tt.Click("Copy link"); err != nil {
		t.Fatalf("click Copy link: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Link copied") {
		t.Fatalf("a successful clipboard write showed no confirmation: %q", tt.Texts())
	}
}

// Closing the error pane keeps the error on screen for the whole close
// animation rather than sliding out an empty state.
func TestDetailErrorStaysThroughTheCloseAnimation(t *testing.T) {
	a := detailTestApp(t, []core.Video{{ID: "v-1", Title: "Video"}}, "v-gone")
	defer a.Close()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()

	if !tt.HasText("Couldn't load this video") {
		t.Fatalf("a missing video shows no error: %q", tt.Texts())
	}
	if err := tt.Click("Close details"); err != nil {
		t.Fatalf("click Close details: %v", err)
	}
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Couldn't load this video") {
		t.Fatalf("the error vanished during the close animation: %q", tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Couldn't load this video") {
		t.Fatal("the closed pane kept the error")
	}
}

// The panel floats over the grid, so at the minimum window its 480 pt
// request fits inside the window's 12 pt margins: Left at the maximum keeps
// the stored request, while Right narrows it and leaves the grid its full row.
func TestSqueezedDetailDividerKeyMovesThePane(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, video.ID)
	defer a.Close()
	a.Settings.DetailsWidth = maxDetailsWidth

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 960, 640)
	tt.Frame()

	settled := detailWidthForRoom(maxDetailsWidth, 960)
	if settled != maxDetailsWidth {
		t.Fatalf("fitted width %v; want %v", settled, maxDetailsWidth)
	}
	if w.detail.shown != settled {
		t.Fatalf("pane shows %v; want the room's %v", w.detail.shown, settled)
	}
	if w.detail.width != maxDetailsWidth {
		t.Fatalf("pane stores %v; want %v", w.detail.width, maxDetailsWidth)
	}

	x := 960 - detailRightMargin - w.detail.shown - splitDividerWidth()
	tt.Press(x, 300)
	tt.Release(x, 300)
	tt.Key(0, ui.KeyLeft)
	tt.Frame()

	if w.detail.width != maxDetailsWidth {
		t.Fatalf("Left at the maximum stored %v; want the request %v", w.detail.width, maxDetailsWidth)
	}
	if w.detail.shown != settled {
		t.Fatalf("Left at the maximum moved the pane to %v; want %v", w.detail.shown, settled)
	}
	if got := a.Settings.DetailsWidth; got != maxDetailsWidth {
		t.Fatalf("Left at the maximum persisted %v; want %v", got, maxDetailsWidth)
	}

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	row := float32(960) - w.sidebarWidth - splitDividerWidth()
	if abs(w.contentWidth-row) > 0.01 {
		t.Fatalf("floating pane shrank the grid to %v; want the full %v row", w.contentWidth, row)
	}
	tt.Frame()

	want := settled - detailKeyStep
	if w.detail.width != want {
		t.Fatalf("pane stores %v after Right; want %v", w.detail.width, want)
	}
	if w.detail.shown != want {
		t.Fatalf("pane shows %v after Right; want %v", w.detail.shown, want)
	}
}

// Each divider's declared grip must take a press on both sides of its 1 pt
// line, not only exactly on the seam: the pane-facing half used to belong to
// the pane committed after it. While the detail panel is open its scrim owns
// the window, so the sidebar seam is tested after closing the panel.
func TestDividersTakePressesOnBothSidesOfTheSeam(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, video.ID)
	defer a.Close()
	a.Settings.SidebarWidth = maxSidebarWidth
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()

	seam := 1280 - detailRightMargin - w.detail.shown - splitDividerWidth()
	tt.Press(seam+3, 300)
	tt.Move(seam+3-detailKeyStep, 300)
	tt.Release(seam+3-detailKeyStep, 300)
	want := defaultDetailsWidth + detailKeyStep
	if w.detail.width != want {
		t.Fatalf("a press 3 pt right of the seam stored %v; want %v", w.detail.width, want)
	}

	seam = 1280 - detailRightMargin - w.detail.shown - splitDividerWidth()
	tt.Press(seam-3, 300)
	tt.Move(seam-3+detailKeyStep, 300)
	tt.Release(seam-3+detailKeyStep, 300)
	want = defaultDetailsWidth
	if w.detail.width != want {
		t.Fatalf("a press 3 pt left of the seam stored %v; want %v", w.detail.width, want)
	}

	a.SelectedVideoID = ""
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	sidebarSeam := w.sidebarWidth
	tt.Press(sidebarSeam+2, 300)
	tt.Move(sidebarSeam+2-10, 300)
	tt.Release(sidebarSeam+2-10, 300)
	sidebarWant := sidebarSeam - 10
	if w.sidebarWidth != sidebarWant {
		t.Fatalf("a press 2 pt right of the sidebar seam left it at %v; want %v", w.sidebarWidth, sidebarWant)
	}

	sidebarSeam = w.sidebarWidth
	tt.Press(sidebarSeam-2, 300)
	tt.Move(sidebarSeam-2-10, 300)
	tt.Release(sidebarSeam-2-10, 300)
	sidebarWant = sidebarSeam - 10
	if w.sidebarWidth != sidebarWant {
		t.Fatalf("a press 2 pt left of the sidebar seam left it at %v; want %v", w.sidebarWidth, sidebarWant)
	}
	if got := a.Settings.SidebarWidth; got != sidebarWant {
		t.Fatalf("the sidebar seam press persisted %v; want %v", got, sidebarWant)
	}
}

// A divider key steps from the settled width, not from the width the open
// animation is passing through, so a press during the animation cannot
// replace the chosen width with the transient one.
func TestDetailDividerKeyStepsFromTheSettledWidth(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()
	a.Settings.DetailsWidth = defaultDetailsWidth

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()

	a.SelectedVideoID = video.ID
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if w.detail.progress <= 0 || w.detail.progress >= 1 {
		t.Fatalf("pane slide %v is not mid-animation", w.detail.progress)
	}

	x := 1280 - detailRightMargin - w.detail.shown - splitDividerWidth()
	tt.Press(x, 300)
	tt.Release(x, 300)
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if row := float32(1280) - w.sidebarWidth - splitDividerWidth(); abs(w.contentWidth-row) > 0.01 {
		t.Fatalf("grid %v no longer fills the %v row while the floating pane resizes", w.contentWidth, row)
	}
	tt.Frame()

	want := defaultDetailsWidth + detailKeyStep
	if w.detail.width != want {
		t.Fatalf("pane stores %v after Left; want the settled %v", w.detail.width, want)
	}
	if w.detail.shown != want {
		t.Fatalf("pane shows %v after Left; want %v", w.detail.shown, want)
	}
	if got := a.Settings.DetailsWidth; got != want {
		t.Fatalf("pane persisted %v after Left; want %v", got, want)
	}
}

// Reduce Motion honors the system setting: the pane is already at its
// settled width in the frame the selection lands, with no width animation.
func TestDetailReduceMotionSkipsTheWidthAnimation(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTesterWith(w.view, 1280, 840, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()

	a.SelectedVideoID = video.ID
	tt.Frame()

	if w.detail.shown != defaultDetailsWidth {
		t.Fatalf("Reduce Motion opened the pane at %v; want the settled %v", w.detail.shown, defaultDetailsWidth)
	}
	if w.detail.animating {
		t.Fatal("Reduce Motion still animated the pane's width")
	}
}

// A drag that starts during the open animation bases on the settled width
// too, so the width the animation is passing through cannot replace the
// chosen one.
func TestDetailDragStepsFromTheSettledWidth(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()

	a.SelectedVideoID = video.ID
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	if w.detail.progress <= 0 || w.detail.progress >= 1 {
		t.Fatalf("pane slide %v is not mid-animation", w.detail.progress)
	}

	x := 1280 - detailRightMargin - w.detail.shown - splitDividerWidth()
	tt.Press(x, 300)
	tt.Move(x-8, 300)
	tt.Release(x-8, 300)

	want := defaultDetailsWidth + detailKeyStep
	if w.detail.width != want {
		t.Fatalf("pane stores %v after an 8 pt drag; want the settled %v", w.detail.width, want)
	}
	if w.detail.shown != want {
		t.Fatalf("pane shows %v after the drag; want %v", w.detail.shown, want)
	}
	if got := a.Settings.DetailsWidth; got != want {
		t.Fatalf("pane persisted %v after the drag; want %v", got, want)
	}
}

// A selection whose row is gone from the list shows the inline error with
// Retry, and Retry re-reads the store so a restored row brings the pane back.
func TestDetailErrorRetryReloadsTheStore(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t, t.TempDir())
	defer a.Close()
	a.Selected = "all"
	a.Settings.APIKey = "test-key"
	a.Sync.Channels["ch-1"] = core.Channel{ID: "ch-1", Title: "Channel"}
	video := core.Video{ID: "v-gone", ChannelID: "ch-1", ChannelTitle: "Channel", Title: "A video that vanishes"}

	if err := a.Store.CommitRefresh(ctx, core.RefreshCommit{Videos: []core.Video{video}}); err != nil {
		t.Fatal(err)
	}
	if err := a.reload(); err != nil {
		t.Fatal(err)
	}
	a.SelectedVideoID = video.ID

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()
	if !tt.HasText("Open on YouTube") {
		t.Fatalf("the pane did not open on the selected video: %q", tt.Texts())
	}

	if err := a.Store.CommitRefresh(ctx, core.RefreshCommit{DeleteIDs: []string{video.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := a.reload(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.SelectedVideoID != "" {
		t.Fatalf("the grid did not clear the removed selection: %q", a.SelectedVideoID)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Couldn't load this video") {
		t.Fatalf("a selection missing from the list shows no error: %q", tt.Texts())
	}
	if !tt.HasText("Retry") {
		t.Fatalf("the error offers no Retry: %q", tt.Texts())
	}
	if tt.HasText("Open on YouTube") {
		t.Fatal("the pane kept the stale content instead of the error")
	}

	if err := a.Store.CommitRefresh(ctx, core.RefreshCommit{Videos: []core.Video{video}}); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Open on YouTube") {
		t.Fatalf("Retry did not reload the video: %q", tt.Texts())
	}
	if a.SelectedVideoID != video.ID {
		t.Fatalf("selection after Retry = %q, want %q", a.SelectedVideoID, video.ID)
	}
	close, ok := tt.AccessByRole(ui.RoleButton, "Close details")
	if !ok {
		t.Fatalf("the recovered pane has no close button: %v", tt.Texts())
	}
	if !close.Focused {
		t.Fatal("Retry left the keyboard focus outside the rebuilt pane")
	}
}

// A new video starts at the top of the pane instead of inheriting the last
// video's scroll offset.
func TestDetailScrollStartsAtTheTopForANewVideo(t *testing.T) {
	first := core.Video{
		ID:          "v-first",
		Title:       "First video",
		Description: strings.Repeat("A line of the description.\n", 40),
	}
	second := core.Video{ID: "v-second", Title: "Second video", Description: "Short."}

	a := detailTestApp(t, []core.Video{first, second}, first.ID)
	defer a.Close()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 300)
	tt.Frame()

	top, ok := tt.Find("First video")
	if !ok {
		t.Fatal("the pane shows no video title")
	}
	tt.Move(1100, 150)
	tt.Scroll(1100, 150, 0, 200)
	tt.Frame()
	tt.Frame()
	moved, ok := tt.Find("First video")
	if !ok {
		t.Fatal("the scrolled pane shows no video title")
	}
	if moved.Y >= top.Y {
		t.Fatalf("pane did not scroll: heading moved from %v to %v", top.Y, moved.Y)
	}

	a.SelectedVideoID = second.ID
	tt.Frame()
	next, ok := tt.Find("Second video")
	if !ok {
		t.Fatal("the next video shows no video title")
	}
	if next.Y < top.Y-0.5 || next.Y > top.Y+0.5 {
		t.Fatalf("next video starts at %v; want the top at %v", next.Y, top.Y)
	}
}

// The floating detail panel takes no room from the sidebar, so the sidebar
// keeps the user's widest choice while the panel is open; a drag after the
// panel closes still stores the width on screen.
func TestSidebarKeepsRequestedWidthWithFloatingPane(t *testing.T) {
	a := newTestApp(t, t.TempDir())
	defer a.Close()
	a.Selected = "all"
	a.Settings.SidebarWidth = maxSidebarWidth
	a.Settings.DetailsWidth = defaultDetailsWidth
	a.Videos = []core.Video{{ID: "v-1", Title: "Video"}}
	a.SelectedVideoID = "v-1"

	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 960, 640)
	tt.Frame()

	if w.sidebarWidth != maxSidebarWidth {
		t.Fatalf("sidebar shows %v; want the stored %v beside the floating pane", w.sidebarWidth, maxSidebarWidth)
	}
	if row := float32(960) - maxSidebarWidth - splitDividerWidth(); abs(w.gridAvailableWidth-row) > 0.01 {
		t.Fatalf("grid gets %v; want the full %v row", w.gridAvailableWidth, row)
	}
	if got := a.Settings.SidebarWidth; got != maxSidebarWidth {
		t.Fatalf("opening the pane rewrote the stored sidebar %v; want %v", got, maxSidebarWidth)
	}

	a.SelectedVideoID = ""
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	x := w.sidebarWidth
	tt.Press(x, 320)
	tt.Move(x-10, 320)
	tt.Release(x-10, 320)
	moved := maxSidebarWidth - 10
	if w.sidebarWidth != moved {
		t.Fatalf("sidebar drag left it at %v; want %v", w.sidebarWidth, moved)
	}
	if got := a.Settings.SidebarWidth; got != moved {
		t.Fatalf("sidebar drag stored %v; want the visible %v", got, moved)
	}
}

// The detail panel floats over the grid with a 20 pt right margin and 12 pt
// top and bottom margins instead of taking a column, closes on an outside press on
// the grid or Escape, and hands the keyboard back to the grid.
func TestDetailPanelFloatsWithMarginsAndClosesOutsideOrEscape(t *testing.T) {
	w := chromeWindow(t)
	w.app.SelectedVideoID = "v1"
	tt := ui.NewTester(w.shell, 1280, 808)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	panel, ok := tt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok {
		t.Fatalf("no floating detail panel: %v", tt.Texts())
	}
	wantX := float32(1280) - detailRightMargin - defaultDetailsWidth
	wantY := float32(toolbarHeight + detailEdgeMargin)
	wantH := float32(808) - wantY - detailEdgeMargin
	if panel.Bounds.X != wantX || panel.Bounds.Y != wantY || panel.Bounds.W != defaultDetailsWidth || panel.Bounds.H != wantH {
		t.Fatalf("panel at %v; want x=%v y=%v w=%v h=%v", panel.Bounds, wantX, wantY, defaultDetailsWidth, wantH)
	}
	row := float32(1280) - railWidth - w.sidebarWidth - splitDividerWidth()
	if w.contentWidth != row || w.gridAvailableWidth != row {
		t.Fatalf("grid is %v/%v wide; want the full %v row beside the rail and floating panel", w.contentWidth, w.gridAvailableWidth, row)
	}

	tt.Press(500, 400)
	tt.Release(500, 400)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if w.app.SelectedVideoID != "" {
		t.Fatalf("outside press left selection %q; want the panel closed", w.app.SelectedVideoID)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Video details"); ok {
		t.Fatal("the floating panel stayed after an outside press")
	}
	if !w.grid.Focused(w.frame) {
		t.Fatal("closing the panel did not return the keyboard focus to the grid")
	}

	w.app.SelectedVideoID = "v1"
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if w.app.SelectedVideoID != "" {
		t.Fatalf("Escape left selection %q; want the panel closed", w.app.SelectedVideoID)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, "Video details"); ok {
		t.Fatal("Escape left the floating panel open")
	}
}

// The opening slide uses the jelly curve: it overshoots the rest position by
// about 8% and then settles at the 12 pt margin, while Reduce Motion lands
// at the rest position in the first frame.
func TestDetailPanelJellyOvershootsThenSettles(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()

	a.SelectedVideoID = video.ID
	tt.Frame()
	restX := float32(1280) - detailRightMargin - defaultDetailsWidth
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if w.detail.progress <= 1.04 {
		t.Fatalf("opening slide at 250 ms is %v; want the jelly overshoot past 1", w.detail.progress)
	}
	panel, ok := tt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok {
		t.Fatal("no detail panel mid-slide")
	}
	if panel.Bounds.X >= restX {
		t.Fatalf("panel at %v mid-slide; want it overshot left of its rest %v", panel.Bounds.X, restX)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if w.detail.progress != 1 {
		t.Fatalf("settled progress = %v; want 1", w.detail.progress)
	}
	panel, ok = tt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok {
		t.Fatal("no settled detail panel")
	}
	if panel.Bounds.X != restX {
		t.Fatalf("settled panel at %v; want rest x %v", panel.Bounds.X, restX)
	}

	rm := detailTestApp(t, []core.Video{video}, "")
	defer rm.Close()
	rw := &Window{app: rm, selectedIndex: new(int)}
	rtt := ui.NewTesterWith(rw.view, 1280, 840, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	rtt.Frame()
	rm.SelectedVideoID = video.ID
	rtt.Frame()
	if rw.detail.progress != 1 || rw.detail.animating {
		t.Fatalf("Reduce Motion progress=%v animating=%v; want an immediate rest frame", rw.detail.progress, rw.detail.animating)
	}
	rpanel, ok := rtt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok {
		t.Fatal("Reduce Motion drew no detail panel")
	}
	if rpanel.Bounds.X != restX {
		t.Fatalf("Reduce Motion panel at %v; want rest x %v", rpanel.Bounds.X, restX)
	}
}

// The floating panel shrinks with the window so its 12 pt margins hold and it
// never grows past its 480 pt maximum or below its 280 pt minimum.
func TestDetailPanelFitsResizedWindow(t *testing.T) {
	video := core.Video{ID: "v-1", Title: "Video"}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()
	a.Settings.DetailsWidth = maxDetailsWidth
	w := &Window{app: a, selectedIndex: new(int)}
	tt := ui.NewTester(w.view, 1280, 840)
	tt.Frame()
	a.SelectedVideoID = video.ID
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	panel, ok := tt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok || panel.Bounds.W != maxDetailsWidth {
		t.Fatalf("wide panel = %v, want width %v", panel.Bounds, maxDetailsWidth)
	}
	tt.SetSize(440, 640)
	tt.Frame()
	panel, ok = tt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok {
		t.Fatal("resized window lost the detail panel")
	}
	wantW := float32(440) - detailEdgeMargin - detailRightMargin
	if panel.Bounds.W != wantW {
		t.Fatalf("resized panel width = %v; want %v", panel.Bounds.W, wantW)
	}
	if panel.Bounds.X != detailEdgeMargin || panel.Bounds.X+panel.Bounds.W != 440-detailRightMargin {
		t.Fatalf("resized panel x=%v w=%v; want %v pt left / %v pt right margins", panel.Bounds.X, panel.Bounds.W, detailEdgeMargin, detailRightMargin)
	}
	if panel.Bounds.Y != toolbarHeight+detailEdgeMargin || panel.Bounds.Y+panel.Bounds.H != 640-detailEdgeMargin {
		t.Fatalf("resized panel y=%v h=%v; want %v pt top/bottom margins", panel.Bounds.Y, panel.Bounds.H, detailEdgeMargin)
	}
}

func TestDetailLocalAppearanceAndReduceMotion(t *testing.T) {
	video := core.Video{ID: "v-local", Title: "Local Motion Video"}
	a := detailTestApp(t, []core.Video{video}, "")
	defer a.Close()
	a.Settings.ThemeMode = "dark"
	a.Settings.PaletteID = "ocean"
	a.Settings.SchemeStyle = "vibrant"
	a.Settings.ReduceMotion = true

	w := &Window{app: a, selectedIndex: new(int)}
	// System preferences leave dark and reduce motion OFF; local settings override both.
	tt := ui.NewTesterWith(w.view, 1280, 840, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: false},
	})
	tt.Frame()

	prevFavID, prevFavAt := detailFavBounceID, detailFavBounceAt
	t.Cleanup(func() {
		detailFavBounceID, detailFavBounceAt = prevFavID, prevFavAt
	})

	a.SelectedVideoID = video.ID
	tt.Frame()

	restX := float32(1280) - detailRightMargin - defaultDetailsWidth
	if w.detail.progress != 1 || w.detail.animating {
		t.Fatalf("local ReduceMotion progress=%v animating=%v; want immediate settled frame", w.detail.progress, w.detail.animating)
	}
	panel, ok := tt.AccessByRole(ui.RoleDialog, "Video details")
	if !ok || panel.Bounds.X != restX {
		t.Fatalf("local ReduceMotion panel=%+v ok=%v; want rest x %v", panel, ok, restX)
	}

	wantTokens := mui.NewTokensForPalette(ui.LightTheme(), true, "ocean", "vibrant")
	tt.Advance(mui.MotionInteraction + 20*time.Millisecond)
	tt.Frame()
	img := tt.Image()
	if got := img.At(int(panel.Bounds.X+panel.Bounds.W/2), int(panel.Bounds.Y+18)); !sameRGBA(got, wantTokens.Surface) {
		t.Fatalf("detail header pixel = %v, want ocean dark surface %v", got, wantTokens.Surface)
	}
	if got := img.At(int(defaultSidebarWidth)+100, 400); !sameRGBA(got, wantTokens.App) {
		t.Fatalf("content background pixel = %v, want ocean dark app %v", got, wantTokens.App)
	}

	// Favorite bounce scale is skipped under local ReduceMotion.
	detailFavBounceID, detailFavBounceAt = "", time.Time{}
	tt.Frame()
	restImg := tt.Image()
	detailFavBounceID, detailFavBounceAt = video.ID, time.Now()
	tt.Frame()
	bouncedReducedImg := tt.Image()
	favBtn := accessNamed(tt, "Favorite")
	if favBtn == nil {
		t.Fatal("missing Favorite button")
	}
	for y := int(favBtn.Bounds.Y) - 4; y < int(favBtn.Bounds.Y+favBtn.Bounds.H)+4; y++ {
		for x := int(favBtn.Bounds.X) - 6; x < int(favBtn.Bounds.X+favBtn.Bounds.W)+6; x++ {
			if restImg.At(x, y) != bouncedReducedImg.At(x, y) {
				t.Fatalf("Favorite button changed pixels under local ReduceMotion at (%d,%d)", x, y)
			}
		}
	}

	// Turning local ReduceMotion off allows the favorite bounce scale to draw.
	a.Settings.ReduceMotion = false
	tt.Click(favBtn.Name)
	tt.Frame()
	tt.Advance(mui.MotionFavPop * 2 / 5)
	tt.Frame()
	bouncedImg := tt.Image()
	changed := false
	for y := int(favBtn.Bounds.Y) - 4; y < int(favBtn.Bounds.Y+favBtn.Bounds.H)+4 && !changed; y++ {
		for x := int(favBtn.Bounds.X) - 6; x < int(favBtn.Bounds.X+favBtn.Bounds.W)+6; x++ {
			if restImg.At(x, y) != bouncedImg.At(x, y) {
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("Favorite button did not scale when local ReduceMotion is false")
	}
}
