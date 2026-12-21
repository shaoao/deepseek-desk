package main

import (
	"bytes"
	"context"
	"errors"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBuildChatBody(t *testing.T) {
	msgs := []ChatMessage{{Role: roleUser, Content: "你好"}}
	thinking := buildChatBody(ChatRequest{
		Model: "deepseek-flash", Messages: msgs, Thinking: true, Effort: "high", WebSearch: true, Temperature: -1,
	})
	if thinking["model"] != "deepseek-flash" {
		t.Fatalf("model: %v", thinking["model"])
	}
	if thinking["stream"] != true {
		t.Fatalf("stream: %v", thinking["stream"])
	}
	opts, ok := thinking["stream_options"].(map[string]any)
	if !ok || opts["include_usage"] != true {
		t.Fatalf("stream_options: %v", thinking["stream_options"])
	}
	th, ok := thinking["thinking"].(map[string]string)
	if !ok || th["type"] != "enabled" {
		t.Fatalf("thinking: %v", thinking["thinking"])
	}
	if thinking["reasoning_effort"] != "high" {
		t.Fatalf("reasoning_effort: %v", thinking["reasoning_effort"])
	}
	if _, exists := thinking["temperature"]; exists {
		t.Fatal("思考模式不应发送 temperature")
	}
	tools, ok := thinking["tools"].([]map[string]string)
	if !ok || len(tools) != 2 || tools[0]["type"] != "deepseek_web_search" || tools[1]["type"] != "deepseek_read_url" {
		t.Fatalf("tools: %v", thinking["tools"])
	}

	plain := buildChatBody(ChatRequest{Model: "deepseek-flash", Messages: msgs, Thinking: false, Temperature: 0.7})
	th2, _ := plain["thinking"].(map[string]string)
	if th2["type"] != "disabled" || plain["temperature"] != 0.7 {
		t.Fatalf("非思考模式: %v", plain)
	}
	if _, exists := plain["reasoning_effort"]; exists {
		t.Fatal("非思考模式不应发送 reasoning_effort")
	}
	if _, exists := plain["tools"]; exists {
		t.Fatal("未开启联网搜索不应发送 tools")
	}
}

func sseLine(v any) string {
	b, _ := json.Marshal(v)
	return "data: " + string(b) + "\n\n"
}

func TestDSClientStreamParsing(t *testing.T) {
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var body bytes.Buffer
		_, _ = body.ReadFrom(r.Body)
		gotBody = body.String()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, sseLine(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"reasoning_content": "先想想"}, "finish_reason": ""}},
		}))
		_, _ = fmt.Fprint(w, sseLine(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": "你好"}}},
		}))
		_, _ = fmt.Fprint(w, sseLine(map[string]any{
			"choices": []any{map[string]any{
				"delta":             map[string]any{"content": "，世界"},
				"server_tool_event": map[string]any{"type": "call_started", "call": map[string]any{"action": map[string]any{"type": "search", "queries": []string{"Go 并发"}}}},
			}},
		}))
		_, _ = fmt.Fprint(w, sseLine(map[string]any{
			"choices": []any{map[string]any{
				"delta": map[string]any{
					"content":           "",
					"server_tool_calls": []any{map[string]any{"index": 0, "calls": []any{}}},
					"annotations":       []any{},
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 20, "total_tokens": 30},
		}))
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := &dsClient{base: srv.URL, key: func() string { return "sk-test" }, hc: srv.Client()}
	var deltas []Delta
	res, err := c.Stream(context.Background(), ChatRequest{
		Model: "deepseek-flash", Messages: []ChatMessage{{Role: roleUser, Content: "hi"}}, Thinking: true, WebSearch: true,
	}, func(d Delta) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization: %q", gotAuth)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(gotBody), &sent); err != nil || sent["stream"] != true {
		t.Fatalf("请求体: %s, %v", gotBody, err)
	}
	if res.Content != "你好，世界" || res.Reasoning != "先想想" {
		t.Fatalf("内容: %q / %q", res.Content, res.Reasoning)
	}
	if res.FinishReason != "stop" || res.Usage == nil || res.Usage.TotalTokens != 30 {
		t.Fatalf("结束状态: %+v", res)
	}
	if len(deltas) < 4 {
		t.Fatalf("增量数量: %d", len(deltas))
	}
	foundEvent, foundTools, foundUsage := false, false, false
	for _, d := range deltas {
		if d.Event != nil && d.Event.Type == "call_started" {
			foundEvent = true
		}
		if len(d.ServerToolCalls) > 0 {
			foundTools = true
		}
		if d.Usage != nil {
			foundUsage = true
		}
	}
	if !foundEvent || !foundTools || !foundUsage {
		t.Fatalf("缺失增量: event=%v tools=%v usage=%v", foundEvent, foundTools, foundUsage)
	}
}

func TestDSClientRetries429(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
			return
		}
		_, _ = fmt.Fprint(w, sseLine(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": "恢复"}, "finish_reason": "stop"}},
		}))
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	c := &dsClient{base: srv.URL, key: func() string { return "sk" }, hc: srv.Client()}
	start := time.Now()
	res, err := c.Stream(context.Background(), ChatRequest{Model: "deepseek-flash"}, nil)
	if err != nil || res.Content != "恢复" || attempts != 2 {
		t.Fatalf("重试失败: attempts=%d err=%v res=%+v", attempts, err, res)
	}
	if time.Since(start) < 800*time.Millisecond {
		t.Fatal("限流后应退避等待")
	}
}

func TestDSClientNoRetryAfterPartialOutput(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		_, _ = fmt.Fprint(w, sseLine(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": "已输出"}}},
		}))
		// 连接提前中断：强行关闭底层 TCP 连接
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if hj, ok := w.(http.Hijacker); ok {
			conn, _, _ := hj.Hijack()
			if conn != nil {
				_ = conn.Close()
			}
		}
	}))
	defer srv.Close()
	c := &dsClient{base: srv.URL, key: func() string { return "sk" }, hc: srv.Client()}
	_, err := c.Stream(context.Background(), ChatRequest{Model: "deepseek-flash"}, nil)
	if err == nil {
		t.Fatal("预期出现流中断错误")
	}
	var partial *partialStreamError
	if !errors.As(err, &partial) {
		t.Fatalf("应为 partialStreamError: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("部分输出后不应重试，实际请求 %d 次", attempts)
	}
}

func TestDSClientErrorAndBalance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chat/completions":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid api key","type":"authentication_error"}}`))
		case "/user/balance":
			_, _ = w.Write([]byte(`{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"12.34","granted_balance":"0.34","topped_up_balance":"12.00"}]}`))
		case "/models":
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"deepseek-flash","context_window":1000000,"max_output_tokens":384000,"effort":{"supported_levels":["low","high","max"],"default_level":"high"}}]}`))
		}
	}))
	defer srv.Close()
	c := &dsClient{base: srv.URL, key: func() string { return "bad" }, hc: srv.Client()}
	_, err := c.Stream(context.Background(), ChatRequest{Model: "x"}, nil)
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 401 || ae.Code == "" && ae.Message == "" {
		t.Fatalf("错误解析: %v", err)
	}
	if !strings.Contains(friendlyError(err), "API Key") {
		t.Fatalf("友好错误: %q", friendlyError(err))
	}
	b, err := c.Balance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	amount, cur := b.display()
	if amount != "¥12.34" || cur != "CNY" {
		t.Fatalf("余额: %s %s", amount, cur)
	}
	models, err := c.Models(context.Background())
	if err != nil || len(models) != 1 || models[0].ContextWindow != 1000000 {
		t.Fatalf("模型: %+v %v", models, err)
	}
}

func TestDSClientNoKey(t *testing.T) {
	c := &dsClient{base: "http://127.0.0.1:1", key: func() string { return "" }, hc: &http.Client{}}
	_, err := c.Stream(context.Background(), ChatRequest{}, nil)
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != "no_key" {
		t.Fatalf("缺少 key 的错误: %v", err)
	}
}
