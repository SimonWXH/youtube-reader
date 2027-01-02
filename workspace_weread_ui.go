package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
	"github.com/simon/youtube-reader/ui/imgcache"
)

const (
	wereadMainPadX        float32 = 16
	wereadMainPadY        float32 = 14
	wereadMaxContentWidth float32 = 980
	wereadReviewBatchSize         = 24
	wereadReviewInitial           = 4
	wereadCardGap         float32 = 10
	wereadCardRad         float32 = 8
	wereadCoverHigh       float32 = 92
	wereadQuoteSerifFont          = "Iowan Old Style, Charter, Songti SC, STSong, Noto Serif CJK SC, Noto Serif SC, Georgia, serif"
)

// wereadSyncStart and wereadSyncDeliver keep WeRead network sync off the
// frame; tests replace both with inline functions so a click settles before
// the test's next frame.
var (
	wereadSyncStart      = func(job func()) { go job() }
	wereadSyncDeliver    = mygo.RunOnMain
	wereadRecallCopiedAt time.Time
	wereadRecallFlipAt   time.Time
	wereadShelfSearch    string
)

func (w *Window) wereadContentScroll() *ui.ScrollState {
	if w.workspaceStates == nil {
		w.ensureWorkspaceInit()
	}
	st := w.workspaceStates[WorkspaceWeChatNotes]
	if st == nil {
		st = &WorkspaceState{}
		w.workspaceStates[WorkspaceWeChatNotes] = st
	}
	return &st.ContentScroll
}

type wereadTabAnimState struct {
	seen  bool
	key   string
	start time.Time
}

var (
	wereadTabAnimMu     sync.Mutex
	wereadTabAnimStates = map[*Window]*wereadTabAnimState{}
)

func (w *Window) wereadTabEnterMotion(c *ui.Context, key string) (float32, float32, bool) {
	wereadTabAnimMu.Lock()
	st, ok := wereadTabAnimStates[w]
	if !ok {
		st = &wereadTabAnimState{}
		wereadTabAnimStates[w] = st
	}
	wereadTabAnimMu.Unlock()
	now := c.Now()
	if !st.seen {
		st.seen = true
		st.key = key
		return 0, 1, false
	}
	if st.key != key {
		st.key = key
		st.start = now
	}
	if w.effectiveReduceMotion(c) || st.start.IsZero() {
		return 0, 1, false
	}
	elapsed := now.Sub(st.start)
	if elapsed >= mui.MotionWsEnter {
		return 0, 1, false
	}
	dy, op := mui.WsEnterMotion(elapsed, false)
	c.AnimationFrame()
	return dy, op, true
}

func wereadTabKey(tab string) string {
	switch tab {
	case "review", "shelf", "stats", "today":
		return tab
	}
	return "today"
}

func (w *Window) wechatNotesMainArea(c *ui.Context, t mui.Tokens, rowWidth float32) {
	if w.app == nil {
		return
	}
	zh := localeIsChinese(c.Locale())
	mainWidth := max(rowWidth, 0)
	main := ui.Column(c.Key("weread-main")).Fill().MinWidth(0).Background(t.App)
	main.Children(func() {
		if len(w.app.WereadBooks) == 0 && w.app.WereadTab != "stats" && w.app.WereadTab != "review" {
			if w.app.WereadSyncError != "" || w.app.WereadSyncNotice != "" {
				ui.Column(c).FillWidth().Padding(wereadMainPadY, wereadMainPadX, 0, wereadMainPadX).Children(func() {
					if w.app.WereadSyncError != "" {
						w.wereadNotice(c, t, zh, w.app.WereadSyncError, true)
					} else {
						w.wereadNotice(c, t, zh, w.app.WereadSyncNotice, false)
					}
				})
			}
			w.wereadEmptyState(c, t, zh)
			return
		}
		scroll := ui.Scroll(c.Key("weread-main-scroll")).Grow(1).MinHeight(0).Clip().
			TrackScroll(w.wereadContentScroll()).
			Padding(wereadMainPadY, wereadMainPadX)
		scroll.Children(func() {
			availInner := max(mainWidth-wereadMainPadX*2, 240)
			inner := min(availInner, wereadMaxContentWidth)
			ui.Row(c.Key("weread-wrap-row")).FillWidth().Justify(ui.Center).Children(func() {
				tab := wereadTabKey(w.app.WereadTab)
				wrap := ui.Column(c.Key("weread-wrap")).Width(inner).MinWidth(0).Gap(16)
				if dy, op, animating := w.wereadTabEnterMotion(c, tab); animating {
					wrap.Translate(0, dy).Opacity(op)
				}
				wrap.Children(func() {
					if w.app.WereadSyncError != "" {
						w.wereadNotice(c, t, zh, w.app.WereadSyncError, true)
					} else if w.app.WereadSyncNotice != "" {
						w.wereadNotice(c, t, zh, w.app.WereadSyncNotice, false)
					}
					tab := wereadTabKey(w.app.WereadTab)
					switch tab {
					case "today":
						w.wereadTodayView(c, t, zh, inner)
					case "review":
						w.wereadReviewView(c, t, zh, inner)
					case "shelf":
						if w.app.WereadDetailOpen {
							w.wereadDetailView(c, t, zh, inner)
						} else {
							w.wereadShelfView(c, t, zh, inner)
						}
					case "stats":
						w.wereadStatsView(c, t, zh, inner)
					}
				})
			})
		})
	})
	if !w.inShell {
		w.wereadLoginModal(c, t)
	}
}

func (w *Window) wereadSidebar(c *ui.Context, t mui.Tokens, sidebar ui.Element) {
	if w.app == nil {
		return
	}
	zh := localeIsChinese(c.Locale())
	title := zhText(zh, "微信读书", "WeRead")
	nav := &sidebarNav{w: w, focus: w.sidebarFocus, actions: map[string]func(){}}
	w.sidebarFocus = ""
	sidebar.OnShortcut(0, ui.KeyDown, nav.move(1))
	sidebar.OnShortcut(0, ui.KeyUp, nav.move(-1))
	sidebar.Children(func() {
		head := ui.Column(c.Key("weread-sidebar-head")).FillWidth().Shrink(0).
			Padding(13, 14, 8)
		head.Children(func() {
			titleRow := ui.Row(c.Key("weread-sidebar-title-row")).FillWidth().
				Padding(0, 2).AlignItems(ui.Center)
			titleRow.Children(func() {
				titleText := mui.SectionHeader.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine()
				titleText.Role(ui.RoleHeading).Level(2).Label(title)
			})
		})
		ui.Scroll(c.Key("weread-sidebar-scroll")).Grow(1).MinHeight(0).Clip().
			TrackScroll(w.workspaceSidebarScroll(WorkspaceWeChatNotes)).
			Padding(mui.Space(0.5), mui.Space(2), mui.Space(2)+mui.ScrollBottomInset).Children(func() {
			contentWidth := max(w.sidebarWidth-2*mui.Space(2), 160)
			pulseWrap := ui.Column(c.Key("weread-sidebar-pulse-wrap")).FillWidth().Padding(2, 2, 0, 2)
			pulseWrap.Children(func() {
				w.wereadSidebarPulseHeatmap(c, t, zh, contentWidth-4)
			})
			ui.Box(c).Height(mui.Space(2)).FillWidth()

			tab := wereadTabKey(w.app.WereadTab)
			tabs := []struct{ key, symbol, en, zh string }{
				{"today", "sun.max", "Today", "今日"},
				{"review", "clock.arrow.circlepath", "Review", "回顾"},
				{"shelf", "books.vertical", "Shelf", "书架"},
				{"stats", "chart.bar", "Stats", "统计"},
			}
			for _, tb := range tabs {
				tb := tb
				label := tb.en
				if zh {
					label = tb.zh
				}
				selected := tab == tb.key
				rowEl := nav.row(c, t, mui.SidebarRow{
					Key:      "weread-tab:" + tb.key,
					Label:    label,
					Symbol:   tb.symbol,
					Selected: selected,
					OnClick: func() {
						w.app.WereadTab = tb.key
						w.app.WereadDetailOpen = false
						w.invalidateMainWindow()
					},
				})
				rowEl.Role(ui.RoleTab).AccessSelected(selected)
			}
		})
	})
}

func wereadDisplayBookCount(realCount int) int {
	if raw := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_WEREAD_BOOK_COUNT")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return realCount
}

func (w *Window) wereadSidebarFooter(c *ui.Context, t mui.Tokens, zh bool) {
	if w.app == nil {
		return
	}
	dotColor := t.Success
	statusLabel := zhText(zh, "本地库就绪", "Local library ready")
	if w.app.WereadSyncing {
		dotColor = t.Accent
		statusLabel = zhText(zh, "正在同步…", "Syncing…")
	} else if w.offline {
		dotColor = t.Warning
		statusLabel = zhText(zh, "离线 · 本地可读", "Offline · cached")
	} else if w.app.WereadSyncError != "" {
		dotColor = t.Danger
		statusLabel = zhText(zh, "上次同步异常", "Sync error")
	}

	booksCount := wereadDisplayBookCount(len(w.app.WereadBooks))
	notesCount := len(w.app.WereadAllNotes)
	booksBadge := zhText(zh, fmt.Sprintf("%d 本", booksCount), fmt.Sprintf("%d book%s", booksCount, plural(booksCount)))
	notesSub := zhText(zh, fmt.Sprintf("%d 条笔记", notesCount), fmt.Sprintf("%d note%s", notesCount, plural(notesCount)))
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
			// Top row: status dot + ready text + books count pill
			ui.Row(c.Key("weread-status-top")).FillWidth().Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(6.5).Height(6.5).Radius(3.25).Background(dotColor).Shrink(0)
					ui.Text(c, statusLabel).FontSize(11.5).FontWeight(600).TextColor(t.Text).SingleLine()
				})
				pill := ui.Row(c.Key("sidebar-status-count")).
					Padding(1.5, 6).Radius(999).Background(t.SurfaceAlt).
					Border(mui.Hairline, t.BorderSoft).AlignItems(ui.Center).Shrink(0)
				pill.Children(func() {
					ui.Text(c, booksBadge).FontSize(10.5).FontWeight(500).TextColor(t.Muted).SingleLine()
				})
			})

			// Meta row: notes count + connection status
			meta := ui.Row(c.Key("weread-status-meta")).FillWidth().Gap(mui.Space(1.5)).
				Padding(7, 0, 0, 0).AlignItems(ui.Center)
			meta.Draw(func(p *ui.Painter, box ui.Rect) {
				p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mui.Hairline}, t.BorderSoft, 0)
			})
			meta.Children(func() {
				mui.Metadata.Apply(ui.Text(c, notesSub)).FontSize(10.5).TextColor(t.Muted).SingleLine().Grow(1).MinWidth(0)
				mui.MonospacePath.Apply(ui.Text(c, syncMeta)).FontSize(10).TextColor(t.Muted).Opacity(0.78).SingleLine().Shrink(0)
			})

			// Pair / sign-in button + compact sync/sign-out controls
			pairWrap := ui.Column(c.Key("weread-status-pair")).FillWidth().Gap(mui.Space(1.5)).
				Padding(8, 0, 0, 0)
			pairWrap.Draw(func(p *ui.Painter, box ui.Rect) {
				p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mui.Hairline}, t.BorderSoft, 0)
			})
			pairWrap.Children(func() {
				pairLabel := zhText(zh, "登录 / 局域网配对", "Sign in / LAN Pair")
				pairActive := w.wereadLoginOpen
				pairBg := t.SurfaceAlt
				if pairActive {
					pairBg = t.AccentSoft
				}
				pairBtn := ui.ButtonBase(c.Key("weread-pair-open")).FillWidth().Height(28).
					Padding(0, 9).Radius(7).
					Background(pairBg).Border(mui.Hairline, t.BorderSoft).
					Cursor(ui.CursorPointer).Label(pairLabel).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				pairBtn.Draw(func(p *ui.Painter, box ui.Rect) {
					if pairBtn.Hovered() && !pairActive {
						p.Fill(box, t.SurfaceHover, 7)
					}
				})
				pairBtn.Children(func() {
					color := t.Text
					iconColor := t.Muted
					if pairActive {
						color = t.Accent
						iconColor = t.Accent
					}
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						sfsymbols.Symbol(c, "qrcode").Size(13).Color(iconColor).Element.Role(ui.RoleNone)
						ui.Text(c, pairLabel).FontSize(11.5).FontWeight(500).TextColor(color).SingleLine().Grow(1)
						sfsymbols.Symbol(c, "chevron.right").Size(11).Color(iconColor).Element.Role(ui.RoleNone)
					})
				})
				if pairBtn.Clicked() {
					w.openWereadLogin()
				}
			})
		})
	})
}

func (w *Window) wereadNotice(c *ui.Context, t mui.Tokens, zh bool, text string, isError bool) {
	color := t.Muted
	if isError {
		color = t.Danger
	}
	card := ui.Column(c.Key("weread-notice")).FillWidth().Padding(mui.Space(2), mui.Space(3)).
		Radius(mui.RadiusControl).Background(t.Surface)
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, color.Alpha(0.12), mui.RadiusControl)
	})
	card.Children(func() {
		ui.Text(c, text).FontSize(12).TextColor(color).Wrap()
	})
	if isError && w.app.WereadLoggedIn {
		row := ui.Row(c).Gap(mui.Space(2)).Padding(mui.Space(1.5), 0, 0, 0)
		row.Children(func() {
			relogin := "Sign in again"
			if zh {
				relogin = "重新登录"
			}
			btn := ui.ButtonBase(c.Key("weread-relogin")).Height(26).Padding(0, mui.Space(2)).
				Radius(mui.RadiusControl).Background(t.Accent).Label(relogin).Cursor(ui.CursorPointer).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			btn.Children(func() {
				mui.Control.Apply(ui.Text(c, relogin)).TextColor(t.AccentText).SingleLine()
			})
			if btn.Clicked() {
				w.wereadCookieInput = ""
				w.openWereadLogin()
			}
		})
	}
}

func (w *Window) wereadEmptyState(c *ui.Context, t mui.Tokens, _ bool) {
	unified := mui.CopyForEmptyIn(c.Locale(), mui.EmptyNoVideos)
	unified.Symbol = "laptopcomputer"
	mui.EmptyPane(c, t, mui.EmptySpec{
		Key:  "weread-empty",
		Copy: unified,
		OnAction: func() {
			w.openWereadLogin()
		},
	})
}

func (w *Window) startWereadCookieLogin() {
	if w.app == nil || w.app.WereadSyncing {
		return
	}
	raw := w.wereadCookieInput
	if _, err := sanitizeWereadCookie(raw); err != nil {
		w.wereadLoginErr = err.Error()
		w.startErrShake(nil, "weread-cookie")
		w.invalidateMainWindow()
		return
	}
	w.app.WereadSyncing = true
	w.app.WereadSyncError = ""
	w.app.WereadSyncNotice = ""
	w.wereadLoginErr = ""
	w.invalidateMainWindow()
	wereadSyncStart(func() {
		err := wereadCookieLoginSync(w.app, raw)
		wereadSyncDeliver(func() {
			w.app.WereadSyncing = false
			if err != nil {
				w.wereadLoginErr = err.Error()
				w.startErrShake(nil, "weread-cookie")
				w.app.WereadSyncError = err.Error()
			} else {
				w.wereadLoginOpen = false
				w.wereadCookieInput = ""
				w.stopWereadPair()
				w.app.WereadSyncNotice = wereadSyncedNotice(true)
			}
			w.invalidateMainWindow()
		})
	})
}

func (w *Window) startWereadSavedSync() {
	if w.app == nil || w.app.WereadSyncing {
		return
	}
	if !w.app.WereadLoggedIn {
		w.openWereadLogin()
		return
	}
	w.app.WereadSyncing = true
	w.app.WereadSyncError = ""
	w.app.WereadSyncNotice = ""
	w.invalidateMainWindow()
	wereadSyncStart(func() {
		err := wereadSavedCookieSync(w.app)
		wereadSyncDeliver(func() {
			w.app.WereadSyncing = false
			if err != nil {
				w.app.WereadSyncError = err.Error()
				if errors.Is(err, errWereadCookieMissing) || strings.Contains(err.Error(), "expired") {
					w.openWereadLogin()
					w.wereadLoginErr = err.Error()
				}
			} else {
				w.app.WereadSyncNotice = wereadSyncedNotice(localeIsChinese(frameLocaleForWindow(w)))
			}
			w.invalidateMainWindow()
		})
	})
}

// startWereadBookSync refreshes only the selected book's notes and reading
// stats instead of walking the whole recent-books sync list.
func (w *Window) startWereadBookSync(bookID string) {
	if w.app == nil || w.app.WereadSyncing {
		return
	}
	if !w.app.WereadLoggedIn {
		w.openWereadLogin()
		return
	}
	w.app.WereadSyncing = true
	w.app.WereadSyncError = ""
	w.app.WereadSyncNotice = ""
	w.invalidateMainWindow()
	wereadSyncStart(func() {
		err := wereadSavedBookSync(w.app, bookID)
		wereadSyncDeliver(func() {
			w.app.WereadSyncing = false
			if err != nil {
				w.app.WereadSyncError = err.Error()
				if errors.Is(err, errWereadCookieMissing) || strings.Contains(err.Error(), "expired") {
					w.openWereadLogin()
					w.wereadLoginErr = err.Error()
				}
			} else {
				w.app.WereadSyncNotice = wereadSyncedNotice(localeIsChinese(frameLocaleForWindow(w)))
			}
			w.invalidateMainWindow()
		})
	})
}

// frameLocaleForWindow is used only for the sync notice when no context is
// at hand; the UI reads the locale of the frame that launched the sync.
func frameLocaleForWindow(w *Window) string {
	if w != nil && w.frame != nil {
		return w.frame.Locale()
	}
	return "en"
}

func wereadSyncedNotice(zh bool) string {
	if zh {
		return "已从微信读书同步"
	}
	return "Synced from WeRead"
}

func (w *Window) startWereadPopular(bookID string) {
	if w.app == nil || w.wereadPopularLoading {
		return
	}
	w.wereadPopularLoading = true
	w.wereadPopularErr = ""
	wereadSyncStart(func() {
		err := wereadPopularLoad(w.app, bookID)
		wereadSyncDeliver(func() {
			w.wereadPopularLoading = false
			if err != nil {
				w.wereadPopularErr = err.Error()
			}
			w.invalidateMainWindow()
		})
	})
	w.invalidateMainWindow()
}

// --- shared data helpers ---

func (w *Window) wereadBook(bookID string) *core.WereadBook {
	for i := range w.app.WereadBooks {
		if w.app.WereadBooks[i].BookID == bookID {
			return &w.app.WereadBooks[i]
		}
	}
	return nil
}

func wereadBookTitle(b core.WereadBook) string {
	if strings.TrimSpace(b.Title) != "" {
		return b.Title
	}
	return b.BookID
}

func wereadNoteDay(n core.WereadNote) int { return wereadDayFromTimestamp(n.CreateTime) }

func wereadShelfTitle(zh bool) string {
	if zh {
		return "书架"
	}
	return "Shelf"
}

func wereadPrimaryCategoryName(cat string) string {
	cat = strings.TrimSpace(cat)
	if i := strings.Index(cat, "-"); i >= 0 {
		cat = cat[:i]
	}
	return strings.TrimSpace(cat)
}

func wereadFormatCount(zh bool, n int, enOne, enMany, zhUnit string) string {
	if zh {
		return fmt.Sprintf("%d %s", n, zhUnit)
	}
	if n == 1 {
		return fmt.Sprintf("1 %s", enOne)
	}
	return fmt.Sprintf("%d %s", n, enMany)
}

func (w *Window) wereadNotesOnDay(day int) []core.WereadNote {
	out := make([]core.WereadNote, 0)
	for _, n := range w.app.WereadAllNotes {
		if wereadNoteDay(n) == day {
			out = append(out, n)
		}
	}
	return out
}

func wereadDayLabel(day int, zh bool) string {
	if day <= 0 {
		return ""
	}
	y, m, d := day/10000, (day/100)%100, day%100
	if zh {
		return fmt.Sprintf("%d年%d月%d日", y, m, d)
	}
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local).Format("Jan 2, 2006")
}

func wereadTopHighlight(w *Window, offset int) (core.WereadNote, bool) {
	highlights := make([]core.WereadNote, 0)
	for _, n := range w.app.WereadAllNotes {
		if n.Kind == core.WereadHighlight && strings.TrimSpace(n.Content) != "" {
			highlights = append(highlights, n)
		}
	}
	if len(highlights) == 0 {
		return core.WereadNote{}, false
	}
	idx := offset % len(highlights)
	if idx < 0 {
		idx += len(highlights)
	}
	return highlights[idx], true
}

// --- Today ---

// wereadHeatmapColors returns the 5-step intensity ramp for the annual and
// sidebar Pulse heatmaps from folio-macos-clean.html's .hm-cell and
// .wr-pulse-cell rules: empty days blend 6% of the body ink into SurfaceAlt,
// active steps blend 24/46/70% of the accent (the prototype's primary) into
// SurfaceAlt, and the busiest step is 94% accent with 6% ink.
func wereadHeatmapColors(t mui.Tokens) [5]ui.Color {
	if t.Dark {
		// The dark design board's heatmap keeps the same 5-step ramp but at
		// the muted dark teal of its captured cells rather than full accent
		// brightness: the brightest step is still readable against the card
		// without turning the yearly grid into a wall of light squares.
		return [5]ui.Color{
			ui.Hex("#2a2c2d"),
			ui.Hex("#363838"),
			ui.Hex("#424d4e"),
			ui.Hex("#586c6f"),
			ui.Hex("#708d94"),
		}
	}
	return [5]ui.Color{
		mui.MixOklch(t.Text, t.SurfaceAlt, 0.06),
		mui.MixOklch(t.Accent, t.SurfaceAlt, 0.24),
		mui.MixOklch(t.Accent, t.SurfaceAlt, 0.46),
		mui.MixOklch(t.Accent, t.SurfaceAlt, 0.70),
		mui.MixOklch(t.Accent, t.Text, 0.94),
	}
}

func wereadHeatmapLevel(seconds int64) int {
	switch {
	case seconds <= 0:
		return 0
	case seconds <= 900:
		return 1
	case seconds <= 1800:
		return 2
	case seconds <= 3600:
		return 3
	default:
		return 4
	}
}

// wereadHmPopTotal returns the total duration after which all week columns of
// a heatmap have finished their hmPop pulse entrance animation.
func wereadHmPopTotal(weeks int) time.Duration {
	if weeks <= 0 {
		return 0
	}
	return time.Duration(weeks-1)*8*time.Millisecond + 220*time.Millisecond
}

// wereadHmPopScale computes the prototype hmPop pulse scale factor for a
// heatmap cell staggered by week index (folio-macos-clean.html @keyframes hmPop:
// from opacity 0 / scale 0.76 to opacity 1 / scale 1.0 over 220 ms).
func wereadHmPopScale(elapsed time.Duration, week int) float32 {
	const stagger = 8 * time.Millisecond
	const dur = 220 * time.Millisecond
	local := elapsed - time.Duration(week)*stagger
	if local <= 0 {
		return 0.76
	}
	if local >= dur {
		return 1.0
	}
	p := float32(local) / float32(dur)
	return mui.Lerp(0.76, 1.0, mui.EaseProgress(mui.EaseEffectsFast, p))
}

// wereadAnnualHeatmapLayout computes cell size and grid dimensions so the
// 53x7 annual heatmap fills the card's available width evenly (matching the
// prototype's 53-column 1fr grid with 3px gap and 660pt minimum total width).
func wereadAnnualHeatmapLayout(availW float32) (cell, gap, gridW, gridH float32) {
	const (
		weeks       = 53
		daysPerWeek = 7
		minGridW    = 660
	)
	gap = 3
	effectiveW := availW
	if effectiveW < minGridW {
		effectiveW = minGridW
	}
	cell = (effectiveW - float32(weeks-1)*gap) / float32(weeks)
	gridW = float32(weeks)*cell + float32(weeks-1)*gap
	gridH = float32(daysPerWeek)*cell + float32(daysPerWeek-1)*gap
	return cell, gap, gridW, gridH
}

// wereadAnnualHeatmap renders a Pulse-style 53-week x 7-day reading status
// heatmap near the top of the WeRead workspace using local WereadReadDays data.
func (w *Window) wereadAnnualHeatmap(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	now := w.app.clockNow()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	// Align the 53-column window to Sunday so every row is a consistent weekday.
	start := today.AddDate(0, 0, -52*7-int(today.Weekday()))

	byDay := make(map[int]int64, len(w.app.WereadReadDays))
	for _, d := range w.app.WereadReadDays {
		if d.Seconds > 0 {
			byDay[d.Day] += d.Seconds
		}
	}

	var activeDays int
	var totalSeconds int64
	yearNum := now.Year()
	const weeks = 53
	const daysPerWeek = 7
	levels := make([]int, weeks*daysPerWeek)
	for wk := 0; wk < weeks; wk++ {
		for dw := 0; dw < daysPerWeek; dw++ {
			dt := start.AddDate(0, 0, wk*7+dw)
			if dt.After(today) {
				levels[wk*daysPerWeek+dw] = -1
				continue
			}
			sec := byDay[wereadDayFromTime(dt)]
			// Sum only the titled calendar year so the subtitle agrees with
			// the KPI card below even when the 53-week grid overlaps December
			// of the previous year.
			if sec > 0 && dt.Year() == yearNum {
				activeDays++
				totalSeconds += sec
			}
			levels[wk*daysPerWeek+dw] = wereadHeatmapLevel(sec)
		}
	}

	title := fmt.Sprintf("%d Annual Reading Activity", yearNum)
	lessLabel, moreLabel := "Less", "More"
	summary := fmt.Sprintf("%d active days · %.1f h", activeDays, float64(totalSeconds)/3600)
	bottomNote := "53 weeks × 7 days · hover to inspect a day"
	emptyHint := "No reading activity in the past year yet. Days light up after syncing."
	loadingHint := "Syncing annual reading data…"
	if zh {
		title = fmt.Sprintf("%d 全年阅读热力图", yearNum)
		lessLabel, moreLabel = "少", "多"
		hmDays, hmSecs := activeDays, totalSeconds
		if fxSum, ok := wereadFixtureYearSummary(); ok {
			hmDays = fxSum.ReadDays
			hmSecs = fxSum.TotalSeconds
		}
		summary = fmt.Sprintf("共阅读 %d 天 · 累计 %d 小时 %d 分钟", hmDays, hmSecs/3600, (hmSecs%3600)/60)
		bottomNote = "53 周 × 7 天 · 悬停查看单日时长"
		emptyHint = "近一年暂无阅读记录，同步后会在这里按日点亮。"
		loadingHint = "正在同步年度阅读数据…"
	}

	ramp := wereadHeatmapColors(t)
	cardPad := mui.Space(3)
	availW := max(inner-cardPad*2, 220)
	cell, gap, gridW, gridH := wereadAnnualHeatmapLayout(availW)

	wrap := ui.Column(c.Key("weread-annual-heatmap-wrap")).FillWidth().Padding(0, 0, wereadCardGap, 0)
	wrap.Children(func() {
		card := ui.Column(c.Key("weread-annual-heatmap")).FillWidth().
			Padding(cardPad, cardPad).Gap(mui.Space(2)).
			Radius(mui.RadiusCard).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
			Role(ui.RoleGroup).Label(title)
		card.Children(func() {
			ui.Row(c.Key("weread-heatmap-header")).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
				sfsymbols.Symbol(c, "clock").Size(12).Color(t.Muted).Element.Role(ui.RoleNone)
				mui.Control.Apply(ui.Text(c, title)).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine()
				ui.Spacer(c)
				mui.Metadata.Apply(ui.Text(c, summary)).FontSize(11).TextColor(t.Muted).SingleLine()
			})

			animKey := "hm:annual:" + w.app.WereadTab + ":" + w.app.WereadStatsRange
			reduceMotion := w.effectiveReduceMotion(c)
			elapsed := w.workspaceAnimElapsed(WorkspaceWeChatNotes, animKey, time.Now())
			if !reduceMotion && elapsed < wereadHmPopTotal(weeks) {
				c.AnimationFrame()
			}
			// Scroll horizontally when narrow windows drop below the 660pt min width.
			ui.ScrollHorizontal(c.Key("weread-heatmap-grid-scroll")).FillWidth().Children(func() {
				grid := ui.Box(c.Key("weread-heatmap-grid")).Width(gridW).Height(gridH)
				px, py, hasPtr := grid.PointerPosition()
				hoverWk, hoverDw := -1, -1
				if hasPtr && !reduceMotion {
					step := cell + gap
					if px >= 0 && py >= 0 && step > 0 {
						wk := int(px / step)
						dw := int(py / step)
						if wk >= 0 && wk < weeks && dw >= 0 && dw < daysPerWeek {
							hoverWk, hoverDw = wk, dw
						}
					}
				}
				grid.Draw(func(p *ui.Painter, box ui.Rect) {
					for wk := 0; wk < weeks; wk++ {
						scale := float32(1)
						if !reduceMotion {
							scale = wereadHmPopScale(elapsed, wk)
						}
						s := cell * scale
						pad := (cell - s) * 0.5
						for dw := 0; dw < daysPerWeek; dw++ {
							if wk == hoverWk && dw == hoverDw {
								continue
							}
							lv := levels[wk*daysPerWeek+dw]
							if lv < 0 {
								continue
							}
							r := ui.Rect{
								X: box.X + float32(wk)*(cell+gap) + pad,
								Y: box.Y + float32(dw)*(cell+gap) + pad,
								W: s,
								H: s,
							}
							p.Fill(r, ramp[lv], 2*scale)
						}
					}
					if hoverWk >= 0 && hoverDw >= 0 {
						lv := levels[hoverWk*daysPerWeek+hoverDw]
						if lv >= 0 {
							hs := cell * 1.35
							hpad := (cell - hs) * 0.5
							hr := ui.Rect{
								X: box.X + float32(hoverWk)*(cell+gap) + hpad,
								Y: box.Y + float32(hoverDw)*(cell+gap) + hpad,
								W: hs,
								H: hs,
							}
							p.Fill(hr, ramp[lv], 2*1.35)
							p.Stroke(hr, t.Text, 2*1.35, 1)
						}
					}
				})
			})

			ui.Row(c.Key("weread-heatmap-foot")).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
				footText := bottomNote
				if w.app.WereadSyncing && activeDays == 0 {
					footText = loadingHint
				} else if activeDays == 0 {
					footText = emptyHint
				}
				mui.Metadata.Apply(ui.Text(c, footText)).FontSize(10.5).TextColor(t.Muted).SingleLine().Grow(1)
				ui.Row(c.Key("weread-heatmap-legend")).AlignItems(ui.Center).Gap(3).Shrink(0).Children(func() {
					mui.Metadata.Apply(ui.Text(c, lessLabel)).FontSize(10.5).TextColor(t.Muted).SingleLine()
					for i, col := range ramp {
						ui.Box(c.Key(fmt.Sprintf("weread-heatmap-leg-%d", i))).Width(9).Height(9).Radius(2).Background(col)
					}
					mui.Metadata.Apply(ui.Text(c, moreLabel)).FontSize(10.5).TextColor(t.Muted).SingleLine()
				})
			})
		})
	})
}

func (w *Window) wereadTodayView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	// Card 1: Quote Reunion (旧句重逢)
	w.wereadRecallCard(c, t, zh, inner, false)

	// Card 2: Continue Reading (最近在读) - 4-column 3:4 cover grid
	card := w.wereadCard(c, t).Padding(16, 18).Gap(12).Radius(11)
	card.Children(func() {
		ui.Row(c.Key("weread-continue-head")).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
				sfsymbols.Symbol(c, "book").Size(14).Color(t.Muted).Element.Role(ui.RoleNone)
				ui.Text(c, zhText(zh, "最近在读", "Continue Reading")).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine()
			})
			openShelfLabel := zhText(zh, "打开书架", "Open Shelf")
			openShelf := ui.ButtonBase(c.Key("weread-open-shelf")).Height(24).Padding(0, 10).
				Radius(6).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
				Cursor(ui.CursorPointer).Label(openShelfLabel).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			openShelf.Draw(func(p *ui.Painter, box ui.Rect) {
				if openShelf.Hovered() {
					p.Fill(box, t.SurfaceHover, 6)
				}
			})
			openShelf.Children(func() {
				ui.Text(c, openShelfLabel).FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine()
			})
			if openShelf.Clicked() {
				w.app.WereadTab = "shelf"
				w.app.WereadDetailOpen = false
				w.invalidateMainWindow()
			}
		})

		books := w.app.WereadBooks
		if len(books) == 0 {
			ui.Text(c, zhText(zh, "还没有在读书籍，先同步书架吧。", "No books in progress yet.")).
				FontSize(12).TextColor(t.Muted).Wrap()
			return
		}
		if len(books) > 4 {
			books = books[:4]
		}
		const cols = 4
		const gap float32 = 14
		cardW := max((inner-36-float32(cols-1)*gap)/float32(cols), 100)
		coverH := cardW * 4 / 3
		ui.Row(c.Key("weread-continue-grid")).FillWidth().Gap(gap).AlignItems(ui.Start).Children(func() {
			for _, b := range books {
				b := b
				btn := ui.ButtonBase(c.Key("weread-continue-book:" + b.BookID)).Width(cardW).Shrink(0).
					Cursor(ui.CursorPointer).Label(wereadBookTitle(b)).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				btn.Children(func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						w.wereadBookCoverBox(c, t, zh, b, cardW, coverH, 7)
						ui.Text(c, wereadBookTitle(b)).FontSize(12).FontWeight(600).TextColor(t.Text).
							MaxLines(2).Wrap()
						notesCount := b.NoteCount + b.ReviewCount
						if notesCount == 0 {
							notesCount = b.BookmarkCount
						}
						sub := zhText(zh,
							fmt.Sprintf("%d%% · %d 条笔记", b.ReadingProgress, notesCount),
							fmt.Sprintf("%d%% · %d notes", b.ReadingProgress, notesCount))
						ui.Text(c, sub).FontSize(11).TextColor(t.Muted).SingleLine()
					})
				})
				if btn.Clicked() {
					w.app.WereadSelectedBookID = b.BookID
					w.app.WereadDetailTab = "highlights"
					w.app.WereadDetailOpen = true
					w.app.WereadTab = "shelf"
					w.wereadPopularErr = ""
					w.app.WereadPopularHighlights = nil
					_ = w.app.ReloadWeread()
					w.invalidateMainWindow()
				}
			}
		})
	})
}

func (w *Window) wereadTodayBook(today int, todayByBook map[string]int64) (core.WereadBook, bool) {
	var bestID string
	var best int64
	for id, secs := range todayByBook {
		if secs > best {
			best = secs
			bestID = id
		}
	}
	if bestID == "" {
		for _, b := range w.app.WereadBooks {
			if b.LastReadDate == int64(today) {
				return b, true
			}
		}
	}
	if bestID != "" {
		if b := w.wereadBook(bestID); b != nil {
			return *b, true
		}
	}
	if len(w.app.WereadBooks) > 0 {
		return w.app.WereadBooks[0], true
	}
	return core.WereadBook{}, false
}

// wereadSidebarPulseHeatmap renders the prototype's Pulse 3-month (13w x 7d)
// reading heatmap card inside the WeRead main sidebar. cardWidth is the card's
// outer width inside the sidebar's scroll padding; clicking it jumps to the
// Stats tab with the annual view.
func (w *Window) wereadSidebarPulseHeatmap(c *ui.Context, t mui.Tokens, zh bool, cardWidth float32) {
	now := w.app.clockNow()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	const weeks = 13
	const daysPerWeek = 7
	start := today.AddDate(0, 0, -(weeks-1)*7-int(today.Weekday()))

	byDay := make(map[int]int64, len(w.app.WereadReadDays))
	for _, d := range w.app.WereadReadDays {
		if d.Seconds > 0 {
			byDay[d.Day] += d.Seconds
		}
	}
	levels := make([]int, weeks*daysPerWeek)
	activeDays := 0
	var totalSec int64
	for wk := 0; wk < weeks; wk++ {
		for dw := 0; dw < daysPerWeek; dw++ {
			dt := start.AddDate(0, 0, wk*7+dw)
			if dt.After(today) {
				levels[wk*daysPerWeek+dw] = -1
				continue
			}
			sec := byDay[wereadDayFromTime(dt)]
			if sec > 0 {
				activeDays++
				totalSec += sec
			}
			levels[wk*daysPerWeek+dw] = wereadHeatmapLevel(sec)
		}
	}
	totalHrs := fmt.Sprintf("%.1f", float64(totalSec)/3600.0)
	liveLabel := zhText(zh, "阅读脉冲", "Pulse")
	rangeLabel := zhText(zh, "近 3 个月", "LAST 3 MO")
	activeLabel := zhText(zh, fmt.Sprintf("%d 天有阅读", activeDays), fmt.Sprintf("%d active days", activeDays))
	monthsLabel := wereadPulseMonthRange(today, zh)
	lessLabel := zhText(zh, "少", "L")
	moreLabel := zhText(zh, "多", "H")
	tipLabel := zhText(zh, "查看全年阅读统计", "View annual reading stats")

	ramp := wereadHeatmapColors(t)
	const padX float32 = 10
	const gap float32 = 2.5
	availW := max(cardWidth-padX*2-2*mui.Hairline, float32(weeks)*6+float32(weeks-1)*gap)
	cell := max((availW-float32(weeks-1)*gap)/float32(weeks), 6)
	gridW := float32(weeks)*cell + float32(weeks-1)*gap
	gridH := float32(daysPerWeek)*cell + float32(daysPerWeek-1)*gap

	card := ui.ButtonBase(c.Key("weread-sidebar-pulse")).FillWidth().
		Padding(10, padX, 9).Radius(10).
		Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
		Cursor(ui.CursorPointer).Label(liveLabel).Tooltip(tipLabel).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	card.Draw(func(p *ui.Painter, box ui.Rect) {
		if card.Hovered() {
			p.Stroke(box, t.Border.Mix(t.Accent, 0.42), 10, mui.Hairline)
		}
	})
	card.Children(func() {
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			// Head row: accent dot + Pulse | LAST 3 MO
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					ui.Box(c).Width(5.5).Height(5.5).Radius(2.75).Background(t.Accent).Shrink(0)
					ui.Text(c, liveLabel).FontSize(10.5).FontWeight(600).TextColor(t.Accent).SingleLine()
				})
				ui.Text(c, rangeLabel).FontSize(9.5).TextColor(t.Muted).SingleLine().Shrink(0)
			})
			// KPI row: XX.Xh | N active days
			ui.Row(c).FillWidth().AlignItems(ui.Baseline).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Baseline).Gap(2).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, totalHrs).FontSize(20).FontWeight(600).TextColor(t.Text).SingleLine()
					ui.Text(c, "h").FontSize(11).FontWeight(500).TextColor(t.Muted).SingleLine()
				})
				ui.Text(c, activeLabel).FontSize(10.5).TextColor(t.Muted).SingleLine().Shrink(0)
			})
			// 13w x 7d grid. It shares the annual heatmap's workspace animation
			// key because both cards draw in the same frame; a separate key made
			// each call reset the other's start time every frame, pinning both
			// grids at their first-frame scale.
			reduceMotion := w.effectiveReduceMotion(c)
			elapsed := w.workspaceAnimElapsed(WorkspaceWeChatNotes, "hm:annual:"+w.app.WereadTab+":"+w.app.WereadStatsRange, time.Now())
			if !reduceMotion && elapsed < wereadHmPopTotal(weeks) {
				c.AnimationFrame()
			}
			grid := ui.Box(c.Key("weread-sidebar-pulse-grid")).Width(gridW).Height(gridH)
			px, py, hasPtr := grid.PointerPosition()
			hoverWk, hoverDw := -1, -1
			if hasPtr && !reduceMotion {
				step := cell + gap
				if px >= 0 && py >= 0 && step > 0 {
					wk := int(px / step)
					dw := int(py / step)
					if wk >= 0 && wk < weeks && dw >= 0 && dw < daysPerWeek {
						hoverWk, hoverDw = wk, dw
					}
				}
			}
			grid.Draw(func(p *ui.Painter, box ui.Rect) {
				for wk := 0; wk < weeks; wk++ {
					scale := float32(1)
					if !reduceMotion {
						scale = wereadHmPopScale(elapsed, wk)
					}
					s := cell * scale
					pad := (cell - s) * 0.5
					for dw := 0; dw < daysPerWeek; dw++ {
						if wk == hoverWk && dw == hoverDw {
							continue
						}
						lv := levels[wk*daysPerWeek+dw]
						if lv < 0 {
							continue
						}
						r := ui.Rect{
							X: box.X + float32(wk)*(cell+gap) + pad,
							Y: box.Y + float32(dw)*(cell+gap) + pad,
							W: s,
							H: s,
						}
						p.Fill(r, ramp[lv], 2*scale)
					}
				}
				if hoverWk >= 0 && hoverDw >= 0 {
					lv := levels[hoverWk*daysPerWeek+hoverDw]
					if lv >= 0 {
						hs := cell * 1.35
						hpad := (cell - hs) * 0.5
						hr := ui.Rect{
							X: box.X + float32(hoverWk)*(cell+gap) + hpad,
							Y: box.Y + float32(hoverDw)*(cell+gap) + hpad,
							W: hs,
							H: hs,
						}
						p.Fill(hr, ramp[lv], 2*1.35)
						p.Stroke(hr, t.Text, 2*1.35, 1)
					}
				}
			})
			// Footer row: month labels | L/R ramp legend
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, monthsLabel).FontSize(9.5).TextColor(t.Muted).SingleLine().Grow(1)
				ui.Row(c).Gap(2.5).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, lessLabel).FontSize(9.5).TextColor(t.Muted).SingleLine()
					for lv := 0; lv < len(ramp); lv++ {
						ui.Box(c).Width(6.5).Height(6.5).Radius(1.5).Background(ramp[lv])
					}
					ui.Text(c, moreLabel).FontSize(9.5).TextColor(t.Muted).SingleLine()
				})
			})
		})
	})
	if card.Clicked() {
		w.app.WereadTab = "stats"
		w.app.WereadStatsRange = "year"
		w.app.WereadDetailOpen = false
		w.invalidateMainWindow()
	}
}

func wereadPulseMonthRange(today time.Time, zh bool) string {
	enMonths := [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	m0 := today.AddDate(0, -2, 0).Month()
	m1 := today.AddDate(0, -1, 0).Month()
	m2 := today.Month()
	if zh {
		return fmt.Sprintf("%d月 · %d月 · %d月", m0, m1, m2)
	}
	return fmt.Sprintf("%s · %s · %s", enMonths[m0-1], enMonths[m1-1], enMonths[m2-1])
}

func (w *Window) wereadRecallCard(c *ui.Context, t mui.Tokens, zh bool, inner float32, review bool) {
	note, hasNote := wereadTopHighlight(w, w.wereadRecallOffset)
	card := w.wereadCard(c, t).Padding(16, 18).Gap(12).Radius(11)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
				sfsymbols.Symbol(c, "bookmark").Size(14).Color(t.Muted).Element.Role(ui.RoleNone)
				title := zhText(zh, "旧句重逢", "Quote Reunion")
				ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine()
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				nextLabel := zhText(zh, "换一句", "Next quote")
				nextBtn := ui.ButtonBase(c.Key("weread-recall-next")).Height(24).Padding(0, 10).
					Radius(6).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
					Label(nextLabel).Cursor(ui.CursorPointer).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				nextBtn.Draw(func(p *ui.Painter, box ui.Rect) {
					if nextBtn.Hovered() {
						p.Fill(box, t.SurfaceHover, 6)
					}
				})
				nextBtn.Children(func() {
					ui.Text(c, nextLabel).FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine()
				})
				if nextBtn.Clicked() {
					w.wereadRecallOffset++
					wereadRecallFlipAt = time.Now()
					w.invalidateMainWindow()
				}
				if hasNote && strings.TrimSpace(note.Content) != "" {
					copied := !wereadRecallCopiedAt.IsZero() && time.Since(wereadRecallCopiedAt) < 1600*time.Millisecond
					copyLabel := zhText(zh, "复制", "Copy")
					textColor := t.Text
					iconColor := t.Muted
					if copied {
						copyLabel = zhText(zh, "已复制", "Copied")
						textColor = t.Accent
						iconColor = t.Accent
					}
					copyBtn := ui.ButtonBase(c.Key("weread-recall-copy")).Height(24).Padding(0, 10).
						Radius(6).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
						Label(copyLabel).Cursor(ui.CursorPointer).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					copyBtn.Draw(func(p *ui.Painter, box ui.Rect) {
						if copyBtn.Hovered() {
							p.Fill(box, t.SurfaceHover, 6)
						}
					})
					copyBtn.Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							w.copySwapIcon(c, "weread-recall-copy", mui.IconCopy, iconColor, t.Success, 12, copied)
							ui.Text(c, copyLabel).FontSize(11.5).FontWeight(500).TextColor(textColor).SingleLine()
						})
					})
					if copyBtn.Clicked() {
						quote := strings.TrimSpace(note.Content)
						c.WriteClipboardThen(quote, func(err error) {
							if err == nil {
								wereadRecallCopiedAt = time.Now()
								w.noteCopied("weread-recall-copy", c.Now())
								w.invalidateMainWindow()
							}
						})
					}
				}
			})
		})
		if !hasNote {
			ui.Text(c, zhText(zh, "还没有划线，先读几页吧。", "No highlights yet; read a few pages first.")).
				FontSize(12).TextColor(t.Muted).Wrap()
			return
		}
		quote := strings.TrimSpace(note.Content)
		if quote == "" {
			quote = zhText(zh, "（无划线文字）", "(empty highlight)")
		}
		var book core.WereadBook
		if b := w.wereadBook(note.BookID); b != nil {
			book = *b
		}
		kindLabel := zhText(zh, "划线", "Highlight")
		if note.Kind == core.WereadThought {
			kindLabel = zhText(zh, "想法", "Thought")
		}
		timeText := zhText(zh, "未记录", "Unrecorded")
		if ts := core.WereadTimestampTime(note.CreateTime); !ts.IsZero() {
			timeText = ts.Format("2006/01/02 15:04")
		}
		meta := fmt.Sprintf("%s · %s", kindLabel, timeText)
		ui.Row(c.Key(fmt.Sprintf("weread-recall-body-%d", w.wereadRecallOffset))).FillWidth().Gap(18).AlignItems(ui.Stretch).Children(func() {
			w.wereadBookCoverBox(c, t, zh, book, 84, 112, 7)
			quoteCol := ui.Column(c.Key(fmt.Sprintf("weread-recall-quote-%d", w.wereadRecallOffset))).Grow(1).MinWidth(0).Justify(ui.SpaceBetween).Gap(8).Transition(mui.Fade)
			if !w.effectiveReduceMotion(c) && !wereadRecallFlipAt.IsZero() && time.Since(wereadRecallFlipAt) < 200*time.Millisecond {
				quoteCol.Opacity(0.35)
			}
			quoteCol.Children(func() {
				ui.Text(c, meta).FontSize(11.5).TextColor(t.Muted).SingleLine()
				ui.Text(c, "“"+quote+"”").Font(wereadQuoteSerifFont).FontSize(16.5).LineHeight(1.65).TextColor(t.Text).Wrap()
				if sub := wereadNoteBookLabel(w, note); sub != "" {
					ui.Text(c, sub).FontSize(12.5).TextColor(t.Muted).SingleLine()
				}
			})
		})
	})
}

func (w *Window) wereadTodayTraces(c *ui.Context, t mui.Tokens, zh bool, notes []core.WereadNote) {
	card := w.wereadCard(c, t)
	card.Children(func() {
		w.wereadCardTitle(c, t, zhText(zh, "今天留下的痕迹", "Notes left today"))
		if len(notes) == 0 {
			ui.Text(c, zhText(zh, "今天还没有留下笔记，先读几页也很好。", "No notes today yet; reading a few pages is fine.")).
				FontSize(11.5).TextColor(t.Muted).Wrap()
			return
		}
		for _, n := range notes {
			w.wereadNoteLine(c, t, n, zh)
		}
	})
}

func (w *Window) wereadNoteLine(c *ui.Context, t mui.Tokens, n core.WereadNote, zh bool) {
	text := strings.TrimSpace(n.Content)
	if text == "" {
		text = strings.TrimSpace(n.Abstract)
	}
	if text == "" {
		return
	}
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, text).FontSize(12).TextColor(t.Text).Wrap()
		if sub := wereadNoteBookLabel(w, n); sub != "" {
			ui.Text(c, sub).FontSize(10.5).TextColor(t.Muted).SingleLine()
		}
	})
}

func wereadNoteBookLabel(w *Window, n core.WereadNote) string {
	book := w.wereadBook(n.BookID)
	if book == nil {
		return ""
	}
	label := "《" + wereadBookTitle(*book) + "》"
	if strings.TrimSpace(book.Author) != "" {
		label += " · " + book.Author
	}
	return label
}

func wereadFormatDurationEN(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	minutes := (seconds + 59) / 60
	h := minutes / 60
	m := minutes % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}

func zhText(zh bool, zhS, enS string) string {
	if zh {
		return zhS
	}
	return enS
}

func zhWeekday(wd time.Weekday) string {
	names := []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	return names[int(wd)%7]
}

// --- Review ---

func (w *Window) wereadReviewView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	allNotes := w.app.WereadAllNotes
	// The review grid lists highlights and thoughts; long-form book reviews
	// stay counted in the cached total but do not crowd the quote cards.
	visibleNotes := make([]core.WereadNote, 0, len(allNotes))
	for _, n := range allNotes {
		if n.Kind != core.WereadReview {
			visibleNotes = append(visibleNotes, n)
		}
	}
	search := strings.TrimSpace(w.wereadReviewSearch)
	notes := visibleNotes
	if search != "" {
		notes = w.wereadSearchNotes(search)
	}

	title := zhText(zh, "划线与想法回顾", "Highlights Review")
	sub := zhText(zh,
		fmt.Sprintf("共 %d 条本地缓存笔记 · 离线亦可浏览", len(allNotes)),
		fmt.Sprintf("%d cached local notes · available offline", len(allNotes)))
	if search != "" {
		sub = zhText(zh,
			fmt.Sprintf("匹配 %d 条笔记（共 %d 条）", len(notes), len(allNotes)),
			fmt.Sprintf("%d matching notes (of %d)", len(notes), len(allNotes)))
	}

	ui.Row(c.Key("weread-review-head")).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 2, 4, 2).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(t.Text).SingleLine()
			ui.Text(c, sub).FontSize(12).TextColor(t.Muted).SingleLine()
		})
	})

	if len(notes) == 0 {
		card := w.wereadCard(c, t).Padding(24, 20).Radius(11)
		card.Children(func() {
			msg := zhText(zh, "还没有划线或想法记录。", "No highlights or thoughts cached yet.")
			if search != "" {
				msg = zhText(zh, "没有匹配的笔记。", "No matching notes.")
			}
			ui.Text(c, msg).FontSize(12.5).TextColor(t.Muted).Wrap()
		})
		return
	}

	limit := w.wereadReviewLimit
	if limit <= 0 {
		limit = wereadReviewInitial
	}
	display := notes
	if len(display) > limit {
		display = display[:limit]
	}
	const cols = 2
	const gap float32 = 12
	cardW := max((inner-float32(cols-1)*gap)/float32(cols), 220)
	for start := 0; start < len(display); start += cols {
		end := min(start+cols, len(display))
		chunk := display[start:end]
		ui.Row(c.Key(fmt.Sprintf("weread-review-row-%d", start))).FillWidth().Gap(gap).AlignItems(ui.Stretch).Children(func() {
			for idx, n := range chunk {
				n := n
				var book core.WereadBook
				if b := w.wereadBook(n.BookID); b != nil {
					book = *b
				}
				kindLabel := zhText(zh, "划线", "Highlight")
				if n.Kind == core.WereadThought {
					kindLabel = zhText(zh, "想法", "Thought")
				}
				timeText := zhText(zh, "未记录", "Unrecorded")
				if ts := core.WereadTimestampTime(n.CreateTime); !ts.IsZero() {
					timeText = ts.Format("2006/01/02 15:04")
				}
				meta := fmt.Sprintf("%s · %s", kindLabel, timeText)
				quote := strings.TrimSpace(n.Content)
				if quote == "" {
					quote = strings.TrimSpace(n.Abstract)
				}
				if quote == "" {
					quote = zhText(zh, "（无文字内容）", "(empty note)")
				}
				bookLabel := wereadNoteBookLabel(w, n)
				card := ui.Row(c.Key(fmt.Sprintf("weread-rev-card-%d-%s", start+idx, n.ID))).
					Width(cardW).Shrink(0).Padding(14, 14).Gap(12).AlignItems(ui.Start).
					Radius(10).Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
				card.Children(func() {
					w.wereadBookCoverBox(c, t, zh, book, 46, 61, 5)
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, meta).FontSize(11).TextColor(t.Muted).SingleLine()
						ui.Text(c, "“"+quote+"”").Font(wereadQuoteSerifFont).FontSize(13.5).LineHeight(1.58).TextColor(t.Text).MaxLines(4).Wrap()
						if bookLabel != "" {
							ui.Text(c, bookLabel).FontSize(11.5).TextColor(t.Muted).SingleLine()
						}
					})
				})
			}
		})
	}
}

func (w *Window) wereadSearchNotes(q string) []core.WereadNote {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	out := make([]core.WereadNote, 0)
	for _, n := range w.app.WereadAllNotes {
		hay := strings.ToLower(n.Content + " " + n.Abstract + " " + n.ChapterName)
		if b := w.wereadBook(n.BookID); b != nil {
			hay += " " + strings.ToLower(b.Title+" "+b.Author)
		}
		if strings.Contains(hay, q) {
			out = append(out, n)
		}
	}
	return out
}

func (w *Window) wereadCalendar(c *ui.Context, t mui.Tokens, zh bool, now time.Time, selected int, counts map[int]int) {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	daysInMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
	offset := int(first.Weekday())
	// Monday-first grid matches the calendar preview layout.
	offset = (offset + 6) % 7
	for _, wd := range []string{zhText(zh, "一", "M"), zhText(zh, "二", "T"), zhText(zh, "三", "W"), zhText(zh, "四", "T"), zhText(zh, "五", "F"), zhText(zh, "六", "S"), zhText(zh, "日", "S")} {
		_ = wd
	}
	gridCols := 7
	cells := make([]int, 0, gridCols*6)
	for i := 0; i < offset; i++ {
		cells = append(cells, 0)
	}
	for d := 1; d <= daysInMonth; d++ {
		cells = append(cells, d)
	}
	for len(cells)%gridCols != 0 {
		cells = append(cells, 0)
	}
	// Weekday header
	header := ui.Row(c).FillWidth().Gap(4)
	header.Children(func() {
		for _, wd := range []string{zhText(zh, "一", "Mon"), zhText(zh, "二", "Tue"), zhText(zh, "三", "Wed"), zhText(zh, "四", "Thu"), zhText(zh, "五", "Fri"), zhText(zh, "六", "Sat"), zhText(zh, "日", "Sun")} {
			ui.Box(c).Grow(1).Height(14).Center().Children(func() {
				ui.Text(c, wd).FontSize(10).TextColor(t.Faint).SingleLine()
			})
		}
	})
	ui.Box(c).Height(1)
	for start := 0; start < len(cells); start += gridCols {
		row := ui.Row(c).FillWidth().Gap(4)
		row.Children(func() {
			for _, day := range cells[start : start+gridCols] {
				if day == 0 {
					ui.Box(c).Grow(1).Height(24)
					continue
				}
				day := day
				count := counts[now.Year()*10000+int(now.Month())*100+day]
				alpha := float32(0)
				switch {
				case count >= 3:
					alpha = 0.32
				case count == 2:
					alpha = 0.22
				case count == 1:
					alpha = 0.14
				}
				bg := t.SurfaceAlt
				textColor := t.Muted
				if count > 0 {
					bg = t.Accent.Alpha(alpha)
					textColor = t.Accent
				}
				cell := ui.ButtonBase(c.Key(fmt.Sprintf("weread-review-day:%d", day))).Grow(1).Height(24).
					Radius(4).Background(bg).Label(fmt.Sprintf("%d", day)).Cursor(ui.CursorPointer).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				if selected == now.Year()*10000+int(now.Month())*100+day {
					cell.Border(mui.Hairline, t.Accent)
				}
				cell.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", day)).FontSize(10).TextColor(textColor).SingleLine()
				})
				if cell.Clicked() {
					w.app.WereadReviewDay = now.Year()*10000 + int(now.Month())*100 + day
					w.invalidateMainWindow()
				}
			}
		})
	}
}

// --- Shelf ---

func wereadRelativeTime(zh bool, ms int64, now time.Time) string {
	if ms <= 0 {
		return zhText(zh, "未同步", "Not synced")
	}
	diff := now.Sub(time.UnixMilli(ms))
	if diff < 0 {
		diff = 0
	}
	switch {
	case diff < time.Minute:
		return zhText(zh, "刚刚", "just now")
	case diff < time.Hour:
		m := int(diff.Minutes())
		return zhText(zh, fmt.Sprintf("%d 分钟前", m), fmt.Sprintf("%dm ago", m))
	case diff < 24*time.Hour:
		h := int(diff.Hours())
		return zhText(zh, fmt.Sprintf("%d 小时前", h), fmt.Sprintf("%dh ago", h))
	case diff < 30*24*time.Hour:
		d := int(diff.Hours() / 24)
		return zhText(zh, fmt.Sprintf("%d 天前", d), fmt.Sprintf("%dd ago", d))
	case diff < 365*24*time.Hour:
		mo := int(diff.Hours() / (24 * 30))
		if mo < 1 {
			mo = 1
		}
		return zhText(zh, fmt.Sprintf("%d 月前", mo), fmt.Sprintf("%dmo ago", mo))
	default:
		y := int(diff.Hours() / (24 * 365))
		if y < 1 {
			y = 1
		}
		return zhText(zh, fmt.Sprintf("%d 年前", y), fmt.Sprintf("%dy ago", y))
	}
}

func (w *Window) wereadShelfView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	allBooks := w.app.WereadBooks
	sq := strings.ToLower(strings.TrimSpace(wereadShelfSearch))
	books := allBooks
	if sq != "" {
		filtered := make([]core.WereadBook, 0, len(allBooks))
		for _, b := range allBooks {
			if strings.Contains(strings.ToLower(b.Title), sq) || strings.Contains(strings.ToLower(b.Author), sq) {
				filtered = append(filtered, b)
			}
		}
		books = filtered
	}

	syncLabel := zhText(zh, "未同步", "Not synced")
	if w.app.WereadLastSyncedAt > 0 {
		rel := wereadRelativeTime(zh, w.app.WereadLastSyncedAt, w.app.clockNow())
		syncLabel = zhText(zh, "最近同步 "+rel, "Synced "+rel)
	}

	card := w.wereadCard(c, t).Padding(16, 18).Gap(14).Radius(11)
	card.Children(func() {
		// Top row: KPI summary + right search box
		ui.Row(c.Key("weread-shelf-head")).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", wereadDisplayBookCount(len(allBooks)))).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine()
					ui.Text(c, zhText(zh, "本书籍", "books")).FontSize(12.5).TextColor(t.Muted).SingleLine()
				})
				ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", len(w.app.WereadAllNotes))).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine()
					ui.Text(c, zhText(zh, "个本地笔记", "notes")).FontSize(12.5).TextColor(t.Muted).SingleLine()
				})
				ui.Text(c, syncLabel).FontSize(12.5).TextColor(t.Muted).SingleLine()
			})
			searchPlaceholder := zhText(zh, "搜索书名或作者…", "Search title or author…")
			searchField := ui.TextInput(c.Key("weread-shelf-search"), &wereadShelfSearch).Width(240).Height(28).
				PaddingX(mui.Space(2)).Radius(7).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
				TextColor(t.Text).Label(searchPlaceholder).Placeholder(searchPlaceholder)
			mui.Control.Apply(searchField)
		})

		if len(books) == 0 {
			msg := zhText(zh, "书架还是空的。", "Your shelf is empty.")
			if sq != "" {
				msg = zhText(zh, "没有找到匹配的书籍。", "No matching books found.")
			}
			ui.Text(c, msg).FontSize(12.5).TextColor(t.Muted).Wrap()
			return
		}

		// 6-column grid with the prototype's 32 px gutters and 8/4/6 grid padding.
		contentW := max(inner-36-8, 360)
		const gapX float32 = 32
		const gapY float32 = 30
		cols := 6
		if contentW < 700 {
			cols = 4
		}
		if contentW < 460 {
			cols = 3
		}
		cardW := (contentW - float32(cols-1)*gapX) / float32(cols)
		coverH := cardW * 4 / 3
		for start := 0; start < len(books); start += cols {
			end := min(start+cols, len(books))
			chunk := books[start:end]
			row := ui.Row(c.Key(fmt.Sprintf("weread-shelf-row-%d", start))).FillWidth().Gap(gapX).AlignItems(ui.Start)
			if start == 0 {
				row.Padding(8, 4, 0, 4)
			} else {
				row.Padding(gapY-14, 4, 0, 4)
			}
			row.Children(func() {
				for _, b := range chunk {
					b := b
					btn := ui.ButtonBase(c.Key("weread-book:" + b.BookID)).Width(cardW).Shrink(0).
						Cursor(ui.CursorPointer).Label(wereadBookTitle(b)).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					btn.Children(func() {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							w.wereadBookCoverBox(c, t, zh, b, cardW, coverH, 7)
							ui.Text(c, wereadBookTitle(b)).FontSize(12).FontWeight(600).TextColor(t.Text).
								MaxLines(2).Wrap()
							author := strings.TrimSpace(b.Author)
							if author == "" {
								author = zhText(zh, "未知作者", "Unknown author")
							}
							ui.Text(c, author).FontSize(11).TextColor(t.Muted).SingleLine()
						})
					})
					if btn.Clicked() {
						w.app.WereadSelectedBookID = b.BookID
						w.app.WereadDetailTab = "highlights"
						w.app.WereadDetailOpen = true
						w.app.WereadTab = "shelf"
						w.wereadPopularErr = ""
						w.app.WereadPopularHighlights = nil
						_ = w.app.ReloadWeread()
						w.invalidateMainWindow()
					}
				}
			})
		}
	})
}

// wereadBookCoverBox draws a consistent 3:4 book cover with border and subtle
// shadow fallback when the image is missing or still loading.
func (w *Window) wereadBookCoverBox(c *ui.Context, t mui.Tokens, zh bool, b core.WereadBook, width, height, radius float32) ui.Element {
	box := ui.Box(c).Width(width).Height(height).Shrink(0).Radius(radius).Clip().
		Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
	if url := strings.TrimSpace(b.CoverURL); url != "" {
		opts := imgcache.Options{MaxSide: int(max(width, height) * 2)}
		if src, _ := imgcache.Load(c, url, opts); src != nil {
			box.Children(func() {
				ui.Image(c, src).Fit(ui.Cover).Fill().Role(ui.RoleImage).Label(wereadCoverLabel(zh, b))
			})
			return box
		}
	}
	box = box.Center()
	box.Children(func() {
		ui.Text(c, "?").FontSize(max(12, min(width*0.36, 22))).FontWeight(600).TextColor(t.Muted).
			SingleLine().TextAlign(ui.Center)
	})
	return box
}

// wereadShelfCover draws the book's real cover once it loads and falls back
// to "?" while the picture is absent or still loading.
func (w *Window) wereadShelfCover(c *ui.Context, t mui.Tokens, zh bool, b core.WereadBook, cardW float32) ui.Element {
	box := ui.Box(c).FillWidth().Height(wereadCoverHigh).Radius(4).Clip().Background(t.SurfaceAlt)
	if url := strings.TrimSpace(b.CoverURL); url != "" {
		opts := imgcache.Options{MaxSide: int(max(cardW, wereadCoverHigh) * 2)}
		if src, _ := imgcache.Load(c, url, opts); src != nil {
			box.Children(func() {
				ui.Image(c, src).Fit(ui.Cover).Fill().Role(ui.RoleImage).Label(wereadCoverLabel(zh, b))
			})
			return box
		}
	}
	box = box.Center()
	box.Children(func() {
		ui.Text(c, "?").FontSize(20).FontWeight(600).TextColor(t.Muted).
			SingleLine().TextAlign(ui.Center)
	})
	return box
}

func wereadCoverLabel(zh bool, b core.WereadBook) string {
	if zh {
		return "书籍封面：" + wereadBookTitle(b)
	}
	return "Book cover: " + wereadBookTitle(b)
}

// --- Detail ---

func (w *Window) wereadDetailView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	book := w.wereadBook(w.app.WereadSelectedBookID)
	if book == nil && len(w.app.WereadBooks) > 0 {
		book = &w.app.WereadBooks[0]
		w.app.WereadSelectedBookID = book.BookID
	}
	if book == nil {
		w.wereadEmptyState(c, t, zh)
		return
	}
	// Breadcrumb topbar with a back-to-shelf button.
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		crumbs := fmt.Sprintf("%s / %s", wereadShelfTitle(zh), wereadBookTitle(*book))
		if !zh {
			crumbs = fmt.Sprintf("Shelf / %s", wereadBookTitle(*book))
		}
		mui.Secondary.Apply(ui.Text(c, crumbs)).TextColor(t.Muted).SingleLine().Grow(1)
		backLabel := zhText(zh, "返回书架", "Back to shelf")
		back := ui.ButtonBase(c.Key("weread-detail-back")).Height(26).Padding(0, mui.Space(2)).
			Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
			Label(backLabel).Cursor(ui.CursorPointer).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		back.Children(func() {
			ui.Text(c, backLabel).FontSize(11.5).TextColor(t.Text).SingleLine()
		})
		if back.Clicked() {
			w.app.WereadDetailOpen = false
			w.invalidateMainWindow()
		}
	})
	ui.Box(c).Height(mui.Space(2))
	head := w.wereadCard(c, t)
	head.Children(func() {
		title := wereadBookTitle(*book)
		ui.Text(c, title).FontSize(15).FontWeight(700).TextColor(t.Text).Wrap()
		highlights := w.app.WereadNotesFor(book.BookID, core.WereadHighlight)
		thoughts := w.app.WereadNotesFor(book.BookID, core.WereadThought)
		reviews := w.app.WereadNotesFor(book.BookID, core.WereadReview)
		notesTotal := 0
		for _, b := range w.app.WereadBooks {
			if b.BookID == book.BookID {
				notesTotal = b.ReviewCount
				break
			}
		}
		meta := fmt.Sprintf("阅读 %s · 阅读进度 %d%% · %d 条划线 · %d 条笔记",
			wereadFormatDuration(book.ReadingTime), book.ReadingProgress, len(highlights), max(notesTotal, len(thoughts)+len(reviews)))
		if !zh {
			meta = fmt.Sprintf("Read %s · %d%% progress · %d highlights · %d notes",
				wereadFormatDurationEN(book.ReadingTime), book.ReadingProgress, len(highlights), max(notesTotal, len(thoughts)+len(reviews)))
		}
		ui.Text(c, meta).FontSize(11).TextColor(t.Muted).Wrap()
		row := ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center)
		row.Children(func() {
			openLabel := zhText(zh, "去阅读", "Open in WeRead")
			open := ui.ButtonBase(c.Key("weread-detail-open")).Height(26).Padding(0, mui.Space(2)).
				Radius(mui.RadiusControl).Background(t.SurfaceAlt).Label(openLabel).Cursor(ui.CursorPointer).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			open.Children(func() {
				ui.Text(c, openLabel).FontSize(11.5).TextColor(t.Text).SingleLine()
			})
			if open.Clicked() {
				c.OpenURL("https://weread.qq.com/web/reader/" + book.BookID)
			}
			refreshLabel := zhText(zh, "同步笔记", "Sync notes")
			if w.app.WereadSyncing {
				refreshLabel = zhText(zh, "同步中…", "Syncing…")
			}
			refresh := ui.ButtonBase(c.Key("weread-detail-refresh")).Height(26).Padding(0, mui.Space(2)).
				Radius(mui.RadiusControl).Background(t.SurfaceAlt).Label(refreshLabel).Cursor(ui.CursorPointer).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			refresh.Children(func() {
				ui.Text(c, refreshLabel).FontSize(11.5).TextColor(t.Text).SingleLine()
			})
			if refresh.Clicked() {
				w.startWereadBookSync(book.BookID)
			}
		})
	})
	ui.Box(c).Height(mui.Space(2))
	tabs := w.wereadCard(c, t)
	tabs.Children(func() {
		detailTab := w.app.WereadDetailTab
		if detailTab == "" {
			detailTab = "highlights"
		}
		row := ui.Row(c).FillWidth().Gap(mui.Space(2)).AlignItems(ui.Center)
		row.Children(func() {
			for _, tb := range []struct{ key, zh, en string }{
				{"highlights", "划线", "Highlights"},
				{"thoughts", "笔记", "Thoughts"},
				{"popular", "热门划线", "Popular"},
				{"reviews", "书评", "Reviews"},
			} {
				tb := tb
				label := zhText(zh, tb.zh, tb.en)
				selected := detailTab == tb.key
				btn := ui.ButtonBase(c.Key("weread-detail-tab:"+tb.key)).Height(26).Padding(0, mui.Space(2)).
					Radius(mui.RadiusControl).Label(label).Cursor(ui.CursorPointer).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				if selected {
					btn.Background(t.Accent.Alpha(0.12))
				}
				btn.Children(func() {
					color := t.Muted
					if selected {
						color = t.Accent
					}
					ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(color).SingleLine()
				})
				if btn.Clicked() {
					w.app.WereadDetailTab = tb.key
					w.wereadPopularErr = ""
					if tb.key == "popular" && len(w.app.WereadPopularHighlights) == 0 && !w.wereadPopularLoading {
						w.startWereadPopular(book.BookID)
					} else {
						w.invalidateMainWindow()
					}
				}
			}
		})
		if w.wereadPopularErr != "" && detailTab == "popular" {
			ui.Text(c, w.wereadPopularErr).FontSize(11.5).TextColor(t.Danger).Wrap()
		}
		list := ui.Column(c.Key("weread-detail-list")).FillWidth().Gap(mui.Space(1.5)).Padding(mui.Space(1.5), 0, 0, 0)
		list.Children(func() {
			switch detailTab {
			case "highlights":
				w.wereadDetailNotes(c, t, zh, w.app.WereadNotesFor(book.BookID, core.WereadHighlight), zhText(zh, "这本书还没有划线。", "No highlights for this book yet."))
			case "thoughts":
				w.wereadDetailNotes(c, t, zh, w.app.WereadNotesFor(book.BookID, core.WereadThought), zhText(zh, "这本书还没有想法笔记。", "No thoughts for this book yet."))
			case "reviews":
				w.wereadDetailNotes(c, t, zh, w.app.WereadNotesFor(book.BookID, core.WereadReview), zhText(zh, "这本书还没有书评。", "No reviews for this book yet."))
			case "popular":
				if w.wereadPopularLoading {
					ui.Text(c, zhText(zh, "正在加载热门划线…", "Loading popular highlights…")).FontSize(11.5).TextColor(t.Muted)
				} else if len(w.app.WereadPopularHighlights) == 0 {
					ui.Text(c, zhText(zh, "这本书还没有热门划线。", "No popular highlights for this book yet.")).FontSize(11.5).TextColor(t.Muted)
				} else {
					for _, h := range w.app.WereadPopularHighlights {
						ui.Column(c).Gap(2).Children(func() {
							ui.Text(c, "“"+h.MarkText+"”").FontSize(12).TextColor(t.Text).Wrap()
							sub := fmt.Sprintf("%d 人划线", h.TotalCount)
							if !zh {
								sub = fmt.Sprintf("%d readers highlighted", h.TotalCount)
							}
							if h.ChapterTitle != "" {
								sub += " · " + h.ChapterTitle
							}
							ui.Text(c, sub).FontSize(10.5).TextColor(t.Muted).SingleLine()
						})
					}
				}
			}
		})
	})
}

func (w *Window) wereadDetailNotes(c *ui.Context, t mui.Tokens, zh bool, notes []core.WereadNote, empty string) {
	if len(notes) == 0 {
		ui.Text(c, empty).FontSize(11.5).TextColor(t.Muted).Wrap()
		return
	}
	for _, n := range notes {
		ui.Column(c).Gap(2).Children(func() {
			if n.Content != "" {
				ui.Text(c, n.Content).FontSize(12).TextColor(t.Text).Wrap()
			}
			if n.Abstract != "" && n.Abstract != n.Content {
				ui.Text(c, "“"+n.Abstract+"”").FontSize(11).TextColor(t.Muted).Wrap()
			}
			subParts := make([]string, 0, 3)
			if n.ChapterName != "" {
				subParts = append(subParts, n.ChapterName)
			}
			if day := wereadNoteDay(n); day > 0 {
				subParts = append(subParts, fmt.Sprintf("%04d/%02d/%02d", day/10000, (day/100)%100, day%100))
			}
			if n.Range != "" {
				subParts = append(subParts, "位置 "+n.Range)
			}
			if len(subParts) > 0 {
				ui.Text(c, strings.Join(subParts, " · ")).FontSize(10.5).TextColor(t.Muted).SingleLine()
			}
		})
	}
}

// --- Stats ---

type wereadBar struct {
	Label   string
	Seconds int64
}

func wereadBarGrowScale(elapsed time.Duration, index int, reduceMotion bool) float32 {
	if reduceMotion {
		return 1
	}
	delay := time.Duration(index*18) * time.Millisecond
	if elapsed <= delay {
		return 0.08
	}
	const dur = 360 * time.Millisecond
	p := float32(elapsed-delay) / float32(dur)
	if p >= 1 {
		return 1
	}
	// Cubic ease-out matching --ease-spatial-decel
	inv := 1 - p
	return 0.08 + 0.92*(1-inv*inv*inv)
}

func (w *Window) wereadStatsView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	rng := w.app.WereadStatsRange
	if rng == "" {
		rng = "month"
	}
	summary, bars, topBooks, categories, pubs, rangeLabel := w.wereadStatsData(rng, zh)
	reduceMotion := w.effectiveReduceMotion(c)
	// Share the workspace animation key with the heatmap cards rendered in the
	// same frame so neither resets the other's start time.
	chartElapsed := w.workspaceAnimElapsed(WorkspaceWeChatNotes, "hm:annual:"+w.app.WereadTab+":"+rng, time.Now())
	if !reduceMotion && chartElapsed < time.Duration(len(bars)*18+360)*time.Millisecond {
		c.AnimationFrame()
	}

	// Top bar: segmented range control + period label + Export button
	ui.Row(c.Key("weread-stats-topbar")).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 0, 4, 0).Children(func() {
		rangeTabs := ui.Row(c.Key("weread-stats-ranges")).AlignItems(ui.Center).Gap(2).
			Padding(2, 2).Radius(8).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
		rangeOptions := []struct{ key, zh, en string }{
			{"week", "周", "Week"},
			{"month", "月", "Month"},
			{"year", "年", "Year"},
			{"all", "全部", "All"},
		}
		var rangeEls []ui.Element
		rangeSelected := 0
		rangeTabs.Children(func() {
			rangeEls = make([]ui.Element, len(rangeOptions))
			for i, tab := range rangeOptions {
				tab := tab
				label := zhText(zh, tab.zh, tab.en)
				selected := rng == tab.key
				if selected {
					rangeSelected = i
				}
				btn := ui.ButtonBase(c.Key("weread-stats-range:"+tab.key)).Height(24).Padding(0, 11).
					Radius(6).Label(label).Cursor(ui.CursorPointer).Background(ui.Transparent).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				rangeEls[i] = btn
				btn.Children(func() {
					color := t.Muted
					if selected {
						color = t.Text
					}
					ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(color).SingleLine()
				})
				if btn.Clicked() {
					w.app.WereadStatsRange = tab.key
					w.invalidateMainWindow()
				}
			}
		})
		segSt := segThumbFor("weread-stats-ranges")
		segReduce := w.effectiveReduceMotion(c)
		rangeTabs.Draw(func(p *ui.Painter, box ui.Rect) {
			if rangeSelected < 0 || rangeSelected >= len(rangeEls) {
				return
			}
			target := rangeEls[rangeSelected].LayoutBounds()
			if target.W <= 0 {
				return
			}
			relX := target.X - box.X
			now := c.Now()
			if !segSt.init || segReduce {
				segSt.init = true
				segSt.selIdx = rangeSelected
				segSt.fromX, segSt.fromW = relX, target.W
				segSt.toX, segSt.toW = relX, target.W
				segSt.curX, segSt.curW = relX, target.W
				segSt.start = time.Time{}
			} else if segSt.selIdx != rangeSelected {
				segSt.fromX, segSt.fromW = segSt.curX, segSt.curW
				segSt.toX, segSt.toW = relX, target.W
				segSt.selIdx = rangeSelected
				segSt.start = now
			} else if segSt.start.IsZero() {
				segSt.toX, segSt.toW = relX, target.W
				segSt.curX, segSt.curW = relX, target.W
			}
			if !segSt.start.IsZero() {
				elapsed := now.Sub(segSt.start)
				if elapsed >= segThumbDuration {
					segSt.curX, segSt.curW = segSt.toX, segSt.toW
					segSt.start = time.Time{}
				} else {
					prog := float32(elapsed) / float32(segThumbDuration)
					segSt.curX = mui.Lerp(segSt.fromX, segSt.toX, mui.EaseProgress(mui.EaseJelly, prog))
					segSt.curW = mui.Lerp(segSt.fromW, segSt.toW, mui.EaseProgress(mui.EaseDrawer, prog))
					c.AnimationFrame()
				}
			}
			thumb := ui.Rect{X: box.X + segSt.curX, Y: box.Y + 2, W: segSt.curW, H: box.H - 4}
			p.Fill(thumb, t.Surface, 6)
			p.Stroke(thumb, t.BorderSoft, 6, mui.Hairline)
		})
		ui.Box(c).Grow(1)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, rangeLabel).FontSize(12).TextColor(t.Muted).SingleLine()
			exportLabel := zhText(zh, "导出图片", "Export")
			exportBtn := ui.ButtonBase(c.Key("weread-stats-export")).Height(26).Padding(0, 10).
				Radius(6).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
				Cursor(ui.CursorPointer).Label(exportLabel).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			exportBtn.Draw(func(p *ui.Painter, box ui.Rect) {
				if exportBtn.Hovered() {
					p.Fill(box, t.SurfaceHover, 6)
				}
			})
			exportBtn.Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					sfsymbols.Symbol(c, "square.and.arrow.up").Size(11).Color(t.Muted).Element.Role(ui.RoleNone)
					ui.Text(c, exportLabel).FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine()
				})
			})
		})
	})

	if rng == "year" || rng == "all" {
		w.wereadAnnualHeatmap(c, t, zh, inner)
	}

	// Stats top row: 1.15 : 1 (Hero summary + 5 KPIs | Bar chart)
	const gap float32 = 14
	leftW := (inner - gap) * 1.15 / 2.15
	rightW := inner - gap - leftW
	ui.Row(c.Key("weread-stats-top-row")).FillWidth().Gap(gap).AlignItems(ui.Stretch).Children(func() {
		heroCard := w.wereadCard(c, t).Width(leftW).Padding(12, 16).Gap(8).Radius(11)
		heroCard.Children(func() {
			ui.Text(c, zhText(zh, "累计阅读时长", "Total Reading Time")).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine()
			hrs := summary.TotalSeconds / 3600
			mins := (summary.TotalSeconds % 3600) / 60
			ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", hrs)).FontSize(34).FontWeight(600).TextColor(t.Text).SingleLine()
				ui.Text(c, zhText(zh, "小时", "h")).FontSize(13).FontWeight(500).TextColor(t.Muted).SingleLine()
				ui.Text(c, fmt.Sprintf("%d", mins)).FontSize(34).FontWeight(600).TextColor(t.Text).SingleLine()
				ui.Text(c, zhText(zh, "分钟", "m")).FontSize(13).FontWeight(500).TextColor(t.Muted).SingleLine()
			})
			sub := zhText(zh,
				fmt.Sprintf("日均阅读 %s · %d天阅读", wereadFormatDuration(summary.AverageSeconds), summary.ReadDays),
				fmt.Sprintf("Avg %s/day · %d days reading", wereadFormatDurationEN(summary.AverageSeconds), summary.ReadDays))
			switch rng {
			case "week":
				sub = zhText(zh,
					fmt.Sprintf("日均阅读 %s", wereadFormatDuration(summary.AverageSeconds)),
					fmt.Sprintf("Avg %s/day", wereadFormatDurationEN(summary.AverageSeconds)))
			case "month":
				if summary.HasMonthOverMonth {
					arrow := "↑"
					delta := summary.MonthOverMonth
					if delta < 0 {
						arrow = "↓"
						delta = -delta
					}
					sub = zhText(zh,
						fmt.Sprintf("日均阅读 %s · 比上月 %s%d%%", wereadFormatDuration(summary.AverageSeconds), arrow, delta),
						fmt.Sprintf("Avg %s/day · %s%d%% vs last month", wereadFormatDurationEN(summary.AverageSeconds), arrow, delta))
				}
			case "all":
				earliest := 0
				for _, d := range w.app.WereadReadDays {
					if d.Seconds > 0 && (earliest == 0 || d.Day < earliest) {
						earliest = d.Day
					}
				}
				if earliest > 0 {
					sub = zhText(zh,
						fmt.Sprintf("%04d-%02d-%02d 至今 · 日均阅读 %s · 相伴 %d 天", earliest/10000, (earliest/100)%100, earliest%100, wereadFormatDuration(summary.AverageSeconds), summary.ReadDays),
						fmt.Sprintf("Since %04d-%02d-%02d · Avg %s/day · %d days together", earliest/10000, (earliest/100)%100, earliest%100, wereadFormatDurationEN(summary.AverageSeconds), summary.ReadDays))
				}
			case "year":
				if summary.HasYearOverYear {
					arrow := "↑"
					delta := summary.YearOverYear
					if delta < 0 {
						arrow = "↓"
						delta = -delta
					}
					sub = zhText(zh,
						fmt.Sprintf("日均阅读 %s · 比去年 %s%d%%", wereadFormatDuration(summary.AverageSeconds), arrow, delta),
						fmt.Sprintf("Avg %s/day · %s%d%% vs last year", wereadFormatDurationEN(summary.AverageSeconds), arrow, delta))
				}
			}
			if summary.Subline != "" && zh {
				sub = summary.Subline
			}
			ui.Text(c, sub).FontSize(12).TextColor(t.Muted).SingleLine()

			// KPI tiles matched to the prototype (year includes all 5 metrics).
			var kpis []struct{ val, unit, label string }
			switch rng {
			case "year":
				kpis = []struct{ val, unit, label string }{
					{fmt.Sprintf("%d", summary.ReadDays), zhText(zh, "天", "d"), zhText(zh, "阅读天数", "Days")},
					{fmt.Sprintf("%d", summary.AverageSeconds/60), zhText(zh, "分钟", "m"), zhText(zh, "日均时长", "Avg/day")},
					{fmt.Sprintf("%d", summary.BooksRead), zhText(zh, "本", ""), zhText(zh, "读过", "Read")},
					{fmt.Sprintf("%d", summary.Finished), zhText(zh, "本", ""), zhText(zh, "读完", "Finished")},
					{fmt.Sprintf("%d", summary.Notes), zhText(zh, "条", ""), zhText(zh, "笔记", "Notes")},
				}
			case "all":
				kpis = []struct{ val, unit, label string }{
					{fmt.Sprintf("%d", summary.ReadDays), zhText(zh, "天", "d"), zhText(zh, "阅读天数", "Days")},
					{fmt.Sprintf("%d", summary.BooksRead), zhText(zh, "本", ""), zhText(zh, "读过", "Read")},
					{fmt.Sprintf("%d", summary.Finished), zhText(zh, "本", ""), zhText(zh, "读完", "Finished")},
					{fmt.Sprintf("%d", summary.Notes), zhText(zh, "条", ""), zhText(zh, "笔记", "Notes")},
				}
			default:
				avgVal := fmt.Sprintf("%d", summary.AverageSeconds/60)
				avgUnit := zhText(zh, "分钟", "m")
				if rng == "week" {
					hrs := summary.AverageSeconds / 3600
					mins := (summary.AverageSeconds % 3600) / 60
					if hrs > 0 {
						avgVal = fmt.Sprintf("%d", hrs)
						if mins > 0 {
							avgUnit = zhText(zh, fmt.Sprintf("小时%d分", mins), fmt.Sprintf("h %dm", mins))
						} else {
							avgUnit = zhText(zh, "小时", "h")
						}
					} else {
						avgVal = fmt.Sprintf("%d", mins)
					}
				}
				kpis = []struct{ val, unit, label string }{
					{fmt.Sprintf("%d", summary.ReadDays), zhText(zh, "天", "d"), zhText(zh, "阅读天数", "Days")},
					{avgVal, avgUnit, zhText(zh, "日均时长", "Avg/day")},
					{fmt.Sprintf("%d", summary.BooksRead), zhText(zh, "本", ""), zhText(zh, "读过", "Read")},
					{fmt.Sprintf("%d", summary.Notes), zhText(zh, "条", ""), zhText(zh, "笔记", "Notes")},
				}
			}
			ui.Row(c).FillWidth().Gap(8).Padding(4, 0, 0, 0).Children(func() {
				for _, k := range kpis {
					ui.Column(c).Grow(1).MinWidth(0).Padding(9, 8).Gap(2).Radius(8).Background(t.SurfaceAlt).Children(func() {
						ui.Row(c).AlignItems(ui.Baseline).Gap(2).Children(func() {
							ui.Text(c, k.val).FontSize(16).FontWeight(600).TextColor(t.Text).SingleLine()
							if k.unit != "" {
								ui.Text(c, k.unit).FontSize(10.5).TextColor(t.Muted).SingleLine()
							}
						})
						ui.Text(c, k.label).FontSize(10.5).TextColor(t.Muted).SingleLine()
					})
				}
			})
		})

		barCard := w.wereadCard(c, t).Width(rightW).Padding(12, 16).Gap(8).Radius(11)
		barCard.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				sfsymbols.Symbol(c, "chart.bar").Size(14).Color(t.Muted).Element.Role(ui.RoleNone)
				ui.Text(c, zhText(zh, "阅读时长分布", "Daily Duration")).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine()
			})
			w.wereadStatsBars(c, t, bars, chartElapsed, reduceMotion)
		})
	})

	// Stats bottom two-column row: Top books | Categories
	half := (inner - gap) / 2
	ui.Row(c.Key("weread-stats-two-col")).FillWidth().Gap(gap).AlignItems(ui.Stretch).Children(func() {
		topCard := w.wereadCard(c, t).Width(half).Padding(12, 16).Gap(6).Radius(11)
		topCard.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				sfsymbols.Symbol(c, "book").Size(14).Color(t.Muted).Element.Role(ui.RoleNone)
				ui.Text(c, zhText(zh, "阅读时长 Top 榜", "Top Books")).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine()
			})
			if len(topBooks) == 0 {
				ui.Text(c, zhText(zh, "这个周期还没有阅读时长记录。", "No reading time in this period yet.")).FontSize(12).TextColor(t.Muted).Wrap()
			} else {
				maxSecs := topBooks[0].Seconds
				for i, b := range topBooks {
					if i >= 5 {
						break
					}
					dur := wereadFormatDuration(b.Seconds)
					if !zh {
						dur = wereadFormatDurationEN(b.Seconds)
					}
					ratio := float32(0)
					if maxSecs > 0 {
						ratio = float32(b.Seconds) / float32(maxSecs)
					}
					scale := wereadBarGrowScale(chartElapsed, i, reduceMotion)
					ui.Row(c).FillWidth().Gap(10).Padding(2, 0).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", i+1)).Width(16).FontSize(12).FontWeight(600).TextColor(t.Muted).TextAlign(ui.Center).SingleLine()
						var book core.WereadBook
						if bk := w.wereadBook(b.BookID); bk != nil {
							book = *bk
						} else {
							book.Title = b.Title
						}
						w.wereadBookCoverBox(c, t, zh, book, 28, 36, 4)
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Baseline).Children(func() {
								ui.Text(c, b.Title).FontSize(12.5).FontWeight(500).TextColor(t.Text).SingleLine().Grow(1)
								ui.Text(c, dur).FontSize(11.5).TextColor(t.Muted).SingleLine().Shrink(0)
							})
							track := ui.Box(c).FillWidth().Height(5).Radius(999).Background(t.SurfaceAlt).Clip()
							track.Draw(func(p *ui.Painter, box ui.Rect) {
								fillW := box.W * ratio * scale
								if fillW > 0 {
									p.Fill(ui.Rect{X: box.X, Y: box.Y, W: fillW, H: box.H}, t.Accent.Mix(t.SurfaceAlt, 0.12), 2.5)
								}
							})
						})
					})
				}
			}
		})

		catCard := w.wereadCard(c, t).Width(half).Padding(12, 16).Gap(7).Radius(11)
		catCard.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				sfsymbols.Symbol(c, "slider.horizontal.3").Size(14).Color(t.Muted).Element.Role(ui.RoleNone)
				ui.Text(c, zhText(zh, "分类与偏好", "Categories & Authors")).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine()
			})
			if len(categories) == 0 {
				ui.Text(c, zhText(zh, "暂无分类统计。", "No category data yet.")).FontSize(12).TextColor(t.Muted).Wrap()
			} else {
				for i, cat := range categories {
					if i >= 6 {
						break
					}
					ratio := float32(cat.Percent / 100.0)
					if ratio > 1 {
						ratio = 1
					}
					scale := wereadBarGrowScale(chartElapsed, i, reduceMotion)
					catLabel := fmt.Sprintf("%.1f%%", cat.Percent)
					if cat.Seconds > 0 && rng != "week" {
						if rng == "year" || rng == "all" {
							h := cat.Seconds / 3600
							m := (cat.Seconds % 3600) / 60
							if h > 0 && m > 0 {
								catLabel = fmt.Sprintf("%dh%dm · %.1f%%", h, m, cat.Percent)
							} else if h > 0 {
								catLabel = fmt.Sprintf("%dh · %.1f%%", h, cat.Percent)
							} else {
								catLabel = fmt.Sprintf("%dm · %.1f%%", m, cat.Percent)
							}
						} else {
							catLabel = fmt.Sprintf("%s · %.1f%%", wereadFormatDurationShort(cat.Seconds), cat.Percent)
						}
					}
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, cat.Title).FontSize(12).TextColor(t.Text).SingleLine().Grow(1)
							ui.Text(c, catLabel).FontSize(11.5).TextColor(t.Muted).SingleLine().Shrink(0)
						})
						track := ui.Box(c).FillWidth().Height(5).Radius(999).Background(t.SurfaceAlt).Clip()
						track.Draw(func(p *ui.Painter, box ui.Rect) {
							fillW := box.W * ratio * scale
							if fillW > 0 {
								p.Fill(ui.Rect{X: box.X, Y: box.Y, W: fillW, H: box.H}, t.Accent.Mix(t.SurfaceAlt, 0.12), 2.5)
							}
						})
					})
				}
			}
			// Publishers word cloud matching the prototype's .pub-cloud. The
			// parity fixture supplies the prototype's own size/weight/opacity
			// tuple per publisher; the normal path derives weights from the
			// books actually read in this range.
			tags := pubs
			if len(tags) == 0 && (rng == "year" || rng == "all") {
				pubCounts := map[string]int{}
				for _, tb := range topBooks {
					if b := w.wereadBook(tb.BookID); b != nil {
						if p := strings.TrimSpace(b.Publisher); p != "" {
							pubCounts[p]++
						}
					}
				}
				if len(pubCounts) > 0 {
					type pubTag struct {
						name  string
						count int
					}
					ranked := make([]pubTag, 0, len(pubCounts))
					for name, cnt := range pubCounts {
						ranked = append(ranked, pubTag{name: name, count: cnt})
					}
					sort.SliceStable(ranked, func(i, j int) bool {
						if ranked[i].count != ranked[j].count {
							return ranked[i].count > ranked[j].count
						}
						return ranked[i].name < ranked[j].name
					})
					if len(ranked) > 6 {
						ranked = ranked[:6]
					}
					maxCnt := ranked[0].count
					for _, tg := range ranked {
						ratio := float32(1)
						if maxCnt > 1 {
							ratio = float32(tg.count-1) / float32(maxCnt-1)
						}
						wt := 400
						if ratio > 0.5 {
							wt = 600
						}
						tags = append(tags, wereadPublisherTag{
							Name: tg.name, Size: 11 + ratio*5, Weight: wt, Opacity: 0.65 + ratio*0.35,
						})
					}
				}
			}
			if len(tags) > 0 && (rng == "year" || rng == "all") {
				cloudWrap := ui.Column(c.Key("weread-stats-pub-cloud")).FillWidth().Padding(8, 0, 0, 0).Gap(4)
				cloudWrap.Draw(func(p *ui.Painter, box ui.Rect) {
					p.Fill(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mui.Hairline}, t.BorderSoft, 0)
				})
				cloudWrap.Children(func() {
					ui.Text(c, zhText(zh, "常见出版方", "Publishers")).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
					ui.Row(c).FillWidth().Gap(12).Wrap().AlignItems(ui.Baseline).Children(func() {
						for _, tg := range tags {
							ui.Text(c, tg.Name).FontSize(tg.Size).FontWeight(tg.Weight).TextColor(t.Text).
								Opacity(tg.Opacity).SingleLine()
						}
					})
				})
			}
		})
	})
}

type wereadStatsSummary struct {
	TotalSeconds      int64
	AverageSeconds    int64
	ReadDays          int
	BooksRead         int
	Finished          int
	Notes             int
	YearOverYear      int
	HasYearOverYear   bool
	MonthOverMonth    int
	HasMonthOverMonth bool
	Subline           string
}

type wereadTopBook struct {
	BookID  string
	Title   string
	Seconds int64
}

type wereadCategoryShare struct {
	Title   string
	Seconds int64
	Percent float64
}

type wereadPublisherTag struct {
	Name    string
	Size    float32
	Weight  int
	Opacity float32
}

func (w *Window) wereadStatsData(rng string, zh bool) (wereadStatsSummary, []wereadBar, []wereadTopBook, []wereadCategoryShare, []wereadPublisherTag, string) {
	now := w.app.clockNow()
	today := wereadDayFromTime(now)
	secondsByDay := make(map[int]int64)
	secondsByBook := make(map[string]int64)
	secondsByCategory := make(map[string]int64)
	for _, d := range w.app.WereadReadDays {
		if d.Seconds <= 0 {
			continue
		}
		secondsByDay[d.Day] += d.Seconds
		secondsByBook[d.BookID] += d.Seconds
		if b := w.wereadBook(d.BookID); b != nil && b.Category != "" {
			secondsByCategory[b.Category] += d.Seconds
		}
	}
	startDay, endDay := 0, today
	rangeLabel := ""
	bars := make([]wereadBar, 0)
	switch rng {
	case "week":
		wd := (int(now.Weekday()) + 6) % 7 // Monday = 0
		monday := now.AddDate(0, 0, -wd)
		startDay = wereadDayFromTime(monday)
		sunday := monday.AddDate(0, 0, 6)
		rangeLabel = fmt.Sprintf("%d · %02d/%02d – %02d/%02d", monday.Year(), int(monday.Month()), monday.Day(), int(sunday.Month()), sunday.Day())
		if !zh {
			rangeLabel = monday.Format("Jan 2") + " – " + monday.AddDate(0, 0, 6).Format("Jan 2")
		}
		for i := 0; i <= wd; i++ {
			tDay := monday.AddDate(0, 0, i)
			day := wereadDayFromTime(tDay)
			label := fmt.Sprintf("%d/%d", int(tDay.Month()), tDay.Day())
			bars = append(bars, wereadBar{Label: label, Seconds: secondsByDay[day]})
		}
	case "year":
		startDay = now.Year()*10000 + 101
		rangeLabel = fmt.Sprintf("%d年", now.Year())
		if !zh {
			rangeLabel = fmt.Sprintf("%d", now.Year())
		}
		for m := 1; m <= 12; m++ {
			var sum int64
			for day, secs := range secondsByDay {
				if day/100 == now.Year()*100+m {
					sum += secs
				}
			}
			label := fmt.Sprintf("%d月", m)
			if !zh {
				label = time.Month(m).String()[:3]
			}
			bars = append(bars, wereadBar{Label: label, Seconds: sum})
		}
	case "all":
		startDay = 0
		rangeLabel = zhText(zh, "全部记录", "All records")
		years := make(map[int]int64)
		earliest := 0
		for day, secs := range secondsByDay {
			y := day / 10000
			years[y] += secs
			if earliest == 0 || y < earliest {
				earliest = y
			}
		}
		if earliest == 0 {
			earliest = now.Year()
		}
		for y := earliest; y <= now.Year(); y++ {
			bars = append(bars, wereadBar{Label: fmt.Sprintf("%d", y), Seconds: years[y]})
		}
	default: // month
		rng = "month"
		startDay = now.Year()*10000 + int(now.Month())*100 + 1
		daysInMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
		rangeLabel = fmt.Sprintf("%d年%d月", now.Year(), int(now.Month()))
		if !zh {
			rangeLabel = now.Format("January 2006")
		}
		lastDay := now.Day()
		if lastDay > daysInMonth {
			lastDay = daysInMonth
		}
		for d := 1; d <= lastDay; d++ {
			day := now.Year()*10000 + int(now.Month())*100 + d
			bars = append(bars, wereadBar{Label: fmt.Sprintf("%d", d), Seconds: secondsByDay[day]})
		}
	}
	inRange := func(day int) bool {
		if day <= 0 {
			return false
		}
		if startDay != 0 && day < startDay {
			return false
		}
		if day > endDay {
			return false
		}
		return true
	}
	var total int64
	readDaySet := map[int]bool{}
	bookSet := map[string]bool{}
	byBook := map[string]int64{}
	byCategory := map[string]int64{}
	for day, secs := range secondsByDay {
		if inRange(day) {
			total += secs
			readDaySet[day] = true
		}
	}
	for bookID, secs := range secondsByBook {
		// Recompute book totals only from days in range by walking days table.
		_ = secs
		_ = bookID
	}
	for _, d := range w.app.WereadReadDays {
		if d.Seconds <= 0 || !inRange(d.Day) {
			continue
		}
		byBook[d.BookID] += d.Seconds
		bookSet[d.BookID] = true
		if b := w.wereadBook(d.BookID); b != nil && b.Category != "" {
			byCategory[b.Category] += d.Seconds
		}
	}
	// Books synced before daily rows existed still contribute their total in
	// the all-time view.
	if rng == "all" && total == 0 {
		for _, b := range w.app.WereadBooks {
			if b.ReadingTime > 0 {
				total += b.ReadingTime
				byBook[b.BookID] += b.ReadingTime
				bookSet[b.BookID] = true
				if b.Category != "" {
					byCategory[b.Category] += b.ReadingTime
				}
			}
		}
	}
	finished := 0
	for _, b := range w.app.WereadBooks {
		if !b.Finished {
			continue
		}
		if rng == "all" || b.LastReadDate <= 0 || inRange(int(b.LastReadDate)) {
			finished++
		}
	}
	notes := 0
	for _, n := range w.app.WereadAllNotes {
		if inRange(wereadNoteDay(n)) || rng == "all" {
			notes++
		}
	}
	daysElapsed := 1
	if startDay > 0 {
		start := time.Date(startDay/10000, time.Month((startDay/100)%100), startDay%100, 0, 0, 0, 0, now.Location())
		end := time.Date(today/10000, time.Month((today/100)%100), today%100, 0, 0, 0, 0, now.Location())
		daysElapsed = int(end.Sub(start).Hours()/24) + 1
		if daysElapsed < 1 {
			daysElapsed = 1
		}
	} else {
		daysElapsed = max(len(readDaySet), 1)
	}
	summary := wereadStatsSummary{
		TotalSeconds:   total,
		AverageSeconds: total / int64(daysElapsed),
		ReadDays:       len(readDaySet),
		BooksRead:      len(bookSet),
		Finished:       finished,
		Notes:          notes,
	}
	if rng == "year" {
		var previousTotal int64
		for day, secs := range secondsByDay {
			if day/10000 == now.Year()-1 {
				previousTotal += secs
			}
		}
		if previousAvg := previousTotal / 365; previousAvg > 0 {
			summary.YearOverYear = int(math.Round(float64(summary.AverageSeconds-previousAvg) * 100 / float64(previousAvg)))
			summary.HasYearOverYear = true
		}
	}
	if rng == "month" {
		prevMonth := now.AddDate(0, -1, 0)
		prevPrefix := prevMonth.Year()*100 + int(prevMonth.Month())
		var previousTotal int64
		for day, secs := range secondsByDay {
			if day/100 == prevPrefix {
				previousTotal += secs
			}
		}
		prevDays := time.Date(prevMonth.Year(), prevMonth.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
		if previousAvg := previousTotal / int64(prevDays); previousAvg > 0 {
			summary.MonthOverMonth = int(math.Round(float64(summary.AverageSeconds-previousAvg) * 100 / float64(previousAvg)))
			summary.HasMonthOverMonth = true
		}
	}
	topBooks := make([]wereadTopBook, 0, len(byBook))
	for bookID, secs := range byBook {
		// The unknown bucket belongs to the short week/month breakdown; the
		// year and all-time ranking keeps only identifiable books.
		if (rng == "year" || rng == "all") && (bookID == "" || bookID == "未知" || bookID == "unknown") {
			continue
		}
		title := bookID
		if b := w.wereadBook(bookID); b != nil {
			title = wereadBookTitle(*b)
		}
		topBooks = append(topBooks, wereadTopBook{BookID: bookID, Title: title, Seconds: secs})
	}
	sort.SliceStable(topBooks, func(i, j int) bool { return topBooks[i].Seconds > topBooks[j].Seconds })
	categories := make([]wereadCategoryShare, 0, len(byCategory))
	var catTotal int64
	for _, secs := range byCategory {
		catTotal += secs
	}
	denom := summary.TotalSeconds
	if denom <= 0 {
		denom = catTotal
	}
	if denom > 0 {
		for title, secs := range byCategory {
			categories = append(categories, wereadCategoryShare{Title: title, Seconds: secs, Percent: float64(secs) * 100 / float64(denom)})
		}
		sort.SliceStable(categories, func(i, j int) bool { return categories[i].Percent > categories[j].Percent })
	}
	var publishers []wereadPublisherTag
	if applyWereadFixtureStats(rng, &summary, &bars, &topBooks, &categories, &publishers, &rangeLabel, w.app.WereadBooks) {
		return summary, bars, topBooks, categories, publishers, rangeLabel
	}
	return summary, bars, topBooks, categories, publishers, rangeLabel
}

// applyWereadFixtureStats overrides WeRead stats ONLY when FOLIO_FIXTURE_STATS_DATA
// points to a prototype stats_data.json file. Unset leaves normal launch paths untouched.
func applyWereadFixtureStats(rng string, summary *wereadStatsSummary, bars *[]wereadBar, topBooks *[]wereadTopBook, categories *[]wereadCategoryShare, publishers *[]wereadPublisherTag, rangeLabel *string, books []core.WereadBook) bool {
	path := strings.TrimSpace(os.Getenv("FOLIO_FIXTURE_STATS_DATA"))
	if path == "" {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	type fxKPI struct {
		V string `json:"v"`
		U string `json:"u"`
		L string `json:"l"`
	}
	type fxBar struct {
		Lbl string `json:"lbl"`
		Min int64  `json:"min"`
	}
	type fxTop struct {
		Title string `json:"title"`
		Dur   string `json:"dur"`
		Pct   int    `json:"pct"`
	}
	type fxCat struct {
		Name string  `json:"name"`
		Dur  string  `json:"dur"`
		Pct  float64 `json:"pct"`
	}
	type fxPeriod struct {
		Period  string              `json:"period"`
		Subline string              `json:"subline"`
		H       int64               `json:"h"`
		M       int64               `json:"m"`
		KPIs    []fxKPI             `json:"kpis"`
		Bars    []fxBar             `json:"bars"`
		Top     []fxTop             `json:"top"`
		Cats    []fxCat             `json:"cats"`
		Pubs    [][]json.RawMessage `json:"pubs"`
	}
	var all map[string]fxPeriod
	if err := json.Unmarshal(raw, &all); err != nil {
		return false
	}
	p, ok := all[rng]
	if !ok {
		return false
	}
	if p.Period != "" {
		*rangeLabel = p.Period
	}
	if p.Subline != "" {
		summary.Subline = p.Subline
	}
	summary.TotalSeconds = p.H*3600 + p.M*60
	for _, k := range p.KPIs {
		v, err := strconv.Atoi(strings.TrimSpace(k.V))
		if err != nil {
			continue
		}
		switch k.L {
		case "阅读天数":
			summary.ReadDays = v
		case "日均时长":
			if strings.Contains(k.U, "小时") {
				mins := 0
				if idx := strings.Index(k.U, "小时"); idx >= 0 {
					rest := strings.TrimSuffix(k.U[idx+len("小时"):], "分")
					mins, _ = strconv.Atoi(rest)
				}
				summary.AverageSeconds = int64(v*3600 + mins*60)
			} else {
				summary.AverageSeconds = int64(v * 60)
			}
		case "读过":
			summary.BooksRead = v
		case "读完":
			summary.Finished = v
		case "笔记":
			summary.Notes = v
		}
	}
	if len(p.Bars) > 0 && bars != nil {
		newBars := make([]wereadBar, 0, len(p.Bars))
		for _, b := range p.Bars {
			newBars = append(newBars, wereadBar{Label: b.Lbl, Seconds: b.Min * 60})
		}
		*bars = newBars
	}
	if len(p.Top) > 0 && topBooks != nil {
		findBookID := func(title string) string {
			for _, b := range books {
				if wereadBookTitle(b) == title {
					return b.BookID
				}
			}
			for _, b := range books {
				bt := wereadBookTitle(b)
				if bt != "" && (strings.HasPrefix(bt, title) || strings.HasPrefix(title, bt)) {
					return b.BookID
				}
			}
			return title
		}
		newTop := make([]wereadTopBook, 0, len(p.Top))
		for _, t := range p.Top {
			secs := parseWereadFixtureDuration(t.Dur)
			newTop = append(newTop, wereadTopBook{BookID: findBookID(t.Title), Title: t.Title, Seconds: secs})
		}
		*topBooks = newTop
	}
	if len(p.Pubs) > 0 && publishers != nil {
		tags := make([]wereadPublisherTag, 0, len(p.Pubs))
		for _, entry := range p.Pubs {
			if len(entry) < 4 {
				continue
			}
			var name string
			var size, weight, opacity float64
			_ = json.Unmarshal(entry[0], &name)
			_ = json.Unmarshal(entry[1], &size)
			_ = json.Unmarshal(entry[2], &weight)
			_ = json.Unmarshal(entry[3], &opacity)
			if strings.TrimSpace(name) == "" {
				continue
			}
			tags = append(tags, wereadPublisherTag{
				Name: name, Size: float32(size), Weight: int(weight), Opacity: float32(opacity),
			})
		}
		*publishers = tags
	}
	if len(p.Cats) > 0 && categories != nil {
		cats := make([]wereadCategoryShare, 0, len(p.Cats))
		for _, c := range p.Cats {
			secs := parseWereadFixtureDuration(c.Dur)
			if secs == 0 {
				for _, existing := range *categories {
					if existing.Title == c.Name {
						secs = existing.Seconds
						break
					}
				}
			}
			cats = append(cats, wereadCategoryShare{Title: c.Name, Seconds: secs, Percent: c.Pct})
		}
		*categories = cats
	}
	_ = bars
	return true
}

func wereadFixtureYearSummary() (wereadStatsSummary, bool) {
	var s wereadStatsSummary
	var lbl string
	if !applyWereadFixtureStats("year", &s, nil, nil, nil, nil, &lbl, nil) {
		return wereadStatsSummary{}, false
	}
	return s, s.TotalSeconds > 0
}

func parseWereadFixtureDuration(s string) int64 {
	// Handles "8小时57分钟", "3小时30分 · 88.5%", "73h28m · 35.9%", "17分钟", "59h · 16.4%"
	part := strings.TrimSpace(strings.Split(s, "·")[0])
	if part == "" || strings.HasSuffix(part, "%") {
		return 0
	}
	var h, m int64
	if idx := strings.Index(part, "小时"); idx >= 0 {
		h, _ = strconv.ParseInt(strings.TrimSpace(part[:idx]), 10, 64)
		rest := part[idx+len("小时"):]
		rest = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(rest), "分钟"), "分")
		m, _ = strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
		return h*3600 + m*60
	}
	if idx := strings.Index(part, "分钟"); idx >= 0 {
		m, _ = strconv.ParseInt(strings.TrimSpace(part[:idx]), 10, 64)
		return m * 60
	}
	if idx := strings.Index(part, "分"); idx >= 0 {
		m, _ = strconv.ParseInt(strings.TrimSpace(part[:idx]), 10, 64)
		return m * 60
	}
	if idx := strings.Index(part, "h"); idx >= 0 {
		h, _ = strconv.ParseInt(strings.TrimSpace(part[:idx]), 10, 64)
		rest := strings.TrimSuffix(strings.TrimSpace(part[idx+1:]), "m")
		m, _ = strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
		return h*3600 + m*60
	}
	if idx := strings.Index(part, "m"); idx >= 0 {
		m, _ = strconv.ParseInt(strings.TrimSpace(part[:idx]), 10, 64)
		return m * 60
	}
	return 0
}

func (w *Window) wereadStatsBars(c *ui.Context, t mui.Tokens, bars []wereadBar, elapsed time.Duration, reduceMotion bool) {
	if len(bars) == 0 {
		ui.Box(c).Height(130)
		return
	}
	maxSecs := int64(0)
	for _, b := range bars {
		if b.Seconds > maxSecs {
			maxSecs = b.Seconds
		}
	}
	row := ui.Row(c).FillWidth().Height(130).Gap(6).AlignItems(ui.End).Padding(8, 2, 0, 2)
	row.Children(func() {
		for i, b := range bars {
			i, b := i, b
			targetH := float32(6)
			if maxSecs > 0 && b.Seconds > 0 {
				targetH = 6 + float32(b.Seconds)/float32(maxSecs)*104
			}
			scale := wereadBarGrowScale(elapsed, i, reduceMotion)
			barH := max(targetH*scale, 3)
			col := ui.Column(c).Grow(1).MinWidth(2).Height(130).Justify(ui.End).AlignItems(ui.Center).Gap(4)
			col.Children(func() {
				bg := t.Accent.MixOklab(t.SurfaceAlt, 0.12)
				if b.Seconds == 0 {
					bg = t.SurfaceAlt
				}
				ui.Box(c).FillWidth().MaxWidth(36).Height(barH).Radius(4).Background(bg)
				showLabel := len(bars) <= 12 || (len(bars) >= 20 && i%4 == 0)
				if showLabel {
					ui.Text(c, b.Label).FontSize(10).TextColor(t.Muted).SingleLine()
				}
			})
		}
	})
}

func (w *Window) wereadTopbar(c *ui.Context, t mui.Tokens, title, muted string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(0, 0, mui.Space(2), 0).Children(func() {
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(t.Text).SingleLine().Grow(1)
		ui.Text(c, muted).FontSize(11).TextColor(t.Muted).SingleLine().MaxLines(1)
	})
}

func (w *Window) wereadCard(c *ui.Context, t mui.Tokens) ui.Element {
	return ui.Column(c).FillWidth().Padding(mui.Space(3), mui.Space(3)).Gap(mui.Space(1.5)).
		Radius(wereadCardRad).Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
}

func (w *Window) wereadCardTitle(c *ui.Context, t mui.Tokens, text string) {
	ui.Text(c, text).FontSize(12).FontWeight(600).TextColor(t.Muted).SingleLine()
}

func wereadClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
