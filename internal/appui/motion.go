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
//	waiting for token    breathing dots, cross-fade on first token     1.2s loop
//	streaming text       new words fade in, caret follows              120–180ms
//	thinking expand      height + opacity, chevron rotates             280ms ease-in-out
//	collapse sidebar     width spring, content reflows                 spring response .4 damping .9
//	switch session       fade + 8pt rise                               200ms ease-out
//	modal                scale .96→1 + fade, exit faster               in 220ms / out 140ms
//	list insert / delete remaining rows close the gap                 250ms
//	send / stop button   icon morph                                   180ms
//
// Animations use mygo's implicit AnimateTo / Keyframes, which keep the
// current value (and velocity for springs) when a target changes mid-flight,
// run only while something is moving, and fall back to simple fades when the
// system asks for reduced motion.
var (
	motionHover = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	// Sidebar multi-select: header/brand cross-fade, rows grow their check
	// circles and the footer swaps to the action bar on one shared clock.
	motionSelect = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}
	motionPress  = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	motionSend   = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}} // response .34, damping .88
	// Apple Messages-style send: the new user bubble grows out of the
	// composer's lower-right corner with a soft spring overshoot, then its
	// quiet copy/edit actions settle in just after it lands.
	motionSendBubble  = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.20}}
	motionSendActions = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut, Delay: 150 * time.Millisecond}
	// Sidebar slide: one clean ease-out over ~330 ms. No spring overshoot or
	// long tail, so the last frame lands exactly on the target and the content
	// pane never snaps or settles twice.
	motionSidebar = ui.Animation{Duration: 330 * time.Millisecond, Ease: ui.EaseOut}
	// Composer: focusing lifts the card into place; every keystroke gives it
	// a tiny spring kick so typing feels physical rather than static.
	motionInputFocus = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.16}}
	motionInputKick  = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.36}}
	motionThink      = ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseInOut}
	// Session switch: the 0.6.48 spring fade/rise, restored because its short
	// damped tail feels snappier on long transcripts than a long ease curve.
	motionSession = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.05}}
	// Sliding selection pill in the sidebar and settings lists: restored to
	// the 0.6.48 spring (380 ms, bounce 0.10) that users found lag-free.
	motionIndicator = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.10}}
	// Mini reader morph: gentle fade for the compact reader content while the
	// window frame itself eases down/up.
	motionMini = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}
	// Search/find jump: the transcript dips out, lands on the target message
	// and springs home, so jumping across a long answer reads as one motion.
	motionJump     = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.04}}
	motionModalIn  = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}
	motionModalOut = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	// Whole-page transitions (login pane ↔ native shell, welcome ↔ transcript).
	motionPage    = ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut}
	motionPageOut = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	// Answer version switch: a sequential fade — the current page fades out
	// in place first, then the incoming page fades in. Nothing slides or
	// bounces, and the two answers never overlap on screen.
	motionCrossfade    = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}
	motionCrossfadeIn  = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}
	motionCrossfadeOut = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseInOut}
	motionList         = ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.EaseOut}
	motionMorph        = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	motionFade         = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	motionStream       = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	motionReveal       = 160 * time.Millisecond

	motionFollow = ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut}
	// Scroll-to-bottom is deliberately quick: a short glide that lands in
	// one brisk motion rather than a long, sluggish travel.
	motionScrollDown = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut}
	motionPanelIn    = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}
	motionPanelOut   = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	motionSpin       = ui.Animation{Duration: 900 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	motionToast      = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}

	// Equalizer frames for the read-aloud button: bars swell and settle in a
	// 760 ms loop.
	eqFrames = []ui.Keyframe{
		{At: 0, Value: 0.35},
		{At: 190 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		{At: 380 * time.Millisecond, Value: 0.5, Ease: ui.EaseInOut},
		{At: 570 * time.Millisecond, Value: 0.85, Ease: ui.EaseInOut},
		{At: 760 * time.Millisecond, Value: 0.35, Ease: ui.EaseInOut},
	}

	// breathingFrame is the pulse used by waiting dots and the live caret:
	// 0% → 1 over half of motionBreath, then back.
	breathingFrames = []ui.Keyframe{
		{At: 0, Value: 0.35},
		{At: motionBreath / 2, Value: 1, Ease: ui.EaseInOut},
		{At: motionBreath, Value: 0.35, Ease: ui.EaseInOut},
	}
)

const motionBreath = 1200 * time.Millisecond
