package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/netproxy"
)

const (
	roleSystem    = "system"
	roleUser      = "user"
	roleAssistant = "assistant"
	roleTool      = "tool"

	defaultAPIBase = "https://api.deepseek.com"
)

// APIError 是 DeepSeek API 返回的结构化错误。
type APIError struct {
	Status  int
	Code    string
	Type    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

// partialStreamError 标记已经输出部分内容后发生的错误：不再重试，避免重复输出。
type partialStreamError struct{ err error }

func (e *partialStreamError) Error() string { return e.err.Error() }
func (e *partialStreamError) Unwrap() error { return e.err }

// ChatMessage 是发往 /chat/completions 的消息结构。
type ChatMessage struct {
	Role             string          `json:"role"`
	Content          string          `json:"content"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	ServerToolCalls  json.RawMessage `json:"server_tool_calls,omitempty"`
	Annotations      json.RawMessage `json:"annotations,omitempty"`
}

// ChatRequest 是一次对话补全请求的业务参数。
type ChatRequest struct {
	Model       string
	Messages    []ChatMessage
	Thinking    bool
	Effort      string
	WebSearch   bool
	Temperature float64 // 小于 0 表示不发送

	// 网页协议专用字段
	Content         string
	SessionID       string
	ParentMessageID string
	ModelType       string
}

// ServerToolAction 是服务端 Web 工具的动作参数。
type ServerToolAction struct {
	Type    string   `json:"type"`
	Queries []string `json:"queries,omitempty"`
	URL     string   `json:"url,omitempty"`
}

type ServerToolPage struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	PublishedAt string `json:"published_at"`
}

type wireSource struct {
	Type        string `json:"type"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Snippet     string `json:"snippet"`
	SiteName    string `json:"site_name"`
	SiteIcon    string `json:"site_icon"`
	PublishedAt string `json:"published_at"`
}

func (w wireSource) source() Source {
	return Source{
		Title:       w.Title,
		URL:         w.URL,
		Snippet:     w.Snippet,
		SiteName:    w.SiteName,
		PublishedAt: w.PublishedAt,
	}
}

// wireCall 是服务端工具调用（搜索 / 读取链接）的线上结构。
type wireCall struct {
	Index   int              `json:"index"`
	ID      string           `json:"id"`
	Type    string           `json:"type"`
	Kind    string           `json:"kind"`
	Action  ServerToolAction `json:"action"`
	Status  string           `json:"status"`
	Sources []wireSource     `json:"sources"`
	Page    *ServerToolPage  `json:"page"`
	Error   *struct {
		Code string `json:"code"`
	} `json:"error"`
}

type ServerToolEvent struct {
	Type string    `json:"type"` // step_reasoning_done | call_started | call_completed
	Step int       `json:"step"`
	Call *wireCall `json:"call"`
}

type ServerToolStep struct {
	Index            int        `json:"index"`
	ReasoningContent string     `json:"reasoning_content"`
	Calls            []wireCall `json:"calls"`
}

type Annotation struct {
	Type        string `json:"type"`
	URLCitation struct {
		URL        string `json:"url"`
		Title      string `json:"title"`
		StartIndex int    `json:"start_index"`
		EndIndex   int    `json:"end_index"`
	} `json:"url_citation"`
}

// Delta 是流式响应中的一个增量事件。
type Delta struct {
	Content         string
	Reasoning       string
	Event           *ServerToolEvent
	ServerToolCalls json.RawMessage
	Annotations     json.RawMessage
	FinishReason    string
	Usage           *Usage
}

// ChatResult 是一次流式补全的汇总结果。
type ChatResult struct {
	Content         string
	Reasoning       string
	MessageID       string
	FinishReason    string
	Usage           *Usage
	ServerToolCalls json.RawMessage
	Annotations     json.RawMessage
	Sources         []Source
	Queries         []string
}

type wireChunk struct {
	Choices []struct {
		Delta struct {
			Content          string          `json:"content"`
			ReasoningContent string          `json:"reasoning_content"`
			ServerToolCalls  json.RawMessage `json:"server_tool_calls"`
			Annotations      json.RawMessage `json:"annotations"`
			Title            string          `json:"title"`
		} `json:"delta"`
		FinishReason    string           `json:"finish_reason"`
		ServerToolEvent *ServerToolEvent `json:"server_tool_event"`
	} `json:"choices"`
	Usage *Usage     `json:"usage"`
	Error *wireError `json:"error"`
}

type wireError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// ChatBackend 抽象了与模型服务交互的能力，便于测试时注入假实现。
type ChatBackend interface {
	Stream(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error)
	Balance(ctx context.Context) (*BalanceInfo, error)
	Models(ctx context.Context) ([]ModelInfo, error)
}

// dsClient 是 DeepSeek 官方 API 的客户端。
type dsClient struct {
	base string
	key  func() string
	hc   *http.Client
}

func newDSClient(key func() string) *dsClient {
	return &dsClient{
		base: defaultAPIBase,
		key:  key,
		hc:   &http.Client{Transport: netproxy.Transport()},
	}
}

func (c *dsClient) apiKey() string {
	if c.key == nil {
		return ""
	}
	return strings.TrimSpace(c.key())
}

func buildChatBody(req ChatRequest) map[string]any {
	body := map[string]any{
		"model":          req.Model,
		"messages":       req.Messages,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if req.Thinking {
		body["thinking"] = map[string]string{"type": "enabled"}
		if req.Effort != "" {
			body["reasoning_effort"] = req.Effort
		}
	} else {
		body["thinking"] = map[string]string{"type": "disabled"}
		if req.Temperature >= 0 {
			body["temperature"] = req.Temperature
		}
	}
	if req.WebSearch {
		// DeepSeek 官方服务端 Web 工具：搜索与网页读取都在服务端完成，客户端无需实现工具循环。
		body["tools"] = []map[string]string{
			{"type": "deepseek_web_search", "name": "deepseek_web_search"},
			{"type": "deepseek_read_url", "name": "deepseek_read_url"},
		}
	}
	return body
}

// Stream 发送一次流式补全请求。遇到限流或服务端临时故障且尚未输出内容时会自动重试。
func (c *dsClient) Stream(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error) {
	key := c.apiKey()
	if key == "" {
		return nil, &APIError{Code: "no_key", Message: "尚未登录 DeepSeek 账号，请在「设置 → 账户」中登录。"}
	}
	payload, err := json.Marshal(buildChatBody(req))
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 900 * time.Millisecond):
			}
		}
		res, err := c.doStream(ctx, key, payload, onDelta)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !retryableError(err) {
			return nil, err
		}
	}
	return nil, lastErr
}

func retryableError(err error) bool {
	var partial *partialStreamError
	if errors.As(err, &partial) {
		return false
	}
	var ae *APIError
	if errors.As(err, &ae) {
		switch ae.Status {
		case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		}
		return false
	}
	// 连接建立失败等网络错误可以重试；请求本身的取消不重试。
	return !errors.Is(err, context.Canceled)
}

func (c *dsClient) doStream(ctx context.Context, key string, payload []byte, onDelta func(Delta)) (*ChatResult, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+key)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := c.hc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, parseAPIError(resp.StatusCode, resp.Body)
	}

	res := &ChatResult{}
	emitted := false
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, "id:") || strings.HasPrefix(line, "retry:") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		var chunk wireChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && (chunk.Error.Message != "" || chunk.Error.Code != "") {
			return nil, &APIError{Status: resp.StatusCode, Code: chunk.Error.Code, Type: chunk.Error.Type, Message: chunk.Error.Message}
		}
		if chunk.Usage != nil {
			res.Usage = chunk.Usage
		}
		for _, ch := range chunk.Choices {
			var d Delta
			if ch.Delta.Content != "" {
				d.Content = ch.Delta.Content
				res.Content += ch.Delta.Content
			}
			if ch.Delta.ReasoningContent != "" {
				d.Reasoning = ch.Delta.ReasoningContent
				res.Reasoning += ch.Delta.ReasoningContent
			}
			if ch.ServerToolEvent != nil {
				d.Event = ch.ServerToolEvent
				collectToolEvent(res, ch.ServerToolEvent)
			}
			if isJSONValue(ch.Delta.ServerToolCalls) {
				d.ServerToolCalls = ch.Delta.ServerToolCalls
				res.ServerToolCalls = ch.Delta.ServerToolCalls
			}
			if isJSONValue(ch.Delta.Annotations) {
				d.Annotations = ch.Delta.Annotations
				res.Annotations = ch.Delta.Annotations
			}
			if ch.FinishReason != "" {
				d.FinishReason = ch.FinishReason
				res.FinishReason = ch.FinishReason
			}
			if chunk.Usage != nil {
				d.Usage = chunk.Usage
			}
			if d.Content != "" || d.Reasoning != "" || d.Event != nil || d.ServerToolCalls != nil || d.Annotations != nil || d.FinishReason != "" || d.Usage != nil {
				emitted = true
				if onDelta != nil {
					onDelta(d)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if emitted {
			return res, &partialStreamError{err}
		}
		return nil, err
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	collectFinalTools(res)
	return res, nil
}

func isJSONValue(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null"
}

func addSourceUnique(list *[]Source, src Source) {
	if strings.TrimSpace(src.URL) == "" && strings.TrimSpace(src.Title) == "" {
		return
	}
	for i := range *list {
		if (*list)[i].URL == src.URL && src.URL != "" {
			// 用更完整的信息补全已有条目
			if (*list)[i].Snippet == "" && src.Snippet != "" {
				(*list)[i].Snippet = src.Snippet
			}
			if (*list)[i].SiteName == "" && src.SiteName != "" {
				(*list)[i].SiteName = src.SiteName
			}
			if (*list)[i].Title == "" && src.Title != "" {
				(*list)[i].Title = src.Title
			}
			return
		}
	}
	*list = append(*list, src)
}

func addQueries(list *[]string, queries []string) {
	for _, q := range queries {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		dup := false
		for _, e := range *list {
			if e == q {
				dup = true
				break
			}
		}
		if !dup {
			*list = append(*list, q)
		}
	}
}

func collectToolEvent(res *ChatResult, ev *ServerToolEvent) {
	if ev == nil || ev.Call == nil {
		return
	}
	addQueries(&res.Queries, ev.Call.Action.Queries)
	switch ev.Type {
	case "call_completed":
		for _, s := range ev.Call.Sources {
			addSourceUnique(&res.Sources, s.source())
		}
		if ev.Call.Page != nil && ev.Call.Page.URL != "" {
			addSourceUnique(&res.Sources, Source{URL: ev.Call.Page.URL, Title: ev.Call.Page.Title, PublishedAt: ev.Call.Page.PublishedAt})
		}
	}
}

func collectFinalTools(res *ChatResult) {
	if isJSONValue(res.ServerToolCalls) {
		var steps []ServerToolStep
		if err := json.Unmarshal(res.ServerToolCalls, &steps); err == nil {
			for _, st := range steps {
				for _, call := range st.Calls {
					addQueries(&res.Queries, call.Action.Queries)
					for _, s := range call.Sources {
						addSourceUnique(&res.Sources, s.source())
					}
					if call.Page != nil && call.Page.URL != "" {
						addSourceUnique(&res.Sources, Source{URL: call.Page.URL, Title: call.Page.Title, PublishedAt: call.Page.PublishedAt})
					}
				}
			}
		}
	}
	if isJSONValue(res.Annotations) {
		var anns []Annotation
		if err := json.Unmarshal(res.Annotations, &anns); err == nil {
			for _, a := range anns {
				if a.Type == "url_citation" && a.URLCitation.URL != "" {
					addSourceUnique(&res.Sources, Source{URL: a.URLCitation.URL, Title: a.URLCitation.Title})
				}
			}
		}
	}
}

func parseAPIError(status int, body io.Reader) error {
	data, _ := io.ReadAll(io.LimitReader(body, 64*1024))
	var wrapper struct {
		Error *wireError `json:"error"`
	}
	e := &APIError{Status: status}
	if err := json.Unmarshal(data, &wrapper); err == nil && wrapper.Error != nil {
		e.Code = wrapper.Error.Code
		e.Type = wrapper.Error.Type
		e.Message = wrapper.Error.Message
	}
	if e.Message == "" {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		e.Message = msg
	}
	return e
}

// friendlyError 把底层错误转换为面向用户的中文提示。
func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return ""
	}
	var ae *APIError
	if errors.As(err, &ae) {
		if ae.Code == "no_key" {
			return ae.Message
		}
		lowMsg := strings.ToLower(ae.Message)
		switch ae.Status {
		case 0:
			return ae.Message
		case http.StatusBadRequest:
			if strings.Contains(lowMsg, "content") && (strings.Contains(lowMsg, "risk") || strings.Contains(lowMsg, "filter")) {
				return "内容未通过安全审核，请调整后重试。"
			}
			if ae.Message != "" {
				return "请求参数有误：" + ae.Message
			}
			return "请求参数有误，请检查模型与设置。"
		case http.StatusUnauthorized:
			return "登录状态已失效，请在「设置 → 账户」中重新登录。"
		case http.StatusPaymentRequired:
			return "账户额度不足，请前往 DeepSeek 网页版查看。"
		case http.StatusUnprocessableEntity:
			return "请求内容无法处理：" + ae.Message
		case http.StatusTooManyRequests:
			return "请求过于频繁，请稍候再试。"
		case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return "DeepSeek 服务暂时繁忙，请稍后重试。"
		}
		if ae.Code == "content_filter" || (strings.Contains(lowMsg, "content") && strings.Contains(lowMsg, "risk")) {
			return "内容未通过安全审核，请调整后重试。"
		}
		if ae.Message != "" {
			return "请求失败：" + ae.Message
		}
		return fmt.Sprintf("请求失败（HTTP %d）", ae.Status)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "请求超时，请检查网络后重试。"
	}
	return "网络连接失败，请检查网络或代理设置后重试。"
}

// ---------- 账户余额与模型列表 ----------

type BalanceEntry struct {
	Currency string `json:"currency"`
	Total    string `json:"total_balance"`
	Granted  string `json:"granted_balance"`
	ToppedUp string `json:"topped_up_balance"`
}

type BalanceInfo struct {
	IsAvailable bool           `json:"is_available"`
	Infos       []BalanceEntry `json:"balance_infos"`
}

// display 返回展示用金额与币种，例如 "¥12.34"、"CNY"。
func (b *BalanceInfo) display() (amount, currency string) {
	if b == nil || len(b.Infos) == 0 {
		return "", ""
	}
	entry := b.Infos[0]
	for _, e := range b.Infos {
		if e.Currency == "CNY" {
			entry = e
			break
		}
	}
	symbol := "$"
	if entry.Currency == "CNY" {
		symbol = "¥"
	}
	return symbol + entry.Total, entry.Currency
}

func (c *dsClient) getJSON(ctx context.Context, path string, out any) error {
	key := c.apiKey()
	if key == "" {
		return &APIError{Code: "no_key", Message: "尚未登录 DeepSeek 账号"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return parseAPIError(resp.StatusCode, resp.Body)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(out)
}

func (c *dsClient) Balance(ctx context.Context) (*BalanceInfo, error) {
	var b BalanceInfo
	if err := c.getJSON(ctx, "/user/balance", &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func (c *dsClient) Models(ctx context.Context) ([]ModelInfo, error) {
	var wrapper struct {
		Data []ModelInfo `json:"data"`
	}
	if err := c.getJSON(ctx, "/models", &wrapper); err != nil {
		return nil, err
	}
	if len(wrapper.Data) == 0 {
		return nil, &APIError{Message: "服务端未返回可用模型"}
	}
	return wrapper.Data, nil
}
