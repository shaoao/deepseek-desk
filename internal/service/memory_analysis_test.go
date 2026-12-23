package service

import (
	"context"
	"strings"
	"testing"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

func TestTruncateRunes(t *testing.T) {
	if got := truncateRunes("  短文本  ", 10); got != "短文本" {
		t.Fatalf("truncateRunes short = %q", got)
	}
	if got := truncateRunes("一二三四五六", 3); got != "一二三…" {
		t.Fatalf("truncateRunes long = %q", got)
	}
	if got := truncateRunes("abc", 0); got != "abc" {
		t.Fatalf("truncateRunes n=0 = %q", got)
	}
}

func TestBuildMemoryAnalysisPrompt(t *testing.T) {
	existing := []string{"喜欢喝美式", strings.Repeat("旧", 90)}
	user := strings.Repeat("问", memoryAnalysisUserLen+20)
	assist := strings.Repeat("答", memoryAnalysisAssistLen+20)
	p := buildMemoryAnalysisPrompt(existing, user, assist)
	if !strings.Contains(p, "已有记忆：") || !strings.Contains(p, "1. 喜欢喝美式") {
		t.Fatalf("prompt missing existing memories:\n%s", p)
	}
	if strings.Contains(p, strings.Repeat("旧", 71)) {
		t.Fatalf("existing memory not truncated to 70 runes")
	}
	if !strings.Contains(p, strings.Repeat("问", memoryAnalysisUserLen)+"…") {
		t.Fatalf("user message not truncated")
	}
	if !strings.Contains(p, strings.Repeat("答", memoryAnalysisAssistLen)+"…") {
		t.Fatalf("assistant answer not truncated")
	}
	if strings.Contains(p, strings.Repeat("问", memoryAnalysisUserLen+1)) {
		t.Fatalf("user message leaked past budget")
	}
	if !strings.Contains(p, "JSON 操作数组") || !strings.Contains(p, `"op":"delete"`) || !strings.Contains(p, `"op":"update"`) {
		t.Fatalf("prompt missing operation format rules:\n%s", p)
	}
	empty := buildMemoryAnalysisPrompt(nil, "你好", "在的")
	if strings.Contains(empty, "已有记忆：") {
		t.Fatalf("empty library should omit the existing section:\n%s", empty)
	}
	if !strings.Contains(empty, "JSON 操作数组") || !strings.Contains(empty, "你好") || !strings.Contains(empty, "在的") {
		t.Fatalf("prompt missing format rules or content:\n%s", empty)
	}
}

func TestParseMemoryAnalysis(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []memoryOp
	}{
		{
			name: "json array",
			raw:  `["喜欢喝美式咖啡","住在杭州"]`,
			want: []memoryOp{{Op: "add", Content: "喜欢喝美式咖啡"}, {Op: "add", Content: "住在杭州"}},
		},
		{
			name: "fenced json",
			raw:  "```json\n[\"用 Go 写后端\", \"常用 VS Code\"]\n```",
			want: []memoryOp{{Op: "add", Content: "用 Go 写后端"}, {Op: "add", Content: "常用 VS Code"}},
		},
		{
			name: "object array",
			raw:  `[{"content":"喜欢简洁的回答"},{"text":"偏好中文交流"}]`,
			want: []memoryOp{{Op: "add", Content: "喜欢简洁的回答"}, {Op: "add", Content: "偏好中文交流"}},
		},
		{
			name: "ops array",
			raw:  `[{"op":"add","content":"住在杭州"},{"op":"delete","target":"喜欢喝美式"},{"op":"update","target":"常用 VS Code","content":"常用 GoLand"}]`,
			want: []memoryOp{
				{Op: "add", Content: "住在杭州"},
				{Op: "delete", Target: "喜欢喝美式"},
				{Op: "update", Target: "常用 VS Code", Content: "常用 GoLand"},
			},
		},
		{
			name: "cancellation is never added",
			raw:  `[{"op":"add","content":"用户已取消刚才的要求"},{"op":"add","content":"用户喜欢喝美式"}]`,
			want: []memoryOp{{Op: "add", Content: "用户喜欢喝美式"}},
		},
		{
			name: "this turn instructions filtered",
			raw:  `["用户要求这次用表格回答","用户常用 macOS"]`,
			want: []memoryOp{{Op: "add", Content: "用户常用 macOS"}},
		},
		{
			name: "prose around json",
			raw:  "分析结果如下：\n[\"喜欢跑步\"]\n以上。",
			want: []memoryOp{{Op: "add", Content: "喜欢跑步"}},
		},
		{
			name: "line fallback",
			raw:  "1. 喜欢喝美式\n- 住在杭州\n• 常用 macOS\n记忆：偏好深色模式",
			want: []memoryOp{{Op: "add", Content: "喜欢喝美式"}, {Op: "add", Content: "住在杭州"}, {Op: "add", Content: "常用 macOS"}},
		},
		{
			name: "dedupe and cap",
			raw:  `["喜欢喝美式","喜欢喝美式。","住在杭州","常用 macOS","偏好深色模式"]`,
			want: []memoryOp{{Op: "add", Content: "喜欢喝美式"}, {Op: "add", Content: "住在杭州"}, {Op: "add", Content: "常用 macOS"}},
		},
		{
			name: "empty array",
			raw:  "[]",
			want: nil,
		},
		{
			name: "none word",
			raw:  "无",
			want: nil,
		},
		{
			name: "blank",
			raw:  "   ",
			want: nil,
		},
	}
	for _, tc := range cases {
		got := parseMemoryAnalysis(tc.raw)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: parseMemoryAnalysis(%q) = %#v, want %#v", tc.name, tc.raw, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: item %d = %#v, want %#v", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

func TestApplyMemoryOpsDeleteUpdateAdd(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	svc.AddMemory("喜欢喝美式咖啡")
	svc.AddMemory("常用 VS Code")
	svc.AddMemory("住在杭州")
	res := svc.applyMemoryOps([]memoryOp{
		{Op: "delete", Target: "2"}, // by 1-based index → 常用 VS Code
		{Op: "update", Target: "住在杭州", Content: "住在杭州西湖区"},
		{Op: "add", Content: "用户已取消刚才的记忆"}, // must be ignored
		{Op: "add", Content: "偏好深色模式"},
	})
	if len(res.Deleted) != 1 || res.Deleted[0].Content != "常用 VS Code" {
		t.Fatalf("deleted = %+v", res.Deleted)
	}
	if len(res.Updated) != 1 || res.Updated[0].Content != "住在杭州西湖区" {
		t.Fatalf("updated = %+v", res.Updated)
	}
	if len(res.Added) != 1 || res.Added[0].Content != "偏好深色模式" {
		t.Fatalf("added = %+v", res.Added)
	}
	got := svc.Memories()
	if len(got) != 3 {
		t.Fatalf("memories = %+v", got)
	}
	for _, m := range got {
		if strings.Contains(m.Content, "取消") {
			t.Fatalf("cancellation leaked into memories: %+v", m)
		}
	}
	saved, err := st.LoadMemories()
	if err != nil || len(saved) != 3 {
		t.Fatalf("persisted = %d, err=%v", len(saved), err)
	}
}

func TestApplyMemoryOpsDeletesCancelledMemory(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	svc.AddMemory("喜欢喝美式咖啡")
	res := svc.applyMemoryOps([]memoryOp{{Op: "delete", Target: "喜欢喝美式咖啡"}})
	if len(res.Deleted) != 1 || len(svc.Memories()) != 0 {
		t.Fatalf("cancel should delete memory: res=%+v left=%+v", res, svc.Memories())
	}
}

func TestResolveMemoryTargetsPinsIndexToID(t *testing.T) {
	ops := []memoryOp{
		{Op: "delete", Target: "2"},
		{Op: "update", Target: "第1条", Content: "新内容"},
		{Op: "delete", Target: "喜欢喝美式"},
		{Op: "add", Content: "住在杭州"},
	}
	got := resolveMemoryTargets(ops, []string{"mem-a", "mem-b"})
	if got[0].Target != "mem-b" || got[1].Target != "mem-a" {
		t.Fatalf("index targets not resolved: %+v", got)
	}
	if got[2].Target != "喜欢喝美式" || got[3].Op != "add" {
		t.Fatalf("text/add targets changed: %+v", got)
	}
	// A concurrent prepend must not redirect a resolved id to another item.
	svc, _ := newTestService(t, &fakeTransport{})
	m1, _ := svc.AddMemory("喜欢喝美式咖啡")
	m2, _ := svc.AddMemory("常用 VS Code")
	svc.AddMemory("住在杭州")
	ops2 := resolveMemoryTargets([]memoryOp{{Op: "delete", Target: "1"}}, []string{m1.ID, m2.ID})
	svc.applyMemoryOps(ops2)
	left := svc.Memories()
	for _, m := range left {
		if m.ID == m1.ID {
			t.Fatalf("resolved target should delete original first memory: %+v", left)
		}
	}
}

func TestAddAutoMemoriesRespectsSettingsAndDuplicates(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	if _, ok := svc.AddMemory("喜欢喝美式咖啡"); !ok {
		t.Fatal("seed memory failed")
	}
	added := svc.addAutoMemories([]string{"喜欢喝美式咖啡。", "住在杭州西湖区", "   ", "常用 Go 写后端", "偏好深色模式"})
	if len(added) != memoryAnalysisMaxNew {
		t.Fatalf("added = %+v, want %d", added, memoryAnalysisMaxNew)
	}
	if added[0].Content != "住在杭州西湖区" || added[0].Source != model.MemorySourceAuto {
		t.Fatalf("first added = %+v", added[0])
	}
	if added[1].Content != "常用 Go 写后端" || added[2].Content != "偏好深色模式" {
		t.Fatalf("added order = %+v", added)
	}
	if got := svc.Memories(); len(got) != 1+memoryAnalysisMaxNew {
		t.Fatalf("memories = %+v, want %d", got, 1+memoryAnalysisMaxNew)
	}
	saved, err := st.LoadMemories()
	if err != nil || len(saved) != 1+memoryAnalysisMaxNew {
		t.Fatalf("persisted memories = %d, err=%v", len(saved), err)
	}

	svc.PatchSettings(func(set *model.Settings) { set.MemoryEnabled = false })
	if got := svc.addAutoMemories([]string{"住在上海浦东"}); len(got) != 0 {
		t.Fatalf("disabled memory should not add: %+v", got)
	}
}

func TestMaybeAnalyzeMemoriesUsesHiddenSessionAndDeletesIt(t *testing.T) {
	ft := &fakeTransport{
		user:       model.User{ID: "u1"},
		createSess: model.Session{ID: "s-hidden", Title: "临时"},
	}
	svc, _ := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	svc.PatchSettings(func(set *model.Settings) { set.MemoryAuto = true })
	svc.maybeAnalyzeMemories("我喜欢喝美式咖啡，不加糖", "好的，已经了解你的口味。")
	waitFor(t, "completion started", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		return ft.lastStream != nil
	})
	ft.mu.Lock()
	req := ft.lastReq
	stream := ft.lastStream
	ft.mu.Unlock()
	if req.SessionID != "s-hidden" || req.Thinking || req.Search {
		t.Fatalf("unexpected request: %+v", req)
	}
	if !strings.Contains(req.Prompt, "我喜欢喝美式咖啡") {
		t.Fatalf("prompt missing user text:\n%s", req.Prompt)
	}
	// The temporary conversation must never leak into the visible list.
	for _, s := range svc.Snapshot().Sessions {
		if s.ID == "s-hidden" {
			t.Fatal("hidden analysis session leaked into snapshot")
		}
	}
	stream.ch <- transport.StreamEvent{Kind: transport.EvFrag, FragTyp: model.FragResponse, Op: "append", Text: `["喜欢喝美式咖啡不加糖"]`}
	stream.ch <- transport.StreamEvent{Kind: transport.EvClose}
	waitFor(t, "memory distilled", func() bool {
		got := svc.Memories()
		return len(got) == 1 && got[0].Source == model.MemorySourceAuto
	})
	waitFor(t, "hidden session deleted", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		for _, id := range ft.deleted {
			if id == "s-hidden" {
				return true
			}
		}
		return false
	})
	waitFor(t, "analysis finished", func() bool {
		svc.mu.RLock()
		defer svc.mu.RUnlock()
		return !svc.memAnalyzing && len(svc.hiddenSessions) == 0
	})
}

func TestMaybeAnalyzeMemoriesSkipsWhenDisabled(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}, createSess: model.Session{ID: "s-hidden"}}
	svc, _ := newTestService(t, ft)
	_ = svc.CheckAuth(context.Background())
	svc.PatchSettings(func(set *model.Settings) { set.MemoryAuto = false })
	svc.maybeAnalyzeMemories("我喜欢喝美式咖啡", "好的。")
	ft.mu.Lock()
	calls := ft.createCalls
	ft.mu.Unlock()
	if calls != 0 {
		t.Fatalf("analysis should not start when MemoryAuto is off: createCalls=%d", calls)
	}
}

func TestMemoryRejectsCodeAndKeepsPlainText(t *testing.T) {
	bad := []string{
		"```bash\ncurl -s https://example.com | jq .\n```",
		"运行 npm install && npm run build 安装依赖",
		"function hello() { return 1 }",
		"const a = {b: 1}; console.log(a)",
		strings.Repeat("很长的记忆内容", 20),
	}
	for _, s := range bad {
		if c, ok := validMemoryContent(s); ok {
			t.Fatalf("code/complex content accepted as memory: %q", c)
		}
	}
	if c, ok := validMemoryContent("用户住在杭州，喜欢喝美式咖啡"); !ok || c == "" {
		t.Fatalf("plain fact rejected: %q ok=%v", c, ok)
	}
	if got := MemoryDisplayText("```js\nconst a = 1\n``` 喜欢 **简洁** 的回答"); got != "喜欢 简洁 的回答" {
		t.Fatalf("MemoryDisplayText = %q", got)
	}
	if got := MemoryDisplayText("```bash\nls -la\n```"); got != "" {
		t.Fatalf("code-only memory should be hidden, got %q", got)
	}
	kept, removed := pruneInvalidAutoMemories([]model.Memory{
		{ID: "a", Content: "```bash\nls -la\n```", Source: model.MemorySourceAuto},
		{ID: "b", Content: "用户住在杭州", Source: model.MemorySourceAuto},
		{ID: "c", Content: "```bash\nls -la\n```", Source: model.MemorySourceManual},
	})
	if len(removed) != 1 || removed[0].ID != "a" || len(kept) != 2 {
		t.Fatalf("prune kept=%+v removed=%+v", kept, removed)
	}
}
