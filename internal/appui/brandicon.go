package appui

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The app icon doubles as the sidebar brand mark. It is embedded so the
// brand header draws the exact same artwork as the bundle icon without
// touching the filesystem.
//
//go:embed renderassets/appicon.png
var appIconPNG []byte

var (
	appIconOnce sync.Once
	appIconSrc  ui.ImageSource
)

func appIconSource() ui.ImageSource {
	appIconOnce.Do(func() {
		if src, err := ui.DecodeImage(appIconPNG); err == nil {
			appIconSrc = src
		}
	})
	return appIconSrc
}
