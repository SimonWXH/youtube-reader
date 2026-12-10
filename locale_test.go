package main

import (
	"testing"

	"github.com/egoist/mygo/i18n"
)

// TestTheSystemLanguageResolvesToTheInterfaceLanguage guards the defect these
// declarations fix: MyGo matches the system's languages only against the
// languages the app is written in, so before them a zh-Hans system read the
// English interface, and now it reads the Chinese one, as AGENTS.md and
// README.md say.
func TestTheSystemLanguageResolvesToTheInterfaceLanguage(t *testing.T) {
	// MyGo shows the best match, and the app's own language, the
	// declaration's first, when nothing matches.
	if appLanguages[0] != "en" {
		t.Fatalf("the app's own language is %q, want English", appLanguages[0])
	}
	for _, c := range []struct {
		system []string
		want   string
	}{
		{[]string{"zh-Hans"}, "zh-Hans"},
		{[]string{"zh-Hans-CN", "en-US"}, "zh-Hans"},
		{[]string{"en-GB"}, "en"},
		// Nothing matches: the app shows its own language, English.
		{[]string{"fr-FR"}, ""},
		{[]string{"de"}, ""},
	} {
		if got := i18n.Match(c.system, appLanguages); got != c.want {
			t.Errorf("system %v matches %q, want %q", c.system, got, c.want)
		}
	}
}

// TestLanguageOptionsOfferTheSystemAndBothLanguages checks the language
// popup's options and their round trip: choosing one asks MyGo for the tag it
// names, and that tag shows as the same option again.
func TestLanguageOptionsOfferTheSystemAndBothLanguages(t *testing.T) {
	want := []struct{ label, tag string }{
		{"System", ""},
		{"English", "en"},
		{"简体中文", "zh-Hans"},
	}
	choices := languageChoices()
	if len(choices) != len(want) {
		t.Fatalf("language options = %+v, want %d", choices, len(want))
	}
	for i, w := range want {
		if choices[i].value != w.label || choices[i].label != w.label {
			t.Errorf("option %d = %+v, want label and value %q", i, choices[i], w.label)
		}
		if got := languageChoiceLocale(choices[i].label); got != w.tag {
			t.Errorf("option %q asks MyGo for %q, want %q", choices[i].label, got, w.tag)
		}
		if got := languageChoiceLabel(w.tag); got != w.label {
			t.Errorf("chosen %q shows as %q, want %q", w.tag, got, w.label)
		}
	}
	// A language an older build saved and this one does not ship falls back to
	// the system's option, whose choice forgets it.
	if got := languageChoiceLabel("de"); got != languageSystem {
		t.Errorf("a saved unsupported language shows as %q, want %q", got, languageSystem)
	}
}
