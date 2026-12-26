package main

import (
	"fmt"
	"strings"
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
			memSection:     "内存占用",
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
		memSection:     "Memory Usage",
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

func (w *Window) diagnosticsSection(c *ui.Context, t mui.Tokens) {
	words := diagCopy(c.Locale())
	snap := cachedOrSampleMemory(false)

	w.settingsDivider(c, t)
	w.settingsSectionHeader(c, t, words.memSection)

	ui.Row(c).Gap(mui.Space(4)).AlignItems(ui.Center).Children(func() {
		mui.Secondary.Apply(ui.Text(c, fmt.Sprintf("%s: %s", words.memRSS, formatBytesMIB(snap.RSSBytes)))).TextColor(t.Text)
		mui.Secondary.Apply(ui.Text(c, fmt.Sprintf("%s: %s", words.memHeapAlloc, formatBytesMIB(snap.HeapAlloc)))).TextColor(t.Muted)
		mui.Secondary.Apply(ui.Text(c, fmt.Sprintf("%s: %s", words.memGC, fmt.Sprintf("%d", snap.NumGC)))).TextColor(t.Muted)
	})
	ui.Row(c).Gap(mui.Space(4)).AlignItems(ui.Center).Children(func() {
		mui.Secondary.Apply(ui.Text(c, fmt.Sprintf("%s: %s", words.memHeapSys, formatBytesMIB(snap.HeapSys)))).TextColor(t.Muted)
		mui.Secondary.Apply(ui.Text(c, fmt.Sprintf("%s: %s", words.memStack, formatBytesMIB(snap.StackInuse)))).TextColor(t.Muted)
		mui.Secondary.Apply(ui.Text(c, fmt.Sprintf("%s: %s", words.memSys, formatBytesMIB(snap.Sys)))).TextColor(t.Muted)
	})
	ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
		w.settingsButton(c, t, "settings-diag-mem-refresh", words.memRefresh, nil, settingsButtonSecondary, true, "", func() {
			cachedOrSampleMemory(true)
			w.refreshSettingsWindow()
		})
	})

	w.settingsDivider(c, t)
	w.settingsSectionHeader(c, t, words.logSection)
	w.settingsHelper(c, t, words.logHint, false)

	entries := core.DefaultDiagLog.Entries()
	logText := core.DefaultDiagLog.FormatText()

	ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
		w.settingsButton(c, t, "settings-diag-log-copy", words.logCopy, nil, settingsButtonSecondary, len(entries) > 0, "", func() {
			c.WriteClipboardThen(logText, func(err error) {
				if err != nil {
					w.toast(c, words.logCopyFailed+err.Error(), true)
					return
				}
				w.toast(c, words.logCopied, false)
			})
		})
		w.holdConfirmButton(c, t, "settings-diag-log-clear", words.logClear, len(entries) > 0, func() {
			core.DefaultDiagLog.Clear()
			w.toast(c, words.logCleared, false)
			w.refreshSettingsWindow()
		})
		w.settingsHelper(c, t, fmt.Sprintf(words.logCountFormat, len(entries), core.DefaultDiagLogCapacity), false)
	})

	if len(entries) == 0 {
		w.settingsHelper(c, t, words.logEmpty, false)
		return
	}

	const maxVisible = 12
	start := 0
	if len(entries) > maxVisible {
		start = len(entries) - maxVisible
	}
	lines := make([]string, 0, len(entries)-start)
	for i := len(entries) - 1; i >= start; i-- {
		lines = append(lines, entries[i].FormatLine())
	}
	mui.Secondary.Apply(ui.Text(c, strings.Join(lines, "\n"))).
		TextColor(t.Muted).
		MaxLines(maxVisible).
		Wrap()
}
