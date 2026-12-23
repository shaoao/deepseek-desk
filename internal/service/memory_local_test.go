package service

import (
	"strings"
	"testing"

	"deepmac/internal/model"
)

func distillContent(t *testing.T, text string, existing []model.Memory) []string {
	t.Helper()
	ops := distillMemoriesLocal(text, existing)
	out := make([]string, 0, len(ops))
	for _, op := range ops {
		if op.Op == "add" || op.Op == "update" {
			out = append(out, op.Content)
		}
	}
	return out
}

func TestDistillMemoriesLocalExtractsClearFacts(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"我住在杭州，喜欢喝美式咖啡，不加糖", []string{"住在杭州", "喜欢喝美式咖啡，不加糖"}},
		{"我是后端工程师，平时用 Go 写服务", []string{"职业是后端工程师", "常用 Go 写服务"}},
		{"我喜欢喝美式咖啡", []string{"喜欢喝美式咖啡"}},
		{"今天天气不错", nil},
		{"帮我写一个函数", nil},
		{"你喜欢喝咖啡吗？", nil},
		{"为什么我住的地方这么冷", nil},
		{"记住：我对花生过敏", []string{"对花生过敏"}},
		{"我对花生过敏", []string{"对花生过敏"}},
		{"以后回答都用中文", []string{"用中文回答"}},
		{"以后都改用英文回答", []string{"用英文回答"}},
		{"我每天跑步", []string{"每天跑步"}},
		{"我的目标是今年学会 Rust", []string{"目标是今年学会 Rust"}},
		{"你可以叫我小主", []string{"叫小主"}},
		{"我叫李雷", []string{"叫李雷"}},
		{"我养了一只猫", []string{"养了一只猫"}},
		{"我不吃香菜", []string{"不吃香菜"}},
		{"我平时用 VS Code", []string{"常用 VS Code"}},
		{"我用 VS Code 写 Go", []string{"常用 VS Code 写 Go"}},
		{"我主要写 Go", []string{"主要写 Go"}},
		{"我在上海工作", []string{"在上海工作"}},
		{"我来自成都", []string{"来自成都"}},
		{"我是一名前端开发", []string{"职业是前端开发"}},
		{"记住：我住在杭州，喜欢喝美式", []string{"住在杭州", "喜欢喝美式"}},
		{"我住在杭州，现在在上海工作", []string{"住在杭州", "在上海工作"}},
		{"今天开会讨论了很多事情，明天再说", nil},
		{"```bash\nnpm install\n```", nil},
		{"https://example.com 这个网站不错", nil},
	}
	for _, tc := range cases {
		got := distillContent(t, tc.in, nil)
		if len(got) != len(tc.want) {
			t.Errorf("distill(%q) = %#v, want %#v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("distill(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestDistillMemoriesLocalReconcilesLibrary(t *testing.T) {
	existing := []model.Memory{
		{ID: "m1", Content: "住在杭州", Source: model.MemorySourceAuto},
		{ID: "m2", Content: "喜欢喝美式咖啡", Source: model.MemorySourceManual},
	}
	// Duplicate is a no-op.
	if ops := distillMemoriesLocal("我喜欢喝美式咖啡", existing); len(ops) != 0 {
		t.Fatalf("duplicate produced ops: %+v", ops)
	}
	// Unique slot: location update replaces the old line.
	ops := distillMemoriesLocal("我现在住在上海", existing)
	if len(ops) != 1 || ops[0].Op != "update" || ops[0].Target != "m1" || ops[0].Content != "住在上海" {
		t.Fatalf("location update = %+v", ops)
	}
	// Negation deletes the positive memory and records the dislike.
	ops = distillMemoriesLocal("我不喜欢喝美式咖啡了", existing)
	foundDel, foundAdd := false, false
	for _, op := range ops {
		if op.Op == "delete" && op.Target == "m2" {
			foundDel = true
		}
		if op.Op == "add" && op.Content == "不喜欢喝美式咖啡" {
			foundAdd = true
		}
	}
	if !foundDel || !foundAdd {
		t.Fatalf("negation ops = %+v", ops)
	}
	// Switching tools drops the old tool memory.
	tools := []model.Memory{{ID: "t1", Content: "常用 VS Code", Source: model.MemorySourceAuto}}
	ops = distillMemoriesLocal("我改用 GoLand 了", tools)
	foundDel = false
	for _, op := range ops {
		if op.Op == "delete" && op.Target == "t1" {
			foundDel = true
		}
	}
	if !foundDel {
		t.Fatalf("switch tool ops = %+v", ops)
	}
}

func TestDistillMemoriesLocalForgetsOnRequest(t *testing.T) {
	existing := []model.Memory{
		{ID: "m1", Content: "喜欢喝美式咖啡", Source: model.MemorySourceAuto},
		{ID: "m2", Content: "常用 VS Code", Source: model.MemorySourceAuto},
	}
	ops := distillMemoriesLocal("忘掉我喜欢喝美式咖啡这件事", existing)
	if len(ops) != 1 || ops[0].Op != "delete" || ops[0].Target != "m1" {
		t.Fatalf("explicit forget ops = %+v", ops)
	}
	ops = distillMemoriesLocal("别记了", existing)
	if len(ops) != 1 || ops[0].Op != "delete" || ops[0].Target != "m1" {
		t.Fatalf("generic forget ops = %+v", ops)
	}
	ops = distillMemoriesLocal("删掉 VS Code 那条", existing)
	if len(ops) != 1 || ops[0].Op != "delete" || ops[0].Target != "m2" {
		t.Fatalf("keyword forget ops = %+v", ops)
	}
}

func TestDistillMemoriesLocalKeepsUserStyle(t *testing.T) {
	got := distillContent(t, "以后回答都先给结论，尽量简洁", nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], "回答都先给结论") {
		t.Fatalf("style fact = %#v", got)
	}
	got = distillContent(t, "Remember that I prefer dark mode", nil)
	if len(got) != 1 || got[0] != "I prefer dark mode" {
		t.Fatalf("english fact = %#v", got)
	}
}

func TestDistillMemoriesLocalNoServerSideEffects(t *testing.T) {
	ft := &fakeTransport{user: model.User{ID: "u1"}}
	svc, _ := newTestService(t, ft)
	svc.PatchSettings(func(set *model.Settings) { set.MemoryAuto = true })
	svc.maybeAnalyzeMemories("我是后端工程师，平时用 Go 写服务，住在杭州", "好的。")
	waitFor(t, "local memories", func() bool {
		return len(svc.Memories()) >= 2
	})
	contents := map[string]bool{}
	for _, m := range svc.Memories() {
		contents[m.Content] = true
	}
	for _, want := range []string{"职业是后端工程师", "常用 Go 写服务", "住在杭州"} {
		if !contents[want] {
			t.Fatalf("missing %q in %+v", want, svc.Memories())
		}
	}
	ft.mu.Lock()
	defer ft.mu.Unlock()
	if ft.createCalls != 0 || ft.lastStream != nil || len(ft.deleted) != 0 {
		t.Fatalf("unexpected server traffic: calls=%d stream=%v deleted=%v", ft.createCalls, ft.lastStream, ft.deleted)
	}
}
