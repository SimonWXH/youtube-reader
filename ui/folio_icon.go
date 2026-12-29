package ui

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed folio-icon.png
var folioIconPNG []byte

var (
	folioIconOnce sync.Once
	folioIconImg  ui.ImageSource
)

// FolioIconBytes returns the embedded folio-icon.png bytes.
func FolioIconBytes() []byte {
	return folioIconPNG
}

// FolioIcon decodes and caches the embedded folio-icon.png as a ui.ImageSource
// for the topbar (16px), status popover (24px), and about panel (32px).
func FolioIcon() ui.ImageSource {
	folioIconOnce.Do(func() {
		if img, err := ui.DecodeImage(folioIconPNG); err == nil {
			folioIconImg = img
		}
	})
	return folioIconImg
}
