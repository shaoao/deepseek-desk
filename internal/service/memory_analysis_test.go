package service

import (
	"context"
	"strings"
	"testing"

	"deepmac/internal/model"
)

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

// Local distillation must never create a hidden server session or send an
// extra completion: the whole point is removing that traffic.
func TestMaybeAnalyzeMemoriesRunsLocallyWithoutServerCalls(t *testing.T) {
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
	waitFor(t, "memory distilled", func() bool {
		got := svc.Memories()
		return len(got) == 1 && got[0].Source == model.MemorySourceAuto
	})
	got := svc.Memories()
	if got[0].Content != "喜欢喝美式咖啡，不加糖" {
		t.Fatalf("distilled = %q", got[0].Content)
	}
	ft.mu.Lock()
	calls, streams, deleted := ft.createCalls, ft.lastStream, len(ft.deleted)
	ft.mu.Unlock()
	if calls != 0 || streams != nil || deleted != 0 {
		t.Fatalf("local distillation touched the server: createCalls=%d lastStream=%v deleted=%d", calls, streams != nil, deleted)
	}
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
	if n := len(svc.Memories()); n != 0 {
		t.Fatalf("no memory should be written when auto is off: %+v", svc.Memories())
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
