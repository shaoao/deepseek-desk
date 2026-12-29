package appui

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"deepmac/internal/service"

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
		ID:   "none",
		Name: "无",
		Desc: "关闭发送动画，消息直接出现，干净利落不打扰阅读",
	},
	{
		ID:   "lift",
		Name: "气泡升起",
		Desc: "发送键处亮起一颗小气泡，沿弧线一路上浮到消息位置，轻轻落定",
	},
	{
		ID:   "beam",
		Name: "流光",
		Desc: "一束柔光从输入框蜿蜒而上，抵达时点亮气泡，光泽随之扫过",
	},
	{
		ID:   "ribbon",
		Name: "丝带",
		Desc: "一条细丝带从发送键轻扬而起，绕到消息处，把气泡从左到右铺展开",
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
	{
		ID:   "random",
		Name: "随机",
		Desc: "每次发送随机启用一种连贯动画，常换常新，总有惊喜",
	},
}

const (
	defaultSendAnimID = "lift"
	noneSendAnimID    = "none"
	randomSendAnimID  = "random"
)

// sendAnimRandomPool holds the five bespoke effects the random mode chooses
// from (default and random itself are not part of the draw).
var sendAnimRandomPool = []string{"lift", "beam", "ribbon", "feather", "confetti"}

// normalizeSendAnim maps empty or legacy "default" values to the software
// default (气泡升起). Unknown IDs also fall back to that default; "none" is the
// explicit no-animation choice.
func normalizeSendAnim(id string) string {
	id = strings.TrimSpace(id)
	if id == "default" {
		return defaultSendAnimID
	}
	for _, s := range sendAnimStyles {
		if s.ID == id {
			return id
		}
	}
	return defaultSendAnimID
}

// resolveSendAnim picks the concrete animation for one send. Random is rolled
// once at send time and stored on the App, so every frame of that send plays
// the same effect instead of re-rolling mid-flight.
func resolveSendAnim(id string) string {
	id = normalizeSendAnim(id)
	if id == randomSendAnimID {
		return sendAnimRandomPool[rand.IntN(len(sendAnimRandomPool))]
	}
	return id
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
	case "none":
		return 240 * time.Millisecond
	case "lift":
		return 980 * time.Millisecond
	case "beam":
		return 1040 * time.Millisecond
	case "ribbon":
		return 1080 * time.Millisecond
	case "feather":
		return 900 * time.Millisecond
	case "confetti":
		return 880 * time.Millisecond
	}
	return 1000 * time.Millisecond
}

// sendAnimFromComposer reports whether this style animates continuously from
// the send button up to the message bubble (drawn by the window-level overlay
// so the trail can leave the composer without being clipped by the list).
func sendAnimFromComposer(style string) bool {
	switch normalizeSendAnim(style) {
	case "lift", "beam", "ribbon":
		return true
	}
	return false
}

// sendAnimFreshWindow is a little longer than the longest animation so the
// fresh row keeps its animation callbacks for the whole playback.
const sendAnimFreshWindow = 1500 * time.Millisecond

// applySendAnimBubbleMotion drives the bubble transform for the two settling
// effects (feather and confetti) with deterministic Keyframes. The three
// from-composer effects travel on their own draw pass instead.
func applySendAnimBubbleMotion(el ui.Element, style string, rowKey int) {
	style = normalizeSendAnim(style)
	if style != "feather" && style != "confetti" {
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
// still being drawn by the animation, then fades them in on the landing beat.
func sendAnimContentOpacity(el ui.Element, style string, rowKey int) float32 {
	style = normalizeSendAnim(style)
	d := sendAnimDuration(style)
	at := func(frac float32) time.Duration {
		return time.Duration(float32(d) * frac)
	}
	var frames []ui.Keyframe
	switch style {
	case "lift":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.72), Value: 0},
			{At: at(0.80), Value: 0.55, Ease: ui.EaseOut},
			{At: at(0.90), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	case "beam":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.64), Value: 0},
			{At: at(0.78), Value: 0.6, Ease: ui.EaseOut},
			{At: at(0.92), Value: 1, Ease: ui.EaseOut},
			{At: d, Value: 1},
		}
	case "ribbon":
		frames = []ui.Keyframe{
			{At: 0, Value: 0},
			{At: at(0.84), Value: 0},
			{At: at(0.90), Value: 0.6, Ease: ui.EaseOut},
			{At: at(0.98), Value: 1, Ease: ui.EaseOut},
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
	d := sendAnimDuration(style)
	startFrac, endFrac := float32(0.17), float32(0.40)
	if sendAnimFromComposer(style) {
		startFrac, endFrac = 0.74, 0.98
	}
	start := time.Duration(float32(d) * startFrac)
	end := time.Duration(float32(d) * endFrac)
	key := func(prop string) string {
		return fmt.Sprintf("sa:%d:%s:act-%s", rowKey, style, prop)
	}
	op := el.Keyframes(key("op"), []ui.Keyframe{
		{At: 0, Value: 0},
		{At: start, Value: 0},
		{At: end, Value: 1, Ease: ui.EaseOut},
	}, ui.KeyframeOptions{})
	ty := el.Keyframes(key("ty"), []ui.Keyframe{
		{At: 0, Value: 6},
		{At: start, Value: 6},
		{At: end, Value: 0, Ease: ui.EaseOut},
	}, ui.KeyframeOptions{})
	el.Opacity(op).Translate(0, ty)
}

// applySendAnimPose plays a send entrance through AnimatePose so every
// animation frame is paint-only (Core Animation/WAAPI) instead of rebuilding
// the whole window view for each Keyframes tick. The first frame places the
// elements at their start pose and asks for one more build; the second build
// retargets them home with the spring/ease, after which the engine animates
// them without calling the Go view again.
//
// `first` is true only on the first frame of that send. style "none" must
// handle its bubble via plain send; pass content == nil then.
func applySendAnimPose(bubble, content, actions ui.Element, style string, first bool, c *ui.Context) {
	style = normalizeSendAnim(style)
	home := ui.Pose{} // Fade 0 = fully opaque in mygo's pose convention
	hasContent := content != (ui.Element{})
	hasActions := actions != (ui.Element{})
	if style == noneSendAnimID {
		return
	}
	// Bubble pose for styles that move the whole bubble (feather/confetti).
	var start ui.Pose
	hasBubblePose := false
	bubbleAnim := motionSend
	switch style {
	case "feather":
		start = ui.Pose{X: 30, Y: -34, Scale: 0.92, Rotate: 2.6}
		hasBubblePose = true
		bubbleAnim = ui.Animation{Spring: ui.SpringOptions{Duration: sendAnimDuration(style), Bounce: 0.18}}
	case "confetti":
		start = ui.Pose{X: 16, Y: 22, Scale: 0.72}
		hasBubblePose = true
		bubbleAnim = ui.Animation{Spring: ui.SpringOptions{Duration: sendAnimDuration(style), Bounce: 0.28}}
	}
	if first {
		if hasBubblePose {
			bubble.AnimatePose(start, bubbleAnim)
		}
		if hasContent {
			content.AnimatePose(ui.Pose{Fade: 1}, ui.Animation{Duration: time.Millisecond, Ease: ui.Linear})
		}
		if hasActions {
			actions.AnimatePose(ui.Pose{Y: 6, Fade: 1}, ui.Animation{Duration: time.Millisecond, Ease: ui.Linear})
		}
		c.Invalidate()
		return
	}
	if hasBubblePose {
		bubble.AnimatePose(home, bubbleAnim)
	}
	if hasContent {
		content.AnimatePose(home, ui.Animation{
			Duration: sendAnimContentFade(style), Ease: ui.EaseOut, Delay: sendAnimContentStart(style),
		})
	}
	if hasActions {
		actions.AnimatePose(home, ui.Animation{
			Duration: 220 * time.Millisecond, Ease: ui.EaseOut, Delay: sendAnimActionsStart(style),
		})
	}
}

// sendAnimContentStart is when the real text fades in relative to the send
// clock. It matches the old Keyframes handoff beats.
func sendAnimContentStart(style string) time.Duration {
	d := sendAnimDuration(style)
	switch normalizeSendAnim(style) {
	case "lift":
		return time.Duration(float32(d) * 0.72)
	case "beam":
		return time.Duration(float32(d) * 0.64)
	case "ribbon":
		return time.Duration(float32(d) * 0.84)
	case "feather":
		return time.Duration(float32(d) * 0.22)
	case "confetti":
		return time.Duration(float32(d) * 0.14)
	}
	return 0
}

func sendAnimContentFade(style string) time.Duration {
	d := sendAnimDuration(style)
	switch normalizeSendAnim(style) {
	case "lift", "beam":
		return time.Duration(float32(d) * 0.20)
	case "ribbon":
		return time.Duration(float32(d) * 0.14)
	case "feather":
		return time.Duration(float32(d) * 0.46)
	case "confetti":
		return time.Duration(float32(d) * 0.24)
	}
	return 200 * time.Millisecond
}

func sendAnimActionsStart(style string) time.Duration {
	d := sendAnimDuration(style)
	frac := float32(0.17)
	if sendAnimFromComposer(style) {
		frac = 0.74
	}
	return time.Duration(float32(d) * frac)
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

// sendAnimFillAlpha is how visible the bubble's own fill is at progress t.
// The hand-drawn outline fades in on the same curve.
func sendAnimFillAlpha(style string, t float32) float32 {
	switch normalizeSendAnim(style) {
	case "lift":
		return saSmoothstep(0.66, 0.76, t)
	case "beam":
		return saSmoothstep(0.44, 0.64, t)
	case "ribbon":
		return saSmoothstep(0.78, 0.86, t)
	case "feather":
		return saSmoothstep(0, 0.24, t)
	case "confetti":
		return saSmoothstep(0, 0.10, t)
	}
	return 1
}

// sendAnimBackground paints the bubble's own fill and any behind-bubble glow.
// The bubble element itself is background-less while its animation is running,
// giving exact frame-by-frame control over alpha and scale.
func sendAnimBackground(pt *ui.Painter, r ui.Rect, p palette, style string, t0 time.Time, dur time.Duration, radius float32) {
	style = normalizeSendAnim(style)
	t, running := sendAnimElapsed(t0, dur)
	if !running {
		pt.Fill(r, p.userBubble, radius)
		return
	}
	pt.AnimationFrame()
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := radius

	switch style {
	case "lift", "beam", "ribbon":
		// The travelling bubble/wipe is painted by the window-level overlay
		// directly above the real bubble; hand off to this element fill at
		// the exact handoff beat so the switch is invisible.
		a := sendAnimFillAlpha(style, t)
		var tint float32
		switch style {
		case "lift":
			// Element fill is complete before the overlay's flying bubble
			// starts fading out, so the crossfade reveals the same colour.
			tint = 0.10 * (1 - saSmoothstep(0.46, 0.72, t))
		case "beam":
			tint = 0.20 * (1 - saSmoothstep(0.44, 0.76, t))
		case "ribbon":
			tint = 0.16 * (1 - saSmoothstep(0.52, 0.82, t))
		}
		if a > 0.002 {
			pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
		}
	case "feather":
		a := sendAnimFillAlpha(style, t)
		tint := 0.10 * (1 - saSmoothstep(0, 0.55, t))
		pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
		if sa := (1 - saSmoothstep(0, 0.45, t)) * 0.22; sa > 0.002 {
			pt.Stroke(r, p.accent.Alpha(sa), rad, 1.1)
		}
	case "confetti":
		a := sendAnimFillAlpha(style, t)
		tint := 0.20 * (1 - saSmoothstep(0, 0.36, t))
		pt.Fill(r, p.userBubble.Mix(p.accent, tint).Alpha(a), rad)
		if t < 0.32 {
			u := t / 0.32
			gr := minFloat32(r.W, r.H)*0.5 + 18*u
			pt.Fill(ui.Rect{X: cx - gr, Y: cy - gr, W: gr * 2, H: gr * 2}, p.accent.Alpha((1-u)*0.16), gr)
		}
	default:
		pt.Fill(r, p.userBubble, rad)
	}
}

// sendAnimHandAlpha returns how strongly the hand-drawn bubble treatment
// should be painted at the current moment. It shares the fill's fade-in so
// the pen outline appears together with the bubble and stays at full ink
// once the animation has finished.
func sendAnimHandAlpha(style string, t0 time.Time, dur time.Duration) float32 {
	t, running := sendAnimElapsed(t0, dur)
	if !running {
		return 1
	}
	return sendAnimFillAlpha(style, t)
}

// sendAnimForeground paints effects that sit on the bubble around it
// (feather and confetti). The from-composer effects live in the overlay.
func sendAnimForeground(pt *ui.Painter, r ui.Rect, p palette, style string, t0 time.Time, dur time.Duration, text string) {
	style = normalizeSendAnim(style)
	if sendAnimFromComposer(style) {
		return
	}
	t, running := sendAnimElapsed(t0, dur)
	if !running {
		return
	}
	pt.AnimationFrame()

	switch style {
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
			pt.Fill(ui.Rect{X: ox - gr, Y: oy - gr, W: gr * 2, H: gr * 2}, p.accent.Alpha((1-u)*0.38), gr)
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

// saPoint is a position in window coordinates.
type saPoint struct{ x, y float32 }

// sendButtonCenter returns the last measured centre of the composer's send
// button, which is where the from-composer animations launch.
func (a *App) sendButtonCenter() (saPoint, bool) {
	r := a.sendBtnRect
	if r.W <= 1 || r.H <= 1 {
		return saPoint{}, false
	}
	return saPoint{x: r.X + r.W/2, y: r.Y + r.H/2}, true
}

// sendAnimOverlay draws the three continuous "send button → bubble" effects
// above the whole page, so the trail can visibly leave the composer instead of
// being clipped at the transcript's bottom edge. It tracks the live bubble
// rect every frame, so streaming layout shifts stay glued to the bubble.
func (a *App) sendAnimOverlay(c *ui.Context, p palette, snap service.Snapshot, clipTop float32) {
	if a.sendAnimAt.IsZero() || rendererReduceMotion(c) {
		return
	}
	style := normalizeSendAnim(a.sendAnimKind)
	if !sendAnimFromComposer(style) {
		return
	}
	dur := sendAnimDuration(style)
	if time.Since(a.sendAnimAt) >= dur {
		return
	}
	if !(a.sendAnimSession == snap.CurrentID || a.sendAnimDraft) {
		return
	}
	r := a.sendBubbleRect
	if r.W <= 2 || r.H <= 2 {
		return
	}
	src := a.sendAnimSrc
	if src.x == 0 && src.y == 0 {
		src = saPoint{x: r.X + r.W - 26, y: r.Y + r.H + 150}
	}
	if src.y <= r.Y+r.H*0.6 {
		// The recorded button is not below the bubble (layout changed
		// drastically): fall back to a sensible launch point under it.
		src = saPoint{x: r.X + r.W - 26, y: r.Y + r.H + 150}
	}
	t0 := a.sendAnimAt
	ui.Box(c).Key("send-anim-overlay").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		IgnoreInput(true).Draw(func(pt *ui.Painter, box ui.Rect) {
		paint := func() { sendAnimOverlayPaint(pt, r, src, p, style, t0, dur) }
		if clipTop > box.Y {
			pt.Clip(ui.Rect{X: box.X, Y: clipTop, W: box.W, H: box.Y + box.H - clipTop}, 0, paint)
			return
		}
		paint()
	})
}

// sendAnimOverlayPaint paints the travelling bubble / light / ribbon in window
// coordinates. r is the final bubble rect and src is the send button centre.
func sendAnimOverlayPaint(pt *ui.Painter, r ui.Rect, src saPoint, p palette, style string, t0 time.Time, dur time.Duration) {
	t, running := sendAnimElapsed(t0, dur)
	if !running {
		return
	}
	pt.AnimationFrame()

	// Lift grows into the bubble at its centre. Beam and ribbon land on the
	// bubble's lower edge instead, so their trail never crosses the text; the
	// ribbon lands near the right edge where its right-to-left wipe begins.
	target := saPoint{x: r.X + r.W/2, y: r.Y + r.H/2}
	switch style {
	case "beam":
		target = saPoint{x: r.X + r.W/2, y: r.Y + r.H + 1}
	case "ribbon":
		target = saPoint{x: r.X + r.W - 22, y: r.Y + r.H - 1}
	}
	p0, p1, p2, p3 := saSendPath(src, target)
	cx, cy := target.x, target.y

	// A tiny pulse on the send button as the animation launches.
	if t < 0.20 {
		u := t / 0.20
		rad := 12 + 14*saEaseOutCubic(u)
		pt.Stroke(saCircleRect(src, rad), p.accent.Alpha((1-u)*0.5), rad, 1.6)
	}

	switch style {
	case "lift":
		const travel = float32(0.68)
		const end = float32(0.82)
		if t >= end {
			return
		}
		q := saEaseInOutCubic(clamp01(t / travel))
		pos := saCubicAt(p0, p1, p2, p3, q)
		// Start as a small seed at the send button and let it bloom into the
		// full bubble only as it arrives, so a blank full-width rectangle never
		// hangs in mid-air.
		sizeT := saEaseInCubic(q)
		w := saLerp(30, r.W, sizeT)
		h := saLerp(30, r.H, sizeT)
		rad := saLerp(15, 18, sizeT)
		if t > travel {
			u := clamp01((t - travel) / (end - travel))
			sc := 1 + 0.022*float32(math.Sin(float64(u*math.Pi)))
			w, h, rad = r.W*sc, r.H*sc, 18
			pos = target
		}

		// Soft afterglow dots trailing down the path behind the seed bubble.
		if q > 0.03 && t <= travel {
			fadeTrail := 1 - saSmoothstep(0.62, 0.95, q)
			for k := 1; k <= 9; k++ {
				qq := q - float32(k)*0.038
				if qq <= 0 {
					break
				}
				gp := saCubicAt(p0, p1, p2, p3, qq)
				gr := saLerp(6.5, 2.0, float32(k)/9)
				ga := (1 - float32(k)/10) * 0.30 * fadeTrail
				pt.Fill(saCircleRect(gp, gr*1.9), p.accent.Alpha(ga*0.25), gr*1.9)
				pt.Fill(saCircleRect(gp, gr), p.accent.Alpha(ga), gr)
			}
		}

		// The flying bubble is composited over the window background so it
		// reads as one solid surface while crossing over messages. On landing
		// it crossfades into the real bubble underneath, which already holds
		// the text at the same tint/position.
		flight := p.userBubble.Mix(p.accent, 0.34*(1-q)).Over(p.bg)
		alpha := saSmoothstep(0, 0.05, t) * (1 - saSmoothstep(0.72, 0.82, t))
		br := ui.Rect{X: pos.x - w/2, Y: pos.y - h/2, W: w, H: h}
		pt.Fill(br, flight.Alpha(alpha), rad)
		if sa := 0.34 * (1 - q) * alpha; sa > 0.004 {
			pt.Stroke(br, p.accent.Alpha(sa), rad, 1.1)
		}
	case "beam":
		const travel = float32(0.56)
		const end = float32(0.82)
		q := saEaseInOutCubic(clamp01(t / travel))
		trailFade := 1 - saSmoothstep(0.58, 0.80, t)
		if t < 0.80 && q > 0.005 {
			// A tapered comet tail: wide faint glow, accent body, bright core.
			tail := maxF(0, q-0.34)
			if t > travel {
				// On arrival the tail pulls into the bubble and dissolves.
				pull := saSmoothstep(travel, 0.78, t)
				tail = saLerp(tail, 1, pull)
			}
			if q-tail > 0.004 {
				tailPath := saCubicPath(p0, p1, p2, p3, tail, q, 14)
				pt.StrokePath(tailPath, 9.0, p.accent.Alpha(trailFade*0.09))
				pt.StrokePath(tailPath, 3.4, p.accent.Alpha(trailFade*0.30))
				bodyPath := saCubicPath(p0, p1, p2, p3, tail, q, 14)
				pt.StrokePath(bodyPath, 1.8, p.accent.Alpha(trailFade*0.86))
				corePath := saCubicPath(p0, p1, p2, p3, tail, q, 14)
				pt.StrokePath(corePath, 0.8, ui.Hex("#ffffff").Alpha(trailFade*0.55))
			}
			head := saCubicAt(p0, p1, p2, p3, q)
			hr := float32(8.0)
			if t > travel {
				hr *= 1 - saSmoothstep(travel, 0.72, t)
			}
			if hr > 0.4 {
				pt.Fill(saCircleRect(head, hr*2.2), p.accent.Alpha(trailFade*0.15), hr*2.2)
				pt.Fill(saCircleRect(head, hr*0.55), ui.Hex("#ffffff").Alpha(trailFade*0.85), hr*0.55)
				pt.Fill(saCircleRect(head, hr*0.32), p.accent.Alpha(trailFade*0.95), hr*0.32)
			}
		}
		// Burst of light where the beam lands, then a sheen across the bubble.
		if t >= 0.50 && t <= 0.72 {
			u := clamp01((t - 0.50) / 0.22)
			ring := 6 + 26*saEaseOutCubic(u)
			pt.Stroke(ui.Rect{X: cx - ring, Y: cy - ring, W: ring * 2, H: ring * 2},
				p.accent.Alpha((1-u)*0.55), ring, 1.6)
		}
		if t >= 0.56 && t < end {
			u := clamp01((t - 0.56) / (end - 0.56))
			e := saEaseInOutCubic(u)
			bandW := float32(64)
			x := saLerp(r.X-90, r.X+r.W+90-bandW, e)
			pt.Clip(r, 18, func() {
				wipe := float32(math.Sin(float64(u * math.Pi)))
				pt.Fill(ui.Rect{X: x, Y: r.Y - 2, W: bandW, H: r.H + 4},
					ui.RGBA(255, 255, 255, 0.26*wipe*(1-0.4*u)), 20)
				pt.Fill(ui.Rect{X: x + 18, Y: r.Y - 2, W: 18, H: r.H + 4},
					p.accent.Alpha(0.20*wipe), 9)
			})
		}
	case "ribbon":
		const travel = float32(0.64)
		const wipeStart = float32(0.56)
		const wipeEnd = float32(0.86)
		head := saEaseInOutCubic(clamp01(t / travel))
		silkFade := 1 - saSmoothstep(0.66, 0.84, t)
		if silkFade > 0.004 && head > 0.005 {
			tail := maxF(0, head-0.44)
			span := head - tail
			if span > 0.004 {
				steps := 46
				for i := 0; i <= steps; i++ {
					u := tail + span*float32(i)/float32(steps)
					pos := saCubicAt(p0, p1, p2, p3, u)
					// Perpendicular wave makes the ribbon flutter as it rises.
					ahead := saCubicAt(p0, p1, p2, p3, minF(u+0.015, 1))
					behind := saCubicAt(p0, p1, p2, p3, maxF(u-0.015, 0))
					dx, dy := ahead.x-behind.x, ahead.y-behind.y
					dl := float32(math.Sqrt(float64(dx*dx + dy*dy)))
					if dl < 0.001 {
						dl = 1
					}
					nx, ny := -dy/dl, dx/dl
					within := float32(i) / float32(steps)
					taper := float32(math.Sin(float64(within * math.Pi)))
					amp := 9.0 * taper * (0.35 + 0.65*(1-head))
					wave := float32(math.Sin(float64(u*10.5 - t*15.0)))
					off := amp * wave
					pos.x += nx * off
					pos.y += ny * off
					rad := 1.25 + 1.75*taper
					a := silkFade * (0.30 + 0.66*within)
					col := p.accent.Mix(ui.RGBA(255, 255, 255, 1), 0.20+0.25*taper)
					pt.Fill(saCircleRect(pos, rad), col.Alpha(a*0.92), rad)
					if taper > 0.35 {
						hi := saPoint{x: pos.x - nx*1.0, y: pos.y - ny*1.0}
						pt.Fill(saCircleRect(hi, rad*0.40), ui.RGBA(255, 255, 255, 255).Alpha(a*0.50), rad*0.40)
					}
				}
				// A soft head glint.
				hp := saCubicAt(p0, p1, p2, p3, head)
				pt.Fill(saCircleRect(hp, 6.5), p.accent.Alpha(silkFade*0.16), 6.5)
				pt.Fill(saCircleRect(hp, 2.4), ui.RGBA(255, 255, 255, 255).Alpha(silkFade*0.75), 2.4)
			}
		}
		if t >= wipeStart && t < 0.94 {
			w := saEaseOutCubic(clamp01((t - wipeStart) / (wipeEnd - wipeStart)))
			if w > 0.002 {
				solid := p.userBubble.Over(p.bg)
				edgeX := r.X + r.W*(1-w)
				pt.Clip(r, 18, func() {
					pt.Fill(ui.Rect{X: edgeX, Y: r.Y - 2, W: r.X + r.W - edgeX, H: r.H + 4}, solid, 0)
					if w < 0.995 {
						pt.Fill(ui.Rect{X: edgeX - 1.2, Y: r.Y, W: 2.4, H: r.H},
							p.accent.Alpha(0.55*(1-w)), 1.2)
					}
				})
				if w < 0.995 {
					pt.Fill(saCircleRect(saPoint{x: edgeX, y: r.Y + r.H - 12}, 9), p.accent.Alpha(0.12*(1-w)), 9)
				}
			}
		}
	}
}

// saSendPath builds a graceful launch curve from the send button (src, below)
// to the bubble centre (dst): it leaves the button almost vertically, then
// bends sideways and settles into the bubble.
func saSendPath(src, dst saPoint) (p0, p1, p2, p3 saPoint) {
	dx, dy := dst.x-src.x, dst.y-src.y
	if dy > -8 {
		dy = -8
	}
	p0 = src
	p1 = saPoint{x: src.x + dx*0.04, y: src.y + dy*0.40}
	p2 = saPoint{x: dst.x + (src.x-dst.x)*0.22, y: dst.y + (-dy)*0.36}
	p3 = dst
	return
}

func saCubicAt(p0, p1, p2, p3 saPoint, t float32) saPoint {
	t = clamp01(t)
	u := 1 - t
	u2, t2 := u*u, t*t
	a, b, c, d := u2*u, 3*u2*t, 3*u*t2, t2*t
	return saPoint{
		x: a*p0.x + b*p1.x + c*p2.x + d*p3.x,
		y: a*p0.y + b*p1.y + c*p2.y + d*p3.y,
	}
}

func saCubicPath(p0, p1, p2, p3 saPoint, from, to float32, steps int) *ui.Path {
	if steps < 2 {
		steps = 2
	}
	from = clamp01(from)
	to = clamp01(to)
	path := &ui.Path{}
	first := saCubicAt(p0, p1, p2, p3, from)
	path.MoveTo(first.x, first.y)
	for i := 1; i <= steps; i++ {
		t := from + (to-from)*float32(i)/float32(steps)
		p := saCubicAt(p0, p1, p2, p3, t)
		path.LineTo(p.x, p.y)
	}
	return path
}

func saCircleRect(c saPoint, rad float32) ui.Rect {
	return ui.Rect{X: c.x - rad, Y: c.y - rad, W: rad * 2, H: rad * 2}
}

func saLerp(a, b, t float32) float32 {
	return a + (b-a)*clamp01(t)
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

func saEaseInCubic(x float32) float32 {
	x = clamp01(x)
	return x * x * x
}

func saEaseOutCubic(x float32) float32 {
	x = clamp01(x)
	u := 1 - x
	return 1 - u*u*u
}

func saEaseInOutCubic(x float32) float32 {
	x = clamp01(x)
	if x < 0.5 {
		return 4 * x * x * x
	}
	u := -2*x + 2
	return 1 - u*u*u/2
}
