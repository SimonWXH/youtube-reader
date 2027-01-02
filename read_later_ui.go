package main

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

const (
	readLaterListMinWidth     float32 = 240
	readLaterListMaxWidth     float32 = 360
	readLaterReaderMinWidth   float32 = 320
	readLaterHeaderHeight     float32 = 42
	readLaterHeaderHideDelta  float32 = 16
	readLaterHeaderHideMinY   float32 = 40
	readLaterHeaderShowDelta  float32 = 10
	readLaterHeaderTopResetY  float32 = 12
	readLaterHeaderPeekZone   float32 = 14
	readLaterFetchTimeout             = 45 * time.Second
	readLaterAddLinkWidth     float32 = 460
	readLaterAddLinkPadding   float32 = 0
	readLaterFetchPlaceholder         = 3
)

// readLaterFetchStart and readLaterFetchDeliver are the seams that keep the
// body fetch off the frame; tests replace both with inline functions so a
// fetch a frame starts has settled before the call returns.
var (
	readLaterFetchStart   = func(job func()) { go job() }
	readLaterFetchDeliver = mygo.RunOnMain
)

// readLaterUIState is the saved-pages view's working memory.
type readLaterUIState struct {
	filter     string // "all", "starred", "raindrop", "rss", or "manual"
	search     string
	scroll     ui.ScrollState
	bodyScroll ui.ScrollState
	loaded     map[string]*core.ReadLaterExtraction // per item, succeeded or stored failure
	fetching   map[string]bool
	failed     map[string]string // fetch errors and stored extraction failures
	// refreshQueue and refreshPending hold the rail refresh's body retries:
	// ids waiting for a concurrency slot and ids whose fetch is in flight.
	refreshQueue   []string
	refreshPending map[string]bool

	// The reading stage's laid-out geometry: the body viewport and each
	// block's bounds from the last frame, which both tick rails map against.
	viewport ui.Rect
	blocks   []ui.Rect

	// Left outline rail state (one mark per heading, like the RSS rail).
	outlineRail       ui.Rect
	outlineTickHeight float32
	outlineTickCount  int
	outlineHover      int
	outlineActive     int
	outlineJump       int
	outlineJumping    bool

	// Right highlight rail state (anchors laid out over the document).
	highlightRail    ui.Rect
	highlightHover   int
	highlightCount   int
	highlightAnchors []readLaterHighlightAnchor

	// Selection waiting to become a highlight: ranges in the saved page's
	// block text, the quoted words, and the item they belong to.
	pendingItem        string
	pendingRanges      []core.ReadLaterHighlightRange
	pendingQuote       string
	dismissedSelection string

	// Highlights panel open state.
	highlightsOpen bool

	// Immersive reading state: maximized hides both the article list and the
	// navigation rail; headerHidden folds the reader header on downward scroll
	// and headerPeek reveals it temporarily when the pointer nears the top edge.
	maximized         bool
	headerHidden      bool
	headerLastScrollY float32
	headerPeek        bool
}

// readLaterMaximized reports whether Read Later is in the full-viewport
// maximized reading mode. Other workspaces never stay maximized.
func (w *Window) readLaterMaximized() bool {
	return w != nil && w.activeWorkspaceName() == WorkspaceReadLater && w.readLater.maximized
}

func (w *Window) readLaterShortcutReady(c *ui.Context) bool {
	if w.app == nil || w.activeWorkspaceName() != WorkspaceReadLater {
		return false
	}
	if c != nil && c.FocusTakesText() {
		return false
	}
	return !w.anyModalOpen()
}

func (w *Window) toggleReadLaterMaximize(c *ui.Context) {
	w.readLater.maximized = !w.readLater.maximized
	w.readLater.headerPeek = false
	if c != nil {
		c.Invalidate()
	}
}

// updateReadLaterHeaderVisibility updates whether the reader header should
// auto-hide from the vertical scroll offset. Downward scrolling past the
// threshold hides the bar once below the top band; upward scrolling or
// returning near the top brings it back.
func updateReadLaterHeaderVisibility(scrollY, lastScrollY float32, hidden bool) (bool, float32) {
	if scrollY < 0 {
		scrollY = 0
	}
	if scrollY <= readLaterHeaderTopResetY {
		return false, scrollY
	}
	delta := scrollY - lastScrollY
	if !hidden {
		if delta > readLaterHeaderHideDelta && scrollY > readLaterHeaderHideMinY {
			return true, scrollY
		}
		if delta < 0 {
			return false, scrollY
		}
		return false, lastScrollY
	}
	if delta < -readLaterHeaderShowDelta {
		return false, scrollY
	}
	if delta > 0 {
		return true, scrollY
	}
	return true, lastScrollY
}

// updateReadLaterHeaderPeek updates the temporary header reveal when the
// pointer enters the top peek band or leaves the revealed header height.
func updateReadLaterHeaderPeek(headerHidden, peeking, inside bool, pointerY float32) bool {
	if !headerHidden {
		return false
	}
	if !peeking {
		return inside && pointerY >= 0 && pointerY <= readLaterHeaderPeekZone
	}
	return inside && pointerY >= 0 && pointerY <= readLaterHeaderHeight
}

// addLinkDialogState is the rail quick add's small "Add link" panel.
type addLinkDialogState struct {
	open       bool
	input      string
	focus      bool
	err        string
	opening    bool
	openStart  time.Time
	closing    bool
	closeStart time.Time
}

func (w *Window) openAddLinkDialog() {
	if w.activeWorkspaceName() != WorkspaceReadLater {
		return
	}
	d := &w.addLinkDialog
	d.open = true
	d.input = ""
	d.err = ""
	d.focus = true
	d.opening = true
	d.openStart = time.Time{}
	d.closing = false
	d.closeStart = time.Time{}
}

func (w *Window) closeAddLinkDialog(c *ui.Context) {
	d := &w.addLinkDialog
	if d.open && c != nil {
		d.closing = true
		d.closeStart = c.Now()
	}
	d.open = false
	d.err = ""
	if c != nil {
		c.Invalidate()
	}
}

// readLaterListWidthFor gives the saved-pages list its share of the row: a
// third, kept between 240 and 360 pt, yielding toward 200 pt before the
// reader's 320 pt floor is crossed, so a narrow window keeps both columns.
func readLaterListWidthFor(rowWidth float32) float32 {
	width := clamp(rowWidth*0.32, readLaterListMinWidth, readLaterListMaxWidth)
	if rowWidth <= 0 {
		return readLaterListMinWidth
	}
	if room := rowWidth - splitDividerWidth() - readLaterReaderMinWidth; width > room {
		width = room
	}
	if width < 200 {
		width = max(rowWidth-splitDividerWidth()-260, 160)
	}
	return max(width, 0)
}

// readLaterMainArea lays out the two columns of the Read Later workspace: the
// searchable list on the left and the full reading view on the right. When
// maximized, both the list column and the navigation rail fold away so the
// reader takes the full window width.
func (w *Window) readLaterMainArea(c *ui.Context, t mui.Tokens, rowWidth float32) {
	c.OnWindowShortcut(0, ui.KeyEnter, func() {
		if w.readLaterShortcutReady(c) && !c.ShortcutRepeated() {
			w.toggleReadLaterMaximize(c)
		}
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if w.readLaterShortcutReady(c) && w.readLater.maximized && !c.ShortcutRepeated() {
			w.readLater.maximized = false
			w.readLater.headerPeek = false
			if c != nil {
				c.Invalidate()
			}
		}
	})

	maximized := w.readLaterMaximized()
	listWidth := float32(0)
	readerWidth := max(rowWidth, 0)
	if !maximized {
		listWidth = readLaterListWidthFor(rowWidth)
		readerWidth = max(rowWidth-listWidth-splitDividerWidth(), 0)
	}
	w.contentWidth = listWidth
	w.gridAvailableWidth = listWidth
	if w.app != nil && len(w.app.ReadLaterItems) == 0 && strings.TrimSpace(w.readLater.search) == "" && w.readLaterFilterKey() == "all" {
		unified := mui.CopyForEmptyIn(c.Locale(), mui.EmptyNoVideos)
		unified.Symbol = "bookmark"
		mui.EmptyPane(c, t, mui.EmptySpec{
			Key:  "read-later-page-empty",
			Copy: unified,
			OnAction: func() {
				w.openAddLinkDialog()
			},
		})
		return
	}

	ui.Row(c.Key("read-later-main")).Fill().AlignItems(ui.Stretch).Children(func() {
		if !maximized {
			ui.Column(c).Width(listWidth).Shrink(0).MinWidth(0).Children(func() {
				w.readLaterListColumn(c, t)
			})
			divider := ui.Box(c.Key("read-later-divider")).Width(splitDividerWidth()).FillHeight()
			divider.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, t.Border, 0) })
		}
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			w.readLaterReaderColumn(c, t, readerWidth)
		})
	})
}

func (w *Window) filteredReadLaterItems() []core.ReadLaterItem {
	if w.app == nil {
		return nil
	}
	items := append([]core.ReadLaterItem(nil), w.app.ReadLaterItems...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].CreatedAt != items[j].CreatedAt {
			return items[i].CreatedAt > items[j].CreatedAt
		}
		return items[i].ID < items[j].ID
	})
	q := strings.ToLower(strings.TrimSpace(w.readLater.search))
	hostFilter := strings.ToLower(strings.TrimSpace(w.ai.rlSourceFilter))
	sideFilter := w.readLaterFilterKey()
	if q == "" && hostFilter == "" && sideFilter == "all" {
		return items
	}
	promptHash := w.aiCurrentPromptHash()
	out := items[:0]
	for _, item := range items {
		switch sideFilter {
		case "starred":
			if !item.Starred {
				continue
			}
		case string(core.ReadLaterSourceRaindrop), string(core.ReadLaterSourceRSS), string(core.ReadLaterSourceManual):
			if string(item.Source) != sideFilter {
				continue
			}
		}
		host := strings.ToLower(readLaterHost(item.URL))
		if hostFilter != "" && host != hostFilter {
			continue
		}
		if q == "" {
			out = append(out, item)
			continue
		}
		hay := strings.ToLower(item.Title + " " + host + " " + item.URL)
		if tr := w.aiLookupTranslation(promptHash, item.Title); tr != "" {
			hay += " " + strings.ToLower(tr)
		}
		if strings.Contains(hay, q) {
			out = append(out, item)
		}
	}
	return out
}

// readLaterListColumn draws the saved pages list: header with count, search
// field, and rows showing the site icon, title (with translated line when
// available), host and saved day.
func (w *Window) readLaterListColumn(c *ui.Context, t mui.Tokens) {
	zh := localeIsChinese(c.Locale())
	all := 0
	if w.app != nil {
		all = len(w.app.ReadLaterItems)
	}
	items := w.filteredReadLaterItems()

	column := ui.Column(c.Key("read-later-list-column")).Fill().Background(t.App)
	column.Children(func() {
		header := ui.Row(c.Key("read-later-column-header")).Height(36).Shrink(0).FillWidth().
			Padding(0, mui.Space(3.5)).AlignItems(ui.Center)
		header.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
		})
		header.Children(func() {
			title := "Saved Links"
			addLabel := "Save URL"
			if zh {
				title = "稍后读列表"
				addLabel = "保存链接"
			}
			mui.SectionHeader.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine()
			ui.Spacer(c)
			addBtn := ui.ButtonBase(c.Key("read-later-add-inline")).Height(24).Padding(0, mui.Space(2)).
				Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.BorderSoft).
				Cursor(ui.CursorPointer).Label(addLabel).Tooltip(addLabel).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			addBtn.Draw(func(p *ui.Painter, r ui.Rect) {
				switch {
				case addBtn.Pressed():
					p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
				case addBtn.Hovered():
					p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
				}
			})
			addBtn.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(mui.Space(1)).Children(func() {
					sfsymbols.Symbol(c, "plus").Size(11).Color(t.Text).Element.Role(ui.RoleNone)
					ui.Text(c, addLabel).FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine()
				})
			})
			if addBtn.Clicked() {
				w.openAddLinkDialog()
			}
		})

		if len(items) == 0 {
			if all == 0 {
				unified := mui.CopyForEmptyIn(c.Locale(), mui.EmptyNoVideos)
				unified.Symbol = "bookmark"
				mui.EmptyPane(c, t, mui.EmptySpec{
					Key:  "read-later-list-empty",
					Copy: unified,
					OnAction: func() {
						w.openAddLinkDialog()
					},
				})
				return
			}
			msg, hint := "No matching pages", "Try a different search."
			if zh {
				msg, hint = "没有匹配的文章", "换一个搜索词试试。"
			}
			ui.Column(c.Key("read-later-list-empty")).FillWidth().Padding(mui.Space(6), mui.Space(3)).
				AlignItems(ui.Center).Gap(mui.Space(1.5)).Children(func() {
				ui.Text(c, msg).FontSize(13).FontWeight(int(mui.Semibold)).TextColor(t.Muted).Wrap()
				ui.Text(c, hint).FontSize(12).TextColor(t.Muted).Wrap()
			})
			return
		}

		// Titles of the newest pages are translated automatically, capped the
		// same way as the RSS list so a large saved library never sends every
		// title to the provider.
		if w.aiConfigured() && w.aiSettings().AutoTranslateTitlesOn() {
			cands := make([]aiTitleCandidate, 0, len(items))
			for _, item := range items {
				cands = append(cands, aiTitleCandidate{ID: item.ID, Title: item.Title})
			}
			w.ensureAITitleTranslations(c, cands)
		}
		promptHash := w.aiCurrentPromptHash()

		scroll := ui.Scroll(c.Key("read-later-list-scroll")).Grow(1).MinHeight(0).Clip().
			TrackScroll(&w.readLater.scroll).
			Padding(10, 8, 12+7+mui.ScrollBottomInset, 8)
		scroll.Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for _, item := range items {
					w.readLaterItemRow(c, t, item, promptHash)
				}
			})
		})
		w.readLaterUndoToast(c, t)
	})
}

func readLaterSourceBadge(source core.ReadLaterSource, zh bool) string {
	switch source {
	case core.ReadLaterSourceRaindrop:
		return "raindrop"
	case core.ReadLaterSourceRSS:
		return "rss"
	default:
		return "manual"
	}
}

func (w *Window) readLaterItemRow(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, promptHash string) {
	zh := localeIsChinese(c.Locale())
	selected := w.app != nil && w.app.SelectedReadLaterID == item.ID
	row := ui.ButtonBase(c).Key("read-later-item:"+item.ID).
		FillWidth().Padding(10, 10).Radius(mui.RadiusPill).
		Cursor(ui.CursorPointer).
		Transition(ui.ElementTransition{Height: true, Animation: &ui.Snappy}).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
		Role(ui.RoleListItem).Label(item.Title)
	w.applyCollapse(c, "rl-item:"+item.ID, row, 0)
	if selected {
		row.Background(t.Surface).Border(mui.Hairline, t.Border).
			Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.05))
	}

	row.ContextMenu(func(m *ui.Menu) {
		starLabel := "Star"
		if zh {
			starLabel = "收藏"
		}
		if item.Starred {
			starLabel = "Unstar"
			if zh {
				starLabel = "取消收藏"
			}
		}
		if m.Item(starLabel).Chosen() {
			if err := w.app.SetReadLaterStarred(item.ID, !item.Starred); err != nil {
				w.toast(nil, err.Error(), true)
			}
			w.invalidateMainWindow()
		}
		openLabel := "Open in Browser"
		if zh {
			openLabel = "在浏览器中打开"
		}
		if m.Item(openLabel).Chosen() {
			c.OpenURL(item.URL)
		}
		m.Separator()
		delLabel := "Delete"
		if zh {
			delLabel = "删除"
		}
		if m.Item(delLabel).Chosen() {
			w.deleteReadLaterItem(c, item.ID)
		}
	})

	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if !selected && (row.Hovered() || row.Pressed()) {
			p.Fill(r, t.SurfaceAlt, mui.RadiusPill)
		}
	})

	host := readLaterHost(item.URL)
	date := ""
	if item.CreatedAt > 0 {
		now := time.Now()
		if w.app != nil {
			now = w.app.clockNow()
		}
		date = compactRelativeAge(time.UnixMilli(item.CreatedAt).UTC().Format(time.RFC3339), now)
	}
	translated := w.aiLookupTranslation(promptHash, item.Title)
	ex := w.readLater.loaded[item.ID]
	if ex == nil && w.app != nil {
		if loaded, err := w.app.ReadLaterExtraction(item.ID); err == nil && loaded != nil {
			ex = loaded
		}
	}
	cached := ex != nil && ex.Succeeded()
	hlCount := 0
	if w.app != nil {
		hlCount = len(w.app.ReadLaterHighlightsFor(item.ID))
	}
	iconSeed := host
	if iconSeed == "" {
		iconSeed = item.Title
	}
	iconURL := ""
	if host != "" {
		iconURL = "https://" + host + "/favicon.ico"
	}
	thumbURL := strings.TrimSpace(item.ThumbnailURL)
	if thumbURL == "" && ex != nil {
		thumbURL = strings.TrimSpace(ex.LeadImageURL)
	}

	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				// Meta: source badge, host, date.
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Row(c).Padding(1, 5).Radius(4).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).
						AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Text(c, readLaterSourceBadge(item.Source, zh)).FontSize(10).FontWeight(500).TextColor(t.Muted).SingleLine()
					})
					if host != "" {
						mui.Metadata.Apply(ui.Text(c, host)).FontSize(11).FontWeight(500).TextColor(t.Muted).
							MaxWidth(120).SingleLine().Shrink(1)
						ui.Text(c, "·").FontSize(11).TextColor(t.Faint).SingleLine().Shrink(0)
					}
					if date != "" {
						mui.Metadata.Apply(ui.Text(c, date)).FontSize(11).TextColor(t.Muted).SingleLine().Shrink(0)
					}
				})

				titleStyle := mui.Control
				titleStyle.Size = 13
				titleStyle.LineHeight = 17.94
				titleStyle.Weight = mui.Semibold
				titleEl := ui.Text(c, item.Title).FontSize(13).FontWeight(int(mui.Semibold)).LineHeight(1.38).
					TextColor(t.Text).MaxLines(2).Wrap()
				reserve := float32(40)
				if thumbURL != "" {
					reserve = 114
				}
				if maxW := w.contentWidth - reserve; maxW > 0 {
					titleEl.MaxWidth(balancedWrapWidth(c, titleStyle, item.Title, maxW))
				}
				if translated != "" && translated != item.Title {
					ui.Text(c, translated).FontSize(11).TextColor(t.Muted).MaxLines(1).Wrap()
				}
				if ex != nil {
					if excerpt := strings.TrimSpace(ex.Dek); excerpt != "" {
						ui.Text(c, excerpt).FontSize(12).LineHeight(1.46).
							TextColor(t.Text.Mix(t.Muted, 0.72)).MaxLines(2).Wrap()
					}
				}

				// Foot: cache state, highlights, star.
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					cacheLabel := "Pending"
					if cached {
						cacheLabel = "Cached"
					}
					if zh {
						cacheLabel = "待抓取正文"
						if cached {
							cacheLabel = "离线已缓存"
						}
					}
					mui.Metadata.Apply(ui.Text(c, cacheLabel)).FontSize(11).TextColor(t.Muted).SingleLine()
					if hlCount > 0 {
						hlLabel := fmt.Sprintf("· %d hl", hlCount)
						if zh {
							hlLabel = fmt.Sprintf("· %d 高亮", hlCount)
						}
						mui.Metadata.Apply(ui.Text(c, hlLabel)).FontSize(11).TextColor(t.Muted).SingleLine()
					}
					if item.Starred || row.Hovered() {
						starKey := "rl-star:" + item.ID
						starLabel := "Star"
						if item.Starred {
							starLabel = "Unstar"
						}
						if zh {
							starLabel = "收藏"
							if item.Starred {
								starLabel = "取消收藏"
							}
						}
						starBtn := ui.ButtonBase(c.Key("read-later-starred-mark:"+item.ID)).
							Shrink(0).Padding(2, 2).Radius(4).Cursor(ui.CursorPointer).
							Role(ui.RoleButton).Label(starLabel + ": " + item.Title)
						if popScale := w.favPopScale(c, starKey); popScale != 1 {
							starBtn.Scale(popScale, popScale)
						}
						starBtn.DrawOver(func(p *ui.Painter, r ui.Rect) {
							if ringScale, ringOp, ringOn := w.ringConfirmMotion(c, starKey); ringOn && ringOp > 0 {
								dw := r.W * (ringScale - 1) * 0.5
								dh := r.H * (ringScale - 1) * 0.5
								ringRect := ui.Rect{X: r.X - dw, Y: r.Y - dh, W: r.W + 2*dw, H: r.H + 2*dh}
								p.Stroke(ringRect, t.Accent.Alpha(ringOp), ringRect.W*0.5, 1.5)
							}
						})
						starBtn.Children(func() {
							sym := "star"
							col := t.Muted
							if item.Starred {
								sym = "star.fill"
								col = ui.RGBA(216, 158, 24, 255)
							}
							sfsymbols.Symbol(c, sym).Size(12).Color(col).Element.Role(ui.RoleNone)
						})
						if starBtn.Clicked() {
							next := !item.Starred
							if err := w.app.SetReadLaterStarred(item.ID, next); err != nil {
								w.toast(c, err.Error(), true)
							} else if next {
								w.startFavPop(c, starKey)
							}
							w.invalidateMainWindow()
						}
					}
				})
			})
			if thumbURL != "" {
				mui.ArticleThumbnail(c, t, thumbURL, iconURL, iconSeed, iconSeed, item.Title, mui.ArticleThumbnailWidth, mui.ArticleThumbnailHeight)
			}
		})
	})

	if row.Clicked() {
		w.selectReadLaterItem(c, item.ID)
	}
}

func (w *Window) selectReadLaterItem(c *ui.Context, id string) {
	if w.app == nil {
		return
	}
	prev := w.app.SelectedReadLaterID
	w.app.SelectReadLaterItem(id)
	if prev != id {
		w.readLater.scroll.X = 0
		w.readLater.scroll.Y = 0
		w.readLater.bodyScroll.X = 0
		w.readLater.bodyScroll.Y = 0
		w.readLater.headerHidden = false
		w.readLater.headerLastScrollY = 0
		w.readLater.headerPeek = false
		w.readLater.blocks = nil
		w.readLater.viewport = ui.Rect{}
		w.readLater.pendingItem = ""
		w.readLater.pendingRanges = nil
		w.readLater.pendingQuote = ""
		w.readLater.dismissedSelection = ""
		w.readLater.highlightsOpen = false
		w.readLater.outlineHover = -1
		w.readLater.highlightHover = -1
	}
	w.ensureReadLaterExtraction(id)
	w.invalidateMainWindow()
}

// ensureReadLaterExtraction returns the body for id, loading a stored body
// first and starting one fetch when there is none. A stored or fetch failure
// stays until the reader presses Retry, so a broken page never retries on
// every frame.
func (w *Window) ensureReadLaterExtraction(id string) *core.ReadLaterExtraction {
	st := &w.readLater
	if st.loaded == nil {
		st.loaded = map[string]*core.ReadLaterExtraction{}
	}
	if st.fetching == nil {
		st.fetching = map[string]bool{}
	}
	if st.failed == nil {
		st.failed = map[string]string{}
	}
	if ex, ok := st.loaded[id]; ok {
		return ex
	}
	if st.fetching[id] {
		return nil
	}
	if st.failed[id] != "" {
		return nil
	}
	if w.app != nil {
		if ex, err := w.app.ReadLaterExtraction(id); err == nil && ex != nil {
			if ex.Succeeded() {
				st.loaded[id] = ex
				return ex
			}
			if ex.ErrorKind != "" || ex.RetryAfterAt > 0 {
				st.loaded[id] = ex
				return ex
			}
		}
	}
	w.startReadLaterFetch(id)
	return nil
}

func (w *Window) startReadLaterFetch(id string) {
	st := &w.readLater
	if st.fetching == nil {
		st.fetching = map[string]bool{}
	}
	if st.fetching[id] {
		return
	}
	fetch := w.readLaterFetch
	if fetch == nil && w.app != nil {
		fetch = w.app.FetchReadLaterContent
	}
	if fetch == nil {
		return
	}
	st.fetching[id] = true
	delete(st.loaded, id)
	delete(st.failed, id)
	readLaterFetchStart(func() {
		ctx, cancel := context.WithTimeout(context.Background(), readLaterFetchTimeout)
		defer cancel()
		ex, err := fetch(ctx, id)
		readLaterFetchDeliver(func() { w.applyReadLaterFetch(id, ex, err) })
	})
}

func (w *Window) applyReadLaterFetch(id string, ex core.ReadLaterExtraction, err error) {
	st := &w.readLater
	if st.loaded == nil {
		st.loaded = map[string]*core.ReadLaterExtraction{}
	}
	if st.fetching == nil {
		st.fetching = map[string]bool{}
	}
	if st.failed == nil {
		st.failed = map[string]string{}
	}
	delete(st.fetching, id)
	switch {
	case err != nil:
		st.failed[id] = err.Error()
	case !ex.Succeeded():
		msg := strings.TrimSpace(ex.ErrorKind)
		if msg == "" {
			msg = "no readable article body"
		}
		st.failed[id] = msg
	default:
		copyEx := ex
		st.loaded[id] = &copyEx
		delete(st.failed, id)
		w.backfillReadLaterMetadata(id, ex)
	}
	w.invalidateMainWindow()
	w.finishReadLaterRefreshFetch(id)
}

// backfillReadLaterMetadata gives an item imported without a real title or
// thumbnail the page's own title and lead image once the body fetch knows them.
func (w *Window) backfillReadLaterMetadata(id string, ex core.ReadLaterExtraction) {
	if w.app == nil {
		return
	}
	item := w.app.ReadLaterItemByID(id)
	if item == nil {
		return
	}
	next := *item
	changed := false
	title := strings.TrimSpace(ex.Title)
	host := readLaterHost(item.URL)
	if title != "" && (item.Title == "" || item.Title == host || item.Title == item.URL) {
		next.Title = title
		changed = true
	}
	thumb := strings.TrimSpace(ex.LeadImageURL)
	if thumb != "" && strings.TrimSpace(item.ThumbnailURL) == "" && strings.HasPrefix(strings.ToLower(thumb), "http") {
		next.ThumbnailURL = thumb
		changed = true
	}
	if !changed {
		return
	}
	next.UpdatedAt = max(next.UpdatedAt, w.app.clockNow().UnixMilli())
	if err := w.app.Store.SaveReadLaterItem(context.Background(), next); err != nil {
		return
	}
	_ = w.app.ReloadReadLater()
	w.app.publishReadLaterItem(next)
}

func (w *Window) retryReadLaterFetch(c *ui.Context, id string) {
	delete(w.readLater.loaded, id)
	delete(w.readLater.failed, id)
	w.startReadLaterFetch(id)
	if c != nil {
		c.Invalidate()
	}
}

func (w *Window) deleteReadLaterItem(c *ui.Context, id string) {
	if w.app == nil {
		return
	}
	zh := localeIsChinese(frameLocale(c))
	w.startCollapse(c, "rl-item:"+id, func() {
		if err := w.app.DeleteReadLaterItem(id); err != nil {
			w.toast(nil, err.Error(), true)
			return
		}
		if w.readLater.loaded != nil {
			delete(w.readLater.loaded, id)
		}
		if w.readLater.failed != nil {
			delete(w.readLater.failed, id)
		}
		if w.readLater.fetching != nil {
			delete(w.readLater.fetching, id)
		}
		msg := "Deleted"
		if zh {
			msg = "已删除"
		}
		w.toast(nil, msg, false)
		w.invalidateMainWindow()
	})
	if c != nil {
		c.Invalidate()
	}
}

// readLaterUndoToast renders an inline undo bar when a recently deleted item
// can still be restored via App.UndoDeleteReadLaterItem.
func (w *Window) readLaterUndoToast(c *ui.Context, t mui.Tokens) ui.Element {
	if w.app == nil {
		return ui.Element{}
	}
	title := w.app.PendingReadLaterUndoTitle()
	if title == "" {
		return ui.Element{}
	}
	zh := localeIsChinese(c.Locale())
	msg := fmt.Sprintf("Deleted \"%s\"", title)
	undoLbl := "Undo"
	if zh {
		msg = fmt.Sprintf("已删除「%s」", title)
		undoLbl = "撤销"
	}
	bar := ui.Row(c.Key("read-later-undo-toast")).FillWidth().Shrink(0).
		Padding(mui.Space(2), mui.Space(3)).Gap(mui.Space(2)).
		Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		AlignItems(ui.Center)
	bar.Children(func() {
		ui.Text(c, msg).FontSize(12).TextColor(t.Text).SingleLine().Grow(1)
		btn := ui.ButtonBase(c.Key("read-later-undo-button")).Height(24).Padding(0, mui.Space(2.5)).
			Radius(mui.RadiusControl).Label(undoLbl).
			Background(t.AccentSoft).Border(mui.Hairline, t.Accent).TextColor(t.Accent).
			Cursor(ui.CursorPointer)
		btn.Children(func() {
			ui.Text(c, undoLbl).FontSize(11.5).FontWeight(600).TextColor(t.Accent).SingleLine()
		})
		if btn.Clicked() {
			if ok, err := w.app.UndoDeleteReadLaterItem(); err != nil {
				w.toast(c, err.Error(), true)
			} else if ok {
				w.invalidateMainWindow()
			}
		}
	})
	return bar
}

func (w *Window) readLaterReaderColumn(c *ui.Context, t mui.Tokens, readerWidth float32) {
	if w.app == nil {
		return
	}
	item := w.app.SelectedReadLaterItem()
	if item == nil {
		zh := localeIsChinese(c.Locale())
		title := "Read Later"
		sentence := "Drop a Raindrop CSV or bookmarks HTML file on the window to import pages, or pick one from the list."
		if zh {
			title, sentence = "稍后读", "把 Raindrop 导出的 CSV 或书签 HTML 拖进窗口即可导入，或在左侧选择一篇文章。"
		}
		ui.Column(c.Key("read-later-reader")).Fill().Background(t.App).Children(func() {
			mui.EmptyPane(c, t, mui.EmptySpec{
				Key: "read-later-empty",
				Copy: mui.EmptyStateCopy{
					Symbol:   "bookmark",
					Title:    title,
					Sentence: sentence,
				},
			})
		})
		return
	}
	ex := w.ensureReadLaterExtraction(item.ID)
	hasBody := ex != nil && ex.Succeeded()
	if !hasBody {
		w.readLater.headerHidden = false
		w.readLater.headerPeek = false
	} else {
		w.readLater.headerHidden, w.readLater.headerLastScrollY = updateReadLaterHeaderVisibility(
			w.readLater.bodyScroll.Y, w.readLater.headerLastScrollY, w.readLater.headerHidden,
		)
	}

	rt := w.currentReadingTheme()
	readerT := w.readingTokens(t)
	readerBg := t.App
	if w.readingThemeExplicit() {
		readerBg = rt.Bg
	}
	readerCol := ui.Column(c.Key("read-later-reader")).Fill().Background(readerBg)
	if hasBody && w.readLater.headerHidden {
		_, py, inside := readerCol.PointerPosition()
		w.readLater.headerPeek = updateReadLaterHeaderPeek(w.readLater.headerHidden, w.readLater.headerPeek, inside, py)
	} else {
		w.readLater.headerPeek = false
	}
	showHeader := !hasBody || !w.readLater.headerHidden || w.readLater.headerPeek
	dy, op, swapping := w.readerSwapMotion(c, "rl:"+item.ID)
	if swapping {
		readerCol.Translate(0, dy).Opacity(op)
	}

	readerCol.Children(func() {
		if showHeader {
			w.readLaterReaderHeader(c, readerT, *item)
		}
		if !hasBody {
			w.readLaterBodyNotice(c, readerT, *item)
			w.readingAaPopover(c, t, "rl")
			return
		}
		w.readLaterReaderBody(c, readerT, *item, *ex, readerWidth)
		w.readingAaPopover(c, t, "rl")
	})
}

func (w *Window) readLaterReaderHeader(c *ui.Context, t mui.Tokens, item core.ReadLaterItem) {
	zh := localeIsChinese(c.Locale())
	words := readLaterCopy(zh)
	bar := ui.Row(c.Key("read-later-reader-header")).Height(readLaterHeaderHeight).Shrink(0).FillWidth().
		Padding(0, mui.Space(3.5)).AlignItems(ui.Center).Gap(mui.Space(2)).
		Role(ui.RoleToolbar).Label(rssHeaderActionsLabel(zh))
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	bar.Children(func() {
		// Prototype reader topbar: left action icons, centered host · reading
		// time, right maximize + Aa typography popover toggle.
		ui.Row(c).Key("read-later-reader-actions").Shrink(0).Gap(rssHeaderActionGap).
			AlignItems(ui.Center).Role(ui.RoleGroup).Label(rssHeaderActionsLabel(zh)).Children(func() {
			if w.readLater.maximized {
				w.rssHeaderAction(c, t, rssHeaderActionSpec{
					key: "read-later-unmaximize", label: words.restore, glyph: "arrow.down.right.and.arrow.up.left",
					onClick: func() {
						w.toggleReadLaterMaximize(c)
					},
				})
			}
			starLabel := words.star
			if item.Starred {
				starLabel = words.unstar
			}
			starKey := "rl-star:" + item.ID
			w.rssHeaderAction(c, t, rssHeaderActionSpec{
				key: "read-later-star", label: starLabel, glyph: starGlyph(item.Starred),
				color: readLaterStarColor(t, item.Starred), on: item.Starred, popKey: starKey,
				onClick: func() {
					w.startFavPop(c, starKey)
					if err := w.app.SetReadLaterStarred(item.ID, !item.Starred); err != nil {
						w.toast(c, err.Error(), true)
					}
					w.invalidateMainWindow()
				},
			})
			w.rssHeaderAction(c, t, rssHeaderActionSpec{
				key: "read-later-delete", label: words.delete, glyph: "trash",
				onClick: func() {
					w.deleteReadLaterItem(c, item.ID)
				},
			})
			w.rssHeaderAction(c, t, rssHeaderActionSpec{
				key: "read-later-open", label: words.open, glyph: "safari",
				onClick: func() {
					if item.URL != "" {
						c.OpenURL(item.URL)
					}
				},
			})
		})
		ui.Spacer(c)
		host := readLaterHost(item.URL)
		if host != "" {
			centerMeta := host
			if ex := w.readLater.loaded[item.ID]; ex != nil {
				if wc := readLaterWordCount(*ex); wc > 0 {
					centerMeta = fmt.Sprintf("%s · %d min", host, ReadLaterReadingMinutes(wc))
				}
			}
			mui.Metadata.Apply(ui.Text(c, centerMeta)).FontSize(11.5).TextColor(t.Muted).SingleLine()
		}
		ui.Spacer(c)
		maxLabel, maxGlyph := words.maximize, "arrow.up.left.and.arrow.down.right"
		if w.readLater.maximized {
			maxLabel, maxGlyph = words.restore, "arrow.down.right.and.arrow.up.left"
		}
		w.rssHeaderAction(c, t, rssHeaderActionSpec{
			key: "read-later-maximize", label: maxLabel, glyph: maxGlyph,
			on: w.readLater.maximized,
			onClick: func() {
				w.toggleReadLaterMaximize(c)
			},
		})
		w.readingAaToggle(c, t, "rl")
	})
}

func readLaterStarColor(t mui.Tokens, starred bool) ui.Color {
	if starred {
		return t.Accent
	}
	return t.Muted
}

func starGlyph(starred bool) string {
	if starred {
		return "star.fill"
	}
	return "star"
}

type readLaterHeaderWords struct {
	star, unstar, open, refetch, delete, highlights, maximize, restore string
}

func readLaterCopy(zh bool) readLaterHeaderWords {
	if zh {
		return readLaterHeaderWords{star: "收藏", unstar: "取消收藏", open: "在浏览器中打开", refetch: "重新抓取正文", delete: "删除", highlights: "高亮", maximize: "最大化阅读", restore: "还原视图"}
	}
	return readLaterHeaderWords{star: "Star", unstar: "Unstar", open: "Open in Browser", refetch: "Refetch", delete: "Delete", highlights: "Highlights", maximize: "Maximize reading", restore: "Exit maximize"}
}

// readLaterBodyNotice is the reader's state while the body is on its way or
// after a fetch failed: a centered message and, for a failure, the retry.
func (w *Window) readLaterBodyNotice(c *ui.Context, t mui.Tokens, item core.ReadLaterItem) {
	zh := localeIsChinese(c.Locale())
	msg := strings.TrimSpace(w.readLater.failed[item.ID])
	if msg == "" {
		if ex := w.readLater.loaded[item.ID]; ex != nil && ex.ErrorKind != "" {
			msg = ex.ErrorKind
		}
	}
	ui.Column(c.Key("read-later-body-notice:" + item.ID)).Grow(1).MinHeight(0).FillWidth().
		Justify(ui.Center).AlignItems(ui.Center).Gap(mui.Space(3)).Padding(mui.Space(6)).Children(func() {
		if msg == "" {
			angle := w.btnSpinAngle(c, "read-later-fetching")
			ui.Row(c).Size(18, 18).Center().Children(func() {
				sym := sfsymbols.Symbol(c, "arrow.clockwise").Size(16).Color(t.Muted).Element.Role(ui.RoleNone)
				if angle != 0 {
					sym.Rotate(angle)
				}
			})
			label := "Fetching the article…"
			if zh {
				label = "正在获取正文…"
			}
			ui.Text(c, label).FontSize(13).TextColor(t.Muted)
			return
		}
		sfsymbols.Symbol(c, "exclamationmark.triangle").Size(26).Color(t.Warning).Element.Role(ui.RoleNone)
		title := "Couldn't fetch this page"
		if zh {
			title = "无法获取这篇的正文"
		}
		ui.Text(c, title).FontSize(15).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
		ui.Text(c, msg).FontSize(12).TextColor(t.Muted).MaxLines(3).Wrap()
		retry := "Retry"
		if zh {
			retry = "重试"
		}
		btn := ui.ButtonBase(c.Key("read-later-retry")).Height(30).Padding(0, mui.Space(4)).
			Radius(mui.RadiusControl).Background(t.Accent).TextColor(t.AccentText).
			Label(retry).Cursor(ui.CursorPointer).Transition(mui.Fade).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		btn.Children(func() {
			mui.Control.Apply(ui.Text(c, retry)).TextColor(t.AccentText).SingleLine()
		})
		if btn.Clicked() {
			w.retryReadLaterFetch(c, item.ID)
		}
		open := "Open in Browser"
		if zh {
			open = "在浏览器中打开"
		}
		link := ui.Link(c, open, item.URL).FontSize(12)
		_ = link
	})
}

func readLaterWordCount(ex core.ReadLaterExtraction) int {
	if ex.WordCount > 0 {
		return ex.WordCount
	}
	return len(strings.Fields(articleBlocksPlainText(ex.Blocks)))
}

func (w *Window) readLaterReaderBody(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, ex core.ReadLaterExtraction, readerWidth float32) {
	st := &w.readLater
	scale := w.readingType()
	promptHash := w.aiCurrentPromptHash()
	bodyText := articleBlocksPlainText(ex.Blocks)
	title := item.Title
	if strings.TrimSpace(title) == "" && strings.TrimSpace(ex.Title) != "" {
		title = ex.Title
	}
	if w.readerSummaryEnabled() {
		w.ensureAISummary(c, aiSourceReadLater, item.ID, title, bodyText)
	}
	w.ensureAIBodyTranslation(c, aiSourceReadLater, item.ID, ex.Blocks)
	if w.aiConfigured() && w.aiSettings().AutoTranslateTitlesOn() {
		w.ensureAITitleTranslations(c, []aiTitleCandidate{{ID: item.ID, Title: item.Title}})
	}
	titleTranslation := w.aiLookupTranslation(promptHash, item.Title)

	gutter := rssReaderPadding(readerWidth-2*readLaterRailLaneWidth, scale.Body.Size)
	imageWidth := max(readerWidth-readLaterRailWidth-2*readLaterRailEdgeGap, readLaterRailWidth)
	now := time.Now()
	if w.app != nil {
		now = w.app.clockNow()
	}
	highlights := w.app.ReadLaterHighlightsFor(item.ID)
	bounds := make([]ui.Rect, len(ex.Blocks))
	idToBlock := make(map[uint64]int, len(ex.Blocks))

	zh := localeIsChinese(c.Locale())
	stage := ui.Row(c.Key("read-later-stage:" + item.ID)).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Stretch)
	stage.Children(func() {
		bodyColumn := ui.Column(c.Key("read-later-body-column:" + item.ID)).Grow(1).MinWidth(0).MinHeight(0).Clip()
		bodyColumn.Children(func() {
			scope := ui.Column(c.Key("read-later-selectable:" + item.ID)).Fill().MinWidth(0).MinHeight(0).Clip().Selectable()
			scope.Children(func() {
				scroll := ui.Scroll(c.Key("read-later-body:"+item.ID)).Grow(1).MinHeight(0).Clip().
					Scrollbars(false).
					TrackScroll(&st.bodyScroll).
					Padding(mui.Space(5), gutter+readLaterRailLaneWidth, mui.Space(8)+mui.ScrollBottomInset, gutter).
					Role(ui.RoleGroup).Label("Article body")
				scroll.Children(func() {
					ui.Column(c.Key("read-later-content:" + item.ID)).FillWidth().Gap(scale.BlockGap).Children(func() {
						host := readLaterHost(item.URL)
						kickerParts := make([]string, 0, 3)
						if host != "" {
							kickerParts = append(kickerParts, host)
						}
						if item.CreatedAt > 0 {
							if age := compactRelativeAge(time.UnixMilli(item.CreatedAt).UTC().Format(time.RFC3339), now); age != "" {
								kickerParts = append(kickerParts, age)
							}
						}
						if words := readLaterWordCount(ex); words > 0 {
							minutes := ReadLaterReadingMinutes(words)
							if zh {
								kickerParts = append(kickerParts, fmt.Sprintf("%d 分钟阅读", minutes))
							} else {
								kickerParts = append(kickerParts, fmt.Sprintf("%d min read", minutes))
							}
						}
						if len(kickerParts) > 0 {
							ui.Row(c.Key("read-later-kicker:" + item.ID)).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
								mui.Metadata.Apply(ui.Text(c, strings.Join(kickerParts, " · "))).FontSize(11.5).TextColor(t.Muted).SingleLine()
								ui.Row(c.Key("read-later-source-badge:"+item.ID)).Height(16).Padding(0, 5).Radius(4).Background(t.SurfaceAlt).AlignItems(ui.Center).Children(func() {
									ui.Text(c, readLaterSourceBadge(item.Source, zh)).FontSize(10).FontWeight(600).TextColor(t.Muted).SingleLine()
								})
							})
						}
						titleEl := scale.Title.Apply(ui.Text(c, title)).TextColor(t.Text).Wrap()
						if titleMax := min(rssReadingWidth(readerWidth-2*readLaterRailLaneWidth, scale.Body.Size), 520); titleMax > 0 {
							titleEl.MaxWidth(balancedWrapWidth(c, scale.Title, title, titleMax))
						}
						if titleTranslation != "" && titleTranslation != item.Title {
							ui.Text(c, titleTranslation).FontSize(15).TextColor(t.Muted).Wrap()
						}
						colNote := "36 em comfortable reading column · hidden system scrollbar"
						if zh {
							colNote = "36 em 舒适阅读列宽 · 隐藏系统滚动条"
						}
						showSummaryCard := w.app != nil && w.aiConfigured() && w.readerSummaryEnabled() &&
							w.aiManualSummary(aiSourceReadLater, item.ID, title, bodyText)
						ui.Row(c.Key("read-later-meta-row:" + item.ID)).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							mui.Metadata.Apply(ui.Text(c, colNote)).FontSize(11).TextColor(t.Muted).Opacity(0.75).SingleLine().Grow(1).MinWidth(0)
							{
								ui.Row(c.Key("read-later-inline-tools:" + item.ID)).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
									w.readerPillToggle(c, t, "read-later-sum-pill", zhText(zh, "AI 总结", "Summary"), "sparkles", showSummaryCard, func() {
										if !w.aiConfigured() {
											w.promptAISettings(c)
											return
										}
										st := w.readingAa()
										if showSummaryCard {
											st.summarySet = true
											st.summaryOn = false
											w.collapseAISummary(aiSourceReadLater, item.ID)
										} else {
											w.requestManualAISummary(aiSourceReadLater, item.ID, title, bodyText)
										}
										w.invalidateMainWindow()
									})
									w.readerPillToggle(c, t, "read-later-tr-pill", zhText(zh, "翻译", "Translate"), "translate", w.aiTranslationOn, func() {
										if !w.aiConfigured() {
											w.promptAISettings(c)
											return
										}
										w.aiTranslationOn = !w.aiTranslationOn
										w.invalidateMainWindow()
									})
								})
							}
						})
						if w.app != nil && w.aiConfigured() && w.aiTranslationOn {
							trMode := core.TranslationDisplayBilingual
							if w.app.settingsSnapshot().AI.TranslationDisplay == core.TranslationDisplayTranslatedOnly {
								trMode = core.TranslationDisplayTranslatedOnly
							}
							modeLabel, onlyLabel := "Bilingual", "Translated"
							if zh {
								modeLabel, onlyLabel = "双语", "译文"
							}
							ui.Row(c.Key("read-later-inline-tr-seg")).AlignItems(ui.Center).Gap(2).Padding(2).Radius(6).
								Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).Children(func() {
								for _, opt := range []struct{ mode, label string }{
									{core.TranslationDisplayBilingual, modeLabel},
									{core.TranslationDisplayTranslatedOnly, onlyLabel},
								} {
									opt := opt
									active := trMode == opt.mode
									bg, fg := ui.Transparent, t.Muted
									if active {
										bg, fg = t.Surface, t.Text
									}
									b := ui.ButtonBase(c.Key("read-later-tr-mode:"+opt.mode)).Height(20).Padding(0, 8).
										Radius(4).Background(bg).Cursor(ui.CursorPointer).Label(opt.label)
									b.Children(func() {
										ui.Text(c, opt.label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
									})
									if b.Clicked() && !active {
										w.saveSettings(func(s *core.Settings) bool {
											if s.AI.TranslationDisplay == opt.mode {
												return false
											}
											s.AI.TranslationDisplay = opt.mode
											return true
										})
										w.invalidateMainWindow()
									}
								}
							})
						}
						if showSummaryCard {
							w.aiSummaryCard(c, t, aiSourceReadLater, item.ID, title, bodyText)
						}
						if w.aiConfigured() && w.aiTranslationOn {
							w.aiTranslationBanner(c, t)
						}
						w.aiTranslateErrorNotice(c, t, aiSourceReadLater, item.ID)

						heroURL := strings.TrimSpace(ex.LeadImageURL)
						if heroURL == "" {
							heroURL = strings.TrimSpace(item.ThumbnailURL)
						}
						if heroURL != "" && (len(ex.Blocks) == 0 || ex.Blocks[0].Type != core.BlockImage) {
							ui.Box(c.Key("read-later-hero:"+item.ID)).FillWidth().Height(220).
								Radius(mui.RadiusCard).Clip().Border(mui.Hairline, t.BorderSoft).Children(func() {
								mui.Thumbnail(c, t, heroURL, 0, 0)
							})
						}

						for i, block := range ex.Blocks {
							key := "read-later-block:" + item.ID + ":" + strconv.Itoa(i)
							i := i
							block := block
							var textID uint64
							wrapped := w.articleBlockWithTranslation(c, t, key, block, scale, promptHash, func() ui.Element {
								var el ui.Element
								el, textID = w.readLaterBlock(c, t, item, block, i, scale, imageWidth, highlights)
								return el
							})
							bounds[i] = wrapped.LayoutBounds()
							if textID != 0 {
								idToBlock[textID] = i
							}
						}

						if strings.TrimSpace(item.URL) != "" {
							w.readLaterOriginalLink(c, t, item)
						}
					})
				})
				st.viewport = scroll.LayoutBounds()
				st.blocks = bounds
			})
			// The selection scope is read after its paragraphs are built so
			// the frame that draws a fresh drag already offers to save it.
			w.captureReadLaterSelection(item.ID, scope.SelectedTexts(), idToBlock)
			anchors := readLaterHighlightAnchors(highlights, ex.Blocks, st.blocks, st.viewport, st.bodyScroll.Y)
			st.highlightAnchors = anchors
			st.highlightCount = len(anchors)
			hlFracs := make([]float32, 0, len(anchors))
			for _, a := range anchors {
				hlFracs = append(hlFracs, a.Fraction)
			}
			w.readerProgressTickRail(c, t, "read-later-progress-ticks", &st.bodyScroll, hlFracs, st.bodyScroll.Scrolling())
		})
		// The right rail is built after the body so its geometry reads this
		// frame's block bounds rather than the previous frame's.
		w.readLaterOutlineRail(c, t, item, ex.Blocks)
		ui.Box(c.Key("read-later-outline-edge-gap")).Width(readLaterRailEdgeGap).Shrink(0)
		if st.pendingItem == item.ID && len(st.pendingRanges) > 0 {
			w.readLaterSelectionPill(c, t, item, readerWidth)
		}
		if st.highlightsOpen {
			w.readLaterHighlightsPanel(c, t, item, highlights, readerWidth)
		}
	})
}

func (w *Window) readLaterOriginalLink(c *ui.Context, t mui.Tokens, item core.ReadLaterItem) {
	zh := localeIsChinese(c.Locale())
	label := "Read the original"
	if zh {
		label = "查看原文"
	}
	if host := readLaterHost(item.URL); host != "" {
		label += " · " + host
	}
	row := ui.Row(c.Key("read-later-original-link")).FillWidth().
		Padding(mui.Space(2), 0, 0, 0).AlignItems(ui.Center)
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	row.Children(func() {
		btn := ui.ButtonBase(c.Key("read-later-open-original")).Height(28).Padding(0, mui.Space(2)).
			Radius(mui.RadiusControl).Label(label).Cursor(ui.CursorPointer).Transition(mui.Fade).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		btn.Draw(func(p *ui.Painter, r ui.Rect) {
			if btn.Hovered() || btn.Pressed() {
				p.Fill(r, t.SurfaceAlt, mui.RadiusControl)
			}
		})
		btn.Children(func() {
			mui.Secondary.Apply(ui.Text(c, label)).TextColor(t.Accent).SingleLine()
		})
		if btn.Clicked() && item.URL != "" {
			c.OpenURL(item.URL)
		}
	})
}

// readLaterBlock renders one extracted block with the reading view's type
// scale. It mirrors the RSS reader's blocks so a saved page reads the same as
// an RSS article. The second return value is the selectable text element's
// id, which maps a drag selection back to this block's index; an image has
// none. Highlighted runs paint their own background and carry a click that
// removes that highlight.
func (w *Window) readLaterBlock(c *ui.Context, t mui.Tokens, item core.ReadLaterItem, block core.ArticleBlock, index int, scale mui.ArticleType, readerWidth float32, highlights []core.ReadLaterHighlight) (ui.Element, uint64) {
	key := "read-later-block:" + item.ID + ":" + strconv.Itoa(index)
	text := readLaterBlockText(block)
	fill := readLaterHighlightFill(t)
	renderText := func(style mui.TextStyle, color ui.Color, href string) (ui.Element, uint64) {
		runs := readLaterHighlightRuns(text, highlights, index)
		if len(runs) == 1 && runs[0].HighlightID == "" {
			el := style.Apply(ui.Text(c, text)).TextColor(color).Key(href).Wrap()
			return el, el.ID()
		}
		el := style.Apply(ui.RichText(c)).TextColor(color).Key(href).Wrap()
		el.Children(func() {
			for _, run := range runs {
				run := run
				part := ui.Text(c, run.Text)
				if run.HighlightID != "" {
					id := run.HighlightID
					part.Background(fill).Cursor(ui.CursorPointer).OnClick(func() {
						w.deleteReadLaterHighlight(c, id)
					})
				}
			}
		})
		return el, el.ID()
	}
	switch block.Type {
	case core.BlockHeading:
		level := block.Level
		if level < 1 || level > 6 {
			level = 2
		}
		style := scale.HeadingFor(level)
		el, id := renderText(style, t.Text, key)
		return el.FillWidth().Margin(scale.HeadingGap, 0, 0, 0), id
	case core.BlockBlockquote:
		var id uint64
		quote := ui.Row(c.Key(key)).FillWidth().Gap(mui.Space(3)).
			Padding(0, 0, 0, mui.Space(3)).AlignItems(ui.Stretch)
		quote.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 3, H: r.H}, t.Accent, 1.5)
		})
		quote.Children(func() {
			el, textID := renderText(scale.Quote, t.Muted, key+":text")
			el.Grow(1)
			id = textID
		})
		return quote, id
	case core.BlockCode:
		var id uint64
		code := ui.Column(c.Key(key)).FillWidth().Radius(mui.RadiusNotice).
			Padding(mui.Space(3), mui.Space(3)).Background(t.SurfaceAlt)
		code.Children(func() {
			if lang := strings.TrimSpace(block.Language); lang != "" {
				mui.Metadata.Apply(ui.Text(c, strings.ToUpper(lang))).TextColor(t.Faint).SingleLine()
			}
			el, textID := renderText(scale.Code, t.Text, key+":text")
			el.FillWidth()
			id = textID
		})
		return code, id
	case core.BlockImage:
		return w.rssImageBlock(c, t, key, block, readerWidth, scale.Body.Size, false), 0
	case core.BlockList:
		el, id := renderText(scale.Body, t.Text, key)
		return el.FillWidth(), id
	default:
		el, id := renderText(scale.Body, t.Text, key)
		return el.FillWidth(), id
	}
}

// readLaterDropOverlay is the translucent scrim and dashed card shown while
// a file dragged from Finder is over the window.
func (w *Window) readLaterDropOverlay(c *ui.Context, t mui.Tokens) {
	zh := localeIsChinese(c.Locale())
	overlay := ui.Column(c.Key("read-later-drop-overlay")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Justify(ui.Center).AlignItems(ui.Center).Background(t.ModalScrim).Role(ui.RoleGroup).Label("Import to Read Later")
	title, detail, file := "Drop to import into Read Later", "Raindrop CSV exports and bookmarks HTML files both work. Duplicates are skipped; starred and deleted pages are not overwritten.", "CSV / HTML"
	if zh {
		title, detail = "松开鼠标，导入到稍后读", "支持 Raindrop 导出的 Articles.csv 与书签 HTML；重复自动跳过，已收藏和已删除的不会被改写。"
	}
	overlay.Children(func() {
		card := ui.Column(c.Key("read-later-drop-card")).Width(380).Padding(mui.Space(5)).Gap(mui.Space(2)).
			Radius(mui.RadiusNotice).Background(t.Surface).AlignItems(ui.Center).
			Shadow(0, mui.ElevationModalOffsetY, mui.ElevationModalBlur, mui.ElevationModalSpread, t.ModalShadow)
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(r, t.Accent, mui.RadiusNotice, 1.5)
		})
		card.Children(func() {
			badge := ui.Row(c.Key("read-later-drop-badge")).Height(44).Padding(0, mui.Space(3)).Radius(10).
				Background(t.AccentSoft).AlignItems(ui.Center).Justify(ui.Center)
			badge.Children(func() {
				ui.Text(c, file).FontSize(12).FontWeight(800).TextColor(t.Accent).SingleLine()
			})
			ui.Text(c, title).FontSize(15).FontWeight(700).TextColor(t.Text).SingleLine()
			ui.Text(c, detail).FontSize(12).TextColor(t.Muted).Wrap()
		})
	})
}

// handleDroppedFiles imports every dropped file into Read Later and reports
// the summed result in a toast, switching to the Read Later workspace so the
// imported pages are visible.
func (w *Window) handleDroppedFiles(c *ui.Context, t mui.Tokens, files []string) {
	zh := localeIsChinese(c.Locale())
	total := ReadLaterImportSummary{}
	var lastErr error
	for _, path := range files {
		summary, err := w.app.ImportReadLaterFile(path)
		if err != nil {
			lastErr = err
			continue
		}
		total.Imported += summary.Imported
		total.Existing += summary.Existing
		total.Skipped += summary.Skipped
		total.Format = summary.Format
		if total.File == "" {
			total.File = summary.File
		}
	}
	if lastErr != nil {
		msg := "Import failed: " + lastErr.Error()
		if zh {
			msg = "导入失败：" + lastErr.Error()
		}
		w.toast(c, msg, true)
		return
	}
	if total.Imported > 0 || total.Existing > 0 {
		w.selectWorkspace(WorkspaceReadLater)
	}
	var msg string
	if zh {
		msg = fmt.Sprintf("已导入 %d 篇到稍后读", total.Imported)
		if total.Existing > 0 {
			msg += fmt.Sprintf(" · 已存在 %d 篇", total.Existing)
		}
		if total.Skipped > 0 {
			msg += fmt.Sprintf(" · 跳过 %d 行", total.Skipped)
		}
	} else {
		msg = fmt.Sprintf("Imported %d into Read Later", total.Imported)
		if total.Existing > 0 {
			msg += fmt.Sprintf(" · %d already saved", total.Existing)
		}
		if total.Skipped > 0 {
			msg += fmt.Sprintf(" · skipped %d rows", total.Skipped)
		}
	}
	w.toast(c, msg, false)
	w.invalidateMainWindow()
}

// readLaterSourceFilterStrip renders bilingual source filter chips (All / 全部
// plus each unique host in Read Later) right under the search bar.
func (w *Window) readLaterSourceFilterStrip(c *ui.Context, t mui.Tokens) {
	if w.app == nil || len(w.app.ReadLaterItems) == 0 {
		return
	}
	seen := map[string]bool{}
	var hosts []string
	for _, item := range w.app.ReadLaterItems {
		h := readLaterHost(item.URL)
		if h == "" || seen[h] {
			continue
		}
		seen[h] = true
		hosts = append(hosts, h)
	}
	if len(hosts) == 0 {
		return
	}
	sort.Strings(hosts)
	zh := localeIsChinese(c.Locale())
	allLbl := "All"
	if zh {
		allLbl = "全部"
	}
	strip := ui.Row(c.Key("read-later-source-filter")).FillWidth().Shrink(0).
		Padding(mui.Space(1.5), mui.Space(3.5)).Gap(mui.Space(1.5)).AlignItems(ui.Center)
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	drawChip := func(key, label, value string) {
		active := strings.EqualFold(w.ai.rlSourceFilter, value)
		bg, fg, bd := t.SurfaceAlt, t.Muted, t.BorderSoft
		if active {
			bg, fg, bd = t.AccentSoft, t.Accent, t.Accent
		}
		chip := ui.ButtonBase(c.Key(key)).Height(22).Padding(0, mui.Space(2)).Radius(11).
			Label(label).Background(bg).Border(mui.Hairline, bd).TextColor(fg).
			Cursor(ui.CursorPointer)
		chip.Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
		})
		if chip.Clicked() {
			w.ai.rlSourceFilter = value
			w.invalidateMainWindow()
		}
	}
	strip.Children(func() {
		drawChip("read-later-source-all", allLbl, "")
		for _, h := range hosts {
			if len(h) > 18 {
				drawChip("read-later-source:"+h, h[:18], h)
			} else {
				drawChip("read-later-source:"+h, h, h)
			}
		}
	})
}

// addLinkModal is the rail quick add's Add link panel in Read Later.
func (w *Window) addLinkModal(c *ui.Context, t mui.Tokens) {
	d := &w.addLinkDialog
	if d.open || d.closing {
		w.addLinkDialogBody(c, t)
	}
	w.settingsModal(c, t)
}

func (w *Window) addLinkDialogBody(c *ui.Context, t mui.Tokens) {
	d := &w.addLinkDialog
	zh := localeIsChinese(c.Locale())
	reduce := w.effectiveReduceMotion(c)
	p := float32(1)
	if d.closing {
		elapsed := c.Now().Sub(d.closeStart)
		if reduce || elapsed >= mui.MotionModalOut {
			d.closing = false
			if !d.open {
				return
			}
			p = 1
		} else {
			if elapsed < 0 {
				elapsed = 0
			}
			p = 1 - mui.EaseProgress(mui.EaseExit, float32(elapsed)/float32(mui.MotionModalOut))
			c.AnimationFrame()
		}
	} else if d.opening {
		if d.openStart.IsZero() {
			d.openStart = c.Now()
		}
		if reduce {
			d.opening = false
		} else {
			elapsed := c.Now().Sub(d.openStart)
			if elapsed >= mui.MotionModalIn {
				d.opening = false
			} else {
				if elapsed < 0 {
					elapsed = 0
				}
				p = mui.EaseProgress(mui.Ease, float32(elapsed)/float32(mui.MotionModalIn))
				c.AnimationFrame()
			}
		}
	}
	title, label, placeholder, cancelLabel, addLabel := "Save to Read Later", "Article URL", "https://...", "Cancel", "Add"
	if zh {
		title, label, placeholder, cancelLabel, addLabel = "保存到稍后读", "文章网址", "https://...", "取消", "添加"
	}
	shakeX := w.errShakeX(c, "add-link")
	open := true
	panel := ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(t.ModalScrim.Alpha(p))
		panel.Width(compactSheetWidth).Shrink(0).Radius(compactSheetRadius).Background(t.App).Clip().Label(title)
		panel = mui.ApplyShadowSpec(panel, mui.L2Shadow(t.Dark))
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(r, t.Border, compactSheetRadius, mui.Hairline)
		})
		if !reduce && p < 1 {
			scale := 0.95 + 0.05*p
			panel.Scale(scale, scale).Translate(0, 8*(1-p)).Opacity(p)
		}
		panel.Children(func() {
			w.compactSheetHead(c, t, title, func() { w.closeAddLinkDialog(c) })
			body := ui.Column(c.Key("add-link-body")).FillWidth().Padding(compactBodyPad).Gap(compactBodyGap)
			body.Children(func() {
				fieldGroup := ui.Column(c).FillWidth().Gap(compactFieldGap)
				if shakeX != 0 {
					fieldGroup.Translate(shakeX, 0)
				}
				fieldGroup.Children(func() {
					compactSheetFieldLabel(c, t, label)
					border := t.Border
					if d.err != "" {
						border = t.Danger
					}
					field := ui.TextInput(c.Key("add-link-input"), &d.input).Height(compactInputH).PaddingX(compactInputPadX).
						Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, border).
						TextColor(t.Text).Label(label).Placeholder(placeholder).MinWidth(0).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					mui.Control.Apply(field)
					if field.Focused() && d.err == "" {
						field.Border(mui.Hairline, t.Accent)
					}
					if d.focus {
						d.focus = false
						field.Focus()
					}
					field.OnSubmit(func() { w.submitAddLinkDialog(c) })
				})
				if d.err != "" {
					ui.Text(c, d.err).FontSize(11.5).TextColor(t.Danger).Wrap()
				}
				hint := zhText(zh, "提示：火狐扩展也可通过 127.0.0.1:17832 直接投递网页。", "Tip: Firefox extension posts directly to 127.0.0.1:17832.")
				ui.Text(c, hint).FontSize(11.5).TextColor(t.Muted).Wrap()
			})
			w.compactSheetFoot(c, t, func() {
				w.settingsCompactButton(c, t, "add-link-cancel", cancelLabel, nil, settingsButtonSecondary, true, func() {
					w.closeAddLinkDialog(c)
				})
				w.settingsCompactButton(c, t, "add-link-submit", addLabel, nil, settingsButtonPrimary, true, func() {
					w.submitAddLinkDialog(c)
				})
			})
		})
	})
	panel.OnShortcut(0, ui.KeyEscape, func() { w.closeAddLinkDialog(c) })
	if panel.Dismissed() || !open {
		w.closeAddLinkDialog(c)
	}
}

func (w *Window) submitAddLinkDialog(c *ui.Context) {
	d := &w.addLinkDialog
	if w.app == nil {
		return
	}
	item, err := w.app.AddReadLaterLink(d.input)
	if err != nil {
		d.err = err.Error()
		if c != nil {
			w.startErrShake(c, "add-link")
			c.Invalidate()
		}
		return
	}
	d.open = false
	d.opening = false
	d.closing = false
	d.err = ""
	zh := localeIsChinese(frameLocale(c))
	msg := "Saved to Read Later"
	if zh {
		msg = "已添加到稍后读"
	}
	w.toast(c, msg, false)
	if item != nil {
		w.selectReadLaterItem(c, item.ID)
	}
	w.invalidateMainWindow()
}
