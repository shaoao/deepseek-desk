package appui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// pressScale maps a pressed flag to the 0.97 press target from the motion
// spec.
func pressScale(pressed bool) float32 {
	if pressed {
		return 0.97
	}
	return 1
}

// breathingDot renders one pulsing dot or caret using a 1.2 s keyframe loop.
// Keyframes only request frames while the animation is on screen, so an idle
// window stays at 0% CPU.
func breathingDot(c *ui.Context, p palette, w, h float32, delay time.Duration, col ui.Color) {
	dot := ui.Box(c).Size(w, h).Radius(h / 2).Background(col)
	v := dot.Keyframes("breath", breathingFrames, ui.KeyframeOptions{
		Repeat:    ui.RepeatForever,
		Delay:     delay,
		NonMotion: true,
	})
	dot.Opacity(v)
}

// iconButton is a 28pt ghost button with layered background + press-scale
// feedback. It stays quiet until hovered and never paints a border.
func iconButton(c *ui.Context, p palette, icon *iconDef, size float32, label string, onClick func()) ui.Element {
	btn := ui.Box(c).Size(size, size).Radius(size * 0.3).Center().
		Cursor(ui.CursorPointer).Label(label).Tooltip(label).OnClick(onClick)
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgTarget := ui.Transparent
	fgTarget := p.muted
	if hovered {
		bgTarget = p.surfaceHov
		fgTarget = p.text
	}
	bg := btn.AnimateColor("bg", bgTarget, motionHover)
	fg := btn.AnimateColor("fg", fgTarget, motionHover)
	sc := btn.AnimateTo("press", pressScale(pressed), motionPress)
	btn.Background(bg).Scale(sc, sc)
	if p.paper && hovered {
		// Pencil circle drawn on hover; quiet until touched.
		handOutline(btn, p, size*0.48, 0x1C0, handLineSoft)
	}
	btn.Children(func() {
		px := size * 0.56
		appIcon(c, icon, px, fg)
	})
	return btn
}

// toggleChip is the composer's mode pill: icon + label, inverse-solid when
// on, quiet gray when off. Colors cross-fade in 120 ms.
func toggleChip(c *ui.Context, p palette, icon *iconDef, label, tip string, on bool, onClick func()) ui.Element {
	row := ui.Row(c).Height(28).Padding(0, 10).Radius(14).Gap(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(tip).
		OnClick(onClick)
	hovered, pressed := row.Hovered(), row.Pressed()
	bgTarget := ui.Transparent
	fgTarget := p.muted
	if on {
		bgTarget = p.accent
		fgTarget = ui.Hex("#ffffff")
		if p.paper {
			// Hand-drawn tag: a pale marker wash and accent ink instead of a
			// heavy solid pill, ringed with a wobbly pen outline.
			bgTarget = p.accent.Alpha(0.15)
			fgTarget = p.accent
		}
	} else if hovered {
		bgTarget = p.surfaceHov
		fgTarget = p.text
	}
	bg := row.AnimateColor("chip-bg", bgTarget, motionHover)
	fg := row.AnimateColor("chip-fg", fgTarget, motionHover)
	sc := row.AnimateTo("press", pressScale(pressed), motionPress)
	// Active chips get a whisper of the accent as a hairline ring so the
	// enabled state reads at a glance without a heavy filled block.
	ring := ui.Transparent
	if on {
		ring = p.accent.Alpha(0.35)
	}
	if !p.paper {
		row.BorderColor(row.AnimateColor("chip-ring", ring, motionHover)).Border(1, ring)
	}
	row.Background(bg).Scale(sc, sc)
	if p.paper {
		if on {
			handOutline(row, p, 14, 0x7107, handLineAccent)
		} else if hovered {
			handOutline(row, p, 14, 0x7107, handLineSoft)
		}
	}
	row.Children(func() {
		appIcon(c, icon, 13, fg)
		ui.Text(c, label).FontSize(12.5).FontWeight(520).TextColor(fg)
	})
	return row
}

// toggleSwitch is the settings switch: a 36×22 capsule whose knob slides
// 140 ms ease-out while the track cross-fades to the inverse color when on.
// Built in-house so the checked state stays legible in the monochrome theme
// (white track with a dark knob in dark mode, black track with a white knob
// in light mode).
func toggleSwitch(c *ui.Context, p palette, key string, on bool, disabled bool, onClick func()) {
	sw := ui.Box(c).Key(key).Size(36, 22).Radius(11).OnClick(func() {
		if !disabled && onClick != nil {
			onClick()
		}
	})
	if disabled {
		sw.Disabled(true)
	} else {
		sw.Cursor(ui.CursorPointer).Label(T("开关"))
	}
	target := float32(0)
	if on {
		target = 1
	}
	pos := sw.AnimateTo("knob", target, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
	trackTarget := p.surfacePress
	if on {
		trackTarget = p.accent
	} else if disabled {
		trackTarget = p.border
	}
	track := sw.AnimateColor("track", trackTarget, motionHover)
	knobTarget := p.text
	if on {
		knobTarget = ui.Hex("#ffffff")
	}
	if !p.dark {
		knobTarget = p.surface
		if on {
			knobTarget = ui.Hex("#ffffff")
		}
	}
	knobCol := sw.AnimateColor("knob-col", knobTarget, motionHover)
	sw.Background(track)
	sw.Children(func() {
		ui.Box(c).Size(16, 16).Radius(8).Background(knobCol).
			Translate(3+pos*14, 3)
	})
}

// softButton is a hairline card button used for banner actions and dialog
// footers. inverse=true renders the single inverse-solid emphasis.
func softButton(c *ui.Context, p palette, label string, inverse bool, onClick func()) ui.Element {
	btn := ui.Row(c).Height(28).Padding(0, 12).Radius(9).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).OnClick(onClick)
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgTarget := p.surfaceHov
	fgTarget := p.text
	if inverse {
		bgTarget = p.accent
		fgTarget = ui.Hex("#ffffff")
		if p.paper {
			fgTarget = p.accentInk
		}
		if hovered {
			bgTarget = p.accentHover
		}
	} else if hovered {
		bgTarget = p.borderStrong
		if p.paper {
			bgTarget = p.surfaceHov
		}
	}
	bg := btn.AnimateColor("btn-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("btn-fg", fgTarget, motionHover)
	sc := btn.AnimateTo("press", pressScale(pressed), motionPress)
	btn.Background(bg).Scale(sc, sc)
	if p.paper {
		if inverse {
			handOutline(btn, p, 10, 0x50F, handLineStrong)
		} else {
			handOutline(btn, p, 10, 0x50F, handLineNormal)
		}
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(560).TextColor(fg)
	})
	return btn
}

// primaryButton is the DeepSeek-blue send pill used by the inline edit box
// (matches the reference: #4d6bfe fill, white 600 label, 32pt tall, 16pt
// radius). Hover lifts the fill a touch, press scales to 0.97.
func primaryButton(c *ui.Context, p palette, label string, onClick func()) ui.Element {
	btn := ui.Row(c).Height(32).Padding(0, 15).Radius(16).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Label(label).OnClick(onClick)
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgTarget := p.accent
	if hovered {
		bgTarget = p.accentHover
	}
	bg := btn.AnimateColor("primary-bg", bgTarget, motionHover)
	sc := btn.AnimateTo("primary-press", pressScale(pressed), motionPress)
	btn.Background(bg).Scale(sc, sc)
	ink := ui.Hex("#ffffff")
	if p.paper {
		ink = p.accentInk
		handOutline(btn, p, 16, 0x5F1, handLineStrong)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(ink)
	})
	return btn
}

// pillGhostButton is a hairline-outlined capsule (the edit box's "取消"):
// 32pt tall, 16pt radius, transparent fill that warms on hover.
func pillGhostButton(c *ui.Context, p palette, label string, onClick func()) ui.Element {
	btn := ui.Row(c).Height(32).Padding(0, 15).Radius(16).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Label(label).OnClick(onClick)
	if !p.paper {
		btn.Border(1, p.border)
	}
	hovered, pressed := btn.Hovered(), btn.Pressed()
	bgTarget := ui.Transparent
	if hovered {
		bgTarget = p.surfaceHov
	}
	bg := btn.AnimateColor("pill-bg", bgTarget, motionHover)
	fg := btn.AnimateColor("pill-fg", pickColor(hovered, p.text, p.muted), motionHover)
	sc := btn.AnimateTo("pill-press", pressScale(pressed), motionPress)
	btn.Background(bg).Scale(sc, sc)
	if p.paper {
		handOutline(btn, p, 16, 0x9A1, handLineNormal)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(560).TextColor(fg)
	})
	return btn
}
