package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/simon/youtube-reader/core"
	mui "github.com/simon/youtube-reader/ui"
)

//go:embed mygo.json
var embeddedAppManifest []byte

func appManifestVersion() string {
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(embeddedAppManifest, &manifest); err == nil {
		if v := strings.TrimSpace(manifest.Version); v != "" {
			return v
		}
	}
	return "dev"
}

// The Settings window takes its geometry from the agreed design (board A4,
// 4.6, and the gap table's row E): a separate 520 x 540 window with a 52 pt
// title bar that macOS's window controls sit in, a 40 pt pane toolbar under
// it, and a scrollable form body of a 140 pt label column beside a control
// column. The board draws 460 pt tall, before the General pane carried a
// language row; the 80 pt more show that row and every row under it without
// scrolling. Minimize and zoom stay in the title bar, dimmed, because the
// window's size is fixed; only the close button acts.
//
// The fixed lengths below are the board's own measurements, named once. Every
// colour, radius, spacing step, focus ring, and transition comes from the T0
// token layer in ui/theme.go and ui/typography.go.
const (
	settingsWindowWidth   float32 = 740
	settingsWindowHeight  float32 = 560
	settingsSidebarWidth  float32 = 186
	settingsHeadH         float32 = 46
	settingsTitleBarH     float32 = 52
	settingsPaneBarH      float32 = 40
	settingsPaneInset     float32 = 16
	settingsLabelColumn   float32 = 140
	settingsControlH      float32 = 28
	settingsAPIKeyWidth   float32 = 240
	settingsAIKeyWidth    float32 = 204
	settingsPopupWidth    float32 = 160
	settingsSegmentH      float32 = 22
	settingsStepperValue  float32 = 40
	settingsFontSizeValue float32 = 56
	settingsStepperStep   float32 = 26
	settingsGlyph         float32 = 16

	// The Reading pane's controls: the font trigger and the fixed parts of its
	// searchable font dialog.
	settingsFontTriggerWidth float32 = 240
	settingsFontDialogWidth  float32 = 380
	settingsFontListHeight   float32 = 220

	// The rest of the board's control geometry. These are the native
	// controls' own metrics (board B1), not spacing between blocks, so they
	// are named here rather than derived from the layout ladder: a
	// segmented control's 2 pt inset and 9 pt segment padding, its 22 pt
	// segment, the 32 x 18 switch, and the 6 pt glyph gap.
	settingsSegmentInset  float32 = 2
	settingsSegmentGap    float32 = 2
	settingsSegmentPadX   float32 = 9
	settingsSegmentRadius float32 = 4
	settingsSwitchWidth   float32 = 32
	settingsSwitchHeight  float32 = 18
	settingsSwitchRadius  float32 = 9
	settingsGlyphGap      float32 = 6
)

// The four glyphs the shared icon set does not have yet: the API key's
// reveal eye and its struck-through twin, and the stepper's minus and plus.
// They follow the set's 24 pt box, 1.5 pt stroke, and round joins.
var (
	settingsIconEye    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z"/><circle cx="12" cy="12" r="3"/></svg>`))
	settingsIconEyeOff = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10.6 5.7A9.6 9.6 0 0 1 12 5.5c6 0 9.5 6.5 9.5 6.5a17 17 0 0 1-2.7 3.6"/><path d="M6.3 7.7A17 17 0 0 0 2.5 12S6 18.5 12 18.5a9.4 9.4 0 0 0 4-1"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/><path d="m3 3 18 18"/></svg>`))
	settingsIconMinus  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/></svg>`))
	settingsIconPlus   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>`))
)

// settingsPane is one of the window's seven panes.
type settingsPane int

const (
	settingsGeneral settingsPane = iota
	settingsAppearance
	settingsAPI
	settingsReading
	settingsBackups
	settingsNotifications
	settingsAbout
)

var settingsPaneNames = [...]string{"General", "Appearance", "AI & API", "Reading", "Backups", "Notifications", "About"}

// title is the pane's name, which the window title follows.
func (p settingsPane) title() string {
	if int(p) < 0 || int(p) >= len(settingsPaneNames) {
		return settingsPaneNames[settingsGeneral]
	}
	return settingsPaneNames[p]
}

// titleIn is the pane's name in the reader's language, for the window title
// and the pane bar. The stored name stays the English one in name().
func (p settingsPane) titleIn(locale string) string {
	if localeIsChinese(locale) {
		switch p {
		case settingsAppearance:
			return "外观"
		case settingsAPI:
			return "AI 与接口"
		case settingsReading:
			return "阅读排版"
		case settingsBackups:
			return "备份与同步"
		case settingsNotifications:
			return "通知"
		case settingsAbout:
			return "关于与诊断"
		default:
			return "通用"
		}
	}
	return p.title()
}

// name is the pane's name as settings.json keeps it.
func (p settingsPane) name() string { return p.title() }

// settingsPaneFromName restores the pane shown last time, General for a name
// this build does not know.
func settingsPaneFromName(name string) settingsPane {
	if name == "AI" {
		// Older builds stored the AI pane under this name before API
		// credentials from every source lived together.
		return settingsAPI
	}
	for i, candidate := range settingsPaneNames {
		if candidate == name {
			return settingsPane(i)
		}
	}
	return settingsGeneral
}

// settingsWindow is the standalone Settings window's view state. MyGo owns the
// native window; this keeps the pane and the field state that belongs to the
// window rather than to the model.
type settingsWindow struct {
	win *mygo.Window
	// pane is the pane shown, restored from the last session on open.
	pane settingsPane
	// focusNav moves keyboard focus to the active sidebar tab after an arrow switch.
	focusNav bool
	// revealAPIKey shows the API key in its field. It is never persisted.
	revealAPIKey bool
	// revealAIKeys remembers which AI provider keys are shown in clear. It is
	// never persisted.
	revealAIKeys map[core.AIProviderID]bool
	// fontPickerOpen drives the Reading pane's font dialog; fontQuery is its
	// search text and fontPick the row waiting for "Use font". None persist.
	fontPickerOpen bool
	fontQuery      string
	fontPick       string
	// firefoxHealthState holds the last in-session loopback receiver check
	// result shown in the Reading pane ("", "checking", "ok", "error").
	firefoxHealthState string
	firefoxHealthErr   string
	// aiModels holds each AI provider's fetched model catalog for this window;
	// aiKeyFocused remembers which key fields held the focus last frame so a
	// blurred field fetches at once, and aiModelTimers debounces a fetch while
	// a key is typed. None of it is persisted.
	aiModels      map[core.AIProviderID]aiModelState
	aiKeyFocused  map[core.AIProviderID]bool
	aiModelTimers map[core.AIProviderID]*time.Timer
}

// aiModelState is one provider's model catalog as the Settings window shows
// it. fetching marks a request in flight; loaded marks a request for key that
// finished, successfully when errText is empty.
type aiModelState struct {
	key      string
	fetching bool
	loaded   bool
	models   []string
	errText  string
}

// aiModelDebounce waits for typing in a provider's key field to settle before
// fetching its model list, so a typed or pasted key makes one request. Tests
// shorten it so the fetch runs at once.
var aiModelDebounce = 350 * time.Millisecond

// refreshChoices are the refresh intervals the popup offers, in minutes. Zero
// is Manual: the app never refreshes on its own, while Refresh still does.
var refreshChoices = []struct {
	minutes int
	label   string
}{
	{0, "Manual"},
	{5, "5 min"},
	{15, "15 min"},
	{30, "30 min"},
	{60, "60 min"},
}

// defaultRefreshMinutes is the interval a new install gets.
const defaultRefreshMinutes = 15

func refreshChoiceLabel(minutes int) string {
	if minutes <= 0 {
		return refreshChoices[0].label
	}
	for _, choice := range refreshChoices {
		if choice.minutes == minutes {
			return choice.label
		}
	}
	return fmt.Sprintf("%d min", minutes)
}

// refreshChoiceLabelIn is refreshChoiceLabel in the reader's language.
func refreshChoiceLabelIn(locale string, minutes int) string {
	if localeIsChinese(locale) {
		if minutes <= 0 {
			return "手动"
		}
		return fmt.Sprintf("%d 分钟", minutes)
	}
	return refreshChoiceLabel(minutes)
}

// refreshChoicesForIn is refreshChoicesFor in the reader's language.
func refreshChoicesForIn(locale string, minutes int) []settingsChoice {
	if !localeIsChinese(locale) {
		return refreshChoicesFor(minutes)
	}
	choices := make([]settingsChoice, 0, len(refreshChoices)+1)
	for _, choice := range refreshChoices {
		label := refreshChoiceLabelIn(locale, choice.minutes)
		choices = append(choices, settingsChoice{value: label, label: label})
	}
	if minutes <= 0 {
		return choices
	}
	for _, choice := range refreshChoices {
		if choice.minutes == minutes {
			return choices
		}
	}
	legacy := settingsChoice{value: refreshChoiceLabelIn(locale, minutes), label: refreshChoiceLabelIn(locale, minutes)}
	at := len(choices)
	for i, choice := range refreshChoices {
		if choice.minutes > minutes {
			at = i
			break
		}
	}
	choices = append(choices, settingsChoice{})
	copy(choices[at+1:], choices[at:])
	choices[at] = legacy
	return choices
}

// refreshChoiceMinutesIn is refreshChoiceMinutes in the reader's language; a
// label from either language parses to its minutes.
func refreshChoiceMinutesIn(locale, label string) int {
	if localeIsChinese(locale) {
		if label == "手动" {
			return 0
		}
		var minutes int
		if _, err := fmt.Sscanf(label, "%d", &minutes); err == nil && minutes > 0 {
			return minutes
		}
		return defaultRefreshMinutes
	}
	return refreshChoiceMinutes(label)
}

// refreshChoicesFor lists the board's five intervals plus any other stored
// interval, so a value from an older build stays visible and selectable.
func refreshChoicesFor(minutes int) []settingsChoice {
	choices := make([]settingsChoice, 0, len(refreshChoices)+1)
	for _, choice := range refreshChoices {
		choices = append(choices, settingsChoice{value: choice.label, label: choice.label})
	}
	if minutes <= 0 {
		return choices
	}
	for _, choice := range refreshChoices {
		if choice.minutes == minutes {
			return choices
		}
	}
	legacy := settingsChoice{value: refreshChoiceLabel(minutes), label: refreshChoiceLabel(minutes)}
	at := len(choices)
	for i, choice := range refreshChoices {
		if choice.minutes > minutes {
			at = i
			break
		}
	}
	choices = append(choices, settingsChoice{})
	copy(choices[at+1:], choices[at:])
	choices[at] = legacy
	return choices
}

func refreshChoiceMinutes(label string) int {
	for _, choice := range refreshChoices {
		if choice.label == label {
			return choice.minutes
		}
	}
	var minutes int
	if _, err := fmt.Sscanf(label, "%d min", &minutes); err == nil && minutes > 0 {
		return minutes
	}
	return defaultRefreshMinutes
}

// languageSystem is the General pane's option that follows the system's
// languages.
const languageSystem = "System"

// languageChoices are the options of the General pane's language popup: the
// system's languages, then each language the app is written in, named in
// itself as a language menu names it.
func languageChoices() []settingsChoice {
	choices := []settingsChoice{{value: languageSystem, label: languageSystem}}
	for _, tag := range appLanguages {
		name := i18n.Autonym(tag)
		choices = append(choices, settingsChoice{value: name, label: name})
	}
	return choices
}

// languageChoiceLocale returns the tag SetLocale takes for a language option;
// "" follows the system's languages.
func languageChoiceLocale(label string) string {
	if label == languageSystem {
		return ""
	}
	for _, tag := range appLanguages {
		if i18n.Autonym(tag) == label {
			return tag
		}
	}
	return ""
}

// languageChoiceLabel is the option the language popup shows for a chosen
// language: the system's while the app follows it, else the language named in
// itself. A saved language this build does not ship shows as the system's,
// which choosing it forgets.
func languageChoiceLabel(chosen string) string {
	for _, tag := range appLanguages {
		if tag == chosen {
			return i18n.Autonym(tag)
		}
	}
	return languageSystem
}

// settingsWords are the Settings window's rows and labels in the reader's
// language. The Notifications pane's own copy already follows the language
// through its helpers; the General, Backups and API panes take these.
type settingsWords struct {
	apiKey, apiKeyTooltip, revealAPIKey, hideAPIKey, invalidAPIKey, apiKeyHelper string
	refreshInterval, refreshManualHelper                                         string
	showShorts, gridColumns, gridColumnsHelper                                   string
	language, languageHelper                                                     string
	backgroundHelper                                                             string
	helperWhileInterval, helperInstalledManual, helperChooseInterval             string
	installHelper, uninstallHelper, helperInstalled, helperNotInstalled          string
	subscriptions, importOPML, subscriptionsHelper                               string
	backupFile, choose, chooseBackupFile, favoritesBackup                        string
	exportFavorites, restoreFavorites                                            string
	lastExportNever                                                              string
	syncFile, chooseSyncFile, syncHelper, forceTakeOver, takeOverFailed          string
	syncTakenOver                                                                string
	eraseFavorites, eraseHelper                                                  string
	eraseTitle, eraseMessageFmt, eraseDetail, cancel, erase                      string
	eraseFailed, favoritesErased                                                 string
	decrease, increase, settingsPanes                                            string
	importOPMLTitle, importFailed, importedChannels                              string
	restoreFavoritesTitle, favoritesBackupFilter, restoreFailed                  string
	noNewerFavorites, restoredFmt                                                string
	notificationsDenied, openSystemSettings, helperPrefix                        string
	aiProvider, aiProviderHelper, aiActiveBadge                                  string
	aiKeyHelper, aiKeyMissing, revealAIKey, hideAIKey                            string
	aiModel, aiModelDefaultFmt, aiModelsLoading, aiModelsErrorFmt                string
	aiModelsEmpty, aiModelsRetry, aiModelsNeedKey                                string
	readingFont, readingFontDefault, readingFontChoose, readingFontReset         string
	readingFontHelper, readingFontPreview, readingFontSample                     string
	readingFontDialogTitle, readingFontSearch, readingFontCancel, readingFontUse string
	readingFontNoMatches, readingFontNote                                        string
	textSizes, bodyTextSize, summaryTextSize, translationTextSize                string
	translationDisplay, translationDisplayBilingual, translationDisplayOnly      string
	translationDisplayHelper                                                     string
	firefoxExtSection, firefoxExtBadge, firefoxExtSummary                        string
	firefoxExtStep1, firefoxExtStep2, firefoxExtStep3                            string
	firefoxExtReveal, firefoxExtCopyPath, firefoxExtCheckReceiver                string
	firefoxExtPathCopied, firefoxExtRevealFailed                                 string
	firefoxExtHealthChecking, firefoxExtHealthOK, firefoxExtHealthErrFmt         string
	appearanceThemeMode, appearanceSystem, appearanceLight, appearanceDark       string
	appearancePalette, appearanceStyle, appearanceReadingTheme                   string
	appearanceRail, appearanceRailFollow, appearanceRailHelper                   string
	appearanceMotion, appearanceReduceMotion, appearanceReduceMotionHelper       string
	appearanceLocalHelper, appearanceReset                                       string
	aboutTagline, aboutRuntime, aboutPlatform, aboutLibrary                      string
	aboutLibraryChannelOne, aboutLibraryChannelsFmt                              string
	aboutLibraryFeedOne, aboutLibraryFeedsFmt                                    string
	aboutLibraryReadLaterOne, aboutLibraryReadLaterFmt                           string
}

// settingsCopy returns the Settings window's words in locale.
func settingsCopy(locale string) settingsWords {
	if localeIsChinese(locale) {
		return settingsWords{
			apiKey: "API 密钥", apiKeyTooltip: "YouTube Data API v3 密钥", revealAPIKey: "显示 API 密钥", hideAPIKey: "隐藏 API 密钥",
			invalidAPIKey: "这不是 YouTube Data API 密钥。", apiKeyHelper: "仅保存在这台 Mac 上，不会同步。",
			refreshInterval: "刷新间隔", refreshManualHelper: "仅在点按「刷新」时刷新。",
			showShorts: "显示 Shorts", gridColumns: "网格列数", gridColumnsHelper: "%d 到 %d 列",
			language: "语言", languageHelper: "「跟随系统」使用这台 Mac 的语言；系统语言不是中文或英文时显示英文。",
			backgroundHelper:      "后台助手",
			helperWhileInterval:   "应用关闭时仍刷新订阅。会安装一个登录项，可随时移除。",
			helperInstalledManual: "设置间隔时安装。手动模式不运行后台助手。",
			helperChooseInterval:  "在上方选择刷新间隔，应用关闭时后台助手会运行。",
			installHelper:         "安装助手…", uninstallHelper: "卸载助手…", helperInstalled: "已安装", helperNotInstalled: "未安装",
			subscriptions: "订阅", importOPML: "导入 OPML…", subscriptionsHelper: "频道与分组按 ID 合并。",
			backupFile: "备份文件", choose: "选择…", chooseBackupFile: "选择备份文件", favoritesBackup: "收藏备份",
			exportFavorites: "导出收藏…", restoreFavorites: "恢复收藏…",
			lastExportNever: "上次导出：从未",
			syncFile:        "同步文件", chooseSyncFile: "选择同步文件", syncHelper: "一个与 Syncthing 共享的 JSON 文件。仅含分组、已读与收藏。",
			forceTakeOver: "强制接管同步", takeOverFailed: "接管失败：", syncTakenOver: "同步锁已接管",
			eraseFavorites: "清除本地收藏…", eraseHelper: "移除这台 Mac 上的全部收藏。此处无法撤销。",
			eraseTitle: "清除本地收藏？", eraseMessageFmt: "清除这台 Mac 上的全部 %d 个收藏？",
			eraseDetail: "此处无法撤销。其他设备上仍保留这些收藏的，同步时可能会带回来。",
			cancel:      "取消", erase: "清除", eraseFailed: "清除失败：", favoritesErased: "收藏已清除",
			decrease: "减少", increase: "增加", settingsPanes: "设置面板",
			importOPMLTitle: "导入 OPML", importFailed: "导入失败：", importedChannels: "频道已导入",
			restoreFavoritesTitle: "恢复收藏", favoritesBackupFilter: "收藏备份",
			restoreFailed: "恢复失败：", noNewerFavorites: "没有更新的收藏可恢复", restoredFmt: "已恢复 %d 个收藏",
			notificationsDenied: "已在系统设置中关闭 folio 的通知。", openSystemSettings: "打开系统设置…", helperPrefix: "助手：",
			aiProvider: "当前 AI 来源", aiProviderHelper: "所有 AI 请求都发往选中的来源。", aiActiveBadge: "使用中",
			aiKeyHelper: "仅保存在这台 Mac 上，不会同步或写入日志。", aiKeyMissing: "尚未填写 API 密钥。",
			revealAIKey: "显示 AI 密钥", hideAIKey: "隐藏 AI 密钥",
			aiModel: "模型", aiModelDefaultFmt: "默认（%s）", aiModelsLoading: "正在获取可用模型…",
			aiModelsErrorFmt: "获取模型失败：%s", aiModelsEmpty: "该服务商未返回可用模型。", aiModelsRetry: "重试",
			aiModelsNeedKey: "填写 API 密钥后可选模型。",
			readingFont:     "阅读字体", readingFontDefault: "默认（Geist + 中文回落）",
			readingFontChoose: "选择字体…", readingFontReset: "恢复默认",
			readingFontHelper:      "默认用 Geist 显示英文；中文优先霞鹜文楷、更纱黑体，都没装时用系统字体。",
			readingFontPreview:     "预览",
			readingFontSample:      "The quiet reader keeps a small, careful shelf of things worth returning to.\n中文会先找霞鹜文楷，再找更纱黑体，最后才用系统自带的字体。",
			readingFontDialogTitle: "选择阅读字体", readingFontSearch: "搜索字体",
			readingFontCancel: "取消", readingFontUse: "使用此字体",
			readingFontNoMatches: "没有匹配的字体",
			readingFontNote:      "只影响 RSS 与稍后读的阅读正文；界面与代码字体保持不变。",
			textSizes:            "字号",
			bodyTextSize:         "正文字号",
			summaryTextSize:      "总结字号",
			translationTextSize:  "翻译字号",
			translationDisplay:   "翻译显示偏好", translationDisplayBilingual: "双语显示", translationDisplayOnly: "仅显示译文",
			translationDisplayHelper: "工具栏里的翻译开关点亮时按此偏好显示，熄灭时显示原文。",
			firefoxExtSection:        "Firefox 稍后读扩展",
			firefoxExtBadge:          "v" + firefoxExtensionVersion + " · 已签名",
			firefoxExtSummary:        "安装包已随应用内嵌，脱离源码目录也能一键定位到已签名的 .xpi 文件。",
			firefoxExtStep1:          "1. 点击下方「在 Finder 中定位」，找到已签名的 .xpi 安装包。",
			firefoxExtStep2:          "2. 把 .xpi 文件拖入标准 Firefox 窗口（或在 about:addons 齿轮菜单选择「从文件安装附加组件」）。",
			firefoxExtStep3:          "3. 安装后点击工具栏图标，即可把当前网页保存到稍后读。",
			firefoxExtReveal:         "在 Finder 中定位",
			firefoxExtCopyPath:       "复制路径",
			firefoxExtCheckReceiver:  "检测本机接收端",
			firefoxExtPathCopied:     "已复制扩展路径",
			firefoxExtRevealFailed:   "定位扩展失败：",
			firefoxExtHealthChecking: "正在检测本机接收端…",
			firefoxExtHealthOK:       "接收端运行正常（127.0.0.1:17832）",
			firefoxExtHealthErrFmt:   "接收端未响应：%s",
			appearanceThemeMode:      "主题模式",
			appearanceSystem:         "跟随系统",
			appearanceLight:          "浅色",
			appearanceDark:           "深色",
			appearancePalette:        "色板",
			appearanceStyle:          "色彩风格",
			appearanceReadingTheme:   "阅读主题",
			appearanceRail:           "导航轨",
			appearanceRailFollow:     "跟随主题色板",
			appearanceRailHelper:     "开启后，左侧窄导航轨采用所选色板与风格。",
			appearanceMotion:         "动效",
			appearanceReduceMotion:   "减少动效",
			appearanceReduceMotionHelper: "瞬时切换位移与滑动过渡，仅保留柔和颜色变化。",
			appearanceLocalHelper:    "外观偏好仅保存在这台 Mac 上，不会同步。",
			appearanceReset:          "恢复默认",
			aboutTagline:             "克制、本地优先的个人订阅阅读器。",
			aboutRuntime:             "运行环境",
			aboutPlatform:            "平台架构",
			aboutLibrary:             "本地资料库",
			aboutLibraryChannelOne:   "1 个频道",
			aboutLibraryChannelsFmt:  "%d 个频道",
			aboutLibraryFeedOne:      "1 个订阅源",
			aboutLibraryFeedsFmt:     "%d 个订阅源",
			aboutLibraryReadLaterOne: "1 篇稍后读",
			aboutLibraryReadLaterFmt: "%d 篇稍后读",
		}
	}
	return settingsWords{
		apiKey: "API key", apiKeyTooltip: "YouTube Data API v3 key", revealAPIKey: "Reveal API key", hideAPIKey: "Hide API key",
		invalidAPIKey: "That is not a YouTube Data API key.", apiKeyHelper: "Stored on this Mac only. Never synced.",
		refreshInterval: "Refresh interval", refreshManualHelper: "Refreshes only when you choose Refresh.",
		showShorts: "Show Shorts", gridColumns: "Grid columns", gridColumnsHelper: "%d to %d columns",
		language: "Language", languageHelper: "System follows this Mac's language. A system asking for neither language reads English.",
		backgroundHelper:      "Background helper",
		helperWhileInterval:   "Refreshes subscriptions while the app is closed. Installs a login item you can remove at any time.",
		helperInstalledManual: "Installed while an interval was set. Manual runs no background helper.",
		helperChooseInterval:  "Choose a refresh interval above to run the helper while the app is closed.",
		installHelper:         "Install helper…", uninstallHelper: "Uninstall helper…", helperInstalled: "Installed", helperNotInstalled: "Not installed",
		subscriptions: "Subscriptions", importOPML: "Import OPML…", subscriptionsHelper: "Channels and groups merge by ID.",
		backupFile: "Backup file", choose: "Choose…", chooseBackupFile: "Choose backup file", favoritesBackup: "Favorites backup",
		exportFavorites: "Export favorites…", restoreFavorites: "Restore favorites…",
		lastExportNever: "Last export: Never",
		syncFile:        "Sync file", chooseSyncFile: "Choose sync file", syncHelper: "One JSON file shared with Syncthing. Groups, reads and favorites only.",
		forceTakeOver: "Force take over sync", takeOverFailed: "Take over failed: ", syncTakenOver: "Sync lock taken over",
		eraseFavorites: "Erase local favorites…", eraseHelper: "Removes every favorite from this Mac. Cannot be undone here.",
		eraseTitle: "Erase local favorites?", eraseMessageFmt: "Erase all %d %s from this Mac?",
		eraseDetail: "This cannot be undone here. Other devices that still hold these favorites can bring them back when they sync.",
		cancel:      "Cancel", erase: "Erase", eraseFailed: "Erase failed: ", favoritesErased: "Favorites erased",
		decrease: "Decrease", increase: "Increase", settingsPanes: "Settings panes",
		importOPMLTitle: "Import OPML", importFailed: "Import failed: ", importedChannels: "Imported channels",
		restoreFavoritesTitle: "Restore favorites", favoritesBackupFilter: "Favorites backup",
		restoreFailed: "Restore failed: ", noNewerFavorites: "No newer favorites to restore", restoredFmt: "Restored %d favorite%s",
		notificationsDenied: "Notifications are turned off for folio in System Settings.", openSystemSettings: "Open System Settings…", helperPrefix: "Helper: ",
		aiProvider: "Active AI provider", aiProviderHelper: "Every AI request goes to the selected source.", aiActiveBadge: "Active",
		aiKeyHelper: "Stored on this Mac only. Never synced or logged.", aiKeyMissing: "No API key saved yet.",
		revealAIKey: "Reveal AI key", hideAIKey: "Hide AI key",
		aiModel: "Model", aiModelDefaultFmt: "Default (%s)", aiModelsLoading: "Fetching available models…",
		aiModelsErrorFmt: "Could not fetch models: %s", aiModelsEmpty: "This provider returned no models.", aiModelsRetry: "Retry",
		aiModelsNeedKey: "Add an API key to choose a model.",
		readingFont:     "Reading font", readingFontDefault: "Default (Geist + Chinese fallback)",
		readingFontChoose: "Choose font…", readingFontReset: "Reset to default",
		readingFontHelper:      "Uses Geist for English; Chinese prefers LXGW WenKai, then Sarasa UI SC, falling back to the system font.",
		readingFontPreview:     "Preview",
		readingFontSample:      "The quiet reader keeps a small, careful shelf of things worth returning to.\n中文会先找霞鹜文楷，再找更纱黑体，最后才用系统自带的字体。",
		readingFontDialogTitle: "Choose reading font", readingFontSearch: "Search fonts",
		readingFontCancel: "Cancel", readingFontUse: "Use font",
		readingFontNoMatches: "No matching fonts",
		readingFontNote:      "Applies to RSS and Read Later reading text only; interface and code fonts stay unchanged.",
		textSizes:            "Text sizes",
		bodyTextSize:         "Body text size",
		summaryTextSize:      "Summary size",
		translationTextSize:  "Translation size",
		translationDisplay:   "Translation display", translationDisplayBilingual: "Bilingual", translationDisplayOnly: "Translated only",
		translationDisplayHelper: "When the toolbar translate icon is on, articles follow this preference; when off, they show the original text.",
		firefoxExtSection:        "Firefox Read Later Extension",
		firefoxExtBadge:          "v" + firefoxExtensionVersion + " · Mozilla signed",
		firefoxExtSummary:        "The signed .xpi package is bundled inside folio, so you can reveal it even outside the source repo.",
		firefoxExtStep1:          "1. Click Reveal in Finder below to locate the signed .xpi package.",
		firefoxExtStep2:          "2. Drag the .xpi into a standard Firefox window (or use about:addons → gear → Install Add-on From File).",
		firefoxExtStep3:          "3. Click the toolbar icon to send the current page straight to Read Later.",
		firefoxExtReveal:         "Reveal in Finder",
		firefoxExtCopyPath:       "Copy path",
		firefoxExtCheckReceiver:  "Check receiver",
		firefoxExtPathCopied:     "Extension path copied",
		firefoxExtRevealFailed:   "Could not reveal extension: ",
		firefoxExtHealthChecking: "Checking local receiver…",
		firefoxExtHealthOK:       "Receiver ready (127.0.0.1:17832)",
		firefoxExtHealthErrFmt:   "Receiver unavailable: %s",
		appearanceThemeMode:      "Theme mode",
		appearanceSystem:         "System",
		appearanceLight:          "Light",
		appearanceDark:           "Dark",
		appearancePalette:        "Palette",
		appearanceStyle:          "Color style",
		appearanceReadingTheme:   "Reading theme",
		appearanceRail:           "Navigation rail",
		appearanceRailFollow:     "Follow theme palette",
		appearanceRailHelper:     "Uses the selected palette and style on the left navigation rail.",
		appearanceMotion:         "Motion",
		appearanceReduceMotion:   "Reduce motion",
		appearanceReduceMotionHelper: "Snaps spatial movement and sliding transitions while keeping color fades gentle.",
		appearanceLocalHelper:    "Stored on this Mac only. Never synced.",
		appearanceReset:          "Reset defaults",
		aboutTagline:             "A calm, local-first personal subscription reader.",
		aboutRuntime:             "Runtime",
		aboutPlatform:            "Platform",
		aboutLibrary:             "Local library",
		aboutLibraryChannelOne:   "1 channel",
		aboutLibraryChannelsFmt:  "%d channels",
		aboutLibraryFeedOne:      "1 feed",
		aboutLibraryFeedsFmt:     "%d feeds",
		aboutLibraryReadLaterOne: "1 Read Later item",
		aboutLibraryReadLaterFmt: "%d Read Later items",
	}
}

// chosenLanguage and setLanguage are MyGo's language choice: the language the
// reader picked in Settings, "" while the app follows the system's, and the
// way to pick another, which MyGo shows at once and keeps for the next launch.
// Tests replace them to drive the popup without starting an app.
var (
	// ChosenLocale waits for the main thread, which a window rendered outside
	// a running app, as the tests render it, never reaches: there is no
	// chosen language there anyway.
	chosenLanguage = func() string {
		if !mygo.App.IsReady() {
			return ""
		}
		return mygo.App.ChosenLocale()
	}
	setLanguage = mygo.App.SetLocale
)

// settingsWindowOptions is the board's settings window: 520 x 540 and fixed,
// which is why minimize and zoom stay in the title bar dimmed and only the
// close button acts. MyGo draws the controls over the view, so the view draws
// the 52 pt title bar itself.
func settingsWindowOptions(pane settingsPane, view func(*ui.Context)) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:             pane.titleIn(effectiveLocale()),
		Width:             int(settingsWindowWidth),
		Height:            int(settingsWindowHeight),
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		TitleBarStyle:     mygo.TitleBarHiddenInset,
		Content:           ui.View(view),
	}
}

// newSettingsWindow creates the standalone window. Tests replace it to watch
// which window the entry points ask for.
var newSettingsWindow = mygo.NewWindow

// openSettingsWindow shows the Settings window, creating it on first use and
// restoring the pane shown last time. It runs on the main thread: from the App
// menu's Settings…, the overflow menu, and the empty state's button.
func (w *Window) openSettingsWindow() {
	if win := w.settingsWindow.win; win != nil && !win.IsDestroyed() {
		win.Show()
		win.Focus()
		return
	}
	// A closed window's state is gone: a new one starts from the pane shown
	// last time, which the close saved.
	pane := settingsPaneFromName(w.app.settingsSnapshot().LastSettingsPane)
	w.settingsWindow = settingsWindow{pane: pane}
	win := newSettingsWindow(settingsWindowOptions(pane, w.settingsView))
	if win == nil {
		return
	}
	w.settingsWindow.win = win
	w.prefetchAIModels()
	win.OnClosed(func() {
		// A window that is no longer the current one was already replaced.
		if w.settingsWindow.win != win {
			return
		}
		w.stopAIModelTimers()
		w.settingsWindow = settingsWindow{}
	})
}

func (w *Window) closeSettingsWindow() {
	if win := w.settingsWindow.win; win != nil {
		win.Close()
	}
}

// setSettingsPane switches panes from the window's pane toolbar and keeps the
// choice for the next open.
func (w *Window) setSettingsPane(pane settingsPane) {
	if w.settingsWindow.pane == pane {
		return
	}
	w.settingsWindow.pane = pane
	if win := w.settingsWindow.win; win != nil {
		win.SetTitle(pane.titleIn(effectiveLocale()))
		win.Invalidate()
	}
	w.saveSettings(func(s *core.Settings) bool {
		if s.LastSettingsPane == pane.name() {
			return false
		}
		s.LastSettingsPane = pane.name()
		return true
	})
}

// refreshSettingsWindow repaints an open Settings window after a change made
// outside it, as a picker, an export, or a refused notification.
func (w *Window) refreshSettingsWindow() {
	if win := w.settingsWindow.win; win != nil {
		win.Invalidate()
	}
}

// prefetchAIModels starts a model fetch for every provider that has a key, as
// the Settings window opens, so the selectors list the saved model's provider
// without the reader touching a field.
func (w *Window) prefetchAIModels() {
	settings := w.app.settingsSnapshot().AI
	for _, provider := range []core.AIProviderID{core.AIProviderOpenCodeGo, core.AIProviderDeepSeek} {
		if key := settings.APIKeyFor(provider); key != "" {
			w.startAIModelFetch(provider, key, false)
		}
	}
}

// scheduleAIModelFetch debounces a model fetch after a key edit; an emptied
// key forgets the catalog so the selector asks for a key again.
func (w *Window) scheduleAIModelFetch(provider core.AIProviderID, key string) {
	key = strings.TrimSpace(key)
	if key == "" {
		w.clearAIModelState(provider)
		return
	}
	w.aiModelMu.Lock()
	if w.settingsWindow.aiModelTimers == nil {
		w.settingsWindow.aiModelTimers = map[core.AIProviderID]*time.Timer{}
	}
	if t := w.settingsWindow.aiModelTimers[provider]; t != nil {
		t.Stop()
	}
	w.settingsWindow.aiModelTimers[provider] = time.AfterFunc(aiModelDebounce, func() {
		w.startAIModelFetch(provider, key, false)
	})
	w.aiModelMu.Unlock()
}

// clearAIModelState forgets a provider's catalog, as when its key is erased.
func (w *Window) clearAIModelState(provider core.AIProviderID) {
	w.aiModelMu.Lock()
	if t := w.settingsWindow.aiModelTimers[provider]; t != nil {
		t.Stop()
		delete(w.settingsWindow.aiModelTimers, provider)
	}
	delete(w.settingsWindow.aiModels, provider)
	w.aiModelMu.Unlock()
}

// stopAIModelTimers cancels pending debounced fetches when the window closes.
func (w *Window) stopAIModelTimers() {
	w.aiModelMu.Lock()
	for provider, t := range w.settingsWindow.aiModelTimers {
		t.Stop()
		delete(w.settingsWindow.aiModelTimers, provider)
	}
	w.aiModelMu.Unlock()
}

// aiModelState returns provider's catalog state for the current frame.
func (w *Window) aiModelState(provider core.AIProviderID) aiModelState {
	w.aiModelMu.Lock()
	defer w.aiModelMu.Unlock()
	return w.settingsWindow.aiModels[provider]
}

// startAIModelFetch asks provider for its model list off the frame and keeps
// the answer for the selector. force retries a list already loaded, as the
// Retry button does; an answer for a key that has since changed is dropped.
func (w *Window) startAIModelFetch(provider core.AIProviderID, key string, force bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}
	w.aiModelMu.Lock()
	if w.settingsWindow.aiModels == nil {
		w.settingsWindow.aiModels = map[core.AIProviderID]aiModelState{}
	}
	cur, ok := w.settingsWindow.aiModels[provider]
	if ok && cur.key == key && (cur.fetching || (!force && cur.loaded && cur.errText == "")) {
		w.aiModelMu.Unlock()
		return
	}
	w.settingsWindow.aiModels[provider] = aiModelState{key: key, fetching: true}
	w.aiModelMu.Unlock()
	w.refreshSettingsWindow()

	client := w.aiClientForWork()
	settings := w.app.settingsSnapshot().AI
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := client.ListModels(ctx, settings, provider)
		w.aiModelMu.Lock()
		if latest, ok := w.settingsWindow.aiModels[provider]; ok && latest.key == key && latest.fetching {
			state := aiModelState{key: key, loaded: true}
			if err != nil {
				state.errText = aiModelErrorText(err)
			} else {
				state.models = models
			}
			w.settingsWindow.aiModels[provider] = state
		}
		w.aiModelMu.Unlock()
		w.refreshSettingsWindow()
	}()
}

// aiModelErrorText trims a fetch error to the selector's two helper lines.
func aiModelErrorText(err error) string {
	text := strings.TrimSpace(err.Error())
	if runes := []rune(text); len(runes) > 160 {
		text = string(runes[:160]) + "…"
	}
	return text
}

// saveSettings applies a change made in the Settings window. Both windows
// show several of the same values, so both repaint when one changed, and the
// menu bar item follows because the setup and paused states read settings.
func (w *Window) saveSettings(fn func(*core.Settings) bool) {
	changed, _ := w.app.updateSettings(fn)
	w.settingsChanged()
	if changed {
		w.invalidateMainWindow()
		w.refreshSettingsWindow()
	}
}

// settingsChanged rebuilds the menu bar item after a settings write, so the
// item and its popover never report different states.
func (w *Window) settingsChanged() {
	w.syncRefreshMenu()
	if w.status == nil {
		return
	}
	w.status.refresh()
	w.status.invalidate()
}

// invalidateMainWindow repaints the main window after a change to the data it
// shows, as an import, an erase, or a new notification consent.
func (w *Window) invalidateMainWindow() {
	if w.window != nil {
		w.window.Invalidate()
	}
}

// settingsView draws the window's content. It is also what the tests render,
func settingsPaneSymbol(p settingsPane) string {
	switch p {
	case settingsAppearance:
		return "paintpalette"
	case settingsAPI:
		return "key"
	case settingsReading:
		return "textformat"
	case settingsBackups:
		return "externaldrive"
	case settingsNotifications:
		return "bell"
	case settingsAbout:
		return "info.circle"
	default:
		return "slider.horizontal.3"
	}
}

// so it never touches the native window.
func (w *Window) settingsView(c *ui.Context) {
	t := c.Theme()
	settings := w.app.settingsSnapshot()
	dark := mui.ResolveThemeDark(settings.ThemeMode, t.Dark)
	tokens := mui.NewTokensForPalette(t, dark, settings.PaletteID, settings.SchemeStyle)
	themed := *t
	themed.Dark = dark
	themed.Background = tokens.App
	themed.Surface = tokens.Surface
	themed.Border = tokens.Border
	themed.Text = tokens.Text
	themed.TextMuted = tokens.Muted
	themed.Accent = tokens.Accent
	themed.AccentText = tokens.AccentText
	themed.Focus = tokens.Focus
	c.OnWindowShortcut(0, ui.KeyEscape, w.closeSettingsWindow)
	locale := c.Locale()
	zh := localeIsChinese(locale)
	ui.Themed(c, &themed).Fill().Background(tokens.App).Children(func() {
		ui.Row(c.Key("settings-sheet")).Fill().Background(tokens.App).AlignItems(ui.Stretch).Children(func() {
			// Left 186pt navigation sidebar matching .set-sidebar
			sidebar := ui.Column(c.Key("settings-sidebar")).Width(settingsSidebarWidth).Shrink(0).FillHeight().
				Background(tokens.Sidebar).Padding(12, 10).Gap(3)
			sidebar.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X + r.W - mui.Hairline, Y: r.Y, W: mui.Hairline, H: r.H}, tokens.Border, 0)
			})
			sidebar.Children(func() {
				// Top clearance row for macOS traffic lights + Settings title
				ui.Row(c.Key("settings-tl-row")).Height(28).FillWidth().Shrink(0).
					Padding(2, 4, 12, 4).AlignItems(ui.Center).Justify(ui.End).DragWindow().
					Children(func() {
						label := "Settings"
						if zh {
							label = "设置"
						}
						ui.Text(c, label).FontSize(11).FontWeight(int(mui.Semibold)).TextColor(tokens.Muted).SingleLine()
					})
				// 7 navigation items matching .set-nav-btn
				nav := ui.Column(c.Key("settings-panes")).FillWidth().Gap(3).
					Role(ui.RoleTabList).Label(settingsCopy(locale).settingsPanes).FocusGroup(ui.Vertical)
				nav.OnShortcut(0, ui.KeyDown, func() {
					next := (int(w.settingsWindow.pane) + 1) % len(settingsPaneNames)
					w.setSettingsPane(settingsPane(next))
					w.settingsWindow.focusNav = true
					c.Invalidate()
				})
				nav.OnShortcut(0, ui.KeyUp, func() {
					prev := (int(w.settingsWindow.pane) - 1 + len(settingsPaneNames)) % len(settingsPaneNames)
					w.setSettingsPane(settingsPane(prev))
					w.settingsWindow.focusNav = true
					c.Invalidate()
				})
				nav.Children(func() {
					for i := range settingsPaneNames {
						p := settingsPane(i)
						active := p == w.settingsWindow.pane
						name := p.titleIn(locale)
						btn := ui.ButtonBase(c).Key("settings-nav-"+p.name()).
							Height(30).FillWidth().Padding(0, 10).Radius(7).
							Cursor(ui.CursorPointer).Role(ui.RoleTab).AccessSelected(active).Label(name).
							FocusRingColor(tokens.Focus).FocusRingOffset(mui.FocusRingGap)
						if active {
							btn.AutoFocus()
							if w.settingsWindow.focusNav {
								btn.Focus()
								w.settingsWindow.focusNav = false
							}
							btn.Background(tokens.Surface).Border(mui.Hairline, tokens.BorderSoft)
						} else if btn.Hovered() {
							btn.Background(tokens.SurfaceHover)
						}
						btn.Children(func() {
							ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
								iconColor := tokens.Muted
								textColor := tokens.Muted
								if active {
									iconColor = tokens.Accent
									textColor = tokens.Text
								}
								sfsymbols.Symbol(c, settingsPaneSymbol(p)).Size(15).Color(iconColor).Element.Role(ui.RoleNone)
								ui.Text(c, name).FontSize(12.5).FontWeight(int(mui.Medium)).TextColor(textColor).SingleLine()
							})
						})
						if btn.Clicked() {
							w.setSettingsPane(p)
						}
					}
				})
			})
			// Right main column matching .set-main
			ui.Column(c.Key("settings-main")).Grow(1).MinWidth(0).FillHeight().Background(tokens.App).Children(func() {
				// 46pt header matching .set-head
				head := ui.Row(c.Key("settings-head")).Height(settingsHeadH).Shrink(0).FillWidth().
					Padding(0, 18).AlignItems(ui.Center).Background(tokens.App).DragWindow()
				head.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, tokens.BorderSoft, 0)
				})
				head.Children(func() {
					ui.Text(c, w.settingsWindow.pane.titleIn(locale)).FontSize(14).FontWeight(int(mui.Semibold)).TextColor(tokens.Text).SingleLine()
					ui.Spacer(c)
				})
				ui.Scroll(c.Key("settings-scroll")).Grow(1).MinHeight(0).Children(func() {
					ui.Column(c).FillWidth().Padding(16, 20, 24, 20).Gap(16).Children(func() {
						switch w.settingsWindow.pane {
						case settingsAppearance:
							w.appearancePane(c, tokens, settings)
						case settingsBackups:
							w.backupsPane(c, tokens, settings)
						case settingsNotifications:
							w.notificationsPane(c, tokens, settings)
						case settingsAPI:
							w.apiPane(c, tokens, settings)
						case settingsReading:
							w.readingPane(c, tokens, settings)
						case settingsAbout:
							w.aboutPane(c, tokens, settings)
						default:
							w.generalPane(c, tokens, settings)
						}
					})
				})
			})
		})
		w.fontPickerDialog(c, tokens)
	})
}

// settingsTitleBar draws the 52 pt bar under the window controls: the active
// pane's name, centred on the window, on the app surface. It drags the window
// as the system title bar it replaces does.
func (w *Window) settingsTitleBar(c *ui.Context, t mui.Tokens) {
	bar := ui.Row(c).Height(settingsTitleBarH).Shrink(0).FillWidth().Background(t.App).DragWindow()
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	bar.Children(func() {
		ui.Box(c).Grow(1)
		mui.ToolbarTitle.Apply(ui.Text(c, w.settingsWindow.pane.titleIn(c.Locale()))).TextColor(t.Text).SingleLine()
		ui.Box(c).Grow(1)
	})
}

// settingsPaneBar draws the pane toolbar: the one segmented control that
// switches panes. It is not customisable and always shows the active pane.
func (w *Window) settingsPaneBar(c *ui.Context, t mui.Tokens) {
	bar := ui.Row(c).Height(settingsPaneBarH).Shrink(0).FillWidth().AlignItems(ui.Center).Padding(0, settingsPaneInset).Background(t.App)
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - mui.Hairline, W: r.W, H: mui.Hairline}, t.BorderSoft, 0)
	})
	bar.Children(func() {
		selected := int(w.settingsWindow.pane)
		parts := ui.SegmentedBase(c.Key("settings-panes"), &selected, len(settingsPaneNames))
		// The pane toolbar takes the keyboard as the window opens, as the
		// first control of a settings window does: Tab starts at the top of
		// the visual order and the arrows switch panes straight away.
		track := parts.Track.Height(settingsControlH).Shrink(0).Padding(settingsSegmentInset).Gap(settingsSegmentGap).
			Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
			AlignItems(ui.Center).Label(settingsCopy(c.Locale()).settingsPanes)
		track.Children(func() {
			for i := range settingsPaneNames {
				name := settingsPane(i).titleIn(c.Locale())
				segment := parts.Segment(i).Height(settingsSegmentH).Padding(0, settingsSegmentPadX).
					Radius(settingsSegmentRadius).Center().FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				if i == int(w.settingsWindow.pane) {
					segment.AutoFocus()
					segment.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
					segment.Children(func() {
						mui.Secondary.Apply(ui.Text(c, name)).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
					})
					continue
				}
				segment.Background(t.SurfaceAlt)
				segment.Children(func() {
					mui.Secondary.Apply(ui.Text(c, name)).TextColor(t.Muted).SingleLine()
				})
			}
		})
		if track.Changed() {
			w.setSettingsPane(settingsPane(selected))
		}
	})
}

// settingsRow is one label-and-control row of a form: the 140 pt label column,
// its first line on the control's centre, and the control column beside it.
// The control column holds the row's control and, under it, its helpers.
func (w *Window) settingsRow(c *ui.Context, t mui.Tokens, label string, control func()) {
	ui.Row(c).AlignItems(ui.Start).Gap(mui.Space(3)).Children(func() {
		ui.Box(c).Width(settingsLabelColumn).Shrink(0).Height(settingsControlH).AlignItems(ui.Start).Justify(ui.Center).Children(func() {
			mui.Control.Apply(ui.Text(c, label)).TextColor(t.Text).SingleLine()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(mui.Space(1)).Children(control)
	})
}

// settingsHelper is the 11 pt line under a control; in Danger it is the
// field's validation message.
func (w *Window) settingsHelper(c *ui.Context, t mui.Tokens, text string, isError bool) {
	color := t.Muted
	if isError {
		color = t.Danger
	}
	mui.Helper.Apply(ui.Text(c, text)).TextColor(color).MaxLines(2).Wrap()
}

// settingsSectionHeader titles a group inside a pane.
func (w *Window) settingsSectionHeader(c *ui.Context, t mui.Tokens, text string) {
	mui.SectionHeader.Apply(ui.Text(c, text)).TextColor(t.Text).SingleLine()
}

// settingsDivider is the 1 pt rule between groups, as wide as the form.
func (w *Window) settingsDivider(c *ui.Context, t mui.Tokens) {
	ui.Box(c).Height(mui.Hairline).FillWidth().Background(t.BorderSoft).MarginY(mui.Space(1))
}

// readingFontChoices lists the installed system families offered in the
// Reading pane. Tests replace it so the picker's search and selection do not
// depend on the fonts installed on the test machine.
var readingFontChoices = mui.ReadingFontChoices

// fontDisplayLabel is the Reading font row's current value: the default label
// while nothing is chosen, otherwise the chosen family name.
func fontDisplayLabel(selected string, words settingsWords) string {
	if strings.TrimSpace(selected) == "" {
		return words.readingFontDefault
	}
	return strings.TrimSpace(selected)
}

// readingPane holds the reading font choice, its preview, and the explanation
// of what the choice affects. The choice stays in local settings and never
// touches the sync file.
func (w *Window) readingPane(c *ui.Context, t mui.Tokens, settings core.Settings) {
	words := settingsCopy(c.Locale())
	selected := strings.TrimSpace(settings.ReadingFont)
	label := fontDisplayLabel(selected, words)
	family := mui.ReadingFontFamily(selected)

	w.settingsRow(c, t, words.readingFont, func() {
		trigger := ui.ButtonBase(c.Key("settings-font-select")).Width(settingsFontTriggerWidth).Height(settingsControlH).
			PaddingX(mui.Space(2)).Justify(ui.SpaceBetween).AlignItems(ui.Center).Label(label).
			Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap).Cursor(ui.CursorPointer)
		trigger.Children(func() {
			mui.Control.Apply(ui.Text(c, label)).TextColor(t.Text).SingleLine().Shrink(1)
			ui.Icon(c, mui.IconChevronDown).Size(12, 12).TextColor(t.Muted)
		})
		trigger.Draw(func(p *ui.Painter, r ui.Rect) {
			if face, ok := buttonPressFace(trigger, t); ok {
				p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, face, mui.RadiusControl)
			}
		})
		if trigger.Clicked() {
			w.openFontPicker(selected)
		}
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsButton(c, t, "settings-font-choose", words.readingFontChoose, nil, settingsButtonSecondary, true, "", func() {
				w.openFontPicker(selected)
			})
			w.settingsButton(c, t, "settings-font-reset", words.readingFontReset, nil, settingsButtonSecondary, selected != "", "", func() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.ReadingFont == "" {
						return false
					}
					s.ReadingFont = ""
					return true
				})
			})
		})
		w.settingsHelper(c, t, words.readingFontHelper, false)
	})

	w.settingsDivider(c, t)
	w.settingsSectionHeader(c, t, words.textSizes)
	bodySize := int(mui.NormalizeArticleSize(settings.RSSReadingFontSize))
	w.settingsRow(c, t, words.bodyTextSize, func() {
		w.settingsFontSizeStepper(c, t, "settings-body-font-size", words.bodyTextSize, bodySize,
			int(mui.ArticleSizes[0]), int(mui.ArticleSizes[len(mui.ArticleSizes)-1]), 2, func(next int) {
				w.saveSettings(func(s *core.Settings) bool {
					value := float32(next)
					if s.RSSReadingFontSize == value {
						return false
					}
					s.RSSReadingFontSize = value
					return true
				})
			})
	})
	summarySize := normalizedAISummaryFontSize(settings.AISummaryFontSize)
	w.settingsRow(c, t, words.summaryTextSize, func() {
		w.settingsFontSizeStepper(c, t, "settings-summary-font-size", words.summaryTextSize, summarySize,
			minAISummaryFontSize, maxAISummaryFontSize, 1, func(next int) {
				w.saveSettings(func(s *core.Settings) bool {
					value := float32(next)
					if s.AISummaryFontSize == value {
						return false
					}
					s.AISummaryFontSize = value
					return true
				})
			})
	})
	translationSize := normalizedAITranslationFontSize(settings.AITranslationFontSize)
	w.settingsRow(c, t, words.translationTextSize, func() {
		w.settingsFontSizeStepper(c, t, "settings-translation-font-size", words.translationTextSize, translationSize,
			minAITranslationFontSize, maxAITranslationFontSize, 1, func(next int) {
				w.saveSettings(func(s *core.Settings) bool {
					value := float32(next)
					if s.AITranslationFontSize == value {
						return false
					}
					s.AITranslationFontSize = value
					return true
				})
			})
	})

	w.settingsDivider(c, t)
	ui.Column(c).Key("settings-font-preview").FillWidth().Border(mui.Hairline, t.BorderSoft).
		Radius(mui.RadiusNotice).Background(t.Surface).Padding(mui.Space(3)).Gap(mui.Space(1)).Children(func() {
		mui.Secondary.Apply(ui.Text(c, words.readingFontPreview)).FontWeight(int(mui.Semibold)).TextColor(t.Muted).SingleLine()
		preview := mui.TextStyle{Family: family, Size: 13, LineHeight: 21, Weight: mui.Regular}
		preview.Apply(ui.Text(c, words.readingFontSample)).TextColor(t.Text).Wrap().FillWidth()
	})
	w.settingsHelper(c, t, words.readingFontNote, false)

	w.settingsDivider(c, t)
	modes := []string{core.TranslationDisplayBilingual, core.TranslationDisplayTranslatedOnly}
	modeLabels := []string{words.translationDisplayBilingual, words.translationDisplayOnly}
	modeSelected := 0
	if settings.AI.TranslationOnly() {
		modeSelected = 1
	}
	w.settingsRow(c, t, words.translationDisplay, func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			parts := ui.SegmentedBase(c.Key("settings-translation-display"), &modeSelected, len(modes))
			track := parts.Track.Height(settingsControlH).Shrink(0).Padding(settingsSegmentInset).Gap(settingsSegmentGap).
				Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
				AlignItems(ui.Center).Label(words.translationDisplay)
			track.Children(func() {
				for i, modeLabel := range modeLabels {
					segment := parts.Segment(i).Height(settingsSegmentH).Padding(0, settingsSegmentPadX).
						Radius(settingsSegmentRadius).Center().FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
					if i == modeSelected {
						segment.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
						segment.Children(func() {
							mui.Secondary.Apply(ui.Text(c, modeLabel)).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
						})
						continue
					}
					segment.Background(t.SurfaceAlt)
					segment.Children(func() {
						mui.Secondary.Apply(ui.Text(c, modeLabel)).TextColor(t.Muted).SingleLine()
					})
				}
			})
			if track.Changed() && modeSelected >= 0 && modeSelected < len(modes) {
				next := modes[modeSelected]
				w.saveSettings(func(s *core.Settings) bool {
					if s.AI.TranslationDisplay == next {
						return false
					}
					s.AI.TranslationDisplay = next
					return true
				})
				w.invalidateMainWindow()
			}
		})
		w.settingsHelper(c, t, words.translationDisplayHelper, false)
	})

	w.settingsDivider(c, t)
	w.settingsSectionHeader(c, t, words.firefoxExtSection)
	w.firefoxExtensionCard(c, t, words)
}

func (w *Window) firefoxExtensionCard(c *ui.Context, t mui.Tokens, words settingsWords) {
	card := ui.Column(c.Key("settings-firefox-ext-card")).FillWidth().
		Padding(mui.Space(3)).Gap(mui.Space(2)).
		Radius(mui.RadiusNotice).Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			mui.Control.Apply(ui.Text(c, firefoxExtensionFileName)).TextColor(t.Text).SingleLine().Shrink(1)
			badge := ui.Row(c).Padding(2, 6).Radius(4).Background(t.Success.Alpha(0.14)).Shrink(0)
			badge.Children(func() {
				ui.Text(c, words.firefoxExtBadge).FontSize(11).TextColor(t.Success).SingleLine()
			})
		})
		mui.Secondary.Apply(ui.Text(c, words.firefoxExtSummary)).TextColor(t.Muted).Wrap()
		ui.Column(c).FillWidth().Gap(mui.Space(0.75)).Children(func() {
			for _, step := range []string{words.firefoxExtStep1, words.firefoxExtStep2, words.firefoxExtStep3} {
				mui.Helper.Apply(ui.Text(c, step)).TextColor(t.Muted).Wrap()
			}
		})
		ui.Row(c).FillWidth().Gap(mui.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
			w.settingsButton(c, t, "settings-firefox-reveal", words.firefoxExtReveal, nil, settingsButtonSecondary, true, "", func() {
				path, err := ensureFirefoxExtensionFile(firefoxExtensionAppDir())
				if err != nil {
					w.toast(c, words.firefoxExtRevealFailed+err.Error(), true)
					return
				}
				if err := firefoxExtensionRevealFunc(path); err != nil {
					w.toast(c, words.firefoxExtRevealFailed+err.Error(), true)
				}
			})
			w.settingsButton(c, t, "settings-firefox-copy-path", words.firefoxExtCopyPath, nil, settingsButtonSecondary, true, "", func() {
				path, err := ensureFirefoxExtensionFile(firefoxExtensionAppDir())
				if err != nil {
					w.toast(c, words.firefoxExtRevealFailed+err.Error(), true)
					return
				}
				c.WriteClipboardThen(path, func(copyErr error) {
					if copyErr != nil {
						w.toast(c, words.firefoxExtRevealFailed+copyErr.Error(), true)
						return
					}
					w.toast(c, words.firefoxExtPathCopied, false)
				})
			})
			w.settingsButton(c, t, "settings-firefox-health", words.firefoxExtCheckReceiver, nil, settingsButtonSecondary,
				w.settingsWindow.firefoxHealthState != "checking", "", func() {
					w.startFirefoxReceiverHealthCheck()
				})
		})
		switch w.settingsWindow.firefoxHealthState {
		case "checking":
			ui.Row(c.Key("settings-firefox-health-status")).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(11, 11).TextColor(t.Muted)
				mui.Helper.Apply(ui.Text(c, words.firefoxExtHealthChecking)).TextColor(t.Muted).SingleLine()
			})
		case "ok":
			ui.Row(c.Key("settings-firefox-health-status")).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Success)
				mui.Helper.Apply(ui.Text(c, words.firefoxExtHealthOK)).TextColor(t.Success).SingleLine()
			})
		case "error":
			msg := fmt.Sprintf(words.firefoxExtHealthErrFmt, w.settingsWindow.firefoxHealthErr)
			ui.Row(c.Key("settings-firefox-health-status")).Gap(mui.Space(1.5)).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(t.Danger)
				mui.Helper.Apply(ui.Text(c, msg)).TextColor(t.Danger).Wrap()
			})
		}
	})
}

// openFontPicker opens the searchable font dialog with the saved family chosen.
func (w *Window) openFontPicker(selected string) {
	w.settingsWindow.fontPickerOpen = true
	w.settingsWindow.fontQuery = ""
	w.settingsWindow.fontPick = strings.TrimSpace(selected)
	w.refreshSettingsWindow()
}

// applyFontPicker saves the row chosen in the dialog and closes it. Choosing
// the default row clears the local setting so the built-in chain leads again.
func (w *Window) applyFontPicker() {
	pick := strings.TrimSpace(w.settingsWindow.fontPick)
	w.settingsWindow.fontPickerOpen = false
	w.saveSettings(func(s *core.Settings) bool {
		if s.ReadingFont == pick {
			return false
		}
		s.ReadingFont = pick
		return true
	})
}

// fontPickerDialog builds the searchable font chooser above the Settings
// window. The list shows the default chain first, then installed system
// families matching the query, and keeps the saved family visible even when
// it is no longer installed so the reader can switch away from it.
func (w *Window) fontPickerDialog(c *ui.Context, t mui.Tokens) {
	if !w.settingsWindow.fontPickerOpen {
		return
	}
	words := settingsCopy(c.Locale())
	ui.DialogBase(c, &w.settingsWindow.fontPickerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(t.ModalScrim)
		panel.Width(settingsFontDialogWidth).Padding(mui.Space(4)).Gap(mui.Space(2)).
			Radius(mui.RadiusWindow).Background(t.Surface).Border(mui.Hairline, t.Border).
			Shadow(0, mui.ElevationModalOffsetY, mui.ElevationModalBlur, mui.ElevationModalSpread, t.ModalShadow).
			Role(ui.RoleDialog).Label(words.readingFontDialogTitle)

		mui.SectionHeader.Apply(ui.Text(c, words.readingFontDialogTitle)).TextColor(t.Text).SingleLine()
		field := ui.TextInput(c.Key("settings-font-search"), &w.settingsWindow.fontQuery).
			FillWidth().Height(settingsControlH).PaddingX(mui.Space(2)).
			Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
			TextColor(t.Text).Label(words.readingFontSearch).Placeholder(words.readingFontSearch).PlaceholderColor(t.Muted).AutoFocus().
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		mui.Control.Apply(field)

		query := strings.ToLower(strings.TrimSpace(w.settingsWindow.fontQuery))
		matches := func(name string) bool {
			return query == "" || strings.Contains(strings.ToLower(name), query)
		}
		choices := make([]settingsChoice, 0, 16)
		if matches(words.readingFontDefault) {
			choices = append(choices, settingsChoice{value: "", label: words.readingFontDefault})
		}
		seen := map[string]bool{}
		for _, name := range readingFontChoices() {
			name = strings.TrimSpace(name)
			if name == "" || seen[name] || !matches(name) {
				continue
			}
			seen[name] = true
			choices = append(choices, settingsChoice{value: name, label: name})
		}
		if pick := strings.TrimSpace(w.settingsWindow.fontPick); pick != "" && !seen[pick] && matches(pick) {
			choices = append(choices, settingsChoice{value: pick, label: pick})
		}

		if len(choices) == 0 {
			mui.Secondary.Apply(ui.Text(c, words.readingFontNoMatches)).TextColor(t.Muted).SingleLine()
		} else {
			ui.Scroll(c).Height(settingsFontListHeight).Shrink(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					for i, choice := range choices {
						choice := choice
						row := ui.ButtonBase(c.Key(fmt.Sprintf("settings-font-option-%d", i))).
							Height(settingsControlH).FillWidth().PaddingX(settingsSegmentPadX).
							Radius(mui.RadiusControl).Justify(ui.Start).AlignItems(ui.Center).
							Label(choice.label).Cursor(ui.CursorPointer)
						switch {
						case choice.value == w.settingsWindow.fontPick:
							row.Background(t.AccentSoft)
						case row.Hovered():
							row.Background(t.SurfaceAlt)
						}
						row.Children(func() {
							color := t.Text
							if choice.value == w.settingsWindow.fontPick {
								color = t.Accent
							}
							mui.Control.Apply(ui.Text(c, choice.label)).TextColor(color).SingleLine()
						})
						if row.Clicked() {
							w.settingsWindow.fontPick = choice.value
						}
					}
				})
			})
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsButton(c, t, "settings-font-cancel", words.readingFontCancel, nil, settingsButtonSecondary, true, "", func() {
				w.settingsWindow.fontPickerOpen = false
				w.refreshSettingsWindow()
			})
			w.settingsButton(c, t, "settings-font-use", words.readingFontUse, nil, settingsButtonSecondary, true, "", w.applyFontPicker)
		})
	})
}

// generalPane holds the refresh schedule, the grid, the language, the
// background helper, and the subscription import, as the board's A4 General
// pane draws it. Every API credential lives in the API pane.
func (w *Window) generalPane(c *ui.Context, t mui.Tokens, settings core.Settings) {
	words := settingsCopy(c.Locale())
	language := chosenLanguage()

	w.settingsRow(c, t, words.refreshInterval, func() {
		selected := refreshChoiceLabelIn(c.Locale(), settings.RefreshMinutes)
		popup := w.settingsPopup(c, t, "settings-refresh-interval", settingsPopupWidth, refreshChoicesForIn(c.Locale(), settings.RefreshMinutes), &selected)
		if popup.Changed() {
			minutes := refreshChoiceMinutesIn(c.Locale(), selected)
			changed := false
			w.saveSettings(func(s *core.Settings) bool {
				if s.RefreshMinutes == minutes {
					return false
				}
				s.RefreshMinutes = minutes
				changed = true
				return true
			})
			if changed {
				// An installed helper schedules the interval its login item was
				// written with. Manual has no background helper at all.
				switch {
				case !helperInstalled():
				case minutes <= 0:
					if err := uninstallHelper(); err != nil {
						w.toast(c, words.helperPrefix+err.Error(), true)
					}
					w.refreshSettingsWindow()
				default:
					if err := installHelper(minutes); err != nil {
						w.toast(c, words.helperPrefix+err.Error(), true)
					}
				}
			}
		}
		if settings.RefreshMinutes <= 0 {
			w.settingsHelper(c, t, words.refreshManualHelper, false)
		}
	})

	showShorts := settings.ShowShorts
	w.settingsRow(c, t, words.showShorts, func() {
		ui.Row(c).Height(settingsControlH).AlignItems(ui.Center).Children(func() {
			if w.settingsSwitch(c, t, "settings-show-shorts", &showShorts, words.showShorts).Changed() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.ShowShorts == showShorts {
						return false
					}
					s.ShowShorts = showShorts
					return true
				})
			}
		})
	})

	columns := settings.MaxGridColumns
	if columns < minMaxGridColumns || columns > maxMaxGridColumns {
		columns = defaultMaxGridColumns
	}
	w.settingsRow(c, t, words.gridColumns, func() {
		ui.Row(c).Height(settingsControlH).AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			w.settingsStepper(c, t, "settings-grid-columns", columns, minMaxGridColumns, maxMaxGridColumns, func(next int) {
				w.saveSettings(func(s *core.Settings) bool {
					if s.MaxGridColumns == next {
						return false
					}
					s.MaxGridColumns = next
					return true
				})
			})
			w.settingsHelper(c, t, fmt.Sprintf(words.gridColumnsHelper, minMaxGridColumns, maxMaxGridColumns), false)
		})
	})

	w.settingsRow(c, t, words.language, func() {
		selected := languageChoiceLabel(language)
		popup := w.settingsPopup(c, t, "settings-language", settingsPopupWidth, languageChoices(), &selected)
		if popup.Changed() {
			if tag := languageChoiceLocale(selected); tag != language {
				setLanguage(tag)
			}
		}
		w.settingsHelper(c, t, words.languageHelper, false)
	})

	w.settingsDivider(c, t)

	w.settingsSectionHeader(c, t, words.backgroundHelper)
	installed := helperInstalled()
	switch {
	case settings.RefreshMinutes > 0:
		mui.Secondary.Apply(ui.Text(c, words.helperWhileInterval)).
			TextColor(t.Muted).MaxLines(2).Wrap()
	case installed:
		mui.Secondary.Apply(ui.Text(c, words.helperInstalledManual)).
			TextColor(t.Muted).MaxLines(2).Wrap()
	default:
		mui.Secondary.Apply(ui.Text(c, words.helperChooseInterval)).
			TextColor(t.Muted).MaxLines(2).Wrap()
	}
	if installed || settings.RefreshMinutes > 0 {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			label := words.installHelper
			if installed {
				label = words.uninstallHelper
			}
			w.settingsButton(c, t, "settings-helper", label, nil, settingsButtonSecondary, true, "", func() {
				var err error
				if installed {
					err = uninstallHelper()
				} else {
					err = installHelper(settings.RefreshMinutes)
				}
				if err != nil {
					w.toast(c, "Helper: "+err.Error(), true)
					return
				}
				w.refreshSettingsWindow()
				w.invalidateMainWindow()
			})
			status := words.helperNotInstalled
			if installed {
				status = words.helperInstalled
			}
			w.settingsHelper(c, t, status, false)
		})
	}

	w.settingsRow(c, t, words.subscriptions, func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsButton(c, t, "settings-import-opml", words.importOPML, nil, settingsButtonSecondary, true, "", func() {
				w.importOPML(c)
			})
			w.settingsHelper(c, t, words.subscriptionsHelper, false)
		})
	})
}

func normalizedThemeMode(mode string) string {
	switch mode {
	case "light", "dark":
		return mode
	default:
		return "system"
	}
}

func normalizedPaletteID(id string) string {
	return mui.PaletteByID(id).ID
}

func normalizedSchemeStyleID(id string) string {
	return mui.SchemeStyleByID(id).ID
}

func normalizedReadingThemeID(id string) string {
	return mui.ReadingThemeByID(id).ID
}

func appearanceIsDefault(s core.Settings) bool {
	return normalizedThemeMode(s.ThemeMode) == "system" &&
		normalizedPaletteID(s.PaletteID) == mui.DefaultPaletteID &&
		normalizedSchemeStyleID(s.SchemeStyle) == mui.DefaultSchemeStyle &&
		normalizedReadingThemeID(s.ReadingTheme) == mui.DefaultReadingThemeID &&
		!s.RailFollowTheme &&
		!s.ReduceMotion
}

// settingsSegmented builds a compact segmented control using the same metrics
// as the settings pane bar.
func (w *Window) settingsSegmented(c *ui.Context, t mui.Tokens, key, label string, options []settingsChoice, selectedValue string, onSelect func(string)) {
	selected := 0
	for i, opt := range options {
		if opt.value == selectedValue {
			selected = i
			break
		}
	}
	parts := ui.SegmentedBase(c.Key(key), &selected, len(options))
	track := parts.Track.Height(settingsControlH).Shrink(0).Padding(settingsSegmentInset).Gap(settingsSegmentGap).
		Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
		AlignItems(ui.Center).Label(label)
	track.Children(func() {
		for i, opt := range options {
			segment := parts.Segment(i).Height(settingsSegmentH).Padding(0, settingsSegmentPadX).
				Radius(settingsSegmentRadius).Center().FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			if i == selected {
				segment.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
				segment.Children(func() {
					mui.Secondary.Apply(ui.Text(c, opt.label)).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
				})
				continue
			}
			segment.Background(t.SurfaceAlt)
			segment.Children(func() {
				mui.Secondary.Apply(ui.Text(c, opt.label)).TextColor(t.Muted).SingleLine()
			})
		}
	})
	if track.Changed() && selected >= 0 && selected < len(options) && onSelect != nil {
		onSelect(options[selected].value)
	}
}

// appearancePane exposes the six local-only appearance and motion preferences
// stored in core.Settings. Changes persist immediately and never enter sync.json.
func (w *Window) appearancePane(c *ui.Context, t mui.Tokens, settings core.Settings) {
	locale := c.Locale()
	zh := localeIsChinese(locale)
	words := settingsCopy(locale)

	themeMode := normalizedThemeMode(settings.ThemeMode)
	themeChoices := []settingsChoice{
		{value: "system", label: words.appearanceSystem},
		{value: "light", label: words.appearanceLight},
		{value: "dark", label: words.appearanceDark},
	}
	w.settingsRow(c, t, words.appearanceThemeMode, func() {
		w.settingsSegmented(c, t, "settings-theme-mode", words.appearanceThemeMode, themeChoices, themeMode, func(next string) {
			w.saveSettings(func(s *core.Settings) bool {
				if s.ThemeMode == next {
					return false
				}
				s.ThemeMode = next
				return true
			})
		})
	})

	activePalette := normalizedPaletteID(settings.PaletteID)
	w.settingsRow(c, t, words.appearancePalette, func() {
		ui.Column(c).FillWidth().Gap(mui.Space(2)).Children(func() {
			for rowStart := 0; rowStart < len(mui.PresetPalettes); rowStart += 4 {
				end := rowStart + 4
				if end > len(mui.PresetPalettes) {
					end = len(mui.PresetPalettes)
				}
				ui.Row(c).FillWidth().Gap(mui.Space(2)).Children(func() {
					for _, pal := range mui.PresetPalettes[rowStart:end] {
						pal := pal
						name := pal.NameEn
						if zh {
							name = pal.NameZh
						}
						selected := pal.ID == activePalette
						bg, border, ink, bw := t.Surface, t.Border, t.Text, mui.Hairline
						if selected {
							bg, border, ink, bw = t.AccentSoft, t.Accent, t.OnAccentSoft, 1.5
						}
						btn := ui.ButtonBase(c.Key("settings-palette-"+pal.ID)).
							Grow(1).MinWidth(0).Height(32).Padding(0, mui.Space(2)).Gap(mui.Space(2)).
							Radius(mui.RadiusControl).Background(bg).Border(bw, border).TextColor(ink).
							AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).
							Role(ui.RoleRadio).AccessSelected(selected).Label(name).Tooltip(name).
							FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
						btn.Children(func() {
							ui.Box(c).Size(14, 14).Shrink(0).Radius(7).
								Background(ui.Hex(pal.Hex)).Border(mui.Hairline, t.BorderSoft)
							labelText := ui.Text(c, name)
							if selected {
								mui.Secondary.Apply(labelText).FontWeight(int(mui.Semibold)).TextColor(ink).SingleLine()
							} else {
								mui.Secondary.Apply(labelText).TextColor(ink).SingleLine()
							}
						})
						btn.Draw(func(p *ui.Painter, r ui.Rect) {
							if !selected {
								if face, ok := buttonPressFace(btn, t); ok {
									p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, face, mui.RadiusControl)
								}
							}
						})
						if btn.Clicked() {
							w.saveSettings(func(s *core.Settings) bool {
								if s.PaletteID == pal.ID {
									return false
								}
								s.PaletteID = pal.ID
								return true
							})
						}
					}
				})
			}
		})
	})

	activeStyle := normalizedSchemeStyleID(settings.SchemeStyle)
	styleChoices := make([]settingsChoice, 0, len(mui.SchemeStyles))
	for _, st := range mui.SchemeStyles {
		label := st.NameEn
		if zh {
			label = st.NameZh
		}
		styleChoices = append(styleChoices, settingsChoice{value: st.ID, label: label})
	}
	w.settingsRow(c, t, words.appearanceStyle, func() {
		w.settingsSegmented(c, t, "settings-scheme-style", words.appearanceStyle, styleChoices, activeStyle, func(next string) {
			w.saveSettings(func(s *core.Settings) bool {
				if s.SchemeStyle == next {
					return false
				}
				s.SchemeStyle = next
				return true
			})
		})
	})

	activeReadingTheme := normalizedReadingThemeID(settings.ReadingTheme)
	ui.Row(c).AlignItems(ui.Center).Gap(mui.Space(3)).Children(func() {
		ui.Box(c).Width(settingsLabelColumn).Shrink(0).AlignItems(ui.Start).Justify(ui.Center).Children(func() {
			mui.Control.Apply(ui.Text(c, words.appearanceReadingTheme)).TextColor(t.Text).SingleLine()
		})
		ui.Row(c).Grow(1).MinWidth(0).Gap(mui.Space(2)).Children(func() {
			for _, rt := range mui.ReadingThemes {
				rt := rt
				name := rt.NameEn
				if zh {
					name = rt.NameZh
				}
				selected := rt.ID == activeReadingTheme
				bg, border, ink, bw := t.Surface, t.Border, t.Text, mui.Hairline
				if selected {
					bg, border, ink, bw = t.AccentSoft, t.Accent, t.OnAccentSoft, 1.5
				}
				btn := ui.ButtonBase(c.Key("settings-reading-theme-"+rt.ID)).
					Grow(1).MinWidth(0).Height(34).Padding(0, mui.Space(2)).Gap(mui.Space(2)).
					Radius(mui.RadiusControl).Background(bg).Border(bw, border).TextColor(ink).
					AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).
					Role(ui.RoleRadio).AccessSelected(selected).Label(name).Tooltip(name).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				btn.Children(func() {
					ui.Box(c).Size(24, 18).Shrink(0).Radius(mui.RadiusCheck).
						Background(rt.Bg).Border(mui.Hairline, rt.Border).Center().Children(func() {
						mui.Helper.Apply(ui.Text(c, "Aa")).TextColor(rt.Fg).SingleLine()
					})
					labelText := ui.Text(c, name)
					if selected {
						mui.Secondary.Apply(labelText).FontWeight(int(mui.Semibold)).TextColor(ink).SingleLine()
					} else {
						mui.Secondary.Apply(labelText).TextColor(ink).SingleLine()
					}
				})
				btn.Draw(func(p *ui.Painter, r ui.Rect) {
					if !selected {
						if face, ok := buttonPressFace(btn, t); ok {
							p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, face, mui.RadiusControl)
						}
					}
				})
				if btn.Clicked() {
					w.saveSettings(func(s *core.Settings) bool {
						if s.ReadingTheme == rt.ID {
							return false
						}
						s.ReadingTheme = rt.ID
						return true
					})
				}
			}
		})
	})

	w.settingsDivider(c, t)

	railFollow := settings.RailFollowTheme
	w.settingsRow(c, t, words.appearanceRail, func() {
		ui.Row(c).Height(settingsControlH).AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			if w.settingsSwitch(c, t, "settings-rail-follow-theme", &railFollow, words.appearanceRailFollow).Changed() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.RailFollowTheme == railFollow {
						return false
					}
					s.RailFollowTheme = railFollow
					return true
				})
			}
			mui.Control.Apply(ui.Text(c, words.appearanceRailFollow)).TextColor(t.Text).SingleLine()
		})
		w.settingsHelper(c, t, words.appearanceRailHelper, false)
	})

	reduceMotion := settings.ReduceMotion
	w.settingsRow(c, t, words.appearanceMotion, func() {
		ui.Row(c).Height(settingsControlH).AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			if w.settingsSwitch(c, t, "settings-reduce-motion", &reduceMotion, words.appearanceReduceMotion).Changed() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.ReduceMotion == reduceMotion {
						return false
					}
					s.ReduceMotion = reduceMotion
					return true
				})
			}
			mui.Control.Apply(ui.Text(c, words.appearanceReduceMotion)).TextColor(t.Text).SingleLine()
		})
		w.settingsHelper(c, t, words.appearanceReduceMotionHelper, false)
	})

	w.settingsDivider(c, t)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(mui.Space(2)).Children(func() {
		w.settingsHelper(c, t, words.appearanceLocalHelper, false)
		w.settingsButton(c, t, "settings-appearance-reset", words.appearanceReset, nil, settingsButtonSecondary, !appearanceIsDefault(settings), "", func() {
			w.saveSettings(func(s *core.Settings) bool {
				if appearanceIsDefault(*s) {
					return false
				}
				s.ThemeMode = "system"
				s.PaletteID = mui.DefaultPaletteID
				s.SchemeStyle = mui.DefaultSchemeStyle
				s.ReadingTheme = mui.DefaultReadingThemeID
				s.RailFollowTheme = false
				s.ReduceMotion = false
				return true
			})
		})
	})
}

func aboutCountLabel(n int, one, manyFmt string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(manyFmt, n)
}

// aboutPane presents the app identity, version, runtime details, safe local
// counts, and the live diagnostics section (memory metrics and sanitized log).
func (w *Window) aboutPane(c *ui.Context, t mui.Tokens, _ core.Settings) {
	words := settingsCopy(c.Locale())
	version := appManifestVersion()

	ui.Column(c).FillWidth().Gap(mui.Space(1)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			mui.SectionHeader.Apply(ui.Text(c, "folio")).FontSize(18).TextColor(t.Text).SingleLine()
			ui.Row(c).Height(22).Padding(0, mui.Space(2)).Radius(mui.RadiusControl).
				Background(t.SurfaceAlt).Border(mui.Hairline, t.BorderSoft).AlignItems(ui.Center).Children(func() {
				mui.Metadata.Apply(ui.Text(c, "v"+version)).TextColor(t.Muted).SingleLine()
			})
		})
		mui.Secondary.Apply(ui.Text(c, words.aboutTagline)).TextColor(t.Muted).MaxLines(2).Wrap()
	})

	metaRow := func(label string, value func()) {
		ui.Row(c).FillWidth().Height(22).AlignItems(ui.Center).Gap(mui.Space(3)).Children(func() {
			ui.Box(c).Width(settingsLabelColumn).Shrink(0).AlignItems(ui.Start).Children(func() {
				mui.Control.Apply(ui.Text(c, label)).TextColor(t.Text).SingleLine()
			})
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Children(value)
		})
	}
	ui.Column(c).FillWidth().Gap(mui.Space(1)).Children(func() {
		metaRow(words.aboutRuntime, func() {
			mui.Secondary.Apply(ui.Text(c, runtime.Version())).TextColor(t.Muted).SingleLine()
		})
		metaRow(words.aboutPlatform, func() {
			mui.Secondary.Apply(ui.Text(c, runtime.GOOS+"/"+runtime.GOARCH)).TextColor(t.Muted).SingleLine()
		})
		metaRow(words.aboutLibrary, func() {
			ui.Row(c).Gap(mui.Space(4)).AlignItems(ui.Center).Children(func() {
				mui.Secondary.Apply(ui.Text(c, aboutCountLabel(len(w.app.Channels), words.aboutLibraryChannelOne, words.aboutLibraryChannelsFmt))).TextColor(t.Muted).SingleLine()
				mui.Secondary.Apply(ui.Text(c, aboutCountLabel(len(w.app.RSSFeeds), words.aboutLibraryFeedOne, words.aboutLibraryFeedsFmt))).TextColor(t.Muted).SingleLine()
				mui.Secondary.Apply(ui.Text(c, aboutCountLabel(len(w.app.ReadLaterItems), words.aboutLibraryReadLaterOne, words.aboutLibraryReadLaterFmt))).TextColor(t.Muted).SingleLine()
			})
		})
	})

	w.diagnosticsSection(c, t)
}

// apiPane holds every API credential the app asks for: the YouTube Data API
// key first, then the AI section's active-provider switch and each provider's
// key. Keys stay in settings.json on this Mac and are never copied into the
// sync file.
func (w *Window) apiPane(c *ui.Context, t mui.Tokens, settings core.Settings) {
	words := settingsCopy(c.Locale())
	apiKey := strings.TrimSpace(settings.APIKey)
	invalidKey := false
	w.settingsSectionHeader(c, t, "YouTube API")
	w.settingsRow(c, t, words.apiKey, func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			field := ui.TextInput(c.Key("settings-api-key"), &apiKey).Width(settingsAPIKeyWidth).Height(settingsControlH).
				PaddingX(mui.Space(2)).Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
				TextColor(t.Text).Label(words.apiKey).Tooltip(words.apiKeyTooltip).
				FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
			mui.Control.Apply(field)
			if !w.settingsWindow.revealAPIKey {
				field.Password()
			}
			// The board validates on blur: while the field has the focus the
			// message stays neutral, and a stored key that is wrong shows its
			// message as soon as the pane opens. An empty key stays neutral.
			invalidKey = !field.Focused() && apiKey != "" && !validAPIKey(apiKey)
			if field.Changed() {
				key := strings.TrimSpace(apiKey)
				w.saveSettings(func(s *core.Settings) bool {
					if s.APIKey == key {
						return false
					}
					s.APIKey = key
					return true
				})
			}
			revealLabel := words.revealAPIKey
			revealGlyph := settingsIconEye
			if w.settingsWindow.revealAPIKey {
				revealLabel = words.hideAPIKey
				revealGlyph = settingsIconEyeOff
			}
			w.settingsButton(c, t, "settings-reveal-key", "", revealGlyph, settingsButtonSecondary, true, revealLabel, func() {
				w.settingsWindow.revealAPIKey = !w.settingsWindow.revealAPIKey
				w.refreshSettingsWindow()
			})
			clearLabel := "Clear"
			clearedMsg := "API key cleared."
			if localeIsChinese(c.Locale()) {
				clearLabel = "清除"
				clearedMsg = "已清除 API 密钥。"
			}
			w.holdConfirmButton(c, t, "settings-clear-key", clearLabel, apiKey != "", func() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.APIKey == "" {
						return false
					}
					s.APIKey = ""
					return true
				})
				w.toast(c, clearedMsg, false)
				w.refreshSettingsWindow()
			})
		})
		if invalidKey {
			w.settingsHelper(c, t, words.invalidAPIKey, true)
			return
		}
		w.settingsHelper(c, t, words.apiKeyHelper, false)
	})

	w.settingsDivider(c, t)

	w.settingsSectionHeader(c, t, "AI")
	active := settings.AI.ActiveProvider()
	providers := []core.AIProviderID{core.AIProviderOpenCodeGo, core.AIProviderDeepSeek}
	selected := 0
	if active == core.AIProviderDeepSeek {
		selected = 1
	}

	w.settingsRow(c, t, words.aiProvider, func() {
		parts := ui.SegmentedBase(c.Key("settings-ai-provider"), &selected, len(providers))
		track := parts.Track.Height(settingsControlH).Shrink(0).Padding(settingsSegmentInset).Gap(settingsSegmentGap).
			Radius(mui.RadiusControl).Background(t.SurfaceAlt).Border(mui.Hairline, t.Border).
			AlignItems(ui.Center).Label(words.aiProvider)
		track.Children(func() {
			for i, provider := range providers {
				name := core.AIProviderName(provider)
				segment := parts.Segment(i).Height(settingsSegmentH).Padding(0, settingsSegmentPadX).
					Radius(settingsSegmentRadius).Center().FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				if i == selected {
					segment.Background(t.Surface).Border(mui.Hairline, t.BorderSoft)
					segment.Children(func() {
						mui.Secondary.Apply(ui.Text(c, name)).FontWeight(int(mui.Semibold)).TextColor(t.Text).SingleLine()
					})
					continue
				}
				segment.Background(t.SurfaceAlt)
				segment.Children(func() {
					mui.Secondary.Apply(ui.Text(c, name)).TextColor(t.Muted).SingleLine()
				})
			}
		})
		if track.Changed() {
			next := providers[selected]
			w.saveSettings(func(s *core.Settings) bool {
				if s.AI.Provider == string(next) {
					return false
				}
				s.AI.Provider = string(next)
				return true
			})
		}
		w.settingsHelper(c, t, words.aiProviderHelper, false)
	})

	w.settingsDivider(c, t)

	for _, provider := range providers {
		provider := provider
		keyPtr := &settings.AI.OpenCodeGoAPIKey
		if provider == core.AIProviderDeepSeek {
			keyPtr = &settings.AI.DeepSeekAPIKey
		}
		key := *keyPtr
		activeNow := provider == active
		w.settingsRow(c, t, core.AIProviderName(provider), func() {
			ui.Row(c).AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
				field := ui.TextInput(c.Key("settings-ai-key:"+string(provider)), &key).
					Width(settingsAIKeyWidth).Height(settingsControlH).PaddingX(mui.Space(2)).
					Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
					TextColor(t.Text).Label(core.AIProviderName(provider) + " " + words.apiKey).
					FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
				mui.Control.Apply(field)
				if !w.settingsWindow.revealAIKeys[provider] {
					field.Password()
				}
				focused := field.Focused()
				w.aiModelMu.Lock()
				if w.settingsWindow.aiKeyFocused == nil {
					w.settingsWindow.aiKeyFocused = map[core.AIProviderID]bool{}
				}
				wasFocused := w.settingsWindow.aiKeyFocused[provider]
				w.settingsWindow.aiKeyFocused[provider] = focused
				w.aiModelMu.Unlock()
				if field.Changed() {
					trimmed := strings.TrimSpace(key)
					w.saveSettings(func(s *core.Settings) bool {
						target := &s.AI.OpenCodeGoAPIKey
						if provider == core.AIProviderDeepSeek {
							target = &s.AI.DeepSeekAPIKey
						}
						if strings.TrimSpace(*target) == trimmed {
							return false
						}
						*target = trimmed
						return true
					})
					w.scheduleAIModelFetch(provider, trimmed)
				} else if wasFocused && !focused {
					// Leaving the field asks for the list at once rather than
					// after the typing debounce.
					w.startAIModelFetch(provider, key, false)
				}
				revealed := w.settingsWindow.revealAIKeys[provider]
				revealLabel, revealGlyph := words.revealAIKey, settingsIconEye
				if revealed {
					revealLabel, revealGlyph = words.hideAIKey, settingsIconEyeOff
				}
				keyID := string(provider)
				accessibleReveal := revealLabel + " · " + core.AIProviderName(provider)
				w.settingsButton(c, t, "settings-ai-reveal:"+keyID, "", revealGlyph, settingsButtonSecondary, true, accessibleReveal, func() {
					if w.settingsWindow.revealAIKeys == nil {
						w.settingsWindow.revealAIKeys = map[core.AIProviderID]bool{}
					}
					w.settingsWindow.revealAIKeys[provider] = !revealed
					w.refreshSettingsWindow()
				})
				if activeNow {
					ui.Row(c).Height(20).Padding(0, mui.Space(2)).Radius(mui.RadiusCheck).Shrink(0).
						AlignItems(ui.Center).Background(t.AccentSoft).Children(func() {
						mui.Helper.Apply(ui.Text(c, words.aiActiveBadge)).TextColor(t.Accent).SingleLine()
					})
				}
			})
			trimmedKey := strings.TrimSpace(key)
			if trimmedKey == "" {
				w.settingsHelper(c, t, words.aiKeyMissing, false)
			} else {
				w.settingsHelper(c, t, words.aiKeyHelper, false)
			}
			w.settingsAIModelRow(c, t, words, settings.AI, provider, trimmedKey)
		})
	}

	w.settingsDivider(c, t)
	w.settingsTranslationSection(c, t, settings, words)
}

// settingsAIModelRow draws one provider's model selector under its key field:
// a popup of the fetched model ids plus the provider's default, or the state
// standing in its place (no key, fetching, error with Retry, empty list).
func (w *Window) settingsAIModelRow(c *ui.Context, t mui.Tokens, words settingsWords, settingsAI core.AISettings, provider core.AIProviderID, key string) {
	state := w.aiModelState(provider)
	defaultLabel := fmt.Sprintf(words.aiModelDefaultFmt, core.DefaultAIModel(provider))
	saved := settingsAI.ModelFor(provider)
	selectedLabel := saved
	if selectedLabel == "" {
		selectedLabel = defaultLabel
	}
	ui.Column(c).Key("settings-ai-model:" + string(provider)).Gap(mui.Space(1)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			mui.Helper.Apply(ui.Text(c, words.aiModel)).TextColor(t.Muted).SingleLine()
			switch {
			case key == "":
				mui.Helper.Apply(ui.Text(c, words.aiModelsNeedKey)).TextColor(t.Muted).SingleLine()
				return
			case state.fetching || !state.loaded:
				ui.Spinner(c).Size(11, 11).TextColor(t.Muted)
				mui.Helper.Apply(ui.Text(c, words.aiModelsLoading)).TextColor(t.Muted).SingleLine()
				return
			case state.errText != "" || len(state.models) == 0:
				text, color := words.aiModelsEmpty, t.Muted
				if state.errText != "" {
					text, color = fmt.Sprintf(words.aiModelsErrorFmt, state.errText), t.Danger
				}
				mui.Helper.Apply(ui.Text(c, text)).TextColor(color).MaxLines(2).Wrap()
				w.settingsButton(c, t, "settings-ai-models-retry:"+string(provider), words.aiModelsRetry, nil,
					settingsButtonSecondary, true, words.aiModelsRetry+" · "+core.AIProviderName(provider), func() {
						w.startAIModelFetch(provider, key, true)
					})
				return
			}
			choices := []settingsChoice{{value: defaultLabel, label: defaultLabel}}
			seen := map[string]bool{}
			for _, model := range state.models {
				if seen[model] {
					continue
				}
				seen[model] = true
				choices = append(choices, settingsChoice{value: model, label: model})
			}
			if saved != "" && !seen[saved] {
				// A saved model the provider stopped listing stays visible so
				// the reader can see what is in use and pick another.
				choices = append(choices, settingsChoice{value: saved, label: saved})
			}
			popup := w.settingsPopup(c, t, "settings-ai-model-select:"+string(provider), settingsAIKeyWidth, choices, &selectedLabel)
			if popup.Changed() {
				next := selectedLabel
				if next == defaultLabel {
					next = ""
				}
				w.saveSettings(func(s *core.Settings) bool {
					target := &s.AI.OpenCodeGoModel
					if provider == core.AIProviderDeepSeek {
						target = &s.AI.DeepSeekModel
					}
					if strings.TrimSpace(*target) == next {
						return false
					}
					*target = next
					return true
				})
			}
		})
	})
}

// settingsTranslationSection is the API pane's translation controls: the
// editable prompt (the built-in technology-article prompt when empty) and the
// two automatic translation switches. The prompt and switches stay in local
// settings and are never copied to the sync file.
func (w *Window) settingsTranslationSection(c *ui.Context, t mui.Tokens, settings core.Settings, words settingsWords) {
	zh := localeIsChinese(c.Locale())
	sectionTitle := "Translation"
	if zh {
		sectionTitle = "AI 翻译"
	}
	w.settingsSectionHeader(c, t, sectionTitle)

	promptLabel := "Translation prompt"
	if zh {
		promptLabel = "翻译提示词"
	}
	prompt := strings.TrimSpace(settings.AI.TranslationPrompt)
	if prompt == "" {
		prompt = core.DefaultTranslationPrompt
	}
	w.settingsRow(c, t, promptLabel, func() {
		area := ui.TextArea(c.Key("settings-ai-translation-prompt"), &prompt).
			FillWidth().Height(152).Padding(mui.Space(1.5), mui.Space(2)).
			Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
			TextColor(t.Text).FontSize(12).Lines(4, 10).Label(promptLabel).
			FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		if area.Changed() {
			value := strings.TrimSpace(prompt)
			if value == strings.TrimSpace(core.DefaultTranslationPrompt) {
				value = ""
			}
			w.saveSettings(func(s *core.Settings) bool {
				if strings.TrimSpace(s.AI.TranslationPrompt) == value {
					return false
				}
				s.AI.TranslationPrompt = value
				return true
			})
		}
		helper := "Used for every translation. Leave empty for the built-in prompt; changing it starts fresh translations."
		if zh {
			helper = "用于所有 AI 翻译。留空或保持默认时使用内置的科技文章提示词；修改后按新提示词重新翻译并缓存。"
		}
		w.settingsHelper(c, t, helper, false)
		resetLabel := "Reset to Default"
		if zh {
			resetLabel = "恢复默认提示词"
		}
		ui.Row(c).AlignItems(ui.Center).Gap(mui.Space(2)).Children(func() {
			w.settingsButton(c, t, "settings-ai-prompt-reset", resetLabel, nil, settingsButtonSecondary, strings.TrimSpace(settings.AI.TranslationPrompt) != "", "", func() {
				w.saveSettings(func(s *core.Settings) bool {
					if s.AI.TranslationPrompt == "" {
						return false
					}
					s.AI.TranslationPrompt = ""
					return true
				})
				w.refreshSettingsWindow()
				w.invalidateMainWindow()
			})
		})
	})

	titleOn := settings.AI.AutoTranslateTitlesOn()
	titleLabel := "Auto-translate titles"
	titleHelper := "Translates the newest unread titles in the list (at most the 25 most recent) and the open article's title."
	if zh {
		titleLabel = "自动翻译标题"
		titleHelper = "自动翻译列表中最近的未读标题（最多 25 篇）和当前打开文章的标题。"
	}
	w.settingsRow(c, t, titleLabel, func() {
		sw := ui.Switch(c.Key("settings-ai-auto-titles"), &titleOn).
			Label(titleLabel).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		if sw.Changed() {
			value := titleOn
			w.saveSettings(func(s *core.Settings) bool {
				s.AI.AutoTranslateTitles = &value
				return true
			})
			w.invalidateMainWindow()
		}
		w.settingsHelper(c, t, titleHelper, false)
	})

	bodyOn := settings.AI.AutoTranslateBodyOn()
	bodyLabel := "Translate on open"
	bodyHelper := "Fetches paragraphs into the local cache when an article opens; cached paragraphs are reused across articles."
	if zh {
		bodyLabel = "打开文章后翻译正文"
		bodyHelper = "打开文章后逐段翻译并保存在本机；其他文章里重复出现的段落直接使用缓存。"
	}
	w.settingsRow(c, t, bodyLabel, func() {
		sw := ui.Switch(c.Key("settings-ai-auto-body"), &bodyOn).
			Label(bodyLabel).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
		if sw.Changed() {
			value := bodyOn
			w.saveSettings(func(s *core.Settings) bool {
				s.AI.AutoTranslateBody = &value
				return true
			})
			w.invalidateMainWindow()
		}
		w.settingsHelper(c, t, bodyHelper, false)
	})
}

// backupsPane holds the favorites backup file, its export and import, the
// shared sync file, and the pane's one destructive action.
func (w *Window) backupsPane(c *ui.Context, t mui.Tokens, settings core.Settings) {
	words := settingsCopy(c.Locale())
	backupPath := settings.BackupPath
	w.settingsRow(c, t, words.backupFile, func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsPathField(c, t, "settings-backup-path", words.backupFile, &backupPath)
			w.settingsButton(c, t, "settings-choose-backup", words.choose, nil, settingsButtonSecondary, true, words.chooseBackupFile, func() {
				path, ok := w.chooseSavePath(words.favoritesBackup, backupPath, words.favoritesBackup, "json")
				if !ok {
					return
				}
				w.saveSettings(func(s *core.Settings) bool {
					if s.BackupPath == path {
						return false
					}
					s.BackupPath = path
					return true
				})
				w.refreshSettingsWindow()
			})
		})
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsButton(c, t, "settings-export-favorites", words.exportFavorites, nil, settingsButtonSecondary, true, "", func() {
				w.exportFavorites(c)
			}).Grow(1)
			w.settingsButton(c, t, "settings-import-favorites", words.restoreFavorites, nil, settingsButtonSecondary, true, "", func() {
				w.restoreFavorites(c)
			}).Grow(1)
		})
		lastExport := words.lastExportNever
		if at := core.RelativeDateIn(c.Locale(), settings.LastFavoritesExport, time.Now()); at != "" {
			prefix := "Last export: "
			if localeIsChinese(c.Locale()) {
				prefix = "上次导出："
			}
			lastExport = prefix + at
		}
		mui.Secondary.Apply(ui.Text(c, lastExport)).TextColor(t.Muted).SingleLine()
	})

	w.settingsDivider(c, t)

	syncPath := settings.SyncPath
	w.settingsRow(c, t, words.syncFile, func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsPathField(c, t, "settings-sync-path", words.syncFile, &syncPath)
			w.settingsButton(c, t, "settings-choose-sync", words.choose, nil, settingsButtonSecondary, true, words.chooseSyncFile, func() {
				path, ok := w.chooseSavePath(words.syncFile, syncPath, words.syncFile, "json")
				if !ok {
					return
				}
				w.saveSettings(func(s *core.Settings) bool {
					if s.SyncPath == path {
						return false
					}
					s.SyncPath = path
					return true
				})
				w.refreshSettingsWindow()
			})
		})
		w.settingsHelper(c, t, words.syncHelper, false)
		w.settingsButton(c, t, "settings-force-takeover", words.forceTakeOver, nil, settingsButtonSecondary, true, "", func() {
			if w.app.Lock != nil {
				w.app.Lock.Release()
			}
			lock, err := core.AcquireLock(localLockDir())
			if err != nil {
				w.toast(c, words.takeOverFailed+err.Error(), true)
				return
			}
			w.app.Lock = lock
			w.toast(c, words.syncTakenOver, false)
		}).AlignSelf(ui.Start)
	})

	// The destructive action sits 24 pt below the rest of the form.
	ui.Box(c).Height(mui.Space(3))
	w.settingsDivider(c, t)
	w.settingsRow(c, t, "", func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsButton(c, t, "settings-erase-favorites", words.eraseFavorites, nil, settingsButtonDanger, len(w.app.Sync.Favorites) > 0, "", func() {
				w.confirmEraseFavorites(c)
			})
		})
		w.settingsHelper(c, t, words.eraseHelper, false)
	})
}

// notificationsPane holds explicit per-channel consent, grouped like the left
// sidebar with derived per-group batch toggles, and the permission state when
// macOS refused the app's notifications.
func (w *Window) notificationsPane(c *ui.Context, t mui.Tokens, settings core.Settings) {
	if settings.NotificationPermissionDenied {
		w.notificationsDeniedBanner(c, t)
	}
	mui.Secondary.Apply(ui.Text(c, notificationsDescription(c.Locale()))).
		TextColor(t.Muted).MaxLines(3).Wrap()

	groups := w.notificationGroups()
	totalChannels := 0
	for _, grp := range groups {
		totalChannels += len(grp.Channels)
	}

	channels := w.app.channelSnapshot()

	w.settingsRow(c, t, "", func() {
		ui.Row(c).Gap(mui.Space(2)).AlignItems(ui.Center).Children(func() {
			w.settingsButton(c, t, "settings-enable-all", enableAllLabel(c.Locale()), nil, settingsButtonSecondary, len(channels) > 0, "", func() {
				if !w.app.EnableAllNotifications() {
					return
				}
				w.toast(c, notificationsToastEnabled(c.Locale()), false)
				w.invalidateMainWindow()
				w.refreshSettingsWindow()
			})
			w.settingsHelper(c, t, notificationsHelperText(c.Locale()), false)
		})
	})

	if totalChannels == 0 {
		mui.Secondary.Apply(ui.Text(c, notificationsEmptyText(c.Locale()))).TextColor(t.Muted).SingleLine()
		return
	}

	ui.Column(c).FillWidth().Gap(mui.Space(3)).Children(func() {
		for _, grp := range groups {
			w.notificationGroupCard(c, t, settings, grp)
		}
	})
}

// notificationGroup holds the display state for one group card in the
// settings notifications pane.
type notificationGroup struct {
	ID          string
	Name        string
	IsUngrouped bool
	Channels    []core.Channel
}

// notificationGroups partitions channels into ordered group sections that match
// the left sidebar, followed by an Ungrouped section if any channels lack a group.
func (w *Window) notificationGroups() []notificationGroup {
	allChannels := w.app.channelSnapshot()
	channelsByID := make(map[string]core.Channel, len(allChannels)+len(w.app.Channels))
	for _, ch := range w.app.Channels {
		channelsByID[ch.ID] = ch
	}
	for _, ch := range allChannels {
		existing, ok := channelsByID[ch.ID]
		if ok {
			if ch.Title == "" && existing.Title != "" {
				ch.Title = existing.Title
			}
			if ch.AvatarURL == "" && existing.AvatarURL != "" {
				ch.AvatarURL = existing.AvatarURL
			}
		}
		channelsByID[ch.ID] = ch
	}
	for id, ch := range channelsByID {
		found := false
		for _, existing := range allChannels {
			if existing.ID == id {
				found = true
				break
			}
		}
		if !found {
			allChannels = append(allChannels, ch)
		}
	}

	var rawGroups []core.ChannelGroup
	if len(w.app.Groups) > 0 && len(w.app.Groups) == len(w.app.Sync.Groups) {
		rawGroups = w.app.Groups
	} else if len(w.app.Sync.Groups) > 0 {
		rawGroups = orderGroups(w.app.Sync.Groups, w.app.settingsSnapshot().GroupOrder)
	}

	var displayGroups []notificationGroup
	groupedIDs := make(map[string]bool)

	for _, g := range rawGroups {
		seen := make(map[string]bool)
		var groupChannels []core.Channel
		for _, cid := range g.ChannelIDs {
			if cid == "" || seen[cid] {
				continue
			}
			seen[cid] = true
			ch, ok := channelsByID[cid]
			if !ok {
				ch = w.channelByID(cid)
			}
			groupChannels = append(groupChannels, ch)
			groupedIDs[cid] = true
		}
		displayGroups = append(displayGroups, notificationGroup{
			ID:          g.ID,
			Name:        g.Name,
			IsUngrouped: false,
			Channels:    groupChannels,
		})
	}

	var ungroupedChannels []core.Channel
	for _, ch := range allChannels {
		if !groupedIDs[ch.ID] {
			ungroupedChannels = append(ungroupedChannels, ch)
		}
	}
	sort.Slice(ungroupedChannels, func(i, j int) bool {
		if ungroupedChannels[i].Title != ungroupedChannels[j].Title {
			return ungroupedChannels[i].Title < ungroupedChannels[j].Title
		}
		return ungroupedChannels[i].ID < ungroupedChannels[j].ID
	})

	if len(ungroupedChannels) > 0 {
		displayGroups = append(displayGroups, notificationGroup{
			ID:          "ungrouped",
			Name:        "",
			IsUngrouped: true,
			Channels:    ungroupedChannels,
		})
	}

	return displayGroups
}

// notificationGroupCard renders one group card with a master switch and summary
// header over its channel rows.
func (w *Window) notificationGroupCard(c *ui.Context, t mui.Tokens, settings core.Settings, grp notificationGroup) {
	total := len(grp.Channels)
	enabledCount := 0
	targetIDs := make([]string, 0, total)
	for _, ch := range grp.Channels {
		targetIDs = append(targetIDs, ch.ID)
		if containsID(settings.NotificationIDs, ch.ID) {
			enabledCount++
		}
	}
	allOn := total > 0 && enabledCount == total
	groupSwitchOn := allOn
	groupTitle := grp.Name
	if grp.IsUngrouped {
		groupTitle = ungroupedHeader(c.Locale())
	}
	summary := notificationsGroupSummary(c.Locale(), enabledCount, total)
	switchKey := "settings-notify-group-" + grp.ID

	card := ui.Column(c.Key("settings-notify-card-"+grp.ID)).
		FillWidth().
		Border(mui.Hairline, t.BorderSoft).
		Radius(mui.RadiusNotice).
		Background(t.Surface).
		Clip()

	card.Children(func() {
		// Group card header
		ui.Row(c).Height(36).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).
			Padding(0, mui.Space(3)).Background(t.SurfaceAlt).Children(func() {
			mui.SectionHeader.Apply(ui.Text(c, groupTitle)).TextColor(t.Text).SingleLine().Grow(1)
			mui.Metadata.Apply(ui.Text(c, summary)).TextColor(t.Muted).SingleLine()
			sw := w.settingsSwitch(c, t, switchKey, &groupSwitchOn, groupTitle)
			if total == 0 {
				sw.Disabled(true)
			}
			if sw.Changed() {
				w.saveSettings(func(s *core.Settings) bool {
					if allOn {
						s.NotificationIDs = removeIDs(s.NotificationIDs, targetIDs)
					} else {
						s.NotificationIDs = addIDs(s.NotificationIDs, targetIDs)
					}
					return true
				})
			}
		})

		if total == 0 {
			ui.Box(c).Height(mui.Hairline).FillWidth().Background(t.BorderSoft)
			ui.Row(c).Height(30).FillWidth().AlignItems(ui.Center).Padding(0, mui.Space(3)).Children(func() {
				emptyLabel := "No channels in this group"
				if strings.HasPrefix(strings.ToLower(c.Locale()), "zh") {
					emptyLabel = "该分组暂无频道"
				}
				mui.Secondary.Apply(ui.Text(c, emptyLabel)).TextColor(t.Muted).SingleLine()
			})
			return
		}

		ui.Box(c).Height(mui.Hairline).FillWidth().Background(t.BorderSoft)

		// Channel rows
		for i, channel := range grp.Channels {
			if i > 0 {
				ui.Box(c).Height(mui.Hairline).FillWidth().Background(t.BorderSoft)
			}
			channel := channel
			title := channel.Title
			if title == "" {
				title = channel.ID
			}
			enabled := containsID(settings.NotificationIDs, channel.ID)
			channelSwitchKey := fmt.Sprintf("settings-notify-%s-%s", grp.ID, channel.ID)

			ui.Row(c).Height(mui.SidebarChannelRowHeight).FillWidth().AlignItems(ui.Center).Gap(mui.Space(2)).
				Padding(0, mui.Space(3)).Children(func() {
				mui.ChannelAvatar(c, t, channel.AvatarURL, title, mui.SidebarChannelAvatar)
				mui.Control.Apply(ui.Text(c, title)).TextColor(t.Text).SingleLine().Grow(1)
				if w.settingsSwitch(c, t, channelSwitchKey, &enabled, title).Changed() {
					id := channel.ID
					w.saveSettings(func(s *core.Settings) bool {
						s.NotificationIDs = toggleID(s.NotificationIDs, id, enabled)
						return true
					})
				}
			})
		}
	})
}

func notificationsDescription(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "开启频道的通知，在其发布新视频时收到提醒。通知仅在此 Mac 上生效。"
	}
	return "Turn on a channel to be notified when it publishes a new video. Notifications are local to this Mac."
}

func enableAllLabel(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "全部开启"
	}
	return "Enable All"
}

func notificationsHelperText(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "为你关注的每个频道设置。"
	}
	return "For every channel you follow."
}

func notificationsEmptyText(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "导入订阅后选择频道。"
	}
	return "Import subscriptions to choose channels."
}

func notificationsGroupSummary(locale string, enabled, total int) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return fmt.Sprintf("%d/%d 已启用", enabled, total)
	}
	return fmt.Sprintf("%d/%d enabled", enabled, total)
}

func notificationsToastEnabled(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "已开启通知"
	}
	return "Notifications enabled"
}

// containsID reports whether id appears in ids.
func containsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// addIDs adds targetIDs to ids without duplicates, preserving order.
func addIDs(ids []string, targetIDs []string) []string {
	seen := make(map[string]bool, len(ids)+len(targetIDs))
	out := make([]string, 0, len(ids)+len(targetIDs))
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range targetIDs {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// removeIDs removes all targetIDs from ids, preserving order.
func removeIDs(ids []string, targetIDs []string) []string {
	remove := make(map[string]bool, len(targetIDs))
	for _, id := range targetIDs {
		remove[id] = true
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !remove[id] {
			out = append(out, id)
		}
	}
	return out
}

// notificationsDeniedBanner offers the one useful action when macOS refused
// the app's notifications: the System Settings pane that allows them.
func (w *Window) notificationsDeniedBanner(c *ui.Context, t mui.Tokens) {
	ui.Row(c).FillWidth().Padding(mui.Space(2), settingsSegmentPadX).Gap(mui.Space(2)).
		AlignItems(ui.Center).Radius(mui.RadiusNotice).
		Background(t.Warning.Alpha(0.12)).Border(mui.Hairline, t.Warning.Alpha(0.28)).Children(func() {
		ui.Icon(c, mui.IconAlert).Size(settingsGlyph, settingsGlyph).TextColor(t.Warning)
		mui.Secondary.Apply(ui.Text(c, settingsCopy(c.Locale()).notificationsDenied)).
			TextColor(t.Warning).Grow(1).MaxLines(2).Wrap()
		w.settingsButton(c, t, "settings-open-notification-settings", settingsCopy(c.Locale()).openSystemSettings, nil, settingsButtonSecondary, true, "", func() {
			c.OpenURL("x-apple.systempreferences:com.apple.Notifications-Settings.extension")
		})
	})
}

// settingsPathField is one editable file path: 11.5 pt monospace on the
// surface, with the whole path in its tooltip. Every edit is saved at once, so
// closing the window or switching panes never loses it.
func (w *Window) settingsPathField(c *ui.Context, t mui.Tokens, key, label string, path *string) ui.Element {
	field := ui.TextInput(c.Key(key), path).Height(settingsControlH).PaddingX(mui.Space(2)).
		Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
		TextColor(t.Text).Label(label).Tooltip(*path).Grow(1).MinWidth(0).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	mui.MonospacePath.Apply(field)
	if field.Changed() {
		next := *path
		w.saveSettings(func(s *core.Settings) bool {
			switch key {
			case "settings-sync-path":
				if s.SyncPath == next {
					return false
				}
				s.SyncPath = next
			case "settings-backup-path":
				if s.BackupPath == next {
					return false
				}
				s.BackupPath = next
			}
			return true
		})
	}
	return field
}

// settingsSwitch is the board's 32 x 18 switch. MyGo draws it natively, with
// the platform's white knob and Reduce Motion honoured; the themed copy gives
// it the T0 accent instead of MyGo's default blue, so it matches the window.
func (w *Window) settingsSwitch(c *ui.Context, t mui.Tokens, key string, on *bool, label string) ui.Element {
	themed := *c.Theme()
	themed.Accent = t.Accent
	themed.AccentText = t.AccentText
	themed.InactiveAccent = t.Accent
	themed.Focus = t.Focus
	themed.FocusRingWidth = mui.FocusRing
	themed.FocusRingOffset = mui.FocusRingGap
	var sw ui.Element
	ui.Themed(c, &themed).Background(ui.Transparent).Shrink(0).Children(func() {
		sw = ui.Switch(c.Key(key), on).Size(settingsSwitchWidth, settingsSwitchHeight).Radius(settingsSwitchRadius).
			Shrink(0).Label(label).FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	})
	return sw
}

// settingsStepper is the 28 pt numeric stepper for the grid's column count: two
// 26 pt buttons around a 40 pt tabular value, as board B1 draws it.
func (w *Window) settingsStepper(c *ui.Context, t mui.Tokens, key string, value, lo, hi int, onChange func(int)) {
	clampValue := func(v int) int { return clampInt(v, lo, hi) }
	step := ui.Row(c).Height(settingsControlH).Shrink(0).AlignItems(ui.Center).
		Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).Clip()
	step.Children(func() {
		w.settingsStepperButton(c, t, key+"-minus", settingsCopy(c.Locale()).decrease, settingsIconMinus, value > lo, func() {
			onChange(clampValue(value - 1))
		})
		ui.Box(c).Width(settingsStepperValue).Height(settingsControlH).Center().
			BorderStartWidth(mui.Hairline).BorderEndWidth(mui.Hairline).BorderColor(t.BorderSoft).Children(func() {
			mui.Metadata.Apply(ui.Text(c, fmt.Sprintf("%d", value))).TextColor(t.Text)
		})
		w.settingsStepperButton(c, t, key+"-plus", settingsCopy(c.Locale()).increase, settingsIconPlus, value < hi, func() {
			onChange(clampValue(value + 1))
		})
	})
}

// settingsFontSizeStepper is the Reading pane's numeric point-size stepper:
// the same two-arrow control as the grid's, with its value written in points.
func (w *Window) settingsFontSizeStepper(c *ui.Context, t mui.Tokens, key, label string, value, lo, hi, step int, onChange func(int)) {
	words := settingsCopy(c.Locale())
	clampValue := func(v int) int { return clampInt(v, lo, hi) }
	stepper := ui.Row(c).Width(2*settingsStepperStep+settingsFontSizeValue+2*mui.Hairline).
		Height(settingsControlH).Shrink(0).AlignItems(ui.Center).
		Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).Clip()
	stepper.Children(func() {
		w.settingsStepperButton(c, t, key+"-minus", words.decrease+" "+label, settingsIconMinus, value > lo, func() {
			onChange(clampValue(value - step))
		})
		ui.Box(c).Width(settingsFontSizeValue).Height(settingsControlH).Center().
			BorderStartWidth(mui.Hairline).BorderEndWidth(mui.Hairline).BorderColor(t.BorderSoft).Children(func() {
			mui.Metadata.Apply(ui.Text(c, fmt.Sprintf("%d pt", value))).TextColor(t.Text)
		})
		w.settingsStepperButton(c, t, key+"-plus", words.increase+" "+label, settingsIconPlus, value < hi, func() {
			onChange(clampValue(value + step))
		})
	})
}

func (w *Window) settingsStepperButton(c *ui.Context, t mui.Tokens, key, label string, glyph *ui.SVG, enabled bool, onClick func()) {
	background := t.Surface
	if !enabled {
		background = t.SurfaceAlt
	}
	button := ui.ButtonBase(c.Key(key)).Width(settingsStepperStep).Height(settingsControlH).Center().
		Shrink(0).Background(background).Label(label).Cursor(ui.CursorPointer).
		FocusRingColor(t.Focus).FocusRingOffset(-mui.FocusRingGap)
	if !enabled {
		button.Disabled(true)
	}
	button.Children(func() {
		ui.Icon(c, glyph).Size(14, 14).TextColor(t.Muted)
	})
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if !enabled {
			return
		}
		if face, ok := buttonPressFace(button, t); ok {
			p.Fill(r, face, 0)
		}
	})
	if button.Clicked() {
		onClick()
	}
}

// settingsChoice is one option of the pop-up button.
type settingsChoice struct {
	value string
	label string
}

// settingsPopup is the 28 pt pop-up button: the chosen label and a chevron on
// a bordered surface, opening a token-styled list of choices. MyGo's
// SelectBase supplies the keyboard model: arrows to open and move, Enter and
// Space to choose, Escape to close.
func (w *Window) settingsPopup(c *ui.Context, t mui.Tokens, key string, width float32, choices []settingsChoice, selected *string) ui.Element {
	parts := ui.SelectBase(c.Key(key), selected)
	trigger := parts.Trigger.Height(settingsControlH).Width(width).Shrink(0).PaddingX(mui.Space(2)).
		Justify(ui.SpaceBetween).AlignItems(ui.Center).Label(*selected).
		Radius(mui.RadiusControl).Background(t.Surface).Border(mui.Hairline, t.Border).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	trigger.Children(func() {
		mui.Control.Apply(ui.Text(c, *selected)).TextColor(t.Text).SingleLine()
		ui.Icon(c, mui.IconChevronDown).Size(12, 12).TextColor(t.Muted)
	})
	trigger.Draw(func(p *ui.Painter, r ui.Rect) {
		if face, ok := buttonPressFace(trigger, t); ok {
			p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, face, mui.RadiusControl)
		}
	})
	parts.Popup(func(panel ui.Element) {
		panel.MinWidth(width).Padding(mui.Space(1)).Radius(mui.RadiusNotice).
			Background(t.Surface).Border(mui.Hairline, t.Border).
			Shadow(0, mui.ElevationOffsetY, mui.ElevationBlur, mui.ElevationSpread, t.Shadow)
		for _, choice := range choices {
			item := parts.Item(choice.value).Height(settingsControlH).Padding(0, settingsSegmentPadX).
				Radius(mui.RadiusControl).Justify(ui.Start).AlignItems(ui.Center)
			switch {
			case item.Highlighted():
				item.Background(t.AccentSoft)
			case choice.value == *selected:
				item.Background(t.SurfaceAlt)
			}
			item.Children(func() {
				color := t.Text
				if item.Highlighted() {
					color = t.Accent
				}
				mui.Control.Apply(ui.Text(c, choice.label)).TextColor(color).SingleLine()
			})
		}
	})
	return trigger
}

// settingsButtonKind selects one of the board's button faces.
type settingsButtonKind int

const (
	settingsButtonSecondary settingsButtonKind = iota
	settingsButtonDanger
)

// settingsButton is the board's 28 pt button: 13 pt label, a 6 pt radius, a
// 1 pt outline, 12 pt inner padding, and the 2 pt focus ring at its 3 pt
// offset. A dangerous button has no outline; hover and press paint a
// danger-tinted face instead.
func (w *Window) settingsButton(c *ui.Context, t mui.Tokens, key, label string, glyph *ui.SVG, kind settingsButtonKind, enabled bool, accessibleName string, onClick func()) ui.Element {
	background, border, text := t.Surface, t.Border, t.Text
	switch kind {
	case settingsButtonDanger:
		background, border, text = ui.Transparent, ui.Transparent, t.Danger
	}
	if !enabled {
		background, border, text = t.SurfaceAlt, t.Border, t.Muted
	}
	button := ui.ButtonBase(c.Key(key)).Height(settingsControlH).Shrink(0).AlignItems(ui.Center).
		Radius(mui.RadiusControl).Background(background).Border(mui.Hairline, border).TextColor(text).
		Cursor(ui.CursorPointer).Transition(mui.Fade).
		FocusRingColor(t.Focus).FocusRingOffset(mui.FocusRingGap)
	if label == "" {
		button.Width(settingsControlH).Padding(0)
	} else {
		button.Gap(settingsGlyphGap).Padding(0, mui.Space(3))
	}
	if !enabled {
		button.Disabled(true)
	}
	if accessibleName != "" {
		button.Label(accessibleName)
	}
	button.Children(func() {
		if glyph != nil {
			ui.Icon(c, glyph).Size(settingsGlyph, settingsGlyph)
		}
		if label != "" {
			mui.Control.Apply(ui.Text(c, label)).SingleLine()
		}
	})
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		if !enabled {
			return
		}
		switch {
		case button.Pressed():
			p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, settingsButtonPressedFace(t, kind), mui.RadiusControl)
		case button.Hovered():
			p.Fill(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, settingsButtonHoverFace(t, kind), mui.RadiusControl)
		}
	})
	if button.Clicked() && onClick != nil {
		onClick()
	}
	return button
}

func settingsButtonHoverFace(t mui.Tokens, kind settingsButtonKind) ui.Color {
	switch kind {
	case settingsButtonDanger:
		return t.Danger.Alpha(0.10)
	default:
		return t.SurfaceAlt
	}
}

func settingsButtonPressedFace(t mui.Tokens, kind settingsButtonKind) ui.Color {
	switch kind {
	case settingsButtonDanger:
		return t.Danger.Alpha(0.16)
	default:
		return t.BorderSoft
	}
}

// buttonPressFace returns the face a control paints over itself while pressed
// or hovered, for controls that draw their own outline.
func buttonPressFace(el ui.Element, t mui.Tokens) (ui.Color, bool) {
	switch {
	case el.Pressed():
		return t.BorderSoft, true
	case el.Hovered():
		return t.SurfaceAlt, true
	}
	return ui.Transparent, false
}

// validAPIKey accepts a YouTube Data API v3 key: 39 characters, the "AIza"
// prefix every key Google issues. It never returns the key itself.
func validAPIKey(key string) bool {
	return len(key) == 39 && strings.HasPrefix(key, "AIza")
}

// dialogParent is the window a sheet or alert attaches to: the Settings
// window when it invoked the dialog, otherwise the main window.
func (w *Window) dialogParent() *mygo.Window {
	if win := w.settingsWindow.win; win != nil && !win.IsDestroyed() {
		return win
	}
	return w.window
}

// helperInstalled reports whether the login item is on disk, which is the
// truth the pane shows rather than a remembered flag.
func helperInstalled() bool {
	_, err := os.Stat(helperLaunchAgentPath())
	return err == nil
}

// chooseSavePath asks where to write a destination file and returns the path,
// false when the panel was cancelled. Both choosers name files the app writes,
// so they use the save panel rather than one that only selects existing files.
func (w *Window) chooseSavePath(title, current, filterName, extension string) (string, bool) {
	defaultPath := current
	if defaultPath == "" {
		defaultPath = filepath.Join(os.Getenv("HOME"), "Downloads", title+"."+extension)
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      w.dialogParent(),
		Title:       title,
		DefaultPath: defaultPath,
		Filters:     []mygo.FileFilter{{Name: filterName, Extensions: []string{extension}}},
	})
	if err != nil || path == "" {
		return "", false
	}
	return path, true
}

// confirmEraseFavorites asks with the system's own alert before the one action
// that loses data. The Erase button is marked destructive, and Cancel is both
// the default and what Escape chooses.
func (w *Window) confirmEraseFavorites(c *ui.Context) {
	words := settingsCopy(frameLocale(c))
	count := len(w.app.Sync.Favorites)
	if count == 0 {
		return
	}
	plural := "favorites"
	if count == 1 {
		plural = "favorite"
	}
	message := fmt.Sprintf(words.eraseMessageFmt, count, plural)
	if localeIsChinese(frameLocale(c)) {
		message = fmt.Sprintf(words.eraseMessageFmt, count)
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             w.dialogParent(),
		Type:               mygo.MessageWarning,
		Title:              words.eraseTitle,
		Message:            message,
		Detail:             words.eraseDetail,
		Buttons:            []string{words.cancel, words.erase},
		DefaultButton:      0,
		CancelButton:       0,
		DestructiveButtons: []int{1},
	})
	if err != nil {
		w.toast(c, words.eraseFailed+err.Error(), true)
		return
	}
	if result.Button != 1 {
		return
	}
	if err := w.app.eraseFavorites(); err != nil {
		w.toast(c, words.eraseFailed+err.Error(), true)
		return
	}
	w.toast(c, words.favoritesErased, false)
	w.invalidateMainWindow()
	w.refreshSettingsWindow()
}

// eraseFavorites removes every favorite from the sync state and writes the
// file, taking a newer file from another device first so the erase does not
// drop its groups or read states.
func (a *App) eraseFavorites() error {
	a.settingsMu.RLock()
	syncPath := a.Settings.SyncPath
	device := a.DeviceID
	a.settingsMu.RUnlock()
	if current, err := core.LoadSyncWithConflicts(syncPath, device); err == nil && current.UpdatedAt > a.Sync.UpdatedAt {
		a.Sync = core.MergeSync(current, a.Sync)
	}
	a.Sync.Favorites = map[string]core.FavoriteRecord{}
	a.Sync.UpdatedAt = time.Now().UnixMilli()
	return a.SaveSync()
}

// postNotification shows one local notification and records a refusal, so the
// Notifications pane can offer System Settings instead of retrying forever.
// It reports whether the recorded permission state changed. The background
// helper's notifications arrive here too, through the local socket, so a
// refusal is remembered whichever process asked for the refresh.
func (a *App) postNotification(plan NotificationPlan) bool {
	err := showNotificationForApp(plan)
	if err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
		// A failure that is not a refusal - notifications unsupported in an
		// unbundled run, or the event loop stopping - says nothing about the
		// permission macOS recorded, so the pane keeps its answer.
		return false
	}
	denied := errors.Is(err, mygo.ErrNotificationsDenied)
	changed, _ := a.updateSettings(func(s *core.Settings) bool {
		if s.NotificationPermissionDenied == denied {
			return false
		}
		s.NotificationPermissionDenied = denied
		return true
	})
	return changed
}

// postNotification shows one notification and rebuilds the surfaces that report
// a refused permission.
func (w *Window) postNotification(plan NotificationPlan) {
	if !w.app.postNotification(plan) {
		return
	}
	w.settingsChanged()
	w.invalidateMainWindow()
	w.refreshSettingsWindow()
}

func toggleID(ids []string, id string, add bool) []string {
	out := []string{}
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	if add {
		out = append(out, id)
	}
	return out
}

func (w *Window) importOPML(c *ui.Context) {
	words := settingsCopy(frameLocale(c))
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      w.dialogParent(),
		Title:       words.importOPMLTitle,
		DefaultPath: filepath.Join(os.Getenv("HOME"), "Downloads"),
		Filters:     []mygo.FileFilter{{Name: "OPML", Extensions: []string{"opml", "xml"}}},
		Multiple:    true,
	})
	if err != nil {
		w.toast(c, words.importFailed+err.Error(), true)
		return
	}
	if len(paths) == 0 {
		return
	}
	if err := w.app.ImportOPMLPaths(paths); err != nil {
		w.toast(c, words.importFailed+err.Error(), true)
		return
	}
	w.toast(c, words.importedChannels, false)
	w.invalidateMainWindow()
	w.refreshSettingsWindow()
}

func (w *Window) restoreFavorites(c *ui.Context) {
	defaultPath := w.app.settingsSnapshot().BackupPath
	if defaultPath == "" {
		defaultPath = filepath.Join(os.Getenv("HOME"), "Downloads")
	}
	words := settingsCopy(frameLocale(c))
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      w.dialogParent(),
		Title:       words.restoreFavoritesTitle,
		DefaultPath: defaultPath,
		Filters:     []mygo.FileFilter{{Name: words.favoritesBackupFilter, Extensions: []string{"json"}}},
	})
	if err != nil {
		w.toast(c, words.restoreFailed+err.Error(), true)
		return
	}
	if len(paths) == 0 {
		return
	}
	changed, err := w.app.ImportFavorites(paths[0])
	if err != nil {
		w.toast(c, words.restoreFailed+err.Error(), true)
		return
	}
	if changed == 0 {
		w.toast(c, words.noNewerFavorites, false)
		return
	}
	restored := fmt.Sprintf(words.restoredFmt, changed, plural(changed))
	if localeIsChinese(frameLocale(c)) {
		restored = fmt.Sprintf(words.restoredFmt, changed)
	}
	w.toast(c, restored, false)
	w.invalidateMainWindow()
	w.refreshSettingsWindow()
}
