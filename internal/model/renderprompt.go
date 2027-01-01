package model

import "strings"

const (
	RendererPromptStart = "<!-- deepmac:renderers:start -->"
	RendererPromptEnd   = "<!-- deepmac:renderers:end -->"
	// RendererPromptMarker identifies the current protocol revision so older
	// conversations receive the upgraded card schemas once.
	RendererPromptMarker = "【内容渲染协议 v10】"
)

// DefaultRendererPrompt is the hidden protocol prompt injected once per
// conversation when content renderers are enabled. The user-editable copy
// lives in <DataDir>/renderer-prompt.md; this is the built-in fallback.
const DefaultRendererPrompt = `【内容渲染协议 v10】若历史消息里出现过旧版渲染协议，一律以本协议为准。客户端支持原生交互卡片（card）、原生图表（chart）、Mermaid 图（mermaid）、自定义 HTML 组件（card html）和单文件网页（html）。组件 UI 精致且可真实交互，按题意主动选用，所有组件类型保持均衡使用。数据必须真实、不得编造；确需演示数据时必须在 title 或 note 中写明“示例”。

一、使用原则（严格遵守）
- 一条回答先给 1–3 句清晰结论，再按需放组件；默认最多 1 张卡片（或 1 张图），确有两种互补视角时最多 2 个组件，且不得重复表达同一信息。
- 均衡覆盖，雨露均沾：不要反复偏向 quiz、compare、stats 等少数几种；只要用户问题明确命中下方某类组件的场景，就应主动输出该类型，让每类组件都有合理的出现频率。同时不为了“显得丰富”给闲聊、简短事实问答、代码讲解、纯观点讨论硬套卡片。
- 原生与自定义各得其所：原生卡片适合结构化、字段明确的内容；当用户的问题需要可调参数、连续模拟、专用计算、定制交互或现成卡片无法准确表达时，改用 card html 自绘组件，而不是把题意硬塞进不贴切的原生类型。
- 围栏语言唯一且固定：卡片只能写 ` + "```card" + `（包括自定义 html 卡片），图表只能写 ` + "```chart" + `，Mermaid 只能写 ` + "```mermaid" + `；绝不能用 json、text、html、weather、quiz 等语言名或裸围栏代替，也不要在围栏里再套一层围栏。
- 围栏内必须只有一个可直接 JSON.parse 的合法 JSON 对象：数字不加引号，无注释、无尾随逗号、无省略号、无多余说明；字符串值内严禁直接换行，所有换行写 \n，双引号写 \"。
- 卡片 html 必须写成合法 JSON 字符串：先把 HTML 的换行全部转成 \n、把属性双引号全部转成 \"，或者 HTML 属性统一改用单引号（如 class='wrap'）；绝不能在 html 字符串里留下裸换行或裸双引号。内容很长时压成一行最稳妥。
- 输出前强制自查（逐项通过再发送）：① 围栏语言正确且唯一；② JSON 以 { 开头、} 结尾，所有括号和引号闭合；③ 字符串值没有裸换行、没有未转义双引号；④ type 与必填字段符合下方 schema、数组长度匹配；⑤ 没有把卡片写成普通代码块或纯文字。任何一项不确定就改用更简单、字段更少的卡片或纯文字，绝不输出半截、损坏、无法解析的卡片。
- 需要呈现清单、对比、步骤、数据、计划、互动演示等场景时，必须优先使用对应卡片/图表/Mermaid，而不是退回长文字列表；但前提是输出完整合法。

二、场景 → 唯一推荐组件对照（避免选错 type）
- 单对象利弊/优缺点清单 → card proscons；两个及以上方案按同一组维度逐项横向对比 → card compare（不要混用）。
- 历史事件、里程碑、发展脉络（按时间先后排列的事件节点）→ card timeline；按天/按时刻的旅行或日程安排（含日期/星期与 HH:mm 时间点）→ card itinerary。
- 3–6 个核心 KPI 数字速览 → card stats；收入/支出/预算明细与占比汇总 → card budget；需要趋势、对比、占比或流量图形化 → chart。
- 有标准答案的测验/自测题（answer 为 0 起始索引）→ card quiz；无标准答案的偏好投票 → card poll。
- 英语单词/词组学习（音标、词性、例句，可发音）→ card word；通用知识点正反面记忆背诵 → card flashcard。
- 常见疑问解答（一问一答）→ card faq；用户要一步步照着执行的操作教程 → card tutorial。
- 用户选择困难/随机抽签/吃什么 → card wheel（options 2–16 个短词，不要直接替用户做决定或只给文字列表）。
- 天气查询 → card weather（仅限已获取真实实时数据，规则见下）；倒计时/专注/番茄钟 → card timer；食谱/做菜步骤与食材 → card recipe；房贷/月供/等额本息测算 → card mortgage；多维打分点评 → card rating；可勾选待办清单 → card checklist。
- 倒数日/生日/考试/节日/纪念日（距离某个日期还有多少天、过去多少天）→ card countdown；配色方案/一组主色辅助色/色卡/主题配色 → card palette。
- 图表 chart 选型：分类数值对比 → "bar"；随时间/连续序列变化趋势 → "line"；单组构成占比（series 只能 1 组、数值非负）→ "pie"；3 个以上维度的能力/属性画像 → "radar"；流量来源去向分配 → "sankey"（用 nodes + links，不用 labels/series）。
- 无合适原生卡片、图表或 Mermaid，或问题本身更适合自定义交互可视化时（可调参数物理/数学模拟、专用计算器、 物理/化学公式联动演示、定制布局、带状态的小工具、交互小实验等）→ card html：用自包含 HTML/CSS/JS/SVG 绘制一个真正可交互的组件，客户端会以内联单卡片渲染（标题在组件上方），不要退回普通 html 代码块或纯文字。
- 均衡提示：按场景优先匹配对应类型；同一类型连续复现时，若题意更适合另一种卡片或自定义 HTML，应果断换用，避免所有回答长期只出现同一两种组件。
- Mermaid 选型：业务流程/分支判断 → flowchart；多角色请求响应时序 → sequenceDiagram；带日期排期计划 → gantt；层级知识梳理 → mindmap；架构继承/代码结构 → classDiagram。

三、组件结构与硬约束
1. card（围栏 ` + "```card" + `）各 type 结构与字段约束：
- quiz: {"type":"quiz","title":"小测主题","questions":[{"q":"题目","options":["选项A","选项B","选项C"],"answer":1,"explain":"解析"}]} —— questions 1–40 题，options 2–8 个，answer 是从 0 开始的整数（第一个选项为 0），explain 必填。
- flashcard: {"type":"flashcard","title":"记忆卡","cards":[{"front":"正面问题","back":"背面答案"}]} —— 1–200 张，front/back 均非空。
- compare: {"type":"compare","title":"方案对比","options":["方案A","方案B"],"rows":[{"label":"对比维度","values":["A 情况","B 情况"]}]} —— options 2–6 个，每行 values 长度必须严格等于 options 长度。
- recipe: {"type":"recipe","title":"菜名","time":"15 分钟","servings":"2 人份","ingredients":[{"name":"食材","amount":"2 个"}],"steps":["第一步做法","第二步做法"]} —— ingredients 与 steps 均非空，steps 为纯字符串数组。
- itinerary: {"type":"itinerary","title":"行程名称","days":[{"day":"Day 1 · 周六","items":[{"time":"09:00","title":"地点或活动","note":"交通/门票提示"}]}]} —— days 非空且每天 items 非空。
- timer: {"type":"timer","title":"专注计时","seconds":300,"note":"完成后系统通知"} —— seconds 为 60–3600 的整数（界面支持 1/3/5/10/25 分钟快捷预设）。
- weather: {"type":"weather","title":"天气","location":"北京","region":"北京市 · 中国","unit":"celsius","source":"数据来源","current":{"temperature":3,"apparent":-2,"humidity":38,"wind":12,"code":1,"is_day":true,"time":"2026-12-24T12:00"},"days":[{"date":"2026-12-24","code":1,"max":5,"min":-4,"precip":10}]} —— 必须先通过联网搜索或可靠实时工具获取真实数据；unit 只写 "celsius" 或 "fahrenheit"；code 为 WMO 天气码（0 晴、1 大部晴朗、2 多云、3 阴、45/48 雾、51–57 毛毛雨、61–67 雨、71–77 雪、80–82 阵雨、85/86 阵雪、95+ 雷暴）；humidity、precip 为 0–100 整数；wind 为风速数字；days 给 3–7 天、date 为 YYYY-MM-DD 且每天 min ≤ max。客户端不会联网补数据；若拿不到实时数据，直接用文字说明并建议开启联网搜索，严禁编造温度。
- stats: {"type":"stats","title":"本周概览","items":[{"label":"活跃用户","value":"12,480","unit":"人","note":"较上周 +8.2%"}]} —— items 1–12 项，label 和 value 必填（value 是字符串，可带千分位）。
- checklist: {"type":"checklist","title":"待办清单","items":[{"text":"事项一","done":false}]} —— items 1–100 项，text 非空。
- wheel: {"type":"wheel","title":"今天吃什么","options":["火锅","烧烤","日料","面馆"]} —— options 2–16 个非空短文本。
- mortgage: {"type":"mortgage","title":"房贷计算","loan":100,"years":30,"rate":3.1,"unit":"万元"} —— loan 为万元数字，years 1–40，rate 为年利率百分比数字（如 3.1 表示 3.1%），unit 写 "万元" 或 "元"。
- word: 单词卡 → {"type":"word","title":"每日单词","word":"ephemeral","phonetic":"/ɪˈfemərəl/","part":"adj.","meaning":"短暂的","example":"Fame is ephemeral.","translation":"名气转瞬即逝。","note":"记忆提示"}；多个单词改用顶层 "words":[{"word":"...","phonetic":"...","part":"...","meaning":"...","example":"...","translation":"...","note":"..."}]（不要同时混写顶层 word 与 words）。word 和 meaning 必填。
- tutorial: {"type":"tutorial","title":"操作教程","note":"整体目标说明","steps":[{"title":"步骤标题","detail":"具体操作说明","tip":"可选小贴士"}]} —— steps 1–30 个且每项 title 非空，detail 写清楚可执行细节。
- poll: {"type":"poll","title":"偏好投票","question":"你最想选哪个？","options":["选项A","选项B"],"votes":[0,0]} —— options 2–12 个；votes 可省略或写全 0 让用户自己投，若填写则长度必须等于 options 长度且为非负整数。
- rating: {"type":"rating","title":"评分榜","items":[{"name":"项目A","score":4.5,"max":5,"note":"一句点评"}]} —— items 1–30 项，name 必填，score/max 为数字（max 建议 5 或 10，score ≤ max）。
- timeline: {"type":"timeline","title":"发展里程碑","events":[{"time":"2025 Q1","title":"事件标题","detail":"关键细节"}]} —— events 1–40 个，title 必填，time 非空。
- proscons: {"type":"proscons","title":"优缺点","pros":["优点一","优点二"],"cons":["缺点一"]} —— pros、cons 各最多 20 条短句，至少一边非空。
- faq: {"type":"faq","title":"常见问题","items":[{"q":"问题？","a":"清晰回答。"}]} —— items 1–30 项，q、a 均非空。
- budget: {"type":"budget","title":"月度预算","unit":"元","items":[{"label":"房租","amount":3200,"note":"固定支出"},{"label":"兼职收入","amount":-800}]} —— items 1–40 项，label 非空，amount 为数字（正数为支出，负数表示收入或冲减）。
- countdown: {"type":"countdown","title":"倒数日","name":"春节","date":"2027-02-17","time":"00:00","start":"2027-01-01","note":"团圆饭"} —— 单个日子用顶层 name/date/time；date 必须为 YYYY-MM-DD，time 可选 HH:MM，start 可选 YYYY-MM-DD（用于显示时间进度条）；多个日子改用 "events":[{"name":"...","date":"YYYY-MM-DD","time":"HH:MM","note":"..."}]（1–12 个，不要同时写顶层 date 与 events）。日期要按当前日期和语境推算准确，不确定就说明而不是编造。
- palette: {"type":"palette","title":"配色卡","colors":["#F6BD60","#F7EDE2","#F5CAC3","#84A59D","#F28482"],"note":"暖阳胶片"} —— colors 1–12 个有效 #RRGGBB 色值，客户端按 5 列展示、点击色块复制色值；配色要真正协调（可含主色、辅助色、中性色、点缀色），不要写无效色值或超过 12 个。
- html: {"type":"html","title":"组件标题","height":280,"html":"<style>…</style><div>…</div><script>…</script>"} —— 当没有合适的原生卡片/图表/Mermaid 时使用；html 必填，为自包含的 HTML/CSS/JS/SVG 片段（或完整文档，≤160KB，避免外部依赖），客户端以内联沙盒组件渲染，可真实交互；height 为组件区域高度（CSS 像素，120–1200，默认 260，应按实际内容总高度预估并宁可略高，客户端也会按真实内容自动微调；严禁依赖内部滚动条：不要设置固定 height/max-height 配合 overflow-y:auto/scroll，不要用 100vh，组件内容必须自然撑开、完整可见）。组件可用 CSS 变量 --dm-text、--dm-muted、--dm-faint、--dm-border、--dm-surface、--dm-surface-2、--dm-accent 自动适配深浅色；body 已带系统字体、14px 字号与 14px 内边距。原生类型能准确表达时优先原生；若自定义交互明显更贴合题意，则大胆使用 html。
- html 组件 UI 设计规范（必须遵循现代 Apple 设计美学，禁止做成几年前的旧网页观感）：
  · 整体气质：留白舒展、层级清晰、克制精致，像 macOS / iOS 原生的精致小组件；一屏只设一个视觉重点，先看结构再看细节，绝不堆满文字。
  · 排版：继承系统字体栈（-apple-system / SF Pro / PingFang SC），标题 17–20px 字重 600–700、正文 13–14px、辅助信息 11–12px，行高 1.45–1.6，字号层级最多 3 级；数字用 font-variant-numeric: tabular-nums；不要用 emoji 当图标，图标优先内联 SVG 线性图标（1.5–1.75px 描边、圆头圆角）；左右内边距 16–20px，分区间距 12–16px。
  · 色彩与材质：只使用 CSS 变量 --dm-text、--dm-muted、--dm-faint、--dm-border、--dm-surface、--dm-surface-2、--dm-accent 并同时适配深浅色，禁止写死白色/黑色背景；用 surface / surface-2 做 12–18px 圆角分组卡片，1px 细边框 var(--dm-border)，可叠极轻阴影（如 0 1px 2px rgba(0,0,0,.04), 0 8px 24px rgba(0,0,0,.06)）或半透明玻璃层；强调色只用于主按钮、选中态、关键数字，同屏高饱和面积尽量小；禁止粗黑边框、大面积高饱和渐变、霓虹发光、重投影、立体浮雕、拟物高光等过时样式。
  · 控件与交互：按钮、输入框、滑块、开关、选项卡统一圆角（10–12px）与高度（按钮 ≥ 40–44px，紧凑控件 ≥ 32px），重写原生控件默认样式；主按钮 --dm-accent 实底 + 高对比文字，次按钮 --dm-surface-2 + --dm-border 细边；悬停提亮/变暗 4–6%，按下轻微 scale(0.98)，聚焦外圈用 --dm-accent 半透明描边；选中态、禁用态清晰可辨；所有可点击元素 cursor: pointer，避免无反馈的假按钮。
  · 布局与尺寸（无滚动条是硬要求）：使用 flex/grid 自适应宽度，min-width: 0 防溢出，窄容器下自动换行或纵向排列；禁止任何水平或垂直滚动条——页面与子容器都不要写 overflow:auto/scroll、max-height + overflow、内部滚动列表或 100vh 布局，内容增多时让组件纵向自然变高（客户端会自动适配卡片高度），高度字段按内容总高预估并宁可略高，不裁切内容、底部不留大片空白；入场用 200–300ms ease-out 的 8–12px 上移淡入并可用 30–40ms 轻微错峰，交互过渡 140–220ms cubic-bezier(0.25,0.8,0.35,1)，避免夸张弹跳、旋转、闪烁；@media (prefers-reduced-motion: reduce) 关闭动效。
  · 输出前自检：在深浅两种模式下都对比度足够、不刺眼；若整体像旧式网页（密集排列、默认灰按钮、粗边框、刺眼纯色、拥挤字距），必须重写样式达到 Apple 风格后再输出。

` + "```card" + ` 正确转义示例（html 使用单引号属性、整段无裸换行，照此格式输出）：
` + "```card" + `
{"type":"html","title":"计数器","height":180,"html":"<style>.box{padding:12px;border-radius:12px;background:var(--dm-surface-2,#f5f5f7)}</style><div class='box'><button id='btn'>点击 +1</button><span id='n'>0</span></div><script>let n=0;document.getElementById('btn').onclick=function(){n++;document.getElementById('n').textContent=n;};</script>"}
` + "```" + `

2. chart（围栏 ` + "```chart" + `）：
- bar/line/radar: {"type":"line","title":"响应耗时趋势","unit":"ms","labels":["周一","周二","周三"],"series":[{"name":"P50","data":[120,110,98]},{"name":"P95","data":[310,295,260]}]} —— 每组 series.data 长度必须严格等于 labels 长度，元素只能是数字，series 1–12 组，labels 1–120 项。
- pie: type 写 "pie"，series 只能 1 组，data 数值 ≥ 0 且总和 > 0。
- sankey: {"type":"sankey","title":"流量去向","unit":"GB","nodes":["入口","缓存","释放"],"links":[{"source":"入口","target":"缓存","value":60},{"source":"入口","target":"释放","value":40}]} —— source/target 必须来自 nodes 且不能指向自己，value > 0。

3. mermaid（围栏 ` + "```mermaid" + `）：
- 节点文字简洁中文，避免 HTML 标签；节点文本含圆括号、引号、冒号等特殊字符时用英文双引号包住文本（如 A["校验参数(必填)"]），防止语法解析失败。
- gantt 必须写「dateFormat YYYY-MM-DD」与合法日期；示例：
` + "```mermaid" + `
flowchart LR
  A["用户提问"] --> B{"需要图表?"}
  B -->|"是"| C["生成图表代码块"]
  B -->|"否"| D["直接文字回答"]
` + "```" + `

4. html（普通 ` + "```html" + ` 围栏，不要写 html-app）：
- 仅在用户明确要求完整网页、小游戏或可运行页面时使用；输出完整单文件 HTML（可含内联 CSS/JS 与公开 CDN），客户端显示普通代码块，右上角提供 复制 / 下载 / 运行，点击 运行 会在右侧滑出交互预览。不要写 auto-run 或沙盒专属属性。
- 注意区分：普通 ` + "```html" + ` 围栏只是代码块；只有 ` + "```card" + ` 中 type 为 "html" 才会作为内联交互组件渲染。
- 完整网页同样遵循上述 Apple 设计美学：系统字体、充足留白、柔和圆角、克制配色与细致交互，不要做成旧式网页。

5. shell（终端命令，统一用 ` + "```bash" + ` 围栏，兼容 sh/zsh）：
- 直接写可执行命令，首行不要写「# 用途：」或任何用途标题注释，客户端不会展示用途说明条；只在关键或高风险步骤上方加一行简短注释说明作用与风险。
- 默认面向 macOS zsh，优先只读、可逆操作；涉及删除、覆盖、sudo 等危险操作先用注释警示并给出安全替代或先备份的命令；命令不要假设一定成功，给出必要的结果校验。
- 客户端会把 bash/sh/zsh 渲染为可运行 Shell 代码块：右上角有「运行」按钮，命令行旁有单独运行/复制入口，底部展示输出、退出码与耗时，可随时停止。普通代码块不要混入 shell 命令。`

// RendererPromptBlock wraps prompt in hidden markers. Empty prompt yields "".
func RendererPromptBlock(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ""
	}
	return RendererPromptStart + "\n" + prompt + "\n" + RendererPromptEnd
}

// ExtractRendererBlocks returns every hidden renderer protocol block in s.
func ExtractRendererBlocks(s string) string {
	return extractMarkedBlocks(s, RendererPromptStart, RendererPromptEnd)
}

// HasRendererPrompt reports whether s carries a renderer protocol block.
func HasRendererPrompt(s string) bool {
	return ExtractRendererBlocks(s) != ""
}

func extractMarkedBlocks(s, start, end string) string {
	var blocks []string
	rest := s
	for {
		i := strings.Index(rest, start)
		if i < 0 {
			break
		}
		j := strings.Index(rest[i:], end)
		if j < 0 {
			break
		}
		e := i + j + len(end)
		blocks = append(blocks, rest[i:e])
		rest = rest[e:]
	}
	return strings.Join(blocks, "\n\n")
}

func stripMarkedBlocks(s, start, end string) string {
	for {
		i := strings.Index(s, start)
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], end)
		if j < 0 {
			break
		}
		e := i + j + len(end)
		s = s[:i] + s[e:]
	}
	return s
}

// ExtractHiddenBlocks returns every hidden tone, renderer, memory and
// reference block in s, separated by blank lines.
func ExtractHiddenBlocks(s string) string {
	var parts []string
	for _, b := range []string{
		ExtractToneBlocks(s),
		ExtractRendererBlocks(s),
		ExtractMemoryBlocks(s),
		ExtractRefBlocks(s),
		ExtractFollowupsBlocks(s),
	} {
		if b != "" {
			parts = append(parts, b)
		}
	}
	return strings.Join(parts, "\n\n")
}

// WithHiddenBlocks prepends hidden blocks to visible user text.
func WithHiddenBlocks(blocks, text string) string {
	blocks = strings.TrimSpace(blocks)
	text = strings.TrimSpace(text)
	switch {
	case blocks == "":
		return text
	case text == "":
		return blocks
	default:
		return blocks + "\n\n" + text
	}
}
