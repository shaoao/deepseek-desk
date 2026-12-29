package appui

import (
	"fmt"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// activePalette resolves the settings theme + system appearance for a view
// build and keeps the process-wide paper flag in sync for standalone paint
// callbacks (code blocks, citations, renderers).
func (a *App) activePalette(sysDark bool, st model.Settings) (p palette, di int) {
	di = themeIndex(sysDark, st.Theme)
	p = a.pals[di]
	p.uiFont = st.FontFamily
	p.codeFont = st.CodeFont
	if p.codeFont == "" {
		p.codeFont = defaultCodeFont
	}
	acc := effectiveAccent(st, p.paper)
	a.accentID = acc
	p.accent = accentFor(acc, p.dark)
	p.accentHover = accentHoverFor(acc, p.dark)
	p.accentInk = accentInkFor(p.accent)
	if p.paper {
		// Butter-yellow sticky note: friendly against the ivory sketchbook.
		p.userBubble = p.noteButter
	} else if p.dark {
		p.userBubble = p.accent.Alpha(0.16)
	} else {
		p.userBubble = p.accent.Alpha(0.16)
	}
	a.paperActive = p.paper
	a.themes[di].Font = st.FontFamily
	a.syncWindowBG(p)
	return p, di
}

// syncWindowBG matches the native window's backing color to the active theme
// so resizing or revealing the window never flashes white/black behind the
// page.
func (a *App) syncWindowBG(p palette) {
	next := fmt.Sprintf("#%02x%02x%02x", p.bg.R, p.bg.G, p.bg.B)
	if next == a.winBG {
		return
	}
	a.winBG = next
	if a.win != nil && !a.win.IsDestroyed() {
		_ = a.win.SetBackgroundColor(next)
	}
}

// paperBackdrop paints the hand-drawn theme's sketchbook sheet: warm ivory
// paper, a very soft daylight falloff, a faint dot grid, sparse laid-paper
// fibres and a few pulp flecks. It is a single cached layer, so the whole
// sheet is rasterized once and every later frame composites one bitmap — no
// live noise, no blur, no per-frame shader.
func (a *App) paperBackdrop(c *ui.Context, p palette) ui.Element {
	bg := ui.Box(c).Key("paper-backdrop").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		IgnoreInput(true).ZIndex(-1).Cache()
	bg.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 2 || r.H < 2 {
			return
		}
		pt.Fill(r, p.bg, 0)
		// Daylight from the upper left: a barely-there warm highlight that
		// fades into a slightly toasted bottom-right corner.
		pt.FillGradient(r, ui.LinearGradient{
			Angle: 155,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 252, 244, 0.58), At: 0},
				{Color: ui.RGBA(255, 252, 244, 0.10), At: 0.42},
				{Color: ui.RGBA(172, 144, 100, 0.075), At: 1},
			},
		}, 0)
		// Sketchbook dot grid: 26 pt pitch, tiny graphite points so written
		// content still sits on a calm surface. Rasterized once in the cache.
		const pitch = float32(26)
		dotCol := p.ink.Alpha(0.085)
		for yy := r.Y + 15; yy < r.Y+r.H; yy += pitch {
			for xx := r.X + 15; xx < r.X+r.W; xx += pitch {
				pt.Fill(ui.Rect{X: xx - 0.85, Y: yy - 0.85, W: 1.7, H: 1.7}, dotCol, 0.85)
			}
		}
		// Sparse laid-paper fibres. Fixed seed keeps the sheet perfectly
		// stable between launches and sizes.
		seed := uint32(0x9E3779B9)
		rnd := func() float32 {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			return float32(seed&0xFFFF) / 65535
		}
		area := r.W * r.H
		fibres := int(area / 8800)
		if fibres < 40 {
			fibres = 40
		}
		if fibres > 150 {
			fibres = 150
		}
		for i := 0; i < fibres; i++ {
			x := r.X + rnd()*r.W
			y := r.Y + rnd()*r.H
			ln := 5 + rnd()*20
			ang := (rnd() - 0.5) * 0.9
			dx, dy := ln*ang, ln*(0.78+rnd()*0.22)
			if rnd() < 0.35 {
				dx, dy = ln*(0.8+rnd()*0.5), (rnd()-0.5)*1.2
			}
			col := ui.RGBA(126, 99, 62, 0.026+rnd()*0.032)
			if rnd() < 0.42 {
				col = ui.RGBA(255, 253, 247, 0.26+rnd()*0.26)
			}
			pt.Line(x, y, x+dx, y+dy, 0.65, col)
		}
		// Tiny bark flecks in the pulp: sparse, irregular and slightly darker.
		flecks := fibres / 4
		if flecks < 14 {
			flecks = 14
		}
		for i := 0; i < flecks; i++ {
			x := r.X + rnd()*r.W
			y := r.Y + rnd()*r.H
			w := 1.1 + rnd()*1.7
			h := 0.8 + rnd()*1.1
			pt.Fill(ui.Rect{X: x, Y: y, W: w, H: h},
				ui.RGBA(108, 81, 46, 0.03+rnd()*0.048), 0.8)
		}
	})
	return bg
}

// paperCard returns a matte paper surface for floating panels: solid raised
// stock, hairline border and a soft warm shadow instead of live blur.
func paperPanel(el ui.Element, p palette, radius float32) ui.Element {
	if !p.paper {
		return el
	}
	el = el.Background(p.surface).Border(1, p.borderStrong).Radius(radius)
	return el.Shadow(0, 14, 36, 0, shadowColor(p, 0.18))
}

// scrimColorA tints modal backdrops: neutral black for the flat themes, warm
// umber for paper so dialogs dim like a lamp lowered over a desk.
func scrimColorA(p palette, a float32) ui.Color {
	if p.paper {
		return ui.RGBA(44, 33, 18, clamp01(a*1.02))
	}
	return ui.RGBA(0, 0, 0, a)
}
