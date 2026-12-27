package main

import (
	"math"
	"strings"
	"time"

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
	clamped := clamp(size, 14, 20)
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

// readingAaPopover draws the inline typography panel (4 reading themes, font
// size stepper, and font family presets) when w.ai.aaOpen is true.
func (w *Window) readingAaPopover(c *ui.Context, t mui.Tokens, keyPrefix string) ui.Element {
	if !w.ai.aaOpen {
		return ui.Element{}
	}
	zh := localeIsChinese(c.Locale())
	rt := w.currentReadingTheme()
	curSize := float32(16)
	curFont := ""
	if w.app != nil {
		snap := w.app.settingsSnapshot()
		if snap.RSSReadingFontSize > 0 {
			curSize = snap.RSSReadingFontSize
		}
		curFont = strings.TrimSpace(snap.ReadingFont)
	}
	themeLbl, sizeLbl, fontLbl := "Theme", "Size", "Font"
	if zh {
		themeLbl, sizeLbl, fontLbl = "阅读主题", "字号", "字体"
	}

	panel := ui.Column(c.Key(keyPrefix + "-aa-popover")).FillWidth().
		Radius(12).Background(t.Surface).Border(mui.Hairline, t.Border).
		Shadow(0, 10, 26, -6, t.Shadow).
		Padding(14, 14).Gap(11).
		Role(ui.RoleGroup).Label("Aa")
	panel.Children(func() {
		// 4 reading themes (4-column equal row matching .aa-theme-row)
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			ui.Text(c, themeLbl).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				for _, opt := range mui.ReadingThemes {
					opt := opt
					active := opt.ID == rt.ID
					name := opt.NameEn
					if zh {
						name = opt.NameZh
					}
					border := opt.Border
					bw := float32(1.5)
					if active {
						border = t.Accent
					}
					btn := ui.ButtonBase(c.Key(keyPrefix+"-aa-theme-"+opt.ID)).Grow(1).Height(36).
						Radius(8).Label(name).
						Background(opt.Bg).Border(bw, border).TextColor(opt.Fg).
						Cursor(ui.CursorPointer)
					btn.Children(func() {
						ui.Text(c, name).FontSize(11.5).FontWeight(500).TextColor(opt.Fg).SingleLine()
					})
					if btn.Clicked() {
						w.setReadingTheme(opt.ID)
					}
				}
			})
		})

		ui.Box(c).FillWidth().Height(mui.Hairline).Background(t.Border)

		// Font size stepper inside segmented track matching .aa-seg
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, sizeLbl).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
				ui.Spacer(c)
				ui.Text(c, itoa(int(math.Round(float64(curSize))))+" pt").FontSize(11).FontWeight(500).TextColor(t.Muted).SingleLine()
			})
			ui.Row(c).FillWidth().Gap(3).Padding(3, 3).Radius(9).Background(t.SurfaceAlt).AlignItems(ui.Center).Children(func() {
				minus := ui.ButtonBase(c.Key(keyPrefix+"-aa-size-minus")).Grow(1).Height(26).
					Radius(6).Label("A-").
					Background(t.Surface).TextColor(t.Text).Cursor(ui.CursorPointer)
				minus.Children(func() {
					ui.Text(c, "A-").FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine()
				})
				if minus.Clicked() {
					w.setReadingFontSize(curSize - 1)
				}
				plus := ui.ButtonBase(c.Key(keyPrefix+"-aa-size-plus")).Grow(1).Height(26).
					Radius(6).Label("A+").
					Background(t.Surface).TextColor(t.Text).Cursor(ui.CursorPointer)
				plus.Children(func() {
					ui.Text(c, "A+").FontSize(11.5).FontWeight(500).TextColor(t.Text).SingleLine()
				})
				if plus.Clicked() {
					w.setReadingFontSize(curSize + 1)
				}
			})
		})

		ui.Box(c).FillWidth().Height(mui.Hairline).Background(t.Border)

		// Font family presets inside segmented track matching .aa-seg
		ui.Column(c).FillWidth().Gap(7).Children(func() {
			ui.Text(c, fontLbl).FontSize(11).FontWeight(600).TextColor(t.Muted).SingleLine()
			ui.Row(c).FillWidth().Gap(3).Padding(3, 3).Radius(9).Background(t.SurfaceAlt).AlignItems(ui.Center).Children(func() {
				type fontOpt struct {
					val string
					zh  string
					en  string
				}
				fonts := []fontOpt{
					{"", "默认", "Default"},
					{"Georgia", "衬线", "Serif"},
					{"Menlo", "等宽", "Mono"},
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
					btn := ui.ButtonBase(c.Key(keyPrefix+"-aa-font-"+f.en)).Grow(1).Height(26).
						Radius(6).Label(name).
						Background(bg).TextColor(fg).Cursor(ui.CursorPointer)
					btn.Children(func() {
						ui.Text(c, name).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
					})
					if btn.Clicked() {
						w.setReadingFont(f.val)
					}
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
	defaultAISummaryFontSize     = 14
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

// aiSummaryCard is the summary card between the headline and the body. Its
// caller decides whether the card belongs for this body (RSS articles show it
// above the automatic length floor or after the reader asked by hand; saved
// pages always show it). It asks for the summary when first drawn, shows
// skeleton lines while the request runs, renders the cached text once it
// arrives, and folds open with a spring height transition. The card is absent
// when no provider key is configured.
func (w *Window) aiSummaryCard(c *ui.Context, t mui.Tokens, kind, id, title, body string) ui.Element {
	if w.app == nil || !w.aiConfigured() || id == "" || strings.TrimSpace(body) == "" {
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
	justCopied := w.ai.aaCopiedKey == cardKey && time.Now().Before(w.ai.aaCopiedUntil)

	card := ui.Column(c.Key("ai-summary-card:"+kind+":"+id)).FillWidth().
		Radius(10).Background(rt.AIBg).Border(mui.Hairline, rt.AIBorder).
		Padding(13, 15).Gap(10).
		Transition(ui.ElementTransition{Height: true, Animation: &ui.Snappy}).
		Role(ui.RoleGroup).Label(tag)

	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
			badge := ui.Row(c.Key("ai-summary-badge")).Width(22).Height(22).
				Radius(6).Background(rt.AIBadgeBg).
				AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleNone)
			badge.Children(func() {
				sfsymbols.Symbol(c, "sparkles").Size(13).Color(rt.AIAccent).Element.Role(ui.RoleNone)
			})
			ui.Text(c, tag).FontSize(12.5).FontWeight(600).TextColor(rt.AIAccent).SingleLine()
			if e.loading {
				dot := ui.Box(c.Key("ai-summary-status-dot")).Width(6).Height(6).Radius(3).Background(rt.AIAccent)
				_ = dot
			}
			ui.Spacer(c)
			switch {
			case e.loading:
				mui.Helper.Apply(ui.Text(c, regenerating)).TextColor(rt.Muted).SingleLine()
				stopBtn := ui.ButtonBase(c.Key("ai-summary-stop")).Height(24).Padding(0, mui.Space(2)).
					Radius(mui.RadiusControl).Label(stopLabel).Tooltip(stopLabel).
					Background(rt.Bg).Border(mui.Hairline, rt.AIBorder).TextColor(rt.AIAccent).
					Cursor(ui.CursorPointer).Transition(mui.Fade)
				stopBtn.Children(func() {
					ui.Row(c).Gap(mui.Space(1)).AlignItems(ui.Center).Children(func() {
						sfsymbols.Symbol(c, "stop.fill").Size(9).Color(rt.AIAccent).Element.Role(ui.RoleNone)
						mui.Helper.Apply(ui.Text(c, stopLabel)).TextColor(rt.AIAccent).SingleLine()
					})
				})
				if stopBtn.Clicked() {
					w.stopAISummary(kind, id)
				}
			case e.text != "":
				copyText := copyLabel
				if justCopied {
					copyText = copiedLabel
				}
				copyBtn := ui.ButtonBase(c.Key("ai-summary-copy")).Height(24).Padding(0, mui.Space(2)).
					Radius(mui.RadiusControl).Label(copyText).Tooltip(copyLabel).
					Background(rt.Bg).Border(mui.Hairline, rt.AIBorder).TextColor(rt.Fg).
					Cursor(ui.CursorPointer).Transition(mui.Fade)
				copyBtn.Children(func() {
					ui.Row(c).Gap(mui.Space(1)).AlignItems(ui.Center).Children(func() {
						sfsymbols.Symbol(c, "doc.on.doc").Size(10).Color(rt.Muted).Element.Role(ui.RoleNone)
						mui.Helper.Apply(ui.Text(c, copyText)).TextColor(rt.Muted).SingleLine()
					})
				})
				if copyBtn.Clicked() {
					summaryText := strings.TrimSpace(e.text)
					c.WriteClipboardThen(summaryText, func(err error) {
						if err == nil {
							w.ai.aaCopiedKey = cardKey
							w.ai.aaCopiedUntil = time.Now().Add(2 * time.Second)
							w.invalidateMainWindow()
						}
					})
				}
				btn := ui.ButtonBase(c.Key("ai-summary-regenerate")).Height(24).Padding(0, mui.Space(2)).
					Radius(mui.RadiusControl).Label(regen).Tooltip(regen).
					Background(rt.Bg).Border(mui.Hairline, rt.AIBorder).TextColor(rt.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				btn.Draw(func(p *ui.Painter, r ui.Rect) {
					if btn.Hovered() || btn.Pressed() {
						p.Fill(r, rt.AIChipOnBg, mui.RadiusControl)
					}
				})
				btn.Children(func() {
					ui.Row(c).Gap(mui.Space(1)).AlignItems(ui.Center).Children(func() {
						sfsymbols.Symbol(c, "arrow.clockwise").Size(11).
							Color(rt.Muted).Element.Role(ui.RoleNone)
						mui.Helper.Apply(ui.Text(c, regen)).TextColor(rt.Muted).SingleLine()
					})
				})
				if btn.Clicked() {
					w.regenerateAISummary(kind, id, title, body)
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

		ui.Box(c.Key("ai-summary-divider:"+kind+":"+id)).FillWidth().Height(1).Background(rt.AIDivider)

		switch {
		case e.text != "":
			bodyRow := ui.Row(c).FillWidth().AlignItems(ui.End).Gap(2)
			bodyRow.Children(func() {
				scaledReadingStyle(mui.Secondary, w.aiSummaryFontSize()).Apply(ui.Text(c, strings.TrimSpace(e.text))).
					TextColor(rt.Fg).Wrap().Grow(1)
				if e.loading {
					// Blinking streaming caret matching .rd-ai-caret (0.72s cycle)
					on := (time.Now().UnixMilli()/360)%2 == 0
					caretAlpha := float32(1.0)
					if !on {
						caretAlpha = 0.12
					}
					ui.Box(c.Key("ai-summary-caret")).Width(2).Height(13).Radius(1).
						Background(rt.AIAccent).Opacity(caretAlpha)
				}
			})
		case e.loading:
			for i, right := range []float32{48, 92, 24, 120} {
				bar := ui.Box(c.Key("ai-summary-skeleton:"+kind+":"+id+":"+itoa(i))).Height(9).
					FillWidth().Radius(5).Background(rt.AIDivider).Margin(0, right, 0, 0)
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, rt.AIDivider, 5)
				})
			}
		case e.err != "":
			mui.Helper.Apply(ui.Text(c, failedLabel+": "+e.err)).TextColor(t.Danger).Wrap()
		default:
			mui.Helper.Apply(ui.Text(c, failedLabel)).TextColor(rt.Muted).SingleLine()
		}
	})
	return card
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
	on := !w.aiTranslationOff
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
			w.aiTranslationOff = !w.aiTranslationOff
			w.invalidateMainWindow()
		},
	})
	return el.AccessSelected(on)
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
	// Build the translation row directly with its text child: mygo lays out
	// children in the closure, so the text is created there.
	makeTranslated := func() ui.Element {
		row := ui.Row(c.Key(key+":ai-translation")).FillWidth().
			Padding(0, 0, 0, mui.Space(3)).AlignItems(ui.Start).Unselectable()
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + 3, W: 2, H: max(r.H-6, 0)}, t.Accent, 1)
		})
		row.Children(func() {
			txt := ui.Text(c, translated)
			style := scaledReadingStyle(scale.Body, w.aiTranslationFontSize())
			if block.Type == core.BlockHeading {
				style.Weight = mui.Semibold
			}
			style.Apply(txt).TextColor(t.Text).Wrap().Grow(1)
		})
		return row
	}
	if mode == aiTranslateOnly {
		return makeTranslated()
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
			w.retryAIBodyTranslation(kind, id, w.aiSettings().TranslationPrompt)
			w.invalidateMainWindow()
		}
	})
	return row
}
