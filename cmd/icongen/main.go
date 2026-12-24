// Command icongen draws DeepMac's app icon (1024x1024 PNG): a quiet graphite
// macOS tile carrying a clean rounded "D" monogram and one small luminous
// blue-violet core — no mascot, crisp at every Dock and sidebar size.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func smooth(e0, e1, x float64) float64 {
	t := (x - e0) / (e1 - e0)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return t * t * (3 - 2*t)
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func mix(a, b, t float64) float64 { return a + (b-a)*t }

// sdSegment is the signed distance to a capsule from a to b with radius r.
func sdSegment(px, py, ax, ay, bx, by, r float64) float64 {
	vx, vy := bx-ax, by-ay
	wx, wy := px-ax, py-ay
	d := vx*vx + vy*vy
	t := 0.0
	if d > 0 {
		t = (wx*vx + wy*vy) / d
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	dx, dy := px-(ax+vx*t), py-(ay+vy*t)
	return math.Hypot(dx, dy) - r
}

// sdD is the distance to the rounded "D" in centred coordinates: a vertical
// stem, top/bottom bars and a right-hand ring arc, all half-thickness 32.
// Its outer bounds are x ∈ [-167, 166], y ∈ [-216, 216] around the tile centre.
func sdD(px, py float64) float64 {
	// Stem x=-135 from y=-184 to 184; arms extend to the arc centre x=-50.
	d := sdSegment(px, py, -135, -184, -135, 184, 32)
	d = math.Min(d, sdSegment(px, py, -135, -184, -50, -184, 32))
	d = math.Min(d, sdSegment(px, py, -135, 184, -50, 184, 32))
	// Right semicircle: ring centred at (-50, 0), mid-radius 184.
	if px >= -50 {
		ring := math.Abs(math.Hypot(px+50, py)-184) - 32
		d = math.Min(d, ring)
	}
	return d
}

func main() {
	if len(os.Args) < 2 {
		panic("usage: icongen <out.png>")
	}
	const n = 1024
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px := float64(x) + 0.5 - 512
			py := float64(y) + 0.5 - 512

			// macOS icon tile: rounded square with a generous margin.
			const half, radius = 412.0, 190.0
			qx := math.Abs(px) - (half - radius)
			qy := math.Abs(py) - (half - radius)
			ax, ay := math.Max(qx, 0), math.Max(qy, 0)
			dt := math.Hypot(ax, ay) + math.Min(math.Max(qx, qy), 0) - radius
			tileA := 1 - smooth(-1.1, 1.1, dt)
			if tileA <= 0.001 {
				continue
			}

			// Graphite diagonal gradient: #22242c top-left → #0b0c10 bottom-right.
			g := (px + py + 824) / 1648 // 0 top-left … 1 bottom-right
			r := mix(0x24, 0x0b, g)
			gr := mix(0x26, 0x0c, g)
			b := mix(0x2f, 0x11, g)

			// Soft blue / violet light pooling in the lower-right, like light
			// catching the glass under the mark.
			dGlow := math.Hypot(px-190, py-210)
			glow := 1 - smooth(40, 560, dGlow)
			r += glow * 0x16
			gr += glow * 0x34
			b += glow * 0x76
			// Faint warm violet in the upper-left for depth.
			dV := math.Hypot(px+260, py+280)
			vg := 1 - smooth(0, 520, dV)
			r += vg * 0x10
			gr += vg * 0x08
			b += vg * 0x20

			// Top specular rim and hairline inner edge.
			rim := 1 - smooth(0, 6, math.Abs(dt+1.4))
			rimTop := rim * smooth(120, -420, py)
			r += rimTop * 34
			gr += rimTop * 36
			b += rimTop * 42
			edge := rim * 7
			r += edge
			gr += edge
			b += edge + 2

			// Registration shadow beneath the monogram for quiet depth.
			sd := sdD(px, py-14)
			shadowA := (1 - smooth(-18, 34, sd)) * 0.34
			r *= 1 - shadowA*0.55
			gr *= 1 - shadowA*0.55
			b *= 1 - shadowA*0.48

			// The D itself: clean white with a cool falloff toward its base.
			dd := sdD(px, py)
			dA := 1 - smooth(-0.9, 0.9, dd)
			if dA > 0 {
				t := smooth(280, 730, py)
				mr := mix(255, 222, t)
				mg := mix(255, 229, t)
				mb := mix(255, 247, t)
				r = mix(r, mr, dA)
				gr = mix(gr, mg, dA)
				b = mix(b, mb, dA)
			}

			// Luminous core dot inside the D counter: cyan-blue to violet.
			dx, dy := px-2, py
			dOrb := math.Hypot(dx, dy)
			orbA := 1 - smooth(33, 35, dOrb)
			// Soft halo around the dot.
			halo := (1 - smooth(30, 96, dOrb)) * 0.42
			r += halo * 0x4a
			gr += halo * 0x76
			b += halo * 0xe0
			if orbA > 0 {
				t := (dx*0.55+dy*0.85)/70 + 0.5
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				or := mix(0xa8, 0x6a, t)
				og := mix(0xd6, 0x70, t)
				ob := mix(0xff, 0xff, t)
				// soft edge darkening for a glassy bead
				rimOrb := smooth(24, 35, dOrb)
				or = mix(or, 0x4a, rimOrb*0.35)
				og = mix(og, 0x5b, rimOrb*0.30)
				ob = mix(ob, 0xf5, rimOrb*0.15)
				r = mix(r, or, orbA)
				gr = mix(gr, og, orbA)
				b = mix(b, ob, orbA)
				// tiny specular glint upper-left
				sp := 1 - smooth(2, 11, math.Hypot(dx+9, dy+10))
				r = mix(r, 255, sp*0.55*orbA)
				gr = mix(gr, 255, sp*0.55*orbA)
				b = mix(b, 255, sp*0.55*orbA)
			}

			img.Set(x, y, color.NRGBA{
				R: uint8(math.Round(clamp(r))),
				G: uint8(math.Round(clamp(gr))),
				B: uint8(math.Round(clamp(b))),
				A: uint8(math.Round(clamp(tileA * 255))),
			})
		}
	}
	f, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
