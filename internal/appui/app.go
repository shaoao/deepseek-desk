package appui

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/store"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Version is DeepMac's build version.
const Version = "0.1.0"

// App owns the native UI state and the WebKit login/bridge window.
type App struct {
	win    *mygo.Window
	store  *store.Store
	svc    *service.Service
	bridge *transport.BridgeTransport

	themes [2]*ui.Theme // [0] light, [1] dark
	pals   [2]palette

	// UI-thread state (only touched while building frames or in OnClick /
	// OnTextKey handlers on the main thread).
	input         string
	list          ui.ListState
	listSession   string
	md            markdown.Options
	settingsOpen  bool
	sidebarOpen   bool
	thinkOpen     map[string]bool
	copiedID      string
	confirmDelete string
	confirmLogout bool
	focusInput    bool
	settingsTheme int // 0 system, 1 light, 2 dark

	// perfRec is set only while the -perf frame-time harness runs.
	perfRec *perfRecorder
	// suppressLoginPrompt keeps the login window hidden during the perf
	// harness so a popup cannot steal focus mid-measurement.
	suppressLoginPrompt bool
	// perfMode skips the bridge WebView and background auth probe entirely
	// so the frame-time harness measures only the native UI.
	perfMode bool

	// Login/bridge window state shared with watcher goroutines.
	lmu          sync.Mutex
	createMu     sync.Mutex
	loginWin     *mygo.Window
	loginWeb     *mygo.WebView
	loginShown   bool
	loginAuthed  bool
	bridgeReady  bool
	watcherGen   int
	loginStarted time.Time

	// Diagnostics (no secrets): timestamps and counters used for the stage 1
	// evidence report.
	diagMu      sync.Mutex
	diagEvents  []diagEvent
	loginAt     time.Time
	lastProbeAt time.Time
}

type diagEvent struct {
	At   time.Time
	Kind string
	Note string
}

func (a *App) diag(kind, note string) {
	log.Printf("[diag] %s | %s", kind, note)
	a.diagMu.Lock()
	if len(a.diagEvents) < 400 {
		a.diagEvents = append(a.diagEvents, diagEvent{At: time.Now(), Kind: kind, Note: note})
	}
	a.diagMu.Unlock()
}

// DataDir returns DeepMac's local application-support directory.
func DataDir() string {
	if d := os.Getenv("DEEPMAC_HOME"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "DeepMac")
}

// NewApp constructs the app, opens the local cache and wires the state layer.
// It does not create windows yet; call Start inside mygo.App.WhenReady.
func NewApp() (*App, error) {
	dir := DataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		return nil, err
	}
	br := transport.NewBridge()
	svc := service.New(st, br)
	a := &App{
		store:       st,
		svc:         svc,
		bridge:      br,
		thinkOpen:   map[string]bool{},
		sidebarOpen: true,
	}
	a.themes[0] = makeTheme(false)
	a.themes[1] = makeTheme(true)
	a.pals[0] = lightPalette()
	a.pals[1] = darkPalette()
	initMarkdownOptions(&a.md)
	switch svc.Settings().Theme {
	case "light":
		a.settingsTheme = 1
	case "dark":
		a.settingsTheme = 2
	default:
		a.settingsTheme = 0
	}
	return a, nil
}

// Start creates the main window and kicks off the login/bridge window and the
// silent cached-state verification. It must run inside WhenReady.
func (a *App) Start() {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                "DeepMac",
		Width:                1120,
		Height:               780,
		MinWidth:             860,
		MinHeight:            560,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 14},
		BackgroundColor:      "light-dark(#ffffff, #0b0b0d)",
		StateKey:             "deepmac-main",
		Content:              ui.View(a.view),
	})
	a.win = win
	current = a
	a.svc.SetOnChange(func() {
		if w := a.win; w != nil && !w.IsDestroyed() {
			w.Update(func() {})
		}
	})
	a.setupMenu()
	win.Focus()

	if a.perfMode {
		// Offline frame-time harness: no WebKit, no network, only the cached
		// conversation and local synthetic stream.
		return
	}
	// Background: create the hidden WebKit page that both keeps the DeepSeek
	// login session and serves as the BridgeTransport host, then silently
	// verify auth and sync. The native UI is already on screen.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		a.svc.Start(ctx)
	}()
	go a.ensureBridgeWindow(true)
}

var current *App

// Window returns the main native window (nil before Start).
func (a *App) Window() *mygo.Window { return a.win }

// FocusExisting brings the running instance's window to the front. It is the
// OnSecondInstance callback installed by main.
func FocusExisting() {
	if current != nil && current.win != nil && !current.win.IsDestroyed() {
		current.win.Show()
		current.win.Focus()
	}
}

func (a *App) redraw() {
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Update(func() {})
	}
}

func (a *App) setupMenu() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "新建对话", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.svc.NewChat()
				a.resetInputFocus()
			}},
			{Label: "刷新", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.svc.SyncNow()
			}},
			mygo.Separator(),
			{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.settingsOpen {
					a.closeSettings()
				} else {
					a.openSettings()
				}
			}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "切换侧边栏", Accelerator: "CmdOrCtrl+\\", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.toggleSidebar()
			}},
			{Label: "刷新会话列表", Accelerator: "CmdOrCtrl+Shift+R", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.svc.SyncNow()
			}},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
	mygo.App.SetMenu(menu)
}

// resetInputFocus schedules the composer to take keyboard focus next frame.
func (a *App) resetInputFocus() {
	a.focusInput = true
	a.redraw()
}

// submit sends text if allowed and clears the composer draft on success.
func (a *App) submit(text string) bool {
	if a.svc.Send(text) {
		a.input = ""
		return true
	}
	return false
}

func (a *App) settingsShowThink() bool {
	return a.svc.Settings().ShowThink
}

// CaptureLogin captures the bridge/login WebView contents as PNG.
func (a *App) CaptureLogin() ([]byte, error) {
	a.lmu.Lock()
	web := a.loginWeb
	a.lmu.Unlock()
	if web == nil {
		return nil, fmt.Errorf("login window not ready")
	}
	return web.CapturePage()
}

// Shutdown closes the cache. Called after the mygo event loop returns.
func (a *App) Shutdown() {
	a.lmu.Lock()
	win := a.loginWin
	a.lmu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Destroy()
	}
	if a.store != nil {
		_ = a.store.Close()
	}
}

// OverrideThemeDev switches the persisted appearance (dev preview flag).
func (a *App) OverrideThemeDev(mode string) {
	a.svc.PatchSettings(func(s *model.Settings) { s.Theme = model.ThemeMode(mode) })
	a.redraw()
}

// SetSidebarOpenDev sets the sidebar state at launch (dev preview flag).
func (a *App) SetSidebarOpenDev(open bool) {
	a.sidebarOpen = open
	a.redraw()
}

// SetSuppressLoginPromptDev keeps the login window hidden during perf runs
// so a popup cannot steal focus while frames are being sampled.
func (a *App) SetSuppressLoginPromptDev(v bool) {
	a.suppressLoginPrompt = v
}

// SetPerfModeDev makes Start build only the native UI (no WebKit/bridge),
// which the offline frame-time harness uses. Must be called before Start.
func (a *App) SetPerfModeDev(v bool) {
	a.perfMode = v
	if v {
		a.suppressLoginPrompt = true
	}
}

// OpenSettingsDev opens the settings panel at launch (dev preview flag).
func (a *App) OpenSettingsDev() {
	a.openSettings()
	a.redraw()
}

// StartDemoStream plays the synthetic offline answer (demo/perf only).
func (a *App) StartDemoStream() bool {
	return a.svc.DemoStream(demoAnswer)
}

// OpenURL opens an external link in the system browser.
func openExternal(url string) {
	// mygo handles external links through the ui context; kept for future use.
	_ = url
}

func (a *App) logf(format string, args ...any) {
	log.Printf("[deepmac] "+format, args...)
}

var _ = time.Now
