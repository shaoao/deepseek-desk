package markdown

import (
	"math"
	"sync"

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

// mdPenPt is one sample of a pen stroke's centerline and its half-width.
type mdPenPt struct{ x, y, hw float32 }

const mdPenMaxPts = 128

type mdPenScratch struct{ pts [mdPenMaxPts]mdPenPt }

var mdPenScratchPool = sync.Pool{New: func() any { return &mdPenScratch{} }}

func mdSmooth01(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v * v * (3 - 2*v)
}

func mdUnit(dx, dy float32) (float32, float32) {
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l < 1e-4 {
		return 0, 0
	}
	return dx / l, dy / l
}

// mdFillRibbon fills one closed pen body around pts, with round nib caps.
func mdFillRibbon(pt *ui.Painter, pts []mdPenPt, col ui.Color, round bool) {
	n := len(pts)
	if n < 2 || col.A == 0 {
		return
	}
	var p ui.Path
	p.Cap(ui.RoundCap).Join(ui.RoundJoin)
	tx, ty := mdUnit(pts[1].x-pts[0].x, pts[1].y-pts[0].y)
	nx, ny := -ty, tx
	hw := pts[0].hw
	if round && hw > 0.25 {
		const capSteps = 4
		for i := 0; i <= capSteps; i++ {
			a := -math.Pi/2 + math.Pi*float64(i)/capSteps
			ax := pts[0].x + nx*hw*float32(math.Sin(a)) - tx*hw*float32(math.Cos(a))
			ay := pts[0].y + ny*hw*float32(math.Sin(a)) - ty*hw*float32(math.Cos(a))
			if i == 0 {
				p.MoveTo(ax, ay)
			} else {
				p.LineTo(ax, ay)
			}
		}
	} else {
		p.MoveTo(pts[0].x+nx*hw, pts[0].y+ny*hw)
	}
	for i := 0; i < n; i++ {
		var dx, dy float32
		switch {
		case i == 0:
			dx, dy = pts[1].x-pts[0].x, pts[1].y-pts[0].y
		case i == n-1:
			dx, dy = pts[n-1].x-pts[n-2].x, pts[n-1].y-pts[n-2].y
		default:
			dx, dy = pts[i+1].x-pts[i-1].x, pts[i+1].y-pts[i-1].y
		}
		ux, uy := mdUnit(dx, dy)
		p.LineTo(pts[i].x-uy*pts[i].hw, pts[i].y+ux*pts[i].hw)
	}
	last := pts[n-1]
	tx, ty = mdUnit(last.x-pts[n-2].x, last.y-pts[n-2].y)
	nx, ny = -ty, tx
	hw = last.hw
	if round && hw > 0.25 {
		const capSteps = 4
		for i := 0; i <= capSteps; i++ {
			a := math.Pi * float64(i) / capSteps
			ax := last.x + nx*hw*float32(math.Cos(a)) + tx*hw*float32(math.Sin(a))
			ay := last.y + ny*hw*float32(math.Cos(a)) + ty*hw*float32(math.Sin(a))
			p.LineTo(ax, ay)
		}
	} else {
		p.LineTo(last.x-nx*hw, last.y-ny*hw)
	}
	for i := n - 1; i >= 0; i-- {
		var dx, dy float32
		switch {
		case i == 0:
			dx, dy = pts[1].x-pts[0].x, pts[1].y-pts[0].y
		case i == n-1:
			dx, dy = pts[n-1].x-pts[n-2].x, pts[n-1].y-pts[n-2].y
		default:
			dx, dy = pts[i+1].x-pts[i-1].x, pts[i+1].y-pts[i-1].y
		}
		ux, uy := mdUnit(dx, dy)
		p.LineTo(pts[i].x+uy*pts[i].hw, pts[i].y-ux*pts[i].hw)
	}
	p.Close()
	pt.FillPath(&p, col)
}

// mdPenLine paints one smooth, pressure-varied pen line as a single ribbon.
// The centerline uses three gentle integer harmonics, so it never breaks or
// steps between sections, and its ends fade to round nib tips.
func mdPenLine(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color, wobble float32, seed uint32, taper bool) {
	if width <= 0 || col.A == 0 {
		return
	}
	dx, dy := x1-x0, y1-y0
	ln := float32(math.Hypot(float64(dx), float64(dy)))
	if ln < 0.75 {
		handDab(pt, x0, y0, width, col)
		return
	}
	ux, uy := dx/ln, dy/ln
	nx, ny := -uy, ux
	n := int(ln/9) + 2
	if n < 6 {
		n = 6
	}
	if n > mdPenMaxPts-4 {
		n = mdPenMaxPts - 4
	}
	sign := float32(1)
	if mdNoise(seed, 71) < 0 {
		sign = -1
	}
	a1 := wobble * sign * (0.62 + 0.16*mdNoise(seed, 11))
	a2 := wobble * 0.20 * mdNoise(seed, 23)
	a3 := wobble * 0.08 * mdNoise(seed, 37)
	ph1 := mdNoise(seed, 41) * 1.4
	ph2 := mdNoise(seed, 43) * 2.1
	tip := float32(1)
	taperFrac := float32(0)
	if taper {
		tip = 0.36
		dist := ln * 0.09
		if dist > 11 {
			dist = 11
		}
		if dist < 2.2 {
			dist = 2.2
		}
		if dist > ln*0.32 {
			dist = ln * 0.32
		}
		taperFrac = dist / ln
	}
	buf := mdPenScratchPool.Get().(*mdPenScratch)
	defer mdPenScratchPool.Put(buf)
	for i := 0; i < n; i++ {
		t := float32(i) / float32(n-1)
		ang := math.Pi * float64(t)
		d := a1*float32(math.Sin(ang)) + a2*float32(math.Sin(2*ang)) + a3*float32(math.Sin(3*ang))
		cx := x0 + dx*t + nx*d
		cy := y0 + dy*t + ny*d
		k := 1 + 0.16*float32(math.Sin(2*ang+float64(ph1))) + 0.065*float32(math.Sin(4*ang+float64(ph2)))
		if taper && taperFrac > 0 {
			e := mdSmooth01(t/taperFrac) * mdSmooth01((1-t)/taperFrac)
			k *= tip + (1-tip)*e
		}
		if k < 0.3 {
			k = 0.3
		}
		buf.pts[i] = mdPenPt{x: cx, y: cy, hw: 0.5 * width * k}
	}
	mdFillRibbon(pt, buf.pts[:n], col, true)
}

// handLineH paints a flowing horizontal pen line.
func handLineH(pt *ui.Painter, x0, x1, y, width float32, col ui.Color, wobble float32, seed uint32) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	mdPenLine(pt, x0, y, x1, y, width, col, wobble, seed, true)
}

// handLineV paints a flowing vertical pen line.
func handLineV(pt *ui.Painter, x, y0, y1, width float32, col ui.Color, wobble float32, seed uint32) {
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	mdPenLine(pt, x, y0, x, y1, width, col, wobble, seed, true)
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

// handCheckStroke paints one leg of a hand-drawn check mark as a smooth
// tapered ribbon with a round nib.
func handCheckStroke(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color) {
	seed := uint32(math.Float32bits(x0))*29 + uint32(math.Float32bits(y0))*13 +
		uint32(math.Float32bits(x1))*5 + uint32(math.Float32bits(y1))
	mdPenLine(pt, x0, y0, x1, y1, width, col, 0.22, seed, false)
}
