package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := &store{dir: dir}
	settings := defaultSettings()
	settings.Theme = "dark"
	settings.FontSize = 17
	settings.TTSVoice = "system"
	if err := s.saveSettings(settings); err != nil {
		t.Fatal(err)
	}
	got := s.loadSettings()
	if got.Theme != "dark" || got.FontSize != 17 || got.TTSVoice != "system" {
		t.Fatalf("设置回读: %+v", got)
	}

	now := time.Now().Truncate(time.Second)
	convs := []*Conversation{{
		ID: "c1", Title: "测试会话", CreatedAt: now, UpdatedAt: now, Pinned: true,
		Messages: []*Message{{ID: "m1", Role: roleUser, Content: "你好", CreatedAt: now}},
	}}
	if err := s.saveConversations(convs); err != nil {
		t.Fatal(err)
	}
	loaded := s.loadConversations()
	if len(loaded) != 1 || loaded[0].Title != "测试会话" || len(loaded[0].Messages) != 1 || loaded[0].Messages[0].Content != "你好" {
		t.Fatalf("会话回读: %+v", loaded)
	}
	info, err := os.Stat(filepath.Join(dir, "conversations.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("会话文件权限: %v %v", info, err)
	}
}

func TestStoreDefaultsAndCorruptFile(t *testing.T) {
	dir := t.TempDir()
	s := &store{dir: dir}
	if got := s.loadSettings(); got.Theme != "system" || got.FontSize != 15 {
		t.Fatalf("默认设置: %+v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s.loadSettings()
	if got.Theme != "system" || got.TTSRate != 190 {
		t.Fatalf("损坏文件回退: %+v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "conversations.json"), []byte("bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if list := s.loadConversations(); len(list) != 0 {
		t.Fatalf("损坏会话文件应忽略: %+v", list)
	}
}

func TestGroupConversations(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.Local)
	mk := func(id string, age time.Duration, pinned bool) *Conversation {
		return &Conversation{ID: id, UpdatedAt: now.Add(-age), Pinned: pinned}
	}
	convs := []*Conversation{
		mk("old", 60*24*time.Hour, false),
		mk("today", time.Hour, false),
		mk("pin", 2*24*time.Hour, true),
		mk("yesterday", 26*time.Hour, false),
		mk("week", 3*24*time.Hour, false),
		mk("month", 10*24*time.Hour, false),
	}
	groups := groupConversations(convs, now)
	want := []string{"置顶", "今天", "昨天", "近 7 天", "近 30 天", "更早"}
	if len(groups) != len(want) {
		t.Fatalf("分组数: %d %+v", len(groups), groups)
	}
	for i, g := range groups {
		if g.Title != want[i] {
			t.Fatalf("分组 %d: %q != %q", i, g.Title, want[i])
		}
	}
}

func TestFilterConversations(t *testing.T) {
	convs := []*Conversation{
		{ID: "a", Title: "Go 并发", Messages: []*Message{{Content: "goroutine 和 channel"}}},
		{ID: "b", Title: "旅行计划", Messages: []*Message{{Content: "京都三天两晚"}}},
		{ID: "c", Title: "Go 测试", Messages: []*Message{{Reasoning: "需要覆盖缓存逻辑"}}},
	}
	got := filterConversations(convs, "GO  缓存")
	if len(got) != 1 || got[0].ID != "c" {
		t.Fatalf("多词与搜索: %+v", got)
	}
	got = filterConversations(convs, "京都")
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("正文搜索: %+v", got)
	}
	if len(filterConversations(convs, "")) != 3 {
		t.Fatal("空查询应返回全部")
	}
}

func TestPlainText(t *testing.T) {
	md := "### 标题\n**重点** [链接](https://example.com) 和 `代码`\n\n```go\nfmt.Println(\"隐藏\")\n```\n\n- 第一项\n> 引用\n\n| a | b |\n| --- | --- |\n"
	out := plainText(md)
	for _, want := range []string{"标题", "重点", "链接", "代码", "第一项", "引用"} {
		if !strings.Contains(out, want) {
			t.Fatalf("缺少 %q: %q", want, out)
		}
	}
	for _, hidden := range []string{"隐藏", "---", "```", "**", "https://example.com"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("不应包含 %q: %q", hidden, out)
		}
	}
}

func TestDeriveTitleAndTruncate(t *testing.T) {
	if got := deriveTitle("  第一行标题\n第二行  "); got != "第一行标题" {
		t.Fatalf("标题: %q", got)
	}
	if got := deriveTitle("  "); got != "新对话" {
		t.Fatalf("空标题: %q", got)
	}
	long := strings.Repeat("字", 40)
	got := deriveTitle(long)
	if len([]rune(got)) != 29 || !strings.HasSuffix(got, "…") {
		t.Fatalf("长标题: %q (%d)", got, len([]rune(got)))
	}
	if got := truncateRunes("abcdef", 3); got != "abc…" {
		t.Fatalf("截断: %q", got)
	}
	if got := safeFileName("a/b:c*?\"|d"); strings.ContainsAny(got, "/:*?\"|") {
		t.Fatalf("文件名清理: %q", got)
	}
}

func TestConversationMarkdown(t *testing.T) {
	conv := &Conversation{Title: "标题", Messages: []*Message{
		{ID: "1", Role: roleUser, Content: "问题"},
		{ID: "2", Role: roleAssistant, Reasoning: "推理", Content: "回答 **加粗**", Sources: []Source{{Title: "来源", URL: "https://example.com"}}},
	}}
	md := conversationMarkdown(conv)
	for _, s := range []string{"# 标题", "## 用户", "问题", "## DeepSeek", "<details>", "推理", "回答 **加粗**", "### 来源", "[来源](https://example.com)"} {
		if !strings.Contains(md, s) {
			t.Fatalf("导出缺少 %q:\n%s", s, md)
		}
	}
}

func TestLimitTTSChars(t *testing.T) {
	if got := limitTTSChars(strings.Repeat("a", 6000), 9000); got != strings.Repeat("a", 6000) {
		t.Fatalf("ASCII 不应截断: %d", len(got))
	}
	got := limitTTSChars(strings.Repeat("中", 6000), 9000)
	if strings.Count(got, "中") != 4500 {
		t.Fatalf("中文按 2 字符计费截断: %d", strings.Count(got, "中"))
	}
	if got := limitTTSChars("你好", 0); got != "你好" {
		t.Fatalf("默认预算: %q", got)
	}
}
