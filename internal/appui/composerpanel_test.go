package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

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
		{"你好@旅行", 5, "@旅行", 2, true},
		{"mail a@b", 8, "", 0, false},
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
	if len(all) != 3 || all[0].ID != "cur" || all[1].ID != "s1" || all[2].ID != "s2" {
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
	if got := a.slashItems(many, ""); len(got) != 12 {
		t.Fatalf("slashItems(all) = %d, want 12 (no truncation)", len(got))
	}
	// The four most recently used commands are pinned first when no query is typed.
	a2 := &App{}
	recent := service.Snapshot{
		Shortcuts:       many.Shortcuts,
		RecentShortcuts: []string{"cmdj", "cmdb", "cmdj", "missing", "cmdc", "cmdd", "cmde"},
	}
	got = a2.slashItems(recent, "")
	if len(got) != 12 {
		t.Fatalf("slashItems(recent) len = %d, want 12", len(got))
	}
	wantHead := []string{"cmdj", "cmdb", "cmdc", "cmdd"}
	for i, name := range wantHead {
		if got[i].Name != name {
			t.Fatalf("recent pin [%d] = %q, want %q (got %v)", i, got[i].Name, name, got[:6])
		}
	}
	seen := map[string]bool{}
	for _, c := range got {
		if seen[c.Name] {
			t.Fatalf("duplicate shortcut %q in slashItems", c.Name)
		}
		seen[c.Name] = true
	}
}

func TestComposerTriggerDismissStaysClosed(t *testing.T) {
	a := &App{}
	if !a.syncComposerTriggers("/", 1) || !a.slashOpen || a.slashAnchor != 0 {
		t.Fatal("typing / should open the slash panel")
	}
	a.closeComposerTriggerPanel()
	if a.slashOpen || !a.triggerDismiss || a.triggerDismissStart != 0 {
		t.Fatalf("dismiss state = slashOpen=%v dismiss=%v start=%d", a.slashOpen, a.triggerDismiss, a.triggerDismissStart)
	}
	if a.syncComposerTriggers("/", 1) {
		t.Fatal("same token must not reopen after dismiss")
	}
	if a.syncComposerTriggers("/su", 3) {
		t.Fatal("editing within the dismissed token must not reopen the panel")
	}
	if a.slashOpen {
		t.Fatal("slash panel reopened after dismiss")
	}
	// Clearing the token resets dismiss so a later / opens normally.
	a.syncComposerTriggers("", 0)
	if !a.syncComposerTriggers("/x", 2) || !a.slashOpen {
		t.Fatal("a new / token after clearing should open the panel")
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
	a := &App{svc: service.New(nil, nil), mentionOpen: true, mentionAnchor: 2, mentionCaret: 6}
	a.acceptMention(model.Session{ID: "s1", Title: "旅行计划"})
	if a.mentionOpen {
		t.Fatal("acceptMention should close the mention panel")
	}
	if len(a.mentionRefs) != 1 || a.mentionRefs[0].Title != "旅行计划" || a.mentionRefs[0].Text != "" {
		t.Fatalf("placeholder chip = %+v", a.mentionRefs)
	}
	if !a.pendingEdit.set || a.pendingEdit.start != 2 || a.pendingEdit.end != 6 || a.pendingEdit.insert != "" {
		t.Fatalf("pendingEdit = %+v, want removal of the @query token", a.pendingEdit)
	}
	// A chip whose excerpt is still loading is not attached to the message yet.
	if got := a.activeMentionRefs(); len(got) != 0 {
		t.Fatalf("pending ref must not be active: %+v", got)
	}
	a.upsertMentionRef(model.RefSession{Title: "旅行计划", Text: "a"})
	a.upsertMentionRef(model.RefSession{Title: "Go 学习", Text: "b"})
	a.upsertMentionRef(model.RefSession{Title: "Go 学习", Text: "c"})
	got := a.activeMentionRefs()
	if len(got) != 2 || got[0].Title != "旅行计划" || got[1].Title != "Go 学习" || got[1].Text != "c" {
		t.Fatalf("activeMentionRefs = %+v", got)
	}
	// Picking the same conversation again refreshes the chip instead of duplicating it.
	a.acceptMention(model.Session{ID: "s2", Title: "旅行计划"})
	if len(a.mentionRefs) != 2 {
		t.Fatalf("duplicate chip added: %+v", a.mentionRefs)
	}
	a.removeMentionRef(0)
	if a.hasMentionRef("旅行计划") || !a.hasMentionRef("Go 学习") {
		t.Fatalf("after remove: %+v", a.mentionRefs)
	}
	a.removeMentionRef(9)
	if len(a.mentionRefs) != 1 {
		t.Fatalf("out-of-range remove changed chips: %+v", a.mentionRefs)
	}
	var empty App
	if got := empty.activeMentionRefs(); got != nil {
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

func TestShellLineHelpers(t *testing.T) {
	code := "#!/bin/zsh\n# 说明\n\necho hi\nls -la"
	lines := splitShellLines(code)
	if len(lines) != 5 || lines[0] != "#!/bin/zsh" || lines[3] != "echo hi" {
		t.Fatalf("splitShellLines = %#v", lines)
	}
	want := []bool{false, false, false, true, true}
	for i, line := range lines {
		if got := shellRunnableLine(line); got != want[i] {
			t.Errorf("shellRunnableLine(%q) = %v, want %v", line, got, want[i])
		}
	}
	if got := shellLineRunKey("abc", 2); got != "abc:2" {
		t.Fatalf("shellLineRunKey = %q", got)
	}
	if n := shellLineCount("echo a\necho b\n"); n != 2 {
		t.Fatalf("shellLineCount = %d", n)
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
	if got, _ := shellStatusText(shellRun{}, p); got != "运行成功" {
		t.Fatalf("done status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{Stopped: true, Exit: 137}, p); got != "已停止" {
		t.Fatalf("stopped status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{TimedOut: true}, p); got != "运行超时" {
		t.Fatalf("timeout status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{Exit: 2}, p); got != "运行失败 · 退出码 2" {
		t.Fatalf("exit status = %q", got)
	}
	if got, _ := shellStatusText(shellRun{Err: true, Exit: -1}, p); got != "运行失败" {
		t.Fatalf("error status = %q", got)
	}
	if shellStatusIcon(shellRun{}) != iconCheck {
		t.Fatal("success icon should be a check mark")
	}
	if shellStatusIcon(shellRun{Exit: 1}) != iconAlert {
		t.Fatal("failure icon should be an alert")
	}
	if shellStatusIcon(shellRun{Stopped: true}) != iconStop {
		t.Fatal("stopped icon should be a stop glyph")
	}
	if got := formatShellDur(500 * time.Millisecond); got != "500 ms" {
		t.Fatalf("formatShellDur(500ms) = %q", got)
	}
	if got := formatShellDur(1500 * time.Millisecond); got != "1.50 s" {
		t.Fatalf("formatShellDur(1.5s) = %q", got)
	}
}

func TestShortcutIcon(t *testing.T) {
	cases := []struct {
		sc   model.Shortcut
		want *iconDef
	}{
		{model.Shortcut{Name: "translate"}, iconGlobe},
		{model.Shortcut{Name: "x", Title: "总结一下"}, iconSliders},
		{model.Shortcut{Name: "explain-code"}, iconCode},
		{model.Shortcut{Name: "polish"}, iconPencil},
		{model.Shortcut{Name: "plan"}, iconSpark},
		{model.Shortcut{Name: "search"}, iconSearch},
		{model.Shortcut{Name: "custom"}, iconTerminal},
	}
	for _, tc := range cases {
		if got := shortcutIcon(tc.sc); got != tc.want {
			t.Errorf("shortcutIcon(%+v) = %p, want %p", tc.sc, got, tc.want)
		}
	}
}

func TestAcceptShortcutCreatesChips(t *testing.T) {
	a := &App{slashOpen: true, slashAnchor: 0, slashCaret: 4}
	sc := model.Shortcut{Name: "translate", Title: "翻译", Body: "请翻译成英文"}
	a.acceptShortcut(sc)
	if a.slashOpen {
		t.Fatal("acceptShortcut should close the slash panel")
	}
	if len(a.composerChips) != 1 {
		t.Fatalf("chips = %+v", a.composerChips)
	}
	ch := a.composerChips[0]
	if ch.Name != "translate" || ch.Title != "翻译" || ch.Icon != iconGlobe {
		t.Fatalf("chip = %+v", ch)
	}
	if !a.pendingEdit.set || a.pendingEdit.start != 0 || a.pendingEdit.end != 4 || a.pendingEdit.insert != "" {
		t.Fatalf("pendingEdit = %+v, want removal of the /query token", a.pendingEdit)
	}
	// Selecting the same shortcut again updates in place.
	sc.Body = "请翻译成中文"
	a.acceptShortcut(sc)
	if len(a.composerChips) != 1 || a.composerChips[0].Body != "请翻译成中文" {
		t.Fatalf("duplicate shortcut should replace the chip: %+v", a.composerChips)
	}
	// A second shortcut is appended and both bodies are joined in order.
	a.slashAnchor, a.slashCaret = 2, 6
	a.acceptShortcut(model.Shortcut{Name: "summary", Title: "总结", Body: "请总结要点"})
	if len(a.composerChips) != 2 {
		t.Fatalf("chips = %+v", a.composerChips)
	}
	if got := a.composerChipPrompt(); got != "请翻译成中文\n\n请总结要点" {
		t.Fatalf("composerChipPrompt = %q", got)
	}
	a.removeComposerChip(0)
	if got := a.composerChipPrompt(); got != "请总结要点" {
		t.Fatalf("after remove: %q", got)
	}
	a.removeComposerChip(9)
	if len(a.composerChips) != 1 {
		t.Fatalf("out-of-range remove changed chips: %+v", a.composerChips)
	}
	if a.composerChipPrompt() == "" {
		t.Fatal("remaining chip should still contribute its prompt")
	}
	var empty App
	if empty.composerChipPrompt() != "" {
		t.Fatal("no chips should yield an empty prompt")
	}
}

func TestShellLineSpans(t *testing.T) {
	lang := editor.LanguageNamed("bash")
	if lang == nil {
		t.Skip("bash tokenizer unavailable")
	}
	ct := editor.DefaultTheme(ui.LightTheme())
	line := "echo hello | grep h"
	toks, _ := lang.Tokenizer.Tokenize(line, 0, nil)
	spans := shellLineSpans(line, toks, ct)
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	if b.String() != line {
		t.Fatalf("spans reassemble to %q, want %q", b.String(), line)
	}
	if len(spans) == 0 {
		t.Fatal("expected at least one span")
	}
	if got := shellLineSpans("", nil, ct); len(got) != 1 || got[0].Text != " " {
		t.Fatalf("empty line spans = %+v", got)
	}
	// Tokens beyond the line length must not slice out of range.
	short := shellLineSpans("ab", []editor.Token{{Kind: editor.TokenKeyword, End: 99}}, ct)
	var sb strings.Builder
	for _, sp := range short {
		sb.WriteString(sp.Text)
	}
	if sb.String() != "ab" {
		t.Fatalf("clamped spans = %q", sb.String())
	}
}
