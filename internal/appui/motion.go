package appui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Motion tokens. Every duration and curve used by the interface lives here,
// matching the product animation spec:
//
//	hover / press        background cross-fade, press scales to 0.97   120ms ease-out
//	send bubble          rises from the composer and fades in          spring response .35 damping .85
//	output appearance    one language everywhere: content resolves in
//	                     place from soft blur + low opacity to sharp —
//	                     streamed lines, thinking, code, tables, tool
//	                     steps, status, stats, follow-ups, sources
//	                     (900ms cubic-bezier(.22,1,.36,1), .15→1 opacity,
//	                      blur 2px→0, one visual line per ~280ms)
//	waiting for token    static dot + status line blur-in, then rest
//	thinking expand      height + opacity, chevron rotates             280ms ease-in-out
//	collapse sidebar     width spring, content reflows                 spring response .4 damping .9
//	switch session       opacity + blur resolve in place, no rise
//	page appearance      login ↔ shell, welcome ↔ transcript, settings
//	                     pages, mini morph: opacity (+ blur where the
//	                     surface allows), never slide/rise/scale
//	modal                scale .96→1 + fade, exit faster               in 220ms / out 140ms
//	list insert / delete remaining rows close the gap                 250ms
//	send / stop button   icon morph                                   180ms
//
// Interaction feedback (hover, press, sidebar width, modal, drawer,
// send bubble) keeps its own physical motion; only content appearance
// speaks the blur language.
//
// Animations use mygo's implicit AnimateTo / Keyframes, which keep the
// current value (and velocity for springs) when a target changes mid-flight,
// run only while something is moving, and fall back to simple fades when the
// system asks for reduced motion.
// blurEase is the shared resolve curve of the output language, the main
// window reference's .vl.in: 650ms cubic-bezier(.22,.61,.36,1).
var blurEase = ui.CubicBezier(0.22, 0.61, 0.36, 1)

// motionFollowStream is the critically damped scroll follow for streaming
// output: position and velocity stay continuous as lines arrive in steps, so
// the viewport glides down monotonically at an even pace — no stop-and-go
// yank, no restart jitter, no overshoot, no upward bounce. The reference's
// first-order follow (lag *= exp(-dt/170ms)) leaves a visible lag of 170ms;
// a critically damped follow's steady lag is twice its decay time, so 120ms
// here tracks as closely (about 240ms) while ramping velocity smoothly out
// of every line instead of jumping it.
var motionFollowStream = ui.Animation{FollowTau: 120 * time.Millisecond}

var (
	motionHover = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	// Sidebar multi-select: header/brand cross-fade, rows grow their check
	// circles and the footer swaps to the action bar on one shared clock.
	motionSelect = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}
	motionPress  = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	motionSend   = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}} // response .34, damping .88
	// Sidebar slide: one clean ease-out over ~330 ms. No spring overshoot or
	// long tail, so the last frame lands exactly on the target and the content
	// pane never snaps or settles twice.
	motionSidebar = ui.Animation{Duration: 330 * time.Millisecond, Ease: ui.EaseOut}
	// Composer: focusing lifts the card into place; every keystroke gives it
	// a tiny spring kick so typing feels physical rather than static.
	motionInputFocus = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.16}}
	motionInputKick  = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.36}}
	motionThink      = ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseInOut}
	// Session switch: the transcript resolves in place — opacity (and blur
	// where applied) on the shared blurEase, no rise, no spring tail.
	motionSession = ui.Animation{Duration: 380 * time.Millisecond, Ease: blurEase, NonMotion: true}
	// Sliding selection pill in the sidebar and settings lists: restored to
	// the 0.6.48 spring (380 ms, bounce 0.10) that users found lag-free.
	motionIndicator = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.10}}
	// Mini reader morph: gentle fade for the compact reader content while the
	// window frame itself eases down/up.
	motionMini = ui.Animation{Duration: 360 * time.Millisecond, Ease: blurEase, NonMotion: true}
	// Search/find jump: the transcript fades out, lands on the target
	// message and resolves back in place — no dip, no spring.
	motionJump     = ui.Animation{Duration: 360 * time.Millisecond, Ease: blurEase, NonMotion: true}
	motionModalIn  = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}
	motionModalOut = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	// Whole-page transitions (login pane ↔ native shell, welcome ↔
	// transcript): resolve in place on blurEase, no slide/rise/scale.
	motionPage    = ui.Animation{Duration: 420 * time.Millisecond, Ease: blurEase, NonMotion: true}
	motionPageOut = ui.Animation{Duration: 200 * time.Millisecond, Ease: blurEase, NonMotion: true}
	// Answer version switch: a sequential blur crossfade — the current page
	// softens out in place first, then the incoming page resolves sharp.
	// Nothing slides or bounces, and the two answers never overlap.
	motionCrossfadeIn  = ui.Animation{Duration: 340 * time.Millisecond, Ease: blurEase, NonMotion: true}
	motionCrossfadeOut = ui.Animation{Duration: 180 * time.Millisecond, Ease: blurEase, NonMotion: true}
	motionMorph        = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	motionFade         = ui.Animation{Duration: 220 * time.Millisecond, Ease: blurEase, NonMotion: true}
	motionStream       = ui.Animation{Duration: 300 * time.Millisecond, Ease: blurEase, NonMotion: true}
	motionPanelIn      = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}
	motionPanelOut     = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	motionToast        = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}

	// breathingFrames is the pulse used by waiting dots and the live caret:
	// 0% → 1 over half of motionBreath, then back.
	breathingFrames = []ui.Keyframe{
		{At: 0, Value: 0.35},
		{At: motionBreath / 2, Value: 1, Ease: ui.EaseInOut},
		{At: motionBreath, Value: 0.35, Ease: ui.EaseInOut},
	}
)

const motionBreath = 1200 * time.Millisecond
