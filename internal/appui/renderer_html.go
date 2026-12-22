package appui

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// HTML preview lives in a normal right-side panel and is completely
// independent of the content renderer: every html / html-app code block is
// shown as code, and only its 运行 button opens this panel.
//
// The preview WebView is a regular web view with networking, JavaScript,
// forms and local storage enabled. It uses an ephemeral data store and does
// not expose the native bridge, so pages behave like a small private browser
// without persisting cookies into the app.

func (r *rendererRuntime) previewBounds(winW float32) (float32, float32) {
	minW := float32(340)
	maxW := winW - 300
	if winW < 760 {
		minW = 260
		maxW = winW - 220
	}
	if maxW < minW {
		maxW = winW - 80
		if maxW < 160 {
			maxW = 160
		}
		if minW > maxW {
			minW = maxW
		}
	}
	return minW, maxW
}

func (a *App) openHTMLPreviewPanel(source string) {
	r := a.rend
	if r == nil || a.win == nil || a.win.IsDestroyed() {
		return
	}
	winW := float32(1000)
	if wi, _ := a.win.ContentSize(); wi > 0 {
		winW = float32(wi)
	}
	minW, maxW := r.previewBounds(winW)
	if r.previewWidth <= 0 {
		r.previewWidth = clampFloat(winW*0.46, minW, maxW)
	}
	r.previewWidth = clampFloat(r.previewWidth, minW, maxW)
	r.previewOpen = true
	r.previewSource = source
	r.previewHash = rendererHash("html-preview", source)
	a.startHTMLPreviewWeb(source)
	a.redraw()
}

func (a *App) closeHTMLPreviewPanel() {
	r := a.rend
	if r == nil {
		return
	}
	if r.previewOpen {
		r.previewOpen = false
		r.previewDrag = false
		a.destroyHTMLSandbox(false)
		a.redraw()
	}
}

// startHTMLPreviewWeb creates a fresh normal WebView for the preview panel.
// Any previous preview WebView is destroyed first, so at most one exists.
func (a *App) startHTMLPreviewWeb(source string) {
	r := a.rend
	if r == nil || a.win == nil || a.win.IsDestroyed() {
		return
	}
	a.destroyHTMLSandbox(false)
	web, err := a.win.NewWebView(mygo.WebViewOptions{
		URL:             "about:blank",
		BackgroundColor: "#ffffff",
		// No ContentRules: http(s), WebSocket, fetch/XHR, scripts, images,
		// fonts and forms all work as in a regular browser page.
		Page: mygo.PageOptions{
			Session:         mygo.NewEphemeralSession(),
			Untrusted:       true,
			SwipeNavigation: true,
		},
	})
	if err != nil {
		r.htmlMu.Lock()
		r.htmlErr = "无法创建预览：" + err.Error()
		r.htmlRunning = false
		r.htmlWeb = nil
		r.htmlGen++
		r.htmlMu.Unlock()
		a.redraw()
		return
	}
	web.Page().LoadHTML(source, "about:blank")

	r.htmlMu.Lock()
	r.htmlWeb = web
	r.htmlHash = r.previewHash
	r.htmlRunning = true
	r.htmlErr = ""
	r.htmlGen++
	r.htmlMu.Unlock()
	a.redraw()
}

// destroyHTMLSandbox tears down the preview WebView. The name is kept for
// call sites in shutdown/demo helpers.
func (a *App) destroyHTMLSandbox(_ bool) {
	r := a.rend
	if r == nil {
		return
	}
	r.htmlMu.Lock()
	web := r.htmlWeb
	r.htmlWeb = nil
	r.htmlRunning = false
	r.htmlHash = ""
	r.htmlGen++
	r.htmlMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
}

// htmlPreviewOverlay draws the sliding panel, its 1:1 draggable divider and
// the floating close control as window-level siblings so the conversation on
// the left stays visible and usable while resizing.
func (a *App) htmlPreviewOverlay(c *ui.Context, p palette) {
	r := a.rend
	if r == nil || !r.previewOpen {
		return
	}
	wi, _ := a.win.ContentSize()
	winW := float32(wi)
	if winW <= 0 {
		return
	}
	minW, maxW := r.previewBounds(winW)
	r.previewWidth = clampFloat(r.previewWidth, minW, maxW)
	w := r.previewWidth
	edge := winW - w

	// Panel shell: flush to the right edge with a quiet hairline at the
	// divider. The page itself sits inset in a rounded card.
	panel := ui.Column(c).Key("html-preview-panel").Absolute().Right(0).Top(0).Bottom(0).Width(w).
		Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).Focusable().
		Transition(func() ui.ElementTransition {
			if rendererReduceMotion(c) {
				return ui.ElementTransition{Duration: 90 * time.Millisecond, Ease: ui.EaseOut,
					Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}, ExitDuration: 70 * time.Millisecond, Position: true}
			}
			return ui.ElementTransition{
				Duration: 280 * time.Millisecond, Ease: ui.EaseOut, Position: true,
				Enter: &ui.Motion{X: 32, Opacity: 0}, Exit: &ui.Motion{X: 32, Opacity: 0},
				ExitDuration: 180 * time.Millisecond,
			}
		}())
	panel.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			a.closeHTMLPreviewPanel()
			return true
		}
		return false
	})
	panel.Children(func() {
		ui.Column(c).Key("html-preview-card").Fill().Padding(8, 8, 8, 8).Children(func() {
			card := ui.Column(c).Key("html-preview-surface").Fill().Radius(18).Clip().
				Background(ui.Hex("#ffffff")).Border(1, p.border).
				Shadow(0, 10, 30, 0, rendererShadow(p))
			card.Children(func() {
				r.htmlMu.Lock()
				web := r.htmlWeb
				running := r.htmlRunning && r.htmlHash == r.previewHash
				errMsg := r.htmlErr
				r.htmlMu.Unlock()
				switch {
				case running && web != nil && !web.IsDestroyed():
					ui.WebView(c, web).Fill()
				case errMsg != "":
					ui.Column(c).Fill().Center().Gap(10).Padding(24, 24, 24, 24).Children(func() {
						ui.Icon(c, iconAlert).Size(20, 20).TextColor(p.warn)
						ui.Text(c, errMsg).FontSize(12.5).LineHeight(1.5).TextColor(p.muted).
							TextAlign(ui.Center).MaxWidth(260)
						softButton(c, p, "重试", true, func() {
							a.startHTMLPreviewWeb(r.previewSource)
						})
					})
				default:
					ui.Box(c).Fill().Center().Children(func() {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							for i := 0; i < 3; i++ {
								breathingDot(c, p, 5, 5, time.Duration(i)*160*time.Millisecond, p.faint)
							}
						})
					})
				}
			})
		})
	})

	// Divider: a hairline with a generous invisible hit target and a quiet
	// capsule grip that reveals on hover/drag. Painted after the panel so
	// the whole 12pt hit zone stays active.
	handle := ui.Box(c).Key("html-preview-handle").Absolute().Left(edge - 6).Top(0).Width(12).Bottom(0).
		Cursor(ui.CursorResizeEW)
	handle.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Clicks >= 2 {
				r.previewWidth = clampFloat(winW*0.46, minW, maxW)
				return true
			}
			r.previewDrag = true
			r.previewDragGrab = ev.X - (winW - r.previewWidth)
			return true
		case ui.InputPointerMove:
			if r.previewDrag {
				newEdge := ev.X - r.previewDragGrab
				r.previewWidth = clampFloat(winW-newEdge, minW, maxW)
				return true
			}
		case ui.InputPointerUp:
			if r.previewDrag {
				r.previewDrag = false
				return true
			}
		}
		return false
	})
	hovered := handle.Hovered()
	gripAlphaT := float32(0)
	if hovered || r.previewDrag {
		gripAlphaT = 1
	}
	gripAlpha := handle.AnimateTo("grip-a", gripAlphaT, motionHover)
	if rendererReduceMotion(c) {
		gripAlpha = gripAlphaT
	}
	handle.Children(func() {
		ui.Box(c).Key("html-preview-line").Width(1).FillHeight().Background(p.hairline).AlignSelf(ui.Center)
		ui.Box(c).Key("html-preview-grip").Width(4).Height(40).Radius(2).Background(p.borderStrong).
			Absolute().Right(4).Top(0).Bottom(0).AlignSelf(ui.Center).Opacity(0.35 + 0.65*gripAlpha)
	})

	// Floating close control over the page, materialized with glass so it
	// stays readable on any page background.
	closeBtn := ui.Box(c).Key("html-preview-close").Absolute().Right(18).Top(18).Size(28, 28).Radius(14).
		Center().Cursor(ui.CursorPointer).Label("关闭 HTML 预览（Esc）").Tooltip("关闭预览（Esc）")
	closeBtn.Material(glass.Blur{Radius: 18})
	bgT := p.surface.Alpha(0.78)
	if closeBtn.Hovered() {
		bgT = p.surfaceHov
	}
	closeBtn.Background(closeBtn.AnimateColor("hp-close-bg", bgT, motionHover)).
		Border(1, p.border).OnClick(func() { a.closeHTMLPreviewPanel() })
	closeBtn.Children(func() {
		ui.Icon(c, iconX).Size(12, 12).TextColor(p.muted)
	})
}

// htmlPreviewOpenDev reports whether the preview panel is open (dev/tests).
func (a *App) htmlPreviewOpenDev() bool {
	return a.rend != nil && a.rend.previewOpen
}
