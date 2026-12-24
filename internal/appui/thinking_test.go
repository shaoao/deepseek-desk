package appui

import (
	"strings"
	"testing"

	"deepmac/internal/model"
)

func TestThinkingHelpers(t *testing.T) {
	if got := stripCitationRefs("结论[reference:0]见下[reference:12]。"); got != "结论见下。" {
		t.Fatalf("stripCitationRefs = %q", got)
	}
	if got := stripCitationRefs("无引用"); got != "无引用" {
		t.Fatalf("plain = %q", got)
	}
	if got := searchLabel(model.Fragment{Type: "TOOL_SEARCH", Content: "Found 9 web pages"}); got != "搜索到 9 个网页" {
		t.Fatalf("english label = %q", got)
	}
	if got := searchLabel(model.Fragment{Type: "TOOL_SEARCH", Content: "搜索到 17 个网页"}); got != "搜索到 17 个网页" {
		t.Fatalf("chinese label = %q", got)
	}
	f := model.Fragment{Type: "TOOL_SEARCH", Results: []model.SearchResult{{URL: "https://a.test"}, {URL: "https://b.test"}}}
	if got := searchLabel(f); got != "搜索到 2 个网页" {
		t.Fatalf("count label = %q", got)
	}
	if got := searchLabel(model.Fragment{Type: "TOOL_SEARCH", Status: "WIP"}); got != "正在搜索…" {
		t.Fatalf("wip label = %q", got)
	}
	if got := openPagesLabel(5, false); got != "浏览 5 个页面" {
		t.Fatalf("open label = %q", got)
	}
	if got := openPagesLabel(0, true); got != "正在浏览页面…" {
		t.Fatalf("open wip label = %q", got)
	}
	if safeExternalURL("javascript:alert(1)") != "" || safeExternalURL("file:///etc/passwd") != "" {
		t.Fatal("unsafe URL accepted")
	}
	if safeExternalURL("https://example.com/a?b=1") != "https://example.com/a?b=1" {
		t.Fatal("https URL rejected")
	}
}

func TestHasTraceAndSeconds(t *testing.T) {
	m := model.Message{Role: model.RoleAssistant, Fragments: []model.Fragment{
		{Type: model.FragThink, Content: "想", ElapsedSecs: 0.4},
		{Type: "TOOL_SEARCH", Results: []model.SearchResult{{Title: "A"}}},
		{Type: "TOOL_OPEN", Result: &model.SearchResult{Title: "B"}},
		{Type: model.FragThink, Content: "再想", ElapsedSecs: 0.7},
		{Type: model.FragResponse, Content: "答案[reference:0]"},
	}}
	if !hasTrace(m) {
		t.Fatal("expected trace")
	}
	if got := traceSeconds(m.Fragments); got < 1.09 || got > 1.11 {
		t.Fatalf("seconds = %v", got)
	}
	if got := m.Text(); got != "答案[reference:0]" {
		t.Fatalf("text = %q", got)
	}
	if !m.Fragments[1].IsTool() || m.Fragments[4].IsTool() {
		t.Fatal("IsTool mismatch")
	}
	plain := model.Message{Fragments: []model.Fragment{{Type: model.FragResponse, Content: "hi"}}}
	if hasTrace(plain) {
		t.Fatal("plain answer should not have trace")
	}
}

func TestNormalizeThinkMarkdownUnwrapsTextFences(t *testing.T) {
	cases := []string{
		"先想一下。\n```text\n这里是正常思考文字\n第二行\n```\n结论。",
		"开头。\n```\n这里是裸围栏里的文字\n```\n结尾。",
		"开头。\n```text\n未闭合的正常文字\n继续思考",
		"开头。\n```\n未闭合的裸围栏\n继续思考",
	}
	for _, in := range cases {
		got := normalizeThinkMarkdown(in)
		if strings.Contains(got, "```") {
			t.Fatalf("thinking still has fence: %q", got)
		}
		if !strings.Contains(got, "继续思考") && !strings.Contains(got, "这里") {
			t.Fatalf("prose lost: %q", got)
		}
	}
	// Real code fences are kept and auto-closed when streaming leaves them open.
	code := normalizeThinkMarkdown("先看代码：\n```js\nconst a = 1;\n")
	if !strings.Contains(code, "```js") || !strings.HasSuffix(code, "\n```") {
		t.Fatalf("js fence not preserved/closed: %q", code)
	}
}
