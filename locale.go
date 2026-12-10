package main

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	// MyGo's own words (menu roles, file dialogs, controls) are translated
	// in packages of their own, and an app links the packages of the
	// languages it ships. The interface's English is always linked.
	_ "github.com/egoist/mygo/locales/zh-Hans"
)

// appLanguages are the languages the interface is written in, its own first.
// MyGo shows a reader the language of theirs it matches best, and English,
// the first, when the system asks for neither.
var appLanguages = []string{"en", "zh-Hans"}

// declareLanguages tells MyGo what the app is written in, before the first
// window is made. Without the declaration MyGo matches the system's languages
// against none and keeps the interface English whatever the system asks for.
func declareLanguages() {
	mygo.App.SetLanguages(appLanguages...)
}

// effectiveLocale is the language the interface shows now, for surfaces that
// build outside a frame: the menu bar, the status item, and dialogs. It is
// English while the app is not ready, as the default fall-back is.
var effectiveLocale = func() string {
	if !mygo.App.IsReady() {
		return "en"
	}
	return mygo.App.Locale()
}

// localeIsChinese reports whether locale names the shipped Simplified
// Chinese interface.
func localeIsChinese(locale string) bool {
	return strings.HasPrefix(strings.ToLower(locale), "zh")
}

// frameLocale is a frame's language, or the shown language when the caller
// has no frame (a menu command).
func frameLocale(c *ui.Context) string {
	if c == nil {
		return effectiveLocale()
	}
	return c.Locale()
}
