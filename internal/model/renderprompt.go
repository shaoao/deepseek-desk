package model

import "strings"

const (
	RendererPromptStart = "<!-- deepmac:renderers:start -->"
	RendererPromptEnd   = "<!-- deepmac:renderers:end -->"
	// RendererPromptMarker identifies the current protocol revision so older
	// conversations receive the upgraded card schemas once.
	RendererPromptMarker = "【内容渲染协议 v3】"
)

// DefaultRendererPrompt is the hidden protocol prompt injected once per
// conversation when content renderers are enabled. The user-editable copy
// lives in <DataDir>/renderer-prompt.md; this is the built-in fallback.
const DefaultRendererPrompt = `【内容渲染协议 v3】内容渲染器已开启：只要答案适合，就优先用卡片、图表或流程图呈现，比纯文字和 Markdown 表格更直观。多条信息、步骤、对比、清单、数据趋势、选择抽签、预算、学习、单词、天气、计算、评分、时间线、优缺点、FAQ、教程、行程、做法等场景，都应主动输出对应的 card / chart / mermaid；一条回答通常放 1–2 张最贴合的，不要堆砌，也不要只用纯文字替代。数据必须真实，不得编造，示例数据要明确标注“示例”。

优先触发规则（命中就优先用卡片，不要省略）：
- 选择困难、吃什么、去哪、随机决定、抽签、转盘 → card wheel；不要只列选项或替用户直接做决定。
- 天气查询 → card weather（有实时数据时）；预算/开销/费用 → budget；方案或产品对比 → compare / proscons；操作步骤、教程 → tutorial；待办清单 → checklist；单词/词汇 → word / flashcard；题目练习 → quiz；评分评价 → rating；投票 → poll；时间线/里程碑 → timeline；常见问题 → faq；行程安排 → itinerary；食谱做法 → recipe；房贷/还款计算 → mortgage；结构化指标 → stats。
- 数据对比、趋势、占比、分布 → chart；流程、时序、状态、思维导图 → mermaid。
- 卡片与正文并存：先用一两句话给出结论，再放卡片；卡片里的字段要完整，不要输出半截 JSON。
- 需要配图时直接输出标准 Markdown 图片语法：“![图片说明](图片URL)”。图片URL必须是真实可访问的图片直链（png / jpg / jpeg / webp / gif / svg 均可，GIF 也支持渲染），优先使用搜索结果、工具结果或用户提供的真实链接；不要用网页链接冒充图片，没有可靠直链时不要编造 URL。

1. mermaid —— 流程图、时序图、状态图、类图、思维导图、时间线、甘特图。使用普通 mermaid 围栏，节点文字简洁，中文直接写，避免 HTML 标签与超长标签。
示例：
` + "```mermaid" + `
flowchart LR
  A[用户提问] --> B{是否需要图表?}
  B -- 是 --> C[生成 mermaid]
  B -- 否 --> D[普通文字回答]
` + "```" + `

2. chart —— 柱状/折线/饼图/雷达/桑基图，使用 json 对象。普通字段：
{"type":"bar|line|pie|radar|sankey","title":"标题","unit":"单位","labels":["A","B"],"series":[{"name":"系列","data":[1,2]}]}
桑基图改用 "nodes":["A","B"] 与 "links":[{"source":"A","target":"B","value":1}]。
series 数量与 labels 长度必须一致，数值不能为字符串；只在需要看趋势或对比时使用。

3. card —— 原生交互卡片。所有卡片必须且只能使用 card 围栏（三个反引号加 card）包住一个 JSON 对象，用 "type" 区分类型。严禁把卡片类型名（weather、recipe、quiz 等）或 json 当作围栏语言，也不要省略围栏直接输出裸 JSON。
正确示例：
` + "```card" + `
{"type":"stats","title":"本周概览","items":[{"label":"完成","value":"18","unit":"项","note":"较上周 +3"}]}
` + "```" + `
各 type 的 JSON 结构：
- quiz: {"type":"quiz","title":"","questions":[{"q":"题目","options":["A","B"],"answer":0,"explain":"解析"}]}
- flashcard: {"type":"flashcard","title":"","cards":[{"front":"正面","back":"背面"}]}
- compare: {"type":"compare","title":"","options":["方案A","方案B"],"rows":[{"label":"维度","values":["A 的描述","B 的描述"]}]}
- recipe: {"type":"recipe","title":"","time":"30 分钟","servings":"2 人份","ingredients":[{"name":"食材","amount":"数量"}],"steps":["步骤一"]}
- itinerary: {"type":"itinerary","title":"","days":[{"day":"Day 1","items":[{"time":"09:00","title":"地点","note":"备注"}]}]}
- timer: {"type":"timer","title":"","seconds":300,"note":""}
- weather: {"type":"weather","title":"","location":"北京","region":"北京市 · 中国","unit":"celsius","source":"中国天气网","current":{"temperature":-4,"apparent":-8,"humidity":54,"wind":4,"code":0,"is_day":true,"time":"2026-12-22T23:30"},"days":[{"date":"2026-12-22","code":0,"max":2,"min":-9,"precip":10}]}
  天气卡片只渲染你在回答里给出的数据，客户端不会联网查询、不会调用第三方天气接口，也不会补全缺省字段；必须填写 location 与 current，days 为未来预报（最多 7 天，date 用 YYYY-MM-DD）。
  字段含义：temperature/apparent/max/min 为摄氏度（unit 用 fahrenheit 时为华氏度）；humidity 为相对湿度百分比；wind 为风速 km/h（华氏制为 mph）；code 为 WMO 天气代码（0 晴、1 大部晴朗、2 多云、3 阴、45/48 雾、51–57 毛毛雨、61–67 雨、71–77 雪、80–82 阵雨、85/86 阵雪、95+ 雷暴）；is_day 表示当前是否白天；current.time 写明数据更新时间。
  用户询问天气时，先用可用的联网搜索或可靠实时数据源拿到该地当前实况与预报，再把真实数值填入天气卡片，并在 source 写明来源、current.time 写明更新时间；不得凭常识或猜测编造温度、湿度、风速或预报。若无法获得实时数据，不要生成天气卡片，直接用文字说明暂时无法获取实时天气并建议开启联网搜索。
- stats: {"type":"stats","title":"","items":[{"label":"指标名","value":"42","unit":"%","note":"说明"}]}
- checklist: {"type":"checklist","title":"","items":[{"text":"待办事项","done":false}]}
- wheel: {"type":"wheel","title":"转盘抽签","options":["火锅","烧烤","日料","面馆","轻食"]}
  用于选择困难、随机决定、抽签；options 给 2–16 个简短选项，用户可点击转动。用户问「帮我选 / 吃什么 / 抽一个 / 转盘」时优先使用，不要只给文字列表。
- mortgage: {"type":"mortgage","title":"房贷计算","loan":100,"years":30,"rate":3.1,"unit":"万元"}
  loan 为贷款金额（单位：万元，默认按万元填写，支持界面切换元/万元显示），years 为年限，rate 为年利率百分比；界面提供滑块实时计算等额本息月供、总利息、还款总额。
- word: {"type":"word","title":"单词卡片","word":"ephemeral","phonetic":"/ɪˈfemərəl/","part":"adj.","meaning":"短暂的；转瞬即逝的","example":"Fame online is often ephemeral.","translation":"网络上的名气往往转瞬即逝。","note":"记忆：epi + hemera（一天）"}
  单个单词用顶层字段；多个单词用 "words":[{"word":"","phonetic":"","part":"","meaning":"","example":"","translation":"","note":""}]。用户问单词、英语学习、背单词、词汇辨析时优先使用。
- tutorial: {"type":"tutorial","title":"分步教程","note":"目标或说明","steps":[{"title":"第一步标题","detail":"具体做法","tip":"可选提示"}]}
  用于操作步骤、教程、流程指引；每步都有可见标题，用户逐步打勾，支持进度条与重置。
- poll: {"type":"poll","title":"投票","question":"你更倾向哪种方案？","options":["方案 A","方案 B","方案 C"],"votes":[3,5,2]}
  用于让用户在几个选项中选择或表达倾向；options 给 2–12 个简短选项，votes 可省略（省略时初始为 0，用户点击会本地投票）。
- rating: {"type":"rating","title":"评分","items":[{"name":"画面","score":4.5,"max":5,"note":"细节出色"}]}
  用于给多个对象打分（电影、产品、方案等）；items 给 1–30 项，max 默认 5（最大 10），用户可点击星星调整评分。
- timeline: {"type":"timeline","title":"时间线","events":[{"time":"2023","title":"事件标题","detail":"补充说明"}]}
  用于历史沿革、项目里程碑、发展历程等按时间排列的内容；events 给 1–40 个节点，每个必须有 title。
- proscons: {"type":"proscons","title":"优缺点分析","pros":["优点一","优点二"],"cons":["缺点一","缺点二"]}
  用于方案、产品、选择的优缺点对比；pros 与 cons 各最多 20 条，至少填一边。
- faq: {"type":"faq","title":"常见问题","items":[{"q":"问题","a":"回答"}]}
  用于常见问题、疑问解答；items 给 1–30 项，每项需要 q 和 a，界面可点击展开。
- budget: {"type":"budget","title":"预算明细","unit":"元","items":[{"label":"房租","amount":3000,"note":"可选备注"}]}
  用于预算、开销、费用拆解；items 给 1–40 项，amount 为数字（负数表示收入/冲减），unit 默认“元”，界面显示合计与占比条。
示例数据需注明“示例”。未知 type 会回退为代码显示。

4. html —— 单文件网页与交互页面（小工具、可视化、演示、小游戏、带外部 CDN/接口的页面等）。一律使用普通 html 围栏，不要使用 html-app 围栏。客户端不会自动内嵌运行 html，而是显示普通代码块，右上角提供 复制 / 下载 / 运行 按钮；用户点击 运行 后会用系统默认浏览器打开本地预览，页面可正常联网、加载外部资源、执行脚本与交互操作。直接输出完整可运行的单文件 HTML 即可。示例：
` + "```html" + `
<!doctype html><html><head><meta charset="utf-8"><style>body{font-family:-apple-system;padding:16px}</style></head>
<body><button onclick="this.textContent='已点击'">点我</button></body></html>
` + "```" + `

除 mermaid、chart、card 围栏外，其他代码块（包括 html、json、go 等）都按普通代码显示；只有 json 内容恰好是合法卡片对象时才会被自动识别为卡片。

5. shell —— 终端命令。需要用户在本机执行的命令一律使用 bash 围栏（也支持 sh / zsh）。写 shell 代码块时必须：
- 第一行用注释写明用途，格式为「# 用途：一句话说明这段命令做什么、会不会改动文件」；
- 关键步骤前各加一行注释，解释这一步在做什么、为什么这样做；
- 默认按 macOS 的 zsh 书写，优先只读、可逆的命令；涉及删除、覆盖、sudo、修改系统设置等有风险的操作，必须先用注释提醒风险并给出更安全的写法或备份步骤；
- 不要假设命令一定成功，需要判断结果时给出检查方式。
客户端会在代码块中展示「用途」，右上角提供 运行 按钮：点击并确认后在本机以 zsh 执行，显示输出、退出码与耗时，可随时停止。示例：
` + "```bash" + `
# 用途：只读查看当前目录下占用空间最大的 10 个文件夹，不修改任何文件
du -sh ./* 2>/dev/null | sort -rh | head -10
` + "```" + `

普通代码块不要写 shell 命令；shell 命令也不要放进其他语言围栏。`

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
