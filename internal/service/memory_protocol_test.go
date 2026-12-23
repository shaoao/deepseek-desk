package service

import (
	"strings"
	"testing"

	"deepmac/internal/model"
)

func TestParseAssistantMemoryOpsShapes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []memoryOp
	}{
		{
			name: "canonical",
			raw:  "答案\n" + model.MemoryOpsStart + "\n{\"ops\":[{\"op\":\"add\",\"content\":\"计划明年去新疆\"},{\"op\":\"delete\",\"target\":\"住在杭州\"}]}\n" + model.MemoryOpsEnd,
			want: []memoryOp{{Op: "add", Content: "计划明年去新疆"}, {Op: "delete", Target: "住在杭州"}},
		},
		{
			name: "aliases and fenced payload",
			raw:  "答案\n" + model.MemoryOpsStart + "\n```json\n{\"operations\":[{\"action\":\"remember\",\"text\":\"对花生过敏\"},{\"type\":\"forget\",\"keyword\":\"新疆\"}]}\n```\n" + model.MemoryOpsEnd,
			want: []memoryOp{{Op: "add", Content: "对花生过敏"}, {Op: "delete", Target: "新疆"}},
		},
		{
			name: "shorthand groups",
			raw:  "答案\n" + model.MemoryOpsTagOpen + `{"add":["喜欢喝美式咖啡"],"delete":["常用 VS Code"],"update":{"住在杭州":"住在上海"}}` + model.MemoryOpsTagClose,
			want: []memoryOp{{Op: "add", Content: "喜欢喝美式咖啡"}, {Op: "delete", Target: "常用 VS Code"}, {Op: "update", Target: "住在杭州", Content: "住在上海"}},
		},
		{
			name: "single op object",
			raw:  "答案\n" + model.MemoryOpsStart + `{"op":"add","content":"计划明年去新疆"}` + model.MemoryOpsEnd,
			want: []memoryOp{{Op: "add", Content: "计划明年去新疆"}},
		},
		{
			name: "fenced memory fallback",
			raw:  "答案\n```memory\n{\"ops\":[{\"op\":\"delete\",\"target\":\"*\"}]}\n```",
			want: []memoryOp{{Op: "delete", Target: "*"}},
		},
	}
	for _, tc := range cases {
		got := parseAssistantMemoryOps(tc.raw)
		if len(got) != len(tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s[%d]: got %+v, want %+v", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

func TestParseAssistantMemoryOpsIgnoresMalformedAndEmpty(t *testing.T) {
	if got := parseAssistantMemoryOps("普通回答"); len(got) != 0 {
		t.Fatalf("plain answer parsed ops: %+v", got)
	}
	bad := "答案\n" + model.MemoryOpsStart + "\n{not json}\n" + model.MemoryOpsEnd
	if got := parseAssistantMemoryOps(bad); len(got) != 0 {
		t.Fatalf("malformed JSON parsed ops: %+v", got)
	}
	empty := "答案\n" + model.MemoryOpsStart + "\n{\"ops\":[]}\n" + model.MemoryOpsEnd
	if got := parseAssistantMemoryOps(empty); len(got) != 0 {
		t.Fatalf("empty ops parsed: %+v", got)
	}
}

func TestApplyAssistantMemoryOpsDedupeAndDeleteAll(t *testing.T) {
	svc, st := newTestService(t, &fakeTransport{})
	svc.AddMemory("用户住在杭州")
	raw := "答案\n" + model.MemoryOpsStart + "\n" +
		`{"ops":[{"op":"add","content":"住在杭州"},{"op":"add","content":"计划明年去新疆"},{"op":"add","content":"用户住在杭州。"}]}` +
		"\n" + model.MemoryOpsEnd
	res := svc.applyAssistantMemoryOps(raw)
	if len(res.Added) != 1 || res.Added[0].Content != "计划明年去新疆" {
		t.Fatalf("dedupe failed: %+v memories=%+v", res, svc.Memories())
	}
	raw = "答案\n" + model.MemoryOpsStart + "\n" + `{"ops":[{"op":"delete","target":"*"}]}` + "\n" + model.MemoryOpsEnd
	res = svc.applyAssistantMemoryOps(raw)
	if len(res.Deleted) != 2 || len(svc.Memories()) != 0 {
		t.Fatalf("delete all failed: %+v left=%+v", res, svc.Memories())
	}
	if saved, _ := st.LoadMemories(); len(saved) != 0 {
		t.Fatalf("delete all not persisted: %+v", saved)
	}
}

func TestDeleteMemoryMatchesSemanticAndMultiple(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	svc.AddMemory("计划明年去新疆")
	svc.AddMemory("喜欢吃新疆大盘鸡")
	svc.AddMemory("喜欢喝美式咖啡")
	raw := "答案\n" + model.MemoryOpsStart + "\n" + `{"ops":[{"op":"delete","target":"关于新疆的记忆"}]}` + "\n" + model.MemoryOpsEnd
	res := svc.applyAssistantMemoryOps(raw)
	if len(res.Deleted) != 2 {
		t.Fatalf("expected both Xinjiang memories deleted, got %+v left=%+v", res, svc.Memories())
	}
	// Paraphrased target with no shared keyword should still find its match.
	svc2, _ := newTestService(t, &fakeTransport{})
	svc2.AddMemory("计划明年去新疆")
	svc2.AddMemory("对花生过敏")
	idx := svc2.matchMemoryLocked("明年打算去新疆玩")
	if idx < 0 || svc2.Memories()[idx].Content != "计划明年去新疆" {
		t.Fatalf("fuzzy match failed: idx=%d memories=%+v", idx, svc2.Memories())
	}
}

func TestStripAssistantMemoryOpsCleansFragments(t *testing.T) {
	m := model.Message{
		Role: model.RoleAssistant,
		Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "思考中提到 deepmac:memops 不应被改动"},
			{Type: model.FragResponse, Content: "新疆很适合秋天去。\n\n" + model.MemoryOpsStart + "\n{\"ops\":[]}\n" + model.MemoryOpsEnd},
		},
	}
	stripAssistantMemoryOps(&m)
	if m.Fragments[0].Content != "思考中提到 deepmac:memops 不应被改动" {
		t.Fatalf("thinking fragment changed: %q", m.Fragments[0].Content)
	}
	if got := m.Text(); got != "新疆很适合秋天去。" {
		t.Fatalf("visible answer = %q", got)
	}
}

func TestMemoryTaskBlockOnlyWhenEnabled(t *testing.T) {
	svc, _ := newTestService(t, &fakeTransport{})
	svc.mu.Lock()
	on := svc.memoryOpsTaskBlockLocked()
	svc.mu.Unlock()
	if !strings.HasPrefix(on, model.MemoryTaskStart) {
		t.Fatalf("enabled task block missing: %q", on)
	}
	svc.PatchSettings(func(st *model.Settings) { st.MemoryEnabled = false })
	svc.mu.Lock()
	off := svc.memoryOpsTaskBlockLocked()
	svc.mu.Unlock()
	if off != "" {
		t.Fatalf("disabled task block should be empty: %q", off)
	}
}
