//go:build darwin

package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	avifConvertTime = 10 * time.Second
)

var avifConvertSem = make(chan struct{}, 2)

// convertAVIFToPNG transcodes an AVIF image into PNG using macOS ImageIO via sips
// because mygo's bitmap decoder supports PNG/JPEG/GIF/BMP/WebP/SVG but not AVIF.
func convertAVIFToPNG(ctx context.Context, data []byte) ([]byte, bool) {
	if len(data) == 0 || len(data) > avifMaxInputBytes {
		return nil, false
	}
	select {
	case avifConvertSem <- struct{}{}:
		defer func() { <-avifConvertSem }()
	case <-ctx.Done():
		return nil, false
	}

	dir, err := os.MkdirTemp("", "folio-avif-*")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(dir)

	inPath := filepath.Join(dir, "in.avif")
	outPath := filepath.Join(dir, "out.png")
	if err := os.WriteFile(inPath, data, 0o600); err != nil {
		return nil, false
	}

	runCtx, cancel := context.WithTimeout(ctx, avifConvertTime)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "/usr/bin/sips", "-s", "format", "png", inPath, "--out", outPath)
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	out, err := os.ReadFile(outPath)
	if err != nil || len(out) == 0 {
		return nil, false
	}
	return out, true
}
