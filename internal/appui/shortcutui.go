package appui

import (
	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// settingsShortcuts is the Settings → 快捷指令 page: the "/" commands shown in
// the composer, with add, edit, delete and restore-defaults.
func (a *App) settingsShortcuts(c *ui.Context, p palette, snap service.Snapshot) {
	ui.Column(c).Gap(12).Padding(0, 2).Children(func() {
		ui.Text(c, "输入框快捷指令").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
		ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).
			Padding(13, 16).Gap(4).Children(func() {
			ui.Text(c, "在输入框中输入 / 即可打开快捷指令面板，选中后以图标标签的形式加入输入框，发送时会自动附带对应指令。").FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
			ui.Text(c, "快捷指令只保存在本机，可随时新增、修改或删除。").FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "我的指令（"+strconvItoa(len(snap.Shortcuts))+"）").FontSize(12).FontWeight(620).
				LetterSpacing(0.3).TextColor(p.faint).Grow(1)
			dataPillButton(c, p, "sc-add", "添加快捷指令", iconPlus, false, func() {
				a.openShortcutEditor(nil)
			})
		})

		if a.shortcutEditOpen {
			a.shortcutEditor(c, p)
		}

		ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).Children(func() {
			if len(snap.Shortcuts) == 0 {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(4).Padding(24, 18).Children(func() {
					ui.Icon(c, iconSliders).Size(20, 20).TextColor(p.faint)
					ui.Text(c, "还没有快捷指令").FontSize(13).FontWeight(540).TextColor(p.text)
					ui.Text(c, "点击上方「添加快捷指令」，或恢复默认指令。").FontSize(11.5).TextColor(p.muted)
				})
				return
			}
			for i, sc := range snap.Shortcuts {
				sc := sc
				if i > 0 {
					ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				}
				a.shortcutRow(c, p, sc)
			}
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, "恢复默认指令", false, func() {
				a.svc.ResetShortcuts()
				a.showToast("已恢复默认快捷指令")
				a.redraw()
			})
			ui.Spacer(c)
			ui.Text(c, "触发名不区分大小写").FontSize(10.5).TextColor(p.faint)
		})
	})
}

// shortcutRow renders one shortcut with its trigger, title, preview and
// edit/delete controls.
func (a *App) shortcutRow(c *ui.Context, p palette, sc model.Shortcut) {
	ui.Column(c).Key("sc-row:"+sc.Name).FillWidth().Padding(11, 14).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
			ui.Text(c, "/"+sc.Name).Font(cardCodeFont(p)).FontSize(12.5).FontWeight(580).TextColor(p.accent).
				Background(p.accent.Alpha(0.12)).Padding(2, 7).Radius(6)
			ui.Text(c, sc.Title).FontSize(13).FontWeight(560).TextColor(p.text).Grow(1).MaxLines(1)
			if a.shortcutDel == sc.Name {
				softButton(c, p, "确认删除", true, func() {
					a.shortcutDel = ""
					if a.svc.DeleteShortcut(sc.Name) {
						if a.shortcutOrig == sc.Name {
							a.shortcutEditOpen = false
						}
						a.showToast("已删除快捷指令")
					}
					a.redraw()
				})
				softButton(c, p, "取消", false, func() {
					a.shortcutDel = ""
					a.redraw()
				})
			} else {
				iconButton(c, p, iconPencil, 26, "编辑快捷指令", func() {
					a.openShortcutEditor(&sc)
				})
				iconButton(c, p, iconTrash, 26, "删除快捷指令", func() {
					a.shortcutDel = sc.Name
					a.redraw()
				})
			}
		})
		if body := firstLine(sc.Body); body != "" {
			ui.Text(c, body).FontSize(11.5).LineHeight(1.5).TextColor(p.muted).MaxLines(2)
		}
	})
}

// openShortcutEditor opens the inline editor for a new (nil) or existing
// shortcut.
func (a *App) openShortcutEditor(sc *model.Shortcut) {
	a.shortcutEditOpen = true
	a.shortcutErr = ""
	a.shortcutDel = ""
	a.shortcutFocus = true
	if sc == nil {
		a.shortcutOrig = ""
		a.shortcutName = ""
		a.shortcutTitle = ""
		a.shortcutBody = ""
	} else {
		a.shortcutOrig = sc.Name
		a.shortcutName = sc.Name
		a.shortcutTitle = sc.Title
		a.shortcutBody = sc.Body
	}
	a.redraw()
}

// shortcutEditor renders the add/edit form.
func (a *App) shortcutEditor(c *ui.Context, p palette) {
	title := "添加快捷指令"
	if a.shortcutOrig != "" {
		title = "编辑快捷指令"
	}
	ui.Column(c).Key("sc-editor").FillWidth().Background(p.surface).Border(1, p.borderStrong).
		Radius(14).Padding(13, 14).Gap(9).Children(func() {
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.text)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "/").Font(cardCodeFont(p)).FontSize(13).TextColor(p.faint)
			inp := ui.TextInputBase(c.Key("sc-name"), &a.shortcutName).Grow(1).Height(30).
				FontSize(12.5).TextColor(p.text).Placeholder("触发名，如 translate").PlaceholderColor(p.faint).
				Background(p.bg).Border(1, p.border).Radius(8).Padding(0, 9)
			if a.shortcutFocus {
				inp.AutoFocus()
				a.shortcutFocus = false
			}
			ui.Text(c, "显示名称").FontSize(11.5).TextColor(p.muted)
			ui.TextInputBase(c.Key("sc-title"), &a.shortcutTitle).Width(140).Height(30).
				FontSize(12.5).TextColor(p.text).Placeholder("如 翻译").PlaceholderColor(p.faint).
				Background(p.bg).Border(1, p.border).Radius(8).Padding(0, 9)
		})
		ui.Text(c, "指令内容（选中后插入输入框，可继续补充）").FontSize(11).TextColor(p.muted)
		ui.TextArea(c.Key("sc-body"), &a.shortcutBody).FillWidth().Lines(3, 8).FontSize(12.5).
			Background(p.bg).Border(1, p.border).Radius(9).Padding(8, 10).
			Placeholder("例如：请把下面的内容翻译成中文，保持原意，只输出译文：")
		if a.shortcutErr != "" {
			ui.Text(c, a.shortcutErr).FontSize(11.5).TextColor(p.danger)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, "保存", true, func() {
				_, err := a.svc.SaveShortcut(a.shortcutOrig, a.shortcutName, a.shortcutTitle, a.shortcutBody)
				if err != nil {
					a.shortcutErr = err.Error()
					a.redraw()
					return
				}
				a.shortcutEditOpen = false
				a.shortcutErr = ""
				a.showToast("快捷指令已保存")
				a.redraw()
			})
			softButton(c, p, "取消", false, func() {
				a.shortcutEditOpen = false
				a.shortcutErr = ""
				a.redraw()
			})
			ui.Spacer(c)
			ui.Text(c, "触发名 1–24 个字符，不能包含空格").FontSize(10.5).TextColor(p.faint)
		})
	})
}
