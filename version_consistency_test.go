package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// releaseVersion is the version this release's tag, assets and About pane must
// all report. It is asserted here so a bump cannot leave one declaration behind.
const releaseVersion = "0.1.0-beta.2"

func TestReleaseVersionDeclarationsMatch(t *testing.T) {
	manifest, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var parsed struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(manifest, &parsed); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if parsed.Version != releaseVersion {
		t.Errorf("mygo.json version = %q, want %q", parsed.Version, releaseVersion)
	}
	if got := appManifestVersion(); got != releaseVersion {
		t.Errorf("embedded manifest version = %q, want %q", got, releaseVersion)
	}
	if got := appVersionLine(); !strings.Contains(got, "v"+releaseVersion) {
		t.Errorf("About version line = %q, want it to contain v%s", got, releaseVersion)
	}

	gradle, err := os.ReadFile("android/app/build.gradle.kts")
	if err != nil {
		t.Fatalf("read android/app/build.gradle.kts: %v", err)
	}
	match := regexp.MustCompile(`(?m)^\s*versionName\s*=\s*"([^"]+)"`).FindSubmatch(gradle)
	if match == nil {
		t.Fatal("android/app/build.gradle.kts has no versionName")
	}
	if got := string(match[1]); got != releaseVersion {
		t.Errorf("android versionName = %q, want %q", got, releaseVersion)
	}

	notes, err := os.ReadFile(".github/release-notes.md")
	if err != nil {
		t.Fatalf("read .github/release-notes.md: %v", err)
	}
	notesText := string(notes)
	if !strings.HasPrefix(strings.TrimSpace(notesText), "# folio v"+releaseVersion) {
		t.Errorf("release notes title does not name v%s", releaseVersion)
	}
	for _, want := range []string{
		"youtube-reader-" + releaseVersion + "-arm64.dmg",
		"youtube-reader-" + releaseVersion + "-android.apk",
	} {
		if !strings.Contains(notesText, want) {
			t.Errorf("release notes missing asset name %q", want)
		}
	}
	if strings.Contains(notesText, "0.1.0-beta.1") {
		t.Errorf("release notes still mention the previous beta.1 version")
	}
	english := strings.Index(notesText, "## English")
	chinese := strings.Index(notesText, "## 简体中文")
	if english < 0 || chinese < 0 || english >= chinese {
		t.Errorf("release notes must be bilingual with English before Simplified Chinese")
	}
}
