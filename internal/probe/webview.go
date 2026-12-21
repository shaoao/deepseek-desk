package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

type webStep struct {
	Name   string
	OK     bool
	Detail string
}

// WebState is the runtime-only WebView probe. It serves a local page that
// writes localStorage and cookies (one HttpOnly), then reads them back
// through Page.Eval and mygo.Cookies.
type WebState struct {
	started bool
	View    *mygo.WebView
	URL     string
	Results []webStep
	Done    bool
	Error   string
}

func webProbeHTML(origin string) string {
	return `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>DeepMac WebView Probe</title>
<style>
body{font:14px/1.6 -apple-system,BlinkMacSystemFont,"PingFang SC",sans-serif;margin:0;padding:24px 28px;background:#ffffff;color:#111}
h2{margin:0 0 8px;font-size:18px}
p{margin:6px 0;color:#444}
code{font:12px ui-monospace,SFMono-Regular,Menlo,monospace;background:#f2f2f3;padding:2px 6px;border-radius:4px}
.row{margin-top:10px}
</style></head>
<body>
<h2>DeepMac WebView 探针页</h2>
<p>来源：<code>` + origin + `</code>。本页写入 <code>localStorage</code> 与 Cookie，并由 Go 侧 <code>Page.Eval</code> 回读。</p>
<div class="row">localStorage.probe_token = <code id="ls">…</code></div>
<div class="row">document.cookie = <code id="ck">…</code></div>
<p>HttpOnly Cookie 不出现在 <code>document.cookie</code>，只能由 Go 侧 Cookie 存储读取。</p>
<script>
localStorage.setItem('probe_token', 'local_ls_123');
document.cookie = 'probe_cookie=visible_456; Path=/; SameSite=Lax';
window.__probe = function () {
  return { ls: localStorage.getItem('probe_token'), cookie: document.cookie, title: document.title };
};
window.addEventListener('DOMContentLoaded', function () {
  var ls = document.getElementById('ls');
  var ck = document.getElementById('ck');
  if (ls) ls.textContent = String(localStorage.getItem('probe_token'));
  if (ck) ck.textContent = document.cookie;
});
</script>
</body></html>`
}

// Start boots the local HTTP origin, creates the embedded web view and runs
// the read-back steps in the background. Safe to call once.
func (s *WebState) Start(a *App) {
	if s.started || a.Win == nil {
		return
	}
	s.started = true
	go func() {
		var origin string
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, &http.Cookie{
				Name:     "probe_http",
				Value:    "hidden_http_789",
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
			})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, webProbeHTML(origin))
		})
		srv := httptest.NewServer(mux)
		origin = srv.URL
		url := srv.URL + "/"

		v, err := a.Win.NewWebView(mygo.WebViewOptions{URL: url})
		if err != nil {
			a.Win.Update(func() { s.Error = err.Error() })
			return
		}
		a.Win.Update(func() {
			s.View = v
			s.URL = url
		})

		steps := runWebProbe(v, url)
		for _, st := range steps {
			mark := "FAIL"
			if st.OK {
				mark = "OK"
			}
			fmt.Printf("[web-probe] %s | %s | %s\n", mark, st.Name, st.Detail)
		}
		a.Win.Update(func() {
			s.Results = steps
			s.Done = true
		})
	}()
}

func runWebProbe(v *mygo.WebView, url string) []webStep {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	page := v.Page()
	var steps []webStep
	add := func(name string, ok bool, detail string) {
		steps = append(steps, webStep{Name: name, OK: ok, Detail: detail})
	}

	// The view starts on about:blank, whose readyState is already "complete";
	// wait for our document itself, not just any loaded document.
	ready := false
	want := fmt.Sprintf("return location.href === %s && document.readyState === 'complete' && typeof window.__probe === 'function'", strconv.Quote(url))
	for ctx.Err() == nil {
		raw, err := page.EvalContext(ctx, want)
		if err == nil {
			if b, ok := raw.(bool); ok && b {
				ready = true
				break
			}
		}
		time.Sleep(120 * time.Millisecond)
	}
	if !ready {
		add("加载本地页面", false, "超时（未等到探针页就绪）")
		return steps
	}
	originRaw, _ := page.EvalContext(ctx, "location.origin")
	add("加载本地页面", true, fmt.Sprintf("readyState=complete origin=%v", originRaw))

	ls, err := page.EvalContext(ctx, "localStorage.getItem('probe_token')")
	if err != nil {
		add("Eval 读取 localStorage", false, err.Error())
	} else {
		s, _ := ls.(string)
		add("Eval 读取 localStorage", s == "local_ls_123", fmt.Sprintf("probe_token=%q", s))
	}

	// Statement bodies need an explicit return; Eval wraps them in an async function.
	written, err := page.EvalContext(ctx, "localStorage.setItem('probe_written','from_eval'); return localStorage.getItem('probe_written')")
	if err != nil {
		add("Eval 写入并回读 localStorage", false, err.Error())
	} else {
		s, _ := written.(string)
		add("Eval 写入并回读 localStorage", s == "from_eval", fmt.Sprintf("probe_written=%q", s))
	}

	ckRaw, err := page.EvalContext(ctx, "document.cookie")
	ck, _ := ckRaw.(string)
	if err != nil {
		add("Eval 读取 document.cookie", false, err.Error())
	} else {
		ok := strings.Contains(ck, "probe_cookie=visible_456") && !strings.Contains(ck, "probe_http")
		add("Eval 读取 document.cookie", ok, fmt.Sprintf("= %q（不含 HttpOnly）", ck))
	}

	obj, err := page.EvalContext(ctx, "JSON.stringify(window.__probe())")
	if err != nil {
		add("Eval 返回对象 JSON", false, err.Error())
	} else {
		s, _ := obj.(string)
		ok := strings.Contains(s, "local_ls_123") && strings.Contains(s, "DeepMac WebView Probe")
		add("Eval 返回对象 JSON", ok, s)
	}

	cookies, err := mygo.Cookies.List(mygo.CookieFilter{URL: url})
	if err != nil {
		add("mygo.Cookies 读取 Cookie 存储", false, err.Error())
	} else {
		var parts []string
		haveHTTP, haveVisible := false, false
		for _, c := range cookies {
			if c.Name != "probe_http" && c.Name != "probe_cookie" {
				continue
			}
			flag := ""
			if c.HTTPOnly {
				flag = " HttpOnly"
			}
			parts = append(parts, fmt.Sprintf("%s=%s%s", c.Name, c.Value, flag))
			if c.Name == "probe_http" && c.Value == "hidden_http_789" && c.HTTPOnly {
				haveHTTP = true
			}
			if c.Name == "probe_cookie" && c.Value == "visible_456" {
				haveVisible = true
			}
		}
		add("mygo.Cookies 读取 Cookie 存储", haveHTTP && haveVisible, strings.Join(parts, " · "))
	}

	cleared, err := page.EvalContext(ctx, "localStorage.removeItem('probe_token'); localStorage.removeItem('probe_written'); document.cookie='probe_cookie=; Max-Age=0; Path=/'; return localStorage.getItem('probe_token') === null")
	if err != nil {
		add("清理测试键", false, err.Error())
	} else {
		ok, _ := cleared.(bool)
		add("清理测试键", ok, fmt.Sprintf("probe_token 已移除=%v", ok))
	}
	return steps
}

func (s *WebState) View_(c *ui.Context) {
	tk := theme.TokensOf(c)
	ui.Column(c).Grow(1).Basis(0).Padding(20, 24).Gap(12).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "6 · 内嵌 WebView：脚本回读与 Cookie").FontSize(22).FontWeight(650).TextColor(tk.Text)
			ui.Text(c, "登录窗口与备用传输通道的基础：在原生 UI 内嵌系统 WKWebView，Go 侧执行脚本并读取 Cookie 存储（含 HttpOnly）。").
				FontSize(13).LineHeight(1.5).TextColor(tk.TextSecondary)
		})
		cardBox(c, tk, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if s.URL != "" {
					chip(c, tk, "本地测试源", s.URL)
				} else {
					chip(c, tk, "本地测试源", "启动中…")
				}
				okCount, bad := 0, 0
				for _, r := range s.Results {
					if r.OK {
						okCount++
					} else {
						bad++
					}
				}
				status := "等待页面加载…"
				if s.Done {
					status = fmt.Sprintf("通过 %d / %d", okCount, len(s.Results))
				}
				chip(c, tk, "探测结果", status)
				if bad > 0 {
					chip(c, tk, "失败", fmt.Sprintf("%d 项", bad))
				}
				if s.Error != "" {
					chip(c, tk, "错误", s.Error)
				}
			})
			for _, r := range s.Results {
				mark := "✗"
				if r.OK {
					mark = "✓"
				}
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, mark).FontSize(13).FontWeight(700).TextColor(tk.Primary)
					ui.Text(c, r.Name).FontSize(12).FontWeight(600).TextColor(tk.Text)
					ui.Text(c, r.Detail).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				})
			}
		})
		if s.View != nil {
			ui.WebView(c, s.View).Grow(1).Basis(0).AlignSelf(ui.Stretch).Radius(10)
		} else {
			ui.Row(c).Grow(1).Basis(0).AlignSelf(ui.Stretch).Center().Gap(8).Children(func() {
				ui.Spinner(c)
				ui.Text(c, "正在启动本地测试源与 WebView…").FontSize(13).TextColor(tk.TextSecondary)
			})
		}
	})
}
