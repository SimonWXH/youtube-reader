package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

//go:embed extensions/firefox-read-later/signed/youtube-reader-read-later-1.0.0-signed.xpi
var firefoxExtensionXPI []byte

const (
	firefoxExtensionFileName  = "youtube-reader-read-later-1.0.0-signed.xpi"
	firefoxExtensionVersion   = "1.0.0"
	firefoxExtensionHealthURL = "http://" + defaultReadLaterReceiverAddr + "/health"
)

// Seams so tests can verify extraction, Finder reveal, and receiver health
// checks without launching Finder or depending on port 17832.
var (
	firefoxExtensionAppDir     = appDir
	firefoxExtensionRevealFunc = func(path string) error {
		return exec.Command("open", "-R", path).Start()
	}
	firefoxExtensionHealthClient = &http.Client{Timeout: 2 * time.Second}
	firefoxExtensionHealthTarget = firefoxExtensionHealthURL
	firefoxExtensionCheckStart   = func(job func()) { go job() }
	firefoxExtensionCheckDeliver = mygo.RunOnMain
)

func firefoxExtensionInstallPath(baseDir string) string {
	return filepath.Join(strings.TrimSpace(baseDir), "extensions", firefoxExtensionFileName)
}

// ensureFirefoxExtensionFile writes the embedded Mozilla-signed XPI into the
// app support extensions directory when missing or stale, returning its path.
func ensureFirefoxExtensionFile(baseDir string) (string, error) {
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		return "", errors.New("application support directory is empty")
	}
	if len(firefoxExtensionXPI) == 0 {
		return "", errors.New("embedded Firefox extension is empty")
	}
	dest := firefoxExtensionInstallPath(baseDir)
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create extensions folder: %w", err)
	}
	if existing, err := os.ReadFile(dest); err == nil && bytes.Equal(existing, firefoxExtensionXPI) {
		return dest, nil
	}
	tmp, err := os.CreateTemp(dir, ".firefox-ext-*.xpi")
	if err != nil {
		return "", fmt.Errorf("create temp extension file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(firefoxExtensionXPI); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write extension file: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("chmod extension file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close extension file: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return "", fmt.Errorf("move extension file into place: %w", err)
	}
	cleanup = false
	return dest, nil
}

func checkReadLaterReceiverHealth(healthURL string) error {
	healthURL = strings.TrimSpace(healthURL)
	if healthURL == "" {
		healthURL = firefoxExtensionHealthURL
	}
	resp, err := firefoxExtensionHealthClient.Get(healthURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("invalid health reply: %w", err)
	}
	if !payload.OK {
		return errors.New("receiver reported not ok")
	}
	return nil
}

func (w *Window) startFirefoxReceiverHealthCheck() {
	if w.settingsWindow.firefoxHealthState == "checking" {
		return
	}
	w.settingsWindow.firefoxHealthState = "checking"
	w.settingsWindow.firefoxHealthErr = ""
	w.refreshSettingsWindow()
	target := firefoxExtensionHealthTarget
	firefoxExtensionCheckStart(func() {
		err := checkReadLaterReceiverHealth(target)
		firefoxExtensionCheckDeliver(func() {
			if err != nil {
				w.settingsWindow.firefoxHealthState = "error"
				w.settingsWindow.firefoxHealthErr = err.Error()
			} else {
				w.settingsWindow.firefoxHealthState = "ok"
				w.settingsWindow.firefoxHealthErr = ""
			}
			w.refreshSettingsWindow()
		})
	})
}
