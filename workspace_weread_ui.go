package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/ui/imgcache"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

const (
	wereadMainPadX  float32 = 16
	wereadMainPadY  float32 = 14
	wereadCardGap   float32 = 10
	wereadCardRad   float32 = 8
	wereadCoverHigh float32 = 92
)

// wereadSyncStart and wereadSyncDeliver keep WeRead network sync off the
// frame; tests replace both with inline functions so a click settles before
// the test's next frame.
var (
	wereadSyncStart      = func(job func()) { go job() }
	wereadSyncDeliver    = mygo.RunOnMain
	wereadRecallCopiedAt time.Time
	wereadRecallFlipAt   time.Time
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
		scroll := ui.Scroll(c.Key("weread-main-scroll")).Grow(1).MinHeight(0).Clip().
			TrackScroll(w.wereadContentScroll()).
			Padding(wereadMainPadY, wereadMainPadX)
		scroll.Children(func() {
			inner := max(mainWidth-wereadMainPadX*2, 240)
			if w.app.WereadSyncError != "" {
				w.wereadNotice(c, t, zh, w.app.WereadSyncError, true)
			} else if w.app.WereadSyncNotice != "" {
				w.wereadNotice(c, t, zh, w.app.WereadSyncNotice, false)
			}
			if len(w.app.WereadBooks) == 0 && w.app.WereadTab != "stats" && w.app.WereadTab != "review" {
				w.wereadEmptyState(c, t, zh)
				return
			}
			tab := wereadTabKey(w.app.WereadTab)
			if tab == "today" {
				w.wereadAnnualHeatmap(c, t, zh, inner)
			}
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

func (w *Window) wereadSidebarFooter(c *ui.Context, t mui.Tokens, zh bool) {
	if w.app == nil {
		return
	}
	dotColor := t.Success
	statusLabel := zhText(zh, "本地库就绪", "Local library ready")
	if w.app.WereadSyncing {
		dotColor = t.Accent
		statusLabel = zhText(zh, "正在同步…", "Syncing…")
	} else if w.app.WereadSyncError != "" {
		dotColor = t.Danger
		statusLabel = zhText(zh, "上次同步异常", "Sync error")
	}

	booksCount := len(w.app.WereadBooks)
	notesCount := len(w.app.WereadAllNotes)
	booksBadge := zhText(zh, fmt.Sprintf("%d 本", booksCount), fmt.Sprintf("%d book%s", booksCount, plural(booksCount)))
	notesSub := zhText(zh, fmt.Sprintf("%d 条笔记", notesCount), fmt.Sprintf("%d note%s", notesCount, plural(notesCount)))
	connLabel := zhText(zh, "未连接", "Not connected")
	if w.app.WereadLoggedIn {
		connLabel = zhText(zh, "已连接", "Connected")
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
				ui.Text(c, notesSub).FontSize(10.5).TextColor(t.Muted).SingleLine().Grow(1)
				ui.Text(c, connLabel).FontSize(10).TextColor(t.Muted).SingleLine().Shrink(0)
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

				ui.Row(c.Key("weread-status-actions")).FillWidth().Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
					syncLabel := zhText(zh, "同步", "Sync")
					if w.app.WereadSyncing {
						syncLabel = zhText(zh, "同步中…", "Syncing…")
					}
					sync := ui.ButtonBase(c.Key("weread-sync")).Grow(1).MinWidth(0).Height(26).
						Padding(0, mui.Space(2)).Radius(6).
						Cursor(ui.CursorPointer).Label(syncLabel).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					sync.Draw(func(p *ui.Painter, box ui.Rect) {
						if sync.Hovered() {
							p.Fill(box, t.SurfaceAlt, 6)
						}
					})
					sync.Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Center().Children(func() {
							sfsymbols.Symbol(c, "arrow.clockwise").Size(11).Color(t.Muted).Element.Role(ui.RoleNone)
							ui.Text(c, syncLabel).FontSize(11).FontWeight(500).TextColor(t.Muted).SingleLine()
						})
					})
					if sync.Clicked() {
						w.startWereadSavedSync()
					}
					if w.app.WereadLoggedIn {
						signOutLabel := zhText(zh, "退出登录", "Sign out")
						signOut := ui.ButtonBase(c.Key("weread-sign-out")).Height(26).
							Padding(0, mui.Space(2)).Radius(6).
							Cursor(ui.CursorPointer).Label(signOutLabel).
							FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
						signOut.Draw(func(p *ui.Painter, box ui.Rect) {
							if signOut.Hovered() {
								p.Fill(box, t.SurfaceAlt, 6)
							}
						})
						signOut.Children(func() {
							ui.Text(c, signOutLabel).FontSize(11).TextColor(t.Muted).SingleLine()
						})
						if signOut.Clicked() {
							_ = w.app.signOutWeread()
							w.invalidateMainWindow()
						}
					}
				})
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

func (w *Window) wereadEmptyState(c *ui.Context, t mui.Tokens, zh bool) {
	title := "No books yet"
	sentence := "Sync reading notes from WeChat Read to see them here."
	button := "Log in with web cookie"
	if zh {
		title = "暂无书籍"
		sentence = "粘贴微信读书网页版 Cookie 登录并同步后，书架和笔记会显示在这里。"
		button = "网页版 Cookie 登录"
	}
	ui.Column(c.Key("weread-empty")).FillWidth().Padding(mui.Space(10), 0).Center().AlignItems(ui.Center).
		Gap(mui.Space(2)).Role(ui.RoleGroup).Label(title).Children(func() {
		sfsymbols.Symbol(c, "books.vertical").Size(28).Color(t.Faint).Element.Role(ui.RoleNone)
		ui.Text(c, title).FontSize(17).FontWeight(int(mui.Semibold)).TextColor(t.Text)
		ui.Text(c, sentence).FontSize(12.5).TextColor(t.Muted).MaxLines(3).Wrap()
		btn := ui.ButtonBase(c.Key("weread-login-open")).Height(32).Padding(0, mui.Space(3)).
			Radius(mui.RadiusControl).Background(t.Accent).Label(button).Cursor(ui.CursorPointer).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		btn.Children(func() {
			mui.Control.Apply(ui.Text(c, button)).TextColor(t.AccentText).SingleLine()
		})
		if btn.Clicked() {
			w.openWereadLogin()
		}
	})
}

func (w *Window) startWereadCookieLogin() {
	if w.app == nil || w.app.WereadSyncing {
		return
	}
	raw := w.wereadCookieInput
	if _, err := sanitizeWereadCookie(raw); err != nil {
		w.wereadLoginErr = err.Error()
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
	return [5]ui.Color{
		t.SurfaceAlt.Mix(t.Text, 0.06),
		t.SurfaceAlt.Mix(t.Accent, 0.24),
		t.SurfaceAlt.Mix(t.Accent, 0.46),
		t.SurfaceAlt.Mix(t.Accent, 0.70),
		t.Accent.Mix(t.Text, 0.06),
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
// 53x7 annual heatmap fills standard desktop widths (matching the prototype's
// 53-column grid with 3px gap) and caps cell size cleanly on wide monitors.
func wereadAnnualHeatmapLayout(availW float32) (cell, gap, gridW, gridH float32) {
	const (
		weeks       = 53
		daysPerWeek = 7
		maxCell     = 18
		minCell     = 5
	)
	gap = 3
	cell = (availW - float32(weeks-1)*gap) / float32(weeks)
	if cell > maxCell {
		cell = maxCell
	}
	if cell < minCell {
		cell = minCell
	}
	gridW = float32(weeks)*cell + float32(weeks-1)*gap
	gridH = float32(daysPerWeek)*cell + float32(daysPerWeek-1)*gap
	return cell, gap, gridW, gridH
}

// wereadAnnualHeatmap renders a Pulse-style 53-week x 7-day reading status
// heatmap near the top of the WeRead workspace using local WereadReadDays data.
func (w *Window) wereadAnnualHeatmap(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	now := time.Now()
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
			if sec > 0 {
				activeDays++
				totalSeconds += sec
			}
			levels[wk*daysPerWeek+dw] = wereadHeatmapLevel(sec)
		}
	}

	title := "Annual Reading Activity"
	lessLabel, moreLabel := "Less", "More"
	summary := fmt.Sprintf("%d active days · %.1f h", activeDays, float64(totalSeconds)/3600)
	emptyHint := "No reading activity in the past year yet. Days light up after syncing."
	loadingHint := "Syncing annual reading data…"
	if zh {
		title = "全年阅读热力图"
		lessLabel, moreLabel = "少", "多"
		summary = fmt.Sprintf("阅读 %d 天 · %.1f 小时", activeDays, float64(totalSeconds)/3600)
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
				mui.Control.Apply(ui.Text(c, title)).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine()
				mui.Metadata.Apply(ui.Text(c, summary)).FontSize(11).TextColor(t.Muted).SingleLine().Grow(1)
				ui.Row(c.Key("weread-heatmap-legend")).AlignItems(ui.Center).Gap(3).Shrink(0).Children(func() {
					mui.Metadata.Apply(ui.Text(c, lessLabel)).FontSize(10.5).TextColor(t.Muted).SingleLine()
					for i, col := range ramp {
						ui.Box(c.Key(fmt.Sprintf("weread-heatmap-leg-%d", i))).Width(9).Height(9).Radius(2).Background(col)
					}
					mui.Metadata.Apply(ui.Text(c, moreLabel)).FontSize(10.5).TextColor(t.Muted).SingleLine()
				})
			})

			animKey := "hm:annual:" + w.app.WereadTab + ":" + w.app.WereadStatsRange
			elapsed := w.workspaceAnimElapsed(WorkspaceWeChatNotes, animKey, time.Now())
			if elapsed < wereadHmPopTotal(weeks) {
				c.AnimationFrame()
			}
			// Center horizontally when wide monitors exceed the capped cell size.
			ui.Row(c.Key("weread-heatmap-grid-row")).FillWidth().Justify(ui.Center).Children(func() {
				grid := ui.Box(c.Key("weread-heatmap-grid")).Width(gridW).Height(gridH)
				grid.Draw(func(p *ui.Painter, box ui.Rect) {
					for wk := 0; wk < weeks; wk++ {
						scale := wereadHmPopScale(elapsed, wk)
						s := cell * scale
						pad := (cell - s) * 0.5
						for dw := 0; dw < daysPerWeek; dw++ {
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
				})
			})

			if w.app.WereadSyncing && activeDays == 0 {
				mui.Metadata.Apply(ui.Text(c, loadingHint)).FontSize(11).TextColor(t.Muted).SingleLine()
			} else if activeDays == 0 {
				mui.Metadata.Apply(ui.Text(c, emptyHint)).FontSize(11).TextColor(t.Muted).SingleLine()
			}
		})
	})
}

func (w *Window) wereadTodayView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	now := time.Now()
	today := wereadDayFromTime(now)
	todaySeconds := int64(0)
	todayByBook := map[string]int64{}
	for _, d := range w.app.WereadReadDays {
		if d.Day == today {
			todaySeconds += d.Seconds
			todayByBook[d.BookID] += d.Seconds
		}
	}
	todayNotes := w.wereadNotesOnDay(today)
	todayHighlights, todayThoughts := 0, 0
	for _, n := range todayNotes {
		switch n.Kind {
		case core.WereadHighlight:
			todayHighlights++
		case core.WereadThought:
			todayThoughts++
		}
	}
	dateLabel := fmt.Sprintf("%d年%d月%d日 %s", now.Year(), int(now.Month()), now.Day(), zhWeekday(now.Weekday()))
	if !zh {
		dateLabel = now.Format("Monday, January 2, 2006")
	}
	cacheLabel := fmt.Sprintf("已缓存 %d 条笔记 · 已同步", len(w.app.WereadAllNotes))
	if !zh {
		cacheLabel = fmt.Sprintf("%d notes cached · synced", len(w.app.WereadAllNotes))
	}
	if w.app.WereadLastSyncedAt > 0 {
		ts := time.UnixMilli(w.app.WereadLastSyncedAt).Format("01-02 15:04")
		if zh {
			cacheLabel = fmt.Sprintf("已缓存 %d 条笔记 · %s 同步", len(w.app.WereadAllNotes), ts)
		} else {
			cacheLabel = fmt.Sprintf("%d notes cached · synced %s", len(w.app.WereadAllNotes), ts)
		}
	}
	w.wereadTopbar(c, t, dateLabel, cacheLabel)

	half := (inner - wereadCardGap) / 2
	grid := ui.Row(c).FillWidth().Gap(wereadCardGap).AlignItems(ui.Stretch)
	grid.Children(func() {
		cardA := (w.wereadCard(c, t)).Width(half)
		cardA.Children(func() {
			w.wereadCardTitle(c, t, zhText(zh, "今日数据", "Today"))
			big := wereadFormatDuration(todaySeconds)
			if !zh {
				big = wereadFormatDurationEN(todaySeconds)
			}
			ui.Text(c, big).FontSize(20).FontWeight(700).TextColor(t.Text).SingleLine()
			sub := fmt.Sprintf("今日划线 %d 条 · 今日想法 %d 条", todayHighlights, todayThoughts)
			if !zh {
				sub = fmt.Sprintf("%d highlights · %d thoughts today", todayHighlights, todayThoughts)
			}
			ui.Text(c, sub).FontSize(11).TextColor(t.Muted).SingleLine()
		})
		cardB := (w.wereadCard(c, t)).Width(half)
		cardB.Children(func() {
			w.wereadCardTitle(c, t, zhText(zh, "今天翻开的书", "Opened today"))
			book, ok := w.wereadTodayBook(today, todayByBook)
			if !ok {
				ui.Text(c, zhText(zh, "今天还没有翻开新书。", "No book opened today yet.")).FontSize(11).TextColor(t.Muted).Wrap()
				return
			}
			title := "《" + wereadBookTitle(book) + "》"
			if !zh {
				title = wereadBookTitle(book)
			}
			ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(t.Text).SingleLine()
			prog := book.ReadingProgress
			sub := fmt.Sprintf("%s · 阅读进度 %d%%", book.Author, prog)
			if strings.TrimSpace(book.Author) == "" {
				sub = fmt.Sprintf("阅读进度 %d%%", prog)
			}
			if !zh {
				if strings.TrimSpace(book.Author) == "" {
					sub = fmt.Sprintf("Progress %d%%", prog)
				} else {
					sub = fmt.Sprintf("%s · %d%% read", book.Author, prog)
				}
			}
			ui.Text(c, sub).FontSize(11).TextColor(t.Muted).SingleLine()
		})
	})

	w.wereadRecallCard(c, t, zh, inner, false)
	w.wereadTodayTraces(c, t, zh, todayNotes)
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
	now := time.Now()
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
			elapsed := w.workspaceAnimElapsed(WorkspaceWeChatNotes, "hm:annual:"+w.app.WereadTab+":"+w.app.WereadStatsRange, time.Now())
			if elapsed < wereadHmPopTotal(weeks) {
				c.AnimationFrame()
			}
			grid := ui.Box(c.Key("weread-sidebar-pulse-grid")).Width(gridW).Height(gridH)
			grid.Draw(func(p *ui.Painter, box ui.Rect) {
				for wk := 0; wk < weeks; wk++ {
					scale := wereadHmPopScale(elapsed, wk)
					s := cell * scale
					pad := (cell - s) * 0.5
					for dw := 0; dw < daysPerWeek; dw++ {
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
	card := w.wereadCard(c, t)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(mui.Space(1)).Children(func() {
			title := zhText(zh, "旧句重逢", "Old quote again")
			mui.CardTitle.Apply(ui.Text(c, title)).TextColor(t.Muted).SingleLine().Grow(1)
			if hasNote && strings.TrimSpace(note.Content) != "" {
				copied := !wereadRecallCopiedAt.IsZero() && time.Since(wereadRecallCopiedAt) < 1600*time.Millisecond
				copyLabel := zhText(zh, "复制", "Copy")
				symbol := "doc.on.doc"
				iconColor := t.Muted
				if copied {
					copyLabel = zhText(zh, "已复制", "Copied")
					symbol = "checkmark"
					iconColor = t.Accent
				}
				copyBtn := ui.ButtonBase(c.Key("weread-recall-copy")).Height(24).Padding(0, mui.Space(1.5)).
					Radius(mui.RadiusControl).Label(copyLabel).Cursor(ui.CursorPointer).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				copyBtn.Children(func() {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						sfsymbols.Symbol(c, symbol).Size(10.5).Color(iconColor).Element.Role(ui.RoleNone)
						ui.Text(c, copyLabel).FontSize(11).TextColor(iconColor).SingleLine()
					})
				})
				if copyBtn.Clicked() {
					quote := strings.TrimSpace(note.Content)
					c.WriteClipboardThen(quote, func(err error) {
						if err == nil {
							wereadRecallCopiedAt = time.Now()
							w.invalidateMainWindow()
						}
					})
				}
			}
			nextLabel := zhText(zh, "换一句", "Another quote")
			nextBook := zhText(zh, "换一本", "Another book")
			for _, action := range []struct{ key, label string }{
				{"weread-recall-next", nextLabel},
				{"weread-recall-book", nextBook},
			} {
				action := action
				btn := ui.ButtonBase(c.Key(action.key)).Height(24).Padding(0, mui.Space(1.5)).
					Radius(mui.RadiusControl).Label(action.label).Cursor(ui.CursorPointer).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				btn.Children(func() {
					ui.Text(c, action.label).FontSize(11).TextColor(t.Muted).SingleLine()
				})
				if btn.Clicked() {
					w.wereadRecallOffset++
					if action.key == "weread-recall-book" {
						w.wereadRecallOffset += 3
					}
					wereadRecallFlipAt = time.Now()
					w.invalidateMainWindow()
				}
			}
		})
		note, ok := wereadTopHighlight(w, w.wereadRecallOffset)
		_ = hasNote
		if !ok {
			ui.Text(c, zhText(zh, "还没有划线，先读几页吧。", "No highlights yet; read a few pages first.")).
				FontSize(12).TextColor(t.Muted).Wrap()
			return
		}
		quote := strings.TrimSpace(note.Content)
		if quote == "" {
			quote = zhText(zh, "（无划线文字）", "(empty highlight)")
		}
		quoteCol := ui.Column(c.Key(fmt.Sprintf("weread-recall-quote-%d", w.wereadRecallOffset))).FillWidth().Gap(mui.Space(1)).Transition(mui.Fade)
		if !wereadRecallFlipAt.IsZero() && time.Since(wereadRecallFlipAt) < 200*time.Millisecond {
			quoteCol.Opacity(0.35)
		}
		quoteCol.Children(func() {
			ui.Text(c, "“"+quote+"”").FontSize(12.5).TextColor(t.Text).MaxLines(2).Wrap()
			sub := wereadNoteBookLabel(w, note)
			if sub != "" {
				ui.Text(c, sub).FontSize(11).TextColor(t.Muted).SingleLine()
			}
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
	if n.ChapterName != "" {
		label += " · " + n.ChapterName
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
	now := time.Now()
	today := wereadDayFromTime(now)
	selected := w.app.WereadReviewDay
	if selected == 0 {
		selected = today
	}
	noteCounts := make(map[int]int)
	for _, n := range w.app.WereadAllNotes {
		if day := wereadNoteDay(n); day > 0 {
			noteCounts[day]++
		}
	}
	search := strings.TrimSpace(w.wereadReviewSearch)
	if zh {
		w.wereadTopbar(c, t, "笔记回顾", "搜索书名、作者或笔记内容 · 全部笔记")
	} else {
		w.wereadTopbar(c, t, "Notes review", "Search title, author or note · all notes")
	}
	searchPlaceholder := zhText(zh, "搜索书名、作者或笔记内容", "Search title, author or note")
	searchField := ui.TextInput(c.Key("weread-review-search"), &w.wereadReviewSearch).Height(32).
		PaddingX(mui.Space(2)).Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		TextColor(t.Text).Label(searchPlaceholder).Placeholder(searchPlaceholder).MinWidth(0)
	mui.Control.Apply(searchField)
	ui.Row(c).FillWidth().Padding(0, 0, mui.Space(2), 0).Children(func() {
		searchField.Grow(1)
	})

	half := (inner - wereadCardGap) / 2
	grid := ui.Row(c).FillWidth().Gap(wereadCardGap).AlignItems(ui.Stretch)
	grid.Children(func() {
		calCard := (w.wereadCard(c, t)).Width(half)
		calCard.Children(func() {
			monthTitle := fmt.Sprintf("%d年%d月 日历热力图", now.Year(), int(now.Month()))
			if !zh {
				monthTitle = now.Format("January 2006") + " calendar"
			}
			w.wereadCardTitle(c, t, monthTitle)
			w.wereadCalendar(c, t, zh, now, selected, noteCounts)
			ui.Text(c, zhText(zh, "底色越深，当日笔记越多", "Darker means more notes that day")).
				FontSize(10.5).TextColor(t.Muted).SingleLine()
		})
		dayCard := (w.wereadCard(c, t)).Width(half)
		dayCard.Children(func() {
			if search != "" {
				w.wereadCardTitle(c, t, zhText(zh, "搜索结果", "Search results"))
				matches := w.wereadSearchNotes(search)
				if len(matches) == 0 {
					ui.Text(c, zhText(zh, "没有匹配的笔记。", "No matching notes.")).FontSize(11.5).TextColor(t.Muted).Wrap()
				} else {
					for i, n := range matches {
						if i >= 8 {
							break
						}
						w.wereadNoteLine(c, t, n, zh)
					}
				}
				return
			}
			title := fmt.Sprintf("%04d-%02d-%02d · 当日笔记", selected/10000, (selected/100)%100, selected%100)
			if !zh {
				title = fmt.Sprintf("%04d-%02d-%02d · Notes that day", selected/10000, (selected/100)%100, selected%100)
			}
			w.wereadCardTitle(c, t, title)
			notes := w.wereadNotesOnDay(selected)
			if len(notes) == 0 {
				ui.Text(c, zhText(zh, "点击日历日期筛选对应笔记。这一天还没有笔记。", "Click a calendar day to filter notes. None on this day yet.")).
					FontSize(11).TextColor(t.Muted).Wrap()
				return
			}
			for i, n := range notes {
				if i >= 6 {
					break
				}
				w.wereadNoteLine(c, t, n, zh)
			}
		})
	})

	// Notes from the same month-day in earlier years.
	oldNotes := make([]core.WereadNote, 0)
	year, monthDay := today/10000, today%10000
	for _, n := range w.app.WereadAllNotes {
		day := wereadNoteDay(n)
		if day > 0 && day%10000 == monthDay && day/10000 < year {
			oldNotes = append(oldNotes, n)
		}
	}
	yearCard := w.wereadCard(c, t)
	yearCard.Children(func() {
		if len(oldNotes) > 0 {
			oldYear := wereadNoteDay(oldNotes[0]) / 10000
			w.wereadCardTitle(c, t, fmt.Sprintf("%s · %d", zhText(zh, "那年今日", "On this day"), oldYear))
			w.wereadNoteLine(c, t, oldNotes[0], zh)
		} else {
			w.wereadCardTitle(c, t, zhText(zh, "那年今日", "On this day"))
			ui.Text(c, zhText(zh, "往年今天还没有留下笔记。", "No notes from earlier years on this day.")).
				FontSize(11).TextColor(t.Muted).Wrap()
		}
	})
	w.wereadRecallCard(c, t, zh, inner, true)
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

func (w *Window) wereadShelfView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	books := w.app.WereadBooks
	title := fmt.Sprintf("书架 · %d 本 / %d 个本地笔记", len(books), len(w.app.WereadAllNotes))
	hint := "点击任意封面查看详情"
	if !zh {
		title = fmt.Sprintf("Shelf · %d books / %d local notes", len(books), len(w.app.WereadAllNotes))
		hint = "Click a cover for details"
	}
	w.wereadTopbar(c, t, title, hint)

	cols := int((inner + wereadCardGap) / (132 + wereadCardGap))
	cols = wereadClampInt(cols, 2, 7)
	cardW := (inner - float32(cols-1)*wereadCardGap) / float32(cols)
	for start := 0; start < len(books); start += cols {
		end := min(start+cols, len(books))
		chunk := books[start:end]
		row := ui.Row(c).FillWidth().Gap(wereadCardGap).AlignItems(ui.Stretch)
		row.Children(func() {
			for _, b := range chunk {
				b := b
				card := ui.ButtonBase(c.Key("weread-book:"+b.BookID)).Width(cardW).Shrink(0).
					Padding(mui.Space(1.5)).Radius(6).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
					Cursor(ui.CursorPointer).Label(wereadBookTitle(b))
				card.Children(func() {
					col := ui.Column(c).FillWidth().Gap(mui.Space(1))
					col.Children(func() {
						w.wereadShelfCover(c, t, zh, b, cardW)
						ui.Text(c, wereadBookTitle(b)).FontSize(11).FontWeight(600).TextColor(t.Text).
							SingleLine().Padding(mui.Space(1), 0, 0, 0)
						hl := b.NoteCount
						if hl == 0 {
							hl = b.BookmarkCount
						}
						sub := fmt.Sprintf("%d 划线 · %d 笔记", hl, b.ReviewCount)
						if !zh {
							sub = fmt.Sprintf("%d highlights · %d notes", hl, b.ReviewCount)
						}
						ui.Text(c, sub).FontSize(10.5).TextColor(t.Muted).SingleLine()
					})
				})
				if card.Clicked() {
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
}

// wereadShelfCover draws the book's real cover once it loads and falls back
// to its title while the picture is absent or still loading.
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
	coverTitle := wereadBookTitle(b)
	if runes := []rune(coverTitle); len(runes) > 18 {
		coverTitle = string(runes[:18])
	}
	box = box.Center().Padding(mui.Space(2))
	box.Children(func() {
		ui.Text(c, coverTitle).FontSize(11).FontWeight(600).TextColor(t.Muted).
			MaxLines(3).Wrap().TextAlign(ui.Center)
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

func (w *Window) wereadStatsView(c *ui.Context, t mui.Tokens, zh bool, inner float32) {
	rng := w.app.WereadStatsRange
	if rng == "" {
		rng = "month"
	}
	rangeTabs := ui.Row(c.Key("weread-stats-ranges")).AlignItems(ui.Center).Gap(2).
		Padding(3, 3).Radius(8).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
	rangeTabs.Children(func() {
		for _, tab := range []struct{ key, zh, en string }{
			{"week", "周", "Week"},
			{"month", "月", "Month"},
			{"year", "年", "Year"},
			{"all", "全部", "All"},
		} {
			tab := tab
			label := zhText(zh, tab.zh, tab.en)
			selected := rng == tab.key
			btn := ui.ButtonBase(c.Key("weread-stats-range:"+tab.key)).Height(24).Padding(0, mui.Space(2.5)).
				Radius(6).Label(label).Cursor(ui.CursorPointer).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			if selected {
				btn.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
			}
			btn.Children(func() {
				color := t.Muted
				if selected {
					color = t.Text
				}
				ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(color).SingleLine()
			})
			if btn.Clicked() {
				w.app.WereadStatsRange = tab.key
				w.invalidateMainWindow()
			}
		}
	})
	ui.Box(c).Height(mui.Space(2))
	if rng == "year" || rng == "all" {
		w.wereadAnnualHeatmap(c, t, zh, inner)
	}

	summary, bars, topBooks, categories, rangeLabel := w.wereadStatsData(rng, zh)
	w.wereadTopbar(c, t, rangeLabel, zhText(zh, "阅读统计", "Reading stats"))

	card := w.wereadCard(c, t)
	card.Children(func() {
		title := "阅读时长 · " + wereadFormatDuration(summary.TotalSeconds)
		if !zh {
			title = "Reading time · " + wereadFormatDurationEN(summary.TotalSeconds)
		}
		w.wereadCardTitle(c, t, title)
		sub := fmt.Sprintf("%d天阅读 · 日均 %s · %d 本读过 · %d 本读完 · %d 条笔记",
			summary.ReadDays, wereadFormatDuration(summary.AverageSeconds), summary.BooksRead, summary.Finished, summary.Notes)
		if !zh {
			sub = fmt.Sprintf("%d days reading · avg %s/day · %d books read · %d finished · %d notes",
				summary.ReadDays, wereadFormatDurationEN(summary.AverageSeconds), summary.BooksRead, summary.Finished, summary.Notes)
		}
		ui.Text(c, sub).FontSize(11).TextColor(t.Muted).Wrap()
	})
	ui.Box(c).Height(mui.Space(2))

	half := (inner - wereadCardGap) / 2
	grid := ui.Row(c).FillWidth().Gap(wereadCardGap).AlignItems(ui.Stretch)
	grid.Children(func() {
		barCard := (w.wereadCard(c, t)).Width(half)
		barCard.Children(func() {
			w.wereadCardTitle(c, t, zhText(zh, "每日阅读时长", "Reading time per day"))
			w.wereadStatsBars(c, t, bars)
		})
		topCard := (w.wereadCard(c, t)).Width(half)
		topCard.Children(func() {
			w.wereadCardTitle(c, t, zhText(zh, "阅读时长 Top 3 与分类偏好", "Top 3 books & categories"))
			if len(topBooks) == 0 {
				ui.Text(c, zhText(zh, "这个周期还没有阅读时长记录。", "No reading time in this period yet.")).FontSize(11.5).TextColor(t.Muted).Wrap()
			} else {
				for i, b := range topBooks {
					if i >= 3 {
						break
					}
					secs := b.Seconds
					line := fmt.Sprintf("%d. 《%s》 · %s", i+1, b.Title, wereadFormatDurationShort(secs))
					if !zh {
						line = fmt.Sprintf("%d. %s · %s", i+1, b.Title, wereadFormatDurationEN(secs))
					}
					ui.Text(c, line).FontSize(11).TextColor(t.Muted).SingleLine()
				}
			}
			if len(categories) > 0 {
				parts := make([]string, 0, 2)
				for i, cat := range categories {
					if i >= 2 {
						break
					}
					parts = append(parts, fmt.Sprintf("%s %.1f%%", cat.Title, cat.Percent))
				}
				label := "偏好：" + strings.Join(parts, " · ")
				if !zh {
					label = "Preference: " + strings.Join(parts, " · ")
				}
				ui.Text(c, label).FontSize(11).TextColor(t.Muted).Wrap().Padding(mui.Space(1), 0, 0, 0)
			}
		})
	})
}

type wereadStatsSummary struct {
	TotalSeconds   int64
	AverageSeconds int64
	ReadDays       int
	BooksRead      int
	Finished       int
	Notes          int
}

type wereadTopBook struct {
	Title   string
	Seconds int64
}

type wereadCategoryShare struct {
	Title   string
	Percent float64
}

func (w *Window) wereadStatsData(rng string, zh bool) (wereadStatsSummary, []wereadBar, []wereadTopBook, []wereadCategoryShare, string) {
	now := time.Now()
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
		rangeLabel = fmt.Sprintf("%d年%d月%d日 – %d日", monday.Year(), int(monday.Month()), monday.Day(), monday.AddDate(0, 0, 6).Day())
		if !zh {
			rangeLabel = monday.Format("Jan 2") + " – " + monday.AddDate(0, 0, 6).Format("Jan 2")
		}
		for i := 0; i < 7; i++ {
			day := wereadDayFromTime(monday.AddDate(0, 0, i))
			label := zhText(zh, zhWeekday(monday.AddDate(0, 0, i).Weekday()), monday.AddDate(0, 0, i).Format("Mon"))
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
			bars = append(bars, wereadBar{Label: fmt.Sprintf("%d", m), Seconds: sum})
		}
	case "all":
		startDay = 0
		rangeLabel = zhText(zh, "全部", "All time")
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
		startDay = earliest*10000 + 101
	default: // month
		rng = "month"
		startDay = now.Year()*10000 + int(now.Month())*100 + 1
		daysInMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
		rangeLabel = fmt.Sprintf("%d年%d月", now.Year(), int(now.Month()))
		if !zh {
			rangeLabel = now.Format("January 2006")
		}
		for d := 1; d <= daysInMonth; d++ {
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
		if b.Finished {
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
	if !zh {
		// Keep summary math identical; labels differ per view.
	}
	topBooks := make([]wereadTopBook, 0, len(byBook))
	for bookID, secs := range byBook {
		title := bookID
		if b := w.wereadBook(bookID); b != nil {
			title = wereadBookTitle(*b)
		}
		topBooks = append(topBooks, wereadTopBook{Title: title, Seconds: secs})
	}
	sort.SliceStable(topBooks, func(i, j int) bool { return topBooks[i].Seconds > topBooks[j].Seconds })
	categories := make([]wereadCategoryShare, 0, len(byCategory))
	var catTotal int64
	for _, secs := range byCategory {
		catTotal += secs
	}
	if catTotal > 0 {
		for title, secs := range byCategory {
			categories = append(categories, wereadCategoryShare{Title: title, Percent: float64(secs) * 100 / float64(catTotal)})
		}
		sort.SliceStable(categories, func(i, j int) bool { return categories[i].Percent > categories[j].Percent })
	}
	return summary, bars, topBooks, categories, rangeLabel
}

func (w *Window) wereadStatsBars(c *ui.Context, t mui.Tokens, bars []wereadBar) {
	if len(bars) == 0 {
		ui.Box(c).Height(86)
		return
	}
	maxSecs := int64(0)
	maxIdx := 0
	for i, b := range bars {
		if b.Seconds > maxSecs {
			maxSecs = b.Seconds
			maxIdx = i
		}
	}
	row := ui.Row(c).FillWidth().Height(90).Gap(4).AlignItems(ui.End)
	row.Children(func() {
		for i, b := range bars {
			i, b := i, b
			height := float32(4)
			if maxSecs > 0 && b.Seconds > 0 {
				height = 4 + float32(b.Seconds)/float32(maxSecs)*72
			}
			accent := i == maxIdx && b.Seconds > 0
			bg := t.Accent.Alpha(0.22)
			if accent {
				bg = t.Accent
			}
			ui.Box(c).Grow(1).Height(height).MinWidth(2).Radius(3).Background(bg)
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
