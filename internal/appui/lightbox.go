package appui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	lightboxMinZoom = 0.25
	lightboxMaxZoom = 8
)

// openLightbox shows an image in a full-window viewer. The viewer only holds
// a reference to an already-decoded in-memory preview: nothing is written to
// disk, and closing it (or the window) releases the reference immediately.
func (a *App) openLightbox(key string, src ui.ImageSource) {
	if src == nil {
		return
	}
	a.openLightboxImage(key, "image", src)
}

// openLightboxImage opens a bitmap/svg (a pasted image or a rendered diagram)
// in the zoomable viewer.
func (a *App) openLightboxImage(key, kind string, src ui.ImageSource) {
	if src == nil {
		return
	}
	a.lightboxKey = key
	a.lightboxSrc = src
	a.lightboxKind = kind
	a.lightboxChart = nil
	a.lightboxChartType = ""
	a.lightboxLegendOff = nil
	a.lightboxMermSrc = ""
	a.lightboxMermDark = false
	a.lightboxMenu = false
	a.resetLightboxView()
	a.lightboxOpen = true
	a.redraw()
}

// openMermaidLightbox opens the full viewer for a Mermaid diagram while
// keeping its source around so SVG / PNG / .mmd downloads also work there.
func (a *App) openMermaidLightbox(key, source string, dark bool, src ui.ImageSource) {
	if src == nil {
		return
	}
	a.openLightboxImage(key, "mermaid", src)
	a.lightboxMermSrc = source
	a.lightboxMermDark = dark
}

// openChartLightbox opens a rendered chart in the viewer; the chart is redrawn
// as vectors at a larger size so it stays crisp at any zoom level.
func (a *App) openChartLightbox(key string, spec *chartSpec, chartType string, legendOff map[int]bool) {
	if spec == nil {
		return
	}
	legend := map[int]bool{}
	for k, v := range legendOff {
		if v {
			legend[k] = true
		}
	}
	a.lightboxKey = key
	a.lightboxSrc = nil
	a.lightboxKind = "chart"
	a.lightboxChart = spec
	a.lightboxChartType = chartType
	a.lightboxLegendOff = legend
	a.resetLightboxView()
	a.lightboxOpen = true
	a.redraw()
}

func (a *App) resetLightboxView() {
	a.lightboxZoom = 1
	a.lightboxPanX = 0
	a.lightboxPanY = 0
	a.lightboxDragOn = false
	a.lightboxDragMoved = false
}

func (a *App) clearLightbox() {
	a.lightboxOpen = false
	a.lightboxKey = ""
	a.lightboxSrc = nil
	a.lightboxKind = ""
	a.lightboxChart = nil
	a.lightboxChartType = ""
	a.lightboxLegendOff = nil
	a.resetLightboxView()
}

// closeLightbox starts the fade-out; the image reference is dropped once the
// overlay finishes animating away.
func (a *App) closeLightbox() {
	if !a.lightboxOpen {
		return
	}
	a.lightboxOpen = false
	a.lightboxMenu = false
	a.lightboxMermSrc = ""
	a.lightboxSrc = nil
	a.lightboxChart = nil
	a.redraw()
}

// lightboxZoomBy scales the current view, keeping the pan proportional so the
// content stays where the user left it.
func (a *App) lightboxZoomBy(factor float32) {
	old := a.lightboxZoom
	if old <= 0 {
		old = 1
	}
	nz := clampFloat(old*factor, lightboxMinZoom, lightboxMaxZoom)
	if nz == old {
		return
	}
	r := nz / old
	a.lightboxZoom = nz
	a.lightboxPanX *= r
	a.lightboxPanY *= r
	a.redraw()
}

// lightboxOverlay renders the temporary viewer above every other layer: a
// scrim, zoomable/pannable content, a quiet zoom toolbar and keyboard support.
func (a *App) lightboxOverlay(c *ui.Context, p palette) {
	if a.lightboxSrc == nil && a.lightboxChart == nil {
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
			a.clearLightbox()
		}
		return
	}
	layer.Modal().Focusable().AutoFocus().
		Background(ui.RGBA(0, 0, 0, 0.9*t)).
		OnClick(func() { a.closeLightbox() })
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputKeyDown {
			return false
		}
		switch ev.Key {
		case ui.KeyEscape:
			a.closeLightbox()
			return true
		case ui.KeyEqual:
			a.lightboxZoomBy(1.25)
			return true
		case ui.KeyMinus:
			a.lightboxZoomBy(0.8)
			return true
		case ui.Key0:
			a.resetLightboxView()
			a.redraw()
			return true
		}
		return false
	})

	// Content layer: draws the bitmap or vector chart and handles zoom/pan.
	view := ui.Box(c).Key("lightbox-view").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Clip().Cursor(ui.CursorPointer)
	view.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputZoom:
			if ev.Scale > 0 {
				a.lightboxZoomBy(ev.Scale)
			}
			return true
		case ui.InputScroll:
			if ev.DY != 0 {
				f := 1 - ev.DY*0.0018
				if f < 0.5 {
					f = 0.5
				}
				if f > 2 {
					f = 2
				}
				a.lightboxZoomBy(f)
			}
			return true
		case ui.InputPointerDown:
			if ev.Clicks >= 2 {
				a.resetLightboxView()
				// Keep the release from being read as a click-to-close.
				a.lightboxDragMoved = true
				a.redraw()
				return true
			}
			a.lightboxDragOn = true
			a.lightboxDragMoved = false
			a.lightboxDragX, a.lightboxDragY = ev.X, ev.Y
			return true
		case ui.InputPointerMove:
			if a.lightboxDragOn && ev.Button == 0 {
				dx, dy := ev.X-a.lightboxDragX, ev.Y-a.lightboxDragY
				if abs32(dx)+abs32(dy) > 3 {
					a.lightboxDragMoved = true
				}
				a.lightboxPanX += dx
				a.lightboxPanY += dy
				a.lightboxDragX, a.lightboxDragY = ev.X, ev.Y
				return true
			}
		case ui.InputPointerUp:
			moved := a.lightboxDragMoved
			a.lightboxDragOn = false
			a.lightboxDragMoved = false
			if !moved {
				a.closeLightbox()
			}
		}
		return false
	})
	view.Draw(func(pt *ui.Painter, r ui.Rect) {
		if a.lightboxChart != nil {
			a.drawChartLightbox(pt, r, p)
			return
		}
		if a.lightboxSrc != nil {
			a.drawImageLightbox(pt, r, t, p)
		}
	})

	// When the Mermaid download menu is open, a transparent full-window layer
	// dismisses it on an outside click and keeps the viewer underneath idle.
	if a.lightboxMenu && a.lightboxKind == "mermaid" && a.lightboxMermSrc != "" {
		catcher := ui.Box(c).Key("lightbox-menu-catch").Absolute().Left(0).Top(0).Right(0).Bottom(0)
		catcher.OnClick(func() {
			a.lightboxMenu = false
			a.redraw()
		})
	}

	// Close button in the top-right corner.
	closeBtn := ui.Box(c).Key("lightbox-close").Absolute().Right(22).Top(22).Size(34, 34).
		Radius(17).Center().Cursor(ui.CursorPointer).Label(T("关闭预览")).
		OnClick(func() { a.closeLightbox() })
	cbgT := ui.RGBA(255, 255, 255, 0.14)
	if closeBtn.Hovered() {
		cbgT = ui.RGBA(255, 255, 255, 0.24)
	}
	closeBtn.Background(closeBtn.AnimateColor("lightbox-close-bg", cbgT, motionHover))
	closeBtn.Children(func() {
		ui.Icon(c, iconX).Size(14, 14).TextColor(ui.Hex("#ffffff"))
	})

	// Zoom toolbar at the bottom center.
	a.lightboxToolbar(c, t)
	if a.lightboxMenu && a.lightboxKind == "mermaid" && a.lightboxMermSrc != "" {
		row := ui.Row(c).Key("lightbox-menu-row").Absolute().Left(0).Right(0).Bottom(68).
			Justify(ui.Center).HitTest(func(x, y float32, r ui.Rect) bool { return false })
		row.Children(func() {
			menu := ui.Column(c).Key("lightbox-merm-menu").Width(136).Padding(5, 5, 5, 5).Radius(12).
				Background(ui.RGBA(32, 32, 36, 0.94)).Border(1, ui.RGBA(255, 255, 255, 0.14)).Gap(1)
			menu.Children(func() {
				items := []struct{ key, label, format string }{
					{"svg", T("下载 SVG"), "svg"},
					{"png", T("下载 PNG"), "png"},
					{"code", T("下载代码"), "code"},
				}
				for _, it := range items {
					it := it
					item := ui.Row(c).Key("lbm:"+it.key).Height(30).FillWidth().Padding(0, 10).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(it.label)
					item.Children(func() {
						ui.Text(c, it.label).FontSize(12.5).FontWeight(500).TextColor(ui.Hex("#f2f2f4"))
					})
					item.OnClick(func() {
						a.lightboxMenu = false
						switch it.format {
						case "svg":
							a.rendererExportMermaidFormat(rendererKindMermaid, a.lightboxMermSrc, a.lightboxMermDark, "svg")
						case "png":
							a.rendererExportMermaidFormat(rendererKindMermaid, a.lightboxMermSrc, a.lightboxMermDark, "png")
						default:
							ts := time.Now().Format("20060102-150405")
							if saved, err := saveRendererFile("deepmac-mermaid-"+ts+".mmd", []byte(a.lightboxMermSrc)); err == nil {
								a.showToast(T("已导出到下载文件夹：") + saved)
							} else {
								a.showToast(T("导出失败"))
							}
						}
						a.redraw()
					})
					bgT := ui.Transparent
					if item.Hovered() {
						bgT = ui.RGBA(255, 255, 255, 0.14)
					}
					item.Background(item.AnimateColor("lbm-bg", bgT, motionHover))
				}
			})
		})
	}

	hint := T("拖动平移 · 滚轮或双指缩放 · 双击复位 · Esc 关闭")
	if a.lightboxKind == "chart" {
		hint = T("拖动平移 · 滚轮缩放 · 双击复位 · 矢量重绘 · Esc 关闭")
	} else {
		hint += T(" · 临时预览不保存")
	}
	ui.Box(c).Key("lightbox-hint").Absolute().Left(0).Right(0).Bottom(68).AlignItems(ui.Center).
		IgnoreInput(true).Opacity(clamp01((t - 0.15) / 0.85)).Children(func() {
		ui.Text(c, hint).FontSize(11.5).TextColor(ui.RGBA(255, 255, 255, 0.62))
	})
}

func (a *App) drawImageLightbox(pt *ui.Painter, r ui.Rect, t float32, p palette) {
	iw, ih := ui.ImageSize(a.lightboxSrc)
	if iw <= 0 || ih <= 0 {
		iw, ih = 16, 10
	}
	maxW, maxH := r.W-96, r.H-160
	if maxW < 120 {
		maxW = 120
	}
	if maxH < 120 {
		maxH = 120
	}
	base := minFloat32(maxW/iw, maxH/ih)
	if base > 3 {
		base = 3
	}
	ease := clamp01((t - 0.15) / 0.85)
	sc := base * a.lightboxZoom * (0.94 + 0.06*ease)
	w, h := iw*sc, ih*sc
	cx := r.X + r.W/2 + a.lightboxPanX
	cy := r.Y + r.H/2 + a.lightboxPanY
	rect := ui.Rect{X: cx - w/2, Y: cy - h/2, W: w, H: h}
	if a.lightboxKind == "mermaid" {
		// Diagrams are rendered with a transparent background; seat them on
		// the same surface as the inline card so the page behind never shows
		// through the nodes.
		const pad = float32(22)
		panel := ui.Rect{X: rect.X - pad, Y: rect.Y - pad, W: rect.W + 2*pad, H: rect.H + 2*pad}
		pt.Fill(panel, rendererSurfaceColor(p), 18)
		pt.Stroke(panel, p.border, 18, 1)
	}
	pt.Clip(rect, 10, func() {
		pt.Image(a.lightboxSrc, rect, ui.Contain)
	})
}

func (a *App) drawChartLightbox(pt *ui.Painter, r ui.Rect, p palette) {
	spec := a.lightboxChart
	if spec == nil {
		return
	}
	bw := minFloat32(r.W-120, 1120)
	bh := minFloat32(r.H-180, 700)
	if bw < 260 {
		bw = 260
	}
	if bh < 220 {
		bh = 220
	}
	panel := ui.Rect{X: r.X + (r.W-bw)/2, Y: r.Y + (r.H-bh)/2, W: bw, H: bh}
	pt.Fill(panel, rendererSurfaceColor(p), 20)
	pt.Stroke(panel, p.border, 20, 1)
	// Fixed header: title, unit and legend.
	pt.Text(panel.X+28, panel.Y+18, spec.Title, 17, p.text)
	if spec.Unit != "" {
		pt.Text(panel.X+28, panel.Y+42, T("单位 · ")+spec.Unit, 11.5, p.faint)
	}
	colors := chartPalette(p.dark)
	if len(spec.Series) > 1 || spec.Type == "pie" {
		lx := panel.X + panel.W - 28
		for i := len(spec.Series) - 1; i >= 0; i-- {
			name := spec.Series[i].Name
			tw := float32(len([]rune(name)))*12.5 + 12
			lx -= tw
			if lx < panel.X+200 {
				break
			}
			pt.Fill(ui.Rect{X: lx, Y: panel.Y + 25, W: 8, H: 8}, colors[i%len(colors)], 4)
			pt.Text(lx+13, panel.Y+20, name, 12, p.muted)
			lx -= 16
		}
	}
	typ := a.lightboxChartType
	if typ == "" {
		typ = spec.Type
	}
	inner := ui.Rect{X: panel.X + 26, Y: panel.Y + 68, W: panel.W - 52, H: panel.H - 94}
	st := &rendererUIState{chartType: typ, legendOff: a.lightboxLegendOff, hoverIndex: -1}
	cx, cy := inner.X+inner.W/2, inner.Y+inner.H/2
	pt.Clip(inner, 10, func() {
		pt.Transform(ui.Scaling(a.lightboxZoom, a.lightboxZoom).
			Then(ui.Translation(a.lightboxPanX, a.lightboxPanY)), cx, cy, func() {
			chartDraw(pt, inner, spec, typ, st, colors, p)
		})
	})
}

// lightboxToolbar draws the floating zoom controls: − / percentage / + / 复位.
func (a *App) lightboxToolbar(c *ui.Context, t float32) {
	bar := ui.Row(c).Key("lightbox-tools").Absolute().Left(0).Right(0).Bottom(22).
		Justify(ui.Center).Opacity(clamp01((t - 0.15) / 0.85)).
		// The row spans the window only to center the pill; let clicks outside
		// the buttons reach the viewer underneath, while the buttons keep
		// taking the pointer themselves.
		HitTest(func(x, y float32, r ui.Rect) bool { return false })
	bar.Children(func() {
		pill := ui.Row(c).Key("lightbox-pill").Height(36).Padding(0, 6, 0, 6).Radius(18).
			AlignItems(ui.Center).Gap(2).Background(ui.RGBA(30, 30, 34, 0.86)).
			Border(1, ui.RGBA(255, 255, 255, 0.14))
		pill.Children(func() {
			white := ui.Hex("#ffffff")
			btn := func(key, label, tip string, w float32, onClick func()) {
				b := ui.Box(c).Key("lb:" + key).Height(28).Width(w).Radius(14).Center().
					Cursor(ui.CursorPointer).Label(tip).Tooltip(tip).OnClick(onClick)
				bgT := ui.Transparent
				if b.Hovered() {
					bgT = ui.RGBA(255, 255, 255, 0.16)
				}
				b.Background(b.AnimateColor("lb-bg", bgT, motionHover)).Children(func() {
					ui.Text(c, label).FontSize(13).FontWeight(560).TextColor(white)
				})
			}
			btn("out", "−", T("缩小（-）"), 30, func() { a.lightboxZoomBy(0.8) })
			pct := int(a.lightboxZoom*100 + 0.5)
			ui.Text(c, strconvItoa(pct)+"%").FontSize(11.5).FontWeight(540).
				TextColor(ui.RGBA(255, 255, 255, 0.82)).Width(48).Center().AlignSelf(ui.Center)
			btn("in", "＋", T("放大（+）"), 30, func() { a.lightboxZoomBy(1.25) })
			btn("reset", T("复位"), T("复位缩放与位置（0 / 双击）"), 48, func() {
				a.resetLightboxView()
				a.redraw()
			})
			if a.lightboxKind == "mermaid" && a.lightboxMermSrc != "" {
				ui.Box(c).Width(1).Height(16).Background(ui.RGBA(255, 255, 255, 0.16)).Margin(2, 0, 2, 0)
				btn("download", T("下载"), T("下载 SVG / PNG / 源码"), 48, func() {
					a.lightboxMenu = !a.lightboxMenu
					a.redraw()
				})
			}
			ui.Box(c).Width(1).Height(16).Background(ui.RGBA(255, 255, 255, 0.16)).Margin(2, 0, 2, 0)
			btn("close", T("关闭"), T("关闭预览（Esc）"), 44, func() { a.closeLightbox() })
		})
	})
}
