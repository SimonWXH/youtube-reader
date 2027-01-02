package main

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

func (w *Window) currentReadingTheme() mui.ReadingTheme {
	id := mui.DefaultReadingThemeID
	if w.app != nil {
		if rt := strings.TrimSpace(w.app.settingsSnapshot().ReadingTheme); rt != "" {
			id = rt
		}
	}
	return mui.ReadingThemeByID(id)
}

func (w *Window) setReadingTheme(id string) {
	if w.app == nil {
		return
	}
	_, _ = w.app.updateSettings(func(s *core.Settings) bool {
		if s.ReadingTheme == id {
			return false
		}
		s.ReadingTheme = id
		return true
	})
	w.invalidateMainWindow()
}

func (w *Window) setReadingFontSize(size float32) {
	if w.app == nil {
		return
	}
	clamped := clamp(size, 14, 22)
	_, _ = w.app.updateSettings(func(s *core.Settings) bool {
		if s.RSSReadingFontSize == clamped {
			return false
		}
		s.RSSReadingFontSize = clamped
		return true
	})
	w.invalidateMainWindow()
}

func (w *Window) setReadingFont(family string) {
	if w.app == nil {
		return
	}
	_, _ = w.app.updateSettings(func(s *core.Settings) bool {
		if s.ReadingFont == family {
			return false
		}
		s.ReadingFont = family
		return true
	})
	w.invalidateMainWindow()
}

// readingAaToggle is the header Aa button that opens or closes the typography
// popover shared by the RSS and Read Later readers.
func (w *Window) readingAaToggle(c *ui.Context, t mui.Tokens, keyPrefix string) ui.Element {
	on := w.ai.aaOpen
	label, tip := "Aa", "Typography"
	if localeIsChinese(c.Locale()) {
		tip = "阅读排版"
	}
	return w.rssHeaderAction(c, t, rssHeaderActionSpec{
		key: keyPrefix + "-aa-toggle", label: label, glyph: "textformat.size", on: on, tooltip: tip,
		onClick: func() {
			w.ai.aaOpen = !w.ai.aaOpen
			w.invalidateMainWindow()
		},
	}).AccessSelected(on)
}

// readingAaState carries the Aa popover's open/close clock and the reader's
// per-window summary/translation switches (the prototype's Asist section).
type readingAaState struct {
	lastOpen   bool
	opening    bool
	openStart  time.Time
	closing    bool
	closeStart time.Time
	summaryOn  bool
	summarySet bool
}

var (
	readingAaMu     sync.Mutex
	readingAaStates = map[*Window]*readingAaState{}
)

func (w *Window) readingAa() *readingAaState {
	readingAaMu.Lock()
	defer readingAaMu.Unlock()
	st, ok := readingAaStates[w]
	if !ok {
		st = &readingAaState{}
		readingAaStates[w] = st
	}
	return st
}

// readerSummaryEnabled reports the Aa popover's "AI Summary" switch and the
// header pill. It defaults to on, matching the clean prototype's
// readerSummaryOn: true, so an article long enough to summarize opens with its
// summary card until the reader switches it off.
func (w *Window) readerSummaryEnabled() bool {
	if os.Getenv("FOLIO_FIXTURE_SUMMARY_COLLAPSED") == "1" {
		return false
	}
	st := w.readingAa()
	if !st.summarySet {
		return true
	}
	return st.summaryOn
}

// readingAaPopoverProgress returns the popover's opacity/scale progress for
// the current open state and asks for animation frames while the 180ms open or
// 130ms close is still running. done reports the close has finished and the
// caller can drop the panel.
func (w *Window) readingAaPopoverProgress(c *ui.Context) (p float32, done bool) {
	st := w.readingAa()
	now := c.Now()
	reduce := w.effectiveReduceMotion(c)
	if w.ai.aaOpen {
		st.closing = false
		if !st.lastOpen {
			st.lastOpen = true
			st.opening = true
			st.openStart = now
		}
		if reduce {
			st.opening = false
			return 1, false
		}
		if st.opening {
			elapsed := now.Sub(st.openStart)
			if elapsed >= mui.MotionPopover {
				st.opening = false
				return 1, false
			}
			if elapsed < 0 {
				elapsed = 0
			}
			c.AnimationFrame()
			q := mui.EaseProgress(mui.Ease, float32(elapsed)/float32(mui.MotionPopover))
			return q, false
		}
		return 1, false
	}
	if st.lastOpen {
		st.lastOpen = false
		st.closing = true
		st.closeStart = now
	}
	if !st.closing {
		return 0, true
	}
	if reduce {
		st.closing = false
		return 0, true
	}
	elapsed := now.Sub(st.closeStart)
	if elapsed >= mui.MotionPopoverOut {
		st.closing = false
		return 0, true
	}
	if elapsed < 0 {
		elapsed = 0
	}
	c.AnimationFrame()
	q := 1 - mui.EaseProgress(mui.EaseExit, float32(elapsed)/float32(mui.MotionPopoverOut))
	return q, false
}

// readingAaPopover draws the absolute typography panel (4 reading themes,
// font ladder, family presets, and the assistant switches) anchored below the
// reader's top bar at top-right, matching .aa-popover.
func (w *Window) readingAaPopover(c *ui.Context, t mui.Tokens, keyPrefix string) ui.Element {
	p, done := w.readingAaPopoverProgress(c)
	if done {
		return ui.Element{}
	}
	zh := localeIsChinese(c.Locale())
	rt := w.currentReadingTheme()
	curSize := float32(16)
	curFont := ""
	if w.app != nil {
		snap := w.app.settingsSnapshot()
		if snap.RSSReadingFontSize > 0 {
			curSize = mui.NormalizeArticleSize(snap.RSSReadingFontSize)
		}
		curFont = strings.TrimSpace(snap.ReadingFont)
	}
	themeLbl, fontLbl, sizeLbl, assistLbl := "Theme", "Font", "Body size (5 steps)", "Reading assists"
	if zh {
		themeLbl, fontLbl, sizeLbl, assistLbl = "阅读主题", "阅读字体", "正文字号 (macOS 五档)", "阅读辅助"
	}

	panel := ui.Column(c.Key(keyPrefix+"-aa-popover")).Absolute().Top(48).Right(14).
		Width(288).Shrink(0).Radius(12).Background(t.Surface).
		Border(mui.Hairline, t.Border).Padding(14).Gap(11).ZIndex(40).
		Role(ui.RoleGroup).Label("Aa")
	panel = mui.ApplyShadowSpec(panel, mui.L1Shadow(t.Dark))
	reduce := w.effectiveReduceMotion(c)
	if reduce {
		if p < 1 {
			return ui.Element{}
		}
	} else if p < 1 {
		scale := 0.94 + 0.06*p
		panel.Translate(0, -6*(1-p)).Scale(scale, scale).Opacity(p)
	}

	panel.Children(func() {
		// Theme section: four equal tiles matching .aa-theme-row.
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			mui.Control.Apply(ui.Text(c, themeLbl)).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				for _, opt := range mui.ReadingThemes {
					opt := opt
					active := opt.ID == rt.ID
					name := opt.NameEn
					if zh {
						name = opt.NameZh
					}
					border := opt.Border
					if active {
						border = t.Accent
					} else {
						border = t.Border
					}
					btn := ui.ButtonBase(c.Key(keyPrefix+"-aa-theme-"+opt.ID)).Grow(1).Height(36).
						Radius(8).Label(name).Background(opt.Bg).Border(1.5, border).
						TextColor(opt.Fg).Cursor(ui.CursorPointer).Transition(mui.Fade)
					if active {
						btn.Shadow(0, 0, 0, 2, t.Accent.Alpha(0.22))
					}
					btn.Children(func() {
						ui.Text(c, name).FontSize(11.5).FontWeight(500).TextColor(opt.Fg).SingleLine()
					})
					if btn.Clicked() {
						w.setReadingTheme(opt.ID)
					}
				}
			})
		})

		ui.Box(c).FillWidth().Height(mui.Hairline).Background(t.BorderSoft)

		// Font family segmented control (prototype's four reading faces).
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			mui.Control.Apply(ui.Text(c, fontLbl)).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
			ui.Row(c).FillWidth().Gap(3).Padding(3).Radius(9).Background(t.SurfaceAlt).
				AlignItems(ui.Center).Children(func() {
				type fontOpt struct {
					val string
					zh  string
					en  string
				}
				fonts := []fontOpt{
					{"", "默认", "Default"},
					{"LXGW WenKai", "文楷", "WenKai"},
					{"Sarasa UI SC", "更纱", "Sarasa"},
					{"Georgia", "衬线", "Serif"},
				}
				for _, f := range fonts {
					f := f
					active := curFont == f.val
					name := f.en
					if zh {
						name = f.zh
					}
					bg := ui.Transparent
					fg := t.Muted
					if active {
						bg = t.Surface
						fg = t.Text
					}
					btn := ui.ButtonBase(c.Key(keyPrefix + "-aa-font-" + f.en)).Grow(1).Height(26).
						Radius(6).Label(name).Background(bg).TextColor(fg).
						Cursor(ui.CursorPointer).Transition(mui.Fade)
					if active {
						btn.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.08))
					}
					btn.Children(func() {
						ui.Text(c, name).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
					})
					if btn.Clicked() {
						w.setReadingFont(f.val)
					}
				}
			})
		})

		ui.Box(c).FillWidth().Height(mui.Hairline).Background(t.BorderSoft)

		// Body size ladder: 14 / 16 / 18 / 20 / 22 pt.
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				mui.Control.Apply(ui.Text(c, sizeLbl)).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
				ui.Spacer(c)
				mui.Metadata.Apply(ui.Text(c, itoa(int(math.Round(float64(curSize))))+" pt")).
					FontSize(11).TextColor(t.Muted).SingleLine()
			})
			ui.Row(c).FillWidth().Gap(3).Padding(3).Radius(9).Background(t.SurfaceAlt).
				AlignItems(ui.Center).Children(func() {
				for _, size := range []float32{14, 16, 18, 20, 22} {
					size := size
					active := math.Abs(float64(curSize-size)) < 0.01
					bg := ui.Transparent
					fg := t.Muted
					if active {
						bg = t.Surface
						fg = t.Text
					}
					btn := ui.ButtonBase(c.Key(keyPrefix + "-aa-size-" + itoa(int(size)))).
						Grow(1).Height(26).Radius(6).Label(itoa(int(size)) + " pt").
						Background(bg).TextColor(fg).Cursor(ui.CursorPointer).Transition(mui.Fade)
					if active {
						btn.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.08))
					}
					btn.Children(func() {
						mui.Metadata.Apply(ui.Text(c, itoa(int(size)))).FontSize(11.5).
							FontWeight(500).TextColor(fg).SingleLine()
					})
					if btn.Clicked() {
						w.setReadingFontSize(size)
					}
				}
			})
		})

		ui.Box(c).FillWidth().Height(mui.Hairline).Background(t.BorderSoft)

		// Assistant switches: summary panel and translation.
		ui.Column(c).FillWidth().Gap(9).Children(func() {
			mui.Control.Apply(ui.Text(c, assistLbl)).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
			summaryLabel, transLabel := "AI summary panel", "Article translation"
			if zh {
				summaryLabel, transLabel = "AI 总结面板", "文章翻译"
			}
			summaryOn := w.readerSummaryEnabled()
			summaryRow := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2))
			summaryRow.Children(func() {
				ui.Text(c, summaryLabel).FontSize(12.5).TextColor(t.Text).Grow(1).SingleLine()
				sw := w.settingsSwitch(c, t, keyPrefix+"-aa-switch-summary", &summaryOn, summaryLabel)
				if sw.Changed() {
					st := w.readingAa()
					st.summarySet = true
					st.summaryOn = summaryOn
					w.invalidateMainWindow()
				}
			})
			transOn := w.aiTranslationOn
			transRow := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2))
			transRow.Children(func() {
				ui.Text(c, transLabel).FontSize(12.5).TextColor(t.Text).Grow(1).SingleLine()
				sw := w.settingsSwitch(c, t, keyPrefix+"-aa-switch-translation", &transOn, transLabel)
				if sw.Changed() {
					w.aiTranslationOn = transOn
					w.invalidateMainWindow()
				}
			})
		})
	})
	return panel
}

// aiSummaryTriggerPill renders the compact inline capsule under the article
// title that lets the reader trigger a manual AI summary.
func (w *Window) aiSummaryTriggerPill(c *ui.Context, t mui.Tokens, kind, id, title, body string) ui.Element {
	if w.app == nil || !w.aiConfigured() || id == "" || strings.TrimSpace(body) == "" {
		return ui.Element{}
	}
	rt := w.currentReadingTheme()
	label := "AI Summary"
	if localeIsChinese(c.Locale()) {
		label = "AI 总结"
	}
	pill := ui.ButtonBase(c.Key("ai-summary-pill:"+kind+":"+id)).Height(24).Padding(0, mui.Space(2.5)).
		Radius(12).Label(label).Tooltip(label).
		Background(rt.AIChipOnBg).Border(mui.Hairline, rt.AIChipOnBorder).TextColor(rt.AIChipOnFg).
		Cursor(ui.CursorPointer).Transition(mui.Fade)
	pill.Children(func() {
		ui.Row(c).Gap(mui.Space(1)).AlignItems(ui.Center).Children(func() {
			sfsymbols.Symbol(c, "sparkles").Size(11).Color(rt.AIAccent).Element.Role(ui.RoleNone)
			ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(rt.AIChipOnFg).SingleLine()
		})
	})
	if pill.Clicked() {
		w.requestManualAISummary(kind, id, title, body)
	}
	return pill
}

// The reading assistant's independent text sizes, set by number in Reading
// settings. The summary card opens at 14 pt, two steps above the old 12 pt
// body; translated paragraphs default to the 16 pt article body.
const (
	defaultAISummaryFontSize     = 13
	minAISummaryFontSize         = 11
	maxAISummaryFontSize         = 24
	defaultAITranslationFontSize = 16
	minAITranslationFontSize     = 11
	maxAITranslationFontSize     = 24
)

func normalizedFontPoint(value float32, fallback, minimum, maximum int) int {
	if value <= 0 || math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return fallback
	}
	return int(clamp(float32(math.Round(float64(value))), float32(minimum), float32(maximum)))
}

func normalizedAISummaryFontSize(value float32) int {
	return normalizedFontPoint(value, defaultAISummaryFontSize, minAISummaryFontSize, maxAISummaryFontSize)
}

func normalizedAITranslationFontSize(value float32) int {
	return normalizedFontPoint(value, defaultAITranslationFontSize, minAITranslationFontSize, maxAITranslationFontSize)
}

// scaledReadingStyle sets a reading role to an exact point size on the
// article stylesheet's 1.6 leading, keeping the role's family and weight.
func scaledReadingStyle(base mui.TextStyle, size float32) mui.TextStyle {
	base.Size = size
	base.LineHeight = float32(math.Round(float64(size)*1.6*2) / 2)
	return base
}

func (w *Window) aiSummaryFontSize() float32 {
	value := float32(0)
	if w.app != nil {
		value = w.app.settingsSnapshot().AISummaryFontSize
	}
	return float32(normalizedAISummaryFontSize(value))
}

func (w *Window) aiTranslationFontSize() float32 {
	value := float32(0)
	if w.app != nil {
		value = w.app.settingsSnapshot().AITranslationFontSize
	}
	return float32(normalizedAITranslationFontSize(value))
}

func aiCopy(locale string) (tag, regenerate, regenerating, failed, retry string) {
	if localeIsChinese(locale) {
		return "AI 总结", "重新生成", "正在重新生成…", "总结生成失败", "重试"
	}
	return "AI Summary", "Regenerate", "Regenerating…", "Summary failed", "Retry"
}

// articleBlocksPlainText is the prose the reading assistant summarizes: the
// headings and paragraphs a reader sees, in order, without code or captions.
func articleBlocksPlainText(blocks []core.ArticleBlock) string {
	var b strings.Builder
	for _, block := range blocks {
		text, ok := translatableBlockText(block)
		if !ok {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
	}
	return b.String()
}

// aiCardMotionState tracks one summary card's entrance, streaming token
// boundary and caret/dot pulse clocks.
type aiCardMotionState struct {
	panelSeen bool
	panelAt   time.Time
	lastText  string
	textAt    time.Time
	prevLen   int
	thinking  bool
}

var (
	aiCardMotionMu     sync.Mutex
	aiCardMotionStates = map[*Window]map[string]*aiCardMotionState{}
)

func (w *Window) aiCardMotion(key string) *aiCardMotionState {
	aiCardMotionMu.Lock()
	defer aiCardMotionMu.Unlock()
	m := aiCardMotionStates[w]
	if m == nil {
		m = map[string]*aiCardMotionState{}
		aiCardMotionStates[w] = m
	}
	st := m[key]
	if st == nil {
		st = &aiCardMotionState{}
		m[key] = st
	}
	return st
}

// resetAICardMotion clears the panel's entrance clock so reopening a
// collapsed summary plays the same fade-and-rise as a fresh card, matching the
// prototype's aiPanelIn animation on rerender.
func resetAICardMotion(w *Window, key string) {
	aiCardMotionMu.Lock()
	defer aiCardMotionMu.Unlock()
	if m := aiCardMotionStates[w]; m != nil {
		delete(m, key)
	}
}

// aiSummaryCard is the summary card between the headline and the body. Its
// caller decides whether the card belongs for this body (RSS articles show it
// above the automatic length floor or after the reader asked by hand; saved
// pages always show it). It asks for the summary when first drawn, shows
// skeleton lines while the request runs, renders the cached text once it
// arrives, and folds open with a spring height transition. The card is absent
// when no provider key is configured.
func (w *Window) aiSummaryCard(c *ui.Context, t mui.Tokens, kind, id, title, body string) ui.Element {
	if w.app == nil || !w.aiConfigured() || id == "" || strings.TrimSpace(body) == "" || !w.readerSummaryEnabled() {
		return ui.Element{}
	}
	if w.ai.collapsedSummaries[aiSourceKey(kind, id)] {
		return ui.Element{}
	}
	w.ensureAISummary(c, kind, id, title, body)
	e := w.aiSummaryFor(kind, id, title, body)
	if e == nil {
		return ui.Element{}
	}
	tag, regen, regenerating, failedLabel, retryLabel := aiCopy(c.Locale())
	zh := localeIsChinese(c.Locale())
	stopLabel, copyLabel, copiedLabel := "Stop", "Copy", "Copied"
	if zh {
		stopLabel, copyLabel, copiedLabel = "停止", "复制", "已复制"
	}
	rt := w.currentReadingTheme()
	cardKey := aiSourceKey(kind, id)
	now := c.Now()
	reduce := w.effectiveReduceMotion(c)
	justCopied := w.ai.aaCopiedKey == cardKey && now.Before(w.ai.aaCopiedUntil)

	motion := w.aiCardMotion(cardKey)
	if !motion.panelSeen {
		motion.panelSeen = true
		motion.panelAt = now
	}
	panelElapsed := now.Sub(motion.panelAt)
	panelDy, panelOp := mui.AIPanelInMotion(panelElapsed, reduce)
	if !reduce && panelElapsed < mui.MotionAIPanelIn {
		c.AnimationFrame()
	}
	if e.text != motion.lastText {
		if motion.lastText != "" && strings.HasPrefix(strings.TrimSpace(e.text), strings.TrimSpace(motion.lastText)) {
			motion.prevLen = len(strings.TrimSpace(motion.lastText))
		} else {
			motion.prevLen = 0
		}
		motion.lastText = e.text
		motion.textAt = now
	}
	tokOpacity := mui.TokFadeOpacity(now.Sub(motion.textAt), reduce)
	if e.loading && !reduce {
		c.AnimationFrame()
	}
	caretOpacity := mui.CaretBlinkOpacity(now.Sub(motion.panelAt), reduce)
	pulseOpacity := mui.DotPulseOpacity(now.Sub(motion.panelAt), 0, reduce)

	return w.aiSummaryCardContent(c, t, kind, id, title, body, e, cardKey, rt, tag, regen, regenerating, failedLabel, retryLabel, stopLabel, copyLabel, copiedLabel, justCopied, zh, now, reduce, motion, panelDy, panelOp, tokOpacity, caretOpacity, pulseOpacity)
}

// aiSummaryCardContent builds the card body. It is split from the frame-entry
// helper above so those clocks are read once per frame.
func (w *Window) aiSummaryCardContent(c *ui.Context, t mui.Tokens, kind, id, title, body string, e *aiSummaryEntry, cardKey string, rt mui.ReadingTheme, tag, regen, regenerating, failedLabel, retryLabel, stopLabel, copyLabel, copiedLabel string, justCopied, zh bool, now time.Time, reduce bool, motion *aiCardMotionState, panelDy, panelOp, tokOpacity, caretOpacity, pulseOpacity float32) ui.Element {
	card := ui.Column(c.Key("ai-summary-card:"+kind+":"+id)).FillWidth().
		Radius(10).Background(rt.AIBg).Border(mui.Hairline, rt.AIBorder).
		Padding(13, 15).Gap(10).
		Transition(ui.ElementTransition{Height: true, Animation: &ui.Snappy}).
		Role(ui.RoleGroup).Label(tag)
	if panelOp < 1 || panelDy != 0 {
		card.Translate(0, panelDy).Opacity(panelOp)
	}

	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
			badge := ui.Row(c.Key("ai-summary-badge")).Width(22).Height(22).
				Radius(6).Background(rt.AIBadgeBg).
				AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleNone)
			badge.Children(func() {
				sfsymbols.Symbol(c, "sparkles").Size(13).Color(rt.AIAccent).Element.Role(ui.RoleNone)
			})
			ui.Text(c, tag).FontSize(12.5).FontWeight(600).TextColor(rt.AIAccent).SingleLine()
			if w.app != nil {
				lenLabel := aiSummaryLengthLabel(w.app.settingsSnapshot().AI.SummaryLength, zh)
				if lenLabel != "" {
					ui.Row(c.Key("ai-summary-length-badge")).Padding(1, 6).Radius(4).
						Background(rt.AIBadgeBg).AlignItems(ui.Center).Children(func() {
						ui.Text(c, lenLabel).FontSize(10.5).FontWeight(500).TextColor(rt.AIAccent).SingleLine()
					})
				}
			}
			if e.loading {
				ui.Box(c.Key("ai-summary-status-dot")).Width(6).Height(6).Radius(3).
					Background(rt.AIAccent).Opacity(pulseOpacity)
			}
			ui.Spacer(c)
			switch {
			case e.loading:
				// The streaming stop control keeps a filled chip at rest, matching the
				// design's active-generate button; only copy and collapse sit beside it.
				stopBtn := ui.ButtonBase(c.Key("ai-summary-stop")).Size(24, 24).Center().
					Radius(mui.RadiusControl).Label(stopLabel).Tooltip(stopLabel).
					Background(rt.AIChipOnBg).TextColor(rt.AIAccent).
					Cursor(ui.CursorPointer).Transition(mui.Fade).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				stopBtn.Children(func() {
					sfsymbols.Symbol(c, "stop.fill").Size(10).Color(rt.AIAccent).Element.Role(ui.RoleNone)
				})
				if stopBtn.Clicked() {
					w.stopAISummary(kind, id)
				}
				copyText := copyLabel
				if justCopied {
					copyText = copiedLabel
				}
				copyBtn := ui.ButtonBase(c.Key("ai-summary-copy")).Size(24, 24).Center().
					Radius(mui.RadiusControl).Label(copyText).Tooltip(copyLabel).
					Background(ui.Transparent).TextColor(rt.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade)
				copyBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if copyBtn.Hovered() || copyBtn.Pressed() {
						p.Fill(r, rt.AIChipOnBg, mui.RadiusControl)
					}
				})
				copyBtn.Children(func() {
					w.copySwapIcon(c, cardKey, mui.IconCopy, rt.Muted, t.Success, 13, justCopied)
				})
				if copyBtn.Clicked() {
					summaryText := strings.TrimSpace(e.text)
					c.WriteClipboardThen(summaryText, func(err error) {
						if err == nil {
							w.ai.aaCopiedKey = cardKey
							w.ai.aaCopiedUntil = c.Now().Add(2 * time.Second)
							w.noteCopied(cardKey, c.Now())
							w.invalidateMainWindow()
						}
					})
				}
				collapseLabel := zhText(zh, "收起总结", "Collapse summary")
				collapseBtn := ui.ButtonBase(c.Key("ai-summary-collapse-stream")).Size(24, 24).Center().
					Radius(mui.RadiusControl).Label(collapseLabel).Tooltip(collapseLabel).
					Background(ui.Transparent).TextColor(rt.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				collapseBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if collapseBtn.Hovered() || collapseBtn.Pressed() {
						p.Fill(r, rt.AIChipOnBg, mui.RadiusControl)
					}
				})
				collapseBtn.Children(func() {
					sfsymbols.Symbol(c, "chevron.up").Size(11).Color(rt.Muted).Element.Role(ui.RoleNone)
				})
				if collapseBtn.Clicked() {
					w.collapseAISummary(kind, id)
				}
			case e.text != "":
				copyText := copyLabel
				if justCopied {
					copyText = copiedLabel
				}
				regenBtn := ui.ButtonBase(c.Key("ai-summary-regenerate")).Size(24, 24).Center().
					Radius(mui.RadiusControl).Label(regen).Tooltip(regen).
					Background(ui.Transparent).TextColor(rt.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				regenBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if regenBtn.Hovered() || regenBtn.Pressed() {
						p.Fill(r, rt.AIChipOnBg, mui.RadiusControl)
					}
				})
				regenBtn.Children(func() {
					sfsymbols.Symbol(c, "arrow.clockwise").Size(12).
						Color(rt.Muted).Element.Role(ui.RoleNone)
				})
				if regenBtn.Clicked() {
					w.regenerateAISummary(kind, id, title, body)
				}
				copyBtn := ui.ButtonBase(c.Key("ai-summary-copy")).Size(24, 24).Center().
					Radius(mui.RadiusControl).Label(copyText).Tooltip(copyLabel).
					Background(ui.Transparent).TextColor(rt.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade)
				copyBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if copyBtn.Hovered() || copyBtn.Pressed() {
						p.Fill(r, rt.AIChipOnBg, mui.RadiusControl)
					}
				})
				copyBtn.Children(func() {
					w.copySwapIcon(c, cardKey, mui.IconCopy, rt.Muted, t.Success, 13, justCopied)
				})
				if copyBtn.Clicked() {
					summaryText := strings.TrimSpace(e.text)
					c.WriteClipboardThen(summaryText, func(err error) {
						if err == nil {
							w.ai.aaCopiedKey = cardKey
							w.ai.aaCopiedUntil = c.Now().Add(2 * time.Second)
							w.noteCopied(cardKey, c.Now())
							w.invalidateMainWindow()
						}
					})
				}
				collapseLabel := "Collapse summary"
				if zh {
					collapseLabel = "收起总结"
				}
				collapseBtn := ui.ButtonBase(c.Key("ai-summary-collapse")).Size(24, 24).Center().
					Radius(mui.RadiusControl).Label(collapseLabel).Tooltip(collapseLabel).
					Background(ui.Transparent).TextColor(rt.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade)
				collapseBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if collapseBtn.Hovered() || collapseBtn.Pressed() {
						p.Fill(r, rt.AIChipOnBg, mui.RadiusControl)
					}
				})
				collapseBtn.Children(func() {
					sfsymbols.Symbol(c, "chevron.up").Size(11).Color(rt.Muted).Element.Role(ui.RoleNone)
				})
				if collapseBtn.Clicked() {
					w.collapseAISummary(kind, id)
				}
			default:
				if e.err != "" {
					btn := ui.ButtonBase(c.Key("ai-summary-retry")).Height(24).Padding(0, mui.Space(2)).
						Radius(mui.RadiusControl).Label(retryLabel).Tooltip(retryLabel).
						Background(rt.Bg).Border(mui.Hairline, rt.AIBorder).TextColor(rt.AIAccent).
						Cursor(ui.CursorPointer).Transition(mui.Fade).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					btn.Children(func() {
						mui.Helper.Apply(ui.Text(c, retryLabel)).TextColor(rt.AIAccent).SingleLine()
					})
					if btn.Clicked() {
						w.regenerateAISummary(kind, id, title, body)
					}
				}
			}
		})

		ui.Box(c.Key("ai-summary-divider:" + kind + ":" + id)).FillWidth().Height(1).Background(rt.AIDivider)

		switch {
		case e.text != "":
			if e.loading {
				// Streaming: split the stable prefix from the fresh suffix so
				// each token fades in over 110ms, with the prototype's blinking
				// inline caret following the last token.
				trimmed := strings.TrimSpace(e.text)
				prev := min(motion.prevLen, len(trimmed))
				if prev < 0 {
					prev = 0
				}
				for prev > 0 && !utf8.RuneStart(trimmed[prev]) {
					prev--
				}
				oldPart, newPart := trimmed[:prev], trimmed[prev:]
				spans := []ui.Span{{Text: oldPart}}
				if newPart != "" {
					spans = append(spans, ui.Span{Text: newPart, Color: rt.Fg.Alpha(0.25 + 0.75*tokOpacity)})
				}
				if !reduce {
					spans = append(spans, ui.Span{Text: "\u258F", Color: rt.AIAccent.Alpha(caretOpacity)})
				}
				bodyRow := ui.Row(c).FillWidth().AlignItems(ui.End).Gap(2)
				bodyRow.Children(func() {
					scaledReadingStyle(mui.Secondary, w.aiSummaryFontSize()).Apply(ui.RichText(c, spans...)).
						TextColor(rt.Fg).Wrap().Grow(1)
				})
			} else {
				tldr, points := splitAISummaryPoints(e.text)
				ui.Column(c.Key("ai-summary-text:" + kind + ":" + id)).FillWidth().Gap(6).Children(func() {
					if tldr != "" {
						bodyRow := ui.Row(c).FillWidth().AlignItems(ui.End).Gap(2)
						bodyRow.Children(func() {
							scaledReadingStyle(mui.Secondary, w.aiSummaryFontSize()).Apply(ui.Text(c, tldr)).
								TextColor(rt.Fg).Wrap().Grow(1)
						})
					}
					if len(points) > 0 {
						ui.Column(c.Key("ai-summary-points:" + kind + ":" + id)).FillWidth().Gap(4).Children(func() {
							for i, pt := range points {
								ui.Row(c.Key("ai-summary-point:" + kind + ":" + id + ":" + strconv.Itoa(i))).FillWidth().
									AlignItems(ui.Start).Gap(8).Children(func() {
									ui.Box(c).Width(4).Height(4).Radius(2).Background(rt.Fg.Alpha(0.75)).Margin(7, 0, 0, 0)
									scaledReadingStyle(mui.Secondary, w.aiSummaryFontSize()).Apply(ui.Text(c, pt)).
										TextColor(rt.Fg).Wrap().Grow(1)
								})
							}
						})
					}
				})
			}
		case e.loading:
			thinking := "Reading article structure…"
			if zh {
				thinking = "正在梳理文章结构…"
			}
			ui.Row(c.Key("ai-summary-thinking")).FillWidth().AlignItems(ui.Center).Gap(8).Padding(4, 0).Children(func() {
				ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
					for i := 0; i < 3; i++ {
						delay := time.Duration(i) * 150 * time.Millisecond
						ui.Box(c).Width(4).Height(4).Radius(2).Background(rt.AIAccent).
							Opacity(mui.DotPulseOpacity(now.Sub(motion.panelAt), delay, reduce))
					}
				})
				mui.Secondary.Apply(ui.Text(c, thinking)).TextColor(rt.Muted).SingleLine()
			})
		case e.err != "":
			mui.Helper.Apply(ui.Text(c, failedLabel+": "+e.err)).TextColor(t.Danger).Wrap()
		default:
			mui.Helper.Apply(ui.Text(c, failedLabel)).TextColor(rt.Muted).SingleLine()
		}
		if e.loading && !reduce {
			ui.Box(c).FillWidth().Height(1).Background(rt.AIDivider)
			status := zhText(zh, "正在流式生成 · 示例摘要", "Streaming · Sample summary")
			ui.Row(c.Key("ai-summary-stream-footer:" + kind + ":" + id)).FillWidth().AlignItems(ui.Center).Children(func() {
				mui.Metadata.Apply(ui.Text(c, status)).FontSize(10.5).TextColor(rt.Muted).SingleLine()
				ui.Spacer(c)
				mui.Metadata.Apply(ui.Text(c, fmt.Sprintf("%d tok", utf8.RuneCountInString(strings.TrimSpace(e.text))))).
					FontSize(10.5).TextColor(rt.Muted).SingleLine()
			})
		}
		if e.text != "" && !e.loading && w.app != nil {
			ai := w.app.settingsSnapshot().AI
			provider := aiProviderDisplayName(ai.ActiveProvider())
			model := strings.TrimSpace(ai.ModelFor(ai.ActiveProvider()))
			hint := "Sample summary · follows settings"
			if zh {
				hint = "示例摘要 · 跟随设置提示词"
			}
			metaRight := provider
			if model != "" {
				metaRight = provider + " · " + model
			}
			ui.Box(c).FillWidth().Height(1).Background(rt.AIDivider)
			ui.Row(c.Key("ai-summary-footer:" + kind + ":" + id)).FillWidth().AlignItems(ui.Center).Children(func() {
				mui.Metadata.Apply(ui.Text(c, hint)).FontSize(10.5).TextColor(rt.Muted).SingleLine()
				ui.Spacer(c)
				mui.Metadata.Apply(ui.Text(c, metaRight)).FontSize(10.5).TextColor(rt.Muted).SingleLine()
			})
		}
	})
	return card
}

func aiSummaryLengthLabel(length string, zh bool) string {
	switch strings.ToLower(strings.TrimSpace(length)) {
	case "short", "brief", "concise":
		if zh {
			return "精简"
		}
		return "Brief"
	case "long", "detailed":
		if zh {
			return "详细"
		}
		return "Detailed"
	default:
		if zh {
			return "适中"
		}
		return "Medium"
	}
}

func aiProviderDisplayName(p core.AIProviderID) string {
	switch p {
	case core.AIProviderOpenCodeGo:
		return "OpenCodeGo"
	case core.AIProviderDeepSeek:
		return "DeepSeek"
	case core.AIProviderOpenAI:
		return "OpenAI"
	case core.AIProviderGemini:
		return "Gemini"
	default:
		return string(p)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// aiTranslateToggle is the reader header's single translation switch: the
// translate glyph sits lit in the accent tint while the article shows its
// translation, and muted while it shows the original text. What lit shows is
// the display preference saved in Settings (bilingual by default, translated
// only when chosen there). It only exists while a provider key is configured,
// so a reader without the assistant sees no dead control.
func (w *Window) aiTranslateToggle(c *ui.Context, t mui.Tokens) ui.Element {
	if w.app == nil || !w.aiConfigured() {
		return ui.Element{}
	}
	on := w.aiTranslationOn
	label, tip := "Translation", "Show original"
	if localeIsChinese(c.Locale()) {
		label, tip = "翻译", "显示原文"
	}
	if !on {
		if localeIsChinese(c.Locale()) {
			tip = "显示译文"
		} else {
			tip = "Show translation"
		}
	}
	el := w.rssHeaderAction(c, t, rssHeaderActionSpec{
		key: "ai-translate-toggle", label: label, glyph: "translate", on: on, tooltip: tip,
		onClick: func() {
			w.aiTranslationOn = !w.aiTranslationOn
			w.invalidateMainWindow()
		},
	})
	return el.AccessSelected(on)
}

// splitAISummaryPoints separates a model summary into its lead takeaway and
// bullet points. Markdown list markers and blank lines are wire formatting;
// the reading card shows them as a paragraph plus dot bullets, matching the
// reader's summary layout.
func splitAISummaryPoints(raw string) (string, []string) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var lead []string
	var points []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		isBullet := false
		for _, prefix := range []string{"- ", "* ", "• "} {
			if strings.HasPrefix(trimmed, prefix) {
				item := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
				if item != "" {
					points = append(points, item)
				}
				isBullet = true
				break
			}
		}
		if !isBullet && len(points) == 0 {
			lead = append(lead, trimmed)
		}
	}
	return strings.Join(lead, " "), points
}

// aiTranslationBanner renders the compact warm rounded banner shown when
// article translation is active (mac-rss-reader-tr-bilingual / tr-only).
func (w *Window) aiTranslationBanner(c *ui.Context, t mui.Tokens) {
	if w.app == nil || !w.aiConfigured() || !w.aiTranslationOn {
		return
	}
	mode := w.aiDisplayMode()
	if mode == aiTranslateOff {
		return
	}
	zh := localeIsChinese(c.Locale())
	lang := core.NormalizeTranslationLanguage(w.app.settingsSnapshot().AI.TranslationLanguage)
	prefix := zhText(zh, "已开启翻译", "Translation active")
	modeLabel := zhText(zh, "双语对照", "Bilingual")
	if mode == aiTranslateOnly {
		modeLabel = zhText(zh, "仅译文", "Translation only")
	}
	switchLabel := zhText(zh, "切换语言", "Switch lang")
	rt := w.currentReadingTheme()
	banner := ui.Row(c.Key("ai-translation-banner")).FillWidth().Shrink(0).
		Padding(7, 11).Radius(7).
		Background(rt.AIBg).Border(mui.Hairline, rt.AIBorder).
		AlignItems(ui.Center).Gap(8)
	banner.Children(func() {
		ui.Text(c, prefix+" · "+lang+" ("+modeLabel+")").FontSize(11.5).FontWeight(500).TextColor(rt.AIAccent).Grow(1).SingleLine()
		btn := ui.ButtonBase(c.Key("ai-translation-switch-lang")).Height(20).Padding(0, 2).Shrink(0).
			Radius(mui.RadiusControl).Background(ui.Transparent).
			Cursor(ui.CursorPointer).Label(switchLabel)
		btn.Children(func() {
			ui.Text(c, switchLabel).FontSize(11.5).FontWeight(600).TextColor(rt.AIAccent).SingleLine()
		})
		if btn.Clicked() {
			w.saveSettings(func(s *core.Settings) bool {
				next := core.NextTranslationLanguage(s.AI.TranslationLanguage)
				if strings.TrimSpace(s.AI.TranslationLanguage) == next {
					return false
				}
				s.AI.TranslationLanguage = next
				return true
			})
			w.invalidateMainWindow()
		}
	})
}

// articleBlockWithTranslation wraps one rendered block with its cached
// translation: beneath the original in bilingual mode, instead of it in
// translation-only mode, and not at all in original-only mode. Code blocks,
// images and tables pass straight through.
func (w *Window) articleBlockWithTranslation(c *ui.Context, t mui.Tokens, key string, block core.ArticleBlock, scale mui.ArticleType, promptHash string, original func() ui.Element) ui.Element {
	text, ok := translatableBlockText(block)
	mode := w.aiDisplayMode()
	if !ok || mode == aiTranslateOff {
		return original()
	}
	translated := w.aiLookupTranslation(promptHash, text)
	if translated == "" || translated == text {
		return original()
	}
	if mode == aiTranslateOnly {
		txt := ui.Text(c, translated)
		style := scaledReadingStyle(scale.Body, w.aiTranslationFontSize())
		if block.Type == core.BlockHeading {
			style.Weight = mui.Semibold
		}
		style.Apply(txt).TextColor(t.Text).Wrap()
		return txt
	}
	// The prototype keeps bilingual headings in the source language and
	// only adds a translated paragraph under body text and quotes.
	if block.Type == core.BlockHeading {
		return original()
	}
	// Build the translation row directly with its text child: mygo lays out
	// children in the closure, so the text is created there.
	makeTranslated := func() ui.Element {
		fontSize := w.aiTranslationFontSize() * 0.94
		row := ui.Row(c.Key(key+":ai-translation")).FillWidth().
			Padding(mui.Space(1), 0, mui.Space(1), mui.Space(3)).AlignItems(ui.Start).Unselectable()
		border := w.currentReadingTheme().AIBorder
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 2, H: r.H}, border, 1)
		})
		row.Children(func() {
			txt := ui.Text(c, translated)
			style := scaledReadingStyle(scale.Body, fontSize)
			style.LineHeight = float32(math.Round(float64(fontSize)*1.62*2) / 2)
			style.Apply(txt).TextColor(t.Muted).Wrap().Grow(1)
		})
		return row
	}
	col := ui.Column(c.Key(key + ":bilingual")).FillWidth().Gap(mui.Space(1))
	col.Children(func() {
		original()
		makeTranslated()
	})
	return col
}

// aiTranslateErrorNotice is the compact inline notice under the summary when
// a body translation failed: it names the failure and offers Retry, which
// clears the recorded failure so the next frame asks again.
func (w *Window) aiTranslateErrorNotice(c *ui.Context, t mui.Tokens, kind, id string) ui.Element {
	if w.app == nil || !w.aiConfigured() || w.aiDisplayMode() == aiTranslateOff {
		return ui.Element{}
	}
	msg := w.aiBodyTranslationError(kind, id)
	if msg == "" {
		return ui.Element{}
	}
	zh := localeIsChinese(c.Locale())
	label := "翻译失败"
	retry := "重试"
	if !zh {
		label, retry = "Translation failed", "Retry"
	}
	row := ui.Row(c.Key("ai-translate-error:"+kind+":"+id)).FillWidth().AlignItems(ui.Center).
		Gap(mui.Space(2)).Padding(mui.Space(1), mui.Space(2)).
		Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border)
	row.Children(func() {
		mui.Helper.Apply(ui.Text(c, label+": "+msg)).TextColor(t.Danger).Wrap().Grow(1)
		btn := ui.ButtonBase(c.Key("ai-translate-retry")).Height(24).Padding(0, mui.Space(2)).
			Radius(mui.RadiusControl).Label(retry).Tooltip(retry).Background(t.Surface).
			Border(mui.Hairline, t.Border).TextColor(t.Accent).Cursor(ui.CursorPointer).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		btn.Children(func() {
			mui.Helper.Apply(ui.Text(c, retry)).TextColor(t.Accent).SingleLine()
		})
		if btn.Clicked() {
			w.retryAIBodyTranslation(kind, id)
			w.invalidateMainWindow()
		}
	})
	return row
}
