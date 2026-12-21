// Command logintool opens DeepSeek's real sign-in page in the persistent
// "deepseek" session so the account can be signed in by hand once. It uses
// the same hidden-titlebar browser chrome as DeepMac's login window.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type loginApp struct {
	mu      sync.Mutex
	win     *mygo.Window
	web     *mygo.WebView
	homeURL string
}

func (a *loginApp) set(v *mygo.WebView) {
	a.mu.Lock()
	a.web = v
	a.mu.Unlock()
}

func (a *loginApp) currentWeb() *mygo.WebView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.web
}

func (a *loginApp) view(c *ui.Context) {
	web := a.currentWeb()
	if web == nil {
		ui.Column(c).Fill().Background(ui.Hex("#0c0c0e")).Center().Children(func() {
			ui.Text(c, "正在打开 DeepSeek 登录页…").FontSize(13).TextColor(ui.Hex("#8e8e96"))
		})
		return
	}
	// The page fills the window; only the native traffic lights sit at the
	// top-left over it, as in a browser with a hidden title bar.
	ui.Column(c).Fill().Background(ui.Hex("#0c0c0e")).Children(func() {
		ui.WebView(c, web).Fill()
	})
}

func main() {
	shot := flag.String("shot", "", "capture the web page to this PNG after -delay, then quit")
	delay := flag.Duration("delay", 6*time.Second, "settle time before -shot")
	url := flag.String("url", "https://chat.deepseek.com/sign_in", "page to open")
	flag.Parse()

	sess := mygo.NewSession("deepseek")
	app := &loginApp{homeURL: "https://chat.deepseek.com/"}
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "DeepSeek 登录",
			Width:                1080,
			Height:               800,
			MinWidth:             860,
			MinHeight:            620,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 14, Y: 14},
			BackgroundColor:      "light-dark(#0c0c0e, #0c0c0e)",
			StateKey:             "deepmac-login",
			Content:              ui.View(app.view),
		})
		app.win = win
		web, err := win.NewWebView(mygo.WebViewOptions{
			URL:             *url,
			BackgroundColor: "light-dark(#0c0c0e, #0c0c0e)",
			Page:            mygo.PageOptions{Session: sess},
		})
		if err != nil {
			log.Printf("login web view: %v", err)
			return
		}
		app.set(web)
		win.Update(func() {})
		win.Focus()
		log.Printf("[login] ready: %s (session %q persistent)", *url, sess.Name())
		if *shot == "" {
			return
		}
		go func() {
			time.Sleep(*delay)
			win.Focus()
			win.Invalidate()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			pg := web.Page()
			loc, _ := pg.EvalContext(ctx, "location.href")
			title, _ := pg.EvalContext(ctx, "document.title")
			ready, _ := pg.EvalContext(ctx, "document.readyState")
			text, _ := pg.EvalContext(ctx, "String(document.body ? document.body.innerText : '').slice(0, 300)")
			fmt.Printf("[page] url=%v title=%v ready=%v\n[text] %v\n", loc, title, ready, text)
			for i := 0; i < 6; i++ {
				png, err := win.CapturePage()
				if err == nil && len(png) > 0 {
					if werr := os.WriteFile(*shot, png, 0o644); werr != nil {
						log.Fatalf("write shot: %v", werr)
					}
					fmt.Printf("[shot] %s (%d bytes)\n", *shot, len(png))
					os.Exit(0)
				}
				time.Sleep(500 * time.Millisecond)
			}
			log.Fatalf("capture failed")
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
