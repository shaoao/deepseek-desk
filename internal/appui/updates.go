package appui

// releaseNotes is the concise, user-facing changelog shown in About →
// 更新内容. 每个版本只保留真正能感知的变化，避免流水账。
type releaseNote struct {
	Version string
	Date    string
	Title   string
	Items   []string
}

var releaseNotes = []releaseNote{
	{
		Version: "0.6.16", Date: "2026.12.23", Title: "长期记忆、Shell 运行与输入框升级",
		Items: []string{
			"发送消息后对话平滑滚到最新位置并持续跟随新内容",
			"新增长期记忆：自动记住偏好与背景，可在设置中查看、编辑、删除，支持导出与导入备份",
			"Shell 代码块显示用途说明，可直接在本机运行并实时查看输出、随时停止",
			"输入框支持 @ 引用其他会话、/ 快捷指令，快捷指令可在设置中自定义",
			"粘贴与导入的图片支持点击放大查看，临时预览不写入磁盘",
			"回答底部新增「正在组织回答」呼吸波点动画，流式输出更顺滑，内存占用更低",
		},
	},
	{
		Version: "0.6.15", Date: "2026.12.23", Title: "设置更稳、界面更干净",
		Items: []string{
			"设置面板固定位置，点主题色、字体下拉与更新弹窗不再抖动或移位",
			"阅读样式合并进外观，界面字体与代码字体去掉底框，设置页更整洁",
			"关于移到设置最后，关于页与更新日志按简洁风格重做",
			"HTML 代码块点「运行」改回在默认浏览器打开，省心稳定",
			"移除设置页底部多余的空白浮层",
		},
	},
	{
		Version: "0.6.14", Date: "2026.12.23", Title: "丝滑预览与外观升级",
		Items: []string{
			"HTML 预览改用本地隔离源，修复空白页，支持 localStorage 与联网交互",
			"预览从右侧分栏滑出，动画期间不反复重排网页，拖动分割线更稳",
			"新增主题色调色板、界面/代码字体与字重、内容宽度设置",
			"重做关于页与多版本更新记录，优化输入框弹簧手感与内存占用",
		},
	},
	{
		Version: "0.6.13", Date: "2026.12.22", Title: "输入与设置细节",
		Items: []string{
			"输入框改为无缩放动画，文字始终保持清晰",
			"光标在点击、换行、方向键与历史回填时弹簧跟随",
			"回答语气改为一行的左标签右下拉，选择即时生效并保存",
			"单词卡片切换后保持释义状态；新消息自动滚到底部",
		},
	},
	{
		Version: "0.6.12", Date: "2026.12.20", Title: "原生卡片组件",
		Items: []string{
			"新增转盘抽签、房贷滑块计算、单词卡片、分步教程、命令速查",
			"所有渲染卡片统一圆角与浅深色主题，支持鼠标拖选",
			"修复离线演示空白，固定应用单实例运行",
		},
	},
	{
		Version: "0.6.11", Date: "2026.12.18", Title: "HTML 侧栏预览",
		Items: []string{
			"HTML 代码块固定显示代码与运行按钮，不再被渲染器接管",
			"点击运行从右侧滑出独立预览面板，可拖动边界调整宽度",
			"滚动条移到聊天区最右侧并收窄，滑动更顺手",
		},
	},
	{
		Version: "0.6.10", Date: "2026.12.16", Title: "渲染协议与天气",
		Items: []string{
			"天气卡片直接使用回答中的结构化数据渲染，不依赖额外接口",
			"代码块直接显示卡片，不再出现多余标题徽标与工具栏",
			"优化渲染提示词，卡片 JSON 解析容错更高",
		},
	},
	{
		Version: "0.6.9", Date: "2026.12.14", Title: "渲染器体验",
		Items: []string{
			"图表、Mermaid 与卡片在流式输出中占位并在完成后平滑呈现",
			"设置里隐藏渲染提示词，默认内置并在后台自动维护",
			"长文本粘贴自动折叠为附件卡片，↑↓ 可回看历史提问",
		},
	},
}

// filteredReleaseNotes returns the versions visible for a range option.
func filteredReleaseNotes(rangeID string) []releaseNote {
	limit := len(releaseNotes)
	switch rangeID {
	case "5":
		limit = 5
	case "3":
		limit = 3
	}
	if limit > len(releaseNotes) {
		limit = len(releaseNotes)
	}
	return releaseNotes[:limit]
}
