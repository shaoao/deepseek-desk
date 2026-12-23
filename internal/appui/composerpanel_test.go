package appui

import (
	"strings"
	"testing"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
)

func TestComposerTokenBeforeCaret(t *testing.T) {
	cases := []struct {
		input string
		caret int
		token string
		start int
		ok    bool
	}{
		{"@", 1, "@", 0, true},
		{"@旅行", 3, "@旅行", 0, true},
		{"你好 @旅行", 6, "@旅行", 3, true},
		{"你好@旅行", 5, "", 0, false},
		{"/trans", 6, "/trans", 0, true},
		{"用 /summary", 10, "/summary", 2, true},
		{"hello", 5, "", 0, false},
		{"@x ", 3, "", 0, false},
		{"", 0, "", 0, false},
		{"@abc", 99, "@abc", 0, true},
		{"a @b/c", 6, "@b/c", 2, true},
	}
	for _, tc := range cases {
		tok, start, ok := composerTokenBeforeCaret(tc.input, tc.caret)
		if tok != tc.token || start != tc.start || ok != tc.ok {
			t.Errorf("composerTokenBeforeCaret(%q, %d) = (%q, %d, %v), want (%q, %d, %v)",
				tc.input, tc.caret, tok, start, ok, tc.token, tc.start, tc.ok)
		}
	}
}

func TestSyncComposerTriggers(t *testing.T) {
	a := &App{}
	if !a.syncComposerTriggers("@", 1) {
		t.Fatal("typing @ should open the mention panel")
	}
	if !a.mentionOpen || a.mentionQuery != "" || a.mentionAnchor != 0 || a.mentionCaret != 1 {
		t.Fatalf("mention state = %+v", a)
	}
	if a.syncComposerTriggers("@", 1) {
		t.Fatal("unchanged token should not report a change")
	}
	a.mentionIdx = 3
	if !a.syncComposerTriggers("@旅", 2) {
		t.Fatal("query change should report a change")
	}
	if a.mentionQuery != "旅" || a.mentionIdx != 0 {
		t.Fatalf("query update = %q idx=%d", a.mentionQuery, a.mentionIdx)
	}
	if !a.syncComposerTriggers("/sum", 4) {
		t.Fatal("switching to / should change panels")
	}
	if !a.slashOpen || a.mentionOpen || a.slashQuery != "sum" {
		t.Fatalf("slash state = %+v", a)
	}
	if !a.syncComposerTriggers("hello", 5) {
		t.Fatal("typing plain text should close the slash panel")
	}
	if a.slashOpen || a.mentionOpen {
		t.Fatal("panels should be closed")
	}
	if a.syncComposerTriggers("hello", 5) {
		t.Fatal("no-op state should report no change")
	}

	// A token just inserted by an accepted command stays quiet.
	b := &App{triggerSuppress: "@旅行"}
	if b.syncComposerTriggers("@旅行", 3) {
		t.Fatal("suppressed token must not open the panel")
	}
	if b.mentionOpen {
		t.Fatal("suppressed token opened the mention panel")
	}
	if !b.syncComposerTriggers("@旅行笔记", 5) {
		t.Fatal("typing after the suppressed token should open the panel")
	}
	if b.mentionQuery != "旅行笔记" {
		t.Fatalf("query = %q", b.mentionQuery)
	}
}

func TestMentionItems(t *testing.T) {
	a := &App{}
	snap := service.Snapshot{
		CurrentID: "cur",
		Sessions: []model.Session{
			{ID: "cur", Title: "当前会话"},
			{ID: "draft", Title: "草稿", Draft: true},
			{ID: "", Title: "无 ID"},
			{ID: "s1", Title: "旅行计划"},
			{ID: "s2", Title: "Go 学习笔记"},
		},
	}
	all := a.mentionItems(snap, "")
	if len(all) != 2 || all[0].ID != "s1" || all[1].ID != "s2" {
		t.Fatalf("mentionItems(all) = %+v", all)
	}
	if got := a.mentionItems(snap, "旅行"); len(got) != 1 || got[0].ID != "s1" {
		t.Fatalf("mentionItems(旅行) = %+v", got)
	}
	if got := a.mentionItems(snap, "go"); len(got) != 1 || got[0].ID != "s2" {
		t.Fatalf("mentionItems(go) = %+v", got)
	}
	if got := a.mentionItems(snap, "不存在"); len(got) != 0 {
		t.Fatalf("mentionItems(none) = %+v", got)
	}
}

func TestSlashItems(t *testing.T) {
	a := &App{}
	snap := service.Snapshot{Shortcuts: []model.Shortcut{
		{Name: "translate", Title: "翻译", Body: "请翻译"},
		{Name: "summary", Title: "总结要点", Body: "请总结"},
		{Name: "explain", Title: "解释代码", Body: "请解释"},
		{Name: "plan", Title: "拆解计划", Body: "请拆解"},
	}}
	if got := a.slashItems(snap, ""); len(got) != 4 {
		t.Fatalf("slashItems(all) = %d", len(got))
	}
	if got := a.slashItems(snap, "s"); len(got) != 2 || got[0].Name != "summary" || got[1].Name != "translate" {
		t.Fatalf("slashItems(s) = %+v", got)
	}
	if got := a.slashItems(snap, "翻"); len(got) != 1 || got[0].Name != "translate" {
		t.Fatalf("slashItems(翻) = %+v", got)
	}
	got := a.slashItems(snap, "解")
	if len(got) != 2 || got[0].Name != "explain" || got[1].Name != "plan" {
		t.Fatalf("prefix matches should sort before substring matches: %+v", got)
	}
	if got := a.slashItems(snap, "计划"); len(got) != 1 || got[0].Name != "plan" {
		t.Fatalf("slashItems(计划) = %+v", got)
	}
	many := service.Snapshot{}
	for i := 0; i < 12; i++ {
		many.Shortcuts = append(many.Shortcuts, model.Shortcut{Name: "cmd" + string(rune('a'+i)), Title: "指令"})
	}
	if got := a.slashItems(many, ""); len(got) != 8 {
		t.Fatalf("slashItems cap = %d, want 8", len(got))
	}
}

func TestClampIdx(t *testing.T) {
	cases := [][3]int{
		{0, 0, 0}, {-2, 3, 0}, {5, 3, 2}, {1, 3, 1}, {2, 0, 0},
	}
	for _, c := range cases {
		if got := clampIdx(c[0], c[1]); got != c[2] {
			t.Errorf("clampIdx(%d, %d) = %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

func TestActiveMentionRefs(t *testing.T) {
	a := &App{mentionRefs: []model.RefSession{
		{Title: "旅行计划", Text: "a"},
		{Title: "Go 学习", Text: "b"},
		{Title: "重复", Text: "c"},
		{Title: "重复", Text: "d"},
	}}
	got := a.activeMentionRefs("参考 @旅行计划 和 @重复 的内容")
	if len(got) != 2 || got[0].Title != "旅行计划" || got[1].Title != "重复" {
		t.Fatalf("activeMentionRefs = %+v", got)
	}
	if got := a.activeMentionRefs("没有引用任何会话"); len(got) != 0 {
		t.Fatalf("expected no refs, got %+v", got)
	}
	empty := &App{}
	if got := empty.activeMentionRefs("@任何"); got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}

func TestFirstLineAndShortTimeLabel(t *testing.T) {
	if got := firstLine("  \n  第一行内容  \n第二行"); got != "第一行内容" {
		t.Fatalf("firstLine = %q", got)
	}
	if got := firstLine(""); got != "" {
		t.Fatalf("firstLine(empty) = %q", got)
	}
	long := firstLine(strings.Repeat("字", 60))
	if n := len([]rune(long)); n != 47 || !strings.HasSuffix(long, "…") {
		t.Fatalf("firstLine(long) = %q (%d runes)", long, n)
	}
	if got := shortTimeLabel(0); got != "" {
		t.Fatalf("shortTimeLabel(0) = %q", got)
	}
	if got := shortTimeLabel(time.Now().Add(-24 * time.Hour).UnixMilli()); got != "昨天" {
		t.Fatalf("shortTimeLabel(yesterday) = %q", got)
	}
	if got := shortTimeLabel(time.Now().UnixMilli()); len([]rune(got)) != 5 || !strings.Contains(got, ":") {
		t.Fatalf("shortTimeLabel(now) = %q", got)
	}
}

func TestIsShellLang(t *testing.T) {
	for _, lang := range []string{"bash", "BASH", "sh", "zsh", "shell", "ShellScript", " zsh "} {
		if !isShellLang(lang) {
			t.Errorf("isShellLang(%q) = false, want true", lang)
		}
	}
	for _, lang := range []string{"", "python", "go", "javascript", "json"} {
		if isShellLang(lang) {
			t.Errorf("isShellLang(%q) = true, want false", lang)
		}
	}
}

func TestShellDescription(t *testing.T) {
	code := "#!/bin/bash\n# 用途：查看当前目录占用\n# 列出最大的 10 项\ndu -sh ./* | sort -rh | head -10"
	if got := shellDescription(code); got != "查看当前目录占用；列出最大的 10 项" {
		t.Fatalf("shellDescription = %q", got)
	}
	if got := shellDescription("echo hi"); got != "" {
		t.Fatalf("no comment should yield empty, got %q", got)
	}
	if got := shellDescription("# ---\n#\nls"); got != "" {
		t.Fatalf("decorative comments should be skipped, got %q", got)
	}
	if got := shellDescription("# Purpose: list files\nls"); got != "list files" {
		t.Fatalf("Purpose prefix not stripped: %q", got)
	}
	if got := shellDescription("ls\n# 注释在代码后面"); got != "" {
		t.Fatalf("comments after code must not count: %q", got)
	}
	three := "# 第一行\n# 第二行\n# 第三行\nls"
	if got := shellDescription(three); got != "第一行；第二行" {
		t.Fatalf("only first two comment lines should be used: %q", got)
	}
	long := "# " + strings.Repeat("说", 130) + "\nls"
	got := shellDescription(long)
	if n := len([]rune(got)); n != 111 || !strings.HasSuffix(got, "…") {
		t.Fatalf("long description = %d runes, want 111 with ellipsis", n)
	}
}

func TestCleanShellOutput(t *testing.T) {
	in := "\x1b[31mred\x1b[0m\r\nline2\rline3"
	if got := cleanShellOutput(in); got != "red\nline2\nline3" {
		t.Fatalf("cleanShellOutput = %q", got)
	}
	if got := cleanShellOutput("\xff\xfeabc"); got != "abc" {
		t.Fatalf("invalid UTF-8 not removed: %q", got)
	}
	if got := cleanShellOutput("plain"); got != "plain" {
		t.Fatalf("plain text changed: %q", got)
	}
}

func TestShellStatusAndDuration(t *testing.T) {
	var p palette
	if got, _ := shellStatusText(shellRun{}, p); got != "已完成 · 退出码 0" {
		t.Fatalf("done status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{Stopped: true, Exit: 137}, p); got != "已停止" {
		t.Fatalf("stopped status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{Exit: 2}, p); got != "退出码 2" {
		t.Fatalf("exit status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{Err: true, Exit: -1}, p); got != "运行失败" {
		t.Fatalf("error status = %q", got)
	}
	if got := formatShellDur(500 * time.Millisecond); got != "500 ms" {
		t.Fatalf("formatShellDur(500ms) = %q", got)
	}
	if got := formatShellDur(1500 * time.Millisecond); got != "1.50 s" {
		t.Fatalf("formatShellDur(1.5s) = %q", got)
	}
}
