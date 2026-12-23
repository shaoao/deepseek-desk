package model

import (
	"strings"
	"testing"
)

func TestMemoryOpsTaskBlockHiddenWhenTrailing(t *testing.T) {
	task := MemoryOpsTaskBlock(true)
	if !strings.HasPrefix(task, MemoryTaskStart) || !strings.HasSuffix(task, MemoryTaskEnd) {
		t.Fatalf("task block markers missing: %q", task)
	}
	if !strings.Contains(task, MemoryOpsStart) || !strings.Contains(task, "--") {
		t.Fatalf("task block should teach the ops format: %q", task)
	}
	for _, want := range []string{"判断原则", "不要因为只是顺口一提", "旅行或出行打算", "不要等用户说“记住”", "只示范判断标准", "即使没有说“记住”"} {
		if !strings.Contains(task, want) {
			t.Fatalf("task block missing key rule %q", want)
		}
	}
	if strings.Contains(task, "东北") {
		t.Fatalf("task block should not hardcode the user's specific example: %q", task)
	}
	prompt := WithTrailingHidden(task, "我明年想去新疆")
	if !strings.HasSuffix(strings.TrimSpace(prompt), MemoryTaskEnd) {
		t.Fatalf("task block is not trailing: %q", prompt)
	}
	if got := StripToneBlocks(prompt); got != "我明年想去新疆" {
		t.Fatalf("StripToneBlocks = %q", got)
	}
	off := MemoryOpsTaskBlock(false)
	if !strings.Contains(off, "自动整理已关闭") || !strings.Contains(task, "自动整理已开启") {
		t.Fatalf("auto mode wording missing")
	}
}

func TestVisibleAssistantTextHidesOpsAndPartialMarker(t *testing.T) {
	full := "新疆很适合秋天去。\n\n" + MemoryOpsStart + "\n" + `{"ops":[{"op":"add","content":"计划明年去新疆"}]}` + "\n" + MemoryOpsEnd
	if got := VisibleAssistantText(full, false); got != "新疆很适合秋天去。" {
		t.Fatalf("visible = %q", got)
	}
	partial := "新疆很适合秋天去。\n\n<!-- deepmac:memops:sta"
	if got := VisibleAssistantText(partial, true); got != "新疆很适合秋天去。" {
		t.Fatalf("live partial marker leaked: %q", got)
	}
	if got := VisibleAssistantText("答案\n<dm-memory>{\"ops\":[]}</dm-memory>", false); got != "答案" {
		t.Fatalf("tag fallback leaked: %q", got)
	}
	fence := "答案\n```memory\n{\"ops\":[]}\n```"
	if got := VisibleAssistantText(fence, false); got != "答案" {
		t.Fatalf("memory fence leaked: %q", got)
	}
	wrapped := "答案\n```\n" + MemoryOpsStart + "\n{\"ops\":[]}\n" + MemoryOpsEnd + "\n```"
	if got := VisibleAssistantText(wrapped, false); got != "答案" {
		t.Fatalf("empty fence left behind markers: %q", got)
	}
	// Ordinary code fences with other languages must stay intact.
	code := "示例：\n```go\nfmt.Println(\"ok\")\n```"
	if got := VisibleAssistantText(code, false); got != code {
		t.Fatalf("normal code fence damaged: %q", got)
	}
}

func TestExtractMemoryOpsPayloadFormats(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"canonical", "正文\n" + MemoryOpsStart + "\n{\"ops\":[]}\n" + MemoryOpsEnd, `{"ops":[]}`},
		{"tag", "正文\n<dm-memory>{\"ops\":[{\"op\":\"add\"}]}</dm-memory>", `{"ops":[{"op":"add"}]}`},
		{"fence", "正文\n```memory\n{\"ops\":[]}\n```", `{"ops":[]}`},
		{"unclosed", "正文\n" + MemoryOpsStart + "\n{\"ops\":[]}", `{"ops":[]}`},
	}
	for _, tc := range cases {
		got, ok := ExtractMemoryOpsPayload(tc.in)
		if !ok || got != tc.want {
			t.Errorf("%s: got %q ok=%v, want %q", tc.name, got, ok, tc.want)
		}
	}
	if _, ok := ExtractMemoryOpsPayload("普通回答，没有记忆块"); ok {
		t.Fatal("ordinary answer should have no payload")
	}
}
