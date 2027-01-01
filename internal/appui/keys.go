package appui

import (
	"fmt"
	"strconv"
	"strings"

	"deepmac/internal/i18n"
	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// keyAction describes one customizable keyboard shortcut. Global actions are
// registered with macOS so they work while DeepMac is in the background.
type keyAction struct {
	ID      string
	Group   string // "app" | "global"
	Label   string
	Desc    string
	Default string
	Icon    *iconDef
}

var keyActions = []keyAction{
	{ID: "new_chat", Group: "app", Label: "新建对话", Desc: "立即开始一段新对话", Default: "CmdOrCtrl+N", Icon: iconCompose},
	{ID: "search_all", Group: "app", Label: "搜索全部对话", Desc: "打开全局搜索，查找所有历史会话", Default: "CmdOrCtrl+K", Icon: iconSearch},
	{ID: "find_in_chat", Group: "app", Label: "会话内查找", Desc: "在当前对话中查找并定位消息", Default: "CmdOrCtrl+F", Icon: iconSearch},
	{ID: "export_chats", Group: "app", Label: "导出对话", Desc: "导出选中的对话，或当前对话", Default: "CmdOrCtrl+Shift+E", Icon: iconDownload},
	{ID: "toggle_sidebar", Group: "app", Label: "展开/收起侧边栏", Desc: "切换侧边栏显示状态", Default: "CmdOrCtrl+\\", Icon: iconSidebar},
	{ID: "toggle_thinking", Group: "app", Label: "切换深度思考", Desc: "开启或关闭下一条消息的深度思考", Default: "CmdOrCtrl+Shift+T", Icon: iconSpark},
	{ID: "toggle_web", Group: "app", Label: "切换联网搜索", Desc: "开启或关闭下一条消息的联网搜索", Default: "CmdOrCtrl+Shift+S", Icon: iconGlobe},
	{ID: "stop_generation", Group: "app", Label: "停止生成", Desc: "停止正在生成的回答", Default: "CmdOrCtrl+.", Icon: iconStop},
	{ID: "read_latest", Group: "app", Label: "朗读最新回答", Desc: "朗读当前对话的最新回答", Default: "CmdOrCtrl+Shift+L", Icon: iconVolume},
	{ID: "refresh", Group: "app", Label: "刷新会话", Desc: "同步最新会话与消息", Default: "CmdOrCtrl+R", Icon: iconRefresh},
	{ID: "toggle_mini", Group: "app", Label: "迷你阅读窗", Desc: "打开或收起置顶的迷你阅读窗", Default: "CmdOrCtrl+Shift+M", Icon: iconMini},
	{ID: "shortcut_overview", Group: "app", Label: "快捷键总览", Desc: "查看所有可用快捷键", Default: "CmdOrCtrl+/", Icon: iconKeyboard},
	{ID: "open_settings", Group: "app", Label: "打开设置", Desc: "打开或关闭设置面板", Default: "CmdOrCtrl+,", Icon: iconGear},
	{ID: "global_mini", Group: "global", Label: "全局呼出迷你阅读窗", Desc: "在任意应用中打开或收起迷你阅读窗", Default: "CmdOrCtrl+Alt+M", Icon: iconMini},
}

func keyActionByID(id string) *keyAction {
	for i := range keyActions {
		if keyActions[i].ID == id {
			return &keyActions[i]
		}
	}
	return nil
}

// shortcutAccel resolves an action's current accelerator, honoring user
// overrides. An empty string means disabled (or unset for reserved slots).
func (a *App) shortcutAccel(id string) string {
	set := a.svc.Settings()
	if set.Shortcuts != nil {
		if v, ok := set.Shortcuts[id]; ok {
			if v == "none" || strings.TrimSpace(v) == "" {
				return ""
			}
			return v
		}
	}
	if def := keyActionByID(id); def != nil {
		return def.Default
	}
	return ""
}

// shortcutTip appends the currently bound shortcut (in macOS key glyphs) to
// a tooltip label, e.g. "迷你阅读窗（⌘⇧M）".
func (a *App) shortcutTip(label, actionID string) string {
	if acc := a.shortcutAccel(actionID); acc != "" {
		if d := accelDisplay(acc); d != "" {
			if i18n.English() {
				return label + " (" + d + ")"
			}
			return label + "（" + d + "）"
		}
	}
	return label
}

// splitAccelParts splits "CmdOrCtrl+Shift+M" while keeping a literal plus as
// the final key ("CmdOrCtrl++").
func splitAccelParts(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if strings.HasSuffix(s, "++") {
		return append(strings.Split(s[:len(s)-2], "+"), "+")
	}
	parts := strings.Split(s, "+")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// canonicalAccel returns a stable lowercase identity ("cmd+shift+t") used for
// duplicate detection and display; ok is false for malformed input.
func canonicalAccel(s string) (string, bool) {
	parts := splitAccelParts(s)
	if len(parts) == 0 {
		return "", false
	}
	var cmd, ctrl, alt, shift bool
	key := ""
	for i, raw := range parts {
		low := strings.ToLower(raw)
		last := i == len(parts)-1
		if !last {
			switch low {
			case "cmd", "command", "cmdorctrl", "commandorcontrol", "super", "meta":
				cmd = true
			case "ctrl", "control":
				ctrl = true
			case "alt", "option":
				alt = true
			case "shift":
				shift = true
			default:
				return "", false
			}
			continue
		}
		key = normalizeAccelKey(raw)
		if key == "" {
			return "", false
		}
	}
	if key == "" {
		return "", false
	}
	if !cmd && !ctrl && !alt {
		// Bare keys and Shift-only combos are rejected, except function keys.
		isFn := len(key) >= 2 && key[0] == 'f'
		if isFn {
			for _, r := range key[1:] {
				if r < '0' || r > '9' {
					isFn = false
					break
				}
			}
		}
		if !isFn {
			return "", false
		}
	}
	var out []string
	if cmd {
		out = append(out, "cmd")
	}
	if ctrl {
		out = append(out, "ctrl")
	}
	if alt {
		out = append(out, "alt")
	}
	if shift {
		out = append(out, "shift")
	}
	out = append(out, key)
	return strings.Join(out, "+"), true
}

func normalizeAccelKey(raw string) string {
	r := []rune(strings.TrimSpace(raw))
	if len(r) == 1 {
		return strings.ToLower(string(r))
	}
	low := strings.ToLower(string(r))
	switch low {
	case "space":
		return "space"
	case "enter", "return":
		return "enter"
	case "tab":
		return "tab"
	case "escape", "esc":
		return "escape"
	case "backspace":
		return "backspace"
	case "delete", "del":
		return "delete"
	case "up", "down", "left", "right", "home", "end", "pageup", "pagedown", "insert":
		return low
	case "plus":
		return "+"
	}
	if len(low) >= 2 && low[0] == 'f' {
		var n int
		if _, err := fmt.Sscanf(low[1:], "%d", &n); err == nil && n >= 1 && n <= 24 && fmt.Sprint(n) == low[1:] {
			return fmt.Sprintf("f%d", n)
		}
	}
	return ""
}

func accelIsValid(s string) bool {
	_, ok := canonicalAccel(s)
	return ok
}

// accelDisplay formats an accelerator using macOS key glyphs ("⌘⇧M").
func accelDisplay(s string) string {
	canon, ok := canonicalAccel(s)
	if !ok {
		return s
	}
	parts := strings.Split(canon, "+")
	var b strings.Builder
	var key string
	for i, p := range parts {
		if i == len(parts)-1 {
			key = p
			continue
		}
		switch p {
		case "cmd":
			b.WriteString("⌘")
		case "ctrl":
			b.WriteString("⌃")
		case "alt":
			b.WriteString("⌥")
		case "shift":
			b.WriteString("⇧")
		}
	}
	b.WriteString(accelKeyLabel(key))
	return b.String()
}

func accelKeyLabel(key string) string {
	switch key {
	case "space":
		return T("空格")
	case "enter":
		return "↵"
	case "tab":
		return "⇥"
	case "escape":
		return "Esc"
	case "backspace":
		return "⌫"
	case "delete":
		return "⌦"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case "pageup":
		return "PgUp"
	case "pagedown":
		return "PgDn"
	case "home":
		return "Home"
	case "end":
		return "End"
	}
	if len(key) > 1 && key[0] == 'f' {
		return strings.ToUpper(key)
	}
	return strings.ToUpper(key)
}

// drawKeycaps renders a shortcut as a row of macOS-style keycaps.
func drawKeycaps(c *ui.Context, p palette, acc string, size float32) ui.Element {
	if strings.TrimSpace(acc) == "" || acc == "none" {
		return ui.Text(c, T("未设置")).FontSize(size).TextColor(p.faint)
	}
	canon, ok := canonicalAccel(acc)
	if !ok {
		return ui.Text(c, acc).FontSize(size).TextColor(p.muted)
	}
	parts := strings.Split(canon, "+")
	row := ui.Row(c).AlignItems(ui.Center).Gap(3).Shrink(0)
	row.Children(func() {
		for i, part := range parts {
			label := accelKeyLabel(part)
			if i < len(parts)-1 {
				switch part {
				case "cmd":
					label = "⌘"
				case "ctrl":
					label = "⌃"
				case "alt":
					label = "⌥"
				case "shift":
					label = "⇧"
				}
			}
			cap := ui.Box(c).Height(size+11).MinWidth(size+11).Padding(0, 6).Radius(6).
				Background(p.bg).Center()
			if p.paper {
				handOutline(cap, p, 6, handSeed("keycap:"+acc+":"+label), handLineNormal)
			} else {
				cap.Border(1, p.hairline)
			}
			cap.Children(func() {
				ui.Text(c, label).FontSize(size).FontWeight(600).TextColor(p.text).LineHeight(1).MaxLines(1)
			})
		}
	})
	return row
}

// reservedShortcuts are standard macOS editing/app shortcuts that should not
// be reassigned inside the app.
var reservedShortcuts = map[string]bool{
	"cmd+c": true, "cmd+v": true, "cmd+x": true, "cmd+z": true, "cmd+shift+z": true,
	"cmd+a": true, "cmd+q": true, "cmd+w": true, "cmd+h": true, "cmd+alt+h": true,
	"cmd+m": true, "cmd+tab": true, "cmd+space": true, "cmd+s": true, "cmd+p": true,
}

func shortcutConflict(s model.Settings, exceptID, canon string) *keyAction {
	for i := range keyActions {
		def := &keyActions[i]
		if def.ID == exceptID {
			continue
		}
		acc := def.Default
		if s.Shortcuts != nil {
			if v, ok := s.Shortcuts[def.ID]; ok {
				if v == "none" || strings.TrimSpace(v) == "" {
					continue
				}
				acc = v
			}
		}
		if c, ok := canonicalAccel(acc); ok && c == canon {
			return def
		}
	}
	return nil
}

// recordShortcutKey handles a key press while recording a new shortcut.
func (a *App) recordShortcutKey(k ui.TextKey) bool {
	id := a.keysEditID
	if id == "" {
		return false
	}
	if k.Key == ui.KeyEscape && k.Mods == 0 {
		a.cancelKeyEdit()
		return true
	}
	if (k.Key == ui.KeyBackspace || k.Key == ui.KeyDelete) && k.Mods == 0 {
		a.saveShortcut(id, "none")
		return true
	}
	tok := uiKeyToken(k.Key)
	if tok == "" {
		return true
	}
	mods := k.Mods
	hasMain := mods&ui.Cmd != 0 || mods&ui.Ctrl != 0 || mods&ui.Alt != 0
	isFKey := strings.HasPrefix(tok, "F")
	if !hasMain && !isFKey {
		a.keysEditErr = T("请至少包含 ⌘、⌥ 或 ⌃ 修饰键")
		a.redraw()
		return true
	}
	var parts []string
	if mods&ui.Cmd != 0 {
		parts = append(parts, "Cmd")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, tok)
	acc := strings.Join(parts, "+")
	canon, ok := canonicalAccel(acc)
	if !ok {
		a.keysEditErr = T("无法识别这个按键组合")
		a.redraw()
		return true
	}
	if reservedShortcuts[canon] {
		a.keysEditErr = T("该组合是系统保留快捷键，请换一个")
		a.redraw()
		return true
	}
	if other := shortcutConflict(a.svc.Settings(), id, canon); other != nil {
		a.keysEditErr = fmt.Sprintf(T("已被「%s」占用，请换一个"), T(other.Label))
		a.redraw()
		return true
	}
	a.saveShortcut(id, acc)
	return true
}

func (a *App) cancelKeyEdit() {
	a.keysEditID = ""
	a.keysEditFocus = false
	a.keysEditErr = ""
	a.keysCapture = ""
	a.redraw()
}

func (a *App) saveShortcut(id, acc string) {
	def := keyActionByID(id)
	if def == nil {
		return
	}
	prev := a.svc.Settings().Shortcuts
	clonePrev := map[string]string{}
	for k, v := range prev {
		clonePrev[k] = v
	}
	a.svc.PatchSettings(func(st *model.Settings) {
		m := map[string]string{}
		for k, v := range st.Shortcuts {
			m[k] = v
		}
		if acc == "none" || strings.TrimSpace(acc) == "" {
			m[id] = "none"
		} else if c1, ok1 := canonicalAccel(acc); ok1 {
			if c2, ok2 := canonicalAccel(def.Default); ok2 && c1 == c2 {
				delete(m, id)
			} else {
				m[id] = acc
			}
		}
		if len(m) == 0 {
			st.Shortcuts = nil
		} else {
			st.Shortcuts = m
		}
	})
	if def.Group == "global" {
		a.applyGlobalShortcut(true)
		if a.globalShortcutErr != "" {
			// Restore the previous binding so a failed system registration
			// never leaves a shortcut that silently does nothing.
			a.svc.PatchSettings(func(st *model.Settings) {
				if len(clonePrev) == 0 {
					st.Shortcuts = nil
				} else {
					st.Shortcuts = clonePrev
				}
			})
			a.applyGlobalShortcut(false)
			a.keysEditErr = T("全局快捷键注册失败，可能已被其他应用占用")
			a.redraw()
			return
		}
	} else {
		a.setupMenu()
	}
	a.keysEditID = ""
	a.keysEditFocus = false
	a.keysEditErr = ""
	a.keysCapture = ""
	if acc == "none" {
		a.showToast(fmt.Sprintf(T("已清除「%s」的快捷键"), T(def.Label)))
	} else if canon, ok := canonicalAccel(acc); ok {
		a.showToast(T("已更新快捷键") + " · " + accelDisplay(canon))
	}
	a.redraw()
}

func uiKeyToken(k ui.Key) string {
	switch k {
	case ui.KeySpace:
		return "Space"
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyTab:
		return "Tab"
	case ui.KeyEscape:
		return "Escape"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyF1:
		return "F1"
	case ui.KeyF2:
		return "F2"
	case ui.KeyF3:
		return "F3"
	case ui.KeyF4:
		return "F4"
	case ui.KeyF5:
		return "F5"
	case ui.KeyF6:
		return "F6"
	case ui.KeyF7:
		return "F7"
	case ui.KeyF8:
		return "F8"
	case ui.KeyF9:
		return "F9"
	case ui.KeyF10:
		return "F10"
	case ui.KeyF11:
		return "F11"
	case ui.KeyF12:
		return "F12"
	}
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('A' + (k - ui.KeyA)))
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		return string(rune('0' + (k - ui.Key0)))
	}
	return ""
}

// applyGlobalShortcut re-registers the single global hotkey used to toggle
// the mini reader from any application.
func (a *App) applyGlobalShortcut(showErr bool) {
	if a.globalReg != "" {
		mygo.GlobalShortcut.Unregister(a.globalReg)
		a.globalReg = ""
	}
	a.globalShortcutErr = ""
	acc := a.shortcutAccel("global_mini")
	if acc == "" {
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, func() { a.runKeyAction("global_mini") }); err != nil {
		a.globalShortcutErr = err.Error()
		if showErr {
			a.showToast(T("全局快捷键注册失败，可能已被其他应用占用"))
		}
		return
	}
	a.globalReg = acc
}

// applyShortcuts installs the native menu and global hotkey for the current
// settings. Called on startup, after shortcut edits and after language switches.
func (a *App) applyShortcuts(showGlobalErr bool) {
	a.setupMenu()
	a.applyGlobalShortcut(showGlobalErr)
}

// runKeyAction is the single dispatcher for every customizable shortcut.
func (a *App) runKeyAction(id string) {
	switch id {
	case "new_chat":
		a.newChat()
	case "search_all":
		a.openSearch()
	case "find_in_chat":
		a.openFind()
	case "export_chats":
		a.openExportForSelection()
	case "toggle_sidebar":
		a.toggleSidebar()
	case "toggle_thinking":
		a.svc.ToggleThinking()
		if a.svc.Settings().Thinking {
			a.showToast(T("已开启深度思考"))
		} else {
			a.showToast(T("已关闭深度思考"))
		}
	case "toggle_web":
		a.svc.ToggleSearch()
		if a.svc.Settings().Search {
			a.showToast(T("已开启联网搜索"))
		} else {
			a.showToast(T("已关闭联网搜索"))
		}
	case "stop_generation":
		if a.svc.Streaming() {
			a.svc.Stop()
		}
	case "read_latest":
		snap := a.svc.Snapshot()
		for i := len(snap.Messages) - 1; i >= 0; i-- {
			m := snap.Messages[i]
			if m.Role == model.RoleAssistant && strings.TrimSpace(model.VisibleAssistantText(m.Text(), false)) != "" {
				a.toggleRead(snap.CurrentID, m)
				return
			}
		}
		a.showToast(T("当前对话还没有可朗读的回答"))
	case "refresh":
		a.svc.SyncNow()
	case "toggle_mini", "global_mini":
		a.toggleMiniMode()
	case "shortcut_overview":
		a.openShortcutOverview()
	case "open_settings":
		if a.settingsOpen {
			a.closeSettings()
		} else {
			a.openSettings()
		}
	}
}

// setupMenu rebuilds the native macOS menu with the user's current shortcut
// bindings (and current interface language).
func (a *App) setupMenu() {
	item := func(key string, action string, fn func()) *mygo.MenuItem {
		acc := a.shortcutAccel(action)
		if acc != "" && !accelIsValid(acc) {
			acc = ""
		}
		it := &mygo.MenuItem{Label: T(key), Accelerator: acc}
		if fn != nil {
			it.Click = func(*mygo.MenuItem, *mygo.Window) { fn() }
		}
		return it
	}
	run := func(action string) func() { return func() { a.runKeyAction(action) } }
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout, Label: T("关于 DeepMac")},
			mygo.Separator(),
			{Label: T("检查更新…"), Click: func(*mygo.MenuItem, *mygo.Window) { a.checkUpdates(true) }},
			item("设置…", "open_settings", run("open_settings")),
			mygo.Separator(),
			{Role: mygo.RoleServices, Label: T("服务")},
			mygo.Separator(),
			{Role: mygo.RoleHide, Label: T("隐藏 DeepMac")},
			{Role: mygo.RoleHideOthers, Label: T("隐藏其他")},
			{Role: mygo.RoleUnhide, Label: T("全部显示")},
			mygo.Separator(),
			{Role: mygo.RoleQuit, Label: T("退出 DeepMac")},
		}},
		{Label: T("文件"), Submenu: []*mygo.MenuItem{
			item("新建对话", "new_chat", run("new_chat")),
			item("搜索对话…", "search_all", run("search_all")),
			item("在会话中查找…", "find_in_chat", run("find_in_chat")),
			item("导出对话…", "export_chats", run("export_chats")),
			mygo.Separator(),
			item("刷新", "refresh", run("refresh")),
			mygo.Separator(),
			{Role: mygo.RoleClose, Label: T("关闭窗口")},
		}},
		{Label: T("编辑"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo, Label: T("撤销")},
			{Role: mygo.RoleRedo, Label: T("重做")},
			mygo.Separator(),
			{Role: mygo.RoleCut, Label: T("剪切")},
			{Role: mygo.RoleCopy, Label: T("拷贝")},
			{Role: mygo.RolePaste, Label: T("粘贴")},
			{Role: mygo.RolePasteAndMatchStyle, Label: T("粘贴并匹配样式")},
			{Role: mygo.RoleDelete, Label: T("删除")},
			{Role: mygo.RoleSelectAll, Label: T("全选")},
			mygo.Separator(),
			{Role: mygo.RoleStartSpeaking, Label: T("开始朗读")},
			{Role: mygo.RoleStopSpeaking, Label: T("停止朗读（菜单）")},
		}},
		{Label: T("视图"), Submenu: []*mygo.MenuItem{
			item("切换侧边栏", "toggle_sidebar", run("toggle_sidebar")),
			item("深度思考", "toggle_thinking", run("toggle_thinking")),
			item("联网搜索", "toggle_web", run("toggle_web")),
			mygo.Separator(),
			item("停止生成", "stop_generation", run("stop_generation")),
			item("朗读最新回答", "read_latest", run("read_latest")),
			mygo.Separator(),
			item("快捷键总览", "shortcut_overview", run("shortcut_overview")),
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen, Label: T("进入全屏幕")},
		}},
		{Label: T("窗口"), Submenu: []*mygo.MenuItem{
			item("迷你阅读窗", "toggle_mini", run("toggle_mini")),
			mygo.Separator(),
			{Role: mygo.RoleMinimize, Label: T("最小化")},
			{Role: mygo.RoleZoom, Label: T("缩放")},
			mygo.Separator(),
			{Role: mygo.RoleFront, Label: T("前置全部窗口")},
		}},
		{Label: T("帮助"), Submenu: []*mygo.MenuItem{
			item("快捷键总览", "shortcut_overview", run("shortcut_overview")),
			{Label: T("检查更新…"), Click: func(*mygo.MenuItem, *mygo.Window) { a.checkUpdates(true) }},
			mygo.Separator(),
			{Label: T("GitHub 项目主页"), Click: func(*mygo.MenuItem, *mygo.Window) {
				go openExternalURL(updateRepoURL)
			}},
		}},
	})
	mygo.App.SetMenu(menu)
}

// ---- Settings → 快捷键 page ------------------------------------------------

func (a *App) settingsKeys(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Key("keys-page").FillWidth().Gap(14).Children(func() {
		// Intro card.
		intro := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(11).Radius(16).Background(p.sidebarSolid).Padding(13, 14)
		if p.paper {
			intro.Background(p.noteButter.Alpha(0.28))
			handOutline(intro, p, 16, 0x5C0, handLineNormal)
		}
		intro.Children(func() {
			tile := ui.Box(c).Size(30, 30).Radius(9).Background(p.accent.Alpha(0.13)).Center().Shrink(0)
			if p.paper {
				handOutline(tile, p, 9, 0x5C0+1, handLineNormal)
			}
			tile.Children(func() { appIcon(c, iconKeyboard, 15, p.accent) })
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, T("快捷键总览与自定义")).FontSize(13).FontWeight(620).TextColor(p.text)
				ui.Text(c, T("点击任意一行即可录制新的组合键；修改后立即生效，Esc 取消，Delete 清除绑定。")).FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
			})
			softButton(c, p, T("快捷键总览"), false, func() { a.openShortcutOverview() })
		})
		a.settingsKeysGroup(c, p, snap, "app", T("应用内快捷键"), T("在 DeepMac 窗口内生效"))
		a.settingsKeysGroup(c, p, snap, "global", T("全局快捷键"), T("应用在后台运行时同样生效"))
		if a.globalShortcutErr != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(4, 3, 0, 3).Children(func() {
				appIcon(c, iconAlert, 12, p.warn)
				ui.Text(c, T("全局快捷键未生效，可能已被其他应用占用；请换一个组合。")).FontSize(11.5).LineHeight(1.4).TextColor(p.warn).Grow(1)
			})
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(2, 2, 0, 2).Children(func() {
			softButton(c, p, T("恢复默认快捷键"), false, func() {
				a.svc.PatchSettings(func(st *model.Settings) { st.Shortcuts = nil })
				a.keysEditID = ""
				a.keysEditErr = ""
				a.applyShortcuts(true)
				a.showToast(T("已恢复默认快捷键"))
				a.redraw()
			})
			ui.Spacer(c)
			ui.Text(c, T("全局快捷键需要在系统设置中允许 DeepMac 辅助功能权限")).FontSize(10.5).TextColor(p.faint).MaxLines(1)
		})
	})
}

func (a *App) settingsKeysGroup(c *ui.Context, p palette, snap service.Snapshot, group, title, subtitle string) {
	var list []keyAction
	for _, def := range keyActions {
		if def.Group == group {
			list = append(list, def)
		}
	}
	if len(list) == 0 {
		return
	}
	ui.Column(c).Key("keys-group:" + group).FillWidth().Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(0, 2).Children(func() {
			ui.Text(c, title).FontSize(11.5).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
			countBadge := ui.Text(c, strconv.Itoa(len(list))).FontSize(10.5).FontWeight(560).TextColor(p.muted).
				Background(p.surfaceHov).Padding(1, 6).Radius(8)
			if p.paper {
				handOutline(countBadge, p, 8, handSeed("keycount:"+group), handLineSoft)
			}
			ui.Spacer(c)
			ui.Text(c, subtitle).FontSize(10.5).TextColor(p.faint).MaxLines(1)
		})
		card := ui.Column(c).FillWidth().Background(p.sidebarSolid).Radius(16).Padding(6).Gap(1)
		if p.paper {
			handOutline(card, p, 16, handSeed("keygroup:"+group), handLineNormal)
		}
		card.Children(func() {
			for i, def := range list {
				def := def
				if a.keysEditID == def.ID {
					a.keyEditCard(c, p, def)
					continue
				}
				a.keyRow(c, p, def)
				if i < len(list)-1 {
					if p.paper {
						handRuleIndent(c, p, handSeed("keysep:"+group+":"+def.ID), 44)
					} else {
						ui.Box(c).Height(1).FillWidth().Background(p.hairline).Margin(0, 44, 0, 0)
					}
				}
			}
		})
	})
}

func (a *App) keyRow(c *ui.Context, p palette, def keyAction) {
	row := ui.Row(c).Key("key-row:"+def.ID).FillWidth().MinHeight(48).AlignItems(ui.Center).Gap(11).
		Padding(8, 10, 8, 10).Radius(11).Cursor(ui.CursorPointer).
		Label(T(def.Label)).OnClick(func() {
		a.keysEditID = def.ID
		a.keysEditFocus = true
		a.keysEditErr = ""
		a.keysCapture = ""
		a.redraw()
	})
	hovered := row.Hovered()
	bgTarget := ui.Transparent
	if hovered {
		bgTarget = p.surface
	}
	row.Background(row.AnimateColor("key-row-bg", bgTarget, motionHover))
	if p.paper && hovered {
		handOutline(row, p, 11, handSeed("keyrow:"+def.ID), handLineNormal)
	}
	row.Children(func() {
		tile := ui.Box(c).Size(28, 28).Radius(8).Center().Background(p.surfaceHov).Shrink(0)
		if p.paper {
			handOutline(tile, p, 8, handSeed("keytile:"+def.ID), handLineSoft)
		}
		tile.Children(func() { appIcon(c, def.Icon, 14, pick(hovered, p.accent, p.muted)) })
		ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
			ui.Text(c, T(def.Label)).FontSize(13).FontWeight(540).TextColor(p.text).MaxLines(1)
			ui.Text(c, T(def.Desc)).FontSize(11).LineHeight(1.35).TextColor(p.muted).MaxLines(1)
		})
		acc := a.shortcutAccel(def.ID)
		drawKeycaps(c, p, acc, 11)
		if hovered {
			appIcon(c, iconPencil, 11, p.faint).Shrink(0)
		}
	})
}

func (a *App) keyEditCard(c *ui.Context, p palette, def keyAction) {
	acc := a.shortcutAccel(def.ID)
	card := ui.Column(c).Key("key-edit:"+def.ID).FillWidth().Padding(10, 12, 10, 12).Radius(12).
		Gap(9).Background(p.accent.Alpha(0.09))
	if p.paper {
		handOutline(card, p, 12, handSeed("keyedit:"+def.ID), handLineAccent)
	} else {
		card.Border(1, p.accent.Alpha(0.28))
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Children(func() {
			tile := ui.Box(c).Size(28, 28).Radius(8).Center().Background(p.accent.Alpha(0.14)).Shrink(0)
			tile.Children(func() { appIcon(c, def.Icon, 14, p.accent) })
			ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
				ui.Text(c, fmt.Sprintf(T("为「%s」设置快捷键"), T(def.Label))).FontSize(12.5).FontWeight(600).TextColor(p.text).MaxLines(1)
				ui.Text(c, T("按下新的组合键，至少包含 ⌘、⌥ 或 ⌃")).FontSize(11).TextColor(p.muted).MaxLines(1)
			})
			if acc != "" {
				drawKeycaps(c, p, acc, 11)
			} else {
				ui.Text(c, T("当前未设置")).FontSize(11).TextColor(p.faint)
			}
		})
		capture := ui.Row(c).FillWidth().Height(34).Padding(0, 10).Radius(9).
			Background(p.bg).AlignItems(ui.Center).Gap(6)
		if p.paper {
			handOutline(capture, p, 9, handSeed("keycapture:"+def.ID), handLineNormal)
		} else {
			capture.Border(1, p.border)
		}
		capture.Children(func() {
			appIcon(c, iconKeyboard, 13, p.accent).Shrink(0)
			inp := ui.TextInputBase(c.Key("key-rec-"+def.ID), &a.keysCapture).Grow(1).Height(26).
				FontSize(12.5).TextColor(p.text).Placeholder(T("请直接按下组合键…")).
				PlaceholderColor(p.faint).CaretWidth(0).CaretColor(ui.Transparent)
			if a.keysEditFocus {
				inp.AutoFocus()
				a.keysEditFocus = false
			}
			inp.OnTextKey(func(k ui.TextKey) bool {
				return a.recordShortcutKey(k)
			})
			ui.Text(c, T("Esc 取消 · Delete 清除")).FontSize(10.5).TextColor(p.faint).MaxLines(1)
		})
		if a.keysEditErr != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				appIcon(c, iconAlert, 11, p.danger)
				ui.Text(c, a.keysEditErr).FontSize(11).LineHeight(1.4).TextColor(p.danger).Grow(1)
			})
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Spacer(c)
			softButton(c, p, T("清除绑定"), false, func() { a.saveShortcut(def.ID, "none") })
			softButton(c, p, T("取消"), false, func() { a.cancelKeyEdit() })
		})
	})
}

func (a *App) openShortcutOverview() {
	a.shortcutOverviewOpen = true
	a.shortcutOverviewScroll = ui.ScrollState{}
	a.redraw()
}

func (a *App) closeShortcutOverview() {
	if a.shortcutOverviewOpen {
		a.shortcutOverviewOpen = false
		a.redraw()
	}
}

// shortcutOverviewOverlay is the ⌘/ cheat sheet: every shortcut in one calm
// two-column-glyph list, grouped by app / global, with the user's bindings.
func (a *App) shortcutOverviewOverlay(c *ui.Context, p palette) {
	if !a.shortcutOverviewOpen {
		return
	}
	layer := ui.Box(c).Key("keys-overview-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Modal().Center()
	if !p.paper {
		layer.Material(glass.Blur{Radius: 28})
	}
	layer.Background(scrimColorA(p, p.scrimA)).
		OnClick(func() { a.closeShortcutOverview() })
	layer.Children(func() {
		card := ui.Column(c).Key("keys-overview-card").Width(560).MaxWidthPercent(92).
			Height(600).MaxHeightPercent(86).Background(p.surface).Border(1, p.borderStrong).
			Radius(22).Shadow(0, 24, 64, 0, shadowColor(p, 0.45)).Clip()
		if p.paper {
			handOutline(card, p, 20, 0x5CE, handLineStrong)
		}
		card.OnClick(func() {})
		card.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Padding(22, 24, 12, 24).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					kt := ui.Text(c, T("快捷键总览")).FontSize(20).FontWeight(700).LetterSpacing(-0.3).TextColor(p.text)
					handUnderline(kt, p, 1, 0x5CF, p.highlighter.Alpha(0.68))
					ui.Text(c, T("所有快捷键都可以在 设置 → 快捷键 中自定义")).FontSize(12).TextColor(p.muted)
				})
				iconButton(c, p, iconX, 28, T("关闭快捷键总览"), func() { a.closeShortcutOverview() })
			})
			if p.paper {
				handRule(c, p, 0x5D0)
			} else {
				ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			}
			ui.Scroll(c).Key("keys-overview-scroll").Grow(1).FillWidth().TrackScroll(&a.shortcutOverviewScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(14, 24, 18, 24).Gap(16).Children(func() {
					for _, group := range []string{"app", "global"} {
						title := T("应用内快捷键")
						if group == "global" {
							title = T("全局快捷键")
						}
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							ui.Text(c, title).FontSize(11.5).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
							gc := ui.Column(c).FillWidth().Background(p.sidebarSolid).Radius(14).Padding(4).Gap(1)
							if p.paper {
								handOutline(gc, p, 14, handSeed("keyov:"+group), handLineNormal)
							}
							gc.Children(func() {
								for _, def := range keyActions {
									if def.Group != group {
										continue
									}
									row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(7, 9).Radius(10)
									row.Children(func() {
										appIcon(c, def.Icon, 14, p.muted).Shrink(0)
										ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
											ui.Text(c, T(def.Label)).FontSize(12.5).FontWeight(540).TextColor(p.text).MaxLines(1)
											ui.Text(c, T(def.Desc)).FontSize(11).TextColor(p.muted).MaxLines(1)
										})
										drawKeycaps(c, p, a.shortcutAccel(def.ID), 11)
									})
								}
							})
						})
					}
				})
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(12, 24, 14, 24).Gap(8).Children(func() {
				ui.Text(c, T("按 ⌘/ 随时打开这里")).FontSize(11).TextColor(p.faint)
				ui.Spacer(c)
				softButton(c, p, T("自定义快捷键…"), false, func() {
					a.closeShortcutOverview()
					if !a.settingsOpen {
						a.openSettings()
					}
					a.selectSettingsTab("keys", "", false)
				})
				softButton(c, p, T("完成"), true, func() { a.closeShortcutOverview() })
			})
		})
	})
}
