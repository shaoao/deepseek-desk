package appui

import (
	"math"
	"testing"
)

func wheelNormalizeDeg(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	return a
}

func TestWheelTargetAlwaysCentersSelectedSectorUnderPointer(t *testing.T) {
	const pointerDeg = 270.0 // screen -90°, straight up
	for n := 2; n <= 16; n++ {
		cur := 0.0
		for round := 0; round < 3; round++ {
			for idx := 0; idx < n; idx++ {
				target := wheelTargetRotation(idx, n, cur)
				if target < cur+360*6-1e-6 {
					t.Fatalf("n=%d idx=%d: target %.2f did not advance six turns from %.2f", n, idx, target, cur)
				}
				a0, a1 := wheelSectorBounds(idx, n, float32(target))
				center := wheelNormalizeDeg((float64(a0) + float64(a1)) / 2)
				delta := math.Abs(wheelNormalizeDeg(center - pointerDeg))
				if delta > 180 {
					delta = 360 - delta
				}
				if delta > 0.1 {
					t.Fatalf("n=%d idx=%d: sector center %.3f°, pointer %.1f° (offset %.3f°)", n, idx, center, pointerDeg, delta)
				}
				seg := 360.0 / float64(n)
				rel := wheelNormalizeDeg(pointerDeg - float64(a0))
				if rel <= 1.1 || rel >= seg-1.1 {
					t.Fatalf("n=%d idx=%d: pointer %.1f° sits on separator (sector %.1f..%.1f)", n, idx, pointerDeg, a0, a1)
				}
				cur = target
			}
		}
	}
}
