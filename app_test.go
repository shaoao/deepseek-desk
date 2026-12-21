package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSendAndStream(t *testing.T) {
	b := &fakeBackend{streamFn: func(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error) {
		onDelta(Delta{Reasoning: "先分析一下。"})
		onDelta(Delta{Event: &ServerToolEvent{Type: "call_started", Call: &wireCall{Action: ServerToolAction{Type: "search", Queries: []string{"DeepSeek API"}}}}})
		onDelta(Delta{Content: "答案是 "})
		onDelta(Delta{Event: &ServerToolEvent{Type: "call_completed", Call: &wireCall{
			Action:  ServerToolAction{Type: "search"},
			Sources: []wireSource{{Title: "官方文档", URL: "https://api-docs.deepseek.com", Snippet: "摘要", SiteName: "deepseek.com"}},
		}}})
		onDelta(Delta{Content: "42。"})
		return &ChatResult{
			Content: "答案是 42。", Reasoning: "先分析一下。", FinishReason: "stop",
			Usage:           &Usage{PromptTokens: 12, CompletionTokens: 30, TotalTokens: 42},
			ServerToolCalls: []byte(`[{"index":0}]`),
			Annotations:     []byte(`[{"type":"url_citation"}]`),
			Queries:         []string{"DeepSeek API"},
			Sources:         []Source{{Title: "另一个来源", URL: "https://example.com"}},
		}, nil
	}}
	a := newApp(nil, "", b, "sk-test")
	a.settings.SystemPrompt = "请用中文回答"
	a.settings.Thinking = true
	a.settings.WebSearch = true
	a.resetDraft()
	a.send("  一加一等于几？  ")

	waitFor(t, "流式生成结束", func() bool { return len(a.runs) == 0 })
	conv := a.activeConv()
	if conv == nil || len(conv.Messages) != 2 {
		t.Fatalf("消息数: %+v", conv)
	}
	user, assistant := conv.Messages[0], conv.Messages[1]
	if user.Content != "一加一等于几？" || conv.Title != "一加一等于几？" {
		t.Fatalf("用户消息/标题: %q %q", user.Content, conv.Title)
	}
	if assistant.Content != "答案是 42。" || assistant.Reasoning != "先分析一下。" {
		t.Fatalf("助手内容: %+v", assistant)
	}
	if assistant.ThinkingMs < 0 || assistant.Usage == nil || assistant.Usage.TotalTokens != 42 {
		t.Fatalf("usage: %+v", assistant.Usage)
	}
	if len(assistant.Sources) != 2 || assistant.Sources[0].Title != "官方文档" || assistant.Sources[1].Title != "另一个来源" {
		t.Fatalf("来源: %+v", assistant.Sources)
	}
	if len(assistant.SearchQueries) != 1 || assistant.SearchQueries[0] != "DeepSeek API" {
		t.Fatalf("搜索词: %+v", assistant.SearchQueries)
	}
	if assistant.Error != "" || assistant.Stopped {
		t.Fatalf("不应有错误: %+v", assistant)
	}
	req := b.request()
	if req.Model != "deepseek-flash" || !req.Thinking || !req.WebSearch || req.Effort != "high" {
		t.Fatalf("请求参数: %+v", req)
	}
	if len(req.Messages) != 2 || req.Messages[0].Role != roleSystem || req.Messages[0].Content != "请用中文回答" {
		t.Fatalf("请求上下文: %+v", req.Messages)
	}
	if req.Messages[1].Role != roleUser || req.Messages[1].Content != "一加一等于几？" {
		t.Fatalf("用户上下文: %+v", req.Messages[1])
	}
}

func TestBuildHistoryReasoningRule(t *testing.T) {
	now := time.Now()
	conv := &Conversation{Messages: []*Message{
		{ID: "u1", Role: roleUser, Content: "问题", CreatedAt: now},
		{ID: "a1", Role: roleAssistant, Content: "回答", Reasoning: "推理过程", ServerToolCalls: []byte(`[{"index":0}]`), CreatedAt: now},
		{ID: "u2", Role: roleUser, Content: "追问", CreatedAt: now},
	}}
	a := newApp(nil, "", &fakeBackend{}, "")
	withSearch := a.buildHistory(conv, len(conv.Messages), true)
	if len(withSearch) != 3 || withSearch[1].ReasoningContent != "推理过程" {
		t.Fatalf("联网搜索时应回传 reasoning_content: %+v", withSearch)
	}
	withoutSearch := a.buildHistory(conv, len(conv.Messages), false)
	if len(withoutSearch) != 3 || withoutSearch[1].ReasoningContent != "" {
		t.Fatalf("非联网搜索不应回传 reasoning_content: %+v", withoutSearch)
	}
	// 失败的空回复不进入上下文
	conv.Messages[1].Content = ""
	conv.Messages[1].Error = "失败"
	if got := a.buildHistory(conv, len(conv.Messages), false); len(got) != 2 {
		t.Fatalf("失败回复应跳过: %+v", got)
	}
}

func TestStopCancelsRun(t *testing.T) {
	a := newApp(nil, "", &fakeBackend{}, "")
	conv := a.ensureConv()
	ctx, cancel := context.WithCancel(context.Background())
	a.runs[conv.ID] = &runState{convID: conv.ID, msgID: "m1", cancel: cancel, startedAt: time.Now()}
	a.stop()
	if ctx.Err() != context.Canceled {
		t.Fatalf("stop 未取消运行: %v", ctx.Err())
	}
	if len(a.runs) != 1 {
		t.Fatal("stop 只取消上下文，运行时状态由生成协程清理")
	}
}

func TestStreamError(t *testing.T) {
	b := &fakeBackend{streamFn: func(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error) {
		onDelta(Delta{Content: "部分"})
		return nil, &APIError{Status: 401, Message: "invalid key"}
	}}
	a := newApp(nil, "", b, "bad")
	a.send("你好")
	if len(a.runs) != 0 {
		t.Fatal("无窗口模式下流式请求应同步结束")
	}
	msg := a.activeConv().Messages[1]
	if !strings.Contains(msg.Error, "API Key") || msg.Content != "部分" {
		t.Fatalf("错误状态: %+v", msg)
	}
	// 有部分内容的回复保留上下文；完全失败的空回复才会跳过
	if got := a.buildHistory(a.activeConv(), len(a.activeConv().Messages), false); len(got) != 2 {
		t.Fatalf("部分回复应保留: %+v", got)
	}
}

func TestRegenerate(t *testing.T) {
	n := 0
	b := &fakeBackend{streamFn: func(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error) {
		n++
		return &ChatResult{Content: "第" + string(rune('0'+n)) + "次", FinishReason: "stop"}, nil
	}}
	a := newApp(nil, "", b, "")
	a.send("问题")
	waitFor(t, "第一次生成", func() bool { return len(a.runs) == 0 })
	assistant := a.activeConv().Messages[1]
	if assistant.Content != "第1次" {
		t.Fatalf("首次回复: %q", assistant.Content)
	}
	a.regenerate(assistant.ID)
	waitFor(t, "重新生成", func() bool { return len(a.runs) == 0 && len(a.activeConv().Messages) == 2 })
	if got := a.activeConv().Messages[1].Content; got != "第2次" {
		t.Fatalf("重新生成结果: %q", got)
	}
}

func TestDeleteConversationAndNew(t *testing.T) {
	a := newApp(nil, "", &fakeBackend{}, "")
	a.send("问题一")
	waitFor(t, "生成结束", func() bool { return len(a.runs) == 0 })
	id := a.activeID
	if len(a.convs) != 1 {
		t.Fatalf("会话数: %d", len(a.convs))
	}
	a.deleteConversation(nil, id)
	if len(a.convs) != 0 || a.activeID != "" {
		t.Fatalf("删除后: %d %q", len(a.convs), a.activeID)
	}
	a.newConversation()
	if a.activeID != "" || !a.focusComposer {
		t.Fatalf("新对话状态: %+v", a)
	}
}

func TestValidateKeyFlow(t *testing.T) {
	b := &fakeBackend{balance: &BalanceInfo{IsAvailable: true, Infos: []BalanceEntry{{Currency: "CNY", Total: "88.00"}}}}
	a := newApp(nil, "", b, "")
	a.keyInput = "  sk-new-key  "
	a.validateKey()
	waitFor(t, "验证完成", func() bool { return !a.keyChecking })
	if !a.keyOK || a.apiKey != "sk-new-key" || !strings.Contains(a.keyStatus, "88.00") {
		t.Fatalf("验证结果: ok=%v key=%q status=%q", a.keyOK, a.apiKey, a.keyStatus)
	}
	if a.modelsLoaded != true || len(a.models) == 0 {
		t.Fatalf("模型列表: %+v", a.models)
	}
}
