// Command deepmac is DeepMac, a native macOS client for chat.deepseek.com.
// The chat UI is native mygo; WebKit is used only for the manual sign-in page
// that also hosts the in-page bridge requests.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"syscall"
	"time"

	"deepmac/internal/appui"

	"github.com/egoist/mygo"
)

func main() {
	// Soft heap cap: keep long sessions lean and return memory to macOS
	// promptly after large previews or Mermaid diagrams are released. With
	// the eager math font and full-size brand icon gone the live heap sits
	// near 15-20 MiB, so 32 MiB leaves enough GC headroom for smooth 60 fps
	// streaming rebuilds while cutting resident heap well below the old
	// 48 MiB cap. Idle moments also run debug.FreeOSMemory (memory.go).
	debug.SetMemoryLimit(32 << 20)
	version := flag.Bool("version", false, "print version and quit")
	diag := flag.Bool("diag", false, "print local diagnostics directory and quit")
	shot := flag.String("shot", "", "capture the main window to this PNG after -shot-delay")
	shotDelay := flag.Duration("shot-delay", 2500*time.Millisecond, "delay before -shot")
	shotQuit := flag.Bool("shot-quit", false, "quit after -shot")
	shotLogin := flag.String("shot-login", "", "capture the login/bridge WebView to this PNG after -shot-delay")
	burstDir := flag.String("burst", "", "capture a burst of main-window frames into this directory after -shot-delay (dev verification)")
	burstCount := flag.Int("burst-count", 30, "frames to capture for -burst")
	burstEvery := flag.Duration("burst-interval", 50*time.Millisecond, "interval between -burst frames")
	// Development helpers for visual previews and frame-time evidence.
	openSettings := flag.Bool("open-settings", false, "open the settings panel at launch (dev preview)")
	settingsTab := flag.String("settings-tab", "", "settings section to show with -open-settings (dev preview)")
	settingsQuery := flag.String("settings-query", "", "prefill the settings search box with -open-settings (dev preview)")
	winSize := flag.String("win-size", "", "resize the main window to WxH for responsive previews (dev preview)")
	newChat := flag.Bool("new-chat", false, "open the empty new-chat state at launch (dev preview)")
	settingsPop := flag.String("settings-pop", "", "appearance popover or updates sheet to open (dev preview)")
	previewSession := flag.String("preview-session", "", "select this cached session at launch (dev preview)")
	answerVersion := flag.Int("answer-version", -1, "show this 0-based answer version in previews (dev preview, -1 = newest)")
	selectMode := flag.String("select-mode", "", "enter sidebar multi-select at launch (dev preview: empty|session id)")
	openUsage := flag.Bool("open-usage", false, "open the usage modal for the latest assistant message (dev preview)")
	openSearch := flag.Bool("open-search", false, "open the search modal with sample results (dev preview)")
	openPanel := flag.Bool("open-panel", false, "open the web-search results panel (dev preview)")
	openVerify := flag.Bool("open-verify", false, "open the in-app safety verification pane at launch (dev preview)")
	openCaptcha := flag.Bool("open-captcha", false, "open the risk-control captcha modal at launch (dev preview)")
	openVoiceMenu := flag.Bool("open-voice-menu", false, "open Settings → Voice with the voice menu expanded (dev preview)")
	realPreview := flag.Bool("real-preview", false, "open the HTML preview in the normal chat shell (dev preview)")
	readDemo := flag.Bool("read-demo", false, "simulate read-aloud progress for word-highlight preview (dev preview)")
	rendererDemo := flag.Bool("renderer-demo", false, "open the offline renderer demo page at launch (dev preview)")
	demoScroll := flag.Float64("demo-scroll", 0, "scroll position for -renderer-demo (dev preview)")
	demoPart := flag.Int("demo-part", 0, "start section for -renderer-demo (dev preview)")
	demoRunHTML := flag.Bool("demo-run-html", false, "auto-run the HTML sandbox block in -renderer-demo (dev preview)")
	demoStopHTMLMs := flag.Int("demo-stop-html-ms", 0, "stop the HTML sandbox after N ms for memory measurement (dev preview)")
	rendererBench := flag.Int("renderer-bench", 0, "open N unique Mermaid diagrams for memory measurement (dev preview)")
	lightboxDemo := flag.String("lightbox-demo", "", "open the zoomable viewer on a rendered item: chart|image (dev preview)")
	collapsed := flag.Bool("collapsed", false, "start with the sidebar collapsed (dev preview)")
	sendAnimDemo := flag.String("send-anim-demo", "", "replay this send animation on the newest user bubble (dev preview: inhale|imessage|ink|feather|confetti)")
	skipLogin := flag.Bool("skip-login", false, "start directly on the native chat UI without the embedded login pane (dev preview)")
	demoStream := flag.Bool("demo-stream", false, "start a synthetic local streaming answer at launch (offline preview)")
	issueDemo := flag.Bool("issue-demo", false, "append a sample unfinished answer at launch (dev preview)")
	composerPanel := flag.String("composer-panel", "", "preview the composer: mention|slash|chips (dev preview)")
	miniPreview := flag.Bool("mini", false, "open the mini window at launch (dev preview)")
	miniSend := flag.String("mini-send", "", "replay a send animation in mini (dev preview)")
	forceTheme := flag.String("force-theme", "", "override appearance: light|dark|system (dev preview)")
	uiLang := flag.String("ui-lang", "", "override interface language: zh|en (dev preview)")
	perfOut := flag.String("perf", "", "run the frame-time harness and write JSON to this path")
	sidebarPerfOut := flag.String("sidebar-perf", "", "run the sidebar open/close frame-time probe and write JSON to this path")
	selectPerfOut := flag.String("select-perf", "", "run the sidebar selection switch probe and write JSON to this path")
	perfSecs := flag.Float64("perf-secs", 12, "seconds of frame-time sampling for -perf")
	scrollTrace := flag.String("scroll-trace", "", "record the transcript's per-frame scroll offset to this JSON path (dev verification)")
	scrollTraceSecs := flag.Float64("scroll-trace-secs", 6, "seconds to sample for -scroll-trace")
	memProf := flag.String("memprof", "", "write a heap profile to this path after -memprof-delay (dev diagnostic)")
	memProfDelay := flag.Duration("memprof-delay", 6*time.Second, "delay before -memprof")
	flag.Parse()
	if *version {
		fmt.Printf("DeepMac %s (%s/%s, mygo v0.10.0)\n", appui.Version, runtime.GOOS, runtime.GOARCH)
		return
	}
	if *diag {
		fmt.Println(appui.DataDir())
		return
	}

	// Capture Go panics and runtime fatal errors in the app data directory.
	// When launched from Finder stderr points at /dev/null, so without this
	// an unexpected exit leaves no stack to diagnose.
	if dir := appui.DataDir(); dir != "" {
		_ = os.MkdirAll(dir, 0o700)
		logPath := filepath.Join(dir, "deepmac.log")
		if st, err := os.Stat(logPath); err == nil && st.Size() > 1<<20 {
			_ = os.Remove(logPath)
		}
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			_ = syscall.Dup2(int(f.Fd()), 2)
			os.Stderr = f
			log.Printf("---- DeepMac %s start %s ----", appui.Version, time.Now().Format(time.RFC3339))
		}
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
	// Native system panels follow the interface language; set this before
	// AppKit first resolves any localization in this process.
	app.SyncNativeLanguage()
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
		if *answerVersion >= 0 {
			app.SetAnswerVersionDev(*answerVersion)
		}
		if *selectMode != "" {
			seed := *selectMode
			if seed == "empty" {
				seed = ""
			}
			app.EnterSelectModeDev(seed)
		}
		app.Start()
		if *forceTheme != "" {
			app.OverrideThemeDev(*forceTheme)
		}
		if *uiLang != "" {
			app.OverrideLanguageDev(*uiLang)
		}
		if *settingsTab != "" {
			app.SettingsTabDev(*settingsTab)
		}
		if *settingsQuery != "" {
			app.SettingsQueryDev(*settingsQuery)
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
		if *openVerify {
			time.AfterFunc(800*time.Millisecond, app.OpenVerifyDev)
		}
		if *openCaptcha {
			time.AfterFunc(800*time.Millisecond, app.OpenCaptchaDev)
		}
		if *collapsed {
			app.SetSidebarOpenDev(false)
		}
		if *sendAnimDemo != "" {
			style := *sendAnimDemo
			time.AfterFunc(900*time.Millisecond, func() { app.PlaySendAnimDev(style) })
		}
		if *newChat {
			app.NewChatDev()
		}
		if *miniPreview {
			time.AfterFunc(250*time.Millisecond, func() { app.OpenMiniDev() })
			if *miniSend != "" {
				time.AfterFunc(1100*time.Millisecond, func() { app.PlaySendAnimDev(*miniSend) })
			}
		}
		if *winSize != "" {
			var ww, wh int
			if n, _ := fmt.Sscanf(*winSize, "%dx%d", &ww, &wh); n == 2 {
				time.AfterFunc(120*time.Millisecond, func() { app.SetWindowSizeDev(ww, wh) })
			}
		}
		if *rendererDemo {
			app.OpenRendererDemoDev()
			app.SetRendererDemoPartDev(*demoPart)
			app.SetDemoAutoRunHTMLDev(*demoRunHTML)
			if *demoRunHTML {
				app.OpenRendererDemoHTMLDev()
			}
			if *demoScroll > 0 {
				y := float32(*demoScroll)
				time.AfterFunc(1800*time.Millisecond, func() { app.ScrollRendererDemoDev(y) })
			}
		}
		if *lightboxDemo != "" {
			time.AfterFunc(4200*time.Millisecond, func() { app.OpenLightboxDemoDev(*lightboxDemo) })
		}
		if *rendererBench > 0 {
			app.OpenRendererBenchDev(*rendererBench)
		}
		if *demoStopHTMLMs > 0 {
			time.AfterFunc(time.Duration(*demoStopHTMLMs)*time.Millisecond, app.StopHTMLSandboxDev)
		}
		if *openSettings {
			app.OpenSettingsDev()
		}
		if *settingsPop != "" {
			app.SettingsPopDev(*settingsPop)
		}
		if *openVoiceMenu {
			app.OpenVoiceMenuDev()
		}
		if *realPreview {
			app.OpenPreviewDemoDev()
		}
		if *readDemo {
			time.AfterFunc(800*time.Millisecond, app.StartReadDemoDev)
		}
		if *issueDemo {
			time.AfterFunc(400*time.Millisecond, func() { app.StartIssueDemo() })
		}
		if *demoStream {
			go func() {
				time.Sleep(600 * time.Millisecond)
				app.StartDemoStream()
			}()
		}
		if *composerPanel != "" {
			time.AfterFunc(1200*time.Millisecond, func() { app.ComposerPanelDev(*composerPanel) })
		}

		if *memProf != "" {
			go func() {
				time.Sleep(*memProfDelay)
				f, err := os.Create(*memProf)
				if err != nil {
					log.Printf("[memprof] create: %v", err)
					return
				}
				runtime.GC()
				if err := pprof.WriteHeapProfile(f); err != nil {
					log.Printf("[memprof] write: %v", err)
				}
				_ = f.Close()
				log.Printf("[memprof] wrote %s", *memProf)
			}()
		}
		if *selectPerfOut != "" {
			app.SetSuppressLoginPromptDev(true)
			go func() {
				time.Sleep(900 * time.Millisecond)
				app.RunSidebarSelectPerfDev(*selectPerfOut)
			}()
		}
		if *sidebarPerfOut != "" {
			app.SetSuppressLoginPromptDev(true)
			go func() {
				time.Sleep(900 * time.Millisecond)
				app.RunSidebarPerfDev(*sidebarPerfOut)
			}()
		}
		if *perfOut != "" {
			app.SetSuppressLoginPromptDev(true)
			go func() {
				time.Sleep(900 * time.Millisecond)
				app.RunPerf(*perfOut, *perfSecs)
			}()
		}
		if *scrollTrace != "" {
			app.SetSuppressLoginPromptDev(true)
			go func() {
				app.RunScrollTraceDev(*scrollTrace, time.Duration(*scrollTraceSecs*float64(time.Second)))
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
		if *burstDir != "" {
			go func() {
				time.Sleep(*shotDelay)
				if err := os.MkdirAll(*burstDir, 0o755); err != nil {
					log.Printf("[burst] mkdir: %v", err)
					return
				}
				for i := 0; i < *burstCount; i++ {
					win := app.Window()
					if win == nil || win.IsDestroyed() {
						log.Printf("[burst] window unavailable")
						break
					}
					start := time.Now()
					win.Invalidate()
					time.Sleep(16 * time.Millisecond)
					png, err := win.CapturePage()
					if err != nil {
						log.Printf("[burst] frame %d: %v", i, err)
						break
					}
					path := filepath.Join(*burstDir, fmt.Sprintf("f%03d.png", i))
					if err := os.WriteFile(path, png, 0o644); err != nil {
						log.Printf("[burst] write %s: %v", path, err)
						break
					}
					if wait := *burstEvery - time.Since(start); wait > 0 {
						time.Sleep(wait)
					}
				}
				log.Printf("[burst] wrote %d frames to %s", *burstCount, *burstDir)
				os.Exit(0)
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Printf("deepmac: run: %v", err)
	}
	app.Shutdown()
}
