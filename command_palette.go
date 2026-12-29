package main

import (
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	mui "github.com/simon/youtube-reader/ui"
)

const (
	cmdPaletteWidth    float32 = 520
	cmdPaletteTopSpace float32 = 86
	cmdPaletteMaxListH float32 = 320
)

type cmdPaletteState struct {
	open        bool
	query       string
	activeIndex int
	focusInput  bool
	// Stage 4 in/out clock. Opened/closing timestamps are captured on the
	// first render of each phase so the Tester's frozen clock stays exact.
	animating  bool
	closing    bool
	phaseStart time.Time
	phaseFrom  float32
}

var (
	cmdPaletteMu     sync.Mutex
	cmdPaletteStates = map[*Window]*cmdPaletteState{}
)

func (w *Window) cmdPalette() *cmdPaletteState {
	cmdPaletteMu.Lock()
	defer cmdPaletteMu.Unlock()
	st, ok := cmdPaletteStates[w]
	if !ok {
		st = &cmdPaletteState{}
		cmdPaletteStates[w] = st
	}
	return st
}

func (w *Window) openCommandPalette() {
	st := w.cmdPalette()
	st.open = true
	st.closing = false
	st.animating = false
	st.phaseStart = time.Time{}
	st.query = ""
	st.activeIndex = 0
	st.focusInput = true
}

func (w *Window) closeCommandPalette() {
	st := w.cmdPalette()
	if st.open {
		st.closing = true
		st.animating = true
		st.phaseStart = time.Time{}
		st.phaseFrom = 1
	}
	st.open = false
	st.query = ""
	st.activeIndex = 0
	st.focusInput = false
}

// scrimMaterial paints the blurred backdrop and dims it in one material pass,
// matching the mockup's backdrop-filter scrim. Under Reduce Motion or Reduce
// Transparency the blur is skipped and only the scrim paint remains.
type scrimMaterial struct {
	blur       float32
	scrim      ui.Color
	reduceMove bool
	reduceTran bool
}

func (m scrimMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if m.blur > 0 && !m.reduceMove && !m.reduceTran {
		glass.Blur{Radius: m.blur}.PaintMaterial(p, box, radii)
	}
	p.Fill(box, m.scrim, radii[0])
}

// advancePaletteOverlay updates the palette's opacity progress for its open
// (240ms) or close (160ms) phase, waking frames until it reaches its end.
func (w *Window) advancePaletteOverlay(c *ui.Context, st *cmdPaletteState) float32 {
	now := c.Now()
	if !st.animating {
		return 1
	}
	if st.phaseStart.IsZero() {
		st.phaseStart = now
	}
	reduce := w.effectiveReduceMotion(c)
	p := float32(1)
	if st.closing {
		if reduce {
			p = 0
			st.animating = false
			st.closing = false
		} else {
			elapsed := now.Sub(st.phaseStart)
			if elapsed >= mui.MotionModalOut {
				p = 0
				st.animating = false
				st.closing = false
			} else {
				p = st.phaseFrom * (1 - float32(elapsed)/float32(mui.MotionModalOut))
				c.AnimationFrame()
			}
		}
	} else {
		if reduce {
			p = 1
			st.animating = false
		} else {
			elapsed := now.Sub(st.phaseStart)
			if elapsed >= mui.MotionModalIn {
				p = 1
				st.animating = false
			} else {
				p = st.phaseFrom + (1-st.phaseFrom)*float32(elapsed)/float32(mui.MotionModalIn)
				if p < 0 {
					p = 0
				}
				c.AnimationFrame()
			}
		}
	}
	return p
}

func (w *Window) toggleCommandPalette() {
	if w.cmdPalette().open {
		w.closeCommandPalette()
	} else {
		w.openCommandPalette()
	}
}

type cmdItem struct {
	id       string
	title    string
	category string
	shortcut string
	run      func()
}

func (w *Window) commandPaletteItems(locale string) []cmdItem {
	zh := localeIsChinese(locale)
	tr := func(z, e string) string {
		if zh {
			return z
		}
		return e
	}
	items := []cmdItem{
		{id: "ws-videos", title: tr("切换到 视频", "Switch to Videos"), category: tr("工作区", "Workspace"), shortcut: "⌘1", run: func() { w.selectWorkspace(WorkspaceVideos) }},
		{id: "ws-rss", title: tr("切换到 RSS", "Switch to RSS"), category: tr("工作区", "Workspace"), shortcut: "⌘2", run: func() { w.selectWorkspace(WorkspaceRSS) }},
		{id: "ws-readlater", title: tr("切换到 稍后读", "Switch to Read Later"), category: tr("工作区", "Workspace"), shortcut: "⌘3", run: func() { w.selectWorkspace(WorkspaceReadLater) }},
		{id: "ws-weread", title: tr("切换到 微信读书", "Switch to WeRead"), category: tr("工作区", "Workspace"), shortcut: "⌘4", run: func() { w.selectWorkspace(WorkspaceWeChatNotes) }},
		{id: "act-refresh", title: tr("刷新当前工作区", "Refresh active workspace"), category: tr("操作", "Action"), shortcut: "⌘R", run: func() { w.refreshActiveWorkspace() }},
		{id: "act-sidebar", title: tr("切换主侧栏", "Toggle sidebar"), category: tr("视图", "View"), shortcut: "⌃⌘S", run: func() { w.setSidebarHidden(!w.sidebarHidden) }},
		{id: "act-settings", title: tr("打开设置", "Open Settings"), category: tr("应用", "App"), shortcut: "⌘,", run: func() { w.openSettingsWindow() }},
		{id: "act-add-video", title: tr("添加视频订阅", "Add video subscription"), category: tr("添加", "Add"), run: func() { w.openAddDialog() }},
		{id: "act-add-rss", title: tr("添加 RSS 订阅源", "Add RSS feed"), category: tr("添加", "Add"), run: func() { w.openAddRSSDialog() }},
		{id: "act-add-link", title: tr("保存链接到稍后读", "Save link to Read Later"), category: tr("添加", "Add"), run: func() { w.openAddLinkDialog() }},
	}
	if w.activeWorkspaceName() == WorkspaceVideos || w.activeWorkspaceName() == WorkspaceRSS {
		items = append(items,
			cmdItem{id: "act-mark-all", title: tr("全部标为已读", "Mark all as read"), category: tr("操作", "Action"), run: func() { w.toolbarMarkAllRead() }},
			cmdItem{id: "act-unread-toggle", title: tr("切换仅看未读 / 全部", "Toggle unread / all filter"), category: tr("筛选", "Filter"), run: func() { w.toolbarToggleUnreadFilter() }},
		)
	}
	return items
}

func filterCommandPaletteItems(items []cmdItem, query string) []cmdItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	var out []cmdItem
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.title), q) ||
			strings.Contains(strings.ToLower(it.category), q) ||
			strings.Contains(strings.ToLower(it.id), q) {
			out = append(out, it)
		}
	}
	return out
}

func (w *Window) commandPaletteModal(c *ui.Context, t mui.Tokens) {
	st := w.cmdPalette()
	if !st.open && !st.closing {
		return
	}
	reduce := w.effectiveReduceMotion(c)
	if st.open && !st.animating && st.phaseStart.IsZero() {
		// First frame of a fresh opening starts its 240ms entrance.
		st.animating = !reduce
		if !reduce {
			st.phaseStart = c.Now()
			st.phaseFrom = 0
		}
	}
	p := w.advancePaletteOverlay(c, st)
	if !st.open && st.closing && p <= 0 && !st.animating {
		st.closing = false
		return
	}
	locale := c.Locale()
	zh := localeIsChinese(locale)
	allItems := w.commandPaletteItems(locale)
	items := filterCommandPaletteItems(allItems, st.query)
	if st.activeIndex >= len(items) {
		st.activeIndex = max(0, len(items)-1)
	}

	// Modal scrim: blurred and dimmed backdrop with the palette sheet scaled
	// and faded in on the prototype's L2 modal curve.
	overlay := ui.Column(c.Key("cmd-palette-overlay")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		AlignItems(ui.Center).
		Padding(cmdPaletteTopSpace, mui.Space(4), mui.Space(4), mui.Space(4))
	if st.open && overlay.Clicked() {
		w.closeCommandPalette()
		c.Invalidate()
		return
	}
	overlay.Material(scrimMaterial{
		blur:       10 * p,
		scrim:      t.ModalScrim.Alpha(float32(t.ModalScrim.A) / 255 * p),
		reduceMove: reduce,
		reduceTran: c.Preferences().ReduceTransparency,
	})
	overlay.Children(func() {
		sheet := ui.Column(c.Key("cmd-palette-sheet")).Width(cmdPaletteWidth).MaxWidth(cmdPaletteWidth).
			Background(t.Surface).Radius(mui.RadiusWindow).
			Border(mui.Hairline, t.Border).Clip()
		sheet = mui.ApplyShadowSpec(sheet, mui.L2Shadow(t.Dark))
		if !reduce {
			scale := 0.95 + 0.05*p
			sheet.Scale(scale, scale).Translate(0, 8*(1-p)).Opacity(p)
		}
		if st.open {
			sheet.OnShortcut(0, ui.KeyEscape, func() {
				w.closeCommandPalette()
				c.Invalidate()
			})
			sheet.OnShortcut(0, ui.KeyDown, func() {
				if len(items) > 0 {
					st.activeIndex = (st.activeIndex + 1) % len(items)
					c.Invalidate()
				}
			})
			sheet.OnShortcut(0, ui.KeyUp, func() {
				if len(items) > 0 {
					st.activeIndex = (st.activeIndex - 1 + len(items)) % len(items)
					c.Invalidate()
				}
			})
			sheet.OnShortcut(0, ui.KeyEnter, func() {
				if len(items) > 0 {
					chosen := items[st.activeIndex]
					w.closeCommandPalette()
					if chosen.run != nil {
						chosen.run()
					}
					c.Invalidate()
				}
			})
		}
		sheet.Children(func() {
			// Input row
			inputRow := ui.Row(c.Key("cmd-input-row")).FillWidth().
				Padding(12, 14).Gap(9).AlignItems(ui.Center)
			inputRow.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
			})
			inputRow.Children(func() {
				sfsymbols.Symbol(c, "magnifyingglass").Size(16).Color(t.Muted).Element.Role(ui.RoleNone)
				placeholder := "Search or run a command…"
				if zh {
					placeholder = "搜索或运行命令…"
				}
				input := ui.TextInput(c.Key("cmd-palette-input"), &st.query).
					Grow(1).Placeholder(placeholder).FontSize(14).TextColor(t.Text)
				if st.focusInput {
					input.Focus()
					st.focusInput = false
				}
				ui.Row(c.Key("cmd-esc-kbd")).Padding(2, 5).Radius(4).
					Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
					AlignItems(ui.Center).Children(func() {
					ui.Text(c, "ESC").FontSize(10).TextColor(t.Muted).SingleLine()
				})
			})

			// Command list
			list := ui.Scroll(c.Key("cmd-palette-list")).FillWidth().MaxHeight(cmdPaletteMaxListH).
				Padding(6)
			list.Children(func() {
				col := ui.Column(c).FillWidth().Gap(2)
				col.Children(func() {
					if len(items) == 0 {
						empty := "No matching commands"
						if zh {
							empty = "没有匹配的命令"
						}
						ui.Row(c).FillWidth().Padding(mui.Space(4), mui.Space(3)).AlignItems(ui.Center).Children(func() {
							ui.Spacer(c)
							ui.Text(c, empty).FontSize(12.5).TextColor(t.Muted)
							ui.Spacer(c)
						})
						return
					}
					for i, it := range items {
						i := i
						it := it
						active := i == st.activeIndex
						row := ui.ButtonBase(c).Key("cmd-item-"+it.id).FillWidth().
							Padding(8, 10).Radius(7).
							Cursor(ui.CursorPointer)
						if active {
							row.Background(t.AccentSoft)
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
								txtColor := t.Text
								if active {
									txtColor = t.Accent
								}
								ui.Text(c, it.title).FontSize(12.5).TextColor(txtColor).Grow(1).SingleLine()
								mui.Metadata.Apply(ui.Text(c, it.category)).FontSize(10.5).TextColor(t.Faint).SingleLine()
								if it.shortcut != "" {
									mui.Metadata.Apply(ui.Text(c, it.shortcut)).FontSize(11).TextColor(t.Muted).SingleLine()
								}
							})
						})
						if row.Hovered() && st.activeIndex != i {
							st.activeIndex = i
						}
						if row.Clicked() {
							w.closeCommandPalette()
							if it.run != nil {
								it.run()
							}
							c.Invalidate()
						}
					}
				})
			})
		})
	})
}
