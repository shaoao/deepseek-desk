package service

import (
	"context"
	"strings"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

func TestMemoryCRUDAndDedupe(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	if _, ok := svc.AddMemory("   "); ok {
		t.Fatal("blank memory must be rejected")
	}
	if _, ok := svc.AddMemory(" 好 "); ok {
		t.Fatal("too short memory must be rejected")
	}
	m, ok := svc.AddMemory("  住在杭州西湖区  ")
	if !ok {
		t.Fatal("AddMemory failed")
	}
	if m.Content != "住在杭州西湖区" || m.Source != model.MemorySourceManual || m.ID == "" {
		t.Fatalf("unexpected memory: %+v", m)
	}
	if _, ok := svc.AddMemory("住在杭州西湖区。"); ok {
		t.Fatal("duplicate memory must be rejected")
	}
	if _, ok := svc.AddMemory("我住在杭州西湖区附近"); ok {
		t.Fatal("containing memory must be treated as duplicate")
	}
	if got := svc.Memories(); len(got) != 1 || got[0].Content != "住在杭州西湖区" {
		t.Fatalf("memories = %+v", got)
	}
	if saved, err := st.LoadMemories(); err != nil || len(saved) != 1 || saved[0].ID != m.ID {
		t.Fatalf("persisted memories = %+v, err=%v", saved, err)
	}

	if !svc.UpdateMemory(m.ID, "住在上海") {
		t.Fatal("UpdateMemory failed")
	}
	if got := svc.Memories(); len(got) != 1 || got[0].Content != "住在上海" {
		t.Fatalf("after update: %+v", got)
	}
	if svc.UpdateMemory(m.ID, " ") || svc.UpdateMemory("missing", "住在北京") {
		t.Fatal("invalid updates must fail")
	}

	second, _ := svc.AddMemory("喜欢喝美式")
	if svc.UpdateMemory(second.ID, "住在上海") {
		t.Fatal("updating to an existing memory must fail")
	}

	if !svc.DeleteMemory(m.ID) || svc.DeleteMemory(m.ID) {
		t.Fatal("DeleteMemory should succeed once")
	}
	if got := svc.Memories(); len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("after delete: %+v", got)
	}
}

func TestReplaceMemoriesAndClear(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	n := svc.ReplaceMemories([]model.Memory{
		{Content: "  "},
		{Content: "喜欢喝美式"},
		{Content: "喜欢喝美式。"},
		{Content: "住在杭州", Source: "weird"},
		{Content: "用 Go 写后端", CreatedAt: 1700000000000},
	})
	if n != 3 {
		t.Fatalf("ReplaceMemories kept %d, want 3", n)
	}
	got := svc.Memories()
	if len(got) != 3 {
		t.Fatalf("memories = %+v", got)
	}
	for _, m := range got {
		if m.ID == "" || m.CreatedAt <= 0 || m.UpdatedAt <= 0 {
			t.Fatalf("missing generated fields: %+v", m)
		}
		if m.Content == "住在杭州" && m.Source != model.MemorySourceManual {
			t.Fatalf("unknown source should normalize to manual: %+v", m)
		}
	}
	if saved, _ := st.LoadMemories(); len(saved) != 3 {
		t.Fatalf("persisted = %+v", saved)
	}
	svc.ClearMemories()
	if len(svc.Memories()) != 0 {
		t.Fatal("ClearMemories did not empty the library")
	}
	if saved, _ := st.LoadMemories(); len(saved) != 0 {
		t.Fatalf("persisted after clear = %+v", saved)
	}
}

func TestExtractMemoryCandidates(t *testing.T) {
	cases := []struct {
		text string
		auto bool
		want []string
	}{
		{"记住：我住在杭州，喜欢喝美式", false, []string{"我住在杭州，喜欢喝美式"}},
		{"请记住我的名字是李雷", false, []string{"我的名字是李雷"}},
		{"帮我记住：我对花生过敏", false, []string{"我对花生过敏"}},
		{"remember that I like coffee", false, []string{"I like coffee"}},
		{"我喜欢喝美式", false, nil},
		{"我喜欢喝美式", true, []string{"我喜欢喝美式"}},
		{"我住在杭州市西湖区。我喜欢喝美式", true, []string{"我住在杭州市西湖区", "我喜欢喝美式"}},
		{"我喜欢喝美式。我喜欢喝美式", true, []string{"我喜欢喝美式"}},
		{"你喜欢什么？", true, nil},
		{"帮我写一个函数", true, nil},
		{"为什么我住的地方这么冷", true, nil},
		{"以后回答都用中文", true, []string{"以后回答都用中文"}},
		{"我是后端工程师，平时用 Go 写服务", true, []string{"我是后端工程师，平时用 Go 写服务"}},
		{"", true, nil},
	}
	for _, tc := range cases {
		got := extractMemoryCandidates(tc.text, tc.auto)
		if len(got) != len(tc.want) {
			t.Errorf("extractMemoryCandidates(%q, auto=%v) = %#v, want %#v", tc.text, tc.auto, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("extractMemoryCandidates(%q, auto=%v)[%d] = %q, want %q", tc.text, tc.auto, i, got[i], tc.want[i])
			}
		}
	}
}

func TestMemoryProtocolInjectedAndAppliedFromAnswer(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-mem", Title: "新对话", UpdatedAt: 1700000005000},
	}
	svc, st := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	if !svc.Send("记住：我住在杭州，喜欢喝美式") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	prompt := ft.lastReq.Prompt
	fs := ft.lastStream
	ft.mu.Unlock()
	if !strings.Contains(prompt, "记住：我住在杭州，喜欢喝美式") {
		t.Fatalf("prompt missing user text: %q", prompt)
	}
	if !strings.Contains(prompt, model.MemoryTaskStart) || !strings.HasSuffix(strings.TrimSpace(prompt), model.MemoryTaskEnd) {
		t.Fatalf("memory task block must sit at the end of the prompt: %q", prompt)
	}
	// The protocol instruction is hidden from the user's message bubble/editor.
	userText := ""
	for _, m := range svc.MessagesFor("s-mem") {
		if m.Role == model.RoleUser {
			userText = model.StripToneBlocks(m.Text())
		}
	}
	if userText != "记住：我住在杭州，喜欢喝美式" {
		t.Fatalf("visible user text = %q", userText)
	}
	// Memories are now written only after the answer model returns its block.
	if got := svc.Memories(); len(got) != 0 {
		t.Fatalf("memory should wait for model ops: %+v", got)
	}
	fs.ch <- transport.StreamEvent{Kind: transport.EvReady, ResponseID: "m-a", RequestID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvMeta, MessageID: "m-a", ParentID: "m-u"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "set", Text: "好的。"}
	fs.ch <- transport.StreamEvent{Kind: transport.EvFrag, Index: 0, FragTyp: model.FragResponse, Op: "append",
		Text: "\n\n" + model.MemoryOpsStart + "\n" + `{"ops":[{"op":"add","content":"住在杭州"},{"op":"add","content":"喜欢喝美式"}]}` + "\n" + model.MemoryOpsEnd}
	fs.ch <- transport.StreamEvent{Kind: transport.EvClose}
	fs.ch <- transport.StreamEvent{Kind: transport.EvEnd}
	waitFor(t, "memory ops applied", func() bool { return len(svc.Memories()) == 2 })
	waitFor(t, "turn finalized", func() bool { return !svc.Streaming() })

	mems := svc.Memories()
	if len(mems) != 2 || mems[0].Source != model.MemorySourceAuto || mems[1].Source != model.MemorySourceAuto {
		t.Fatalf("auto memories = %+v", mems)
	}
	if saved, _ := st.LoadMemories(); len(saved) != 2 {
		t.Fatalf("auto memories not persisted: %+v", saved)
	}
	var assist string
	for _, m := range svc.MessagesFor("s-mem") {
		if m.Role == model.RoleAssistant {
			assist = m.Text()
		}
	}
	if assist != "好的。" {
		t.Fatalf("assistant text leaked hidden ops block: %q", assist)
	}
	if snap := svc.Snapshot(); snap.MemoryRemembered != 2 {
		t.Fatalf("memory notice = %+v", snap)
	}

	// The same block is not repeated when the previous user message already
	// carried it.
	svc.mu.Lock()
	block := svc.memorySendBlockLocked(nil)
	again := svc.memorySendBlockLocked([]model.Message{{
		Role:      model.RoleUser,
		Fragments: []model.Fragment{{Type: model.FragRequest, Content: model.WithHiddenBlocks(block, "上一轮")}},
	}})
	fresh := svc.memorySendBlockLocked([]model.Message{{
		Role:      model.RoleUser,
		Fragments: []model.Fragment{{Type: model.FragRequest, Content: "上一轮"}},
	}})
	svc.mu.Unlock()
	if block == "" {
		t.Fatal("expected a memory block")
	}
	if again != "" {
		t.Fatalf("identical block should not repeat: %q", again)
	}
	if fresh != block {
		t.Fatalf("expected block for a message without memory, got %q", fresh)
	}

	// Disabling memory stops both injection and extraction.
	svc.PatchSettings(func(set *model.Settings) { set.MemoryEnabled = false })
	svc.mu.Lock()
	off := svc.memorySendBlockLocked(nil)
	task := svc.memoryOpsTaskBlockLocked()
	svc.mu.Unlock()
	if off != "" || task != "" {
		t.Fatalf("memory block/task must be empty when disabled: %q %q", off, task)
	}
	if got := extractMemoryCandidates("记住：我喜欢跑步", false); len(got) != 1 {
		t.Fatalf("candidate extraction should be independent of settings: %#v", got)
	}
}

func TestMemoryAutoToggleControlsTaskMode(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-mem2", Title: "新对话", UpdatedAt: 1700000005000},
	}
	svc, _ := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	svc.PatchSettings(func(set *model.Settings) { set.MemoryAuto = false })
	if !svc.Send("我喜欢喝美式") {
		t.Fatal("send refused")
	}
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	prompt := ft.lastReq.Prompt
	ft.mu.Unlock()
	if !strings.Contains(prompt, model.MemoryTaskStart) || !strings.Contains(prompt, "自动整理已关闭") {
		t.Fatalf("auto-off prompt missing task mode: %q", prompt)
	}
	if got := svc.Memories(); len(got) != 0 {
		t.Fatalf("auto extraction should be off until model ops arrive: %+v", got)
	}
}

func TestShortcutsCRUD(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	defs := model.DefaultShortcuts()
	if got := svc.Shortcuts(); len(got) != len(defs) {
		t.Fatalf("seeded shortcuts = %d, want %d", len(got), len(defs))
	}
	if saved, _ := st.LoadShortcuts(); len(saved) != len(defs) {
		t.Fatalf("seeded shortcuts not persisted: %d", len(saved))
	}

	sc, err := svc.SaveShortcut("", " /My-Cmd ", "", "  请处理：  ")
	if err != nil {
		t.Fatalf("SaveShortcut failed: %v", err)
	}
	if sc.Name != "my-cmd" || sc.Title != "my-cmd" || sc.Body != "请处理：" {
		t.Fatalf("unexpected shortcut: %+v", sc)
	}
	if _, err := svc.SaveShortcut("", "my-cmd", "重复", "内容"); err == nil {
		t.Fatal("duplicate name must fail")
	}
	if _, err := svc.SaveShortcut("", "bad@name", "", "内容"); err == nil {
		t.Fatal("invalid name must fail")
	}
	if _, err := svc.SaveShortcut("", "a/b", "", "内容"); err == nil {
		t.Fatal("name with slash must fail")
	}
	if _, err := svc.SaveShortcut("", "empty", "", "   "); err == nil {
		t.Fatal("empty body must fail")
	}
	if _, err := svc.SaveShortcut("", "long", "", strings.Repeat("字", model.ShortcutBodyMax+1)); err == nil {
		t.Fatal("overlong body must fail")
	}

	renamed, err := svc.SaveShortcut("my-cmd", "renamed", "新标题", "新内容")
	if err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if renamed.Name != "renamed" || renamed.Title != "新标题" || renamed.CreatedAt != sc.CreatedAt {
		t.Fatalf("unexpected renamed shortcut: %+v", renamed)
	}
	names := map[string]bool{}
	for _, c := range svc.Shortcuts() {
		names[c.Name] = true
	}
	if names["my-cmd"] || !names["renamed"] {
		t.Fatalf("rename left stale entry: %v", names)
	}
	if saved, _ := st.LoadShortcuts(); len(saved) != len(defs)+1 {
		t.Fatalf("persisted shortcuts = %d, want %d", len(saved), len(defs)+1)
	}

	if !svc.DeleteShortcut("renamed") || svc.DeleteShortcut("renamed") {
		t.Fatal("DeleteShortcut should succeed once")
	}
	// Remove a default and restore it.
	if !svc.DeleteShortcut("translate") {
		t.Fatal("expected translate to exist")
	}
	svc.ResetShortcuts()
	restored := false
	for _, c := range svc.Shortcuts() {
		if c.Name == "translate" {
			restored = true
		}
	}
	if !restored {
		t.Fatal("ResetShortcuts did not restore the default")
	}
}

func TestSessionRefStripsHiddenBlocks(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	seedSession(svc, "s1",
		model.Message{ID: "1", Role: model.RoleUser, Status: model.StatusOK,
			Fragments: []model.Fragment{{Type: model.FragRequest,
				Content: model.WithHiddenBlocks(model.MemoryBlock([]string{"住在杭州"}), "怎么学习 Go")}}},
		model.Message{ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusOK,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "先看官方教程"}}},
	)
	ref, ok := svc.SessionRef("s1")
	if !ok {
		t.Fatal("SessionRef failed")
	}
	if ref.Title != "T" {
		t.Fatalf("title = %q", ref.Title)
	}
	if !strings.Contains(ref.Text, "用户：怎么学习 Go") || !strings.Contains(ref.Text, "助手：先看官方教程") {
		t.Fatalf("excerpt = %q", ref.Text)
	}
	if strings.Contains(ref.Text, model.MemoryBlockStart) || strings.Contains(ref.Text, "长期记忆") {
		t.Fatalf("hidden blocks leaked into excerpt: %q", ref.Text)
	}
	if _, ok := svc.SessionRef(""); ok {
		t.Fatal("empty id must fail")
	}
	if _, ok := svc.SessionRef("missing"); ok {
		t.Fatal("unknown session must fail")
	}
	seedSession(svc, "s-empty")
	if _, ok := svc.SessionRef("s-empty"); ok {
		t.Fatal("session without messages must fail")
	}
}

func TestConversationExcerptKeepsRecentWithinBudget(t *testing.T) {
	var list []model.Message
	for i := 0; i < 30; i++ {
		list = append(list,
			model.Message{Role: model.RoleUser, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "问题" + strings.Repeat("甲", 20)}}},
			model.Message{Role: model.RoleAssistant, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "回答" + strings.Repeat("乙", 20)}}},
		)
	}
	out := conversationExcerpt(list, 500)
	if n := len([]rune(out)); n > 500 {
		t.Fatalf("excerpt exceeds budget: %d runes", n)
	}
	if !strings.Contains(out, "助手：") {
		t.Fatalf("excerpt missing recent turns: %q", out)
	}
	long := []model.Message{{Role: model.RoleUser, Fragments: []model.Fragment{{Type: model.FragRequest, Content: strings.Repeat("长", 800)}}}}
	one := conversationExcerpt(long, 100)
	if n := len([]rune(one)); n > 101 {
		t.Fatalf("single message not trimmed: %d runes", n)
	}
	if conversationExcerpt(nil, 100) != "" {
		t.Fatal("empty input must yield empty excerpt")
	}
}

func TestMemoriesAndShortcutsSurviveRestart(t *testing.T) {
	ft := &fakeTransport{}
	svc, st := newTestService(t, ft)
	if _, ok := svc.AddMemory("住在杭州西湖区"); !ok {
		t.Fatal("AddMemory failed")
	}
	if _, err := svc.SaveShortcut("", "mycmd", "标题", "内容"); err != nil {
		t.Fatalf("SaveShortcut failed: %v", err)
	}
	svc2 := New(st, &fakeTransport{})
	if got := svc2.Memories(); len(got) != 1 || got[0].Content != "住在杭州西湖区" {
		t.Fatalf("memories after restart = %+v", got)
	}
	found := false
	for _, c := range svc2.Shortcuts() {
		if c.Name == "mycmd" && c.Title == "标题" && c.Body == "内容" {
			found = true
		}
	}
	if !found {
		t.Fatalf("shortcut missing after restart: %+v", svc2.Shortcuts())
	}
}

func TestFetchSessionRefFallsBackToServerHistory(t *testing.T) {
	ft := &fakeTransport{
		history: map[string]transport.History{
			"s-remote": {
				Session: model.Session{ID: "s-remote", Title: "远程会话"},
				Messages: []model.Message{
					{ID: "1", Role: model.RoleUser, Status: model.StatusOK,
						Fragments: []model.Fragment{{Type: model.FragRequest,
							Content: model.WithHiddenBlocks(model.MemoryBlock([]string{"住在杭州"}), "远程提问")}}},
					{ID: "2", ParentID: "1", Role: model.RoleAssistant, Status: model.StatusOK,
						Fragments: []model.Fragment{{Type: model.FragResponse, Content: "远程回答"}}},
				},
			},
		},
	}
	svc, _ := newTestService(t, ft)
	// Local cache is empty, so the service must read the server history.
	ref, ok := svc.FetchSessionRef(context.Background(), "s-remote")
	if !ok {
		t.Fatal("FetchSessionRef failed for a remote session")
	}
	if ref.Title != "远程会话" {
		t.Fatalf("title = %q, want 远程会话", ref.Title)
	}
	if !strings.Contains(ref.Text, "用户：远程提问") || !strings.Contains(ref.Text, "助手：远程回答") {
		t.Fatalf("excerpt = %q", ref.Text)
	}
	if strings.Contains(ref.Text, model.MemoryBlockStart) || strings.Contains(ref.Text, "长期记忆") {
		t.Fatalf("hidden blocks leaked into remote excerpt: %q", ref.Text)
	}
	if _, ok := svc.FetchSessionRef(context.Background(), "missing"); ok {
		t.Fatal("unknown session must fail")
	}
	if _, ok := svc.FetchSessionRef(context.Background(), ""); ok {
		t.Fatal("empty id must fail")
	}
	// Cached local conversations are served without touching the transport.
	seedSession(svc, "s-local",
		model.Message{ID: "9", Role: model.RoleUser, Status: model.StatusOK,
			Fragments: []model.Fragment{{Type: model.FragRequest, Content: "本地问题"}}},
	)
	local, ok := svc.FetchSessionRef(context.Background(), "s-local")
	if !ok || !strings.Contains(local.Text, "本地问题") {
		t.Fatalf("local ref = %+v ok=%v", local, ok)
	}
}

func TestMemoryCandidatesIgnoreShortcutPromptBodies(t *testing.T) {
	raw := model.WithShortcutPrompt(
		model.ShortcutPromptBlock("请将下面的内容翻译成中文（如果原文是中文则翻译成英文），保持原意与语气，只输出译文：\n我住在杭州，喜欢喝美式咖啡。"),
		"今天也想聊聊旅行计划",
	)
	got := extractMemoryCandidates(raw, true)
	for _, c := range got {
		if strings.Contains(c, "翻译") || strings.Contains(c, "杭州") || strings.Contains(c, "美式") {
			t.Fatalf("shortcut template leaked into memory candidates: %#v", got)
		}
	}
	// User text outside the template is still eligible.
	raw = model.WithShortcutPrompt(model.ShortcutPromptBlock("请用要点总结下面的内容："), "记住：我下个月打算去新疆玩")
	got = extractMemoryCandidates(raw, true)
	if len(got) == 0 {
		t.Fatal("user text outside the shortcut template should still be extracted")
	}
}
