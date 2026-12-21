package main

import (
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// repoURL 是项目仓库地址（关于页面展示）。
const repoURL = "https://github.com/shaoao/deepseek-desk"

func main() {
	var a *app
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			dir = ""
		}
		key := loadStoredKey()
		client := newWebClient(key)
		a = newApp(nil, dir, client, key)
		a.useKeychain = true
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "DeepSeek",
			Width:                1120,
			Height:               780,
			MinWidth:             880,
			MinHeight:            580,
			StateKey:             "main",
			TitleBarStyle:        mygo.TitleBarHiddenInset,
			TrafficLightPosition: &mygo.Point{X: 18, Y: 20},
			Vibrancy:             mygo.VibrancySidebar,
			Content:              ui.View(a.view),
		})
		if a.apiKey != "" {
			a.keyOK = true
			a.loadSessions()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// loadStoredKey 优先读取环境变量，其次读取 macOS 钥匙串。
func loadStoredKey() string {
	if v := strings.TrimSpace(os.Getenv("DEEPSEEK_WEB_TOKEN")); v != "" {
		return v
	}
	data, err := mygo.Secrets.Get("deepseek-web-token")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// storeKey 把网页会话令牌写入 macOS 钥匙串。
func storeKey(v string) error {
	if strings.TrimSpace(v) == "" {
		return mygo.Secrets.Delete("deepseek-web-token")
	}
	return mygo.Secrets.Set("deepseek-web-token", []byte(v))
}
