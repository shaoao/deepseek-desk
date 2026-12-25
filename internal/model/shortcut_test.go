package model

import (
	"strings"
	"testing"
)

func TestShortcutPromptBlockIsHiddenFromDisplayButKeepsBody(t *testing.T) {
	body := "请将下面的内容翻译成中文，保持原意："
	raw := WithShortcutPrompt(ShortcutPromptBlock(body), "今天天气不错")
	if !strings.Contains(raw, ShortcutPolicyStart) || !strings.Contains(raw, ShortcutPromptStart) {
		t.Fatalf("shortcut prompt block missing markers: %q", raw)
	}
	shown := StripToneBlocks(raw)
	if shown != body+"\n\n今天天气不错" {
		t.Fatalf("visible text = %q, want template body + user text", shown)
	}
	if got := StripShortcutPromptBlocks(raw); got != "今天天气不错" {
		t.Fatalf("memory text = %q, want only user text", got)
	}
	if got := ExtractShortcutPromptBlocks(raw); !strings.Contains(got, body) || !strings.Contains(got, ShortcutPromptEnd) {
		t.Fatalf("extracted shortcut block = %q", got)
	}
}

func TestMemoryOpsProtocolForbidsShortcutTemplateMemories(t *testing.T) {
	task := MemoryOpsTaskBlock(true)
	for _, want := range []string{"快捷指令", "指令模板", ShortcutPromptStart, "不是用户本人信息"} {
		if !strings.Contains(task, want) {
			t.Errorf("memory protocol should mention %q", want)
		}
	}
	// The command template body lives inside tagged markers; the user's own
	// text stays outside, so the model can tell them apart.
	raw := WithShortcutPrompt(ShortcutPromptBlock("请用要点总结下面的内容：\n我喜欢跑步"), "")
	if strings.Contains(StripShortcutPromptBlocks(raw), "我喜欢跑步") {
		t.Fatal("template body must not survive the memory-only strip")
	}
	raw = WithShortcutPrompt(ShortcutPromptBlock("请用要点总结下面的内容：\n我喜欢跑步"), "顺便记住我住在杭州")
	if got := StripShortcutPromptBlocks(raw); got != "顺便记住我住在杭州" {
		t.Fatalf("user text outside template should survive, got %q", got)
	}
}
