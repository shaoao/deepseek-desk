package main

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) sidebar(c *ui.Context, t *ui.Theme, p palette) {
	w := float32(268)
	if !a.settings.SidebarOpen {
		w = 0
	}
	side := ui.Column(c).Key("sidebar").Width(w).Shrink(0).ClipX().DragWindow().
		Transition(ui.ElementTransition{Animation: &motionSoft})
	side.BorderWidth(0, 1, 0, 0).BorderColor(p.hairline)
	if !c.Vibrancy() {
		side.Background(p.sidebarSolid)
	} else {
		side.Background(ui.Transparent)
	}
	side.Children(func() {
		inner := ui.Column(c).Width(268).Grow(1)
		inner.Children(func() {
			a.sidebarContent(c, t, p)
		})
	})
}

func (a *app) sidebarContent(c *ui.Context, t *ui.Theme, p palette) {
	bar := c.TitleBar()
	top := float32(14)
	if bar.Bottom > 0 {
		top = bar.Bottom + 10
	}
	ui.Column(c).Fill().Padding(top, 10, 10, 10).Children(func() {
		// 品牌与新建按钮
		ui.Row(c).Height(34).AlignItems(ui.Center).Gap(8).Padding(0, 2, 0, 4).Children(func() {
			brandMark(c, p, 22, false)
			ui.Text(c, "DeepSeek").FontSize(15).FontWeight(600).TextColor(p.text).Grow(1)
			iconButton(c, p, "square.and.pencil", "新建对话  ⌘N", 14, a.newConversation)
		})

		// 搜索框
		a.sidebarSearch(c, p)

		// 会话列表
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(0, 0, 6, 0).Children(func() {
				a.sidebarList(c, t, p)
			})
		})

		// 底部：账户与设置
		a.sidebarFooter(c, t, p)
	})
}

func (a *app) sidebarSearch(c *ui.Context, p palette) {
	box := ui.Row(c).Height(32).AlignItems(ui.Center).Gap(6).Padding(0, 10).Radius(9).
		Background(p.card).Border(1, p.hairline).Margin(6, 0, 10, 0)
	box.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
	box.Children(func() {
		sym(c, "magnifyingglass", 12, p.muted, sfsymbolsMedium)
		ui.TextInput(c, &a.query).Placeholder("搜索对话").Label("搜索对话").
			Grow(1).MinWidth(0).FontSize(13).
			Background(ui.Transparent).Border(0, ui.Transparent).Padding(0)
		if a.query != "" {
			iconButton(c, p, "xmark.circle.fill", "清除搜索", 12, func() { a.query = "" })
		}
	})
}

func (a *app) sidebarList(c *ui.Context, t *ui.Theme, p palette) {
	if q := strings.TrimSpace(a.query); q != "" {
		res := filterConversations(a.convs, q)
		if len(res) == 0 {
			a.sidebarEmpty(c, p, "没有找到相关对话", "换个关键词试试")
			return
		}
		ui.Text(c, "搜索结果").FontSize(11).FontWeight(600).TextColor(p.muted).Padding(8, 10, 4, 10)
		ui.Column(c).Gap(1).Children(func() {
			for _, conv := range res {
				a.convRow(c, t, p, conv, conv.ID == a.activeID)
			}
		})
		return
	}
	if len(a.convs) == 0 {
		a.sidebarEmpty(c, p, "还没有对话", "点击右上角的按钮开始新的对话")
		return
	}
	groups := groupConversations(a.convs, time.Now())
	ui.Column(c).Gap(1).Children(func() {
		for _, g := range groups {
			ui.Text(c, g.Title).FontSize(11).FontWeight(600).TextColor(p.muted).Padding(10, 10, 4, 10)
			for _, conv := range g.Convs {
				a.convRow(c, t, p, conv, conv.ID == a.activeID)
			}
		}
	})
}

func (a *app) sidebarEmpty(c *ui.Context, p palette, title, hint string) {
	ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(34, 16, 20, 16).Children(func() {
		ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(p.muted)
		ui.Text(c, hint).FontSize(11.5).TextColor(p.muted).Opacity(0.75)
	})
}

// convRow 渲染侧栏里的一行会话；支持就地重命名与悬停菜单。
func (a *app) convRow(c *ui.Context, t *ui.Theme, p palette, conv *Conversation, active bool) {
	if a.renamingID == conv.ID {
		box := ui.Row(c).Key("row:"+conv.ID).Height(36).AlignItems(ui.Center).Gap(4).Padding(0, 6, 0, 10).Radius(9).
			Background(p.card).Border(1, p.accentLine)
		box.Transition(rowTransition)
		box.Children(func() {
			in := ui.TextInput(c, &a.renameText).AutoFocus().Grow(1).MinWidth(0).FontSize(13).
				Background(ui.Transparent).Border(0, ui.Transparent).Padding(0, 4).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						a.renameCancel()
						return true
					}
					return false
				})
			if in.Submitted() {
				a.renameCommit()
			}
			iconButton(c, p, "checkmark", "保存名称", 12, a.renameCommit)
		})
		return
	}

	row := ui.Row(c).Key("row:"+conv.ID).Height(36).AlignItems(ui.Center).Gap(6).Padding(0, 6, 0, 10).Radius(9).
		Cursor(ui.CursorPointer).Label(conv.displayTitle()).Transition(rowTransition)
	if active {
		row.Background(p.accentSoft)
	} else if row.Hovered() {
		row.Background(p.cardHover)
	}

	var more ui.Element
	showMore := false
	row.Children(func() {
		if conv.Pinned {
			sym(c, "pin.fill", 10, p.accent, sfsymbolsSemibold)
		}
		titleCol := p.text
		if active && c.WindowActive() {
			titleCol = p.accent
		}
		ui.Text(c, conv.displayTitle()).FontSize(13).FontWeight(500).TextColor(titleCol).SingleLine().Grow(1).MinWidth(0)
		if a.runs[conv.ID] != nil {
			// 正在生成：一个呼吸的小圆点
			dot := ui.Box(c).Key("run:"+conv.ID).Size(6, 6).Radius(3).Background(p.accent).Margin(0, 6, 0, 0)
			phase := dot.Loop("pulse", 1100*time.Millisecond, ui.Linear)
			dot.Opacity(0.35 + 0.65*float32(0.5+0.5*math.Sin(float64(phase)*2*math.Pi)))
		} else if row.Hovered() || active {
			showMore = true
			more = iconButton(c, p, "ellipsis", "更多操作", 13, func() {
				if a.menuFor == conv.ID {
					a.menuFor = ""
				} else {
					a.menuFor = conv.ID
				}
			})
		}
	})

	if showMore {
		open := a.menuFor == conv.ID
		ui.Popover(c, more, &open, func() {
			a.rowMenu(c, p, conv)
		})
		if open != (a.menuFor == conv.ID) {
			if open {
				a.menuFor = conv.ID
			} else {
				a.menuFor = ""
			}
		}
	}

	if row.Clicked() {
		a.selectConversation(conv.ID)
	}
}

func (a *app) rowMenu(c *ui.Context, p palette, conv *Conversation) {
	ui.Column(c).Width(168).Padding(5).Gap(1).Children(func() {
		a.menuItem(c, p, "pencil", "重命名", false, func() {
			a.renamingID = conv.ID
			a.renameText = conv.displayTitle()
			a.menuFor = ""
		})
		pinLabel := "置顶"
		if conv.Pinned {
			pinLabel = "取消置顶"
		}
		a.menuItem(c, p, "pin", pinLabel, false, func() {
			a.togglePin(conv.ID)
			a.menuFor = ""
		})
		ui.Box(c).Height(1).Background(p.hairline).Margin(4, 4)
		a.menuItem(c, p, "trash", "删除对话", true, func() {
			a.menuFor = ""
			a.deleteConversation(c, conv.ID)
		})
	})
}

func (a *app) menuItem(c *ui.Context, p palette, icon, label string, danger bool, fn func()) {
	row := ui.Row(c).Height(30).AlignItems(ui.Center).Gap(8).Padding(0, 8).Radius(7).Cursor(ui.CursorPointer).Label(label)
	col := p.text
	if danger {
		col = p.danger
	}
	if row.Hovered() {
		if danger {
			row.Background(p.dangerSoft)
		} else {
			row.Background(p.cardHover)
		}
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 110 * time.Millisecond})
	row.Children(func() {
		sym(c, icon, 12, col, sfsymbolsMedium)
		ui.Text(c, label).FontSize(12.5).TextColor(col)
	})
	if row.Clicked() {
		fn()
	}
}

func (a *app) sidebarFooter(c *ui.Context, t *ui.Theme, p palette) {
	ui.Column(c).Shrink(0).Gap(2).Padding(2, 0, 0, 0).Children(func() {
		ui.Box(c).Height(1).Background(p.hairline).Margin(2, 4, 8, 4)

		if a.apiKey == "" {
			btn := ui.Row(c).Height(34).AlignItems(ui.Center).Gap(8).Padding(0, 10).Radius(9).
				Background(p.accentSoft).Cursor(ui.CursorPointer).Label("配置 API Key")
			if btn.Hovered() {
				btn.Background(p.accentSoftHi)
			}
			btn.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
			btn.Children(func() {
				sym(c, "key.fill", 12, p.accent, sfsymbolsSemibold)
				ui.Text(c, "配置 API Key").FontSize(12.5).FontWeight(600).TextColor(p.accent).Grow(1)
				sym(c, "chevron.right", 9, p.accent, sfsymbolsSemibold)
			})
			if btn.Clicked() {
				a.openSettings(0)
			}
		} else {
			bal := ui.Row(c).Height(30).AlignItems(ui.Center).Gap(7).Padding(0, 10).Radius(8).
				Cursor(ui.CursorPointer).Label("账户余额").Tooltip("点击刷新余额")
			if bal.Hovered() {
				bal.Background(p.cardHover)
			}
			bal.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
			bal.Children(func() {
				dot := p.success
				amount, _ := a.balance.display()
				label := "余额查询中…"
				if a.balanceErr != "" {
					dot = p.warning
					label = "余额不可用"
				}
				if amount != "" {
					label = "余额 " + amount
				}
				if a.balanceLoading && amount == "" {
					label = "正在查询余额…"
				}
				sym(c, "circle.fill", 6, dot, sfsymbolsMedium)
				ui.Text(c, label).FontSize(12).TextColor(p.muted).Grow(1)
				if a.balanceLoading {
					ui.Spinner(c)
				} else {
					sym(c, "arrow.clockwise", 10, p.muted, sfsymbolsMedium)
				}
			})
			if bal.Clicked() {
				a.refreshBalance()
			}
		}

		row := ui.Row(c).Height(34).AlignItems(ui.Center).Gap(8).Padding(0, 10).Radius(9).
			Cursor(ui.CursorPointer).Label("设置")
		if row.Hovered() {
			row.Background(p.cardHover)
		}
		row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
		row.Children(func() {
			sym(c, "gearshape", 13, p.muted, sfsymbolsMedium)
			ui.Text(c, "设置").FontSize(13).TextColor(p.text).Grow(1)
			ui.Text(c, "⌘,").FontSize(11).TextColor(p.muted)
		})
		if row.Clicked() {
			a.openSettings(0)
		}
	})
}
