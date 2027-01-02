package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

type diagUIStrings struct {
	memSection     string
	memRSS         string
	memHeapAlloc   string
	memHeapSys     string
	memStack       string
	memSys         string
	memGC          string
	memRefresh     string
	logSection     string
	logHint        string
	logEmpty       string
	logCopy        string
	logClear       string
	logCopied      string
	logCopyFailed  string
	logCleared     string
	logCountFormat string
}

func diagCopy(locale string) diagUIStrings {
	if localeIsChinese(locale) {
		return diagUIStrings{
			memSection:     "内存占用（实时采样）",
			memRSS:         "进程 RSS",
			memHeapAlloc:   "堆已分配",
			memHeapSys:     "堆系统占用",
			memStack:       "栈占用",
			memSys:         "Go 运行时总占用",
			memGC:          "GC 次数",
			memRefresh:     "刷新",
			logSection:     "诊断与运行日志",
			logHint:        "仅记录模块、事件与数量，不包含 Cookie、密钥或正文，且仅保存在本机内存。",
			logEmpty:       "暂无运行日志。",
			logCopy:        "复制",
			logClear:       "清空",
			logCopied:      "已复制脱敏日志。",
			logCopyFailed:  "复制失败：",
			logCleared:     "已清空运行日志。",
			logCountFormat: "共 %d 条（最多保留 %d 条）",
		}
	}
	return diagUIStrings{
		memSection:     "Memory Usage (Live sample)",
		memRSS:         "Process RSS",
		memHeapAlloc:   "Heap alloc",
		memHeapSys:     "Heap sys",
		memStack:       "Stack in use",
		memSys:         "Go runtime sys",
		memGC:          "GC cycles",
		memRefresh:     "Refresh",
		logSection:     "Diagnostics & Runtime Log",
		logHint:        "Records only modules, events, and counts. No cookies, keys, or content. Memory-only on this Mac.",
		logEmpty:       "No diagnostic entries yet.",
		logCopy:        "Copy",
		logClear:       "Clear",
		logCopied:      "Copied sanitized log.",
		logCopyFailed:  "Copy failed: ",
		logCleared:     "Cleared runtime log.",
		logCountFormat: "%d entries (max %d)",
	}
}

var (
	diagMemMu         sync.Mutex
	diagLastSample    memorySnapshot
	diagLastSampledAt time.Time
)

func cachedOrSampleMemory(force bool) memorySnapshot {
	diagMemMu.Lock()
	defer diagMemMu.Unlock()
	if force || diagLastSampledAt.IsZero() || time.Since(diagLastSampledAt) >= 2*time.Second {
		diagLastSample = sampleProcessMemory()
		diagLastSampledAt = time.Now()
	}
	return diagLastSample
}

const holdConfirmDuration = 1500 * time.Millisecond

type holdButtonState struct {
	holding bool
	startAt time.Time
	fired   bool
}

var (
	holdBtnMu     sync.Mutex
	holdBtnStates = map[string]*holdButtonState{}
)

func getHoldState(key string) *holdButtonState {
	holdBtnMu.Lock()
	defer holdBtnMu.Unlock()
	st, ok := holdBtnStates[key]
	if !ok {
		st = &holdButtonState{}
		holdBtnStates[key] = st
	}
	return st
}

// holdConfirmButton draws a 1.5s hold-to-confirm destructive action button with
// a horizontal danger progress fill. Releasing early cancels the action.
func (w *Window) holdConfirmButton(c *ui.Context, t mui.Tokens, key, label string, enabled bool, onConfirm func()) {
	st := getHoldState(key)
	btn := ui.ButtonBase(c).Key(key).Height(settingsControlH).
		Padding(0, mui.Space(3)).Radius(mui.RadiusControl).
		Background(t.Surface).Border(mui.Hairline, t.Border).
		Label(label).TextColor(t.Text).Cursor(ui.CursorPointer)
	if !enabled {
		btn = btn.Disabled(true).TextColor(t.Faint)
		st.holding = false
		st.fired = false
	}
	var progress float32
	if enabled && btn.Pressed() {
		if !st.holding {
			st.holding = true
			st.startAt = time.Now()
			st.fired = false
		}
		elapsed := time.Since(st.startAt)
		if elapsed >= holdConfirmDuration {
			progress = 1
			if !st.fired {
				st.fired = true
				if onConfirm != nil {
					onConfirm()
				}
			}
		} else {
			progress = float32(elapsed) / float32(holdConfirmDuration)
			c.Invalidate()
		}
	} else {
		st.holding = false
		st.fired = false
	}
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if progress > 0 {
			fillW := r.W * progress
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, ui.RGBA(t.Danger.R, t.Danger.G, t.Danger.B, 0.24), mui.RadiusControl)
		}
	})
	btn.Children(func() {
		mui.Secondary.Apply(ui.Text(c, label)).TextColor(func() ui.Color {
			if !enabled {
				return t.Faint
			}
			return t.Text
		}()).SingleLine()
	})
}

// aboutDiagnostics renders the About pane's memory bar card and its redacted
// runtime log card, matching the prototype's progress rows and log box.
func (w *Window) aboutDiagnostics(c *ui.Context, t mui.Tokens) {
	words := diagCopy(settingsLocale(c))
	zh := localeIsChinese(settingsLocale(c))
	snap := cachedOrSampleMemory(false)
	peak := snap.RSSBytes
	for _, v := range []uint64{snap.HeapAlloc, snap.HeapSys} {
		if v > peak {
			peak = v
		}
	}
	frac := func(v uint64) float32 {
		if peak == 0 {
			return 0
		}
		return float32(v) / float32(peak)
	}

	w.settingsGroupCard(c, t, "about-memory", words.memSection, func() {
		w.settingsRowNode(c, t, "about-row-memory", true, func() {
			ui.Column(c).FillWidth().Padding(12, 14).Gap(10).Children(func() {
				settingsProgressRow(c, t, "about-mem-rss", words.memRSS, formatBytesMIB(snap.RSSBytes), frac(snap.RSSBytes))
				settingsProgressRow(c, t, "about-mem-alloc", words.memHeapAlloc, formatBytesMIB(snap.HeapAlloc), frac(snap.HeapAlloc))
				settingsProgressRow(c, t, "about-mem-sys", words.memHeapSys, formatBytesMIB(snap.HeapSys), frac(snap.HeapSys))
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Text(c, fmt.Sprintf("%s %s · %s %s · %s %d",
						words.memStack, formatBytesMIB(snap.StackInuse),
						words.memSys, formatBytesMIB(snap.Sys),
						words.memGC, snap.NumGC)).FontSize(11).TextColor(t.Muted).SingleLine().Shrink(1)
					w.settingsCompactButton(c, t, "settings-diag-mem-refresh", words.memRefresh, nil, settingsButtonSecondary, true, func() {
						cachedOrSampleMemory(true)
						w.refreshSettingsWindow()
					})
				})
			})
		})
	})

	entries := core.DefaultDiagLog.Entries()
	logText := core.DefaultDiagLog.FormatText()

	ui.Column(c.Key("about-log-section")).FillWidth().Shrink(0).Children(func() {
		ui.Row(c.Key("about-log-header")).FillWidth().Shrink(0).AlignItems(ui.Center).
			Justify(ui.SpaceBetween).Gap(8).Margin(0, 0, 6, 0).Children(func() {
			ui.Text(c, words.logSection).FontSize(11).FontWeight(int(mui.Semibold)).TextColor(t.Muted).SingleLine()
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				logCopiedAt := w.motionState().copyStart["settings-diag-log-copy"]
				logCopied := !logCopiedAt.IsZero() && c.Now().Sub(logCopiedAt) < mui.MotionCopyReset
				logCopyBtn := ui.ButtonBase(c.Key("settings-diag-log-copy")).Height(compactBtnH).Padding(0, compactBtnPadX).
					Radius(compactBtnRadius).Background(t.Surface).Border(mui.Hairline, t.Border).
					Cursor(ui.CursorPointer).Label(words.logCopy).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				if len(entries) == 0 {
					logCopyBtn.Disabled(true).Opacity(0.5)
				}
				logCopyBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if len(entries) > 0 && (logCopyBtn.Hovered() || logCopyBtn.Pressed()) {
						p.Fill(r, t.SurfaceHover, compactBtnRadius)
					}
				})
				logCopyBtn.Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						w.copySwapIcon(c, "settings-diag-log-copy", mui.IconCopy, t.Text, t.Success, 13, logCopied)
						ui.Text(c, words.logCopy).FontSize(12).FontWeight(int(mui.Medium)).TextColor(t.Text).SingleLine()
					})
				})
				if len(entries) > 0 && logCopyBtn.Clicked() {
					c.WriteClipboardThen(logText, func(err error) {
						if err != nil {
							w.toast(c, words.logCopyFailed+err.Error(), true)
							return
						}
						w.noteCopied("settings-diag-log-copy", c.Now())
						w.toast(c, words.logCopied, false)
						w.refreshSettingsWindow()
					})
				}
				w.holdConfirmButton(c, t, "settings-diag-log-clear", words.logClear, len(entries) > 0, func() {
					core.DefaultDiagLog.Clear()
					w.toast(c, words.logCleared, false)
					w.refreshSettingsWindow()
				})
			})
		})
		if len(entries) == 0 {
			empty := ui.Row(c.Key("settings-log-box")).FillWidth().Padding(12, 12).
				Radius(8).Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft)
			empty.Children(func() {
				ui.Text(c, words.logEmpty).FontSize(11.5).TextColor(t.Muted).SingleLine()
			})
		} else {
			const maxVisible = 8
			start := 0
			if len(entries) > maxVisible {
				start = len(entries) - maxVisible
			}
			lines := make([]string, 0, len(entries)-start)
			for i := len(entries) - 1; i >= start; i-- {
				lines = append(lines, entries[i].FormatLine())
			}
			w.settingsLogBox(c, t, lines)
		}
		ui.Text(c, words.logHint).FontSize(10.5).TextColor(t.Muted).Wrap().Margin(6, 2, 0, 2)
		if zh {
			// Count label stays visible in Chinese as in the original pane.
			ui.Text(c, fmt.Sprintf(words.logCountFormat, len(entries), core.DefaultDiagLogCapacity)).
				FontSize(10.5).TextColor(t.Muted).SingleLine().Margin(2, 2, 0, 2)
		}
	})
}
