package main

import (
	"github.com/egoist/mygo"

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
