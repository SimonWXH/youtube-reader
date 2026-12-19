package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

// AI labels are the one gradient accent in the reading surface: a purple to
// pink pill that names the summary card, and a sparkle glyph beside it.
var (
	aiSummaryGradientFrom = ui.Hex("#7c5cff")
	aiSummaryGradientTo   = ui.Hex("#f07fb5")
	aiSummarySparkInk     = ui.Hex("#8a63ff")
)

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

func aiCopy(locale string) (tag, regenerate, regenerating, failed, retry, original, bilingual, translated, titleLabel string) {
	if localeIsChinese(locale) {
		return "AI 总结", "重新生成", "正在重新生成…", "总结生成失败", "重试", "原文", "双语", "译文", "翻译模式"
	}
	return "AI Summary", "Regenerate", "Regenerating…", "Summary failed", "Retry", "Original", "Bilingual", "Translation", "Translation mode"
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

// aiSummaryCard is the summary card between the headline and the body. It
// asks for the summary when first drawn (opening the article is the only
// trigger), shows skeleton lines while the request runs, renders the cached
// text once it arrives, and folds open with a spring height transition. The
// card is absent when no provider key is configured.
func (w *Window) aiSummaryCard(c *ui.Context, t mui.Tokens, kind, id, title, body string) ui.Element {
	if w.app == nil || !w.aiConfigured() || id == "" || strings.TrimSpace(body) == "" {
		return ui.Element{}
	}
	w.ensureAISummary(c, kind, id, title, body)
	e := w.aiSummaryFor(kind, id, title, body)
	if e == nil {
		return ui.Element{}
	}
	tag, regen, regenerating, failedLabel, retryLabel, _, _, _, _ := aiCopy(c.Locale())

	card := ui.Column(c.Key("ai-summary-card:"+kind+":"+id)).FillWidth().
		Radius(mui.RadiusNotice).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		Padding(mui.Space(3), mui.Space(3.5)).Gap(mui.Space(2)).
		Transition(ui.ElementTransition{Height: true, Animation: &ui.Snappy}).
		Role(ui.RoleGroup).Label(tag)

	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			sfsymbols.Symbol(c, "sparkles").Size(15).Color(aiSummarySparkInk).Element.Role(ui.RoleNone)
			badge := ui.Row(c.Key("ai-summary-badge")).Height(20).Padding(0, mui.Space(2)).
				Radius(10).Gradient(aiSummaryGradientFrom, aiSummaryGradientTo, 0).
				AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleNone)
			badge.Children(func() {
				ui.Text(c, tag).FontSize(11).FontWeight(700).TextColor(ui.RGBA(255, 255, 255, 0.98)).SingleLine()
			})
			ui.Spacer(c)
			switch {
			case e.loading:
				mui.Helper.Apply(ui.Text(c, regenerating)).TextColor(t.Muted).SingleLine()
			case e.text != "":
				btn := ui.ButtonBase(c.Key("ai-summary-regenerate")).Height(24).Padding(0, mui.Space(2)).
					Radius(mui.RadiusControl).Label(regen).Tooltip(regen).
					Background(t.Surface).Border(mui.Hairline, t.Border).TextColor(t.Muted).
					Cursor(ui.CursorPointer).Transition(mui.Fade).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				btn.Draw(func(p *ui.Painter, r ui.Rect) {
					if btn.Hovered() || btn.Pressed() {
						p.Fill(r, t.AccentSoft, mui.RadiusControl)
					}
				})
				btn.Children(func() {
					ui.Row(c).Gap(mui.Space(1)).AlignItems(ui.Center).Children(func() {
						sfsymbols.Symbol(c, "arrow.clockwise").Size(11).
							Color(t.Muted).Element.Role(ui.RoleNone)
						mui.Helper.Apply(ui.Text(c, regen)).TextColor(t.Muted).SingleLine()
					})
				})
				if btn.Clicked() {
					w.regenerateAISummary(kind, id, title, body)
				}
			default:
				if e.err != "" {
					btn := ui.ButtonBase(c.Key("ai-summary-retry")).Height(24).Padding(0, mui.Space(2)).
						Radius(mui.RadiusControl).Label(retryLabel).Tooltip(retryLabel).
						Background(t.Surface).Border(mui.Hairline, t.Border).TextColor(t.Accent).
						Cursor(ui.CursorPointer).Transition(mui.Fade).
						FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					btn.Children(func() {
						mui.Helper.Apply(ui.Text(c, retryLabel)).TextColor(t.Accent).SingleLine()
					})
					if btn.Clicked() {
						w.regenerateAISummary(kind, id, title, body)
					}
				}
			}
		})

		switch {
		case e.text != "":
			scaledReadingStyle(mui.Secondary, w.aiSummaryFontSize()).Apply(ui.Text(c, strings.TrimSpace(e.text))).
				TextColor(t.Text).Wrap()
			if e.loading {
				mui.Helper.Apply(ui.Text(c, regenerating)).TextColor(t.Muted).SingleLine()
			}
		case e.loading:
			for i, right := range []float32{48, 92, 24, 120} {
				bar := ui.Box(c.Key("ai-summary-skeleton:"+kind+":"+id+":"+itoa(i))).Height(9).
					FillWidth().Radius(5).Background(t.BorderSoft).Margin(0, right, 0, 0)
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, t.BorderSoft, 5)
				})
			}
		case e.err != "":
			mui.Helper.Apply(ui.Text(c, failedLabel+": "+e.err)).TextColor(t.Danger).Wrap()
		default:
			mui.Helper.Apply(ui.Text(c, failedLabel)).TextColor(t.Muted).SingleLine()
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

// aiModeControl is the reader header's translation switch: original only,
// bilingual (the default), or translation only. It only exists while a
// provider key is configured, so a reader without the assistant sees no dead
// control.
func (w *Window) aiModeControl(c *ui.Context, t mui.Tokens) ui.Element {
	if w.app == nil || !w.aiConfigured() {
		return ui.Element{}
	}
	_, _, _, _, _, original, bilingual, translated, title := aiCopy(c.Locale())
	modes := []aiTranslationMode{aiTranslateOff, aiTranslateBilingual, aiTranslateOnly}
	labels := []string{original, bilingual, translated}
	selected := 0
	for i, mode := range modes {
		if mode == w.aiMode {
			selected = i
		}
	}

	parts := ui.SegmentedBase(c.Key("ai-translate-mode"), &selected, len(modes))
	track := parts.Track.Height(settingsControlH).Shrink(0).Padding(settingsSegmentInset).Gap(settingsSegmentGap).
		Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		AlignItems(ui.Center).Label(title)
	track.Children(func() {
		for i := range modes {
			label := labels[i]
			segment := parts.Segment(i).Height(settingsSegmentH).Padding(0, settingsSegmentPadX).
				Radius(settingsSegmentRadius).Center().FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).
				Label(label).Tooltip(label)
			if i == selected {
				segment.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
				segment.Children(func() {
					mui.Secondary.Apply(ui.Text(c, label)).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
				})
				continue
			}
			segment.Background(t.SurfaceAlt)
			segment.Children(func() {
				mui.Secondary.Apply(ui.Text(c, label)).TextColor(t.Muted).SingleLine()
			})
		}
	})
	if track.Changed() && selected >= 0 && int(selected) < len(modes) {
		w.aiMode = modes[selected]
		w.invalidateMainWindow()
	}
	return track
}

// articleBlockWithTranslation wraps one rendered block with its cached
// translation: beneath the original in bilingual mode, instead of it in
// translation-only mode, and not at all in original-only mode. Code blocks,
// images and tables pass straight through.
func (w *Window) articleBlockWithTranslation(c *ui.Context, t mui.Tokens, key string, block core.ArticleBlock, scale mui.ArticleType, promptHash string, original func() ui.Element) ui.Element {
	text, ok := translatableBlockText(block)
	if !ok || w.aiMode == aiTranslateOff {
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
	if w.aiMode == aiTranslateOnly {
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
	if w.app == nil || !w.aiConfigured() || w.aiMode == aiTranslateOff {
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

// aiModeControlWidth measures the translation switch so the RSS reader header
// can decide whether it fits on the action row beside the text size control.
// Zero when the assistant is not configured and the control is not drawn.
func (w *Window) aiModeControlWidth(c *ui.Context) float32 {
	if w.app == nil || !w.aiConfigured() {
		return 0
	}
	_, _, _, _, _, original, bilingual, translated, _ := aiCopy(c.Locale())
	labels := []string{original, bilingual, translated}
	width := 2*mui.Hairline + 2*settingsSegmentInset + float32(len(labels)-1)*settingsSegmentGap
	for _, label := range labels {
		width += rssTextWidth(c, mui.Secondary, label) + 2*settingsSegmentPadX + 2*mui.Hairline
	}
	return width
}
