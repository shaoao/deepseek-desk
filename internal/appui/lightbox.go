package appui

import (
	"github.com/egoist/mygo/ui"
)

// openLightbox shows an image in a full-window viewer. The viewer only holds
// a reference to an already-decoded in-memory preview: nothing is written to
// disk, and closing it (or the window) releases the reference immediately.
func (a *App) openLightbox(key string, src ui.ImageSource) {
	if src == nil {
		return
	}
	a.lightboxKey = key
	a.lightboxSrc = src
	a.lightboxOpen = true
	a.redraw()
}

// closeLightbox starts the fade-out; the image reference is dropped once the
// overlay finishes animating away.
func (a *App) closeLightbox() {
	if !a.lightboxOpen {
		return
	}
	a.lightboxOpen = false
	a.redraw()
}

// lightboxOverlay renders the temporary image viewer above every other layer.
func (a *App) lightboxOverlay(c *ui.Context, p palette) {
	if a.lightboxSrc == nil {
		return
	}
	layer := ui.Box(c).Key("lightbox").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	target := float32(0)
	anim := motionModalOut
	if a.lightboxOpen {
		target, anim = 1, motionModalIn
	}
	t := layer.AnimateTo("lightbox-anim", target, anim)
	if rendererReduceMotion(c) {
		t = target
	}
	layer.IgnoreInput(!a.lightboxOpen)
	if t <= 0.002 {
		if !a.lightboxOpen {
			a.lightboxSrc = nil
			a.lightboxKey = ""
		}
		return
	}
	layer.Modal().Focusable().AutoFocus().
		Background(ui.RGBA(0, 0, 0, 0.86*t)).
		OnClick(func() { a.closeLightbox() })
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			a.closeLightbox()
			return true
		}
		return false
	})
	winW, winH := float32(1000), float32(700)
	if a.win != nil {
		if w, h := a.win.ContentSize(); w > 0 && h > 0 {
			winW, winH = float32(w), float32(h)
		}
	}
	iw, ih := ui.ImageSize(a.lightboxSrc)
	if iw <= 0 || ih <= 0 {
		iw, ih = 16, 10
	}
	maxW, maxH := winW-96, winH-140
	if maxW < 120 {
		maxW = 120
	}
	if maxH < 120 {
		maxH = 120
	}
	scale := maxW / iw
	if s := maxH / ih; s < scale {
		scale = s
	}
	if scale > 3 {
		scale = 3
	}
	w, h := iw*scale, ih*scale
	// A gentle rise + scale on the way in; opacity keeps the image crisp.
	ease := clamp01((t - 0.15) / 0.85)
	img := ui.Box(c).Key("lightbox-img").Width(w).Height(h).Radius(10).
		Clip().Shadow(0, 18, 60, 0, ui.RGBA(0, 0, 0, 0.55*t)).
		Opacity(ease).Scale(0.94+0.06*ease, 0.94+0.06*ease).
		OnClick(func() {})
	img.Children(func() {
		ui.Image(c, a.lightboxSrc).Size(w, h).Fit(ui.Contain)
	})
	// Close button in the top-right corner.
	closeBtn := ui.Box(c).Key("lightbox-close").Absolute().Right(22).Top(22).Size(34, 34).
		Radius(17).Center().Cursor(ui.CursorPointer).Label("关闭图片预览").
		OnClick(func() { a.closeLightbox() })
	cbgT := ui.RGBA(255, 255, 255, 0.14)
	if closeBtn.Hovered() {
		cbgT = ui.RGBA(255, 255, 255, 0.24)
	}
	closeBtn.Background(closeBtn.AnimateColor("lightbox-close-bg", cbgT, motionHover))
	closeBtn.Children(func() {
		ui.Icon(c, iconX).Size(14, 14).TextColor(ui.Hex("#ffffff"))
	})
	ui.Box(c).Key("lightbox-hint").Absolute().Left(0).Right(0).Bottom(22).AlignItems(ui.Center).
		IgnoreInput(true).Opacity(ease).Children(func() {
		ui.Text(c, "点击空白处或按 Esc 关闭 · 临时预览不保存").
			FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.62))
	})
}
