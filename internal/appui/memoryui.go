package appui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// memoryExportFile is the JSON envelope written by "导出记忆库" and accepted by
// "导入记忆库" (a bare array of memories is accepted too).
type memoryExportFile struct {
	App        string         `json:"app"`
	Version    int            `json:"version"`
	ExportedAt int64          `json:"exported_at"`
	Memories   []model.Memory `json:"memories"`
}

// settingsMemory is the Settings → 记忆 page: switches, the editable memory
// library and local backup/restore. It is deliberately borderless: soft
// surfaces, generous spacing and quiet section labels instead of boxes and
// dividers.
func (a *App) settingsMemory(c *ui.Context, p palette, snap service.Snapshot) {
	s := snap.Settings
	ui.Column(c).Gap(18).Padding(0, 2).Children(func() {
		// ---- switches -----------------------------------------------------
		ui.Column(c).Gap(6).Children(func() {
			if !a.settingsSearching() {
				ui.Text(c, T("记忆")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint).Padding(0, 2)
			}
			box := ui.Column(c).FillWidth().Radius(16).Gap(14)
			if !a.settingsSearching() {
				box.Background(p.sidebarSolid).Padding(15, 16, 15, 16)
			}
			box.Children(func() {
				a.toggleRow(c, p, T("启用长期记忆"),
					T("发送消息时自动带入已记住的偏好与背景。回答末尾会附一段隐藏的记忆更新协议，由当前回答模型顺带判断记下、更新或忘掉哪些内容；界面与复制内容中不会显示。"),
					s.MemoryEnabled, func(v bool) {
						a.svc.PatchSettings(func(st *model.Settings) { st.MemoryEnabled = v })
					})
				a.settingsItem(c, p, T("自动整理记忆"), func() {
					ui.Row(c).AlignItems(ui.Center).Gap(12).Opacity(pickF(s.MemoryEnabled, 1, 0.42)).Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, T("自动整理记忆")).FontSize(13.5).FontWeight(500).TextColor(p.text)
							ui.Text(c, T("开启后，每次回答都由模型顺带提炼值得长期记住的信息并写入记忆库：不新增请求、不新建服务端会话、不上传额外内容；关闭后只响应你明确提出的记住或忘掉请求。")).
								FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
						})
						toggleSwitch(c, p, "toggle:自动整理记忆", s.MemoryAuto, !s.MemoryEnabled, func() {
							a.svc.PatchSettings(func(st *model.Settings) { st.MemoryAuto = !st.MemoryAuto })
						})
					})
				})
			})
		})

		// ---- memory library ------------------------------------------------
		a.settingsItem(c, p, T("记忆库管理"), func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(0, 2).Children(func() {
					ui.Text(c, T("记忆库")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
					if n := len(snap.Memories); n > 0 {
						ui.Text(c, strconvItoa(n)).FontSize(11).FontWeight(560).TextColor(p.muted).
							Background(p.surfaceHov).Padding(1, 6).Radius(8)
					}
					ui.Spacer(c)
					a.memoryQuietButton(c, p, "mem-add", T("添加记忆"), iconPlus, false, func() {
						a.memNewOpen = true
						a.memNewText = ""
						a.memErr = ""
						a.memConfirmClear = false
						a.memNewFocus = true
						a.memEditID = ""
						a.redraw()
					})
				})

				if a.memNewOpen {
					a.memoryEditor(c, p, "mem-new", T("新记忆"), &a.memNewText, T("例如：回答尽量简洁，先给结论"), func() {
						if _, ok := a.svc.AddMemory(a.memNewText); !ok {
							a.memErr = T("内容太短、过长，或与已有记忆重复")
							a.redraw()
							return
						}
						a.memNewOpen = false
						a.memNewText = ""
						a.memErr = ""
						a.showToast(T("已添加记忆"))
						a.redraw()
					}, func() {
						a.memNewOpen = false
						a.memErr = ""
						a.redraw()
					})
				}

				if len(snap.Memories) == 0 && !a.memNewOpen {
					if !a.settingsSearching() {
						a.memoryEmptyState(c, p)
					}
					return
				}
				if len(snap.Memories) == 0 {
					return
				}
				// One quiet article panel holds every memory as one flowing
				// paragraph of plain text; code-like items are hidden, and 编辑
				// switches to a compact list for changing or removing items.
				plain := make([]string, 0, len(snap.Memories))
				for _, m := range snap.Memories {
					if t := service.MemoryDisplayText(m.Content); t != "" {
						plain = append(plain, t)
					}
				}
				memList := ui.Column(c).Key("mem-list").FillWidth().Radius(18).Gap(10)
				if !a.settingsSearching() {
					memList.Background(p.sidebarSolid).Padding(14, 16, 14, 16)
				}
				memList.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Icon(c, iconMemory).Size(12, 12).TextColor(p.faint)
						ui.Text(c, T("全部记忆保存在本机 · 自动整理的新内容会追加到这里")).FontSize(10.5).TextColor(p.faint)
						ui.Spacer(c)
						label, icon := T("编辑"), iconPencil
						if a.memListEdit {
							label, icon = T("完成"), iconCheck
						}
						a.memoryQuietButton(c, p, "mem-edit-toggle", label, icon, false, func() {
							a.memListEdit = !a.memListEdit
							a.memEditID = ""
							a.memErr = ""
							a.redraw()
						})
					})
					if a.memEditID != "" {
						var editing model.Memory
						found := false
						for _, m := range snap.Memories {
							if m.ID == a.memEditID {
								editing, found = m, true
								break
							}
						}
						if found {
							a.memoryEditor(c, p, "mem-edit:"+editing.ID, T("编辑记忆"), &a.memEditText, "", func() {
								if !a.svc.UpdateMemory(editing.ID, a.memEditText) {
									a.memErr = T("内容太短、过长，或与已有记忆重复")
									a.redraw()
									return
								}
								a.memEditID = ""
								a.memEditText = ""
								a.memErr = ""
								a.showToast(T("记忆已更新"))
								a.redraw()
							}, func() {
								a.memEditID = ""
								a.memErr = ""
								a.redraw()
							})
						}
					}
					switch {
					case len(plain) == 0:
						ui.Text(c, T("记忆只展示纯文字内容，包含代码或复杂格式的条目已自动隐藏。")).
							FontSize(12).LineHeight(1.7).TextColor(p.faint)
					case a.memListEdit:
						ui.Column(c).Gap(2).Children(func() {
							for i, m := range snap.Memories {
								i, m := i, m
								text := service.MemoryDisplayText(m.Content)
								if text == "" {
									text = T("（已隐藏的复杂内容）")
								}
								a.memoryEditRow(c, p, i, m, text)
							}
						})
					default:
						// One flowing paragraph: no bullets, no per-item rows.
						ui.Text(c, strings.Join(plain, " · ")).Key("mem-text").
							FontSize(13.5).LineHeight(1.9).TextColor(p.text).
							FillWidth().Selectable()
					}
				})
			})
		})

		// ---- backup & restore ----------------------------------------------
		ui.Column(c).Gap(6).Children(func() {
			if !a.settingsSearching() {
				ui.Text(c, T("备份与恢复")).FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint).Padding(0, 2)
			}
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				a.settingsItem(c, p, T("导出记忆库"), func() {
					a.memoryActionRow(c, p, T("导出记忆库"), T("把全部记忆保存为 JSON 文件到“下载”文件夹，便于备份或迁移。"), T("导出"), func() {
						a.exportMemories()
					})
				})
				a.settingsItem(c, p, T("导入记忆库"), func() {
					a.memoryActionRow(c, p, T("导入记忆库"), T("从 JSON 备份恢复记忆，自动跳过重复内容。"), T("导入"), func() {
						a.importMemories()
					})
				})
				a.settingsItem(c, p, T("清空全部记忆"), func() {
					label := T("清空")
					if a.memConfirmClear {
						label = T("确认清空")
					}
					a.memoryActionRow(c, p, T("清空全部记忆"), T("删除本机保存的所有记忆，不可撤销；建议先导出备份。"), label, func() {
						if !a.memConfirmClear {
							a.memConfirmClear = true
							a.redraw()
							return
						}
						a.memConfirmClear = false
						a.svc.ClearMemories()
						a.showToast(T("已清空全部记忆"))
						a.redraw()
					})
				})
			})
		})

		if !a.settingsSearching() {
			ui.Row(c).AlignItems(ui.Start).Gap(7).Padding(0, 2).Children(func() {
				ui.Icon(c, iconInfo).Size(12, 12).TextColor(p.faint).Margin(1, 0, 0, 0)
				ui.Text(c, T("记忆只保存在本机数据库中，不会上传到服务器；发送消息时作为隐藏指令附带，可在任意一条消息中继续生效。")).
					FontSize(11).LineHeight(1.5).TextColor(p.faint).Grow(1)
			})
		}
	})
}

// memoryQuietButton is a borderless pill action used on the memory page.
func (a *App) memoryQuietButton(c *ui.Context, p palette, key, label string, icon *ui.SVG, danger bool, onClick func()) ui.Element {
	btn := ui.Row(c).Key(key).Height(28).Padding(0, 10).Radius(14).Gap(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).OnClick(onClick)
	hovered := btn.Hovered()
	bgT := p.surfaceHov
	fgT := p.muted
	if hovered {
		bgT = p.surfacePress
		fgT = p.text
	}
	if danger {
		fgT = p.danger
	}
	btn.Background(btn.AnimateColor("mq-bg", bgT, motionHover))
	btn.Children(func() {
		fg := btn.AnimateColor("mq-fg", fgT, motionHover)
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(fg)
		}
		ui.Text(c, label).FontSize(12).FontWeight(550).TextColor(fg)
	})
	return btn
}

// memoryEmptyState is the quiet empty state of the memory library.
func (a *App) memoryEmptyState(c *ui.Context, p palette) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(30, 20).Children(func() {
		tile := ui.Box(c).Size(44, 44).Radius(22).Background(p.sidebarSolid).Center()
		tile.Children(func() {
			ui.Icon(c, iconMemory).Size(19, 19).TextColor(p.faint)
		})
		ui.Text(c, T("还没有记忆")).FontSize(13).FontWeight(550).TextColor(p.text)
		ui.Text(c, T("在对话里自然聊到你的偏好、背景或工作习惯，DeepSeek 会自动整理成记忆；也可以点击「添加记忆」手动记录。")).
			FontSize(11.5).LineHeight(1.55).TextColor(p.muted).AlignSelf(ui.Center).MaxWidthPercent(80)
	})
}

// memoryEditRow is one quiet editable row shown only while the library is in
// edit mode: index, plain text, and edit/delete actions.
func (a *App) memoryEditRow(c *ui.Context, p palette, idx int, m model.Memory, text string) {
	row := ui.Row(c).Key("mem-erow:"+m.ID).FillWidth().AlignItems(ui.Center).Gap(8).
		Padding(7, 8, 7, 8).Radius(10)
	hovered := row.Hovered()
	bgT := ui.Transparent
	if hovered {
		bgT = p.surface
	}
	row.Background(row.AnimateColor("mem-ebg", bgT, motionHover))
	row.Children(func() {
		ui.Text(c, strconvItoa(idx+1)).FontSize(11).FontWeight(540).TextColor(p.faint).Width(18).Shrink(0)
		ui.Text(c, text).FontSize(12.5).LineHeight(1.6).TextColor(p.text).Grow(1).MaxLines(2).Selectable()
		iconButton(c, p, iconPencil, 24, T("编辑记忆"), func() {
			a.memEditID = m.ID
			a.memEditText = m.Content
			a.memEditFocus = true
			a.memErr = ""
			a.memNewOpen = false
			a.redraw()
		})
		iconButton(c, p, iconTrash, 24, T("删除记忆"), func() {
			if a.svc.DeleteMemory(m.ID) {
				if a.memEditID == m.ID {
					a.memEditID = ""
				}
				a.showToast(T("已删除记忆"))
				a.redraw()
			}
		})
	})
}

// memoryEditor renders a borderless inline editor for writing or editing a
// memory: a soft surface with a seamless text field and pill actions.
func (a *App) memoryEditor(c *ui.Context, p palette, key, title string, text *string, placeholder string, onSave, onCancel func()) {
	ui.Column(c).Key(key).FillWidth().Background(p.surfaceHov).Radius(14).
		Padding(12, 14, 12, 14).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(600).LetterSpacing(0.2).TextColor(p.muted)
		ta := ui.TextArea(c.Key(key+":input"), text).FillWidth().Lines(2, 6).FontSize(13).
			Background(p.surface).Border(0, p.border).Radius(10).Padding(8, 10).
			Placeholder(placeholder)
		if a.memNewFocus && key == "mem-new" || a.memEditFocus && strings.HasPrefix(key, "mem-edit:") {
			ta.AutoFocus()
			if ta.Focused() {
				a.memNewFocus, a.memEditFocus = false, false
			}
		}
		if a.memErr != "" {
			ui.Text(c, a.memErr).FontSize(11.5).TextColor(p.danger)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			softButton(c, p, T("保存"), true, onSave)
			softButton(c, p, T("取消"), false, onCancel)
			ui.Spacer(c)
			ui.Text(c, T("2–300 字 · 仅保存在本机")).FontSize(10.5).TextColor(p.faint)
		})
	})
}

// memoryActionRow is a borderless backup/restore row with a quiet action
// label on the right; hovering tints the whole row.
func (a *App) memoryActionRow(c *ui.Context, p palette, title, desc, action string, onClick func()) {
	pv := a.settingsRowPadding(12, 0)
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(pv, pv, pv, pv).Radius(12)
	hovered := row.Hovered()
	bgT := ui.Transparent
	if hovered {
		bgT = p.sidebarSolid
	}
	row.Background(row.AnimateColor("mact-bg", bgT, motionHover))
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(520).TextColor(p.text)
			ui.Text(c, desc).FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
		})
		danger := strings.Contains(action, T("清空"))
		a.memoryQuietButton(c, p, "mem-act:"+action, action, nil, danger, onClick)
	})
}

// downloadsDirectory returns the user's Downloads folder.
func downloadsDirectory() (string, error) {
	dir, err := mygo.App.Path(mygo.PathDownloads)
	if err == nil && strings.TrimSpace(dir) != "" {
		return dir, nil
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		return "", herr
	}
	return filepath.Join(home, "Downloads"), nil
}

// exportMemories writes the memory library to a JSON file in Downloads.
func (a *App) exportMemories() {
	list := a.svc.Memories()
	dir, err := downloadsDirectory()
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err != nil {
		a.showToast(T("导出失败：无法访问下载文件夹"))
		return
	}
	payload := memoryExportFile{
		App: "DeepMac", Version: 1, ExportedAt: model.NowMillis(), Memories: list,
	}
	if payload.Memories == nil {
		payload.Memories = []model.Memory{}
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		a.showToast(T("导出失败"))
		return
	}
	base := "deepmac-memories-" + time.Now().Format("20060102-150405")
	name := base + ".json"
	for i := 2; ; i++ {
		if _, statErr := os.Stat(filepath.Join(dir, name)); os.IsNotExist(statErr) {
			break
		}
		name = base + "-" + strconvItoa(i) + ".json"
	}
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
		a.showToast(T("导出失败：无法写入文件"))
		return
	}
	a.showToast(T("已导出 ") + strconvItoa(len(list)) + T(" 条记忆到下载文件夹"))
}

// importMemories merges memories from a JSON backup chosen by the user.
func (a *App) importMemories() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       T("选择记忆库备份"),
			ButtonLabel: T("导入"),
			Message:     T("选择由 DeepMac 导出的记忆库 JSON 文件"),
			Multiple:    false,
			Filters: []mygo.FileFilter{
				{Name: T("记忆库备份"), Extensions: []string{"json"}},
				{Name: T("所有文件"), Extensions: []string{"*"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		if err != nil || len(data) > 4<<20 {
			a.showToastOnUI(T("导入失败：无法读取文件或文件过大"))
			return
		}
		var payload memoryExportFile
		var imported []model.Memory
		if err := json.Unmarshal(data, &payload); err == nil && len(payload.Memories) > 0 {
			imported = payload.Memories
		} else {
			if err := json.Unmarshal(data, &imported); err != nil || len(imported) == 0 {
				a.showToastOnUI(T("导入失败：文件格式不正确"))
				return
			}
		}
		existing := a.svc.Memories()
		before := len(existing)
		merged := make([]model.Memory, 0, len(existing)+len(imported))
		merged = append(merged, imported...)
		merged = append(merged, existing...)
		kept := a.svc.ReplaceMemories(merged)
		added := kept - before
		if added < 0 {
			added = 0
		}
		a.showToastOnUI(T("已导入 ") + strconvItoa(added) + T(" 条记忆"))
	}()
}
