package probe

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Probe identifiers.
const (
	ProbeIME    = "ime"
	ProbeList   = "list"
	ProbeMotion = "motion"
	ProbeMD     = "md"
	ProbeChrome = "chrome"
	ProbeWeb    = "web"
	ProbeA11y   = "a11y"
)

type navEntry struct {
	id    string
	label string
	desc  string
	icon  *ui.SVG
}

var navEntries = []navEntry{
	{ProbeIME, "中文输入法", "组字、候选、多行编辑", lucide.Keyboard()},
	{ProbeList, "长列表", "虚拟化与滚动锚定", lucide.List()},
	{ProbeMotion, "动画", "弹簧、缓动与中断", lucide.Sparkles()},
	{ProbeMD, "富文本", "Markdown 流式渲染", lucide.FileText()},
	{ProbeChrome, "窗口材质", "毛玻璃、标题栏、菜单", lucide.PanelLeftClose()},
	{ProbeWeb, "WebView", "脚本回读与 Cookie", lucide.Globe()},
	{ProbeA11y, "无障碍", "角色、名称与播报", lucide.Accessibility()},
}

// App is the Phase 0 feasibility prototype: one native window with seven
// probe pages, each exercising a capability DeepMac depends on.
type App struct {
	Win   *mygo.Window
	Probe string

	sidebarWidth float32
	sidebarOpen  bool
	forceTheme   int // 0 = follow system, 1 = light, 2 = dark

	ime    IMEState
	list   ListState
	motion MotionState
	md     *MarkdownState
	web    WebState
	a11y   A11yState
}

func NewApp() *App {
	return &App{
		Probe:        ProbeIME,
		sidebarWidth: 256,
		sidebarOpen:  true,
		list:         NewListState(),
		md:           NewMarkdownState(),
	}
}

// OnWindowReady runs once the window exists: sets up runtime-only probes.
func (a *App) OnWindowReady() {
	if a.Probe == ProbeWeb {
		a.web.Start(a)
	}
}

// Show switches to a probe page from the menu or a shortcut.
func (a *App) Show(id string) {
	if a.Win == nil {
		a.Probe = id
		return
	}
	a.Win.Update(func() {
		a.Probe = id
		if id == ProbeWeb && !a.web.started {
			a.web.Start(a)
		}
	})
}

// ToggleSidebar folds or unfolds the sidebar from the menu.
func (a *App) ToggleSidebar() {
	if a.Win == nil {
		a.sidebarOpen = !a.sidebarOpen
		return
	}
	a.Win.Update(func() { a.sidebarOpen = !a.sidebarOpen })
}

// CycleTheme advances system -> light -> dark -> system.
func (a *App) CycleTheme() {
	if a.Win == nil {
		a.forceTheme = (a.forceTheme + 1) % 3
		return
	}
	a.Win.Update(func() { a.forceTheme = (a.forceTheme + 1) % 3 })
}

// SetupMenu installs the native macOS menu bar with DeepMac's Phase 0 items.
func SetupMenu(a *App) {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "新建对话", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {}},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "切换侧边栏", Accelerator: "CmdOrCtrl+\\", Click: func(*mygo.MenuItem, *mygo.Window) { a.ToggleSidebar() }},
			{Label: "切换外观", Accelerator: "CmdOrCtrl+Shift+L", Click: func(*mygo.MenuItem, *mygo.Window) { a.CycleTheme() }},
			mygo.Separator(),
			{Label: "输入法探针", Accelerator: "CmdOrCtrl+1", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeIME) }},
			{Label: "长列表探针", Accelerator: "CmdOrCtrl+2", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeList) }},
			{Label: "动画探针", Accelerator: "CmdOrCtrl+3", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeMotion) }},
			{Label: "富文本探针", Accelerator: "CmdOrCtrl+4", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeMD) }},
			{Label: "窗口材质探针", Accelerator: "CmdOrCtrl+5", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeChrome) }},
			{Label: "WebView 探针", Accelerator: "CmdOrCtrl+6", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeWeb) }},
			{Label: "无障碍探针", Accelerator: "CmdOrCtrl+7", Click: func(*mygo.MenuItem, *mygo.Window) { a.Show(ProbeA11y) }},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
		{Role: mygo.RoleHelp},
	})
	mygo.App.SetMenu(menu)
}

// themeModeLabel names the current theme override for the title bar button.
func (a *App) themeModeLabel() string {
	switch a.forceTheme {
	case 1:
		return "浅色"
	case 2:
		return "深色"
	default:
		return "跟随系统"
	}
}

// Root is the window's view: title bar, glass sidebar, content card.
func (a *App) Root(c *ui.Context) {
	if a.Probe == "" {
		a.Probe = ProbeIME
	}
	if a.sidebarWidth == 0 {
		a.sidebarWidth = 256
	}
	// Theme: follow the system unless the probe forces light or dark.
	switch a.forceTheme {
	case 1:
		c.SetTheme(theme.Default().Theme(false))
	case 2:
		c.SetTheme(theme.Default().Theme(true))
	default:
		theme.Apply(c)
	}
	tk := theme.TokensOf(c)

	// Shortcuts that work anywhere in the window (menus carry the same keys).
	if c.Shortcut(ui.Cmd, ui.KeyBackslash) {
		a.sidebarOpen = !a.sidebarOpen
	}
	if c.Shortcut(ui.Cmd, ui.Key1) {
		a.Probe = ProbeIME
	}
	if c.Shortcut(ui.Cmd, ui.Key2) {
		a.Probe = ProbeList
	}
	if c.Shortcut(ui.Cmd, ui.Key3) {
		a.Probe = ProbeMotion
	}
	if c.Shortcut(ui.Cmd, ui.Key4) {
		a.Probe = ProbeMD
	}
	if c.Shortcut(ui.Cmd, ui.Key5) {
		a.Probe = ProbeChrome
	}
	if c.Shortcut(ui.Cmd, ui.Key6) {
		a.Probe = ProbeWeb
		if !a.web.started {
			a.web.Start(a)
		}
	}
	if c.Shortcut(ui.Cmd, ui.Key7) {
		a.Probe = ProbeA11y
	}

	root := ui.Column(c).Fill()
	if !c.Vibrancy() {
		root.Background(tk.BgLayout)
	}
	root.Children(func() {
		a.titleBar(c, tk)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.sidebar(c, tk)
			a.content(c, tk)
		})
	})
}

func (a *App) titleBar(c *ui.Context, tk *theme.Tokens) {
	bar := c.TitleBar()
	height := float32(40)
	if bar.Height > 0 {
		height = max(bar.Height, 40)
	}
	left := float32(14)
	if bar.Left > 0 {
		left = max(bar.Left+8, 84) - 14
	}
	ui.Row(c).Height(height).Shrink(0).AlignItems(ui.Center).Gap(8).
		Padding(0, bar.Right+14, 0, left).DragWindow().Children(func() {
		ui.Text(c, "DeepMac").FontSize(13).FontWeight(650).TextColor(tk.Text)
		ui.Text(c, "可行性探针").FontSize(12).TextColor(tk.TextTertiary)
		ui.Box(c).Grow(1)
		action.Button(c, "外观："+a.themeModeLabel(), action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { a.forceTheme = (a.forceTheme + 1) % 3 })
		action.ActionIcon(c, a.sidebarIcon(), action.ActionIconProps{BlockSize: 28, GlyphSize: 16, Title: "切换侧边栏 (⌘\\)"}).
			OnClick(func() { a.sidebarOpen = !a.sidebarOpen })
	})
}

func (a *App) sidebarIcon() *ui.SVG {
	if a.sidebarOpen {
		return lucide.PanelLeftClose()
	}
	return lucide.PanelLeftOpen()
}

func (a *App) sidebar(c *ui.Context, tk *theme.Tokens) {
	layout.DraggablePanel(c, &a.sidebarWidth, &a.sidebarOpen, layout.DraggablePanelProps{
		Placement: layout.Left,
		MinSize:   220,
		MaxSize:   340,
		NoToggle:  true,
		NoBorder:  true,
	}, func() {
		ui.Column(c).Fill().Padding(8, 10, 12, 10).Gap(10).Children(func() {
			ui.Text(c, "阶段 0 · 能力验证").FontSize(11).FontWeight(600).TextColor(tk.TextTertiary).
				Padding(4, 8, 2, 8)
			ui.Column(c).Gap(2).Children(func() {
				for _, e := range navEntries {
					if navRow(c, tk, e, a.Probe == e.id) {
						a.Probe = e.id
						if e.id == ProbeWeb && !a.web.started {
							a.web.Start(a)
						}
					}
				}
			})
			ui.Box(c).Grow(1)
			ui.Column(c).Gap(4).Padding(8, 8, 4, 8).Children(func() {
				ui.Text(c, "锁定版本").FontSize(11).FontWeight(600).TextColor(tk.TextTertiary)
				ui.Text(c, "mygo v0.10.0").FontSize(11).TextColor(tk.TextTertiary)
				ui.Text(c, "lobe-mygo 301314e").FontSize(11).TextColor(tk.TextTertiary)
				ui.Text(c, "离线探针 · 无真实账号数据").FontSize(11).TextColor(tk.TextQuaternary)
			})
		})
	})
}

func navRow(c *ui.Context, tk *theme.Tokens, e navEntry, active bool) bool {
	row := ui.ButtonBase(c).Label(e.label).Row().Height(42).PaddingX(8).Gap(10).
		AlignItems(ui.Center).Justify(ui.Start).Radius(tk.BorderRadius).Cursor(ui.CursorPointer)
	hovered := row.Hovered()
	switch {
	case active && hovered:
		row.Background(tk.FillSecondary)
	case active, hovered:
		row.Background(tk.FillTertiary)
	}
	text, glyph := tk.TextSecondary, tk.TextTertiary
	if active {
		text, glyph = tk.Text, tk.Text
	}
	row.Children(func() {
		ui.Row(c).Size(28, 28).Shrink(0).Center().TextColor(glyph).Children(func() {
			ui.Icon(c, e.icon).FontSize(17)
		})
		ui.Column(c).Gap(1).MinWidth(0).Children(func() {
			ui.Text(c, e.label).FontSize(13).FontWeight(500).TextColor(text).SingleLine()
			ui.Text(c, e.desc).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
		})
	})
	return row.Clicked()
}

func (a *App) content(c *ui.Context, tk *theme.Tokens) {
	insetLeft := float32(0)
	if !a.sidebarOpen {
		insetLeft = 0
	}
	card := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Margin(0, 8, 8, insetLeft+6).
		Radius(tk.BorderRadiusLG).Background(tk.BgContainer).Border(1, tk.BorderSecondary).Clip()
	card.Children(func() {
		switch a.Probe {
		case ProbeIME:
			a.ime.View(c)
		case ProbeList:
			a.list.View(c)
		case ProbeMotion:
			a.motion.View(c)
		case ProbeMD:
			a.md.View(c)
		case ProbeChrome:
			a.chromePage(c, tk)
		case ProbeWeb:
			a.web.View_(c)
		case ProbeA11y:
			a.a11y.View(c)
		default:
			a.ime.View(c)
		}
	})
}

// page wraps a probe page in a centered 760 DIP column inside a scroll view.
func page(c *ui.Context, tk *theme.Tokens, title, subtitle string, body func()) {
	ui.Scroll(c).Grow(1).AlignSelf(ui.Stretch).Children(func() {
		ui.Row(c).AlignSelf(ui.Stretch).Justify(ui.Center).Children(func() {
			ui.Column(c).Width(760).Padding(28, 28, 48, 28).Gap(16).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, title).FontSize(24).FontWeight(650).TextColor(tk.Text)
					ui.Text(c, subtitle).FontSize(13).LineHeight(1.55).TextColor(tk.TextSecondary)
				})
				body()
			})
		})
	})
}

func cardBox(c *ui.Context, tk *theme.Tokens, children func()) ui.Element {
	return ui.Column(c).AlignSelf(ui.Stretch).Padding(16).Gap(10).Radius(12).
		Background(tk.BgContainerSecondary).Border(1, tk.BorderSecondary).Children(children)
}

func chip(c *ui.Context, tk *theme.Tokens, label, value string) ui.Element {
	return ui.Column(c).Shrink(0).Padding(8, 10).Gap(2).Radius(8).
		Background(tk.FillTertiary).Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(600).TextColor(tk.TextTertiary).SingleLine()
		ui.Text(c, value).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
	})
}

func sectionLabel(c *ui.Context, tk *theme.Tokens, s string) {
	ui.Text(c, s).FontSize(11).FontWeight(600).TextColor(tk.TextTertiary)
}

func mono(s string) string {
	// Keep helper for compact diagnostics: collapse newlines.
	return strings.ReplaceAll(s, "\n", " ")
}

func fmtBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}
