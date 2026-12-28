package markdown

import (
	"math"

	"github.com/egoist/mygo/ui"
)

func mdNoise(seed uint32, i int) float32 {
	h := seed*1664525 + uint32(i+1)*1013904223 + 0x9E3779B9
	h ^= h >> 16
	h *= 0x7FEB352D
	h ^= h >> 15
	h *= 0x846CA68B
	h ^= h >> 16
	return float32(h&0xFFFFFF)/float32(0xFFFFFF)*2 - 1
}

// handLineH paints a slightly bowed, pressure-varied pen stroke with
// rounded fill segments. Two gentle harmonics keep it natural without
// allocating path masks on large tables.
func handLineH(pt *ui.Painter, x0, x1, y, width float32, col ui.Color, wobble float32, seed uint32) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	ln := x1 - x0
	if ln < 2 || width <= 0 || col.A == 0 {
		return
	}
	segs := int(ln/30) + 2
	if segs < 2 {
		segs = 2
	}
	if segs > 18 {
		segs = 18
	}
	sign := float32(1)
	if mdNoise(seed, 71) < 0 {
		sign = -1
	}
	phase := mdNoise(seed, 23) * 1.6
	bow := wobble * sign * 1.02
	at := func(t float32, idx int) float32 {
		wave := float32(math.Sin(math.Pi*2.3*float64(t) + float64(phase)))
		return y + bow*float32(math.Sin(math.Pi*float64(t))) + wobble*0.32*wave +
			mdNoise(seed+uint32(idx)*7, 3)*wobble*0.28
	}
	press := func(t float32, idx int) float32 {
		k := 1 + 0.22*float32(math.Sin(float64(t)*math.Pi*2.1+float64(phase)*0.6)) +
			mdNoise(seed+uint32(idx)*13, 9)*0.12
		if t < 0.08 || t > 0.92 {
			k *= 0.85
		}
		return k
	}
	for i := 0; i < segs; i++ {
		t0 := float32(i) / float32(segs)
		t1 := float32(i+1) / float32(segs)
		ya, yb := at((t0+t1)/2, i), at(t1, i+1)
		if i == 0 {
			ya = at(t0, i)
		}
		if i == segs-1 {
			yb = at(t1, i+1)
		}
		sx := x0 + ln*t0
		sw := ln*(t1-t0) + width*0.85
		if i > 0 {
			sx -= width * 0.35
			sw += width * 0.35
		}
		pw := width * press((t0+t1)/2, i)
		top, bot := ya, yb
		if top > bot {
			top, bot = bot, top
		}
		pt.Fill(ui.Rect{X: sx, Y: top - pw/2, W: sw, H: (bot - top) + pw}, col, pw*0.46)
	}
}

func handLineV(pt *ui.Painter, x, y0, y1, width float32, col ui.Color, wobble float32, seed uint32) {
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	ln := y1 - y0
	if ln < 2 || width <= 0 || col.A == 0 {
		return
	}
	segs := int(ln/30) + 2
	if segs < 2 {
		segs = 2
	}
	if segs > 18 {
		segs = 18
	}
	sign := float32(1)
	if mdNoise(seed+19, 72) < 0 {
		sign = -1
	}
	phase := mdNoise(seed+19, 23) * 1.6
	bow := wobble * sign * 1.02
	at := func(t float32, idx int) float32 {
		wave := float32(math.Sin(math.Pi*2.3*float64(t) + float64(phase)))
		return x + bow*float32(math.Sin(math.Pi*float64(t))) + wobble*0.32*wave +
			mdNoise(seed+uint32(idx)*11, 5)*wobble*0.28
	}
	press := func(t float32, idx int) float32 {
		k := 1 + 0.22*float32(math.Sin(float64(t)*math.Pi*2.1+float64(phase)*0.6)) +
			mdNoise(seed+uint32(idx)*13, 9)*0.12
		if t < 0.08 || t > 0.92 {
			k *= 0.85
		}
		return k
	}
	for i := 0; i < segs; i++ {
		t0 := float32(i) / float32(segs)
		t1 := float32(i+1) / float32(segs)
		xa, xb := at((t0+t1)/2, i), at(t1, i+1)
		if i == 0 {
			xa = at(t0, i)
		}
		if i == segs-1 {
			xb = at(t1, i+1)
		}
		sy := y0 + ln*t0
		sh := ln*(t1-t0) + width*0.85
		if i > 0 {
			sy -= width * 0.35
			sh += width * 0.35
		}
		pw := width * press((t0+t1)/2, i)
		lft, rgt := xa, xb
		if lft > rgt {
			lft, rgt = rgt, lft
		}
		pt.Fill(ui.Rect{X: lft - pw/2, Y: sy, W: (rgt - lft) + pw, H: sh}, col, pw*0.46)
	}
}

func handRuleElement(c *ui.Context, col ui.Color, height, marginTop, marginBottom float32, seed uint32) ui.Element {
	box := ui.Box(c).Height(height).AlignSelf(ui.Stretch).IgnoreInput(true).
		Margin(marginTop, 0, marginBottom, 0)
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 8 {
			return
		}
		handLineH(pt, r.X+1, r.X+r.W-1, r.Y+r.H/2, 1.35, col, 1.35, seed)
	})
	return box
}

func handDab(pt *ui.Painter, x, y, size float32, col ui.Color) {
	pt.Fill(ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, col, size*0.45)
}

func handCheckStroke(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color) {
	dx, dy := x1-x0, y1-y0
	n := int(math.Hypot(float64(dx), float64(dy))/(float64(width)*0.5)) + 1
	if n < 1 {
		n = 1
	}
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		handDab(pt, x0+dx*t, y0+dy*t, width, col)
	}
}
