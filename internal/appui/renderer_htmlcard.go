package appui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ---- HTML custom component card --------------------------------------------
//
// Some things simply have no native card: a custom calculator, an interactive
// diagram, a bespoke visual. For those the model can emit
// {"type":"html","title":"…","height":280,"html":"…"} and the card renders
// that HTML inline in a sandboxed WebView, so "any component" becomes
// possible while staying visually native (same frame, heading and spacing as
// every other card).
//
// Inline views live only while their card is on screen: the transcript list
// virtualizes rows, and pruneInlineHTMLViews destroys any view that was not
// painted in the latest frames, keeping memory bounded to the visible cards.

type inlineHTMLView struct {
	web       *mygo.WebView
	docHash   string
	creating  bool
	err       string
	lastFrame uint64
	contentH  float32    // measured document height, used to trim trailing whitespace
	capture   *ui.Bitmap // last rendered frame, drawn into the scene while a modal is up
	captureAt time.Time  // last capture attempt, for backoff when WebKit has no pixels yet
}

type inlineHTMLSnapshot struct {
	web      *mygo.WebView
	creating bool
	err      string
	contentH float32
	capture  *ui.Bitmap
}

// stripHTMLCardFence removes a stray markdown code fence the model may have
// wrapped around the html field.
func stripHTMLCardFence(s string) string {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "```") {
		return t
	}
	if nl := strings.IndexByte(t, '\n'); nl >= 0 {
		t = t[nl+1:]
	} else {
		return ""
	}
	t = strings.TrimSpace(t)
	t = strings.TrimSuffix(t, "```")
	return strings.TrimSpace(t)
}

func colorHex(c ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// htmlCardDocument wraps the model's HTML in a theme-aware document with the
// app's typography and palette exposed as CSS variables, so custom components
// sit naturally beside native cards in both light and dark mode.
func htmlCardDocument(source string, p palette) string {
	body := stripHTMLCardFence(source)
	accent := colorHex(p.accent)
	theme := "light"
	text, muted, faint := "#1a1a1e", "#6b7280", "#9ca3af"
	border, surface, surface2 := "rgba(15,23,42,.10)", "#ffffff", "#f3f4f8"
	scheme := "light"
	if p.dark {
		theme = "dark"
		scheme = "dark"
		accent = colorHex(p.accentHover)
		text, muted, faint = "#f5f5f7", "#a1a1aa", "#71717a"
		border, surface, surface2 = "rgba(255,255,255,.12)", "#1c1c20", "#26262b"
	}
	css := ":root{color-scheme:" + scheme + ";" +
		"--dm-bg:transparent;--dm-text:" + text + ";--dm-muted:" + muted + ";--dm-faint:" + faint + ";" +
		"--dm-border:" + border + ";--dm-surface:" + surface + ";--dm-surface-2:" + surface2 + ";" +
		"--dm-accent:" + accent + ";}" +
		"*{box-sizing:border-box;scrollbar-width:none;-ms-overflow-style:none;}" +
		"*::-webkit-scrollbar,html::-webkit-scrollbar,body::-webkit-scrollbar{width:0!important;height:0!important;display:none!important;}" +
		"html,body{margin:0;padding:0;background:transparent;scrollbar-width:none;}" +
		"body{font-family:-apple-system,BlinkMacSystemFont,\"SF Pro Text\",\"PingFang SC\",\"Helvetica Neue\",Arial,sans-serif;" +
		"color:var(--dm-text);font-size:14px;line-height:1.55;padding:12px 14px 8px;-webkit-font-smoothing:antialiased;overflow-x:hidden;}" +
		"button,input,select,textarea{font:inherit;color:inherit;}" +
		"a{color:var(--dm-accent);}"
	lower := strings.ToLower(body)
	if strings.Contains(lower, "<html") || strings.Contains(lower, "<!doctype") {
		// Full document: inject our base styles into its head (or prepend) and
		// the fit reporter right before </body>.
		out := body
		if i := strings.Index(lower, "</head>"); i >= 0 {
			out = out[:i] + "<style>" + css + "</style>" + out[i:]
		} else if i := strings.Index(lower, "<body"); i >= 0 {
			out = out[:i] + "<style>" + css + "</style>" + out[i:]
		} else {
			out = "<style>" + css + "</style>" + out
		}
		lowerOut := strings.ToLower(out)
		if j := strings.Index(lowerOut, "</body>"); j >= 0 {
			out = out[:j] + htmlCardFitScript + out[j:]
		} else {
			out += htmlCardFitScript
		}
		return out
	}
	return "<!doctype html><html data-theme=\"" + theme + "\"><head><meta charset=\"utf-8\">" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">" +
		"<style>" + css + "</style></head><body>" + body + htmlCardFitScript + "</body></html>"
}

// htmlCardFitScript reports the document's real content height through the
// page title (the inline sandbox has no JS bridge). The Go side listens for
// the dmh: prefix, so cards resize to fit cards whose content changes after
// load — a tab switch or expandable panel — without any internal scrollbar.
const htmlCardFitScript = `<script>(function(){if(window.__dmFit)return;window.__dmFit=1;var last=-1;function measure(){var b=document.body;if(!b)return;var h=Math.ceil(Math.max(b.scrollHeight,b.getBoundingClientRect().height));if(h<1||h>2400)return;if(Math.abs(h-last)<1)return;last=h;document.title='dmh:'+h;}function boot(){measure();try{if(window.ResizeObserver){new ResizeObserver(measure).observe(document.body);}}catch(e){}window.addEventListener('resize',measure);window.addEventListener('load',measure);var imgs=document.images;for(var i=0;i<imgs.length;i++){if(!imgs[i].complete){imgs[i].addEventListener('load',measure);}}setTimeout(measure,100);setTimeout(measure,450);}if(document.readyState==='loading'){document.addEventListener('DOMContentLoaded',boot);}else{boot();}})();</script>`

func (a *App) setInlineHTMLViewErr(key, msg string) {
	r := a.rend
	if r == nil {
		return
	}
	r.inlineMu.Lock()
	if v := r.inlineWebs[key]; v != nil {
		v.err = msg
		v.creating = false
	}
	r.inlineMu.Unlock()
	a.redraw()
}

// ensureInlineHTMLView returns the sandboxed WebView for a card, creating it
// on first use. Creation happens off the UI thread so the frame never stalls
// on WebKit startup.
func (a *App) ensureInlineHTMLView(key, doc string, p palette) inlineHTMLSnapshot {
	r := a.rend
	if r == nil {
		return inlineHTMLSnapshot{err: T("渲染器不可用")}
	}
	docHash := rendererHash("htmlcard", doc)
	r.inlineMu.Lock()
	v := r.inlineWebs[key]
	if v == nil {
		if r.inlineWebs == nil {
			r.inlineWebs = map[string]*inlineHTMLView{}
		}
		v = &inlineHTMLView{creating: true, docHash: docHash, lastFrame: r.frame}
		r.inlineWebs[key] = v
		r.inlineMu.Unlock()
		go a.createInlineHTMLView(key, doc, p)
		return inlineHTMLSnapshot{creating: true}
	}
	v.lastFrame = r.frame
	if v.creating {
		r.inlineMu.Unlock()
		return inlineHTMLSnapshot{creating: true}
	}
	if v.err != "" {
		msg := v.err
		r.inlineMu.Unlock()
		return inlineHTMLSnapshot{err: msg}
	}
	web := v.web
	needReload := v.docHash != docHash
	if needReload {
		v.docHash = docHash
		v.contentH = 0
		v.capture = nil
	}
	contentH, capture := v.contentH, v.capture
	r.inlineMu.Unlock()
	if needReload && web != nil && !web.IsDestroyed() {
		_ = web.SetBackgroundColor(colorHex(rendererSurfaceColor(p)))
		web.Page().LoadHTML(doc, "")
	}
	return inlineHTMLSnapshot{web: web, contentH: contentH, capture: capture}
}

func (a *App) createInlineHTMLView(key, doc string, p palette) {
	win := a.win
	if win == nil || win.IsDestroyed() {
		a.setInlineHTMLViewErr(key, T("窗口不可用"))
		return
	}
	web, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: colorHex(rendererSurfaceColor(p)),
		Page: mygo.PageOptions{
			Session:   mygo.NewEphemeralSession(),
			Untrusted: true,
			NoBridge:  true,
		},
		// Let the wheel scroll the conversation even over the component.
		ScrollToContainer: true,
	})
	if err != nil {
		a.setInlineHTMLViewErr(key, T("无法创建 HTML 组件：")+err.Error())
		return
	}
	r := a.rend
	r.inlineMu.Lock()
	v := r.inlineWebs[key]
	if v == nil {
		// Card scrolled away or was pruned while creating: drop the view.
		r.inlineMu.Unlock()
		if !web.IsDestroyed() {
			web.Destroy()
		}
		return
	}
	v.web = web
	v.creating = false
	v.lastFrame = r.frame
	r.inlineMu.Unlock()
	web.Page().OnPageTitleUpdated(func(e *mygo.TitleEvent) {
		if e == nil || !strings.HasPrefix(e.Title, "dmh:") {
			return
		}
		h, err := strconv.ParseFloat(strings.TrimPrefix(e.Title, "dmh:"), 64)
		if err != nil {
			return
		}
		a.applyInlineHTMLHeight(key, web, h)
	})
	web.Page().OnDidFinishLoad(func() {
		a.measureInlineHTMLHeight(key, web)
		time.AfterFunc(450*time.Millisecond, func() {
			a.measureInlineHTMLHeight(key, web)
			a.captureInlineHTMLView(key, web)
		})
		a.captureInlineHTMLView(key, web)
		a.redraw()
	})
	web.Page().OnDidFailLoad(func(e *mygo.LoadError) {
		a.setInlineHTMLViewErr(key, T("HTML 组件加载失败"))
	})
	web.Page().LoadHTML(doc, "")
	a.redraw()
}

// anyModalOpen reports whether a full-window modal dialog is currently up.
// Menu-style popovers (voice, accent, font, session context menus, composer
// panels, inline delete confirmations) intentionally do not blur the backdrop.
func (a *App) anyModalOpen() bool {
	return a.searchOpen || a.settingsOpen || a.usageOpenID != "" || a.capOpen ||
		a.lightboxOpen || a.updatesOpen || a.sharesOpen || a.memNewOpen ||
		a.shareConfirm != "" || (a.deleteTarget != "" || len(a.deleteBatch) > 0)
}

// retryCaptureInlineHTML retries when WebKit had no pixels yet on the first
// snapshot attempt (common right after a WebView is attached).
func (a *App) retryCaptureInlineHTML(key string) {
	r := a.rend
	if r == nil {
		return
	}
	r.inlineMu.Lock()
	v := r.inlineWebs[key]
	if v == nil || v.web == nil || time.Since(v.captureAt) < 600*time.Millisecond {
		r.inlineMu.Unlock()
		return
	}
	v.captureAt = time.Now()
	web := v.web
	r.inlineMu.Unlock()
	a.captureInlineHTMLView(key, web)
}

// captureInlineHTMLView snapshots the WebView off the UI thread. While a modal
// is up the app draws this bitmap into the scene instead of placing the native
// WKWebView below it, so the modal's own glass.Blur and scrim frost the
// component together with the rest of the background: same radius, same tint,
// same frame, no seam and no delayed CSS filter.
func (a *App) captureInlineHTMLView(key string, web *mygo.WebView) {
	if web == nil || web.IsDestroyed() {
		return
	}
	r0 := a.rend
	if r0 != nil {
		r0.inlineMu.Lock()
		if v := r0.inlineWebs[key]; v != nil {
			v.captureAt = time.Now()
		}
		r0.inlineMu.Unlock()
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
		r.inlineMu.Lock()
		v := r.inlineWebs[key]
		if v == nil || v.web != web {
			r.inlineMu.Unlock()
			return
		}
		v.capture = bmp
		r.inlineMu.Unlock()
		a.redraw()
	}()
}

// htmlCardMeasuredMin/Max bound the auto-fitted component body height. The
// model's height field is only a starting guess: the card follows the real
// document height both up and down so content is neither clipped behind a
// scrollbar nor followed by a large blank strip.
const (
	htmlCardMeasuredMin float32 = 120
	htmlCardMeasuredMax float32 = 1600
)

// applyInlineHTMLHeight stores a measured content height and repaints only
// when it actually changed, avoiding redundant frames from resize callbacks.
func (a *App) applyInlineHTMLHeight(key string, web *mygo.WebView, h float64) {
	if h < 60 || h > 2400 {
		return
	}
	r := a.rend
	if r == nil {
		return
	}
	changed := false
	r.inlineMu.Lock()
	if cur := r.inlineWebs[key]; cur != nil && cur.web == web {
		if cur.contentH != float32(h) {
			cur.contentH = float32(h)
			changed = true
		}
	}
	r.inlineMu.Unlock()
	if changed {
		a.redraw()
	}
}

// measureInlineHTMLHeight reads the rendered document height as a fallback
// for the fit reporter; body.scrollHeight reflects the actual content rather
// than the viewport, so overestimated heights get trimmed too.
func (a *App) measureInlineHTMLHeight(key string, web *mygo.WebView) {
	if web == nil || web.IsDestroyed() || web.Page() == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		val, err := web.Page().EvalContext(ctx,
			"Math.ceil(Math.max(document.body.scrollHeight, document.body.getBoundingClientRect().height))")
		if err != nil || val == nil {
			return
		}
		var h float64
		switch v := val.(type) {
		case float64:
			h = v
		case int:
			h = float64(v)
		case string:
			h, _ = strconv.ParseFloat(strings.Trim(v, `"`), 64)
		default:
			return
		}
		a.applyInlineHTMLHeight(key, web, h)
	}()
}

// pruneInlineHTMLViews destroys inline component WebViews whose cards were
// not painted in the latest frames.
func (a *App) pruneInlineHTMLViews() {
	r := a.rend
	if r == nil {
		return
	}
	r.inlineMu.Lock()
	var dead []*mygo.WebView
	for k, v := range r.inlineWebs {
		if v.creating {
			continue
		}
		if v.lastFrame+1 < r.frame {
			if v.web != nil {
				dead = append(dead, v.web)
			}
			delete(r.inlineWebs, k)
		}
	}
	r.inlineMu.Unlock()
	for _, w := range dead {
		if w != nil && !w.IsDestroyed() {
			w.Destroy()
		}
	}
}

// destroyInlineHTMLViews tears every inline component WebView down (shutdown).
func (r *rendererRuntime) destroyInlineHTMLViews() {
	if r == nil {
		return
	}
	r.inlineMu.Lock()
	webs := make([]*mygo.WebView, 0, len(r.inlineWebs))
	for _, v := range r.inlineWebs {
		if v.web != nil {
			webs = append(webs, v.web)
		}
	}
	r.inlineWebs = map[string]*inlineHTMLView{}
	r.inlineMu.Unlock()
	for _, w := range webs {
		if w != nil && !w.IsDestroyed() {
			w.Destroy()
		}
	}
}

// renderCardHTML shows a custom HTML component in a single card: the title
// sits directly above the sandboxed view inside one frame, with no nested
// border or "HTML 组件" badge.
func (a *App) renderCardHTML(c *ui.Context, p palette, spec *cardSpec, e *rendererEntry, uiKey string) {
	viewKey := e.key + ":" + uiKey
	doc := htmlCardDocument(spec.HTML, p)
	snap := a.ensureInlineHTMLView(viewKey, doc, p)
	frost := a.anyModalOpen()
	if !frost && snap.web != nil && !snap.web.IsDestroyed() && snap.capture == nil {
		a.retryCaptureInlineHTML(viewKey)
	}
	card := ui.Column(c).Key("card:html:"+e.key+":"+uiKey).FillWidth().
		Padding(14, 18, 10, 18).Gap(12)
	rendererCardFrame(card, p, 22).Clip()
	if !rendererReduceMotion(c) {
		card.Transition(ui.ElementTransition{
			Duration: 260 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0, Y: 8},
		})
	}
	bodyH := float32(spec.Height)
	if snap.contentH > 0 {
		bodyH = snap.contentH
	}
	if bodyH < htmlCardMeasuredMin {
		bodyH = htmlCardMeasuredMin
	}
	if bodyH > htmlCardMeasuredMax {
		bodyH = htmlCardMeasuredMax
	}
	card.Children(func() {
		if strings.TrimSpace(spec.Title) != "" {
			cardTitleRow(c, p, spec.Title, "")
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		}
		ui.Box(c).Key("html-card-body:" + e.key + ":" + uiKey).FillWidth().
			Height(bodyH).Clip().Children(func() {
			switch {
			case snap.err != "":
				ui.Column(c).Fill().Center().Gap(8).Padding(20, 20, 20, 20).Children(func() {
					ui.Icon(c, iconAlert).Size(18, 18).TextColor(p.warn)
					ui.Text(c, snap.err).FontSize(12).TextColor(p.muted).TextAlign(ui.Center).MaxWidth(320)
				})
			case snap.web != nil && !snap.web.IsDestroyed():
				if frost {
					// Do not place the native WKWebView under a modal: draw its
					// last frame inside the scene so glass.Blur frosts it evenly.
					if snap.capture != nil {
						ui.Image(c, snap.capture).Key("html-card-snapshot:" + e.key + ":" + uiKey).
							Fill().Fit(ui.FillBox)
					} else {
						ui.Box(c).Fill().Background(rendererSurfaceColor(p))
					}
				} else {
					ui.WebView(c, snap.web).Key("html-card-web:" + e.key + ":" + uiKey).Fill().Clip()
				}
			default:
				ui.Column(c).Fill().Center().Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						for i := 0; i < 3; i++ {
							breathingDot(c, p, 5, 5, time.Duration(i)*150*time.Millisecond, p.muted)
						}
					})
				})
			}
		})
	})
}
