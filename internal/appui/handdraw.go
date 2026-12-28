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

// handStrokeH paints an imperfect horizontal pen edge as a few joined
// rounded segments with a gentle bow and a little drift. Primitive fills are
// used on purpose: they keep large resizable frames out of Mygo's path mask
// atlas, which otherwise grows with every new message height while streaming.
func handStrokeH(pt *ui.Painter, x0, x1, y, width float32, col ui.Color, wobble float32, seed uint32) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	ln := x1 - x0
	if ln < 2 || width <= 0 {
		return
	}
	segs := int(ln/30) + 2
	if segs < 2 {
		segs = 2
	}
	if segs > 22 {
		segs = 22
	}
	sign := handNoise(seed, 71)
	if sign >= 0 {
		sign = 1
	} else {
		sign = -1
	}
	// Two harmonics make the stroke wander like a real pen: one broad bow
	// plus a slower secondary wave, with a little pressure variation so the
	// line is never a constant-width ruler stroke.
	amp := wobble * (0.95 + 0.22*absFloat(handNoise(seed, 17)))
	phase := handNoise(seed, 23) * 1.7
	bow := amp * sign
	at := func(t float32, idx int) float32 {
		mid := float32(math.Sin(math.Pi * float64(t)))
		wave := float32(math.Sin(math.Pi*2.35*float64(t) + float64(phase)))
		drift := handNoise(seed+uint32(idx)*7, 3) * wobble * 0.30
		return y + bow*mid + wobble*0.34*wave + drift
	}
	press := func(t float32, idx int) float32 {
		k := 1 + 0.24*float32(math.Sin(float64(t)*math.Pi*2.1+float64(phase)*0.6)) +
			handNoise(seed+uint32(idx)*13, 9)*0.13
		if t < 0.07 || t > 0.93 {
			k *= 0.84 // the nib lifts slightly at both ends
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
		sw := ln*(t1-t0) + width*0.9
		if i > 0 {
			sx -= width * 0.4
			sw += width * 0.4
		}
		pw := width * press((t0+t1)/2, i)
		top, bot := ya, yb
		if top > bot {
			top, bot = bot, top
		}
		pt.Fill(ui.Rect{X: sx, Y: top - pw/2, W: sw, H: (bot - top) + pw}, col, pw*0.46)
	}
}

// handStrokeV is the vertical sibling of handStrokeH.
func handStrokeV(pt *ui.Painter, x, y0, y1, width float32, col ui.Color, wobble float32, seed uint32) {
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	ln := y1 - y0
	if ln < 2 || width <= 0 {
		return
	}
	segs := int(ln/30) + 2
	if segs < 2 {
		segs = 2
	}
	if segs > 22 {
		segs = 22
	}
	sign := handNoise(seed+19, 72)
	if sign >= 0 {
		sign = 1
	} else {
		sign = -1
	}
	amp := wobble * (0.95 + 0.22*absFloat(handNoise(seed+19, 17)))
	phase := handNoise(seed+19, 23) * 1.7
	bow := amp * sign
	at := func(t float32, idx int) float32 {
		mid := float32(math.Sin(math.Pi * float64(t)))
		wave := float32(math.Sin(math.Pi*2.35*float64(t) + float64(phase)))
		drift := handNoise(seed+uint32(idx)*11, 5) * wobble * 0.30
		return x + bow*mid + wobble*0.34*wave + drift
	}
	press := func(t float32, idx int) float32 {
		k := 1 + 0.24*float32(math.Sin(float64(t)*math.Pi*2.1+float64(phase)*0.6)) +
			handNoise(seed+uint32(idx)*13, 9)*0.13
		if t < 0.07 || t > 0.93 {
			k *= 0.84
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
		sh := ln*(t1-t0) + width*0.9
		if i > 0 {
			sy -= width * 0.4
			sh += width * 0.4
		}
		pw := width * press((t0+t1)/2, i)
		lft, rgt := xa, xb
		if lft > rgt {
			lft, rgt = rgt, lft
		}
		pt.Fill(ui.Rect{X: lft - pw/2, Y: sy, W: (rgt - lft) + pw, H: sh}, col, pw*0.46)
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// handCornerArc draws one small rounded pen turn via a cached tiny path mask.
// Radius is quantized so all frames share a handful of mask shapes instead of
// allocating one full-size mask per resized card.
func handCornerArc(pt *ui.Painter, r ui.Rect, rad float32, corner int, width float32, col ui.Color) {
	if width <= 0 || col.A == 0 {
		return
	}
	q := float32(int(rad + 0.5))
	if q < 2 {
		return
	}
	if q > 16 {
		q = 16
	}
	left, top, right, bottom := r.X, r.Y, r.X+r.W, r.Y+r.H
	withHandPath(func(path *ui.Path) {
		switch corner {
		case 0:
			path.MoveTo(left, top+q)
			path.QuadTo(left, top, left+q, top)
		case 1:
			path.MoveTo(right-q, top)
			path.QuadTo(right, top, right, top+q)
		case 2:
			path.MoveTo(right, bottom-q)
			path.QuadTo(right, bottom, right-q, bottom)
		case 3:
			path.MoveTo(left+q, bottom)
			path.QuadTo(left, bottom, left, bottom-q)
		}
		pt.StrokePath(path, width, col)
	})
}

func handStrokeFrame(pt *ui.Painter, r ui.Rect, radius, wobble float32, seed uint32, inset, width float32, col ui.Color, ghost bool) {
	if r.W < 6 || r.H < 6 {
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
	if rad < 0 {
		rad = 0
	}
	edge := float32(0)
	if rad >= 2 {
		edge = rad * 0.72
	}
	// slightly asymmetric edge endpoints, like a pen lifting at each corner
	j := func(i int, sc float32) float32 { return handNoise(seed+uint32(i)*3, i) * wobble * sc }
	handStrokeH(pt, left+edge+j(1, 0.5), right-edge+j(2, 0.5), top+j(3, 0.45), width, col, wobble, seed+1)
	handStrokeH(pt, left+edge+j(4, 0.5), right-edge+j(5, 0.5), bottom+j(6, 0.45), width, col, wobble, seed+2)
	handStrokeV(pt, left+j(7, 0.5), top+edge+j(8, 0.5), bottom-edge+j(9, 0.5), width, col, wobble, seed+3)
	handStrokeV(pt, right+j(10, 0.5), top+edge+j(11, 0.5), bottom-edge+j(12, 0.5), width, col, wobble, seed+4)
	if edge > 0 {
		fr := ui.Rect{X: left, Y: top, W: w, H: h}
		for corner := 0; corner < 4; corner++ {
			handCornerArc(pt, fr, rad, corner, width, col)
		}
	}
	if !ghost {
		return
	}
	// Faint graphite second pass: edges only so it stays cheap and quiet.
	gcol := col.Alpha(colAlpha(col) * 0.30)
	gw := width * 0.52
	gi := inset + 0.55
	gl, gt := r.X+gi, r.Y+gi
	gr, gb := r.X+r.W-gi, r.Y+r.H-gi
	gwob := wobble * 1.35
	gseed := seed + 97
	ge := edge
	if ge > 0 {
		ge = ge * 0.9
	}
	handStrokeH(pt, gl+ge, gr-ge, gt, gw, gcol, gwob, gseed+1)
	handStrokeH(pt, gl+ge, gr-ge, gb, gw, gcol, gwob, gseed+2)
	handStrokeV(pt, gl, gt+ge, gb-ge, gw, gcol, gwob, gseed+3)
	handStrokeV(pt, gr, gt+ge, gb-ge, gw, gcol, gwob, gseed+4)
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

// handDashLine paints an arbitrary slanted pen stroke from overlapping round
// dabs. It is reserved for small doodles; long card edges use the segmented
// horizontal/vertical helpers so no large raster masks are ever allocated.
func handDashLine(pt *ui.Painter, x0, y0, x1, y1, width float32, col ui.Color) {
	if width <= 0 || col.A == 0 {
		return
	}
	dx, dy := x1-x0, y1-y0
	ln := float32(math.Hypot(float64(dx), float64(dy)))
	if ln < 0.5 {
		return
	}
	step := width * 0.60
	if step < 1.15 {
		step = 1.15
	}
	n := int(ln/step) + 1
	if n > 90 {
		n = 90
	}
	if n < 1 {
		n = 1
	}
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		x, y := x0+dx*t, y0+dy*t
		pt.Fill(ui.Rect{X: x - width/2, Y: y - width/2, W: width, H: width}, col, width*0.48)
	}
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
		handStrokeH(pt, x1-ln, x1, y, 1.05, col, 0.75, seed+uint32(i)*5)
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
