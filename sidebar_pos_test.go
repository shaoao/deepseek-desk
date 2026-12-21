package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestSidebarButtonClearOfTrafficLights(t *testing.T) {
	a := seededApp(false)
	a.settings.SidebarOpen = false // 隐藏侧栏
	a.activeID = ""
	a.convs = nil
	tt := ui.NewTester(func(c *ui.Context) { a.view(c) }, 1180, 800)
	tt.Frame()
	r, ok := tt.Find("显示或隐藏侧栏  ⌘\\")
	if !ok {
		t.Fatal("未找到侧栏切换按钮")
	}
	t.Logf("侧栏隐藏时按钮 x=%.1f y=%.1f w=%.1f", r.X, r.Y, r.W)
	if r.X < 70 {
		t.Fatalf("侧栏按钮 x=%.1f 仍被红绿灯遮挡（需 >=70）", r.X)
	}
}
