package appui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// HTML preview lives in a normal right-side panel and is completely
// independent of the content renderer: every html / html-app code block is
// shown as code, and only its 运行 button opens this panel.
//
// The page is served from a throwaway loopback HTTP server with an
// unguessable path. That gives it a real HTTP origin, so localStorage,
// sessionStorage and normal fetch/XHR all work exactly as in a browser,
// while the WebView itself stays untrusted: it never sees cookies, the
// login session or the native bridge, and the server stops with the panel.

type previewServer struct {
	ln     net.Listener
	srv    *http.Server
	token  string
	mu     sync.RWMutex
	source string
}

func newPreviewServer(source string) (*previewServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		_ = ln.Close()
		return nil, err
	}
	ps := &previewServer{ln: ln, token: hex.EncodeToString(buf), source: source}
	mux := http.NewServeMux()
	path := "/p/" + ps.token
	mux.HandleFunc(path, ps.servePage)
	mux.HandleFunc(path+"/", ps.servePage)
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	ps.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = ps.srv.Serve(ln) }()
	return ps, nil
}

func (ps *previewServer) servePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	ps.mu.RLock()
	src := ps.source
	ps.mu.RUnlock()
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store, max-age=0")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.WriteString(w, src)
}

func (ps *previewServer) setSource(src string) {
	ps.mu.Lock()
	ps.source = src
	ps.mu.Unlock()
}

func (ps *previewServer) url(hash string) string {
	_, port, err := net.SplitHostPort(ps.ln.Addr().String())
	if err != nil {
		return ""
	}
	v := hash
	if len(v) > 10 {
		v = v[:10]
	}
	return fmt.Sprintf("http://127.0.0.1:%s/p/%s?v=%s", port, ps.token, v)
}

func (ps *previewServer) stop() {
	if ps.srv != nil {
		_ = ps.srv.Close()
	}
	_ = ps.ln.Close()
}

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
	r.previewAnimating = true
	r.previewAnimW = 0
	r.previewAnimVX = 0
	r.previewAnimLast = time.Time{}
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
		r.previewAnimating = false
		r.previewDrag = false
		a.destroyHTMLSandbox(false)
		a.redraw()
	}
}

func (a *App) stopPreviewServer() {
	r := a.rend
	if r == nil {
		return
	}
	r.htmlSrvMu.Lock()
	srv := r.htmlSrv
	r.htmlSrv = nil
	r.htmlSrvMu.Unlock()
	if srv != nil {
		srv.stop()
	}
}

// ensurePreviewServer returns the loopback server serving source, creating it
// once per preview session and swapping the document on subsequent opens.
func (a *App) ensurePreviewServer(source string) (*previewServer, error) {
	r := a.rend
	r.htmlSrvMu.Lock()
	defer r.htmlSrvMu.Unlock()
	if r.htmlSrv != nil {
		r.htmlSrv.setSource(source)
		return r.htmlSrv, nil
	}
	srv, err := newPreviewServer(source)
	if err != nil {
		return nil, err
	}
	r.htmlSrv = srv
	return srv, nil
}

// startHTMLPreviewWeb loads source in the preview WebView. The WebView is
// reused across opens so switching HTML blocks never flashes blank; the
// actual page is fetched from the loopback origin so browser APIs like
// localStorage work normally.
func (a *App) startHTMLPreviewWeb(source string) {
	r := a.rend
	if r == nil || a.win == nil || a.win.IsDestroyed() {
		return
	}
	hash := rendererHash("html-preview", source)
	srv, err := a.ensurePreviewServer(source)
	if err != nil {
		r.htmlMu.Lock()
		r.htmlErr = T("无法创建预览服务：") + err.Error()
		r.htmlRunning = false
		r.htmlHash = ""
		r.htmlGen++
		r.htmlMu.Unlock()
		a.redraw()
		return
	}
	url := srv.url(hash)

	r.htmlMu.Lock()
	web := r.htmlWeb
	r.htmlMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Page().LoadURL(url)
		r.htmlMu.Lock()
		r.htmlHash = hash
		r.htmlRunning = true
		r.htmlErr = ""
		r.htmlCapture = nil
		r.htmlCaptureHash = ""
		r.htmlGen++
		r.htmlMu.Unlock()
		a.redraw()
		return
	}

	web, err = a.win.NewWebView(mygo.WebViewOptions{
		URL:             url,
		BackgroundColor: "#ffffff",
		// Network, storage, scripts, images, fonts and forms all work as in
		// a private browser tab; the untrusted page never sees app cookies or
		// the native bridge.
		Page: mygo.PageOptions{
			Session:         mygo.NewEphemeralSession(),
			Untrusted:       true,
			NoBridge:        true,
			SwipeNavigation: true,
		},
	})
	if err != nil {
		r.htmlMu.Lock()
		r.htmlErr = T("无法创建预览：") + err.Error()
		r.htmlRunning = false
		r.htmlWeb = nil
		r.htmlHash = ""
		r.htmlGen++
		r.htmlMu.Unlock()
		a.redraw()
		return
	}

	r.htmlMu.Lock()
	r.htmlWeb = web
	r.htmlHash = hash
	r.htmlRunning = true
	r.htmlErr = ""
	r.htmlCapture = nil
	r.htmlCaptureHash = ""
	r.htmlGen++
	r.htmlMu.Unlock()
	web.Page().OnDidFinishLoad(func() {
		a.captureHTMLPreview(web)
		time.AfterFunc(180*time.Millisecond, func() { a.captureHTMLPreview(web) })
	})
	a.redraw()
}

// retryCaptureHTMLPreview retries when WebKit had no pixels yet on the first
// snapshot attempt (common right after a WebView is attached).
func (a *App) retryCaptureHTMLPreview() {
	r := a.rend
	if r == nil {
		return
	}
	r.htmlMu.Lock()
	if r.htmlWeb == nil || time.Since(r.htmlCaptureAt) < 600*time.Millisecond {
		r.htmlMu.Unlock()
		return
	}
	r.htmlCaptureAt = time.Now()
	web := r.htmlWeb
	r.htmlMu.Unlock()
	a.captureHTMLPreview(web)
}

// captureHTMLPreview snapshots the preview WebView off the UI thread so that
// while another modal is up the preview can be drawn into the scene and frosted
// by that modal's glass.Blur, with no seam and no separate CSS filter.
func (a *App) captureHTMLPreview(web *mygo.WebView) {
	if web == nil || web.IsDestroyed() {
		return
	}
	r0 := a.rend
	if r0 != nil {
		r0.htmlMu.Lock()
		r0.htmlCaptureAt = time.Now()
		r0.htmlMu.Unlock()
	}
	go func() {
		png, err := web.CapturePage()
		if err != nil || len(png) == 0 {
			return
		}
		bmp, err := ui.DecodeBitmap(png)
		if err != nil || bmp == nil {
			return
		}
		r := a.rend
		if r == nil {
			return
		}
		r.htmlMu.Lock()
		if r.htmlWeb != web || r.htmlHash == "" {
			r.htmlMu.Unlock()
			return
		}
		r.htmlCapture = bmp
		r.htmlCaptureHash = r.htmlHash
		r.htmlMu.Unlock()
		a.redraw()
	}()
}

// destroyHTMLSandbox tears down the preview WebView and its loopback server.
// The name is kept for call sites in shutdown/demo helpers.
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
	r.htmlCapture = nil
	r.htmlCaptureHash = ""
	r.htmlGen++
	r.htmlMu.Unlock()
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
	a.stopPreviewServer()
}

// updatePreviewAnimWidth advances the spring that slides the split preview
// in from the right. Dragging bypasses the spring for exact 1:1 tracking.
func (a *App) updatePreviewAnimWidth(c *ui.Context) {
	r := a.rend
	if r == nil {
		return
	}
	minW, maxW := r.previewBounds(float32(maxInt(1, mustContentWidth(a.win))))
	r.previewWidth = clampFloat(r.previewWidth, minW, maxW)
	target := r.previewWidth
	if r.previewDrag {
		r.previewAnimW, r.previewAnimVX = target, 0
		r.previewAnimLast = c.Now()
		r.previewAnimating = false
		return
	}
	now := c.Now()
	dt := float32(1.0 / 120.0)
	if !r.previewAnimLast.IsZero() {
		dt = float32(now.Sub(r.previewAnimLast).Seconds())
	}
	r.previewAnimLast = now
	if dt <= 0 || dt > 0.05 {
		dt = 1.0 / 120.0
	}
	// Critically damped: glides open without bounce, in about 220 ms.
	const stiffness, damping = float32(560), float32(47)
	steps := int(dt/0.004) + 1
	hdt := dt / float32(steps)
	for i := 0; i < steps; i++ {
		acc := -stiffness*(r.previewAnimW-target) - damping*r.previewAnimVX
		r.previewAnimVX += acc * hdt
		r.previewAnimW += r.previewAnimVX * hdt
	}
	if absF32(r.previewAnimW-target) < 0.35 && absF32(r.previewAnimVX) < 2 {
		r.previewAnimW, r.previewAnimVX = target, 0
		r.previewAnimating = false
	} else {
		c.After(8 * time.Millisecond)
	}
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func mustContentWidth(w *mygo.Window) int {
	if w == nil || w.IsDestroyed() {
		return 1000
	}
	wi, _ := w.ContentSize()
	return wi
}

// htmlPreviewPane is an in-flow right column next to the conversation. It
// participates in the shell's Row layout so opening or dragging the divider
// divides the window instead of covering the chat.
func (a *App) htmlPreviewPane(c *ui.Context, p palette) {
	r := a.rend
	if r == nil || !r.previewOpen {
		return
	}
	winW := float32(1000)
	if wi, _ := a.win.ContentSize(); wi > 0 {
		winW = float32(wi)
	}
	w := clampFloat(r.previewAnimW, 0, winW)
	if w < 1 {
		w = 1
	}

	pane := ui.Column(c).Key("html-preview-pane").Grow(0).Shrink(0).FillHeight().Width(w).
		Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).Clip()
	pane.Children(func() {
		ui.Column(c).Key("html-preview-card").Fill().Padding(8, 8, 8, 8).Children(func() {
			card := ui.Column(c).Key("html-preview-surface").Fill().Radius(18).Clip().
				Background(ui.Hex("#ffffff")).Border(1, p.border).
				Shadow(0, 10, 30, 0, rendererShadow(p))
			card.Children(func() {
				r.htmlMu.Lock()
				web := r.htmlWeb
				running := r.htmlRunning && r.htmlHash == r.previewHash
				errMsg := r.htmlErr
				snap, snapHash := r.htmlCapture, r.htmlCaptureHash
				curHash := r.htmlHash
				r.htmlMu.Unlock()
				frost := a.anyModalOpen()
				if !frost && running && web != nil && !web.IsDestroyed() && !r.previewAnimating &&
					(snap == nil || snapHash != curHash) {
					a.retryCaptureHTMLPreview()
				}
				switch {
				case running && web != nil && !web.IsDestroyed() && !r.previewAnimating:
					if frost {
						// Draw the preview into the scene so the open modal's
						// glass.Blur frosts it with the rest of the backdrop.
						if snap != nil && snapHash == curHash {
							ui.Image(c, snap).Key("html-preview-snapshot").Fill().Radius(18).Fit(ui.FillBox)
						} else {
							ui.Box(c).Fill().Radius(18).Background(ui.Hex("#ffffff"))
						}
					} else {
						// Give the native view the same rounded corners as the card.
						ui.WebView(c, web).Key("html-preview-web").Fill().Radius(18).Clip()
					}
				case errMsg != "":
					ui.Column(c).Fill().Center().Gap(10).Padding(24, 24, 24, 24).Children(func() {
						ui.Icon(c, iconAlert).Size(20, 20).TextColor(p.warn)
						ui.Text(c, errMsg).FontSize(12.5).LineHeight(1.5).TextColor(p.muted).
							TextAlign(ui.Center).MaxWidth(260)
						softButton(c, p, T("重试"), true, func() {
							a.startHTMLPreviewWeb(r.previewSource)
						})
					})
				default:
					// The page is already loading in the background; this quiet
					// surface is only visible during the short slide-in, so the
					// WebView never gets resized frame by frame.
					ui.Column(c).Fill().Background(p.surface).Center().Children(func() {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							for i := 0; i < 3; i++ {
								breathingDot(c, p, 5, 5, time.Duration(i)*150*time.Millisecond, p.accent)
							}
						})
					})
				}
			})
		})
	})
}

// htmlPreviewOverlay draws the 1:1 draggable divider and the floating close
// control above the split pane. The pane itself lives in the shell layout.
func (a *App) htmlPreviewOverlay(c *ui.Context, p palette) {
	r := a.rend
	if r == nil || !r.previewOpen || a.previewOverlaySuppressed() {
		return
	}
	winW := float32(1000)
	if wi, _ := a.win.ContentSize(); wi > 0 {
		winW = float32(wi)
	}
	minW, maxW := r.previewBounds(winW)
	edge := winW - clampFloat(r.previewAnimW, 0, winW)

	// Divider: a hairline with a generous invisible hit target and a quiet
	// capsule grip that reveals on hover/drag.
	handle := ui.Box(c).Key("html-preview-handle").Absolute().Left(edge - 6).Top(0).Width(12).Bottom(0).
		Cursor(ui.CursorResizeEW)
	handle.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Clicks >= 2 {
				r.previewWidth = clampFloat(winW*0.46, minW, maxW)
				r.previewDrag = false
				r.previewAnimating = true
				r.previewAnimLast = time.Time{}
				return true
			}
			r.previewDrag = true
			r.previewAnimating = false
			r.previewDragGrab = ev.X - (winW - r.previewWidth)
			// Stop any entrance spring and pin the pane to the pointer.
			r.previewAnimW = r.previewWidth
			r.previewAnimVX = 0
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

	// Floating close control over the preview page.
	closeBtn := ui.Box(c).Key("html-preview-close").Absolute().Right(18).Top(18).Size(28, 28).Radius(14).
		Center().Cursor(ui.CursorPointer).Label(T("关闭 HTML 预览（Esc）")).Tooltip(T("关闭预览（Esc）"))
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

// previewOverlaySuppressed hides the split divider and close control while a
// modal owns the screen (settings, search, usage, menus, confirmations).
func (a *App) previewOverlaySuppressed() bool {
	return a.settingsOpen || a.searchOpen || a.usageOpenID != "" ||
		a.menuSession != "" || (a.deleteTarget != "" || len(a.deleteBatch) > 0) || a.shareConfirm != ""
}

// htmlPreviewOpenDev reports whether the preview panel is open (dev/tests).
func (a *App) htmlPreviewOpenDev() bool {
	return a.rend != nil && a.rend.previewOpen
}
