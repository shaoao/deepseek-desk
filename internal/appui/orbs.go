package appui

import (
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

// The thinking indicator is a faithful port of the "solving" state from
// thinking-orbs (MIT, https://libraries.dev/orbs): a dotted globe whose bands
// scramble like a Rubik's cube and then click back to solved. The geometry,
// presets and easing follow the original 20px inline preset frame for frame,
// painted with mygo's 2D painter so no WebView or image assets are needed.

// orbClock anchors the animation phase so the trigonometric arguments stay
// small and smooth even after days of uptime.
var orbClock = time.Now()

type orbDot struct {
	x, y, z float64
	r       float64
	white   float64
	alpha   float64
}

type orbMove struct {
	axis   int
	lo, hi float64
	ang    float64
}

func orbHash(a, b float64) float64 {
	h := math.Sin(a*12.9898+b*78.233) * 43758.5453
	return h - math.Floor(h)
}

func orbMoves(count int) []orbMove {
	moves := make([]orbMove, count)
	for i := 0; i < count; i++ {
		fi := float64(i)
		axis := int(math.Min(2, math.Floor(orbHash(fi, 2.3)*3)))
		lo := -1 + 0.5*math.Min(3, math.Floor(orbHash(fi, 5.9)*4))
		dir := 1.0
		if orbHash(fi, 7.7) < 0.5 {
			dir = -1
		}
		moves[i] = orbMove{axis: axis, lo: lo, hi: lo + 0.5, ang: dir * math.Pi / 2}
	}
	return moves
}

// orbSolveCycle scrambles the moves in order, then unwinds them back to a
// solved globe with a short rest between cycles.
func orbSolveCycle(t float64, count int, slotDur, rest float64) ([]float64, int) {
	cyc := 2*float64(count)*slotDur + rest
	tc := math.Mod(t, cyc)
	amount := make([]float64, count)
	active := -1
	if tc < 2*float64(count)*slotDur {
		slot := int(math.Floor(tc / slotDur))
		p := (tc - float64(slot)*slotDur) / slotDur
		cl := math.Min(1, p/0.7)
		ep := 1 - math.Pow(1-cl, 3)
		if slot < count {
			for i := 0; i < slot; i++ {
				amount[i] = 1
			}
			amount[slot] = ep
			active = slot
		} else {
			u := 2*count - 1 - slot
			for i := 0; i < u; i++ {
				amount[i] = 1
			}
			amount[u] = 1 - ep
			active = u
		}
	}
	return amount, active
}

func orbApplyMoves(x, y, z float64, moves []orbMove, amount []float64, active int) (float64, float64, float64, bool) {
	inActive := false
	for i := range moves {
		if amount[i] <= 0 {
			continue
		}
		mv := moves[i]
		coord := z
		switch mv.axis {
		case 0:
			coord = x
		case 1:
			coord = y
		}
		if coord < mv.lo || coord >= mv.hi {
			continue
		}
		if i == active {
			inActive = true
		}
		a := mv.ang * amount[i]
		ca, sa := math.Cos(a), math.Sin(a)
		switch mv.axis {
		case 0:
			y, z = y*ca-z*sa, y*sa+z*ca
		case 1:
			x, z = x*ca+z*sa, -x*sa+z*ca
		default:
			x, y = x*ca-y*sa, x*sa+y*ca
		}
	}
	return x, y, z, inActive
}

func orbProject(yaw, tilt, cx, cy, scale float64) func(x, y, z float64) (float64, float64, float64) {
	st, ct := math.Sin(tilt), math.Cos(tilt)
	sy, cyw := math.Sin(yaw), math.Cos(yaw)
	return func(x, y, z float64) (float64, float64, float64) {
		x1 := x*cyw + z*sy
		z1 := -x*sy + z*cyw
		y1 := y*ct - z1*st
		z2 := y*st + z1*ct
		return cx + x1*scale, cy - y1*scale, z2
	}
}

// orbSolvingFrame builds the dot list for the 20px "solving" preset at time t
// (already multiplied by the preset speed).
func orbSolvingFrame(size, t float64) []orbDot {
	const (
		latRings   = 4
		lonDensity = 12
		moveCount  = 14
		rBase      = 1.14
		rDepth     = 3.23
		rActive    = 0.57
	)
	cx, cy := size/2, size/2
	R := size / 2 * 0.82
	pt := orbProject(t*0.55, 0.35+0.1*math.Sin(t*0.9), cx, cy, R)
	rs := math.Pow(size/300, 0.6)
	moves := orbMoves(moveCount)
	amount, active := orbSolveCycle(t, moveCount, 0.42, 1.2)
	dots := make([]orbDot, 0, 48)
	for li := 0; li <= latRings; li++ {
		lat := -math.Pi/2 + float64(li)/float64(latRings)*math.Pi
		cosLat, sinLat := math.Cos(lat), math.Sin(lat)
		lonCount := int(math.Max(1, math.Round(math.Abs(cosLat)*lonDensity)))
		for lj := 0; lj < lonCount; lj++ {
			lon := float64(lj) / float64(lonCount) * 2 * math.Pi
			x, y, z, inActive := orbApplyMoves(
				cosLat*math.Cos(lon), sinLat, cosLat*math.Sin(lon),
				moves, amount, active)
			px, py, zr := pt(x, y, z)
			depth := (zr + 1) / 2
			r := rBase + rDepth*depth
			if inActive {
				r += rActive
			}
			r *= rs
			if r < 0.3 {
				r = 0.3
			}
			white := 0.62 - 0.54*depth
			if inActive {
				white -= 0.14
			}
			dots = append(dots, orbDot{x: px, y: py, z: zr, r: r, white: white, alpha: 1})
		}
	}
	sort.SliceStable(dots, func(i, j int) bool { return dots[i].z < dots[j].z })
	return dots
}

// thinkingOrb paints the animated dotted orb. It requests animation frames
// only while the element is actually painted, and falls back to a static
// representative frame when the system asks for reduced motion.
func thinkingOrb(c *ui.Context, p palette, size float32, reduce bool) {
	ui.Box(c).Key("think-orb").Size(size, size).Draw(func(pt *ui.Painter, r ui.Rect) {
		t := 0.6
		if !reduce {
			pt.After(16 * time.Millisecond)
			t = time.Since(orbClock).Seconds() * 1.95
		}
		dots := orbSolvingFrame(float64(size), t)
		scale := float64(r.W) / float64(size)
		for _, d := range dots {
			if d.alpha < 0.02 {
				continue
			}
			a := float32(1 - d.white)
			if a < 0 {
				a = 0
			}
			if a > 1 {
				a = 1
			}
			rr := float32(d.r) * float32(scale)
			pt.Fill(ui.Rect{
				X: r.X + float32(d.x)*float32(scale) - rr,
				Y: r.Y + float32(d.y)*float32(scale) - rr,
				W: 2 * rr,
				H: 2 * rr,
			}, p.text.Alpha(a), rr)
		}
	})
}
