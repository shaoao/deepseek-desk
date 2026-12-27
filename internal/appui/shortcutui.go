package appui

import (
	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// settingsShortcuts is the Settings → 指令 page: the "/" commands shown in
// the composer, with add, edit, delete and restore-defaults. It follows the
// borderless style of the memory page: soft panels, icon rows and actions that
// fade in on hover.
func (a *App) settingsShortcuts(c *ui.Context, p palette, snap service.Snapshot) {
	a.settingsItem(c, p, T("快捷指令"), func() {
		gap := float32(16)
		if a.settingsSearching() {
			gap = 10
		}
		ui.Column(c).Gap(gap).Children(func() {
			if !a.settingsSearching() {
				ui.Text(c, T("输入框指令")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint).Padding(0, 2)
			}
			intro := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(11).Radius(16)
			if !a.settingsSearching() {
				intro.Background(p.sidebarSolid).Padding(13, 15)
			}
			intro.Children(func() {
				badge := ui.Box(c).Size(30, 30).Radius(9).Background(p.accent.Alpha(0.13)).Center().Shrink(0)
				badge.Children(func() {
					ui.Icon(c, iconSliders).Size(15, 15).TextColor(p.accent)
				})
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, T("在输入框中输入 / 即可打开指令面板，选中后以标签形式加入输入框，发送时自动附带对应内容。")).
						FontSize(11.5).LineHeight(1.55).TextColor(p.muted)
					ui.Text(c, T("指令只保存在本机，可随时新增、修改或删除；触发名不区分大小写。")).
						FontSize(11.5).LineHeight(1.55).TextColor(p.faint)
				})
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if !a.settingsSearching() {
					ui.Text(c, T("我的指令")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
					if n := len(snap.Shortcuts); n > 0 {
						ui.Text(c, strconvItoa(n)).FontSize(11).FontWeight(560).TextColor(p.muted).
							Background(p.surfaceHov).Padding(1, 6).Radius(8)
					}
				} else {
					ui.Text(c, T("快捷指令")).FontSize(13.5).FontWeight(500).TextColor(p.text).Grow(1)
				}
				ui.Spacer(c)
				a.memoryQuietButton(c, p, "sc-add", T("添加指令"), iconPlus, false, func() {
					a.openShortcutEditor(nil)
				})
			})

			// The add form appears above the list; editing an existing row
			// expands in place so the form stays where the user clicked.
			if a.shortcutEditOpen && a.shortcutOrig == "" {
				a.shortcutEditor(c, p, false)
			}

			scList := ui.Column(c).Key("sc-list").FillWidth().Radius(18).Gap(2)
			if !a.settingsSearching() {
				scList.Background(p.sidebarSolid).Padding(8, 8)
			}
			scList.Children(func() {
				if len(snap.Shortcuts) == 0 {
					ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(26, 18).Children(func() {
						tile := ui.Box(c).Size(42, 42).Radius(21).Background(p.surface).Center()
						tile.Children(func() {
							ui.Icon(c, iconSliders).Size(18, 18).TextColor(p.faint)
						})
						ui.Text(c, T("还没有指令")).FontSize(13).FontWeight(550).TextColor(p.text)
						ui.Text(c, T("点击上方「添加指令」，或恢复默认指令。")).
							FontSize(11.5).TextColor(p.muted)
					})
					return
				}
				for _, sc := range snap.Shortcuts {
					sc := sc
					if a.shortcutEditOpen && a.shortcutOrig == sc.Name {
						a.shortcutEditor(c, p, true)
						continue
					}
					a.shortcutRow(c, p, sc)
				}
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				softButton(c, p, T("恢复默认指令"), false, func() {
					a.svc.ResetShortcuts()
					a.showToast(T("已恢复默认指令"))
					a.redraw()
				})
				ui.Spacer(c)
				ui.Text(c, T("选中后以图标标签加入输入框，可继续补充文字")).FontSize(10.5).TextColor(p.faint)
			})
		})
	})
}

// shortcutRow renders one shortcut as a soft hover row: icon tile, title with
// trigger pill, preview text and edit/delete actions revealed on hover.
func (a *App) shortcutRow(c *ui.Context, p palette, sc model.Shortcut) {
	row := ui.Column(c).Key("sc-row:"+sc.Name).FillWidth().Padding(10, 10).Radius(12).
		Cursor(ui.CursorDefault)
	hovered := row.Hovered()
	confirming := a.shortcutDel == sc.Name
	bgT := ui.Transparent
	if hovered || confirming {
		bgT = p.surface
	}
	row.Background(row.AnimateColor("sc-bg", bgT, motionHover))
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(11).Children(func() {
			tile := ui.Box(c).Size(32, 32).Radius(10).Background(p.accent.Alpha(0.12)).Center().Shrink(0)
			tile.Children(func() {
				ui.Icon(c, shortcutIcon(sc)).Size(15, 15).TextColor(p.accent)
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Text(c, T(sc.Title)).FontSize(13.5).FontWeight(560).TextColor(p.text).
						MaxLines(1).Shrink(1)
					ui.Text(c, "/"+sc.Name).Font(cardCodeFont(p)).FontSize(11).
						FontWeight(540).TextColor(p.accent).MaxLines(1)
				})
				if body := firstLine(sc.Body); body != "" {
					ui.Text(c, T(body)).FontSize(11.5).LineHeight(1.5).TextColor(p.muted).MaxLines(1)
				}
			})
			if confirming {
				ui.Row(c).AlignItems(ui.Center).Gap(5).Shrink(0).Children(func() {
					softButton(c, p, T("确认删除"), true, func() {
						a.shortcutDel = ""
						if a.svc.DeleteShortcut(sc.Name) {
							if a.shortcutOrig == sc.Name {
								a.shortcutEditOpen = false
							}
							a.showToast(T("已删除指令"))
						}
						a.redraw()
					})
					softButton(c, p, T("取消"), false, func() {
						a.shortcutDel = ""
						a.redraw()
					})
				})
			} else {
				acts := ui.Row(c).AlignItems(ui.Center).Gap(1).Shrink(0)
				showT := float32(0)
				if hovered {
					showT = 1
				}
				t := acts.AnimateTo("sc-acts", showT, motionHover)
				acts.Opacity(t).IgnoreInput(t < 0.5)
				acts.Children(func() {
					iconButton(c, p, iconPencil, 26, T("编辑指令"), func() {
						a.openShortcutEditor(&sc)
					})
					iconButton(c, p, iconTrash, 26, T("删除指令"), func() {
						a.shortcutDel = sc.Name
						a.redraw()
					})
				})
			}
		})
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

// shortcutEditor renders the add/edit form as a borderless soft panel.
func (a *App) shortcutEditor(c *ui.Context, p palette, inline bool) {
	title := T("添加指令")
	icon := iconPlus
	if a.shortcutOrig != "" {
		title = T("编辑指令")
		icon = iconPencil
	}
	panel := ui.Column(c).Key("sc-editor").FillWidth().Background(p.sidebarSolid).Radius(18).
		Padding(14, 16, 14, 16).Gap(10)
	if inline {
		panel.Background(p.surface).Radius(12)
	}
	panel.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, icon).Size(13, 13).TextColor(p.accent)
			ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.text)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, T("触发名")).FontSize(10.5).TextColor(p.muted)
				ui.Row(c).AlignItems(ui.Center).Gap(5).Height(32).Padding(0, 9).Radius(10).
					Background(p.surface).Children(func() {
					ui.Text(c, "/").Font(cardCodeFont(p)).FontSize(13).TextColor(p.faint)
					inp := ui.TextInputBase(c.Key("sc-name"), &a.shortcutName).Grow(1).Height(30).
						FontSize(12.5).TextColor(p.text).Placeholder(T("如 translate")).
						PlaceholderColor(p.faint).Background(ui.Transparent).Border(0, p.border).Padding(0, 0)
					if a.shortcutFocus {
						inp.AutoFocus()
						a.shortcutFocus = false
					}
				})
			})
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, T("显示名称")).FontSize(10.5).TextColor(p.muted)
				ui.TextInputBase(c.Key("sc-title"), &a.shortcutTitle).Width(150).Height(32).
					FontSize(12.5).TextColor(p.text).Placeholder(T("如 翻译")).PlaceholderColor(p.faint).
					Background(p.surface).Border(0, p.border).Radius(10).Padding(0, 10)
			})
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, T("指令内容（选中后插入输入框，可继续补充）")).FontSize(10.5).TextColor(p.muted)
			ui.TextArea(c.Key("sc-body"), &a.shortcutBody).FillWidth().Lines(3, 8).FontSize(12.5).
				Background(p.surface).Border(0, p.border).Radius(10).Padding(8, 10).
				Placeholder(T("例如：请把下面的内容翻译成中文，保持原意，只输出译文："))
		})
		if a.shortcutErr != "" {
			ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Icon(c, iconAlert).Size(12, 12).TextColor(p.danger)
				ui.Text(c, a.shortcutErr).FontSize(11.5).TextColor(p.danger)
			})
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, T("保存"), true, func() {
				_, err := a.svc.SaveShortcut(a.shortcutOrig, a.shortcutName, a.shortcutTitle, a.shortcutBody)
				if err != nil {
					a.shortcutErr = err.Error()
					a.redraw()
					return
				}
				a.shortcutEditOpen = false
				a.shortcutOrig = ""
				a.shortcutErr = ""
				a.showToast(T("已保存指令"))
				a.redraw()
			})
			softButton(c, p, T("取消"), false, func() {
				a.shortcutEditOpen = false
				a.shortcutOrig = ""
				a.shortcutErr = ""
				a.redraw()
			})
			ui.Spacer(c)
			ui.Text(c, T("触发名 1–24 个字符，不能包含空格")).FontSize(10.5).TextColor(p.faint)
		})
	})
}
