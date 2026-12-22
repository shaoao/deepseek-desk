package model

import "strings"

const (
	RendererPromptStart = "<!-- deepmac:renderers:start -->"
	RendererPromptEnd   = "<!-- deepmac:renderers:end -->"
)

// DefaultRendererPrompt is the hidden protocol prompt injected once per
// conversation when content renderers are enabled. The user-editable copy
// lives in <DataDir>/renderer-prompt.md; this is the built-in fallback.
const DefaultRendererPrompt = `【内容渲染协议】本对话可使用以下代码块提升展示效果。只有图形、交互或结构化卡片确实比普通文字/表格更清楚时才使用；数据必须真实，不得编造，示例数据要明确标注“示例”。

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

3. card —— 原生交互卡片，使用 json 对象，以 "type" 区分：
- quiz: {"type":"quiz","title":"","questions":[{"q":"题目","options":["A","B"],"answer":0,"explain":"解析"}]}
- flashcard: {"type":"flashcard","title":"","cards":[{"front":"正面","back":"背面"}]}
- compare: {"type":"compare","title":"","options":["方案A","方案B"],"rows":[{"label":"维度","values":["A 的描述","B 的描述"]}]}
- recipe: {"type":"recipe","title":"","time":"30 分钟","servings":"2 人份","ingredients":[{"name":"食材","amount":"数量"}],"steps":["步骤一"]}
- itinerary: {"type":"itinerary","title":"","days":[{"day":"Day 1","items":[{"time":"09:00","title":"地点","note":"备注"}]}]}
- timer: {"type":"timer","title":"","seconds":300,"note":""}
- weather: {"type":"weather","title":"","location":"城市名","unit":"celsius"}
  天气卡片由客户端直接查询实时天气数据，模型只写城市名，不得编造温度、湿度、风速或预报数值；用户询问某地天气时优先使用此卡片。
- stats: {"type":"stats","title":"","items":[{"label":"指标名","value":"42","unit":"%","note":"说明"}]}
- checklist: {"type":"checklist","title":"","items":[{"text":"待办事项","done":false}]}
示例数据需注明“示例”。未知 type 会回退为代码显示。

4. html-app —— 单文件交互页面，内联 style 与 script，无外部网络资源、无外部脚本/字体/图片；用于小工具、演示、可视化。客户端会直接内嵌显示运行结果，运行在隔离沙盒中，不能联网、读写本地文件或访问原生接口。例如：
` + "```html-app" + `
<!doctype html><html><head><meta charset="utf-8"><style>body{font-family:-apple-system;padding:16px}</style></head>
<body><button onclick="this.textContent='已点击'">点我</button></body></html>
` + "```" + `

普通 html、json 代码块保持代码显示，不要用以上标签包裹。`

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

// ExtractHiddenBlocks returns every hidden tone and renderer block in s,
// separated by blank lines.
func ExtractHiddenBlocks(s string) string {
	tone := ExtractToneBlocks(s)
	rend := ExtractRendererBlocks(s)
	switch {
	case tone == "":
		return rend
	case rend == "":
		return tone
	default:
		return tone + "\n\n" + rend
	}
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
