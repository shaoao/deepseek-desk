package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// webLoginSession 承载一次 WebView 登录窗口的生命周期。
type webLoginSession struct {
	win    *mygo.Window
	view   *mygo.WebView
	cancel context.CancelFunc
	done   bool
}

// openWebLogin 打开一个独立的登录窗口：上方是原生工具条，下方是
// chat.deepseek.com 的 WebView。用户完成登录后，应用从页面 localStorage
// 读取 userToken，注入网页协议客户端并关闭登录窗口。
func (a *app) openWebLogin() {
	if a.web == nil || a.webLogin != nil {
		return
	}
	s := &webLoginSession{}
	a.webLogin = s

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel

	// 登录窗口的原生 UI：工具条 + WebView。
	s.win = mygo.NewWindow(mygo.WindowOptions{
		Title:                "登录 DeepSeek 账号",
		Width:                980,
		Height:               720,
		MinWidth:             720,
		MinHeight:            520,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		Content:              ui.View(func(c *ui.Context) { a.webLoginView(c, s) }),
	})

	view, err := s.win.NewWebView(mygo.WebViewOptions{
		URL: webBaseURL + "/",
		Page: mygo.PageOptions{
			UserAgent: webUserAgent,
		},
		BackgroundColor: "#FFFFFF",
	})
	if err != nil {
		a.webLogin = nil
		cancel()
		a.dispatch(func() { a.toast("无法打开登录窗口：" + err.Error()) })
		return
	}
	s.view = view
	s.win.Invalidate()

	go a.pollWebLogin(ctx, s)
}

// webLoginView 是登录窗口的原生界面。
func (a *app) webLoginView(c *ui.Context, s *webLoginSession) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		// 原生工具条
		bar := ui.Row(c).Height(48).Shrink(0).AlignItems(ui.Center).Gap(10).Padding(0, 16, 0, 88).DragWindow()
		bar.Children(func() {
			sym(c, "person.crop.circle", 16, t.Accent, sfsymbolsMedium)
			ui.Text(c, "登录 DeepSeek 账号").FontSize(14).FontWeight(600).TextColor(t.Text)
			ui.Row(c).Grow(1)
			ui.Text(c, "在网页中完成登录，登录状态会自动同步到应用").FontSize(12).TextColor(t.TextMuted)
			if ui.Button(c, "取消").Clicked() {
				a.closeWebLogin()
			}
		})
		// WebView 占满剩余区域
		if s.view != nil {
			ui.WebView(c, s.view).Grow(1).MinHeight(0)
		}
	})
}

// pollWebLogin 定时从 WebView 读取登录令牌。
func (a *app) pollWebLogin(ctx context.Context, s *webLoginSession) {
	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			token, err := readWebToken(ctx, s.view)
			if err != nil || token == "" {
				continue
			}
			a.finishWebLogin(ctx, s, token)
			return
		}
	}
}

// readWebToken 从 WebView 页面读取 localStorage 中的 userToken。
// 网页端的存储句柄可能对值做 JSON 包装，这里做兼容解析。
func readWebToken(ctx context.Context, view *mygo.WebView) (string, error) {
	if view == nil {
		return "", errors.New("登录页面未就绪")
	}
	code := `(() => {
		const keys = ['userToken'];
		for (const k of keys) {
			const raw = localStorage.getItem(k);
			if (raw) return raw;
		}
		return '';
	})()`
	v, err := view.Page().EvalContext(ctx, code)
	if err != nil || v == nil {
		return "", err
	}
	s, _ := v.(string)
	return normalizeWebToken(s), nil
}

// normalizeWebToken 兼容存储句柄对 token 的各种包装形式。
func normalizeWebToken(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return ""
	}
	// 直接就是 token
	if !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "\"") {
		return s
	}
	// JSON 字符串："token"
	var str string
	if err := json.Unmarshal([]byte(s), &str); err == nil {
		return strings.TrimSpace(str)
	}
	// JSON 对象：{"value":"token"} 或 {"token":"token"}
	var obj map[string]any
	if err := json.Unmarshal([]byte(s), &obj); err == nil {
		for _, k := range []string{"value", "token", "data"} {
			if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// finishWebLogin 用读到的 token 完成登录：校验账号、保存凭据、注入客户端。
func (a *app) finishWebLogin(ctx context.Context, s *webLoginSession, token string) {
	if s.done {
		return
	}
	// 先把 token 注入网页客户端，再据此校验账号信息。
	a.web.setToken(token)
	account, err := a.web.account(ctx)
	if err != nil {
		// token 可能刚写入尚未生效，清空避免污染后续请求，下轮重试。
		a.web.setToken("")
		return
	}
	s.done = true
	s.cancel()

	a.dispatch(func() {
		a.apiKey = token
		a.keyInput = token
		a.keyOK = true
		a.keyStatus = "登录成功"
		a.account = account
		a.loginError = ""
		if a.useKeychain {
			_ = storeKey(token)
		}
		a.convs = nil
		a.activeID = ""
		a.loadSessions()
		a.toast("登录成功，正在同步云端会话")
		a.closeWebLogin()
	})
}

// closeWebLogin 关闭登录窗口并清理会话。
func (a *app) closeWebLogin() {
	s := a.webLogin
	if s == nil {
		return
	}
	s.done = true
	if s.cancel != nil {
		s.cancel()
	}
	a.webLogin = nil
	if s.win != nil {
		s.win.Close()
	}
}
