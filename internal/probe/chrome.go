package probe

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// chromePage demonstrates the native shell: vibrancy sidebar, hidden title
// bar with the traffic lights inset, native app menu and system appearance.
func (a *App) chromePage(c *ui.Context, tk *theme.Tokens) {
	bar := c.TitleBar()
	page(c, tk, "5 · 窗口材质与原生外壳",
		"侧边栏使用系统毛玻璃（VibrancySidebar），内容卡片保持不透明；标题栏隐藏后由视图绘制并留出红绿灯位置；菜单栏与快捷键由 Go 注册。", func() {
			cardBox(c, tk, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					mode := "深色"
					if !tk.Dark {
						mode = "浅色"
					}
					chip(c, tk, "当前外观（跟随系统）", mode)
					vib := "关"
					if c.Vibrancy() {
						vib = "开"
					}
					chip(c, tk, "窗口毛玻璃", vib)
					chip(c, tk, "标题栏控件区域", fmt.Sprintf("H=%.0f L=%.0f R=%.0f B=%.0f", bar.Height, bar.Left, bar.Right, bar.Bottom))
					chip(c, tk, "外观覆盖", a.themeModeLabel())
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if action.Button(c, "切换外观（系统 → 浅色 → 深色）", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() {
						a.forceTheme = (a.forceTheme + 1) % 3
					}
					if action.Button(c, "切换侧边栏（⌘\\）", action.ButtonProps{Size: theme.Small}).Clicked() {
						a.sidebarOpen = !a.sidebarOpen
					}
				})
			})

			cardBox(c, tk, func() {
				sectionLabel(c, tk, "原生菜单栏（顶部菜单）")
				ui.Text(c, "DeepMac · 文件 · 编辑 · 视图 · 窗口 · 帮助\n视图菜单：切换侧边栏 ⌘\\、切换外观 ⇧⌘L、输入法…无障碍探针 ⌘1…⌘7").
					FontSize(13).LineHeight(1.6).TextColor(tk.TextSecondary)
				ui.Text(c, "编辑菜单提供 Undo/Redo/Cut/Copy/Paste/Select All 角色，作用于当前聚焦的文本框与 Markdown 选择。").
					FontSize(12).TextColor(tk.TextTertiary)
			})

			cardBox(c, tk, func() {
				sectionLabel(c, tk, "材质分层原则")
				ui.Text(c, "• 毛玻璃只出现在侧边栏、浮层和输入区，不叠加半透明表面。\n• 侧边栏可拖动调宽（220–340 DIP），可收起；内容区最大宽度 760 DIP 居中。\n• 深浅外观跟随系统；可用标题栏按钮强制切换以检查两套配色。").
					FontSize(13).LineHeight(1.65).TextColor(tk.TextSecondary)
			})
		})
}
