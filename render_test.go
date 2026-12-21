package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func sampleConversation() *Conversation {
	now := time.Now()
	conv := &Conversation{
		ID:        "c-sample",
		Title:     "解释一下 Go 的并发模型",
		CreatedAt: now.Add(-10 * time.Minute),
		UpdatedAt: now.Add(-2 * time.Minute),
		Model:     "deepseek-flash",
		Thinking:  true,
		Effort:    "high",
		WebSearch: true,
	}
	conv.Messages = []*Message{
		{ID: "m-u1", Role: roleUser, Content: "请用通俗的语言解释 Go 的 goroutine 和 channel，并给一个简单的例子。", CreatedAt: now.Add(-9 * time.Minute)},
		{
			ID: "m-a1", Role: roleAssistant, Model: "deepseek-flash",
			Reasoning: "用户想了解 Go 的并发模型。我应该先解释 goroutine 的调度，再说明 channel 的通信方式，最后给一个能运行的例子。",
			Content: "Go 的并发模型可以概括为：**用通信来共享内存，而不是共享内存来通信**。\n\n" +
				"### 两个核心概念\n\n" +
				"1. **Goroutine**：由 Go 运行时调度的轻量级线程，初始栈只有几 KB，可以轻松创建成千上万个。\n" +
				"2. **Channel**：带类型的管道，用于在 goroutine 之间安全地传递数据。\n\n" +
				"### 一个简单的例子\n\n" +
				"```go\nfunc worker(id int, jobs <-chan int, results chan<- int) {\n    for j := range jobs {\n        results <- j * 2\n    }\n}\n```\n\n" +
				"| 特性 | Goroutine | 操作系统线程 |\n| --- | --- | --- |\n| 栈大小 | 动态增长 | 固定（通常 1–8 MB） |\n| 切换成本 | 很低 | 较高 |\n\n" +
				"> 提示：使用 `go run` 即可运行上面的示例。",
			ThinkingMs: 3200,
			SearchQueries: []string{"Go goroutine 调度原理"},
			Sources: []Source{
				{Title: "Go 并发编程指南", URL: "https://go.dev/doc/effective_go", SiteName: "go.dev", Snippet: "Go 的并发原语让编写高并发程序变得更加容易。"},
				{Title: "Effective Go", URL: "https://go.dev/doc/effective_go#concurrency", SiteName: "go.dev"},
			},
			Usage: &Usage{PromptTokens: 128, CompletionTokens: 356, TotalTokens: 484},
		},
	}
	return conv
}

func seededApp(dark bool) *app {
	a := newApp(nil, "", &fakeBackend{}, "sk-test-key")
	a.testDark = dark
	a.welcomeAt = time.Now().Add(-2 * time.Second)
	sample := sampleConversation()
	older := &Conversation{
		ID: "c-old", Title: "帮我写一封项目延期的邮件", Model: "deepseek-flash",
		CreatedAt: time.Now().Add(-26 * time.Hour), UpdatedAt: time.Now().Add(-26 * time.Hour),
		Messages: []*Message{{ID: "m-old1", Role: roleUser, Content: "帮我写一封邮件", CreatedAt: time.Now().Add(-26 * time.Hour)}},
	}
	a.convs = []*Conversation{sample, older}
	a.activeID = sample.ID
	a.balance = &BalanceInfo{IsAvailable: true, Infos: []BalanceEntry{{Currency: "CNY", Total: "42.50", ToppedUp: "40.00", Granted: "2.50"}}}
	return a
}

func shot(t *testing.T, name string, a *app, w, h int, advance time.Duration) {
	t.Helper()
	dir := os.Getenv("SHOTS_DIR")
	if dir == "" {
		return
	}
	tt := ui.NewTester(func(c *ui.Context) { a.view(c) }, w, h)
	if advance > 0 {
		tt.Advance(advance)
	}
	tt.Frame()
	img := tt.Image()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestRenderShots(t *testing.T) {
	if os.Getenv("SHOTS_DIR") == "" {
		t.Skip("设置 SHOTS_DIR 后生成界面截图")
	}

	// 欢迎页
	for _, dark := range []bool{false, true} {
		a := seededApp(dark)
		a.activeID = ""
		a.convs = nil
		name := "01-welcome-light"
		if dark {
			name = "02-welcome-dark"
		}
		shot(t, name, a, 1180, 800, 2*time.Second)
	}

	// 对话页
	for _, dark := range []bool{false, true} {
		a := seededApp(dark)
		name := "03-chat-light"
		if dark {
			name = "04-chat-dark"
		}
		shot(t, name, a, 1180, 800, 2*time.Second)
	}

	// 对话页：展开来源
	a := seededApp(false)
	a.sourcesOpen["m-a1"] = true
	a.reasoningOpen["m-a1"] = true
	a.reasoningTouched["m-a1"] = true
	shot(t, "05-chat-sources", a, 1180, 800, 2*time.Second)

	// 模型选择弹出层
	a = seededApp(false)
	a.modelMenuOpen = true
	shot(t, "06-model-menu", a, 1180, 800, 2*time.Second)

	// 设置面板
	for i, name := range []string{"07-settings-account", "08-settings-model", "09-settings-appearance", "10-settings-voice", "11-settings-search", "12-settings-about"} {
		a = seededApp(i%2 == 1)
		a.openSettings(i)
		shot(t, name, a, 1180, 800, 2*time.Second)
	}

	// 命令面板
	a = seededApp(false)
	a.palette.Open = true
	a.palette.Query = "导出"
	shot(t, "13-command", a, 1180, 800, 2*time.Second)

	// 窄窗口
	a = seededApp(true)
	a.settings.SidebarOpen = false
	shot(t, "14-narrow-dark", a, 900, 640, 2*time.Second)
}
