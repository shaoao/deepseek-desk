package model

import "testing"

func TestAnswerLooksTruncated(t *testing.T) {
	cut := "```js\nfor (let i = 0; i < n; i++) {\n  fireCol[i3 + 2] = Math.max(0, 0"
	if !AnswerLooksTruncated(cut) {
		t.Fatal("cut-off code answer should look truncated")
	}
	if !AnswerLooksTruncated("```go\nfunc main() {") {
		t.Fatal("unclosed fence should look truncated")
	}
	if !AnswerLooksTruncated("结果是 x =") {
		t.Fatal("dangling operator should look truncated")
	}
	normal := []string{
		"",
		"这是一个完整的回答。",
		"```js\nconst a = 1;\n```",
		"使用 C++ 也可以实现。",
		"步骤如下：\n1. 打开设置\n2. 保存",
		"函数调用 `Math.max(0, 1)` 已经结束。",
	}
	for _, s := range normal {
		if AnswerLooksTruncated(s) {
			t.Fatalf("normal answer flagged truncated: %q", s)
		}
	}
}

func TestNeedsContinue(t *testing.T) {
	asst := func(m Message) Message { m.Role = RoleAssistant; return m }
	if !asst(Message{Status: StatusStopped}).NeedsContinue() {
		t.Fatal("stopped answer needs continue")
	}
	if !asst(Message{Status: StatusOK, FinishReason: "length"}).NeedsContinue() {
		t.Fatal("length finish reason needs continue")
	}
	if !asst(Message{Status: StatusOK, Issue: "服务器繁忙，请稍后再试"}).NeedsContinue() {
		t.Fatal("server hint needs continue")
	}
	if !asst(Message{Status: StatusOK, Fragments: []Fragment{{Type: FragResponse, Content: "```js\nMath.max(0, 0"}}}).NeedsContinue() {
		t.Fatal("truncated cached answer needs continue")
	}
	if asst(Message{Status: StatusOK, FinishReason: "stop", Fragments: []Fragment{{Type: FragResponse, Content: "完整回答。"}}}).NeedsContinue() {
		t.Fatal("finished answer should not need continue")
	}
	if (Message{Role: RoleUser, Status: StatusStopped}).NeedsContinue() {
		t.Fatal("user message never needs continue")
	}
	if FinishReasonIncomplete("stop") || FinishReasonIncomplete("") {
		t.Fatal("stop is a complete reason")
	}
	if !FinishReasonIncomplete("insufficient_system_resource") {
		t.Fatal("server busy is incomplete")
	}
}

func TestAnswerLooksTruncatedIgnoresNestedFenceMarkers(t *testing.T) {
	// A four-backtick fence may contain lone triple-backtick lines as code:
	// counting them toward fence parity flagged complete answers as cut off.
	nested := "````markdown\n```\nhello\n````"
	if AnswerLooksTruncated(nested) {
		t.Fatal("complete answer with nested fence markers flagged truncated")
	}
	// A Chinese line ending in an open parenthesis is prose, not a cut call.
	if AnswerLooksTruncated("调用示例见 foo(") {
		t.Fatal("Chinese prose line flagged truncated")
	}
	if !AnswerLooksTruncated("```js\nconst a = 1") {
		t.Fatal("really unclosed fence must still be detected")
	}
}

func TestCompletedAnswerIsTrustedOverTextHeuristics(t *testing.T) {
	m := Message{
		Role:         RoleAssistant,
		Status:       StatusOK,
		Completed:    true,
		Fragments:    []Fragment{{Type: FragResponse, Content: "```go\nfunc f("}},
		FinishReason: "",
	}
	if m.NeedsContinue() {
		t.Fatal("cleanly completed answer must not be guessed truncated")
	}
	// A server-reported incomplete reason still wins over Completed.
	m.FinishReason = "length"
	if !m.NeedsContinue() {
		t.Fatal("explicit incomplete finish reason must still need continue")
	}
}
