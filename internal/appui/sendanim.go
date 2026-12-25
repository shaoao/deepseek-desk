package appui

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// sendAnimStyle is one selectable send-message animation. All five are
// bespoke, GPU-friendly pen-and-paint effects driven by a single Draw pass per
// frame (AnimationFrame), so they stay smooth at 120 Hz without rebuilding the
// transcript every tick.
type sendAnimStyle struct {
	ID   string
	Name string
	Desc string
}

var sendAnimStyles = []sendAnimStyle{
	{
		ID:   "inhale",
		Name: "星尘吸入",
		Desc: "字符绕着气泡旋转着被吸进一点，再像星尘一样绽开，落成你的消息",
	},
	{
		ID:   "imessage",
		Name: "短信气泡",
		Desc: "从右下角轻轻弹出，带一圈柔光和向外扩散的涟漪",
	},
	{
		ID:   "ink",
		Name: "墨染涟漪",
		Desc: "像墨滴落入清水，颜色缓缓晕开，气泡在涟漪里凝成形",
	},
	{
		ID:   "feather",
		Name: "羽毛轻落",
		Desc: "从右上方轻盈飘落，带着一根小羽毛和渐隐的微光",
	},
	{
		ID:   "confetti",
		Name: "礼花绽放",
		Desc: "气泡落定的一瞬，细小的彩屑向四周欢快地散开",
	},
}

const defaultSendAnimID = "inhale"

// normalizeSendAnim maps unknown or empty values to the default style.
func normalizeSendAnim(id string) string {
	id = strings.TrimSpace(id)
	for _, s := range sendAnimStyles {
		if s.ID == id {
			return id
		}
	}
	return defaultSendAnimID
}

func sendAnimIndex(id string) int {
	id = normalizeSendAnim(id)
	for i, s := range sendAnimStyles {
		if s.ID == id {
			return i
		}
	}
	return 0
}

func sendAnimStyleByID(id string) sendAnimStyle {
	idx := sendAnimIndex(id)
	return sendAnimStyles[idx]
}

func sendAnimDuration(style string) time.Duration {
	switch normalizeSendAnim(style) {
	case "inhale":
		return 1050 * time.Millisecond
	case "imessage":
		return 760 * time.Millisecond
	case "ink":
		return 980 * time.Millisecond
	case "feather":
		return 900 * time.Millisecond
	case "confetti":
		return 880 * time.Millisecond
	}
	return 900 * time.Millisecond
}

// sendAnimFreshWindow is a little longer than the longest animation so the
// fresh row keeps its animation callbacks for the whole playback.
const sendAnimFreshWindow = 1400 * time.Millisecond

// applySendAnimBubbleMotion drives the bubble's transform with deterministic
// Keyframes. Unlike enter transitions on a newly mounted row (which can be
// coalesced by the list), Keyframes starts on the first frame the property is
// painted and keeps the keyed element animating without restarts.
func applySendAnimBubbleMotion(el ui.Element, style string, rowKey int) {
	style = normalizeSendAnim(style)
	if style == "inhale" {
		return
	}
	d := sendAnimDuration(style)
	key := func(prop string) string {
		return fmt.Sprintf("sa:%d:%s:%s", rowKey, style, prop)
	}
	opts := ui.KeyframeOptions{}
	var scaleFrames, xFrames, yFrames []ui.Keyframe
	var rotFrames []ui.Keyframe
	switch style {
	case "imessage":
		scaleFrames = []ui.Keyframe{
			{At: 0, Value: 0.58},
			{At: 300 * time.Millisecond, Value: 1.06, Ease: ui.EaseOut},
			{At: 500 * time.Millisecond, Value: 0.985, Ease: ui.EaseInOut},
			{At: d, Value: 1},
		}
		xFrames = []ui.Keyframe{{At: 0, Value: 10}, {At: 300 * time.Millisecond, Value: -2, Ease: ui.EaseOut}, {At: 520 * time.Millisecond, Value: 0}, {At: d, Value: 0}}
		yFrames = []ui.Keyframe{{At: 0, Value: 26}, {At: 300 * time.Millisecond, Value: -2, Ease: ui.EaseOut}, {At: 520 * time.Millisecond, Value: 0}, {At: d, Value: 0}}
	case "ink":
		scaleFrames = []ui.Keyframe{
			{At: 0, Value: 0.90},
			{At: 420 * time.Millisecond, Value: 1.012, Ease: ui.EaseOut},
			{At: 700 * time.Millisecond, Value: 0.997, Ease: ui.EaseInOut},
			{At: d, Value: 1},
		}
		xFrames = []ui.Keyframe{{At: 0, Value: 0}, {At: d, Value: 0}}
		yFrames = []ui.Keyframe{{At: 0, Value: 14}, {At: 480 * time.Millisecond, Value: -1, Ease: ui.EaseOut}, {At: d, Value: 0}}
	case "feather":
		scaleFrames = []ui.Keyframe{
			{At: 0, Value: 0.92},
			{At: 480 * time.Millisecond, Value: 1.012, Ease: ui.EaseOut},
			{At: 720 * time.Millisecond, Value: 0.998, Ease: ui.EaseInOut},
			{At: d, Value: 1},
		}
		xFrames = []ui.Keyframe{
			{At: 0, Value: 30},
			{At: 340 * time.Millisecond, Value: 10, Ease: ui.EaseInOut},
			{At: 650 * time.Millisecond, Value: -3, Ease: ui.EaseInOut},
			{At: d, Value: 0},
		}
		yFrames = []ui.Keyframe{
			{At: 0, Value: -34},
			{At: 340 * time.Millisecond, Value: 10, Ease: ui.EaseInOut},
			{At: 650 * time.Millisecond, Value: -2, Ease: ui.EaseInOut},
			{At: d, Value: 0},
		}
		rotFrames = []ui.Keyframe{
			{At: 0, Value: 2.6},
			{At: 360 * time.Millisecond, Value: 0.6, Ease: ui.EaseInOut},
			{At: 680 * time.Millisecond, Value: -0.4, Ease: ui.EaseInOut},
			{At: d, Value: 0},
		}
	case "confetti":
		scaleFrames = []ui.Keyframe{
			{At: 0, Value: 0.72},
			{At: 260 * time.Millisecond, Value: 1.07, Ease: ui.EaseOut},
			{At: 450 * time.Millisecond, Value: 0.975, Ease: ui.EaseInOut},
			{At: 620 * time.Millisecond, Value: 1.01, Ease: ui.EaseInOut},
			{At: d, Value: 1},
		}
		xFrames = []ui.Keyframe{{At: 0, Value: 16}, {At: 280 * time.Millisecond, Value: 0, Ease: ui.EaseOut}, {At: d, Value: 0}}
		yFrames = []ui.Keyframe{{At: 0, Value: 22}, {At: 260 * time.Millisecond, Value: -2, Ease: ui.EaseOut}, {At: 480 * time.Millisecond, Value: 0}, {At: d, Value: 0}}
	}
	sc := el.Keyframes(key("sc"), scaleFrames, opts)
	x := el.Keyframes(key("tx"), xFrames, opts)
	y := el.Keyframes(key("ty"), yFrames, opts)
	el.TransformOrigin(1, 1).Scale(sc, sc).Translate(x, y)
	if rotFrames != nil {
		rot := el.Keyframes(key("rot"), rotFrames, opts)
		el.Rotate(rot)
	}
}

// sendAnimContentOpacity keeps the real text/files hidden while the bubble is
// still being drawn by particles, then fades them in on the landing beat.
func sendAnimContentOpacity(el ui.Element, style string, rowKey int) float32 {
	style = normalizeSendAnim(style)
	d := sendAnimDuration(style)
	at := func(frac float32) time.Duration {
		return time.Duration(float32(d) * frac)
	}
	var frames []ui.Keyframe
	switch style {
	case "inhale":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.44), Value: 0},
			{At: at(0.58), Value: 0.45, Ease: ui.EaseOut},
			{At: at(0.86), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	case "imessage":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.16), Value: 0},
			{At: at(0.42), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	case "ink":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.28), Value: 0},
			{At: at(0.76), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	case "feather":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.24), Value: 0},
			{At: at(0.72), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	case "confetti":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.15), Value: 0},
			{At: at(0.38), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	}
	return el.Keyframes(fmt.Sprintf("sa:%d:%s:content", rowKey, style), frames, ui.KeyframeOptions{})
}

// applySendAnimActions fades the copy/edit actions up just after the bubble
// settles, using the same keyed-clock mechanism as the bubble.
func applySendAnimActions(el ui.Element, style string, rowKey int) {
	style = normalizeSendAnim(style)
	key := func(prop string) string {
		return fmt.Sprintf("sa:%d:%s:act-%s", rowKey, style, prop)
	}
	op := el.Keyframes(key("op"), []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 150 * time.Millisecond, Value: 0},
		{At: 360 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}, ui.KeyframeOptions{})
	ty := el.Keyframes(key("ty"), []ui.Keyframe{
		{At: 0, Value: 6},
		{At: 150 * time.Millisecond, Value: 6},
		{At: 360 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
	}, ui.KeyframeOptions{})
	el.Opacity(op).Translate(0, ty)
}

// sendAnimElapsed returns normalized progress and whether the animation is
// still running. t0 is captured at send time.
func sendAnimElapsed(t0 time.Time, dur time.Duration) (float32, bool) {
	if t0.IsZero() {
		return 1, false
	}
	elapsed := time.Since(t0)
	if elapsed >= dur {
		return 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	return float32(elapsed) / float32(dur), true
}

// sendAnimBackground paints the bubble's own fill and any behind-bubble ink
// glow. The bubble element itself is background-less while its animation is
// running, giving exact frame-by-frame control over alpha and scale.
func sendAnimBackground(pt *ui.Painter, r ui.Rect, p palette, style string, t0 time.Time, dur time.Duration) {
	style = normalizeSendAnim(style)
	t, running := sendAnimElapsed(t0, dur)
	if !running {
		pt.Fill(r, p.userBubble, 18)
		return
	}
	pt.AnimationFrame()
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	const rad float32 = 18

	switch style {
	case "inhale":
		// Soft bloom gathering at the focus point before release.
		if t > 0.28 && t < 0.64 {
			u := clamp01((t - 0.28) / 0.36)
			glow := 5 + 24*saEaseOutCubic(u)
			alpha := (1 - u) * 0.30
			pt.Fill(ui.Rect{X: cx - glow, Y: cy - glow, W: glow * 2, H: glow * 2}, p.accent.Alpha(alpha), glow)
		}
		// The bubble grows in with a gentle overshoot as the characters land.
		if t > 0.42 {
			u := clamp01((t - 0.42) / 0.55)
			sc := 0.86 + 0.14*saEaseOutBack(u)
			w, h := r.W*sc, r.H*sc
			rr := ui.Rect{X: cx - w/2, Y: cy - h/2, W: w, H: h}
			pt.Fill(rr, p.userBubble.Alpha(saSmoothstep(0.42, 0.74, t)), rad)
		}
	case "imessage":
		a := saSmoothstep(0, 0.16, t)
		tint := 0.18 * (1 - saSmoothstep(0, 0.52, t))
		pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
		if sa := (1 - saSmoothstep(0.05, 0.55, t)) * 0.36; sa > 0.002 {
			pt.Stroke(r, p.accent.Alpha(sa), rad, 1.2)
		}
	case "ink":
		// Watercolour blooms spreading from the centre behind the glassy
		// bubble, then the bubble solidifies inside them.
		bloom := saEaseOutCubic(clamp01(t / 0.78))
		base := minFloat32(r.W, r.H) * 0.20
		for k := 0; k < 3; k++ {
			rad0 := base + float32(k)*8
			rr := rad0 * (0.35 + 1.05*bloom) + float32(k)*4
			ox := cx + (float32(k)-1)*9*bloom
			oy := cy + (float32(k%2) - 0.5)*7*bloom
			alpha := (1 - t) * (0.12 - float32(k)*0.028)
			if alpha > 0.002 {
				col := p.accent.Mix(p.userBubble, 0.35+float32(k)*0.14).Alpha(alpha)
				pt.Fill(ui.Rect{X: ox - rr, Y: oy - rr, W: rr * 2, H: rr * 2}, col, rr)
			}
		}
		a := saSmoothstep(0, 0.34, t)
		tint := 0.16 * (1 - saSmoothstep(0.08, 0.78, t))
		pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
	case "feather":
		a := saSmoothstep(0, 0.24, t)
		tint := 0.10 * (1 - saSmoothstep(0, 0.55, t))
		pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
		if sa := (1 - saSmoothstep(0, 0.45, t)) * 0.22; sa > 0.002 {
			pt.Stroke(r, p.accent.Alpha(sa), rad, 1.1)
		}
	case "confetti":
		a := saSmoothstep(0, 0.10, t)
		tint := 0.20 * (1 - saSmoothstep(0, 0.36, t))
		pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
		if t < 0.32 {
			u := t / 0.32
			gr := minFloat32(r.W, r.H)*0.5 + 18*u
			pt.Fill(ui.Rect{X: cx - gr, Y: cy - gr, W: gr * 2, H: gr * 2}, p.accent.Alpha((1 - u) * 0.16), gr)
		}
	default:
		pt.Fill(r, p.userBubble, rad)
	}
}

// sendAnimForeground paints the moving glyphs, ripples, feather and confetti
// over the bubble content.
func sendAnimForeground(pt *ui.Painter, r ui.Rect, p palette, style string, t0 time.Time, dur time.Duration, text string) {
	style = normalizeSendAnim(style)
	t, running := sendAnimElapsed(t0, dur)
	if !running {
		return
	}
	pt.AnimationFrame()
	cx, cy := r.X+r.W/2, r.Y+r.H/2

	switch style {
	case "inhale":
		glyphs := sendParticleGlyphs(text, 12)
		n := float32(len(glyphs))
		const inhaleEnd = float32(0.42)
		const releaseStart = float32(0.46)

		// Phase 1: characters spiral inward toward a single bright point.
		if t < inhaleEnd+0.02 {
			prog := clamp01(t / inhaleEnd)
			e := prog * prog * prog
			alphaIn := clamp01(prog * 5)
			for i, g := range glyphs {
				fi := float32(i)
				ang := fi*2*math.Pi/n + 0.55
				spin := ang + prog*2.3*math.Pi
				rx := minF(maxF(r.W*0.58, 64), 240) + 10*float32(i%3)
				ry := minF(maxF(r.H*0.72, 28), 90) + 9*float32((i+1)%3)
				k := 1 - e
				wob := float32(math.Sin(float64(prog*7+fi)))
				x := cx + float32(math.Cos(float64(spin)))*rx*k
				y := cy + float32(math.Sin(float64(spin)))*ry*k + wob*(1-k)*4
				a := alphaIn * (1 - saSmoothstep(0.70, 1, prog))
				size := 14.5 - 3.2*prog + float32(i%3)*1.0
				col := p.text.Mix(p.accent, 0.32+0.30*prog).Alpha(a * 0.94)
				saDrawGlyphCentered(pt, x, y, g, size, col)
			}
		}

		// Flash ring at the gathering point.
		if t >= 0.36 && t <= 0.64 {
			u := clamp01((t - 0.36) / 0.28)
			ring := 4 + 27*saEaseOutCubic(u)
			pt.Stroke(ui.Rect{X: cx - ring, Y: cy - ring, W: ring * 2, H: ring * 2},
				p.accent.Alpha((1 - u) * 0.58), ring, 1.8)
			if u < 0.5 {
				core := 3.5 * (1 - u/0.5)
				pt.Fill(ui.Rect{X: cx - core, Y: cy - core, W: core * 2, H: core * 2},
					p.accent.Alpha(0.95), core)
			}
		}

		// Phase 2: characters burst outward and settle across the bubble.
		if t > releaseStart {
			prog := clamp01((t - releaseStart) / (1 - releaseStart))
			e := 1 - float32(math.Exp(-5.4*float64(prog)))*float32(math.Cos(10.2*float64(prog)))
			alphaOut := 1 - saSmoothstep(0.52, 0.97, prog)
			cols := int(math.Ceil(math.Sqrt(float64(n*1.7))))
			if cols < 2 {
				cols = 2
			}
			innerW := maxF(r.W-44, 24)
			innerH := minF(r.H*0.42, 20)
			for i, g := range glyphs {
				fi := float32(i)
				// Scatter target: a left-to-right, slightly staggered grid
				// inside the bubble so the release feels like letters landing.
				gx := float32(i % cols)
				gy := float32(i / cols)
				tx := r.X + 22 + gx*innerW/maxF(float32(cols-1), 1)
				ty := cy + (gy-0.5)*innerH + float32(math.Sin(float64(fi*2.1)))*3
				x := cx + (tx-cx)*e
				y := cy + (ty-cy)*e
				size := 11.5 + float32(i%3)*1.2
				col := p.accent.Mix(p.text, 0.25).Alpha(alphaOut * 0.95)
				saDrawGlyphCentered(pt, x, y, g, size, col)
			}
		}
	case "imessage":
		ox, oy := r.X+r.W-6, r.Y+r.H-6
		// Two soft ripples leave the bubble's lower-right corner.
		for k := 0; k < 2; k++ {
			delay := float32(k) * 0.10
			u := clamp01((t - delay) / 0.58)
			if u <= 0 || u >= 1 {
				continue
			}
			rad := 10 + 72*saEaseOutCubic(u)
			pt.Stroke(ui.Rect{X: ox - rad, Y: oy - rad, W: rad * 2, H: rad * 2},
				p.accent.Alpha((1 - u) * (0.42 - float32(k)*0.12)), rad, 1.8)
		}
		// A handful of tiny sparks fan upward from the corner.
		if t < 0.46 {
			u := clamp01(t / 0.46)
			spread := 26 + 34*saEaseOutCubic(u)
			for k := 0; k < 6; k++ {
				ang := -math.Pi*0.5 + (float32(k)-2.5)*0.30
				x := ox + float32(math.Cos(float64(ang)))*spread
				y := oy + float32(math.Sin(float64(ang)))*spread
				rad := (1.9 - 1.2*u) * (0.7 + 0.3*float32(k%2))
				col := p.accent.Mix(p.text, 0.25).Alpha((1 - u) * 0.55)
				pt.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, col, rad)
			}
		}
	case "ink":
		// Slow concentric ripples around the settling ink.
		for k := 0; k < 2; k++ {
			delay := float32(k) * 0.16
			u := clamp01((t - delay) / 0.82)
			if u <= 0 || u >= 1 {
				continue
			}
			rad := 12 + 64*saEaseOutCubic(u)
			pt.Stroke(ui.Rect{X: cx - rad, Y: cy - rad*0.82, W: rad * 2, H: rad * 1.64},
				p.accent.Alpha((1 - u) * (0.22 - float32(k)*0.07)), rad, 1.3)
		}
		// A couple of drops falling in at the start.
		if t < 0.34 {
			u := t / 0.34
			for k := 0; k < 3; k++ {
				p0 := clamp01(u*1.2 - float32(k)*0.10)
				if p0 <= 0 || p0 >= 1 {
					continue
				}
				x := cx + (float32(k)-1)*minFloat32(r.W*0.28, 64)
				y := cy - 28*(1-p0) + float32(k)*3*p0
				rad := (2.4 - 1.4*p0) * (0.8 + 0.2*float32(k))
				col := p.accent.Mix(p.text, 0.3).Alpha((1 - p0) * 0.5)
				pt.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, col, rad)
			}
		}
	case "feather":
		fade := 1 - saSmoothstep(0.58, 0.98, t)
		if fade > 0.002 {
			// A small feather drifts down toward the bubble's top-right.
			fx := r.X + r.W - 52 + 24*(1-t) + 2.6*float32(math.Sin(float64(t*8.5)))
			fy := r.Y - 30 - 12*(1-t) + 3.0*float32(math.Cos(float64(t*7.0)))
			a := fade * 0.9
			featherCol := p.accent.Mix(p.text, 0.18)
			spine := &ui.Path{}
			spine.MoveTo(fx-11, fy-10)
			spine.QuadTo(fx+3, fy-1, fx+14, fy+10)
			pt.StrokePath(spine, 1.8, featherCol.Alpha(a))
			for k := 0; k < 4; k++ {
				u := 0.20 + float32(k)*0.18
				bx := fx - 11 + 25*u
				by := fy - 10 + 20*u
				upper := &ui.Path{}
				upper.MoveTo(bx, by)
				upper.QuadTo(bx+1.5, by-6.4, bx+7.4, by-7.4)
				pt.StrokePath(upper, 1.35, featherCol.Mix(p.text, 0.25).Alpha(a*0.85))
				lower := &ui.Path{}
				lower.MoveTo(bx, by)
				lower.QuadTo(bx+4.4, by+1.0, bx+6.8, by+3.2)
				pt.StrokePath(lower, 1.35, featherCol.Mix(p.text, 0.25).Alpha(a*0.85))
			}
			// Fading stardust along the path it just travelled.
			for k := 0; k < 14; k++ {
				u := float32(k) / 13
				x := r.X + r.W - 24 + u*48 + float32(math.Sin(float64(u*6+t*6)))*3
				y := r.Y + r.H*0.42 - u*40 + float32(math.Cos(float64(u*5+t*6)))*3
				rad := 1.0 + (1-u)*2.4
				col := p.accent.Mix(p.text, 0.3).Alpha((1 - u) * fade * 0.62)
				pt.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, col, rad)
			}
		}
	case "confetti":
		ox := r.X + r.W - 26
		oy := r.Y + r.H*0.42
		// Initial pop of light.
		if t < 0.30 {
			u := t / 0.30
			gr := 5 + 20*saEaseOutCubic(u)
			pt.Fill(ui.Rect{X: ox - gr, Y: oy - gr, W: gr * 2, H: gr * 2}, p.accent.Alpha((1 - u) * 0.38), gr)
		}
		colors := [6]ui.Color{
			p.accent,
			ui.Hex("#FF9F0A"),
			ui.Hex("#34C759"),
			ui.Hex("#FF375F"),
			ui.Hex("#5E5CE6"),
			ui.Hex("#64D2FF"),
		}
		alpha := 1 - saSmoothstep(0.58, 0.98, t)
		for i := 0; i < 20; i++ {
			fi := float32(i)
			h1 := saHash(fi + 1.7)
			h2 := saHash(fi*2.3 + 9.1)
			h3 := saHash(fi*3.7 + 4.2)
			// Fan mostly upward and to the left from the bubble's right edge.
			ang := -math.Pi * (0.08 + 0.78*h1)
			speed := 56 + 64*h2
			vx := float32(math.Cos(float64(ang))) * speed
			vy := float32(math.Sin(float64(ang))) * speed
			x := ox + vx*t + float32(math.Sin(float64(fi*1.9+t*9)))*3
			y := oy + vy*t + 96*t*t
			col := colors[i%len(colors)].Alpha(alpha * 0.95)
			switch i % 3 {
			case 0:
				w := 5.2 - 1.4*h3
				h := 3.2 + 1.8*h3
				pt.Fill(ui.Rect{X: x - w/2, Y: y - h/2, W: w, H: h}, col, 1.2)
			case 1:
				rad := 1.8 + 1.6*h3
				pt.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, col, rad)
			default:
				pt.Fill(ui.Rect{X: x - 1.6, Y: y - 3.6, W: 3.2, H: 7.2}, col, 1.6)
			}
		}
	}
}

func saDrawGlyphCentered(pt *ui.Painter, x, y float32, g rune, size float32, col ui.Color) {
	w := size * 0.60
	if g > 0x2E80 {
		w = size
	}
	pt.Text(x-w/2, y-size*0.62, string(g), size, col)
}

func sendParticleGlyphs(text string, maxN int) []rune {
	var all []rune
	for _, r := range text {
		if !unicode.IsSpace(r) {
			all = append(all, r)
		}
	}
	if len(all) == 0 {
		return []rune("✦✧✦")
	}
	if len(all) <= maxN {
		return all
	}
	out := make([]rune, 0, maxN)
	for i := 0; i < maxN; i++ {
		out = append(out, all[i*len(all)/maxN])
	}
	return out
}

func saHash(v float32) float32 {
	x := math.Sin(float64(v)*12.9898) * 43758.5453
	x = x - math.Floor(x)
	return float32(x)
}

func saSmoothstep(a, b, x float32) float32 {
	if b <= a {
		return 1
	}
	t := clamp01((x - a) / (b - a))
	return t * t * (3 - 2*t)
}

func saEaseOutCubic(x float32) float32 {
	x = clamp01(x)
	u := 1 - x
	return 1 - u*u*u
}

func saEaseOutBack(x float32) float32 {
	x = clamp01(x)
	const c1 float32 = 1.70158
	const c3 = c1 + 1
	u := x - 1
	return 1 + c3*u*u*u + c1*u*u
}