// Command deepmac is DeepMac, a native macOS client for chat.deepseek.com.
// The chat UI is native mygo; WebKit is used only for the manual sign-in page
// that also hosts the in-page bridge requests.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"

	"deepmac/internal/appui"

	"github.com/egoist/mygo"
)

func main() {
	version := flag.Bool("version", false, "print version and quit")
	diag := flag.Bool("diag", false, "print local diagnostics directory and quit")
	shot := flag.String("shot", "", "capture the main window to this PNG after -shot-delay")
	shotDelay := flag.Duration("shot-delay", 2500*time.Millisecond, "delay before -shot")
	shotQuit := flag.Bool("shot-quit", false, "quit after -shot")
	shotLogin := flag.String("shot-login", "", "capture the login/bridge WebView to this PNG after -shot-delay")
	// Development helpers for visual previews and frame-time evidence.
	openSettings := flag.Bool("open-settings", false, "open the settings panel at launch (dev preview)")
	settingsTab := flag.String("settings-tab", "", "settings section to show with -open-settings (dev preview)")
	previewSession := flag.String("preview-session", "", "select this cached session at launch (dev preview)")
	openUsage := flag.Bool("open-usage", false, "open the usage modal for the latest assistant message (dev preview)")
	openSearch := flag.Bool("open-search", false, "open the search modal with sample results (dev preview)")
	openPanel := flag.Bool("open-panel", false, "open the web-search results panel (dev preview)")
	openVoiceMenu := flag.Bool("open-voice-menu", false, "open Settings → Voice with the voice menu expanded (dev preview)")
	readDemo := flag.Bool("read-demo", false, "simulate read-aloud progress for word-highlight preview (dev preview)")
	collapsed := flag.Bool("collapsed", false, "start with the sidebar collapsed (dev preview)")
	skipLogin := flag.Bool("skip-login", false, "start directly on the native chat UI without the embedded login pane (dev preview)")
	demoStream := flag.Bool("demo-stream", false, "start a synthetic local streaming answer at launch (offline preview)")
	forceTheme := flag.String("force-theme", "", "override appearance: light|dark|system (dev preview)")
	perfOut := flag.String("perf", "", "run the frame-time harness and write JSON to this path")
	perfSecs := flag.Float64("perf-secs", 12, "seconds of frame-time sampling for -perf")
	flag.Parse()
	if *version {
		fmt.Printf("DeepMac %s (%s/%s, mygo v0.10.0)\n", appui.Version, runtime.GOOS, runtime.GOARCH)
		return
	}
	if *diag {
		fmt.Println(appui.DataDir())
		return
	}

	// One instance only: a second launch forwards its arguments to the first
	// window instead of opening another WebKit session that could race the
	// account.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func(args []string, dir string) {
		appui.FocusExisting()
	})

	app, err := appui.NewApp()
	if err != nil {
		log.Printf("deepmac: %v", err)
		os.Exit(1)
	}
	if *perfOut != "" {
		app.SetPerfModeDev(true)
	}
	if *skipLogin {
		app.SetSkipLoginDev(true)
	}
	mygo.App.WhenReady(func() {
		if *previewSession != "" {
			app.SelectSessionDev(*previewSession)
		}
		app.Start()
		if *forceTheme != "" {
			app.OverrideThemeDev(*forceTheme)
		}
		if *settingsTab != "" {
			app.SettingsTabDev(*settingsTab)
		}
		if *openUsage {
			app.OpenUsageDev()
		}
		if *openSearch {
			app.OpenSearchPreviewDev()
		}
		if *openPanel {
			app.OpenSearchPanelDev()
		}
		if *collapsed {
			app.SetSidebarOpenDev(false)
		}
		if *openSettings {
			app.OpenSettingsDev()
		}
		if *openVoiceMenu {
			app.OpenVoiceMenuDev()
		}
		if *readDemo {
			time.AfterFunc(800*time.Millisecond, app.StartReadDemoDev)
		}
		if *demoStream {
			go func() {
				time.Sleep(600 * time.Millisecond)
				app.StartDemoStream()
			}()
		}

		if *perfOut != "" {
			app.SetSuppressLoginPromptDev(true)
			go func() {
				time.Sleep(900 * time.Millisecond)
				app.RunPerf(*perfOut, *perfSecs)
			}()
		}
		if *shot != "" || *shotLogin != "" {
			go func() {
				time.Sleep(*shotDelay)
				if *shot != "" {
					win := app.Window()
					if win == nil || win.IsDestroyed() {
						log.Printf("[shot] window unavailable")
					} else {
						win.Invalidate()
						time.Sleep(250 * time.Millisecond)
						if png, err := win.CapturePage(); err != nil {
							log.Printf("[shot] capture: %v", err)
						} else if err := os.WriteFile(*shot, png, 0o644); err != nil {
							log.Printf("[shot] write: %v", err)
						} else {
							log.Printf("[shot] wrote %s (%d bytes)", *shot, len(png))
						}
					}
				}
				if *shotLogin != "" {
					if png, err := app.CaptureLogin(); err != nil {
						log.Printf("[shot-login] capture: %v", err)
					} else if err := os.WriteFile(*shotLogin, png, 0o644); err != nil {
						log.Printf("[shot-login] write: %v", err)
					} else {
						log.Printf("[shot-login] wrote %s (%d bytes)", *shotLogin, len(png))
					}
				}
				if *shotQuit {
					os.Exit(0)
				}
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Printf("deepmac: run: %v", err)
	}
	app.Shutdown()
}
