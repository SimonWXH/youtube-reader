package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

const channelHoverUnsubDelay = 450 * time.Millisecond

type sidebarHoverState struct {
	channelID string
	startedAt time.Time
}

var (
	sidebarHoverMu     sync.Mutex
	sidebarHoverStates = map[*Window]*sidebarHoverState{}
)

func (w *Window) sidebarHover() *sidebarHoverState {
	sidebarHoverMu.Lock()
	defer sidebarHoverMu.Unlock()
	st, ok := sidebarHoverStates[w]
	if !ok {
		st = &sidebarHoverState{}
		sidebarHoverStates[w] = st
	}
	return st
}

// The plus menu's icons, made once from the app's own SVG line set.
var (
	sidebarMenuNewGroupIcon   = mustMenuIcon(mui.IconFolderPlus)
	sidebarMenuAddSubIcon     = mustMenuIcon(mui.IconPlayRectangle)
	sidebarMenuImportOPMLIcon = mustMenuIcon(mui.IconImport)
	sidebarMenuExportOPMLIcon = mustMenuIcon(mui.IconExport)
)

// sidebarMenuWords are the plus menu's two commands, and the sentence a group
// that cannot be written says, in the reader's language.
type sidebarMenuWords struct {
	newGroup        string
	addSubscription string
	groupSaveFailed string
}

// sidebarMenuCopy returns the plus menu's words in the reader's language.
func sidebarMenuCopy(locale string) sidebarMenuWords {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return sidebarMenuWords{
			newGroup:        "新建分组",
			addSubscription: "新增订阅…",
			groupSaveFailed: "无法保存这个分组。请重试。",
		}
	}
	return sidebarMenuWords{
		newGroup:        "New Group",
		addSubscription: "Add Subscription…",
		groupSaveFailed: "Could not save the group. Try again.",
	}
}

// defaultNewGroupName is the name a group starts with, so Enter on the inline
// field keeps a group the reader can find rather than an unnamed one.
func defaultNewGroupName(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "新分组"
	}
	return "New Group"
}

// mustMenuIcon makes a menu icon of one SVG, or none when it cannot be drawn:
// a menu without its glyph still names its commands.
func mustMenuIcon(svg *ui.SVG) ui.MenuIcon {
	icon, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		return nil
	}
	return icon
}

func (w *Window) sidebar(c *ui.Context, t mui.Tokens) {
	w.ensureWorkspaceInit()
	sidebar := ui.Column(c).Fill().Shrink(0).Background(t.Sidebar)
	sidebar.Children(func() {
		switch w.activeWorkspaceName() {
		case WorkspaceRSS:
			w.rssSidebar(c, t, sidebar)
		case WorkspaceReadLater:
			w.readLaterSidebar(c, t, sidebar)
		case WorkspaceWeChatNotes:
			w.wereadSidebar(c, t, sidebar)
		default:
			w.videosSidebar(c, t, sidebar)
		}
		w.sidebarStatusFooter(c, t)
	})
}

// windowMotionState keeps Stage 4's keyframe clocks per window: workspace
// entrance, reader swaps, sidebar expansion, count rolls, star pops, ring
// confirms, error shakes, copied checks and the Aa popover. The Tester's
// clock stands still unless a test advances it, so every helper here reads
// c.Now() and asks for frames while the motion is still running.
type windowMotionState struct {
	wsKey         string
	wsStart       time.Time
	wsSeen        bool
	swapKey       string
	swapStart     time.Time
	expand        map[string]*expandMotionTrack
	starStart     map[string]time.Time
	ringStart     map[string]time.Time
	shakeStart    map[string]time.Time
	copyStart     map[string]time.Time
	nums          map[string]int
	numStart      map[string]time.Time
	numRising     map[string]bool
	spinStart     map[string]time.Time
	progressAt    time.Time
	progressOn    bool
	themeReveal   themeRevealState
	collapses     map[string]*collapseTrack
	sbSeen        bool
	sbLastHidden  bool
	sbToggleStart time.Time
	sbOpening     bool
}

type themeRevealState struct {
	active  bool
	start   time.Time
	prevBg  ui.Color
	accent  ui.Color
	originX float32
	originY float32
	winW    float32
	winH    float32
}

type collapseTrack struct {
	start  time.Time
	onDone func()
	fired  bool
}

type expandMotionTrack struct {
	expanded bool
	start    time.Time
}

var (
	windowMotionMu     sync.Mutex
	windowMotionStates = map[*Window]*windowMotionState{}
)

func (w *Window) motionState() *windowMotionState {
	windowMotionMu.Lock()
	defer windowMotionMu.Unlock()
	st, ok := windowMotionStates[w]
	if !ok {
		st = &windowMotionState{
			expand:     map[string]*expandMotionTrack{},
			starStart:  map[string]time.Time{},
			ringStart:  map[string]time.Time{},
			shakeStart: map[string]time.Time{},
			copyStart:  map[string]time.Time{},
			nums:       map[string]int{},
			numStart:   map[string]time.Time{},
			numRising:  map[string]bool{},
			spinStart:  map[string]time.Time{},
			collapses:  map[string]*collapseTrack{},
		}
		windowMotionStates[w] = st
	}
	return st
}

// workspaceEnterMotion returns the wsEnter/wsFade offset and opacity for the
// active workspace key. The first workspace rendered in a window is already
// at rest; switching to another workspace starts the 240ms/180ms entrance.
func (w *Window) workspaceEnterMotion(c *ui.Context, key string) (float32, float32, bool) {
	st := w.motionState()
	now := c.Now()
	if !st.wsSeen {
		st.wsSeen = true
		st.wsKey = key
		return 0, 1, false
	}
	if st.wsKey != key {
		st.wsKey = key
		st.wsStart = now
	}
	elapsed := now.Sub(st.wsStart)
	if w.effectiveReduceMotion(c) {
		return 0, 1, false
	}
	if elapsed >= mui.MotionWsEnter {
		return 0, 1, false
	}
	dy, op := mui.WsEnterMotion(elapsed, false)
	c.AnimationFrame()
	return dy, op, true
}

// readerSwapMotion returns the reader-swap-in motion for a new article key.
// The first article shown in a reader starts at rest; selecting a different
// article plays the 200ms/160ms entrance.
func (w *Window) readerSwapMotion(c *ui.Context, key string) (float32, float32, bool) {
	st := w.motionState()
	now := c.Now()
	if st.swapKey == "" {
		st.swapKey = key
		return 0, 1, false
	}
	if st.swapKey != key {
		st.swapKey = key
		st.swapStart = now
	}
	if st.swapStart.IsZero() {
		return 0, 1, false
	}
	elapsed := now.Sub(st.swapStart)
	if w.effectiveReduceMotion(c) || elapsed >= mui.MotionReaderSwapIn {
		return 0, 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	dy, op := mui.ReaderSwapInMotion(elapsed, false)
	c.AnimationFrame()
	return dy, op, true
}

// sideChildInMotion returns sbChildIn's offset and opacity for an expanded
// sidebar group. Expansion after the first observation animates; collapse
// drops the track so the next expansion animates afresh.
func (w *Window) sideChildInMotion(c *ui.Context, key string, expanded bool) (float32, float32, bool) {
	st := w.motionState()
	now := c.Now()
	track := st.expand[key]
	if !expanded {
		delete(st.expand, key)
		return 0, 1, false
	}
	if track == nil {
		st.expand[key] = &expandMotionTrack{expanded: true, start: time.Time{}}
		return 0, 1, false
	}
	if track.start.IsZero() {
		return 0, 1, false
	}
	elapsed := now.Sub(track.start)
	if w.effectiveReduceMotion(c) {
		return 0, 1, false
	}
	if elapsed >= mui.MotionSbChildIn {
		return 0, 1, false
	}
	dy, op := mui.SbChildInMotion(elapsed, false)
	c.AnimationFrame()
	return dy, op, true
}

// noteSideGroupExpanded starts sbChildIn when a group flips from folded to
// expanded, and clears the track when folded.
func (w *Window) noteSideGroupExpanded(c *ui.Context, key string, expanded bool) {
	st := w.motionState()
	if !expanded {
		delete(st.expand, key)
		return
	}
	if _, ok := st.expand[key]; !ok {
		st.expand[key] = &expandMotionTrack{expanded: true, start: c.Now()}
	}
}

// spinAngle tracks a repeating 900ms linear spin for key (the prototype's
// @keyframes spin) and asks for frames while running.
func (w *Window) spinAngle(c *ui.Context, key string) float32 {
	st := w.motionState()
	start, ok := st.spinStart[key]
	if !ok || start.IsZero() {
		start = c.Now()
		st.spinStart[key] = start
	}
	if w.effectiveReduceMotion(c) {
		return 0
	}
	c.AnimationFrame()
	return mui.SpinAngle(c.Now().Sub(start), false)
}

// stopSpin clears a spin clock once its control is idle again.
func (w *Window) stopSpin(key string) {
	delete(w.motionState().spinStart, key)
}

// btnSpinAngle tracks the prototype's 720ms button spinner (macBtnSpin).
func (w *Window) btnSpinAngle(c *ui.Context, key string) float32 {
	st := w.motionState()
	start, ok := st.spinStart[key]
	if !ok || start.IsZero() {
		start = c.Now()
		st.spinStart[key] = start
	}
	if w.effectiveReduceMotion(c) {
		return 0
	}
	c.AnimationFrame()
	return mui.BtnSpinAngle(c.Now().Sub(start), false)
}

// winProgressMotion returns the indeterminate top progress bar's translate
// percent and opacity, starting its 1150ms cycle when a refresh begins and
// waking frames while it runs. Reduce Motion holds a full static 60% pill.
func (w *Window) winProgressMotion(c *ui.Context, active bool) (xPercent, opacity float32, show bool) {
	st := w.motionState()
	if !active {
		st.progressOn = false
		st.progressAt = time.Time{}
		return 0, 0, false
	}
	if !st.progressOn || st.progressAt.IsZero() {
		st.progressOn = true
		st.progressAt = c.Now()
	}
	if w.effectiveReduceMotion(c) {
		return 0, 0.6, true
	}
	c.AnimationFrame()
	x, _ := mui.MacProgressX(c.Now().Sub(st.progressAt), false)
	return x, 1, true
}

// startFavPop records an interactive star/favorite press for favPop and its
// confirm ring.
func (w *Window) startFavPop(c *ui.Context, key string) {
	st := w.motionState()
	now := time.Now()
	if c != nil {
		now = c.Now()
	}
	st.starStart[key] = now
	st.ringStart[key] = now
}

// favPopScale returns the current favPop scale for key and asks for frames
// while the 280ms pop runs.
func (w *Window) favPopScale(c *ui.Context, key string) float32 {
	st := w.motionState()
	start, ok := st.starStart[key]
	if !ok || start.IsZero() {
		return 1
	}
	elapsed := c.Now().Sub(start)
	reduce := w.effectiveReduceMotion(c)
	if reduce || elapsed >= mui.MotionFavPop {
		return 1
	}
	if elapsed < 0 {
		elapsed = 0
	}
	c.AnimationFrame()
	return mui.FavPopScale(elapsed, false)
}

// ringConfirm returns the ring's scale and opacity for key, asking for frames
// while the 400ms confirmation ring expands.
func (w *Window) ringConfirmMotion(c *ui.Context, key string) (float32, float32, bool) {
	st := w.motionState()
	start, ok := st.ringStart[key]
	if !ok || start.IsZero() {
		return 1, 0, false
	}
	elapsed := c.Now().Sub(start)
	if w.effectiveReduceMotion(c) || elapsed >= mui.MotionRingConfirm {
		return 1, 0, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	c.AnimationFrame()
	scale, op := mui.RingConfirmMotion(elapsed, false)
	return scale, op, true
}

// startErrShake records an invalid-submit shake for key.
func (w *Window) startErrShake(c *ui.Context, key string) {
	now := time.Now()
	if c != nil {
		now = c.Now()
	}
	w.motionState().shakeStart[key] = now
}

// errShakeX returns errShake's horizontal offset and requests frames while
// the 320ms shake is running.
func (w *Window) errShakeX(c *ui.Context, key string) float32 {
	st := w.motionState()
	start, ok := st.shakeStart[key]
	if !ok || start.IsZero() {
		return 0
	}
	elapsed := c.Now().Sub(start)
	if w.effectiveReduceMotion(c) || elapsed >= mui.MotionErrShake {
		return 0
	}
	if elapsed < 0 {
		elapsed = 0
	}
	c.AnimationFrame()
	return mui.ErrShakeX(elapsed, false)
}

// noteNumRoll watches a numeric value per key and starts numRollUp or
// numRollDown when it changes. The first value seeds the baseline silently.
func (w *Window) noteNumRoll(c *ui.Context, key string, value int) {
	st := w.motionState()
	prev, ok := st.nums[key]
	if !ok {
		st.nums[key] = value
		return
	}
	if prev == value {
		return
	}
	st.nums[key] = value
	st.numRising[key] = value > prev
	st.numStart[key] = c.Now()
}

// numRollMotion returns the roll offset and opacity for key, requesting
// frames while the 240ms roll is running.
func (w *Window) numRollMotion(c *ui.Context, key string) (float32, float32, bool) {
	st := w.motionState()
	start, ok := st.numStart[key]
	if !ok || start.IsZero() {
		return 0, 1, false
	}
	elapsed := c.Now().Sub(start)
	if w.effectiveReduceMotion(c) || elapsed >= mui.MotionNumRoll {
		return 0, 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	c.AnimationFrame()
	dy, op := mui.NumRollMotion(elapsed, st.numRising[key], false)
	return dy, op, true
}

// noteCopied records when the summary copy button entered its copied state.
func (w *Window) noteCopied(key string, at time.Time) {
	if at.IsZero() {
		delete(w.motionState().copyStart, key)
		return
	}
	w.motionState().copyStart[key] = at
}

// checkStrokeProgress returns checkStrokeDraw's progress for key and requests
// frames while the 320ms check draws.
func (w *Window) checkStrokeProgress(c *ui.Context, key string, copiedUntil time.Time) float32 {
	st := w.motionState()
	start, ok := st.copyStart[key]
	if !ok || start.IsZero() {
		return 0
	}
	elapsed := c.Now().Sub(start)
	if w.effectiveReduceMotion(c) {
		return 1
	}
	if elapsed >= mui.MotionCheckDelay+mui.MotionCheckDraw || elapsed < 0 {
		return 1
	}
	c.AnimationFrame()
	return mui.CheckStrokeProgress(elapsed, false)
}

// startThemeReveal begins the 420ms radial wipe from (ox, oy) showing the new
// theme emerging over prevBg. Reduce Motion switches immediately.
func (w *Window) startThemeReveal(c *ui.Context, prevBg, accent ui.Color, ox, oy float32) {
	if c == nil || w.effectiveReduceMotion(c) {
		st := w.motionState()
		st.themeReveal.active = false
		return
	}
	st := w.motionState()
	st.themeReveal = themeRevealState{
		active:  true,
		start:   c.Now(),
		prevBg:  prevBg,
		accent:  accent,
		originX: ox,
		originY: oy,
	}
	c.AnimationFrame()
}

// drawThemeRevealPath paints the active radial reveal mask onto el's DrawOver
// using window-relative coordinates so multiple layers (main window + modal
// panels) share the exact same seamless expanding circle.
func (w *Window) drawThemeRevealPath(c *ui.Context, el ui.Element) {
	st := w.motionState()
	if !st.themeReveal.active {
		return
	}
	tr := st.themeReveal
	elapsed := c.Now().Sub(tr.start)
	if w.effectiveReduceMotion(c) || elapsed >= mui.MotionThemeReveal {
		st.themeReveal.active = false
		return
	}
	c.AnimationFrame()
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		winW, winH := r.X+r.W, r.Y+r.H
		if st.themeReveal.winW > 0 && st.themeReveal.winH > 0 {
			winW, winH = st.themeReveal.winW, st.themeReveal.winH
		}
		ox, oy := tr.originX, tr.originY
		if ox <= 0 && oy <= 0 {
			ox, oy = winW/2, winH/2
		}
		radius, raw, active := mui.ThemeRevealRadius(elapsed, ox, oy, winW, winH, false)
		if !active {
			return
		}
		var mask ui.Path
		mask.MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
		if radius > 0 {
			mask.Circle(ox, oy, radius)
		}
		mask.FillRule(ui.EvenOdd)
		p.FillPath(&mask, tr.prevBg.Alpha(0.92*(1-raw*0.25)))
		if radius > 1 {
			var ring ui.Path
			ring.Circle(ox, oy, radius)
			p.StrokePath(&ring, 2, tr.accent.Alpha(0.38*(1-raw)))
		}
	})
}

// drawThemeRevealOverlay paints the old theme outside the expanding circle on
// a top-most ui.Overlay pass-through layer above the main window, with a subtle
// accent ring along the edge. Modal panels call drawThemeRevealPath directly so
// the circle also sweeps cleanly over the modal surface itself.
func (w *Window) drawThemeRevealOverlay(c *ui.Context, _ ui.Element) {
	st := w.motionState()
	if !st.themeReveal.active {
		return
	}
	tr := st.themeReveal
	elapsed := c.Now().Sub(tr.start)
	if w.effectiveReduceMotion(c) || elapsed >= mui.MotionThemeReveal {
		st.themeReveal.active = false
		return
	}
	c.AnimationFrame()
	ui.Overlay(c, func() {
		overlay := ui.Box(c.Key("theme-reveal-overlay")).Absolute().Fill().
			HitTest(func(_, _ float32, _ ui.Rect) bool { return false })
		if b := overlay.Bounds(); b.W > 0 && b.H > 0 {
			st.themeReveal.winW = b.W
			st.themeReveal.winH = b.H
		}
		w.drawThemeRevealPath(c, overlay)
	})
}

// startCollapse queues a collapseAndRun animation for key before executing
// onDone (remove/unsubscribe/mark-read). Re-triggering an active key is a no-op.
func (w *Window) startCollapse(c *ui.Context, key string, onDone func()) {
	st := w.motionState()
	if st.collapses == nil {
		st.collapses = map[string]*collapseTrack{}
	}
	if _, exists := st.collapses[key]; exists {
		return
	}
	now := time.Now()
	if c != nil {
		now = c.Now()
		c.AnimationFrame()
	}
	st.collapses[key] = &collapseTrack{
		start:  now,
		onDone: onDone,
	}
}

// isCollapsing reports whether key is currently animating a collapseAndRun exit.
func (w *Window) isCollapsing(key string) bool {
	st := w.motionState()
	_, ok := st.collapses[key]
	return ok
}

// applyCollapse applies collapseAndRun scale/opacity/height to el while key is
// collapsing, firing onDone once the animation completes.
func (w *Window) applyCollapse(c *ui.Context, key string, el ui.Element, baseHeight float32) bool {
	st := w.motionState()
	tr, ok := st.collapses[key]
	if !ok {
		return false
	}
	elapsed := c.Now().Sub(tr.start)
	scale, opacity, heightFrac, done := mui.CollapseMotion(elapsed, w.effectiveReduceMotion(c))
	if done {
		delete(st.collapses, key)
		if !tr.fired && tr.onDone != nil {
			tr.fired = true
			tr.onDone()
		}
		return true
	}
	el.Opacity(opacity)
	if scale < 1 {
		el.Scale(scale, scale)
	}
	if baseHeight > 0 && heightFrac < 1 {
		el.Height(baseHeight * heightFrac).Clip()
	}
	c.AnimationFrame()
	return false
}

// sidebarToggleMotion returns the animated width fraction and opacity for the
// main sidebar (220ms EaseDrawer width, 140ms linear opacity).
func (w *Window) sidebarToggleMotion(c *ui.Context, hidden bool) (widthFrac, opacity float32, anim bool) {
	st := w.motionState()
	if !st.sbSeen {
		st.sbSeen = true
		st.sbLastHidden = hidden
		if hidden {
			return 0, 0, false
		}
		return 1, 1, false
	}
	if st.sbLastHidden != hidden {
		st.sbLastHidden = hidden
		st.sbOpening = !hidden
		st.sbToggleStart = c.Now()
	}
	if st.sbToggleStart.IsZero() {
		if hidden {
			return 0, 0, false
		}
		return 1, 1, false
	}
	elapsed := c.Now().Sub(st.sbToggleStart)
	wf, op, animating := mui.SidebarToggleMotion(elapsed, st.sbOpening, w.effectiveReduceMotion(c))
	if animating {
		c.AnimationFrame()
	}
	return wf, op, animating
}

// copySwapIcon renders the prototype's .copy-swap-host: the old icon blurs out
// and shrinks to 0.62x while the checkmark blurs in from 0.7x and draws its
// stroke over 60ms delay + 320ms ease-out.
func (w *Window) copySwapIcon(c *ui.Context, key string, oldIcon *ui.SVG, oldColor, checkColor ui.Color, size float32, copied bool) {
	st := w.motionState()
	start, hasStart := st.copyStart[key]
	if copied && !hasStart {
		start = c.Now()
		st.copyStart[key] = start
		hasStart = true
	}
	if !copied && !hasStart {
		ui.Icon(c, oldIcon).Size(size, size).TextColor(oldColor).Role(ui.RoleNone)
		return
	}
	elapsed := c.Now().Sub(start)
	if !copied {
		delete(st.copyStart, key)
		ui.Icon(c, oldIcon).Size(size, size).TextColor(oldColor).Role(ui.RoleNone)
		return
	}
	reduce := w.effectiveReduceMotion(c)
	oldScale, oldOp, oldBlur, checkScale, checkOp, checkBlur, stroke := mui.CopySwapMotion(elapsed, reduce)
	if !reduce && elapsed < mui.MotionCopySwap+mui.MotionCheckDelay+mui.MotionCheckDraw {
		c.AnimationFrame()
	}
	ui.Box(c.Key("copy-swap:"+key)).Size(size, size).Center().Children(func() {
		if oldOp > 0.01 {
			oldEl := ui.Box(c.Key("copy-old:"+key)).Absolute().Size(size, size).Center().
				Opacity(oldOp).Scale(oldScale, oldScale)
			if oldBlur > 0.05 && !reduce {
				oldEl.Blur(oldBlur)
			}
			oldEl.Children(func() {
				ui.Icon(c, oldIcon).Size(size, size).TextColor(oldColor).Role(ui.RoleNone)
			})
		}
		if checkOp > 0.01 {
			checkEl := ui.Box(c.Key("copy-check:"+key)).Absolute().Size(size, size).
				Opacity(checkOp).Scale(checkScale, checkScale)
			if checkBlur > 0.05 && !reduce {
				checkEl.Blur(checkBlur)
			}
			checkEl.Draw(func(p *ui.Painter, r ui.Rect) {
				if stroke <= 0 {
					return
				}
				// Checkmark path (20,6)→(9,17)→(4,12) scaled from 24x24 viewBox.
				pts := [3][2]float32{
					{r.X + r.W*(4.0/24.0), r.Y + r.H*(12.0/24.0)},
					{r.X + r.W*(9.0/24.0), r.Y + r.H*(17.0/24.0)},
					{r.X + r.W*(20.0/24.0), r.Y + r.H*(6.0/24.0)},
				}
				seg1 := float32(0.35)
				if stroke <= seg1 {
					q := stroke / seg1
					cur := [2]float32{pts[0][0] + (pts[1][0]-pts[0][0])*q, pts[0][1] + (pts[1][1]-pts[0][1])*q}
					p.StrokePolyline([][2]float32{pts[0], cur}, max(1.5, size*0.14), checkColor)
					return
				}
				q := (stroke - seg1) / (1 - seg1)
				cur := [2]float32{pts[1][0] + (pts[2][0]-pts[1][0])*q, pts[1][1] + (pts[2][1]-pts[1][1])*q}
				p.StrokePolyline([][2]float32{pts[0], pts[1], cur}, max(1.5, size*0.14), checkColor)
			})
		}
	})
}

func (w *Window) sidebarStatusFooter(c *ui.Context, t mui.Tokens) {
	if w.app == nil {
		return
	}
	zh := localeIsChinese(c.Locale())
	ws := w.activeWorkspaceName()

	if ws == WorkspaceWeChatNotes {
		w.wereadSidebarFooter(c, t, zh)
		return
	}

	refreshing := false
	hasError := false
	subText := ""
	countText := ""
	switch ws {
	case WorkspaceRSS:
		refreshing = w.railRefresh.rss
		count := len(w.app.RSSArticles)
		countText = fmt.Sprintf("%d %s", count, zhText(zh, "篇", "articles"))
		n := len(w.app.RSSFeeds)
		subText = fmt.Sprintf("%d feed%s", n, plural(n))
		if zh {
			subText = fmt.Sprintf("%d 个订阅源", n)
		}
	case WorkspaceReadLater:
		refreshing = w.railRefresh.readLater
		count := len(w.app.ReadLaterItems)
		countText = fmt.Sprintf("%d %s", count, zhText(zh, "篇", "saved"))
		subText = "127.0.0.1:17832"
	default:
		refreshing = w.app.Busy
		hasError = w.app.BackfillErr != "" || len(w.app.settingsSnapshot().RecentFailures) > 0
		counts := w.sidebarCounts()
		countText = fmt.Sprintf("%d %s", counts.videos, zhText(zh, "条", "items"))
		n := len(w.app.Channels)
		subText = fmt.Sprintf("%d channel%s", n, plural(n))
		if zh {
			subText = fmt.Sprintf("%d 个频道", n)
		}
	}

	dotColor := t.Success
	readyText := zhText(zh, "本地库就绪", "Local library ready")
	switch {
	case refreshing:
		dotColor = t.Accent
		readyText = zhText(zh, "正在刷新…", "Refreshing…")
	case w.offline:
		dotColor = t.Warning
		readyText = zhText(zh, "离线 · 本地可读", "Offline · cached")
	case hasError:
		dotColor = t.Danger
		readyText = zhText(zh, "上次同步异常", "Sync error")
	}

	syncMeta := zhText(zh, "已同步", "Synced")
	if w.offline {
		syncMeta = zhText(zh, "缓存只读", "Cached")
	}

	footerLabel := zhText(zh, "侧栏状态", "Sidebar status")

	footer := ui.Column(c.Key("sidebar-status-footer")).FillWidth().Shrink(0).
		Padding(mui.Space(2.5), mui.Space(2.5), mui.Space(2.5)).
		Role(ui.RoleGroup).Label(footerLabel)
	footer.Draw(func(p *ui.Painter, box ui.Rect) {
		p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	footer.Children(func() {
		card := ui.Column(c.Key("sidebar-status-card")).FillWidth().
			Padding(mui.Space(2.5), 11).Gap(mui.Space(2)).
			Radius(10).Background(t.Surface).
			Border(mui.Hairline, t.BorderSoft)
		card.Children(func() {
			// Top row: status dot + state label + neutral count pill
			ui.Row(c.Key("sidebar-status-top")).FillWidth().Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Row(c.Key("sidebar-status-title-row")).Grow(1).MinWidth(0).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(6.5).Height(6.5).Radius(3.25).Background(dotColor).Shrink(0)
					mui.Control.Apply(ui.Text(c, readyText)).FontSize(11.5).FontWeight(600).TextColor(t.Text).SingleLine()
				})
				pill := ui.Row(c.Key("sidebar-status-count")).
					Padding(1.5, 6).Radius(999).Background(t.SurfaceAlt).
					Border(mui.Hairline, t.BorderSoft).AlignItems(ui.Center).Shrink(0)
				countValue := 0
				fmt.Sscanf(countText, "%d", &countValue)
				rollKey := "sidebar-status-count:" + string(ws)
				w.noteNumRoll(c, rollKey, countValue)
				dy, op, _ := w.numRollMotion(c, rollKey)
				pill.Children(func() {
					mui.Metadata.Apply(ui.Text(c, countText)).FontSize(10.5).FontWeight(500).TextColor(t.Muted).SingleLine().
						Translate(0, dy).Opacity(op)
				})
			})

			// Second row: subText + mono Synced/Cached
			meta := ui.Row(c.Key("sidebar-status-meta-row")).FillWidth().Gap(mui.Space(1.5)).
				Padding(7, 0, 0, 0).AlignItems(ui.Center)
			meta.Draw(func(p *ui.Painter, box ui.Rect) {
				p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mui.Hairline}, t.BorderSoft, 0)
			})
			meta.Children(func() {
				mui.Metadata.Apply(ui.Text(c, subText)).FontSize(10.5).TextColor(t.Muted).SingleLine().Grow(1).MinWidth(0)
				mui.MonospacePath.Apply(ui.Text(c, syncMeta)).FontSize(10).TextColor(t.Muted).Opacity(0.78).SingleLine().Shrink(0)
			})

			if ws == WorkspaceReadLater {
				ext := ui.Column(c.Key("readlater-status-ext")).FillWidth().Gap(5).
					Padding(8, 0, 0, 0)
				ext.Draw(func(p *ui.Painter, box ui.Rect) {
					p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mui.Hairline}, t.BorderSoft, 0)
				})
				ext.Children(func() {
					ui.Row(c.Key("readlater-ext-max-row")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, zhText(zh, "沉浸最大化阅读", "Maximize reader")).FontSize(11).TextColor(t.Muted).SingleLine().Grow(1).MinWidth(0)
						kbd := ui.Row(c).Padding(2.5, 5).Radius(4).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).Shrink(0)
						kbd.Children(func() {
							mui.MonospacePath.Apply(ui.Text(c, "Enter")).FontSize(9.5).TextColor(t.Text).SingleLine()
						})
					})
					ui.Row(c.Key("readlater-ext-ff-row")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(5.5).Height(5.5).Radius(2.75).Background(t.Success).Shrink(0)
							ui.Text(c, zhText(zh, "火狐扩展已就绪", "Firefox extension")).FontSize(11).TextColor(t.Muted).SingleLine()
						})
						mui.MonospacePath.Apply(ui.Text(c, ":17832")).FontSize(10).TextColor(t.Text).SingleLine().Shrink(0)
					})
				})
			}
		})
	})
}

func (w *Window) videosSidebar(c *ui.Context, t mui.Tokens, sidebar ui.Element) {
	nav := &sidebarNav{w: w, focus: w.sidebarFocus, actions: map[string]func(){}}
	w.sidebarFocus = ""
	counts := w.sidebarCounts()
	var drag groupDragFrame
	var chDrag channelDragFrame

	// The Library heading stays pinned at the top of the sidebar; only the
	// destination and channel list scrolls beneath it. The scroll container is
	// keyed and tracked per workspace, so switching pages keeps each page's own
	// scroll place.
	focusSearch := w.focusSearch
	w.focusSearch = false
	if focusSearch {
		w.videoSearchOpen = true
	}
	sidebar.Children(func() {
		pinned := ui.Column(c.Key("videos-sidebar-pinned")).FillWidth().Shrink(0).
			Padding(0, mui.Space(2))
		pinned.Children(func() {
			sectionHeader(c, t, libraryHeader(c.Locale()))
			if w.videoSearchOpen && w.app != nil {
				label := "Search videos"
				if localeIsChinese(c.Locale()) {
					label = "搜索视频"
				}
				ui.Column(c.Key("videos-sidebar-search")).FillWidth().Shrink(0).
					Padding(mui.Space(0.5), 0, mui.Space(1.5)).Children(func() {
					field := ui.SearchField(c.Key("video-search"), &w.app.Search).
						FillWidth().Height(toolbarControl).FontSize(mui.Control.Size).
						Placeholder(label).Label(label)
					field.OnShortcut(0, ui.KeyEnter, func() {
						// Commit the in-place query and tuck the input away so
						// the filtered grid matches the prototype; reopening
						// search brings the query back for editing.
						w.videoSearchOpen = false
						w.invalidateMainWindow()
					})
					if focusSearch {
						field.Focus()
					}
				})
			}
		})
		ui.Scroll(c.Key("videos-sidebar-scroll")).Grow(1).MinHeight(0).Clip().
			TrackScroll(w.workspaceSidebarScroll(WorkspaceVideos)).
			Padding(mui.FocusRingGap+mui.FocusRing, mui.Space(2), mui.Space(2)+mui.ScrollBottomInset).Children(func() {
			nav.row(c, t, mui.SidebarRow{
				Key: "all", Label: allVideosLabel(c.Locale()), Symbol: "play.rectangle", Count: fmt.Sprintf("%d", counts.total),
				Selected: w.app.Selected == "all",
				OnClick: func() {
					if w.renamingGroupID != "" {
						w.commitRenameGroup(w.renamingGroupID, w.renamingGroupName)
					}
					w.app.SelectDestination("all")
				},
				OnContextMenu: func(m *ui.Menu) {
					label := "Mark all watched"
					if localeIsChinese(c.Locale()) {
						label = "全部标记已看"
					}
					if m.Item(label).Chosen() {
						w.confirmMarkAllVideosRead(c, allVideosLabel(c.Locale()), w.app.Videos)
					}
				},
			})
			nav.row(c, t, mui.SidebarRow{
				Key: "favorites", Label: favoritesLabel(c.Locale()), Symbol: "star", Count: fmt.Sprintf("%d", counts.favorites),
				Selected: w.app.Selected == "favorites",
				OnClick: func() {
					if w.renamingGroupID != "" {
						w.commitRenameGroup(w.renamingGroupID, w.renamingGroupName)
					}
					w.app.SelectDestination("favorites")
				},
			})
			if len(w.app.Groups) > 0 {
				sectionHeaderWithCount(c, t, groupsHeader(c.Locale()), fmt.Sprintf("%d", len(w.app.Groups)))
			}
			for i, g := range w.app.Groups {
				w.groupSection(c, t, g, i, nav, counts, &drag, &chDrag)
			}
			grouped := groupedChannelIDs(w.app.Groups)
			ungrouped := make([]core.Channel, 0, len(w.app.Channels))
			for _, ch := range w.app.Channels {
				if !grouped[ch.ID] {
					ungrouped = append(ungrouped, ch)
				}
			}

			channelDragActive := chDrag.alive || w.channelDraggingID != ""

			if len(w.app.Channels) == 0 {
				mui.SidebarEmpty(c, t, func() { w.importOPML(c) })
			} else if len(ungrouped) > 0 {
				ungroupedBlock := ui.Column(c.Key("ungrouped-block")).FillWidth()
				draggedChan, chanOver := ui.DragOver[channelDrag](ungroupedBlock)
				droppedChan, chanDropped := ui.Drop[channelDrag](ungroupedBlock)
				if chanDropped && !w.channelIsUngrouped(droppedChan.ID) {
					w.moveChannelToGroup(c, droppedChan.ID, "")
				}
				dropHover := chanOver && !w.channelIsUngrouped(draggedChan.ID)

				ungroupedBlock.Children(func() {
					if dropHover {
						w.renderUngroupedDropRow(c, t, true)
					} else {
						sectionHeader(c, t, ungroupedHeader(c.Locale()))
					}
					for _, ch := range ungrouped {
						ch := ch
						w.renderChannelRow(c, t, nav, ch, "all-channels:"+ch.ID, counts.perChannel[ch.ID], &chDrag)
					}
				})
			} else if channelDragActive {
				ungroupedStrip := ui.Column(c.Key("ungrouped-drop-strip")).FillWidth()
				draggedChan, chanOver := ui.DragOver[channelDrag](ungroupedStrip)
				droppedChan, chanDropped := ui.Drop[channelDrag](ungroupedStrip)
				if chanDropped && !w.channelIsUngrouped(droppedChan.ID) {
					w.moveChannelToGroup(c, droppedChan.ID, "")
				}
				dropHover := chanOver && !w.channelIsUngrouped(draggedChan.ID)

				ungroupedStrip.Children(func() {
					w.renderUngroupedDropRow(c, t, dropHover)
				})
			}
		})
	})
	w.settleGroupDrag(c, &drag)
	if chDrag.alive {
		w.channelDraggingID = chDrag.channelID
	} else {
		w.channelDraggingID = ""
	}
	if nav.focused != "" && nav.focused != w.sidebarKeyboard {
		w.sidebarKeyboard = ""
	}
	// Up and Down move the sidebar's selection. MyGo routes a shortcut to the
	// element whose subtree holds the focus, so the keys work from any row
	// and never leak into the grid or the toolbar.
	sidebar.OnShortcut(0, ui.KeyDown, nav.move(1))
	sidebar.OnShortcut(0, ui.KeyUp, nav.move(-1))
}

// sidebarMenuWidth is the plus menu's panel width, shared by the rail's
// quick add menu.
const sidebarMenuWidth float32 = 196

// newGroupFromMenu appends a group and puts it straight into the sidebar's
// inline rename, which stays the app's one naming surface for a group.
func (w *Window) newGroupFromMenu(c *ui.Context) {
	group, err := w.app.CreateGroup(defaultNewGroupName(c.Locale()))
	if err != nil {
		w.toast(c, sidebarMenuCopy(c.Locale()).groupSaveFailed, true)
		return
	}
	w.renamingGroupNew = group.ID
	w.startRenameGroup(group.ID, group.Name)
	c.Invalidate()
}

// groupedChannelIDs is the set of every channel that appears in a group.
// Group membership is authoritative: a channel listed in a group is shown
// there alone, never again at the foot of the sidebar.
func groupedChannelIDs(groups []core.ChannelGroup) map[string]bool {
	ids := make(map[string]bool)
	for _, g := range groups {
		for _, id := range g.ChannelIDs {
			ids[id] = true
		}
	}
	return ids
}

// ungroupedHeader names the section for channels in no group. The app's copy
// is English; a Chinese locale gets the agreed translation.
func ungroupedHeader(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "未分组"
	}
	return "Ungrouped"
}

// libraryHeader, allVideosLabel, favoritesLabel, and groupsHeader name the
// videos sidebar's fixed rows and section header in the reader's language,
// matching folio-macos-clean.html.
func libraryHeader(locale string) string {
	if localeIsChinese(locale) {
		return "视频订阅"
	}
	return "Library"
}

func allVideosLabel(locale string) string {
	if localeIsChinese(locale) {
		return "全部视频"
	}
	return "All Videos"
}

func favoritesLabel(locale string) string {
	if localeIsChinese(locale) {
		return "收藏视频"
	}
	return "Favorites"
}

func groupsHeader(locale string) string {
	if localeIsChinese(locale) {
		return "频道分组"
	}
	return "Groups"
}

func libraryActionsLabel(locale string) string {
	if localeIsChinese(locale) {
		return "资料库操作"
	}
	return "Library actions"
}

func newGroupOrSubscriptionLabel(locale string) string {
	if localeIsChinese(locale) {
		return "新建分组或订阅"
	}
	return "New group or subscription"
}

// moveHereLabel returns the label for the drop target badge when hovering a valid group.
func moveHereLabel(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "+ 移入此组"
	}
	return "+ Move here"
}

// renameMenuLabel returns the context menu item label for renaming groups.
func renameMenuLabel(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "重命名"
	}
	return "Rename"
}

// unsubscribeMenuLabel returns the context menu item label for unsubscribing channels.
func unsubscribeMenuLabel(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "取消订阅"
	}
	return "Unsubscribe"
}

type unsubscribeDialogCopy struct {
	title      string
	detail     string
	cancelBtn  string
	confirmBtn string
}

func unsubscribeCopy(locale, channelTitle string) unsubscribeDialogCopy {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return unsubscribeDialogCopy{
			title:      fmt.Sprintf("取消订阅 %s？", channelTitle),
			detail:     "该频道及其未收藏的视频将从本地列表中移除。",
			cancelBtn:  "取消",
			confirmBtn: "取消订阅",
		}
	}
	return unsubscribeDialogCopy{
		title:      fmt.Sprintf("Unsubscribe from %s?", channelTitle),
		detail:     "This channel and its un-favorited videos will be removed from your library.",
		cancelBtn:  "Cancel",
		confirmBtn: "Unsubscribe",
	}
}

var dialogMessage = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
	return mygo.Dialog.Message(opts)
}

type confirmMarkAllData struct {
	open   bool
	scope  string
	unread int
	videos []core.Video
}

var (
	confirmMarkAllMu     sync.Mutex
	confirmMarkAllStates = map[*Window]*confirmMarkAllData{}
)

func (w *Window) confirmMarkAllState() *confirmMarkAllData {
	confirmMarkAllMu.Lock()
	defer confirmMarkAllMu.Unlock()
	st, ok := confirmMarkAllStates[w]
	if !ok {
		st = &confirmMarkAllData{}
		confirmMarkAllStates[w] = st
	}
	return st
}

// confirmMarkAllVideosRead opens an in-window L2 confirmation modal before
// marking every unread video in scope as read (mac-modal-confirm-mark-all).
func (w *Window) confirmMarkAllVideosRead(c *ui.Context, scope string, videos []core.Video) {
	unread := 0
	for _, v := range videos {
		if !w.app.Sync.IsRead(v.ID) {
			unread++
		}
	}
	if unread == 0 {
		w.toast(c, videoBulkReadToast(effectiveLocale(), 0), false)
		return
	}
	st := w.confirmMarkAllState()
	st.open = true
	st.scope = scope
	st.unread = unread
	st.videos = append([]core.Video(nil), videos...)
	if c != nil {
		c.Invalidate()
	}
	w.invalidateMainWindow()
}

func (w *Window) confirmMarkAllModal(c *ui.Context, t mui.Tokens) {
	st := w.confirmMarkAllState()
	if !st.open {
		return
	}
	zh := localeIsChinese(c.Locale())
	title := "Mark all as read?"
	body := fmt.Sprintf("This will mark all %d unread videos as read. You can restore any video to unread individually later.", st.unread)
	cancelLabel, okLabel := "Cancel", "Confirm"
	if zh {
		title = "全部标为已读？"
		body = fmt.Sprintf("将把当前 %d 条未看视频全部标记为已读，之后仍可单条恢复未看。", st.unread)
		cancelLabel, okLabel = "取消", "确定"
	}
	reduce := w.effectiveReduceMotion(c)
	overlay := ui.Column(c.Key("confirm-mark-all-overlay")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Center().Padding(mui.Space(4))
	overlay.Material(scrimMaterial{
		blur:       6,
		scrim:      t.ModalScrim,
		reduceMove: reduce,
		reduceTran: c.Preferences().ReduceTransparency,
	})
	if overlay.Clicked() {
		st.open = false
		c.Invalidate()
		return
	}
	overlay.Children(func() {
		sheet := ui.Column(c.Key("confirm-mark-all-sheet")).Width(400).MaxWidth(400).
			Radius(mui.RadiusWindow).Clip().
			Background(t.Surface).Border(mui.Hairline, t.Border).
			Role(ui.RoleDialog).Label(title)
		sheet = mui.ApplyShadowSpec(sheet, mui.L2Shadow(t.Dark))
		sheet.OnShortcut(0, ui.KeyEscape, func() {
			st.open = false
			c.Invalidate()
		})
		sheet.Children(func() {
			head := ui.Row(c.Key("confirm-mark-all-head")).FillWidth().Shrink(0).
				Padding(14, 16, 12, 16).AlignItems(ui.Center).Justify(ui.SpaceBetween)
			head.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
			})
			head.Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(t.Text).SingleLine()
				closeBtn := ui.ButtonBase(c.Key("confirm-mark-all-close")).Width(28).Height(28).Center().
					Radius(mui.RadiusControl).Cursor(ui.CursorPointer).Label(settingsCloseLabel(c.Locale())).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Transition(mui.Fade)
				if closeBtn.Hovered() {
					closeBtn.Background(t.SurfaceHover)
				}
				closeBtn.Children(func() {
					ui.Icon(c, mui.IconClose).Size(16, 16).TextColor(t.Muted).Role(ui.RoleNone)
				})
				if closeBtn.Clicked() {
					st.open = false
					c.Invalidate()
				}
			})
			ui.Column(c.Key("confirm-mark-all-body")).FillWidth().Padding(16).Children(func() {
				ui.Text(c, body).FontSize(13).TextColor(t.Muted).LineHeight(1.48).Wrap()
			})
			foot := ui.Row(c.Key("confirm-mark-all-foot")).FillWidth().Shrink(0).
				Padding(12, 16).AlignItems(ui.Center).Justify(ui.End).Gap(8).
				Background(t.SurfaceAlt)
			foot.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
			})
			foot.Children(func() {
				cancelBtn := ui.ButtonBase(c.Key("confirm-mark-all-cancel")).Height(28).Padding(0, 12).
					Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
					Cursor(ui.CursorPointer).Label(cancelLabel)
				cancelBtn.Children(func() {
					ui.Text(c, cancelLabel).FontSize(12.5).FontWeight(500).TextColor(t.Text).SingleLine()
				})
				if cancelBtn.Clicked() {
					st.open = false
					c.Invalidate()
				}
				okBtn := ui.ButtonBase(c.Key("confirm-mark-all-ok")).Height(28).Padding(0, 12).
					Radius(mui.RadiusControl).Background(t.Accent).
					Cursor(ui.CursorPointer).Label(okLabel)
				okBtn.Children(func() {
					ui.Text(c, okLabel).FontSize(12.5).FontWeight(600).TextColor(t.AccentText).SingleLine()
				})
				if okBtn.Clicked() {
					videos := st.videos
					st.open = false
					st.videos = nil
					w.app.MarkAllVideosRead(videos)
					w.toast(c, videoBulkReadToast(c.Locale(), st.unread), false)
					c.Invalidate()
					w.invalidateMainWindow()
				}
			})
		})
	})
}

type customToastItem struct {
	id      int
	title   string
	isError bool
	start   time.Time
	until   time.Time
}

var (
	toastStackMu   sync.Mutex
	toastStackSeq  int
	toastStackData = map[*Window][]customToastItem{}
)

func (w *Window) enqueueCustomToast(msg string, isError bool, now time.Time) {
	if strings.TrimSpace(msg) == "" {
		return
	}
	toastStackMu.Lock()
	defer toastStackMu.Unlock()
	toastStackSeq++
	items := append(toastStackData[w], customToastItem{
		id:      toastStackSeq,
		title:   msg,
		isError: isError,
		start:   now,
		until:   now.Add(2600 * time.Millisecond),
	})
	if len(items) > 3 {
		items = items[len(items)-3:]
	}
	toastStackData[w] = items
}

func (w *Window) customToastStack(c *ui.Context, t mui.Tokens) {
	now := c.Now()
	toastStackMu.Lock()
	raw := toastStackData[w]
	kept := raw[:0]
	for _, it := range raw {
		if now.Before(it.until) {
			kept = append(kept, it)
		}
	}
	toastStackData[w] = kept
	items := append([]customToastItem(nil), kept...)
	toastStackMu.Unlock()
	if len(items) == 0 {
		return
	}
	reduce := w.effectiveReduceMotion(c)
	c.After(120 * time.Millisecond)
	ui.Column(c.Key("mac-toast-stack")).Absolute().Right(18).Bottom(16).
		Gap(8).AlignItems(ui.End).IgnoreInput(true).ZIndex(90).
		Role(ui.RoleStatus).Children(func() {
		for _, it := range items {
			scale, dy, op := mui.ToastMotion(now.Sub(it.start), reduce)
			if !reduce && now.Sub(it.start) < mui.MotionToastJelly {
				c.AnimationFrame()
			}
			bg := ui.Hex("#1f2023")
			if t.Dark {
				bg = ui.Hex("#323438")
			}
			if it.isError {
				bg = t.Danger
			}
			card := ui.Row(c.Key(fmt.Sprintf("mac-toast-%d", it.id))).
				MaxWidth(284).Padding(9, 13).Radius(mui.RadiusNotice).
				Background(bg).Shadow(0, 8, 22, -4, ui.RGBA(0, 0, 0, 0.30)).
				AlignItems(ui.Center).Gap(8).Opacity(op)
			if scale != 1 {
				card.Scale(scale, scale)
			}
			if dy != 0 {
				card.Translate(0, dy)
			}
			card.Children(func() {
				ui.Text(c, it.title).FontSize(12.5).FontWeight(500).TextColor(ui.Hex("#ffffff")).SingleLine()
			})
		}
	})
}

// trackChannelHover tracks how long a channel row has been hovered so the
// quick unsubscribe action appears only after a 450ms hover delay. It returns
// whether the action should render and how long until the delay completes.
func trackChannelHover(st *sidebarHoverState, channelID string, hovered bool, now time.Time) (bool, time.Duration) {
	if hovered {
		if st.channelID != channelID || st.startedAt.IsZero() {
			st.channelID = channelID
			st.startedAt = now
			return false, channelHoverUnsubDelay
		}
		elapsed := now.Sub(st.startedAt)
		if elapsed >= channelHoverUnsubDelay {
			return true, 0
		}
		return false, channelHoverUnsubDelay - elapsed
	}
	if st.channelID == channelID {
		st.channelID = ""
		st.startedAt = time.Time{}
	}
	return false, 0
}

// renderChannelRow builds one video channel row and overlays a compact
// unsubscribe button at its trailing edge once hovered for 450ms. The wrapper
// keeps the button visible as the pointer moves from the row onto the button.
func (w *Window) renderChannelRow(c *ui.Context, t mui.Tokens, nav *sidebarNav, ch core.Channel, rowKey string, count int, chDrag *channelDragFrame) bool {
	st := w.sidebarHover()
	slot := ui.Row(c.Key(rowKey + ":hover-wrap")).FillWidth().AlignItems(ui.Center)
	hovered := slot.Hovered() && w.channelDraggingID == ""
	showUnsub, wait := trackChannelHover(st, rowKey, hovered, c.Now())
	if wait > 0 {
		c.After(wait)
	}
	var row ui.Element
	w.noteNumRoll(c, "ch-count:"+ch.ID, count)
	cntDY, cntOp, cntRoll := w.numRollMotion(c, "ch-count:"+ch.ID)
	countText := fmt.Sprintf("%d", count)
	if showUnsub {
		countText = ""
	}
	slot.Children(func() {
		row = nav.row(c, t, mui.SidebarRow{
			Key: rowKey, Label: ch.Title, Channel: true, Avatar: ch.AvatarURL,
			Count:        countText,
			CountRoll:    cntRoll,
			CountDY:      cntDY,
			CountOpacity: cntOp,
			Selected:     w.app.Selected == "channel:"+ch.ID,
			OnClick: func() {
				if w.renamingGroupID != "" {
					w.commitRenameGroup(w.renamingGroupID, w.renamingGroupName)
				}
				w.app.SelectDestination("channel:" + ch.ID)
			},
			OnContextMenu: func(m *ui.Menu) {
				if m.Item(unsubscribeMenuLabel(c.Locale())).Chosen() {
					w.confirmUnsubscribeChannel(c, ch)
				}
			},
		})
		row.Drag(channelDrag{ID: ch.ID})
		if row.Dragging() {
			chDrag.alive = true
			chDrag.channelID = ch.ID
			row.Opacity(0.4)
		}
		if showUnsub {
			label := "Unsubscribe"
			if localeIsChinese(c.Locale()) {
				label = "取消订阅"
			}
			unsubBtn := ui.ButtonBase(c.Key(rowKey+":unsub")).Absolute().Right(5).
				Top((mui.SidebarChannelRowHeight+2-22)/2).Size(22, 22).Radius(6).
				Background(ui.Color{}).Border(0, ui.Color{}).ZIndex(3).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
			unsubBtn.Children(func() {
				sfsymbols.Symbol(c, "trash").Size(13).Color(t.Danger).Element.Role(ui.RoleNone)
			})
			unsubBtn.OnClick(func() {
				w.confirmUnsubscribeChannel(c, ch)
			})
		}
	})
	rowFocused := row.Focused()
	_ = wait
	if rowFocused {
		slot.ZIndex(1)
	}
	w.applyCollapse(c, "ch-row:"+ch.ID, slot, mui.SidebarChannelRowHeight+2)
	return rowFocused
}

// confirmUnsubscribeChannel displays a confirmation dialog and unsubscribes the
// channel if confirmed, preserving favorited videos.
func (w *Window) confirmUnsubscribeChannel(c *ui.Context, ch core.Channel) {
	words := unsubscribeCopy(c.Locale(), ch.Title)
	result, err := dialogMessage(mygo.MessageOptions{
		Parent:             w.dialogParent(),
		Type:               mygo.MessageWarning,
		Title:              words.title,
		Message:            words.title,
		Detail:             words.detail,
		Buttons:            []string{words.cancelBtn, words.confirmBtn},
		DefaultButton:      0,
		CancelButton:       0,
		DestructiveButtons: []int{1},
	})
	if err != nil || result.Button != 1 {
		return
	}
	locale := c.Locale()
	w.startCollapse(c, "ch-row:"+ch.ID, func() {
		if err := w.app.UnsubscribeChannel(ch.ID); err != nil {
			msg := "Unsubscribe failed: " + err.Error()
			if localeIsChinese(locale) {
				msg = "取消订阅失败：" + err.Error()
			}
			w.toast(nil, msg, true)
			return
		}
		w.invalidateMainWindow()
		w.refreshSettingsWindow()
	})
	c.Invalidate()
}

// sidebarNav keeps the sidebar's keyboard order for one frame. Rows register
// themselves as they build, so Up and Down can move the selection from the
// focused row to the next navigable row.
type sidebarNav struct {
	w       *Window
	keys    []string          // every focusable row, in visual order
	actions map[string]func() // row key -> the action its click runs
	focus   string            // row to take the focus in this frame
	at      int               // index into keys of the row that reported focus
	focused string            // row that actually has the focus this frame
}

// row builds a row and adds it to the keyboard order, returning the element so
// a caller can make it a drag source. A row with an action opens the same
// selection whether it is clicked, opened with Return, or reached with Up or
// Down.
func (n *sidebarNav) row(c *ui.Context, t mui.Tokens, r mui.SidebarRow) ui.Element {
	key := r.Key
	if r.OnClick != nil {
		action := r.OnClick
		r.OnClick = func() {
			n.clearKeyboardFocus()
			action()
		}
		if !r.Renaming {
			n.actions[key] = action
		}
	}
	el := r.Build(c, t)
	if n.focus == key && !r.Renaming {
		el.Focus()
		if el.Focused() {
			n.w.sidebarKeyboard = key
		}
	}
	if n.w.sidebarKeyboard == key && el.Focused() {
		// The row owns the ring for arrow-driven focus: the raised layer
		// keeps its 3 pt offset above the next row's background on the same
		// frame as the move.
		el.ZIndex(1)
		el.DrawOver(func(p *ui.Painter, box ui.Rect) {
			if n.w.sidebarKeyboard != key || !el.Focused() {
				return
			}
			d := mui.FocusRingGap + mui.FocusRing
			p.Stroke(ui.Rect{X: box.X - d, Y: box.Y - d, W: box.W + 2*d, H: box.H + 2*d}, t.Focus, mui.RadiusControl+d, mui.FocusRing)
		})
	}
	n.observe(el, key)
	return el
}

// observe records a built row and notes which row has the focus this frame.
func (n *sidebarNav) observe(el ui.Element, key string) {
	if el.Focused() {
		n.at = len(n.keys)
		n.focused = key
	}
	n.keys = append(n.keys, key)
}

func (n *sidebarNav) clearKeyboardFocus() {
	n.w.sidebarFocus = ""
	n.w.sidebarKeyboard = ""
}

// move returns the Up or Down handler: it walks from the focused row in the
// direction delta, stops at the first row that navigates, and runs that row's
// action so the arrows and the pointer share one activation path.
func (n *sidebarNav) move(delta int) func() {
	return func() {
		if n.at < 0 {
			return
		}
		for i := n.at + delta; i >= 0 && i < len(n.keys); i += delta {
			key := n.keys[i]
			action, ok := n.actions[key]
			if !ok {
				continue
			}
			n.w.sidebarFocus = key
			action()
			return
		}
	}
}

// groupSection lays one group out as a block: its fold row, which is the drag
// handle that reorders the groups, over the channels it holds. The block is
// keyed by the group, so a drag moves it with its rows' state, and it is the
// destination a dragged group drops on, so a folded-out group answers anywhere
// over its channels rather than only over its row.
func (w *Window) groupSection(c *ui.Context, t mui.Tokens, g core.ChannelGroup, index int, nav *sidebarNav, counts sidebarCounts, drag *groupDragFrame, chDrag *channelDragFrame) {
	collapsed := w.app.GroupCollapsed(g.ID)
	focused := false
	block := ui.Column(c.Key("group-channel-drop:" + g.ID)).FillWidth()
	renaming := w.renamingGroupID == g.ID
	// Check channel drop target on this group block
	draggedChan, chanOver := ui.DragOver[channelDrag](block)
	droppedChan, chanDropped := ui.Drop[channelDrag](block)
	if chanDropped && !w.channelOnlyInGroup(droppedChan.ID, g.ID) {
		w.moveChannelToGroup(c, droppedChan.ID, g.ID)
	}
	validDropTarget := !renaming && chanOver && !w.channelOnlyInGroup(draggedChan.ID, g.ID)

	block.Children(func() {
		section := ui.Column(c.Key("group-block:" + g.ID)).FillWidth()
		section.Children(func() {
			row := nav.row(c, t, mui.SidebarRow{
				Key: "group:" + g.ID, Label: g.Name, Count: fmt.Sprintf("%d", counts.group(g.ChannelIDs)),
				Fold: true, Grip: true, Expanded: !collapsed,
				Selected:       w.app.Selected == "group:"+g.ID,
				DropHover:      validDropTarget,
				DropHoverLabel: moveHereLabel(c.Locale()),
				OnClick: func() {
					if w.renamingGroupID != "" && w.renamingGroupID != g.ID {
						w.commitRenameGroup(w.renamingGroupID, w.renamingGroupName)
					}
					w.app.SelectDestination("group:" + g.ID)
				},
				OnFoldClick: func() {
					if w.renamingGroupID != "" {
						w.commitRenameGroup(w.renamingGroupID, w.renamingGroupName)
					}
					_ = w.app.SetGroupCollapsed(g.ID, !collapsed)
					w.noteSideGroupExpanded(c, "videos-group:"+g.ID, collapsed)
				},
				OnContextMenu: func(m *ui.Menu) {
					renameText := renameMenuLabel(c.Locale())
					if m.Item(renameText).Chosen() {
						w.startRenameGroup(g.ID, g.Name)
					}
					zh := localeIsChinese(c.Locale())
					markLabel := "Mark all watched"
					if zh {
						markLabel = "全部标记已看"
					}
					if m.Item(markLabel).Chosen() {
						idSet := make(map[string]bool, len(g.ChannelIDs))
						for _, cid := range g.ChannelIDs {
							idSet[cid] = true
						}
						var groupVideos []core.Video
						for _, v := range w.app.Videos {
							if idSet[v.ChannelID] {
								groupVideos = append(groupVideos, v)
							}
						}
						w.confirmMarkAllVideosRead(c, g.Name, groupVideos)
					}
					if index > 0 {
						upLabel := "Move group up"
						if zh {
							upLabel = "上移分组"
						}
						if m.Item(upLabel).Chosen() {
							if w.moveGroup(g.ID, index-1) {
								_ = w.app.SetGroupOrder(groupIDs(w.app.Groups))
								c.Invalidate()
							}
						}
					}
					if index < len(w.app.Groups)-1 {
						downLabel := "Move group down"
						if zh {
							downLabel = "下移分组"
						}
						if m.Item(downLabel).Chosen() {
							if w.moveGroup(g.ID, index+2) {
								_ = w.app.SetGroupOrder(groupIDs(w.app.Groups))
								c.Invalidate()
							}
						}
					}
				},
				Renaming:    renaming,
				RenameValue: &w.renamingGroupName,
				OnRename: func(newName string) {
					w.commitRenameGroup(g.ID, newName)
					c.Invalidate()
				},
				OnRenameCancel: func() {
					w.cancelRenameGroup()
					c.Invalidate()
				},
			})
			focused = focused || row.Focused()
			// The row drags its group. MyGo keeps a press that moved a few DIPs
			// from clicking, so a drag never selects the row; the row stays as
			// the place the group would land. Drag is disabled during rename.
			if !renaming {
				row.Drag(groupDrag{ID: g.ID})
				row.OnShortcut(ui.Alt, ui.KeyUp, func() {
					if index > 0 && w.moveGroup(g.ID, index-1) {
						_ = w.app.SetGroupOrder(groupIDs(w.app.Groups))
						c.Invalidate()
					}
				})
				row.OnShortcut(ui.Alt, ui.KeyDown, func() {
					if index < len(w.app.Groups)-1 && w.moveGroup(g.ID, index+2) {
						_ = w.app.SetGroupOrder(groupIDs(w.app.Groups))
						c.Invalidate()
					}
				})
				if row.Dragging() {
					drag.alive = true
					block.Radius(mui.RadiusNotice).
						Background(t.Surface.Alpha(0.96)).
						Border(1, t.Accent.Alpha(0.55)).
						Shadow(0, 8, 22, 0, ui.RGBA(0, 0, 0, 0.14)).
						ZIndex(10)
				}
				if w.effectiveReduceMotion(c) {
					block.Transition(ui.ElementTransition{Duration: -1})
				} else {
					block.Transition(ui.ElementTransition{Duration: 220 * time.Millisecond, Ease: mui.Ease, Position: true, Shadows: true})
				}
				if _, missed := row.DragMissed(); missed {
					drag.missed = true
				}
			}
			if collapsed {
				return
			}
			dy, op, animated := w.sideChildInMotion(c, "videos-group:"+g.ID, true)
			children := ui.Column(c).FillWidth()
			if animated {
				children.Translate(0, dy).Opacity(op)
			}
			children.Children(func() {
				for _, id := range g.ChannelIDs {
					id := id
					ch := w.channelByID(id)
					rowKey := fmt.Sprintf("group:%s:channel:%s", g.ID, id)
					if w.renderChannelRow(c, t, nav, ch, rowKey, counts.perChannel[id], chDrag) {
						focused = true
					}
				}
			})
		})
		if focused {
			block.ZIndex(1)
			section.ZIndex(1)
		}
		w.groupSectionDrop(c, section, index, drag)
	})
}

func (w *Window) renderUngroupedDropRow(c *ui.Context, t mui.Tokens, dropHover bool) {
	row := ui.Row(c.Key("ungrouped-drop-row")).
		Height(32).FillWidth().Gap(0).Padding(0, mui.Space(2)).
		Radius(mui.RadiusControl).AlignItems(ui.Center).MarginY(1)
	if dropHover {
		row.Background(t.AccentSoft).Border(1.5, t.Accent)
		row.Children(func() {
			mui.Control.Apply(ui.Text(c, ungroupedHeader(c.Locale()))).FontSize(13).TextColor(t.Accent).SingleLine().Grow(1)
			bubble := ui.Row(c.Key("ungrouped-drop-bubble")).
				Padding(2, mui.Space(1.5)).Radius(mui.RadiusCheck).
				Background(t.AccentSoft).Border(1, t.Accent).
				AlignItems(ui.Center)
			bubble.Children(func() {
				mui.Control.Apply(ui.Text(c, moveHereLabel(c.Locale()))).FontSize(11).TextColor(t.Accent).SingleLine()
			})
		})
	} else {
		row.Background(t.Sidebar).Border(1, t.Border).BorderStyle(ui.BorderDashed)
		row.Children(func() {
			mui.Control.Apply(ui.Text(c, ungroupedHeader(c.Locale()))).FontSize(12).TextColor(t.Muted).SingleLine()
		})
	}
}

// channelDrag is the payload carried when dragging a channel row.
// It is type-distinct from groupDrag so channel drag and group reorder never cross.
type channelDrag struct{ ID string }

// channelDragFrame tracks channel drag state within the current frame.
type channelDragFrame struct {
	alive     bool
	channelID string
}

// groupDrag is the value a group header row drags. Only a group row reorders
// the groups, so a channel row or a fold click never starts one.
type groupDrag struct{ ID string }

// groupDragFrame is what one frame of a group drag showed the sidebar: the
// dragged row is still held, a block took the drop, or the pointer let the row
// go over no block. The sidebar settles the order with them once every block is
// built.
type groupDragFrame struct {
	alive   bool
	dropped bool
	missed  bool
}

// groupSectionDrop takes a dragged group row over a block and moves the dragged
// group to the edge the pointer shows: above the block while it is in the top
// half, after the block below the middle. The list takes the move at once, so
// the order a drop would make shows before the pointer lets go.
func (w *Window) groupSectionDrop(c *ui.Context, section ui.Element, index int, drag *groupDragFrame) {
	dragged, over := ui.DragOver[groupDrag](section)
	droppedGroup, dropped := ui.Drop[groupDrag](section)
	if dropped {
		drag.dropped = true
	}
	if !over && !dropped {
		return
	}
	to := index
	if _, y, inside := section.PointerPosition(); inside && y >= section.LayoutBounds().H/2 {
		to = index + 1
	}
	// On the frame a release lands on, the drag is already over and DragOver
	// carries no value; the value the pointer delivered is the one that says
	// which group the drop moves.
	id := dragged.ID
	if dropped {
		id = droppedGroup.ID
	}
	if w.liveMoveGroup(id, to) {
		// The blocks built this frame show the order before the move: ask for
		// the frame that lays them out in it.
		c.Invalidate()
	}
}

// liveMoveGroup moves the dragged group to the boundary the pointer showed,
// keeping the order the drag began with the first time it moves one.
func (w *Window) liveMoveGroup(id string, to int) bool {
	if w.groupDragOrder == nil {
		w.groupDragOrder = groupIDs(w.app.Groups)
	}
	return w.moveGroup(id, to)
}

// settleGroupDrag ends a group drag the frame showed end. A drop, or the
// pointer letting the row go over no group block, keeps the order the drag
// moved the list to and saves it; giving the drag up, with Escape or the
// system taking the press, puts the groups back as they were.
func (w *Window) settleGroupDrag(c *ui.Context, drag *groupDragFrame) {
	if w.groupDragOrder == nil {
		return
	}
	switch {
	case drag.dropped || drag.missed:
		_ = w.app.SetGroupOrder(groupIDs(w.app.Groups))
		w.groupDragOrder = nil
	case !drag.alive:
		byID := make(map[string]core.ChannelGroup, len(w.app.Groups))
		for _, g := range w.app.Groups {
			byID[g.ID] = g
		}
		w.app.Groups = orderGroups(byID, w.groupDragOrder)
		w.groupDragOrder = nil
		// The blocks built this frame show the order the drag moved them to:
		// ask for the frame that lays them out as they were.
		c.Invalidate()
	}
}

// moveGroup puts the group with id where boundary to says, an index into the
// order before the move, and reports whether it moved. A move back where the
// group already was changes nothing.
func (w *Window) moveGroup(id string, to int) bool {
	from := -1
	for i, g := range w.app.Groups {
		if g.ID == id {
			from = i
			break
		}
	}
	if from < 0 || to == from || to == from+1 {
		return false
	}
	picked := w.app.Groups[from]
	rest := make([]core.ChannelGroup, 0, len(w.app.Groups)-1)
	for i, g := range w.app.Groups {
		if i != from {
			rest = append(rest, g)
		}
	}
	if to > from {
		to--
	}
	to = clampInt(to, 0, len(rest))
	ordered := make([]core.ChannelGroup, 0, len(w.app.Groups))
	ordered = append(ordered, rest[:to]...)
	ordered = append(ordered, picked)
	ordered = append(ordered, rest[to:]...)
	w.app.Groups = ordered
	return true
}

// sectionHeader titles a section of the sidebar in sentence case.
// Its Muted label clears the 4.5:1 floor on the sidebar surface in both
// appearances.
func sectionHeader(c *ui.Context, t mui.Tokens, title string) {
	header := mui.SectionHeader.Apply(ui.Text(c, title)).
		FontSize(10.5).TextColor(t.Muted).SingleLine()
	header.Role(ui.RoleHeading).Level(2).Label(title).Padding(mui.Space(3), mui.Space(2.5), mui.Space(1))
}

// sectionHeaderWithCount titles a sidebar section with a trailing tabular
// count, matching the prototype's .sb-section-label row.
func sectionHeaderWithCount(c *ui.Context, t mui.Tokens, title, count string) {
	ui.Row(c).FillWidth().Padding(mui.Space(3), mui.Space(2.5), mui.Space(1)).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		mui.SectionHeader.Apply(ui.Text(c, title)).
			FontSize(10.5).TextColor(t.Muted).SingleLine().
			Role(ui.RoleHeading).Level(2).Label(title)
		mui.Metadata.Apply(ui.Text(c, count)).
			FontSize(10.5).TextColor(t.Muted).SingleLine()
	})
}

// sidebarCounts is the trailing count of every sidebar row: videos per
// channel, the total for All Videos, favorites for Favorites, and the sum
// of a group's channels for the group row. Every count runs the grid's
// permanent visibility rule, ShowShorts and membership in the destination,
// so a count matches the videos its destination shows once the transient
// filter bar is cleared. ChannelFilter, Search and UnreadOnly are tools
// applied on top of a destination, not part of it, so they never change a
// count.
type sidebarCounts struct {
	total      int // unread videos, the All Videos row and footer refresh label
	videos     int // every visible video, the sidebar status card's library size
	favorites  int
	perChannel map[string]int
}

func (w *Window) sidebarCounts() sidebarCounts {
	showShorts := w.app.settingsSnapshot().ShowShorts
	favorites := make(map[string]bool, len(w.app.Sync.Favorites))
	for id := range w.app.Sync.Favorites {
		favorites[id] = true
	}
	counts := sidebarCounts{perChannel: make(map[string]int, len(w.app.Channels))}
	for _, v := range w.app.Videos {
		if !w.app.videoVisible(v, nil, showShorts) {
			continue
		}
		counts.videos++
		if !w.app.Sync.IsRead(v.ID) {
			counts.total++
			counts.perChannel[v.ChannelID]++
		}
		if w.app.videoVisible(v, favorites, showShorts) {
			counts.favorites++
		}
	}
	return counts
}

func (c sidebarCounts) group(channelIDs []string) int {
	sum := 0
	for _, id := range channelIDs {
		sum += c.perChannel[id]
	}
	return sum
}

func (w *Window) channelByID(id string) core.Channel {
	for _, ch := range w.app.Channels {
		if ch.ID == id {
			return ch
		}
	}
	if ch, ok := w.app.Sync.Channels[id]; ok {
		return ch
	}
	return core.Channel{ID: id, Title: id}
}
