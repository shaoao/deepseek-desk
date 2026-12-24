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
	contentH  float32 // measured document height, used to trim trailing whitespace
}

type inlineHTMLSnapshot struct {
	web      *mygo.WebView
	creating bool
	err      string
	contentH float32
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
		"*{box-sizing:border-box}" +
		"html,body{margin:0;padding:0;background:transparent;}" +
		"body{font-family:-apple-system,BlinkMacSystemFont,\"SF Pro Text\",\"PingFang SC\",\"Helvetica Neue\",Arial,sans-serif;" +
		"color:var(--dm-text);font-size:14px;line-height:1.55;padding:12px 14px 8px;-webkit-font-smoothing:antialiased;overflow-x:hidden;}" +
		"button,input,select,textarea{font:inherit;color:inherit;}" +
		"a{color:var(--dm-accent);}"
	lower := strings.ToLower(body)
	if strings.Contains(lower, "<html") || strings.Contains(lower, "<!doctype") {
		// Full document: inject our base styles into its head (or prepend).
		if i := strings.Index(lower, "</head>"); i >= 0 {
			return body[:i] + "<style>" + css + "</style>" + body[i:]
		}
		if i := strings.Index(lower, "<body"); i >= 0 {
			return body[:i] + "<style>" + css + "</style>" + body[i:]
		}
		return "<style>" + css + "</style>" + body
	}
	return "<!doctype html><html data-theme=\"" + theme + "\"><head><meta charset=\"utf-8\">" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">" +
		"<style>" + css + "</style></head><body>" + body + "</body></html>"
}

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
		return inlineHTMLSnapshot{err: "渲染器不可用"}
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
	}
	contentH := v.contentH
	r.inlineMu.Unlock()
	if needReload && web != nil && !web.IsDestroyed() {
		_ = web.SetBackgroundColor(colorHex(rendererSurfaceColor(p)))
		web.Page().LoadHTML(doc, "")
		if on, gen := a.modalBlurState(); on {
			time.AfterFunc(120*time.Millisecond, func() { a.blurWebView(web, true, gen) })
		}
	}
	return inlineHTMLSnapshot{web: web, contentH: contentH}
}

func (a *App) createInlineHTMLView(key, doc string, p palette) {
	win := a.win
	if win == nil || win.IsDestroyed() {
		a.setInlineHTMLViewErr(key, "窗口不可用")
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
		a.setInlineHTMLViewErr(key, "无法创建 HTML 组件："+err.Error())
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
	web.Page().OnDidFinishLoad(func() {
		a.measureInlineHTMLHeight(key, web)
		time.AfterFunc(180*time.Millisecond, func() { a.measureInlineHTMLHeight(key, web) })
		if on, gen := a.modalBlurState(); on {
			a.blurWebView(web, true, gen)
		}
		a.redraw()
	})
	web.Page().OnDidFailLoad(func(e *mygo.LoadError) {
		a.setInlineHTMLViewErr(key, "HTML 组件加载失败")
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
		a.shareConfirm != "" || a.deleteTarget != ""
}

func (a *App) modalBlurState() (bool, int) {
	a.blurMu.Lock()
	defer a.blurMu.Unlock()
	return a.modalBlurOn, a.blurGen
}

// syncModalWebViewBlur frosts inline sandboxed WebViews and the HTML preview
// while a modal dialog is open. glass.Blur reads the scene's own backdrop,
// which does not include WKWebView content living in a native layer below the
// scene; blurring the page itself makes HTML components fade behind modals
// like every other part of the background. Called once per frame from view().
func (a *App) syncModalWebViewBlur() {
	want := a.anyModalOpen()
	a.blurMu.Lock()
	changed := want != a.modalBlurOn
	if changed {
		a.modalBlurOn = want
		a.blurGen++
	}
	gen := a.blurGen
	a.blurMu.Unlock()
	if !changed {
		return
	}
	if want {
		a.applyModalBlur(true, gen)
		return
	}
	// Hold the frost through the modal's exit animation.
	time.AfterFunc(240*time.Millisecond, func() {
		on, curGen := a.modalBlurState()
		if on || curGen != gen {
			return
		}
		a.applyModalBlur(false, gen)
	})
}

func (a *App) applyModalBlur(on bool, gen int) {
	r := a.rend
	if r == nil {
		return
	}
	var webs []*mygo.WebView
	r.inlineMu.Lock()
	for _, v := range r.inlineWebs {
		if v.web != nil {
			webs = append(webs, v.web)
		}
	}
	r.inlineMu.Unlock()
	r.htmlMu.Lock()
	preview := r.htmlWeb
	r.htmlMu.Unlock()
	if preview != nil {
		webs = append(webs, preview)
	}
	for _, web := range webs {
		a.blurWebView(web, on, gen)
	}
}

func (a *App) blurWebView(web *mygo.WebView, on bool, gen int) {
	if web == nil || web.IsDestroyed() || web.Page() == nil {
		return
	}
	js := "try{document.documentElement.style.transition='filter 180ms ease-out';" +
		"document.documentElement.style.filter='blur(22px)';}catch(e){}'ok'"
	if !on {
		js = "try{document.documentElement.style.transition='filter 160ms ease-out';" +
			"document.documentElement.style.filter='';}catch(e){}'ok'"
	}
	go func() {
		// Ignore stale transitions from a previous modal state so a late
		// blur-on can never re-blur a component after its modal closed.
		if _, curGen := a.modalBlurState(); curGen != gen {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = web.Page().EvalContext(ctx, js)
	}()
}

// measureInlineHTMLHeight reads the rendered document height so a card can
// tighten its WebView to the actual content instead of leaving a wide blank
// strip at the bottom when the model overestimates the height field.
func (a *App) measureInlineHTMLHeight(key string, web *mygo.WebView) {
	if web == nil || web.IsDestroyed() || web.Page() == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		val, err := web.Page().EvalContext(ctx,
			"Math.ceil(Math.max(document.body.scrollHeight, document.documentElement.scrollHeight))")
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
		if h < 60 || h > 1200 {
			return
		}
		r := a.rend
		if r == nil {
			return
		}
		r.inlineMu.Lock()
		if cur := r.inlineWebs[key]; cur != nil && cur.web == web {
			cur.contentH = float32(h)
		}
		r.inlineMu.Unlock()
		a.redraw()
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
	if snap.contentH > 0 && snap.contentH < bodyH {
		bodyH = snap.contentH
		if bodyH < 120 {
			bodyH = 120
		}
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
				ui.WebView(c, snap.web).Key("html-card-web:" + e.key + ":" + uiKey).Fill().Clip()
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
