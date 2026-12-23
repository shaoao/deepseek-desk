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
	if len(added) != 3 {
		t.Fatalf("added = %+v, want 3 unique", added)
	}
	if added[0].Content != "住在杭州西湖区" || added[0].Source != model.MemorySourceAuto {
		t.Fatalf("first added = %+v", added[0])
	}
	if added[1].Content != "常用 Go 写后端" || added[2].Content != "偏好深色模式" {
		t.Fatalf("added order = %+v", added)
	}
	if got := svc.Memories(); len(got) != 4 {
		t.Fatalf("memories = %+v, want 4", got)
	}
	saved, err := st.LoadMemories()
	if err != nil || len(saved) != 4 {
		t.Fatalf("persisted memories = %d, err=%v", len(saved), err)
	}

	svc.PatchSettings(func(set *model.Settings) { set.MemoryEnabled = false })
	if got := svc.addAutoMemories([]string{"住在上海浦东"}); len(got) != 0 {
		t.Fatalf("disabled memory should not add: %+v", got)
	}
}

func TestAssistantMemoryOpsApplyFromHiddenBlock(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	svc, st := newTestService(t, ft)
	if got := svc.CheckAuth(context.Background()); got != model.AuthAuthenticated {
		t.Fatalf("auth = %v", got)
	}
	raw := "好的。\n\n" + model.MemoryOpsStart + "\n" +
		`{"ops":[{"op":"add","content":"计划明年去新疆"},{"op":"add","content":"喜欢喝美式咖啡"}]}` +
		"\n" + model.MemoryOpsEnd
	res := svc.applyAssistantMemoryOps(raw)
	if len(res.Added) != 2 || len(res.Updated) != 0 || len(res.Deleted) != 0 {
		t.Fatalf("result = %+v", res)
	}
	got := svc.Memories()
	if len(got) != 2 || got[0].Content != "喜欢喝美式咖啡" || got[0].Source != model.MemorySourceAuto {
		t.Fatalf("memories = %+v", got)
	}
	if saved, err := st.LoadMemories(); err != nil || len(saved) != 2 {
		t.Fatalf("persisted = %+v err=%v", saved, err)
	}
	snap := svc.Snapshot()
	if snap.MemoryRemembered != 2 {
		t.Fatalf("memory notice = %+v", snap)
	}
	ft.mu.Lock()
	calls, streams, deleted := ft.createCalls, ft.lastStream, len(ft.deleted)
	ft.mu.Unlock()
	if calls != 0 || streams != nil || deleted != 0 {
		t.Fatalf("memory block touched the server: calls=%d stream=%v deleted=%d", calls, streams != nil, deleted)
	}
}

func TestAssistantMemoryOpsDeleteUpdateSemantic(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	svc.AddMemory("计划明年去新疆")
	svc.AddMemory("喜欢喝美式咖啡")
	svc.AddMemory("常用 VS Code")
	raw := model.MemoryOpsStart + "\n" + `{"ops":[
		{"op":"delete","target":"关于新疆的记忆"},
		{"op":"update","target":"喜欢喝美式咖啡","content":"喜欢喝燕麦拿铁"},
		{"op":"delete","target":"VS Code"}
	]}` + "\n" + model.MemoryOpsEnd
	res := svc.applyAssistantMemoryOps(raw)
	if len(res.Deleted) != 2 || len(res.Updated) != 1 || len(res.Added) != 0 {
		t.Fatalf("result = %+v", res)
	}
	left := svc.Memories()
	if len(left) != 1 || left[0].Content != "喜欢喝燕麦拿铁" {
		t.Fatalf("left = %+v", left)
	}
	if saved, _ := st.LoadMemories(); len(saved) != 1 || saved[0].Content != "喜欢喝燕麦拿铁" {
		t.Fatalf("persisted = %+v", saved)
	}
	snap := svc.Snapshot()
	if snap.MemoryUpdated != 1 || snap.MemoryForgotten != 2 {
		t.Fatalf("memory notice = %+v", snap)
	}
}

func TestAssistantMemoryOpsDeleteAll(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	svc.AddMemory("计划明年去新疆")
	svc.AddMemory("对花生过敏")
	raw := model.MemoryOpsStart + "\n" + `{"ops":[{"op":"delete","target":"*"}]}` + "\n" + model.MemoryOpsEnd
	res := svc.applyAssistantMemoryOps(raw)
	if len(res.Deleted) != 2 || len(svc.Memories()) != 0 {
		t.Fatalf("result = %+v left = %+v", res, svc.Memories())
	}
}

func TestAssistantMemoryOpsSkipsWhenDisabled(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	svc.PatchSettings(func(set *model.Settings) { set.MemoryEnabled = false })
	raw := model.MemoryOpsStart + "\n" + `{"ops":[{"op":"add","content":"计划明年去新疆"}]}` + "\n" + model.MemoryOpsEnd
	svc.applyAssistantMemoryOps(raw)
	if n := len(svc.Memories()); n != 0 {
		t.Fatalf("no memory should be written when disabled: %+v", svc.Memories())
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
