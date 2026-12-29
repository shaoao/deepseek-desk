// Package mathrender turns TeX math into native mygo UI elements using the
// pure-Go Untie typesetter (no WebView, no JavaScript). It owns the embedded
// OpenType math font (NewCMMath-Book, GUST Font License) so the app binary is
// self-contained.
package mathrender

import (
	_ "embed"
	"fmt"
	"sync"

	"github.com/caelyreth/untie"
	untiemygo "github.com/caelyreth/untie/contrib/mygo"
	"github.com/caelyreth/untie/render"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

//go:embed assets/NewCMMath-Book.otf
var fontData []byte

// Metrics describes the sizing knobs chosen for DeepMac's chat typography.
const (
	BaseSize    float32 = 15
	DisplaySize float32 = 20
)

var (
	once     sync.Once
	renderer *untiemygo.Renderer
	initErr  error
)

// Default returns the process-wide renderer, initialising the font and cache
// on first use. It never returns nil; on failure the error explains why and
// the UI falls back to visible TeX source instead of disappearing.
func Default() (*untiemygo.Renderer, error) {
	once.Do(func() {
		if len(fontData) == 0 {
			initErr = fmt.Errorf("mathrender: embedded font is empty")
			return
		}
		fonts, err := untie.LoadMathFont(fontData, untie.WithFontID("newcm-math"))
		if err != nil {
			initErr = fmt.Errorf("mathrender: load font: %w", err)
			return
		}
		r, err := untiemygo.New(fonts, untiemygo.Options{
			Dialect:      untie.TeX,
			BaseSize:     BaseSize,
			DisplaySize:  DisplaySize,
			CacheEntries: 256,
			Draw: untiemygo.DrawOptions{
				Padding: 4,
				Align:   render.AlignCenter,
			},
		})
		if err != nil {
			initErr = fmt.Errorf("mathrender: init: %w", err)
			return
		}
		renderer = r
	})
	return renderer, initErr
}

// Bind installs inline ($...$) and block ($$...$$, \[...\]) math rendering on
// a markdown.Options value. The math font and typesetter are loaded lazily on
// the first formula actually rendered: the OpenType math font costs about
// 5 MB of parsed tables, and most conversations never contain a single
// formula, so paying for it at startup (every launch) was pure waste. On a
// failed load the markdown view keeps showing the TeX source, matching the
// behaviour when no callbacks are installed at all.
func Bind(opts *markdown.Options) bool {
	if opts == nil {
		return false
	}
	opts.Extensions |= parser.ExtMath | parser.ExtDollarMath
	opts.Math = func(c *ui.Context, source string) {
		r, err := Default()
		if err != nil || r == nil {
			ui.Text(c, source).FontSize(BaseSize).TextColor(c.Theme().Danger)
			return
		}
		r.DisplayMath(c, source)
	}
	opts.InlineMath = func(source string, size float32) (markdown.InlineObject, bool) {
		r, err := Default()
		if err != nil || r == nil {
			return markdown.InlineObject{}, false
		}
		return r.InlineMath(source, size)
	}
	return true
}

// CacheStat is a snapshot of the renderer's LRU cache for diagnostics.
type CacheStat struct {
	Entries int
	Hits    int
	Misses  int
}

// Stats reports cache counters, or zero values when the renderer is missing.
func Stats() CacheStat {
	r, _ := Default()
	if r == nil {
		return CacheStat{}
	}
	s := r.CacheStats()
	return CacheStat{Entries: s.Entries, Hits: s.Hits, Misses: s.Misses}
}

// Element renders one standalone formula, used by tests and any single-formula
// surfaces. mode is untie.Inline or untie.Display.
func Element(c *ui.Context, source string, display bool) ui.Element {
	r, err := Default()
	if err != nil || r == nil {
		return ui.Text(c, source).FontSize(BaseSize).TextColor(c.Theme().Danger)
	}
	if display {
		return r.DisplayMath(c, source)
	}
	return r.Element(c, source, untie.Inline)
}
