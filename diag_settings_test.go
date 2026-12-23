package main

import (
	"os"
	"strings"
	"testing"
)

func TestSampleProcessMemoryAndFormat(t *testing.T) {
	snap := sampleProcessMemory()
	if snap.Sys == 0 {
		t.Fatalf("expected non-zero Go runtime Sys, got %+v", snap)
	}
	if snap.RSSBytes == 0 {
		t.Fatalf("expected non-zero process RSS, got %+v", snap)
	}
	if got := formatBytesMIB(1024 * 1024); got != "1.0 MB" {
		t.Fatalf("expected 1.0 MB, got %q", got)
	}
}

func TestSettingsDiagDoesNotReferenceSyncOrSecrets(t *testing.T) {
	data, err := os.ReadFile("settings_diag.go")
	if err != nil {
		t.Fatalf("read settings_diag.go: %v", err)
	}
	src := string(data)
	forbidden := []string{
		"settings.YouTubeAPIKey",
		"settings.OpenCodeAPIKey",
		"settings.DeepSeekAPIKey",
		"wr_skey",
		"WeReadCookie",
		"sync.json",
	}
	for _, token := range forbidden {
		if strings.Contains(src, token) {
			t.Errorf("settings_diag.go must not reference %q", token)
		}
	}
}
