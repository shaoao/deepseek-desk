package appui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const rendererDemoMarkdown = "## 一、Mermaid（离线打包渲染）\n\n" +
	"```mermaid\nflowchart LR\n  A[提出问题] --> B{需要图表?}\n  B -->|是| C[生成图表代码块]\n  B -->|否| D[直接文字回答]\n  C --> E[原生显示位图]\n```\n\n" +
	"```mermaid\nsequenceDiagram\n  用户->>客户端: 发送消息\n  客户端->>接口: 流式请求\n  接口-->>客户端: 逐段返回\n  客户端-->>用户: 边收边显示\n```\n\n" +
	"```mermaid\nmindmap\n  root((DeepMac))\n    渲染器\n      Mermaid\n      图表\n      原生卡片\n      HTML 沙盒\n    体验\n      原生控件\n      深浅色\n```\n\n" +
	"```mermaid\nmindmap\n  root((图表选型))\n    流程与判断\n      flowchart\n      状态图\n    时序与交互\n      sequenceDiagram\n    进度与排期\n      gantt\n    层级与结构\n      mindmap\n    数据与对比\n      chart\n      compare\n```\n\n" +
	"```mermaid\ntimeline\n  title 版本节奏\n  0.6.6 : 语气选项\n  0.6.7 : 设置整理\n  0.6.8 : 内容渲染器\n```\n\n" +
	"```mermaid\ngantt\n  title 渲染器计划\n  dateFormat YYYY-MM-DD\n  section 阶段\n  架构 :a1, 2026-12-18, 2d\n  Mermaid :a2, after a1, 3d\n  图表 :a3, after a1, 2d\n  卡片 :a4, after a3, 2d\n  沙盒 :a5, after a2, 2d\n```\n\n" +
	"```mermaid\nclassDiagram\n  class Renderer {\n    +kind string\n    +render()\n  }\n  class Mermaid\n  class Chart\n  Renderer <|-- Mermaid\n  Renderer <|-- Chart\n```\n\n" +
	"## 二、图表（纯原生绘制）\n\n" +
	"```chart\n{\"type\":\"bar\",\"title\":\"各渠道月度请求量\",\"unit\":\"次\",\"labels\":[\"一月\",\"二月\",\"三月\",\"四月\",\"五月\"],\"series\":[{\"name\":\"网页版\",\"data\":[1200,1680,1450,2100,2360]},{\"name\":\"桌面端\",\"data\":[820,930,1100,1240,1580]}]}\n```\n\n" +
	"```chart\n{\"type\":\"line\",\"title\":\"平均响应时间（示例数据）\",\"unit\":\"ms\",\"labels\":[\"1\",\"2\",\"3\",\"4\",\"5\",\"6\"],\"series\":[{\"name\":\"P50\",\"data\":[210,190,175,182,160,150]},{\"name\":\"P95\",\"data\":[540,510,470,455,430,400]}]}\n```\n\n" +
	"```chart\n{\"type\":\"pie\",\"title\":\"内容类型占比（示例数据）\",\"unit\":\"%\",\"labels\":[\"文字\",\"代码\",\"图表\",\"图片\"],\"series\":[{\"name\":\"占比\",\"data\":[46,24,18,12]}]}\n```\n\n" +
	"```chart\n{\"type\":\"radar\",\"title\":\"能力评分（示例数据）\",\"unit\":\"分\",\"labels\":[\"安全\",\"内存\",\"流畅\",\"美观\",\"功能\"],\"series\":[{\"name\":\"DeepMac\",\"data\":[92,85,88,90,82]}]}\n```\n\n" +
	"```chart\n{\"type\":\"sankey\",\"title\":\"流量去向（示例数据）\",\"unit\":\"GB\",\"nodes\":[\"入口\",\"缓存\",\"渲染\",\"释放\"],\"links\":[{\"source\":\"入口\",\"target\":\"缓存\",\"value\":64},{\"source\":\"入口\",\"target\":\"渲染\",\"value\":36},{\"source\":\"缓存\",\"target\":\"释放\",\"value\":28},{\"source\":\"渲染\",\"target\":\"释放\",\"value\":22}]}\n```\n\n" +
	"## 三、原生卡片\n\n" +
	"```card\n{\"type\":\"quiz\",\"title\":\"小测：渲染器\",\"questions\":[{\"q\":\"HTML 沙盒默认禁止下列哪一项？\",\"options\":[\"内联样式\",\"联网请求\",\"文字排版\"],\"answer\":1,\"explain\":\"默认禁止网络、本地文件、弹窗、跳转和下载。\"},{\"q\":\"卡片内的计时器最小可设置多久？\",\"options\":[\"10 秒\",\"30 秒\",\"1 秒\"],\"answer\":2,\"explain\":\"计时器支持秒级精度，常用于番茄专注。\"}]}\n```\n\n" +
	"```card\n{\"type\":\"flashcard\",\"title\":\"抽认卡\",\"cards\":[{\"front\":\"什么是 LRU 缓存？\",\"back\":\"按最近使用淘汰的缓存策略，超出上限时先移除最久未用的内容。\"},{\"front\":\"Apple HIG 推荐的圆角风格是什么？\",\"back\":\"连续曲率圆角（Continuous Corner / Squircle），视觉过渡更柔和。\"}]}\n```\n\n" +
	"```card\n{\"type\":\"compare\",\"title\":\"两种方案对比\",\"options\":[\"方案 A\",\"方案 B\"],\"rows\":[{\"label\":\"内存\",\"values\":[\"更低\",\"较高\"]},{\"label\":\"实现\",\"values\":[\"简单\",\"复杂\"]}]}\n```\n\n" +
	"```card\n{\"type\":\"compare\",\"title\":\"2027 年西藏旅行月份对比\",\"options\":[\"3–4 月\",\"5–6 月初\",\"6 月底–8 月\",\"9–10 月上中旬\",\"11–3 月\"],\"rows\":[{\"label\":\"核心看点\",\"values\":[\"林芝桃花、雪山映粉\",\"草甸返青、湖泊颜值稳、错峰\",\"草原最绿、油菜花\",\"秋色、珠峰/阿里能见度高\",\"蓝冰、拉萨晒太阳、免票\"]},{\"label\":\"天气/路况\",\"values\":[\"温和少雨，但早晚冷\",\"雨季前，路况最稳\",\"雨季，塌方/落石风险\",\"温差极大，10 月高海拔初雪\",\"干季，但高寒、部分景区关闭\"]},{\"label\":\"人流/费用\",\"values\":[\"桃花季小旺季，住宿紧张\",\"平稳，人不多价合理\",\"最高峰，酒店翻倍、票难约\",\"黄金旺季，国庆最贵\",\"淡季，机票酒店优惠\"]}]}\n```\n\n" +
	"```card\n{\"type\":\"recipe\",\"title\":\"番茄炒蛋（示例）\",\"time\":\"15 分钟\",\"servings\":\"2 人份\",\"ingredients\":[{\"name\":\"番茄\",\"amount\":\"2 个\"},{\"name\":\"鸡蛋\",\"amount\":\"3 个\"},{\"name\":\"盐\",\"amount\":\"适量\"}],\"steps\":[\"鸡蛋打散炒熟盛出\",\"番茄炒出汁\",\"倒回鸡蛋调味出锅\"]}\n```\n\n" +
	"```card\n{\"type\":\"itinerary\",\"title\":\"周末行程（示例）\",\"days\":[{\"day\":\"周六\",\"items\":[{\"time\":\"09:00\",\"title\":\"出发\",\"note\":\"地铁 1 号线\"},{\"time\":\"11:00\",\"title\":\"博物馆\"}]}]}\n```\n\n" +
	"```card\n{\"type\":\"timer\",\"title\":\"专注 5 分钟\",\"seconds\":300,\"note\":\"计时结束会发送系统通知\"}\n```\n\n" +
	"```card\n{\"type\":\"weather\",\"title\":\"天气\",\"location\":\"北京\",\"region\":\"北京市 · 中国\",\"unit\":\"celsius\",\"source\":\"示例数据 · 演示\",\"current\":{\"temperature\":3,\"apparent\":-2,\"humidity\":38,\"wind\":12,\"code\":1,\"is_day\":true,\"time\":\"2026-12-22T23:30\"},\"days\":[{\"date\":\"2026-12-22\",\"code\":1,\"max\":5,\"min\":-5,\"precip\":0},{\"date\":\"2026-12-23\",\"code\":61,\"max\":4,\"min\":-4,\"precip\":40},{\"date\":\"2026-12-24\",\"code\":3,\"max\":2,\"min\":-2,\"precip\":10},{\"date\":\"2026-12-25\",\"code\":0,\"max\":6,\"min\":-5,\"precip\":0},{\"date\":\"2026-12-26\",\"code\":2,\"max\":7,\"min\":-3,\"precip\":20}]}\n```\n\n" +
	"```card\n{\"type\":\"stats\",\"title\":\"本周概览\",\"items\":[{\"label\":\"活跃用户\",\"value\":\"12,480\",\"unit\":\"人\",\"note\":\"较上周 +8.2%\"},{\"label\":\"平均响应\",\"value\":\"168\",\"unit\":\"ms\",\"note\":\"P50 延迟\"},{\"label\":\"完成率\",\"value\":\"98.6\",\"unit\":\"%\",\"note\":\"任务成功比例\"},{\"label\":\"留存\",\"value\":\"42\",\"unit\":\"%\",\"note\":\"次日留存\"}]}\n```\n\n" +
	"```card\n{\"type\":\"checklist\",\"title\":\"发布前检查\",\"items\":[{\"text\":\"运行 go test ./...\",\"done\":true},{\"text\":\"验证深浅色与 reduced motion\",\"done\":false},{\"text\":\"检查渲染器演示页\",\"done\":false},{\"text\":\"打包并生成 CHANGELOG\",\"done\":false}]}\n```\n\n" +
	"```card\n{\"type\":\"wheel\",\"title\":\"今天吃什么\",\"options\":[\"火锅\",\"烧烤\",\"日料\",\"面馆\",\"轻食\",\"川菜\"]}\n```\n\n" +
	"```card\n{\"type\":\"mortgage\",\"title\":\"房贷计算\",\"loan\":100,\"years\":30,\"rate\":3.1,\"unit\":\"万元\"}\n```\n\n" +
	"```card\n{\"type\":\"word\",\"title\":\"单词卡片\",\"word\":\"ephemeral\",\"phonetic\":\"/ɪˈfemərəl/\",\"part\":\"adj.\",\"meaning\":\"短暂的；转瞬即逝的\",\"example\":\"Fame online is often ephemeral.\",\"translation\":\"网络上的名气往往转瞬即逝。\",\"note\":\"记忆：epi + hemera（一天）\"}\n```\n\n" +
	"```card\n{\"type\":\"tutorial\",\"title\":\"用 Git 提交第一个改动\",\"note\":\"逐步完成，每一步打勾记录进度\",\"steps\":[{\"title\":\"查看工作区状态\",\"detail\":\"运行 git status，确认改动文件\",\"tip\":\"先用 git diff 检查差异\"},{\"title\":\"暂存改动\",\"detail\":\"git add <file> 或 git add -p 逐块确认\"},{\"title\":\"提交并写清说明\",\"detail\":\"git commit -m \\\"fix: ...\\\"\",\"tip\":\"说明写清改了什么、为什么\"}]}\n```\n\n" +
	"```card\n{\"type\":\"poll\",\"title\":\"周末活动投票（示例）\",\"question\":\"你更想参加哪一个？\",\"options\":[\"徒步\",\"桌游\",\"看电影\",\"逛展\"],\"votes\":[4,3,6,2]}\n```\n\n" +
	"```card\n{\"type\":\"rating\",\"title\":\"本季度表现评分（示例）\",\"items\":[{\"name\":\"性能\",\"score\":4.5,\"max\":5,\"note\":\"启动更快\"},{\"name\":\"稳定性\",\"score\":4,\"max\":5,\"note\":\"偶有崩溃\"},{\"name\":\"易用性\",\"score\":4.8,\"max\":5,\"note\":\"上手简单\"}]}\n```\n\n" +
	"```card\n{\"type\":\"timeline\",\"title\":\"项目里程碑（示例）\",\"events\":[{\"time\":\"2025 Q1\",\"title\":\"立项\",\"detail\":\"完成需求调研与原型设计\"},{\"time\":\"2025 Q2\",\"title\":\"首个版本\",\"detail\":\"核心功能上线内测\"},{\"time\":\"2025 Q3\",\"title\":\"正式发布\",\"detail\":\"开放全部用户使用\"}]}\n```\n\n" +
	"```card\n{\"type\":\"proscons\",\"title\":\"远程办公优缺点（示例）\",\"pros\":[\"节省通勤时间\",\"环境更安静\",\"时间安排灵活\"],\"cons\":[\"沟通成本上升\",\"工作生活边界模糊\"]}\n```\n\n" +
	"```card\n{\"type\":\"faq\",\"title\":\"常见问题（示例）\",\"items\":[{\"q\":\"记忆保存在哪里？\",\"a\":\"只保存在本机数据库，不会上传服务器。\"},{\"q\":\"如何导出记忆？\",\"a\":\"在设置 → 记忆 → 备份与恢复中点击导出即可。\"}]}\n```\n\n" +
	"```card\n{\"type\":\"budget\",\"title\":\"月度预算（示例）\",\"unit\":\"元\",\"items\":[{\"label\":\"房租\",\"amount\":3200,\"note\":\"固定支出\"},{\"label\":\"餐饮\",\"amount\":1500},{\"label\":\"交通\",\"amount\":280},{\"label\":\"副业收入\",\"amount\":-800,\"note\":\"冲减支出\"}]}\n```\n\n" + "```card\n{\"type\":\"countdown\",\"title\":\"倒数日\",\"events\":[{\"name\":\"春节\",\"date\":\"2027-02-06\",\"start\":\"2027-01-01\",\"note\":\"回家吃团圆饭\"},{\"name\":\"高考\",\"date\":\"2027-06-07\",\"time\":\"09:00\",\"note\":\"示例事件\"},{\"name\":\"元旦\",\"date\":\"2026-01-01\",\"note\":\"已经过去的日子\"}]}\n```\n\n" +
	"```card\n{\"type\":\"palette\",\"title\":\"暖阳胶片（示例）\",\"colors\":[\"#F6BD60\",\"#F7EDE2\",\"#F5CAC3\",\"#84A59D\",\"#F28482\"],\"note\":\"点击任意色块即可复制十六进制色值\"}\n```\n\n" +

	"```card\n{\"type\":\"html\",\"title\":\"HTML 自定义组件（示例）\",\"height\":200,\"html\":\"<div style=\\\"display:flex;gap:16px;align-items:center\\\"><div id=\\\"sw\\\" style=\\\"width:88px;height:88px;border-radius:20px;background:var(--dm-accent);box-shadow:0 8px 22px rgba(0,0,0,.16)\\\"></div><div style=\\\"flex:1;display:grid;gap:10px\\\"><label style=\\\"font-size:12px;color:var(--dm-muted)\\\">色相 <span id=\\\"hv\\\">220</span>°</label><input id=\\\"h\\\" type=\\\"range\\\" min=\\\"0\\\" max=\\\"360\\\" value=\\\"220\\\" style=\\\"width:100%\\\"><div style=\\\"font-size:13px;color:var(--dm-muted)\\\">拖动滑块实时改变颜色，完全由内联 HTML 绘制</div></div></div><script>const h=document.getElementById('h'),s=document.getElementById('sw'),v=document.getElementById('hv');const u=()=>{const x=+h.value;s.style.background='hsl('+x+' 78% 58%)';v.textContent=x};h.oninput=u;u();</script>\"}\n```\n\n" +
	"### Markdown 链接与图片\n\n" +
	"普通链接会以蓝色显示：[DeepSeek 官网](https://chat.deepseek.com) · [Mermaid 文档](https://mermaid.js.org) · 行内代码 `go build` 保持等宽。\n\n" +
	"![DeepMac 图片渲染示例](data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSI3MjAiIGhlaWdodD0iMzIwIiB2aWV3Qm94PSIwIDAgNzIwIDMyMCI+PGRlZnM+PGxpbmVhckdyYWRpZW50IGlkPSJnIiB4MT0iMCIgeTE9IjAiIHgyPSIxIiB5Mj0iMSI+PHN0b3Agb2Zmc2V0PSIwIiBzdG9wLWNvbG9yPSIjNGQ2YmZlIi8+PHN0b3Agb2Zmc2V0PSIwLjU1IiBzdG9wLWNvbG9yPSIjN2M1Y2ZmIi8+PHN0b3Agb2Zmc2V0PSIxIiBzdG9wLWNvbG9yPSIjMjJjMWE0Ii8+PC9saW5lYXJHcmFkaWVudD48L2RlZnM+PHJlY3Qgd2lkdGg9IjcyMCIgaGVpZ2h0PSIzMjAiIHJ4PSIwIiBmaWxsPSJ1cmwoI2cpIi8+PGNpcmNsZSBjeD0iNjQwIiBjeT0iNzAiIHI9IjEyMCIgZmlsbD0iI2ZmZmZmZiIgZmlsbC1vcGFjaXR5PSIwLjEyIi8+PGNpcmNsZSBjeD0iOTAiIGN5PSIyOTAiIHI9IjE1MCIgZmlsbD0iIzAwMDAwMCIgZmlsbC1vcGFjaXR5PSIwLjEwIi8+PHRleHQgeD0iNDAiIHk9IjE1NiIgZmlsbD0iI2ZmZmZmZiIgZm9udC1mYW1pbHk9Ii1hcHBsZS1zeXN0ZW0sQmxpbmtNYWNTeXN0ZW1Gb250LFBpbmdGYW5nIFNDLHNhbnMtc2VyaWYiIGZvbnQtc2l6ZT0iMzgiIGZvbnQtd2VpZ2h0PSI3MDAiPkRlZXBNYWMg5Zu+54mH5riy5p+T56S65L6LPC90ZXh0Pjx0ZXh0IHg9IjQwIiB5PSIyMDIiIGZpbGw9IiNmZmZmZmYiIGZpbGwtb3BhY2l0eT0iMC44NiIgZm9udC1mYW1pbHk9Ii1hcHBsZS1zeXN0ZW0sQmxpbmtNYWNTeXN0ZW1Gb250LFBpbmdGYW5nIFNDLHNhbnMtc2VyaWYiIGZvbnQtc2l6ZT0iMjAiPuaUr+aMgei/nOeoi+WbvueJh+OAgeacrOWcsOWbvueJh+S4jiBEYXRhIFVSSSDCtyDngrnlh7vlj6/mlL7lpKc8L3RleHQ+PC9zdmc+)\n\n" +
	"## 四、HTML 代码块与浏览器预览\n\n" +
	"```html\n<!doctype html><html><body style=\"margin:0;padding:16px;font-family:-apple-system;background:linear-gradient(135deg,#eef2ff,#fdf2f8)\" tabindex=\"0\">\n<h3 style=\"margin:0 0 8px\">HTML 预览示例</h3>\n<p style=\"margin:0 0 10px;color:#555\">点击代码块右上角的「运行」，会在默认浏览器中打开预览，可联网并正常交互。</p>\n<button onclick=\"this.textContent='已点击 '+new Date().toLocaleTimeString()\">点我</button>\n</body></html>\n```\n\n" +
	"## 五、异常与边界状态\n\n" +
	"### 1. Mermaid 语法错误\n\n" +
	"```mermaid\nflowchart LR\n  A[开始 --> --> ???\n  B{{{\n```\n\n" +
	"### 2. 图表字段错误\n\n" +
	"```chart\n{\"type\":\"pie\",\"title\":\"缺少数据\",\"labels\":[\"A\",\"B\"],\"series\":[]}\n```\n\n" +
	"### 3. 未知卡片类型（回退为代码显示）\n\n" +
	"```card\n{\"type\":\"unknown-widget\",\"title\":\"未知类型\"}\n```\n\n" +
	"### 4. 普通 html 运行按钮与 json 代码块\n\n" +
	"```html\n<div style=\"font-family:-apple-system;padding:24px;background:#f5f5f7;border-radius:16px\"><h2 style=\"margin:0 0 8px\">右侧滑出预览</h2><p style=\"margin:0;color:#555\">点击代码块上方的运行按钮，网页会从右侧滑出，可拖动中间分割线调整宽度。</p></div>\n```\n\n" +
	"```json\n{\"type\":\"bar\",\"title\":\"普通 json 不渲染\"}\n```\n\n" +
	"### 5. 流式中断：未闭合代码块显示固定高度骨架\n\n" +
	"### 6. Shell 代码块（逐行运行）\n\n" +
	"```bash\n# 演示：悬停任意命令行可单独运行，右上角可整块运行\necho \"Shell 运行示例\"\nsw_vers\npwd\n```\n\n" +
	"### 7. 旧版命令卡片（自动回退为 Shell 代码块）\n\n" +
	"```card\n{\"type\":\"command\",\"title\":\"启动本地开发\",\"commands\":[{\"label\":\"安装依赖\",\"cmd\":\"npm install\"},{\"label\":\"启动开发服务器\",\"cmd\":\"npm run dev\",\"note\":\"默认监听 5173 端口\"},{\"label\":\"构建生产包\",\"cmd\":\"npm run build\"}]}\n```\n\n"

func (a *App) openRendererDemo() {
	a.rend.demoOpen = true
	a.rend.demoForce = true
	a.rend.autoRanHTML = false
	a.rend.demoScroll = ui.ScrollState{}
	a.redraw()
}

func (a *App) closeRendererDemo() {
	a.rend.demoOpen = false
	a.rend.demoForce = false
	a.redraw()
}

func (a *App) rendererDemoOverlay(c *ui.Context, p palette) {
	r := a.rend
	if !r.demoOpen {
		return
	}
	layer := ui.Column(c).Key("renderer-demo").Fill().Background(p.bg).Focusable().AutoFocus()
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			a.closeRendererDemo()
			return true
		}
		return false
	})
	layer.Children(func() {
		ui.Row(c).FillWidth().Height(52).AlignItems(ui.Center).Gap(10).Padding(0, 16, 0, 16).
			Background(p.surface).Children(func() {
			appIcon(c, iconSpark, 16, p.accent)
			ui.Text(c, T("渲染器演示（离线）")).FontSize(14).FontWeight(640).TextColor(p.text)
			ui.Text(c, T("不消耗对话请求 · 展示全部类型与异常状态")).FontSize(11.5).TextColor(p.faint)
			ui.Spacer(c)
			softButton(c, p, T("关闭"), false, func() { a.closeRendererDemo() })
		})
		ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		ui.Scroll(c).Key("renderer-demo-scroll").Grow(1).FillWidth().TrackScroll(&r.demoScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(18, 24, 40, 24).Gap(12).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(820).AlignSelf(ui.Center).Children(func() {
					// Inline demo sections use the same markdown pipeline as chat,
					// with the renderer registry force-enabled for this page.
					demoMD := rendererDemoMarkdownPart(r.demoPart)
					if r.demoOverride != "" {
						demoMD = r.demoOverride
					}
					md := markdown.View(c, demoMD, &a.md)
					_ = md
				})
				ui.Column(c).FillWidth().MaxWidth(820).AlignSelf(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "流式占位骨架（模拟未闭合代码块）").FontSize(12).FontWeight(560).TextColor(p.muted)
					for _, k := range []string{rendererKindMermaid, rendererKindChart, rendererKindCard} {
						ui.Column(c).Key("demo-sk:" + k).FillWidth().Children(func() {
							a.rendererSkeleton(c, nil, k, 132)
						})
					}
					ui.Text(c, "超长内容：Mermaid 与图表在内容过大时会限制位图尺寸并保持可滚动/可平移。").FontSize(11.5).TextColor(p.faint)
					_ = strings.TrimSpace
				})
			})
		})
	})
}

// rendererDemoHTMLSource returns the first HTML block of the offline demo.
func rendererDemoHTMLSource() string {
	const fence = "```html\n"
	md := rendererDemoMarkdown
	start := strings.Index(md, fence)
	if start < 0 {
		return ""
	}
	start += len(fence)
	end := strings.Index(md[start:], "\n```")
	if end < 0 {
		return ""
	}
	return md[start : start+end]
}

func rendererDemoMarkdownPart(part int) string {
	if part <= 0 {
		return rendererDemoMarkdown
	}
	s := rendererDemoMarkdown
	for i := 0; i < part; i++ {
		idx := strings.Index(s, "\n## ")
		if idx < 0 {
			return s
		}
		s = s[idx+1:]
	}
	return s
}
