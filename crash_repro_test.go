package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// clickLabel 找到文本对应的矩形并点击其中心。
func clickLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Logf("未找到文本 %q", label)
		return
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
}

// TestSettingsClickNoPanic 回归：逐个点击设置页所有 tab 与控件，
// 确保 backdrop 不抢走卡片内的点击、面板不被误关闭、无 panic。
func TestSettingsClickNoPanic(t *testing.T) {
	for _, loggedIn := range []bool{false, true} {
		name := "未登录"
		if loggedIn {
			name = "已登录"
		}
		t.Run(name, func(t *testing.T) {
			a := seededApp(false)
			a.showSettings = true
			a.keyOK = loggedIn
			if loggedIn {
				a.apiKey = "web-token-test"
			} else {
				a.apiKey = ""
			}

			tt := ui.NewTester(func(c *ui.Context) { a.view(c) }, 1180, 800)
			tt.Frame()

			for i, tab := range settingsTabs {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Fatalf("点击 tab %q 时 panic: %v", tab.Title, r)
						}
					}()
					clickLabel(t, tt, tab.Title)
					if !a.showSettings {
						t.Fatalf("点击 tab %q 后面板被关闭（backdrop 抢走点击）", tab.Title)
					}
					if a.settingsTab != i {
						t.Fatalf("点击 tab %q 后未切换（当前 %d）", tab.Title, a.settingsTab)
					}
				}()
			}
		})
	}
}
