package appui

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Hand-drawn language for the 「手账」 theme.
//
// Everything here is vector drawing through Mygo's Path API: no bitmaps, no
// blur and no per-frame noise. Wobble is deterministic (seeded), so strokes
// stay still between frames and only the content that actually changes gets
// repainted. Paths come from a small pool so steady-state allocation stays
// near zero.

type handLineStyle uint8

const (
	handLineSoft handLineStyle = iota
	handLineNormal
	handLineStrong
	handLineAccent
)

var (
	handPathPool = sync.Pool{New: func() any { return &ui.Path{} }}
	// handDoodleClock anchors the tiny pencil-scribble loading animation.
	handDoodleClock = time.Now()
)

func withHandPath(fn func(*ui.Path)) {
	p := handPathPool.Get().(*ui.Path)
	p.Reset()
	fn(p)
	handPathPool.Put(p)
}

// handNoise returns a deterministic value in [-1, 1] for seed + index.
func handNoise(seed uint32, i int) float32 {
	h := seed*1664525 + uint32(i+1)*1013904223 + 0x9E3779B9
	h ^= h >> 16
	h *= 0x7FEB352D
	h ^= h >> 15
	h *= 0x846CA68B
	h ^= h >> 16
	return float32(h&0xFFFFFF)/float32(0xFFFFFF)*2 - 1
}

func colAlpha(c ui.Color) float32 { return float32(c.A) / 255 }

// handPt is one sample of a pen stroke's centerline: its position plus the
// half-width of the ink at that point. A stroke is painted as one closed
// ribbon around a smooth centerline, so changes in direction and pressure
// flow continuously instead of being stitched together from segments.
type handPt struct{ x, y, hw float32 }

const handMaxPts = 128

type handScratch struct{ pts [handMaxPts]handPt }

var handScratchPool = sync.Pool{New: func() any { return &handScratch{} }}

func handSmooth01(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v * v * (3 - 2*v)
}

func handUnit(dx, dy float32) (float32, float32) {
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l < 1e-4 {
		return 0, 0
	}
	return dx / l, dy / l
}

// handFillRibbon fills one closed pen body around pts. Normals follow the
// smoothed tangent at every sample, and round caps close the two ends with
// a real nib tip rather than a squared-off block.
func handFillRibbon(pt *ui.Painter, pts []handPt, col ui.Color, round bool) {
	n := len(pts)
	if n < 2 || col.A == 0 {
		return
	}
	withHandPath(func(path *ui.Path) {
		tx, ty := handUnit(pts[1].x-pts[0].x, pts[1].y-pts[0].y)
		nx, ny := -ty, tx
		hw := pts[0].hw
		if round && hw > 0.25 {
			const capSteps = 4
			for i := 0; i <= capSteps; i++ {
				a := -math.Pi/2 + math.Pi*float64(i)/capSteps
				ax := pts[0].x + nx*hw*float32(math.Sin(a)) - tx*hw*float32(math.Cos(a))
				ay := pts[0].y + ny*hw*float32(math.Sin(a)) - ty*hw*float32(math.Cos(a))
				if i == 0 {
					path.MoveTo(ax, ay)
				} else {
					path.LineTo(ax, ay)
				}
			}
		} else {
			path.MoveTo(pts[0].x+nx*hw, pts[0].y+ny*hw)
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
			ux, uy := handUnit(dx, dy)
			path.LineTo(pts[i].x-uy*pts[i].hw, pts[i].y+ux*pts[i].hw)
		}
		last := pts[n-1]
		tx, ty = handUnit(last.x-pts[n-2].x, last.y-pts[n-2].y)
		nx, ny = -ty, tx
		hw = last.hw
		if round && hw > 0.25 {
			const capSteps = 4
			for i := 0; i <= capSteps; i++ {
				a := math.Pi * float64(i) / capSteps
				ax := last.x + nx*hw*float32(math.Cos(a)) + tx*hw*float32(math.Sin(a))
				ay := last.y + ny*hw*float32(math.Cos(a)) + ty*hw*float32(math.Sin(a))
				path.LineTo(ax, ay)
			}
		} else {
			path.LineTo(last.x-nx*hw, last.y-ny*hw)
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
			ux, uy := handUnit(dx, dy)
			path.LineTo(pts[i].x+uy*pts[i].hw, pts[i].y-ux*pts[i].hw)
		}
		path.Close()
		pt.FillPath(path, col)
	})
}

// handPressPhases anchors the slow swell of pen pressure along a stroke or
// around a whole frame loop.
type handPressPhases struct{ p1, p2, p3 float32 }

func handPhases(seed uint32) handPressPhases {
	return handPressPhases{
		p1: handNoise(seed, 101) * 2 * math.Pi,
		p2: handNoise(seed, 103) * 2 * math.Pi,
		p3: handNoise(seed, 107) * 2 * math.Pi,
	}
}

// at returns the pressure factor at s (0..1 along the stroke or the frame's
// perimeter). Every piece of a frame samples the same function, so widths
// agree exactly where an edge meets a rounded corner.
func (ph handPressPhases) at(s float32) float32 {
	ang := 2 * math.Pi * float64(s)
	k := 1 +
		0.15*float32(math.Sin(ang+float64(ph.p1))) +
		0.06*float32(math.Sin(2*ang+float64(ph.p2))) +
		0.025*float32(math.Sin(3*ang+float64(ph.p3)))
	if k < 0.55 {
		k = 0.55
	}
	return k
}

// handStrokeLineFull paints one flowing pen line between two points. The
// centerline is a continuous curve of three low harmonics whose
// displacement vanishes at both endpoints, so straight sections can meet
// rounded corners without any visible seam or step. Width follows ph along
// [s0, s0+ds], and (for standalone strokes) narrows smoothly into round nib
// tips.
func handStrokeLineFull(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color, wobble float32, seed uint32, taper, round bool, s0, ds float32, ph handPressPhases) {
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
	if n > handMaxPts-4 {
		n = handMaxPts - 4
	}
	sign := float32(1)
	if handNoise(seed, 71) < 0 {
		sign = -1
	}
	a1 := wobble * sign * (0.62 + 0.16*handNoise(seed, 11))
	a2 := wobble * 0.20 * handNoise(seed, 23)
	a3 := wobble * 0.08 * handNoise(seed, 37)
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
	buf := handScratchPool.Get().(*handScratch)
	defer handScratchPool.Put(buf)
	for i := 0; i < n; i++ {
		t := float32(i) / float32(n-1)
		ang := math.Pi * float64(t)
		d := a1*float32(math.Sin(ang)) + a2*float32(math.Sin(2*ang)) + a3*float32(math.Sin(3*ang))
		cx := x0 + dx*t + nx*d
		cy := y0 + dy*t + ny*d
		k := ph.at(s0 + ds*t)
		if taper && taperFrac > 0 {
			e := handSmooth01(t/taperFrac) * handSmooth01((1-t)/taperFrac)
			k *= tip + (1-tip)*e
		}
		buf.pts[i] = handPt{x: cx, y: cy, hw: 0.5 * width * k}
	}
	handFillRibbon(pt, buf.pts[:n], col, round)
}

// handStrokeLineEx is the standalone stroke: tapered at both ends with round
// nib caps.
func handStrokeLineEx(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color, wobble float32, seed uint32) {
	handStrokeLineFull(pt, x0, y0, x1, y1, width, col, wobble, seed, true, true, 0, 1, handPhases(seed))
}

// handStrokeH paints a flowing horizontal pen line from x0 to x1.
func handStrokeH(pt *ui.Painter, x0, x1, y, width float32, col ui.Color, wobble float32, seed uint32) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	handStrokeLineEx(pt, x0, y, x1, y, width, col, wobble, seed)
}

// handStrokeV is the vertical sibling of handStrokeH.
func handStrokeV(pt *ui.Painter, x, y0, y1, width float32, col ui.Color, wobble float32, seed uint32) {
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	handStrokeLineEx(pt, x, y0, x, y1, width, col, wobble, seed)
}

// handCornerArc paints one smooth rounded pen turn. Both ends run a hair
// past the tangent points along the adjacent edges so the ink joins without
// a gap or a blunt splice. Radial wander and pressure follow the frame's
// shared perimeter parameter, keeping the turn continuous with the edges.
func handCornerArc(pt *ui.Painter, cx, cy, rad, a0, width float32, col ui.Color, wobble float32, seed uint32, s0, ds float32, ph handPressPhases) {
	if width <= 0 || col.A == 0 || rad < 1.6 {
		return
	}
	const overshoot = 0.32
	delta := overshoot / rad
	span := float32(math.Pi/2) + 2*delta
	arcLen := rad * span
	n := int(arcLen/3.5) + 4
	if n < 5 {
		n = 5
	}
	if n > 24 {
		n = 24
	}
	sign := float32(1)
	if handNoise(seed, 31) < 0 {
		sign = -1
	}
	amp := wobble * 0.55
	a2 := wobble * 0.16 * handNoise(seed, 29)
	buf := handScratchPool.Get().(*handScratch)
	defer handScratchPool.Put(buf)
	for i := 0; i < n; i++ {
		t := float32(i) / float32(n-1)
		a := float64(a0-delta) + float64(span*t)
		d := amp*sign*float32(math.Sin(math.Pi*float64(t))) + a2*float32(math.Sin(2*math.Pi*float64(t)))
		rr := rad + d
		u := (t*span - delta) / (float32(math.Pi) / 2)
		if u < 0 {
			u = 0
		}
		if u > 1 {
			u = 1
		}
		buf.pts[i] = handPt{x: cx + rr*float32(math.Cos(a)), y: cy + rr*float32(math.Sin(a)), hw: 0.5 * width * ph.at(s0+ds*u)}
	}
	handFillRibbon(pt, buf.pts[:n], col, false)
}

// handPaintFrameLoop paints one rounded rectangular pen loop: four flowing
// edges plus four smooth turns, sampled along one shared perimeter
// parameter so position, tangent and pressure agree at every joint.
func handPaintFrameLoop(pt *ui.Painter, r ui.Rect, radius, wobble, inset, width float32, col ui.Color, seed uint32) {
	if width <= 0 || col.A == 0 {
		return
	}
	left, top := r.X+inset, r.Y+inset
	right, bottom := r.X+r.W-inset, r.Y+r.H-inset
	w, h := right-left, bottom-top
	if w < 4 || h < 4 {
		return
	}
	rad := radius
	if rad > w/2 {
		rad = w / 2
	}
	if rad > h/2 {
		rad = h / 2
	}
	if rad < 2.1 {
		rad = 0
	}
	hwLen, hhLen := w-2*rad, h-2*rad
	arcLen := rad * float32(math.Pi) / 2
	perim := 2*hwLen + 2*hhLen + 4*arcLen
	if perim <= 0 {
		return
	}
	ph := handPhases(seed)
	s := float32(0)
	step := func(length float32) (float32, float32) {
		s0 := s / perim
		ds := length / perim
		s += length
		return s0, ds
	}
	// Walk clockwise from the top-left tangent: top, TR, right, BR, bottom,
	// BL, left, TL. Edges use flat ends; the turns overlap them by a hair.
	s0, ds := step(hwLen)
	handStrokeLineFull(pt, left+rad, top, right-rad, top, width, col, wobble, seed+1, false, false, s0, ds, ph)
	s0, ds = step(arcLen)
	handCornerArc(pt, right-rad, top+rad, rad, 1.5*math.Pi, width, col, wobble*0.62, seed+12, s0, ds, ph)
	s0, ds = step(hhLen)
	handStrokeLineFull(pt, right, top+rad, right, bottom-rad, width, col, wobble, seed+3, false, false, s0, ds, ph)
	s0, ds = step(arcLen)
	handCornerArc(pt, right-rad, bottom-rad, rad, 2*math.Pi, width, col, wobble*0.62, seed+13, s0, ds, ph)
	s0, ds = step(hwLen)
	handStrokeLineFull(pt, right-rad, bottom, left+rad, bottom, width, col, wobble, seed+2, false, false, s0, ds, ph)
	s0, ds = step(arcLen)
	handCornerArc(pt, left+rad, bottom-rad, rad, 2.5*math.Pi, width, col, wobble*0.62, seed+14, s0, ds, ph)
	s0, ds = step(hhLen)
	handStrokeLineFull(pt, left, bottom-rad, left, top+rad, width, col, wobble, seed+4, false, false, s0, ds, ph)
	s0, ds = step(arcLen)
	handCornerArc(pt, left+rad, top+rad, rad, 3*math.Pi, width, col, wobble*0.62, seed+11, s0, ds, ph)
}

func handStrokeFrame(pt *ui.Painter, r ui.Rect, radius, wobble float32, seed uint32, inset, width float32, col ui.Color, ghost bool) {
	if r.W < 6 || r.H < 6 {
		return
	}
	handPaintFrameLoop(pt, r, radius, wobble, inset, width, col, seed)
	if !ghost {
		return
	}
	// Faint graphite second pass: a thinner, lighter line that wanders a
	// little more, drawn slightly inside the ink pass.
	gcol := col.Alpha(colAlpha(col) * 0.30)
	gw := width * 0.52
	if gw < 0.7 {
		gw = 0.7
	}
	grad := radius - 0.6
	if grad < 0 {
		grad = 0
	}
	handPaintFrameLoop(pt, r, grad, wobble*1.35, inset+0.6, gw, gcol, seed+97)
}

// handPaintOutline paints the wobbly pen frame for an element box.
func handPaintOutline(pt *ui.Painter, p palette, r ui.Rect, radius float32, seed uint32, style handLineStyle) {
	if r.W < 8 || r.H < 8 {
		return
	}
	// Scale the wobble down on tiny controls so they never look broken.
	wob := float32(1.35)
	ins := float32(1.25)
	width := float32(1.5)
	col := p.ink.Alpha(0.72)
	ghost := true
	small := r.W < 46 || r.H < 30
	if small {
		wob = 0.60
		ins = 0.78
	}
	switch style {
	case handLineSoft:
		width, col, ghost = 1.15, p.ink.Alpha(0.42), false
	case handLineStrong:
		width, col = 1.85, p.ink.Alpha(0.86)
	case handLineAccent:
		width, col = 1.7, p.accent.Alpha(0.86)
	}
	if small {
		width *= 0.82
	}
	handStrokeFrame(pt, r, radius, wob, seed, ins, width, col, ghost)
}

// handOutline overlays a wobbly pen outline on an element (after its
// children, so opaque child surfaces never hide the edge). On the flat
// themes it is a no-op, keeping every call site theme-neutral.
func handOutline(el ui.Element, p palette, radius float32, seed uint32, style handLineStyle) ui.Element {
	if !p.paper {
		return el
	}
	el = el.BorderWidth(0)
	return el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		handPaintOutline(pt, p, r, radius, seed, style)
	})
}

// handOutlineHatch combines a pen outline and a corner pencil hatch in one
// DrawOver pass. DrawOver stores a single callback per element, so calling
// handOutline and handHatch separately would silently drop the outline.
func handOutlineHatch(el ui.Element, p palette, radius float32, seed uint32, style handLineStyle) ui.Element {
	if !p.paper {
		return el
	}
	el = el.BorderWidth(0)
	return el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		handPaintOutline(pt, p, r, radius, seed, style)
		paintHandHatch(pt, p, r, seed)
	})
}

// handPaintBubble paints the full hand-drawn bubble treatment (pen outline +
// corner pencil hatch) at the given opacity. The send animation fades it in
// together with the bubble fill so a freshly sent note is hand-drawn from its
// first visible frame instead of turning into pen and ink a second later.
func handPaintBubble(pt *ui.Painter, p palette, r ui.Rect, radius float32, seed uint32, style handLineStyle, alpha float32) {
	if !p.paper || alpha <= 0.002 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	hp := p
	hp.ink = p.ink.Alpha(colAlpha(p.ink) * alpha)
	hp.accent = p.accent.Alpha(colAlpha(p.accent) * alpha)
	handPaintOutline(pt, hp, r, radius, seed, style)
	paintHandHatch(pt, hp, r, seed)
}

// handRule returns an element that paints a wobbly horizontal pencil rule.
func handRule(c *ui.Context, p palette, seed uint32) ui.Element {
	box := ui.Box(c).Height(5).FillWidth().IgnoreInput(true)
	if p.paper {
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			if r.W < 8 {
				return
			}
			handStrokeH(pt, r.X+1, r.X+r.W-1, r.Y+r.H/2, 1.25, p.ink.Alpha(0.34), 1.3, seed)
		})
	}
	return box
}

// handRuleIndent is a hand-drawn horizontal separator inset from the left.
func handRuleIndent(c *ui.Context, p palette, seed uint32, left float32) ui.Element {
	box := ui.Box(c).Height(5).FillWidth().Margin(0, 0, 0, left).IgnoreInput(true)
	if p.paper {
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			if r.W < 8 {
				return
			}
			handStrokeH(pt, r.X+1, r.X+r.W-1, r.Y+r.H/2, 1.15, p.ink.Alpha(0.30), 1.25, seed)
		})
	}
	return box
}

// handDashLine paints a short slanted pen stroke as one flowing ribbon.
// It is used for small doodles (pencil bodies, folded-paper edges, ticks).
func handDashLine(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color) {
	if width <= 0 || col.A == 0 {
		return
	}
	seed := uint32(math.Float32bits(x0))*31 + uint32(math.Float32bits(y0))*17 +
		uint32(math.Float32bits(x1))*7 + uint32(math.Float32bits(y1))*3
	handStrokeLineEx(pt, x0, y0, x1, y1, width, col, 0.45, seed)
}

// handDab paints one little rounded pen dot.
func handDab(pt *ui.Painter, x, y, size float32, col ui.Color) {
	pt.Fill(ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, col, size*0.45)
}

// handTape paints a strip of translucent washi tape. Callers position it
// absolutely over the top edge of a note card. The subtle stripes and torn
// ends make it read as tape rather than a plain highlight.
func handTape(c *ui.Context, p palette, width, rotate float32) ui.Element {
	if !p.paper {
		return ui.Box(c)
	}
	tape := ui.Box(c).Width(width).Height(11).Rotate(rotate).Radius(1.5).
		Background(p.tape).IgnoreInput(true)
	tape.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 6 || r.H < 4 {
			return
		}
		// Two short slanted stripes and a slightly scissored edge on each end.
		stripe := p.highlighter.Alpha(0.24)
		for k := 0; k < 4; k++ {
			t := float32(k) / 3
			handDab(pt, r.X+r.W*0.27-t*5.2, r.Y+2.2+t*(r.H-4.4), 1.0, stripe)
			handDab(pt, r.X+r.W*0.72-t*4.8, r.Y+2.2+t*(r.H-4.4), 1.0, stripe)
		}
		edge := p.ink.Alpha(0.16)
		for k := 0; k < 2; k++ {
			t := float32(k)
			handDab(pt, r.X+r.W-3.2+t*1.7, r.Y+2.0+t*1.4, 1.0, edge)
			handDab(pt, r.X+r.W-1.5-t*1.7, r.Y+r.H-2.4-t*1.4, 1.0, edge)
			handDab(pt, r.X+1.5+t*1.6, r.Y+2.2+t*1.3, 1.0, edge)
			handDab(pt, r.X+3.1-t*1.6, r.Y+r.H-2.1-t*1.3, 1.0, edge)
		}
	})
	return tape
}

// handHatch adds a small cluster of pencil shading strokes in the lower-right
// corner of a note or bubble. Kept to three hairline dashes so the character
// stays quiet and costs almost nothing to paint.
func paintHandHatch(pt *ui.Painter, p palette, r ui.Rect, seed uint32) {
	if r.W < 34 || r.H < 22 {
		return
	}
	col := p.ink.Alpha(0.22)
	for i := 0; i < 3; i++ {
		x1 := r.X + r.W - 7 - float32(i)*4.5 + handNoise(seed+uint32(i), 0)*1.2
		y := r.Y + r.H - 5.5 - float32(i)*2.6
		ln := 6.5 + float32(i)*2.8
		handStrokeH(pt, x1-ln, x1, y, 1.05, col, 0.45, seed+uint32(i)*5)
	}
}

func handHatch(el ui.Element, p palette, seed uint32) ui.Element {
	if !p.paper {
		return el
	}
	return el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		paintHandHatch(pt, p, r, seed)
	})
}

// handHighlighterSwash paints an uneven marker swipe used for selected rows.
// Rounded fills build the marker body; two wobbly pen lines add the
// notebook-underlined feel without allocating path masks.
func handHighlighterSwash(pt *ui.Painter, p palette, r ui.Rect, alpha float32, seed uint32) {
	if alpha <= 0.002 || r.W < 10 || r.H < 6 {
		return
	}
	pt.Fill(ui.Rect{X: r.X + 3, Y: r.Y + r.H*0.16, W: r.W - 6, H: r.H * 0.70}, p.highlighter.Alpha(0.42*alpha), 4)
	pt.Fill(ui.Rect{X: r.X + 1.5, Y: r.Y + r.H*0.24, W: r.W - 3, H: r.H * 0.56}, p.highlighter.Alpha(0.26*alpha), 3)
	y := r.Y + r.H*0.86
	handStrokeH(pt, r.X+4, r.X+r.W-5, y, 1.15, p.accent.Alpha(0.62*alpha), 0.75, seed)
	handStrokeH(pt, r.X+9, r.X+r.W*0.62, r.Y+r.H*0.92, 0.8, p.ink.Alpha(0.28*alpha), 0.6, seed+11)
	// little pencil tick at the left, like a checked notebook margin
	handDab(pt, r.X+2.6, r.Y+r.H*0.50, 2.2, p.accent.Alpha(0.72*alpha))
}

// handUnderline adds a hand-drawn marker underline along the bottom inner
// edge of an element. progress trims the stroke so headings can "draw on"
// if desired; pass 1 for a static underline.
func handUnderline(el ui.Element, p palette, progress float32, seed uint32, color ui.Color) ui.Element {
	if !p.paper {
		return el
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	return el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 12 || progress <= 0.002 {
			return
		}
		y := r.Y + r.H - 1.3
		x0 := r.X + r.W*0.06
		x1 := r.X + r.W*0.94
		handStrokeH(pt, x0, x0+(x1-x0)*progress, y, 1.4, color, 0.9, seed)
	})
}

// handDoodleWelcome is the welcome-page line illustration: a sticky note with
// a folded corner and a pencil resting across it, plus two little sparkles.
func handDoodleWelcome(c *ui.Context, p palette) ui.Element {
	box := ui.Box(c).Width(142).Height(58).IgnoreInput(true)
	if !p.paper {
		return ui.Box(c)
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 80 {
			return
		}
		nr := ui.Rect{X: r.X + 12, Y: r.Y + 9, W: 88, H: 41}
		pt.Fill(nr, p.noteButter, 4)
		handStrokeFrame(pt, nr, 4, 1.2, 0x51A7, 0.9, 1.45, p.ink.Alpha(0.74), true)
		// folded top-right corner + sketched text lines
		handStrokeH(pt, nr.X+nr.W-11, nr.X+nr.W-1, nr.Y+10.5, 0.95, p.ink.Alpha(0.42), 0.3, 0x51A8)
		handStrokeV(pt, nr.X+nr.W-10.5, nr.Y+1.5, nr.Y+10.5, 0.9, p.ink.Alpha(0.34), 0.3, 0x51A9)
		pt.Fill(ui.Rect{X: nr.X + 14, Y: nr.Y + 16, W: 46, H: 5}, p.highlighter.Alpha(0.46), 2.4)
		handStrokeH(pt, nr.X+10, nr.X+62, nr.Y+16, 1.0, p.ink.Alpha(0.52), 0.6, 0x51B1)
		handStrokeH(pt, nr.X+10, nr.X+72, nr.Y+25, 1.0, p.ink.Alpha(0.42), 0.6, 0x51B2)
		handStrokeH(pt, nr.X+10, nr.X+48, nr.Y+33, 1.0, p.ink.Alpha(0.34), 0.6, 0x51B3)
		// pencil lying across the lower-right corner
		x0, y0 := r.X+81, r.Y+47
		x1, y1 := r.X+121, r.Y+15
		handDashLine(pt, x0, y0, x0+7, y0-5.5, 5.4, p.tape)
		handDashLine(pt, x0+5, y0-4, x1, y1, 5.0, p.highlighter.Alpha(0.92))
		// pencil tip + graphite point
		handDashLine(pt, x1, y1, x1+4.6, y1-3.4, 1.9, p.accent.Mix(p.noteButter, 0.35))
		handDab(pt, x1+4.8, y1-3.6, 1.5, p.ink.Alpha(0.85))
		handDab(pt, x1-2.5, y1+1.8, 1.2, p.ink.Alpha(0.42))
		// sparkles: hand-drawn plus ticks
		spark := func(cx, cy, s float32, col ui.Color) {
			handStrokeH(pt, cx-s, cx+s, cy, 1.15, col, 0.35, uint32(cx*7+cy))
			handStrokeV(pt, cx, cy-s, cy+s, 1.15, col, 0.35, uint32(cx*3+cy*5))
		}
		spark(r.X+10, r.Y+16, 4.2, p.accent.Alpha(0.82))
		spark(r.X+129, r.Y+10, 3.2, p.accent.Alpha(0.62))
		spark(r.X+133, r.Y+46, 2.6, p.ink.Alpha(0.42))
	})
	return box
}

// handDoodlePlane is the small paper-plane doodle for the mini reader's
// empty state: a dotted flight trail and a folded paper plane drawn with
// pen-dabs so it stays mask-free.
func handDoodlePlane(c *ui.Context, p palette) ui.Element {
	box := ui.Box(c).Width(82).Height(46).IgnoreInput(true)
	if !p.paper {
		return ui.Box(c)
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 40 {
			return
		}
		// dashed flight trail along a gentle curve
		for i := 0; i < 7; i++ {
			t := float32(i) / 6
			x := (1-t)*(1-t)*(r.X+3) + 2*(1-t)*t*(r.X+14) + t*t*(r.X+29)
			y := (1-t)*(1-t)*(r.Y+35) + 2*(1-t)*t*(r.Y+23) + t*t*(r.Y+26)
			handDab(pt, x, y, 1.5, p.accent.Alpha(0.55))
		}
		ax, ay := r.X+26, r.Y+23
		bx, by := r.X+73, r.Y+7
		cx, cy := r.X+48, r.Y+35
		dx, dy := r.X+41, r.Y+26
		// warm paper fill suggested by a thick pale under-stroke
		handDashLine(pt, ax, ay, bx, by, 6.5, p.noteButter)
		handDashLine(pt, bx, by, cx, cy, 6.2, p.noteButter)
		handDashLine(pt, cx, cy, ax, ay, 5.6, p.noteButter)
		// ink outline
		handDashLine(pt, ax, ay, bx, by, 1.3, p.ink.Alpha(0.68))
		handDashLine(pt, bx, by, cx, cy, 1.3, p.ink.Alpha(0.68))
		handDashLine(pt, cx, cy, ax, ay, 1.2, p.ink.Alpha(0.58))
		handDashLine(pt, ax, ay, dx, dy, 1.05, p.ink.Alpha(0.44))
		handDashLine(pt, dx, dy, bx, by, 1.0, p.ink.Alpha(0.38))
	})
	return box
}

// handThinkingDoodle replaces the dotted orb on the hand-drawn theme: a tiny
// pencil drawing a squiggle dot by dot. Paint-only repaint at ~30 fps keeps
// the transcript from rebuilding and allocates no path masks.
func handThinkingDoodle(c *ui.Context, p palette, size float32, reduce bool) ui.Element {
	box := ui.Box(c).Key("hand-thinking").Width(size).Height(14).IgnoreInput(true)
	if !p.paper {
		return box
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 10 {
			return
		}
		progress := float32(1)
		if !reduce {
			pt.After(33 * time.Millisecond)
			progress = float32(math.Mod(time.Since(handDoodleClock).Seconds()/1.25, 1))
		}
		px, py := r.X+2, r.Y+10.5
		handDashLine(pt, px, py, px+5.2, py-5.6, 2.8, p.highlighter.Alpha(0.95))
		handDashLine(pt, px+6.6, py-7, px+8.2, py-9.2, 1.2, p.ink.Alpha(0.82))
		// progressively drawn scribble to the right of the pencil
		x0, x1 := r.X+10.5, r.X+r.W-1.5
		lim := 0.12 + 0.88*progress
		const dots = 14
		for i := 0; i <= dots; i++ {
			t := float32(i) / dots
			if t > lim {
				break
			}
			x := x0 + (x1-x0)*t
			y := r.Y + 8.4 - float32(math.Sin(float64(t)*math.Pi*3.2))*2.9
			handDab(pt, x, y, 1.55, p.accent.Alpha(0.82))
		}
		// pencil tip sits at the end of the drawn stroke
		if progress < 0.999 {
			ex := x0 + (x1-x0)*lim
			ey := r.Y + 8.4 - float32(math.Sin(float64(lim)*math.Pi*3.2))*2.9
			handDab(pt, ex, ey, 2.1, p.ink.Alpha(0.58))
		}
	})
	return box
}

// handStampCheck draws a small circled tick stamp, used for remembered/busy
// notices where the flat themes show a generic memory glyph.
func handStampCheck(c *ui.Context, p palette, size float32) ui.Element {
	box := ui.Box(c).Size(size, size).Rotate(-8).IgnoreInput(true)
	if !p.paper {
		return box
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		rad := minFloat32(r.W, r.H)/2 - 1.2
		const n = 12
		for i := 0; i < n; i++ {
			a := float64(i) / n * 2 * math.Pi
			x := cx + float32(math.Cos(a))*rad + handNoise(0x57A1+uint32(i), 0)*0.35
			y := cy + float32(math.Sin(a))*rad + handNoise(0x57A1+uint32(i), 1)*0.35
			handDab(pt, x, y, 1.3, p.accent.Alpha(0.78))
		}
		handDashLine(pt, cx-rad*0.42, cy+rad*0.02, cx-rad*0.08, cy+rad*0.38, 1.35, p.accent.Alpha(0.88))
		handDashLine(pt, cx-rad*0.08, cy+rad*0.38, cx+rad*0.48, cy-rad*0.34, 1.35, p.accent.Alpha(0.88))
	})
	return box
}

// handSeed derives a stable wobble seed from a key so repeated elements (rows,
// action buttons) each get their own slightly different pen stroke.
func handSeed(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// handSegmented builds a segmented control that speaks the hand-drawn theme:
// a wobbly track, a mustard-highlighter selected pill and quiet hover ink.
// On the flat themes it falls straight through to the native control.
func handSegmented(c *ui.Context, p palette, selected *int, seedKey string, labels []string, onChange func()) ui.Element {
	if !p.paper {
		seg := ui.Segmented(c, selected, labels...)
		if seg.Changed() && onChange != nil {
			onChange()
		}
		return seg
	}
	track := ui.Row(c).AlignItems(ui.Center).Padding(3).Gap(2).Radius(10)
	seed := handSeed("seg:" + seedKey)
	for i, label := range labels {
		idx := i
		active := *selected == i
		opt := ui.Row(c).Key(seedKey+"-seg-"+string(rune('0'+i))).Height(26).
			Padding(0, 11).Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if active {
			opt.Background(p.highlighter.Alpha(0.56))
			handOutlineHatch(opt, p, 7, seed+uint32(i)*17+3, handLineNormal)
		} else if opt.Hovered() {
			opt.Background(p.ink.Alpha(0.055))
			handOutline(opt, p, 7, seed+uint32(i)*17+3, handLineSoft)
		}
		opt.OnClick(func() {
			if *selected != idx {
				*selected = idx
				if onChange != nil {
					onChange()
				}
			}
		})
		opt.Children(func() {
			fw := 500
			fg := p.muted
			if active {
				fw = 620
				fg = p.text
			}
			ui.Text(c, label).FontSize(12.5).FontWeight(fw).TextColor(fg).SingleLine()
		})
	}
	handOutline(track, p, 10, seed, handLineNormal)
	return track
}
