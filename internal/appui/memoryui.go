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

// notifyNewMemory shows a brief toast when automatic extraction just stored a
// new memory, so the user always knows what the app remembered.
func (a *App) notifyNewMemory(snap service.Snapshot) {
	top := ""
	src := ""
	if len(snap.Memories) > 0 {
		top, src = snap.Memories[0].ID, snap.Memories[0].Source
	}
	if a.memTopID == "" {
		a.memTopID = top
		return
	}
	if top == a.memTopID {
		return
	}
	a.memTopID = top
	if src == model.MemorySourceAuto && snap.Settings.MemoryEnabled {
		content := ""
		for _, m := range snap.Memories {
			if m.ID == top {
				content = m.Content
				break
			}
		}
		if r := []rune(content); len(r) > 26 {
			content = string(r[:26]) + "…"
		}
		if content != "" {
			a.showToast("已记住：" + content)
		}
	}
}

// settingsMemory is the Settings → 记忆 page: switches, the editable memory
// library and local backup/restore.
func (a *App) settingsMemory(c *ui.Context, p palette, snap service.Snapshot) {
	s := snap.Settings
	ui.Column(c).Gap(12).Padding(0, 2).Children(func() {
		ui.Text(c, "长期记忆").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
		ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).Children(func() {
			a.toggleRow(c, p, "启用长期记忆",
				"发送消息时自动带入已记住的偏好与背景；与当前明确要求冲突时以当前要求为准，界面与复制内容中不会显示。",
				s.MemoryEnabled, func(v bool) {
					a.svc.PatchSettings(func(st *model.Settings) { st.MemoryEnabled = v })
				})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(0, 2).Opacity(pickF(s.MemoryEnabled, 1, 0.45)).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "自动提取记忆").FontSize(13.5).FontWeight(500).TextColor(p.text)
					ui.Text(c, "识别消息里的“记住…”指令，以及长期偏好与个人信息；可随时在下方修改或删除。").
						FontSize(11.5).LineHeight(1.5).TextColor(p.muted)
				})
				toggleSwitch(c, p, "toggle:自动提取记忆", s.MemoryAuto, !s.MemoryEnabled, func() {
					a.svc.PatchSettings(func(st *model.Settings) { st.MemoryAuto = !st.MemoryAuto })
				})
			})
		})

		// Memory library header with an add action.
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "记忆库（"+strconvItoa(len(snap.Memories))+"）").FontSize(12).FontWeight(620).
				LetterSpacing(0.3).TextColor(p.faint).Grow(1)
			dataPillButton(c, p, "mem-add", "添加记忆", iconPlus, false, func() {
				a.memNewOpen = true
				a.memNewText = ""
				a.memErr = ""
				a.memConfirmClear = false
				a.memNewFocus = true
				a.redraw()
			})
		})

		if a.memNewOpen {
			a.memoryEditor(c, p, "mem-new", "新记忆", &a.memNewText, "例如：回答尽量简洁，先给结论", func() {
				if _, ok := a.svc.AddMemory(a.memNewText); !ok {
					a.memErr = "内容太短、过长，或与已有记忆重复"
					a.redraw()
					return
				}
				a.memNewOpen = false
				a.memNewText = ""
				a.memErr = ""
				a.showToast("已添加记忆")
				a.redraw()
			}, func() {
				a.memNewOpen = false
				a.memErr = ""
				a.redraw()
			})
		}

		ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).Children(func() {
			if len(snap.Memories) == 0 {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(4).Padding(26, 18).Children(func() {
					ui.Icon(c, iconMemory).Size(20, 20).TextColor(p.faint)
					ui.Text(c, "还没有记忆").FontSize(13).FontWeight(540).TextColor(p.text)
					ui.Text(c, "在对话里说“记住：我喜欢简洁的回答”，或点击上方「添加记忆」。").FontSize(11.5).
						LineHeight(1.5).TextColor(p.muted).MaxWidthPercent(86)
				})
				return
			}
			for i, m := range snap.Memories {
				m := m
				if i > 0 {
					ui.Box(c).Height(1).FillWidth().Background(p.hairline)
				}
				if a.memEditID == m.ID {
					a.memoryEditor(c, p, "mem-edit:"+m.ID, "编辑记忆", &a.memEditText, "", func() {
						if !a.svc.UpdateMemory(m.ID, a.memEditText) {
							a.memErr = "内容太短、过长，或与已有记忆重复"
							a.redraw()
							return
						}
						a.memEditID = ""
						a.memEditText = ""
						a.memErr = ""
						a.showToast("记忆已更新")
						a.redraw()
					}, func() {
						a.memEditID = ""
						a.memErr = ""
						a.redraw()
					})
					continue
				}
				a.memoryRow(c, p, m)
			}
		})

		ui.Text(c, "备份与恢复").FontSize(12).FontWeight(620).LetterSpacing(0.3).TextColor(p.faint)
		ui.Column(c).FillWidth().Background(p.surface).Border(1, p.border).Radius(14).Children(func() {
			a.dataActionRow(c, p, "导出记忆库", "把全部记忆保存为 JSON 文件到“下载”文件夹，便于备份或迁移。", "导出", func() {
				a.exportMemories()
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			a.dataActionRow(c, p, "导入记忆库", "从 JSON 备份恢复记忆，自动跳过重复内容。", "导入", func() {
				a.importMemories()
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
			label := "清空"
			if a.memConfirmClear {
				label = "确认清空"
			}
			a.dataActionRow(c, p, "清空全部记忆", "删除本机保存的所有记忆，不可撤销；建议先导出备份。", label, func() {
				if !a.memConfirmClear {
					a.memConfirmClear = true
					a.redraw()
					return
				}
				a.memConfirmClear = false
				a.svc.ClearMemories()
				a.showToast("已清空全部记忆")
				a.redraw()
			})
		})
		ui.Text(c, "记忆只保存在本机数据库中，不会上传到服务器；发送消息时作为隐藏指令附带，可在任意一条消息中继续生效。").
			FontSize(11).LineHeight(1.5).TextColor(p.faint)
	})
}

// memoryRow renders one stored memory with its source badge and edit/delete
// actions.
func (a *App) memoryRow(c *ui.Context, p palette, m model.Memory) {
	ui.Column(c).Key("mem-row:"+m.ID).FillWidth().Padding(12, 14).Gap(7).Children(func() {
		ui.Text(c, m.Content).FontSize(13).LineHeight(1.5).TextColor(p.text).FillWidth()
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			badge := "手动"
			if m.Source == model.MemorySourceAuto {
				badge = "自动"
			}
			ui.Text(c, badge).FontSize(10).FontWeight(560).TextColor(p.muted).
				Background(p.surfaceHov).Padding(2, 6).Radius(5)
			if m.UpdatedAt > 0 {
				ui.Text(c, time.UnixMilli(m.UpdatedAt).Format("2006-01-02 15:04")).FontSize(10.5).TextColor(p.faint)
			}
			ui.Spacer(c)
			iconButton(c, p, iconPencil, 26, "编辑记忆", func() {
				a.memEditID = m.ID
				a.memEditText = m.Content
				a.memEditFocus = true
				a.memErr = ""
				a.memNewOpen = false
				a.redraw()
			})
			iconButton(c, p, iconTrash, 26, "删除记忆", func() {
				if a.svc.DeleteMemory(m.ID) {
					if a.memEditID == m.ID {
						a.memEditID = ""
					}
					a.showToast("已删除记忆")
					a.redraw()
				}
			})
		})
	})
}

// memoryEditor renders an inline card for writing or editing a memory.
func (a *App) memoryEditor(c *ui.Context, p palette, key, title string, text *string, placeholder string, onSave, onCancel func()) {
	ui.Column(c).Key(key).FillWidth().Background(p.surface).Border(1, p.borderStrong).Radius(14).
		Padding(12, 14).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.text)
		ta := ui.TextArea(c.Key(key+":input"), text).FillWidth().Lines(2, 6).FontSize(13).
			Background(p.bg).Border(1, p.border).Radius(9).Padding(8, 10).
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
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			softButton(c, p, "保存", true, onSave)
			softButton(c, p, "取消", false, onCancel)
			ui.Spacer(c)
			ui.Text(c, "2–300 字，保存在本机").FontSize(10.5).TextColor(p.faint)
		})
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
		a.showToast("导出失败：无法访问下载文件夹")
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
		a.showToast("导出失败")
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
		a.showToast("导出失败：无法写入文件")
		return
	}
	a.showToast("已导出 " + strconvItoa(len(list)) + " 条记忆到下载文件夹")
}

// importMemories merges memories from a JSON backup chosen by the user.
func (a *App) importMemories() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       "选择记忆库备份",
			ButtonLabel: "导入",
			Message:     "选择由 DeepMac 导出的记忆库 JSON 文件",
			Multiple:    false,
			Filters: []mygo.FileFilter{
				{Name: "记忆库备份", Extensions: []string{"json"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		if err != nil || len(data) > 4<<20 {
			a.showToastOnUI("导入失败：无法读取文件或文件过大")
			return
		}
		var payload memoryExportFile
		var imported []model.Memory
		if err := json.Unmarshal(data, &payload); err == nil && len(payload.Memories) > 0 {
			imported = payload.Memories
		} else {
			if err := json.Unmarshal(data, &imported); err != nil || len(imported) == 0 {
				a.showToastOnUI("导入失败：文件格式不正确")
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
		a.showToastOnUI("已导入 " + strconvItoa(added) + " 条记忆")
	}()
}
