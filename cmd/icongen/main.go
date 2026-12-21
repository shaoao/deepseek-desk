// Command icongen draws DeepMac's monochrome app icon (1024x1024 PNG):
// a near-black rounded square with a white four-point sparkle.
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

func main() {
	if len(os.Args) < 2 {
		panic("usage: icongen <out.png>")
	}
	const n = 1024
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	// Rounded-square SDF: half extents and corner radius in pixels.
	const cx, cy = 512.0, 512.0
	const half = 410.0
	const radius = 196.0
	// Sparkle: astroid |x|^(2/3) + |y|^(2/3) <= R^(2/3), slightly taller.
	const starR = 250.0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px := float64(x) + 0.5 - cx
			py := float64(y) + 0.5 - cy
			// Signed distance to rounded square (negative inside).
			qx := math.Abs(px) - (half - radius)
			qy := math.Abs(py) - (half - radius)
			ax := math.Max(qx, 0)
			ay := math.Max(qy, 0)
			dist := math.Hypot(ax, ay) + math.Min(math.Max(qx, qy), 0) - radius
			bgA := 1 - smooth(-1.2, 1.2, dist)

			// Subtle vertical gradient inside the tile: #121214 -> #09090b.
			v := (float64(y) / n)
			tile := 9 + 9*(1-v)
			// Hairline highlight near the top edge.
			edge := 1 - smooth(0, 5, math.Abs(dist+2))
			r := tile + edge*2.2
			g := tile + 1 + edge*2.2
			b := tile + 3 + edge*2.2

			// Four-point sparkle.
			sx := math.Abs(px) / starR
			sy := math.Abs(py) / (starR * 1.08)
			ast := math.Pow(sx, 2.0/3.0) + math.Pow(sy, 2.0/3.0)
			// Soft edge using the implicit function.
			starA := 1 - smooth(0.94, 1.0, ast)
			// Blend white sparkle over tile.
			cr := r + (245-r)*starA
			cg := g + (245-g)*starA
			cb := b + (247-b)*starA

			// Transparent outside the rounded tile.
			a := bgA
			out := color.NRGBA{
				R: uint8(math.Round(clamp(cr * bgA))),
				G: uint8(math.Round(clamp(cg * bgA))),
				B: uint8(math.Round(clamp(cb * bgA))),
				A: uint8(math.Round(clamp(a * 255 / 1))),
			}
			// Composite premultiplied color for NRGBA: need unpremultiplied.
			if bgA > 0.001 {
				out.R = uint8(math.Round(clamp(cr)))
				out.G = uint8(math.Round(clamp(cg)))
				out.B = uint8(math.Round(clamp(cb)))
			}
			img.Set(x, y, out)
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

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
