package appui

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The app icon doubles as the sidebar brand mark. It is embedded so the
// brand header draws the exact same artwork as the bundle icon without
// touching the filesystem. The UI copy is pre-scaled to 128 px (shown at
// 30 pt, so 64 px at 2x): decoding the 1024 px master into a 4 MB RGBA
// bitmap just to draw a 30 pt badge wasted several megabytes for the whole
// life of the process. The 1024 px master stays in renderassets/appicon.png
// for packaging the .icns.
//
//go:embed renderassets/appicon-ui.png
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
