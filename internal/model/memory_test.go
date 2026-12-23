package model

import (
	"strings"
	"testing"
)

func TestMemoryBlockAndExtract(t *testing.T) {
	if got := MemoryBlock(nil); got != "" {
		t.Fatalf("empty items should yield empty block, got %q", got)
	}
	if got := MemoryBlock([]string{"  ", "\n"}); got != "" {
		t.Fatalf("blank items should yield empty block, got %q", got)
	}
	block := MemoryBlock([]string{"住在杭州", "  喜欢\n喝美式  "})
	if !strings.HasPrefix(block, MemoryBlockStart) || !strings.HasSuffix(block, MemoryBlockEnd) {
		t.Fatalf("block missing markers: %q", block)
	}
	if !strings.Contains(block, "- 住在杭州\n") {
		t.Fatalf("block missing first item: %q", block)
	}
	if !strings.Contains(block, "- 喜欢 喝美式\n") {
		t.Fatalf("block should collapse item whitespace: %q", block)
	}
	if !HasMemoryBlock(block) {
		t.Fatal("HasMemoryBlock should detect the block")
	}
	if got := ExtractMemoryBlocks("前文\n" + block + "\n后文"); got != block {
		t.Fatalf("extract mismatch:\n got %q\nwant %q", got, block)
	}
	if HasMemoryBlock("普通文本") {
		t.Fatal("plain text must not report a memory block")
	}
}

func TestRefBlockAndTitles(t *testing.T) {
	if got := RefBlock(nil); got != "" {
		t.Fatalf("empty refs should yield empty block, got %q", got)
	}
	if got := RefBlock([]RefSession{{Title: "空", Text: "   "}}); got != "" {
		t.Fatalf("blank text should be skipped, got %q", got)
	}
	block := RefBlock([]RefSession{
		{Title: "旅行计划", Text: "用户：帮我规划杭州两日游\n助手：第一天西湖…"},
		{Title: "", Text: "无标题内容"},
	})
	if !strings.HasPrefix(block, RefBlockStart) || !strings.HasSuffix(block, RefBlockEnd) {
		t.Fatalf("block missing markers: %q", block)
	}
	if !strings.Contains(block, "《旅行计划》\n") || !strings.Contains(block, "《未命名会话》\n") {
		t.Fatalf("block should carry ref titles: %q", block)
	}
	if !HasRefBlock(block) {
		t.Fatal("HasRefBlock should detect the block")
	}
	titles := ExtractRefTitles("你好\n" + block)
	if len(titles) != 2 || titles[0] != "旅行计划" || titles[1] != "未命名会话" {
		t.Fatalf("unexpected titles: %#v", titles)
	}
	if got := ExtractRefTitles("没有引用"); got != nil {
		t.Fatalf("expected nil titles, got %#v", got)
	}
}

func TestStripToneBlocksRemovesMemoryAndRef(t *testing.T) {
	mem := MemoryBlock([]string{"住在杭州"})
	ref := RefBlock([]RefSession{{Title: "旧会话", Text: "一些内容"}})
	tone := ToneBlock("professional", false)
	if tone == "" {
		t.Fatal("expected tone block for professional preset")
	}
	msg := "真正的问题\n\n" + tone + "\n" + mem + "\n" + ref
	got := StripToneBlocks(msg)
	if got != "真正的问题" {
		t.Fatalf("visible text mismatch: %q", got)
	}
}

func TestExtractHiddenBlocksOrder(t *testing.T) {
	tone := ToneBlock("professional", false)
	if tone == "" {
		t.Fatal("expected tone block for professional preset")
	}
	mem := MemoryBlock([]string{"喜欢喝美式"})
	ref := RefBlock([]RefSession{{Title: "会话A", Text: "内容"}})
	msg := "问题\n" + ref + "\n" + mem + "\n" + tone
	got := ExtractHiddenBlocks(msg)
	iTone := strings.Index(got, ToneBlockStart)
	iMem := strings.Index(got, MemoryBlockStart)
	iRef := strings.Index(got, RefBlockStart)
	if iTone < 0 || iMem < 0 || iRef < 0 {
		t.Fatalf("missing blocks: %q", got)
	}
	if !(iTone < iMem && iMem < iRef) {
		t.Fatalf("unexpected block order: tone=%d mem=%d ref=%d", iTone, iMem, iRef)
	}
	if StripToneBlocks(msg) != "问题" {
		t.Fatalf("all hidden blocks should be stripped")
	}
}

func TestTrimMemoryContent(t *testing.T) {
	if got := TrimMemoryContent("  "); got != "" {
		t.Fatalf("blank should be empty, got %q", got)
	}
	if got := TrimMemoryContent(" 好 "); got != "" {
		t.Fatalf("single rune should be rejected, got %q", got)
	}
	if got := TrimMemoryContent("  住在\n杭州  "); got != "住在 杭州" {
		t.Fatalf("whitespace collapse failed: %q", got)
	}
	long := strings.Repeat("记", MemoryMaxRunes+50)
	got := TrimMemoryContent(long)
	if n := len([]rune(got)); n != MemoryMaxRunes {
		t.Fatalf("expected truncation to %d runes, got %d", MemoryMaxRunes, n)
	}
}

func TestShortcutNameNormalization(t *testing.T) {
	cases := map[string]string{
		"  /Translate ": "translate",
		"总结 要点":         "总结要点",
		"/a/b":          "a/b",
	}
	for in, want := range cases {
		if got := NormalizeShortcutName(in); got != want {
			t.Errorf("NormalizeShortcutName(%q) = %q, want %q", in, got, want)
		}
	}
	if ValidShortcutName("") {
		t.Error("empty name must be invalid")
	}
	if ValidShortcutName("has space") || ValidShortcutName("a/b") || ValidShortcutName("a@b") {
		t.Error("names with space, / or @ must be invalid")
	}
	if !ValidShortcutName("translate") || !ValidShortcutName("总结") {
		t.Error("plain names must be valid")
	}
	if ValidShortcutName(strings.Repeat("x", ShortcutNameMax+1)) {
		t.Error("overlong name must be invalid")
	}
	defs := DefaultShortcuts()
	if len(defs) == 0 {
		t.Fatal("default shortcuts must not be empty")
	}
	seen := map[string]bool{}
	for _, d := range defs {
		if !ValidShortcutName(d.Name) {
			t.Errorf("default shortcut name invalid: %q", d.Name)
		}
		if strings.TrimSpace(d.Body) == "" {
			t.Errorf("default shortcut body empty: %q", d.Name)
		}
		if seen[d.Name] {
			t.Errorf("duplicate default shortcut: %q", d.Name)
		}
		seen[d.Name] = true
	}
}
