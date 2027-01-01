package model

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestTurnTokenCountsFallsBackWithoutServerUsage(t *testing.T) {
	user := &Message{Role: RoleUser, Fragments: []Fragment{{Type: FragRequest, Content: "请解释一下内容渲染器的缓存策略"}}}
	asst := &Message{Role: RoleAssistant, Status: StatusOK, Fragments: []Fragment{{Type: FragResponse, Content: "使用有上限的 LRU 缓存，离屏释放位图。"}}}
	in, out := TurnTokenCounts(asst, user)
	if in <= 0 || out <= 0 {
		t.Fatalf("fallback counts must be positive: in=%d out=%d", in, out)
	}
	tokens, cost, details := LocalTurnTotals(in, out, time.Date(2026, 12, 22, 14, 0, 0, 0, time.Local))
	if tokens != in+out {
		t.Fatalf("total tokens = %d, want %d", tokens, in+out)
	}
	if cost <= 0 || len(details) != 2 {
		t.Fatalf("local totals should include cost and two sections: cost=%v details=%d", cost, len(details))
	}
	want := float64(in)*2.0/1e6 + float64(out)*8.0/1e6
	if math.Abs(cost-want) > 1e-12 {
		t.Fatalf("cost = %v, want %v", cost, want)
	}
}

func TestTurnTokenCountsPrefersServerNumbers(t *testing.T) {
	user := &Message{Role: RoleUser, Fragments: []Fragment{{Type: FragRequest, Content: "x"}}, AccumulatedTokenUsage: 1200}
	asst := &Message{Role: RoleAssistant, Status: StatusOK, Fragments: []Fragment{{Type: FragResponse, Content: "y"}}, AccumulatedTokenUsage: 345}
	in, out := TurnTokenCounts(asst, user)
	if in != 1200 || out != 345 {
		t.Fatalf("counts = %d/%d, want 1200/345", in, out)
	}
}

func TestUsageSummaryAndLocalTotalsAgree(t *testing.T) {
	u := &UsageBreakdown{Sections: []UsageSection{{
		Title: "本轮",
		Items: []UsageItem{
			{Quantity: "1,200 tokens", Cost: "0.0024 元"},
			{Quantity: "345 tokens", Cost: "0.00276 元"},
		},
	}}}
	tokens, _, _ := UsageSummary(u)
	if tokens != 1545 {
		t.Fatalf("UsageSummary tokens = %d, want 1545", tokens)
	}
}

func TestRendererPromptBlocksRemainHidden(t *testing.T) {
	msg := "用户正文" + RendererPromptBlock(DefaultRendererPrompt) + "结尾"
	if !HasRendererPrompt(msg) {
		t.Fatalf("HasRendererPrompt = false")
	}
	if got := StripToneBlocks(msg); got != "用户正文结尾" {
		t.Fatalf("StripToneBlocks = %q", got)
	}
}

func TestRendererPromptV10StrictJSONAndCards(t *testing.T) {
	if RendererPromptMarker != "【内容渲染协议 v10】" {
		t.Fatalf("marker = %q, want v10", RendererPromptMarker)
	}
	p := DefaultRendererPrompt
	for _, want := range []string{
		RendererPromptMarker, "均衡覆盖", "雨露均沾", " card html", "可调参数", "自定义交互",
		"绝不能用 json、text、html、weather、quiz 等语言名或裸围栏代替",
		"字符串值内严禁直接换行", "属性统一改用单引号", "输出前强制自查",
		"正确转义示例", "class='wrap'",
		"Apple 设计美学", "tabular-nums", "prefers-reduced-motion", "禁止粗黑边框",
		"禁止任何水平或垂直滚动条", "overflow-y:auto/scroll", "不要用 100vh",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
	old := "用户正文" + RendererPromptBlock("【内容渲染协议 v8】旧协议") + "结尾"
	if strings.Contains(ExtractRendererBlocks(old), RendererPromptMarker) {
		t.Fatal("old v8 conversation should not match v9 marker")
	}
	promptBlock := RendererPromptBlock(p)
	if !strings.Contains(promptBlock, "```card") {
		t.Fatal("prompt should include a card fence example")
	}
}
