package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/netproxy"
)

const (
	webBaseURL    = "https://chat.deepseek.com"
	webClientVer  = "2.10.2"
	webBundleID   = "com.deepseek.chat"
	webPlatform   = "web"
	webUserAgent  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	completionAPI = "/api/v0/chat/completion"
)

// webEnvelope 是网页端统一响应外壳：外层 code，内层 data.biz_code。
type webEnvelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		BizCode int             `json:"biz_code"`
		BizMsg  string          `json:"biz_msg"`
		BizData json.RawMessage `json:"biz_data"`
	} `json:"data"`
	Toast *struct {
		Content string `json:"content"`
	} `json:"toast"`
}

func (e webEnvelope) err() error {
	msg := e.Msg
	if msg == "" && e.Toast != nil {
		msg = e.Toast.Content
	}
	if e.Code != 0 {
		return fmt.Errorf("请求失败（%d）：%s", e.Code, msg)
	}
	if e.Data.BizCode != 0 {
		return fmt.Errorf("请求失败（%d）：%s", e.Data.BizCode, e.Data.BizMsg)
	}
	return nil
}

// webSession 是会话列表中的一条记录。
type webSession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	UpdatedAt int64  `json:"updated_at"`
	Pinned    bool   `json:"pinned"`
	ModelType string `json:"model_type"`
	TitleType string `json:"title_type"`
}

// webMessage 是历史消息中的一条记录。
type webMessage struct {
	MessageID       string          `json:"message_id"`
	ParentID        *string         `json:"parent_id"`
	Role            string          `json:"role"`
	Status          string          `json:"status"`
	ThinkingEnabled bool            `json:"thinking_enabled"`
	SearchEnabled   bool            `json:"search_enabled"`
	InsertedAt      int64           `json:"inserted_at"`
	Fragments       []webFragment   `json:"fragments"`
	Files           json.RawMessage `json:"ref_file_ids"`
}

type webFragment struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

// webClient 通过网页协议访问用户自己的账号数据。
type webClient struct {
	mu      sync.RWMutex
	token   string
	hc      *http.Client
	pow     *powSolver
	refresh func(context.Context) error // 令牌过期时自动续期
}

func newWebClient(token string) *webClient {
	jar, _ := cookiejar.New(nil)
	return &webClient{
		token: token,
		hc:    &http.Client{Transport: netproxy.Transport(), Jar: jar},
		pow:   &powSolver{},
	}
}

func (c *webClient) setToken(t string) {
	c.mu.Lock()
	c.token = t
	c.mu.Unlock()
}

func (c *webClient) getToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// warmup 访问首页取得 WAF Cookie，登录与请求前各做一次。
func (c *webClient) warmup(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, webBaseURL+"/", nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", webUserAgent)
	resp, err := c.hc.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

func (c *webClient) headers(referer string) http.Header {
	h := http.Header{}
	h.Set("User-Agent", webUserAgent)
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	h.Set("Origin", webBaseURL)
	h.Set("Referer", referer)
	h.Set("Content-Type", "application/json")
	h.Set("x-client-bundle-id", webBundleID)
	h.Set("x-client-platform", webPlatform)
	h.Set("x-client-version", webClientVer)
	h.Set("x-client-locale", "zh_CN")
	h.Set("x-client-timezone-offset", "-480")
	if t := c.getToken(); t != "" {
		h.Set("Authorization", "Bearer "+t)
	}
	return h
}

func (c *webClient) request(ctx context.Context, method, path string, query url.Values, body any, referer string) (webEnvelope, error) {
	var env webEnvelope
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return env, err
		}
		payload = bytes.NewReader(b)
	}
	u := webBaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, payload)
	if err != nil {
		return env, err
	}
	req.Header = c.headers(referer)
	resp, err := c.hc.Do(req)
	if err != nil {
		return env, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && c.refresh != nil {
		_ = resp.Body.Close()
		if err := c.refresh(ctx); err == nil {
			return c.request(ctx, method, path, query, body, referer)
		}
	}
	if resp.StatusCode == http.StatusAccepted && resp.Header.Get("x-amzn-waf-action") != "" {
		return env, errors.New("请求被人机验证拦截，请在浏览器完成验证后重试")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return env, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return env, fmt.Errorf("HTTP %d：%s", resp.StatusCode, string(data[:min(len(data), 160)]))
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return env, fmt.Errorf("响应解析失败：%w", err)
	}
	return env, env.err()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------- 原生登录 ----------

// webCredentials 是本机保存的登录凭据，仅在令牌过期时用于自动续期。
type webCredentials struct {
	Email    string `json:"email"`
	Mobile   string `json:"mobile"`
	AreaCode string `json:"area_code"`
	Password string `json:"password"`
}

const webCredentialKey = "deepseek-web-credentials"

func storeWebCredentials(c webCredentials) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return mygo.Secrets.Set(webCredentialKey, b)
}

func loadWebCredentials() (webCredentials, error) {
	var c webCredentials
	b, err := mygo.Secrets.Get(webCredentialKey)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	return c, nil
}

func clearWebCredentials() error {
	return mygo.Secrets.Delete(webCredentialKey)
}

// webLogin 用网页端的登录协议换取访问令牌，不依赖 WebView。
type webLogin struct {
	Email    string
	Mobile   string
	AreaCode string
	Password string
}

func (c *webClient) login(ctx context.Context, in webLogin) (string, *webAccount, error) {
	c.warmup(ctx)
	var deviceID [16]byte
	_, _ = rand.Read(deviceID[:])
	body := map[string]any{
		"password":  in.Password,
		"device_id": hex.EncodeToString(deviceID[:]),
		"os":        "web",
		"email":     in.Email,
		"mobile":    in.Mobile,
		"area_code": in.AreaCode,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webBaseURL+"/api/v0/users/login", bytes.NewReader(mustJSON(body)))
	if err != nil {
		return "", nil, err
	}
	h := c.headers(webBaseURL + "/")
	h.Del("Authorization")
	req.Header = h
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", nil, err
	}
	if resp.StatusCode == http.StatusAccepted && resp.Header.Get("x-amzn-waf-action") != "" {
		return "", nil, errors.New("登录被人机验证拦截，请稍后重试")
	}
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("登录失败（HTTP %d）", resp.StatusCode)
	}
	var env webEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return "", nil, fmt.Errorf("登录响应解析失败：%w", err)
	}
	if err := env.err(); err != nil {
		return "", nil, err
	}
	var d struct {
		User struct {
			Token string `json:"token"`
		} `json:"user"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return "", nil, err
	}
	if d.User.Token == "" {
		return "", nil, errors.New("登录成功但未返回访问令牌")
	}
	c.setToken(d.User.Token)
	var a webAccount
	_ = json.Unmarshal(env.Data.BizData, &a)
	return d.User.Token, &a, nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// ---------- 账户 ----------

type webAccount struct {
	ID     string `json:"id"`
	Email  string `json:"email"`
	Mobile string `json:"mobile"`
}

func (c *webClient) account(ctx context.Context) (*webAccount, error) {
	env, err := c.request(ctx, http.MethodGet, "/api/v0/users", nil, nil, webBaseURL+"/")
	if err != nil {
		return nil, err
	}
	var a webAccount
	if err := json.Unmarshal(env.Data.BizData, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// ---------- 会话 ----------

func (c *webClient) createSession(ctx context.Context) (*webSession, error) {
	env, err := c.request(ctx, http.MethodPost, "/api/v0/chat_session/create", nil, map[string]any{}, webBaseURL+"/")
	if err != nil {
		return nil, err
	}
	var d struct {
		ChatSession webSession `json:"chat_session"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return nil, err
	}
	return &d.ChatSession, nil
}

func (c *webClient) fetchSessions(ctx context.Context, updatedAt int64, pinned bool, count int, newer bool) ([]webSession, bool, error) {
	if count <= 0 {
		count = 40
	}
	q := url.Values{}
	prefix := "lte_cursor"
	if newer {
		prefix = "gte_cursor"
	}
	q.Set(prefix+".pinned", strconv.FormatBool(pinned))
	q.Set(prefix+".updated_at", strconv.FormatInt(updatedAt, 10))
	q.Set("count", strconv.Itoa(count))
	env, err := c.request(ctx, http.MethodGet, "/api/v0/chat_session/fetch_page", q, nil, webBaseURL+"/")
	if err != nil {
		return nil, false, err
	}
	var d struct {
		HasMore      bool         `json:"has_more"`
		ChatSessions []webSession `json:"chat_sessions"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return nil, false, err
	}
	return d.ChatSessions, d.HasMore, nil
}

func (c *webClient) historyMessages(ctx context.Context, sessionID string) ([]webMessage, *webSession, error) {
	q := url.Values{"chat_session_id": {sessionID}, "cache_version": {""}, "cache_reset_at": {""}}
	env, err := c.request(ctx, http.MethodGet, "/api/v0/chat/history_messages", q, nil, webBaseURL+"/a/chat/s/"+sessionID)
	if err != nil {
		return nil, nil, err
	}
	var d struct {
		Messages []webMessage `json:"chat_messages"`
		Session  webSession   `json:"chat_session"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return nil, nil, err
	}
	return d.Messages, &d.Session, nil
}

func (c *webClient) renameSession(ctx context.Context, id, title string) error {
	_, err := c.request(ctx, http.MethodPost, "/api/v0/chat_session/update_title", nil,
		map[string]any{"chat_session_id": id, "title": title}, webBaseURL+"/a/chat/s/"+id)
	return err
}

func (c *webClient) deleteSessions(ctx context.Context, ids []string) error {
	_, err := c.request(ctx, http.MethodPost, "/api/v0/chat_session/delete", nil,
		map[string]any{"chat_session_ids": ids}, webBaseURL+"/")
	return err
}

func (c *webClient) pinSessions(ctx context.Context, ids []string, pinned bool) error {
	_, err := c.request(ctx, http.MethodPost, "/api/v0/chat_session/batch_update_pinned", nil,
		map[string]any{"chat_session_ids": ids, "pinned": pinned}, webBaseURL+"/")
	return err
}

func (c *webClient) stopStream(ctx context.Context, sessionID, messageID string) error {
	_, err := c.request(ctx, http.MethodPost, "/api/v0/chat/stop_stream", nil,
		map[string]any{"chat_session_id": sessionID, "message_id": messageID}, webBaseURL+"/a/chat/s/"+sessionID)
	return err
}

// ---------- 对话流 ----------

func (c *webClient) getPowResponse(ctx context.Context, targetPath string) (string, error) {
	env, err := c.request(ctx, http.MethodPost, "/api/v0/chat/create_pow_challenge", nil,
		map[string]string{"target_path": targetPath}, webBaseURL+"/")
	if err != nil {
		return "", err
	}
	var d struct {
		Challenge powChallenge `json:"challenge"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return "", err
	}
	if d.Challenge.Challenge == "" {
		return "", errors.New("服务端未返回工作量证明挑战")
	}
	return c.pow.solve(d.Challenge, targetPath)
}

func (c *webClient) Stream(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error) {
	if c.getToken() == "" {
		return nil, &APIError{Code: "no_key", Message: "尚未登录 DeepSeek 账号"}
	}
	if req.SessionID == "" {
		return nil, errors.New("缺少会话 ID")
	}
	pow, err := c.getPowResponse(ctx, completionAPI)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"chat_session_id":   req.SessionID,
		"parent_message_id": nil,
		"prompt":            req.Content,
		"ref_file_ids":      []string{},
		"thinking_enabled":  req.Thinking,
		"search_enabled":    req.WebSearch,
		"model_type":        req.ModelType,
	}
	if body["model_type"] == "" {
		body["model_type"] = "default"
	}
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, webBaseURL+completionAPI, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header = c.headers(webBaseURL + "/a/chat/s/" + req.SessionID)
	httpReq.Header.Set("x-ds-pow-response", pow)
	httpReq.Header.Set("Accept", "text/event-stream")
	resp, err := c.hc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted && resp.Header.Get("x-amzn-waf-action") != "" {
		return nil, errors.New("请求被人机验证拦截，请稍后重试或在浏览器完成验证")
	}
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d：%s", resp.StatusCode, string(data))
	}

	res := &ChatResult{FinishReason: "stop"}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	phase := "response"
	fragmentType := ""
	emitted := false
	emit := func(d Delta) {
		emitted = true
		if onDelta != nil {
			onDelta(d)
		}
	}
	for sc.Scan() {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, "id:") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			if strings.HasPrefix(line, "{") {
				var e webEnvelope
				if json.Unmarshal([]byte(line), &e) == nil && e.Code >= 40000 {
					return res, errors.New(e.Msg)
				}
			}
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == ":" || data == "[DONE]" {
			continue
		}
		var ev struct {
			P    string          `json:"p"`
			O    string          `json:"o"`
			V    json.RawMessage `json:"v"`
			ID   string          `json:"message_id"`
			Code int             `json:"code"`
			Msg  string          `json:"msg"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}
		if ev.ID != "" {
			res.MessageID = ev.ID
		}
		if ev.Code >= 40000 {
			return res, fmt.Errorf("%s", ev.Msg)
		}
		var text string
		_ = json.Unmarshal(ev.V, &text)
		switch {
		case strings.HasSuffix(ev.P, "/fragments/-1") && len(ev.V) > 0 && ev.V[0] == '[':
			var frags []struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(ev.V, &frags) == nil && len(frags) > 0 {
				fragmentType = frags[len(frags)-1].Type
			}
		case strings.HasSuffix(ev.P, "/fragments/-1/content"):
			if text == "" {
				continue
			}
			if fragmentType == "THINK" {
				res.Reasoning += text
				emit(Delta{Reasoning: text})
			} else {
				res.Content += text
				emit(Delta{Content: text})
			}
		case ev.P == "response/thinking_content":
			if text != "" {
				res.Reasoning += text
				emit(Delta{Reasoning: text})
			}
			phase = "thinking"
		case ev.P == "response/content":
			if text != "" {
				res.Content += text
				emit(Delta{Content: text})
			}
			phase = "response"
		case ev.P == "response/status":
			if text == "FINISHED" || text == "STOP" {
				res.FinishReason = strings.ToLower(text)
			}
		case ev.P == "" && text != "":
			if fragmentType == "THINK" || phase == "thinking" {
				res.Reasoning += text
				emit(Delta{Reasoning: text})
			} else {
				res.Content += text
				emit(Delta{Content: text})
			}
		}
	}
	if err := sc.Err(); err != nil {
		if emitted {
			return res, &partialStreamError{err}
		}
		return nil, err
	}
	return res, nil
}

func (c *webClient) Balance(ctx context.Context) (*BalanceInfo, error) {
	return &BalanceInfo{IsAvailable: true}, nil
}

func (c *webClient) Models(ctx context.Context) ([]ModelInfo, error) {
	return []ModelInfo{
		{ID: "default", Name: "深度思考", ContextWindow: 1000000, Effort: &ModelEffort{SupportedLevels: []string{"low", "high", "max"}, DefaultLevel: "high"}},
		{ID: "vision", Name: "视觉理解", ContextWindow: 1000000},
		{ID: "expert", Name: "专家模式", ContextWindow: 1000000},
	}, nil
}

// 确保 webClient 始终满足 ChatBackend 接口。
var _ ChatBackend = (*webClient)(nil)
