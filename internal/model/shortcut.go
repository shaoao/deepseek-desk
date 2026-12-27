package model

import "strings"

// Shortcut is one user-defined "/" command in the composer. Name is the
// trigger typed after the slash (lowercase, no spaces); Body is inserted in
// place of the command.
type Shortcut struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// ShortcutName bounds.
const (
	ShortcutNameMin = 1
	ShortcutNameMax = 24
	ShortcutBodyMax = 4000
)

// NormalizeShortcutName trims a trigger name: leading slash dropped, spaces
// removed, lowercased.
func NormalizeShortcutName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "/")
	s = strings.Join(strings.Fields(s), "")
	return strings.ToLower(s)
}

// ValidShortcutName reports whether s is a usable trigger name.
func ValidShortcutName(s string) bool {
	n := len([]rune(s))
	if n < ShortcutNameMin || n > ShortcutNameMax {
		return false
	}
	for _, r := range s {
		if r == '/' || r == '@' || r == ' ' || r == '\t' || r == '\n' {
			return false
		}
	}
	return true
}

// legacyDefaultShortcuts are the built-in / commands shipped before 0.6.53.
func legacyDefaultShortcuts() []Shortcut {
	return []Shortcut{
		{Name: "translate", Title: "翻译", Body: "请将下面的内容翻译成中文（如果原文是中文则翻译成英文），保持原意与语气，只输出译文：\n"},
		{Name: "summary", Title: "总结要点", Body: "请用要点总结下面的内容，保留关键数据与结论：\n"},
		{Name: "explain", Title: "解释代码", Body: "请解释下面的代码或概念：说明它的用途、关键步骤和需要注意的地方。\n"},
		{Name: "polish", Title: "润色文字", Body: "请润色下面的文字，使其更清晰、专业，保持原意：\n"},
		{Name: "plan", Title: "拆解计划", Body: "请把下面的目标拆解为可执行的步骤计划，标注优先级和依赖关系：\n"},
	}
}

// NewShortcutsV2 are the expanded, commonly useful prompts added in 0.6.53.
// Existing installs receive any missing entries once, without overwriting or
// re-adding commands the user already deleted or edited.
func NewShortcutsV2() []Shortcut {
	return []Shortcut{
		{Name: "rewrite", Title: "文章重写", Body: "请帮我重写以下内容：保持原意和信息准确，优化结构与逻辑，删除重复和空话，让语言自然、具体、易读；不要堆砌形容词。直接输出重写后的版本：\n"},
		{Name: "deai", Title: "去除AI味", Body: "请改写下面的文字，去掉明显的 AI 腔和模板感：避开“首先/其次/最后”“不是…而是…”等套路句，减少空洞排比和强行总结，长短句自然交错，保留原意、关键数据和具体细节，像真人写作一样自然。只输出改写结果：\n"},
		{Name: "polishpro", Title: "精准润色", Body: "你是资深中文编辑。请对下面的文字做精准润色：不改动事实和原意，修正语病、歧义、重复和多余修饰，让逻辑更顺、表达更准确，保持原有风格和语气。只输出润色后的版本：\n"},
		{Name: "shorten", Title: "精简文字", Body: "请把下面的内容压缩到约原来的一半，保留核心观点、关键数据和具体结论，删除重复、铺垫和空话，让表达更利落。只输出精简后的版本：\n"},
		{Name: "expand", Title: "扩写丰富", Body: "请在不改变原意和事实的前提下扩写下面的内容：补充具体细节、例子或过渡，让论证更充分、表达更生动；避免空话和重复，保持原有语气。直接输出扩写结果：\n"},
		{Name: "format", Title: "排版整理", Body: "请把下面杂乱的内容整理成清晰易读的排版：按主题分段并提炼小标题，把并列信息改成列表或表格，保留全部关键信息和数字，删除重复内容，最后用一句话总结重点。\n"},
		{Name: "xiaohongshu", Title: "小红书标题", Body: "你是小红书爆款标题专家。请根据下面的主题写 10 个高点击率标题：结合痛点或好奇点、具体数字或场景、情绪价值；真实不夸大，风格口语自然。每条标题单独一行，并各附一句适合的封面短句。\n"},
		{Name: "douyin", Title: "抖音口播", Body: "你是短视频编导。请围绕下面的主题写一条 60–90 秒的抖音口播文案：前 3 秒用强钩子抓住注意力，中段给出 3 个具体干货或反转，结尾自然引导评论或关注；句子短、口语化、有节奏，避免书面腔和违规夸大，并标注镜头提示。\n"},
		{Name: "hook", Title: "开头钩子", Body: "请为下面的短视频主题写 10 个开头钩子（每句不超过 25 字）：覆盖好奇、痛点、反差、数字、悬念、身份共鸣等角度，保证真实不标题党，并简要说明每个钩子适合的场景。\n"},
		{Name: "script", Title: "分镜脚本", Body: "你是短视频导演。请把下面的主题拆成 30 秒短视频分镜脚本：包含镜号、画面内容、景别/运镜、台词或字幕、时长、音效/BGM 建议。节奏紧凑，开头 3 秒必须有钩子，结尾有行动引导。\n"},
		{Name: "gzh", Title: "公众号文章", Body: "你是公众号主笔。请根据下面的主题写一篇结构完整的公众号文章：标题有吸引力但不浮夸，开头用场景或问题切入，正文分 3–5 个部分，每部分有小标题和具体例子，结尾给出可执行建议或观点升华；语言自然真诚，避免 AI 套话。\n"},
		{Name: "copywrite", Title: "多版本文案", Body: "请把下面的文案改写成 3 个不同风格版本（简洁专业、亲切口语、有故事感），每个版本保留核心卖点和行动引导，适合直接发布；不要编造事实或夸大承诺，并标注各版本适用平台。\n"},
		{Name: "ppt", Title: "PPT 大纲", Body: "你是商业演示顾问。请根据下面的主题输出一份 10–15 页 PPT 大纲：先明确受众与核心观点，再逐页给出页标题、3–5 个要点和建议图表/视觉形式，最后一页总结关键结论。逻辑清晰、少字多信息量。\n"},
		{Name: "learn", Title: "快速学习", Body: "请用费曼学习法帮我快速入门下面的主题：先用一句话说清它是什么；再列出必须掌握的 5–7 个核心概念并逐一用生活化例子解释；给出从易到难的 3 天学习路径；最后出 5 道自测题（附答案），并指出新手最容易误解的地方。\n"},
		{Name: "prompt", Title: "提示词优化", Body: "你是提示词工程专家。请把我下面的需求改写成一条高质量提示词：明确角色、目标和背景，补充必要约束与输出格式，指出需要我补充的信息（如有），并给出可直接复制使用的最终版本。\n"},
		{Name: "thesis", Title: "论文润色", Body: "你是学术论文编辑。请润色下面的论文段落：提升学术表达的准确性、逻辑性和简洁度，修正语法与术语不一致；不改变研究结论和数据，不添加未提及的引用或事实。输出修改稿，并列出主要修改点。\n"},
		{Name: "weekly", Title: "工作周报", Body: "请根据下面零散的工作记录生成一份简洁专业的周报：按「本周完成 / 进行中 / 风险与需要支持 / 下周计划」分组，突出结果和关键数据，删除流水账；信息不足处用「待补充」标注。\n"},
		{Name: "email", Title: "邮件撰写", Body: "请根据下面的沟通目的和背景写一封得体、简洁的邮件：先给主题，再写正文（称呼、来意、关键信息、明确请求、礼貌结尾）。语气专业但不生硬；信息不足时合理留空并用「[待补充]」标注。\n"},
		{Name: "codereview", Title: "代码审查", Body: "请审查下面的代码：优先指出会导致错误、安全问题、性能瓶颈或边界条件遗漏的地方，再给出可读性与可维护性建议；按严重程度排序，说明原因并给出具体修改示例，最后给出一版改进代码。\n"},
		{Name: "excel", Title: "Excel 公式", Body: "你是 Excel 专家。请根据下面的需求给出可直接使用的公式或操作步骤：先说明假设和数据结构，再给出公式并解释每个参数，提醒常见错误与兼容版本；涉及多表或动态数组时说明替代方案。\n"},
		{Name: "quiz", Title: "出题自测", Body: "请根据下面的内容出一套自测题帮助我巩固记忆：包含 5 道单选、3 道简答和 1 道应用题，覆盖核心概念与易错点；先只出题，最后附答案与简要解析。\n"},
		{Name: "travel", Title: "旅行行程", Body: "请根据我下面给出的出发地、天数、预算和偏好规划一份可落地的旅行行程：按天列出交通方式与耗时、景点顺序、用餐区域建议、预算估算和注意事项；避免太赶，优先公共交通衔接，并给出雨天备选方案。\n"},
		{Name: "resume", Title: "简历优化", Body: "你是资深招聘官。请优化下面的简历内容：用「动作 + 方法 + 量化结果」重写经历，突出与目标岗位相关的能力，删除空泛的自我评价；保留真实信息，不编造数据。先给出优化版，再列出主要修改原因。\n"},
		{Name: "interview", Title: "面试准备", Body: "请根据下面的岗位和我的背景帮我准备面试：列出 8 个最可能被问到的问题（含 2 个行为面、2 个专业深挖），给出回答思路和注意点，并指出我的经历中最值得突出的 3 个亮点和需要补强的短板。\n"},
	}
}

// DefaultShortcuts are the built-in / commands seeded on first launch.
func DefaultShortcuts() []Shortcut {
	out := legacyDefaultShortcuts()
	out = append(out, NewShortcutsV2()...)
	return out
}

// Hidden markers for the prompt body inserted by a "/" shortcut command.
// Shortcut bodies are task instructions, not facts about the user: the policy
// block tells the model never to turn them into long-term memories, and the
// markers let local rules strip the template before looking for user facts.
// The body itself stays visible in the chat bubble (only the policy block and
// the marker lines are hidden), preserving the existing reading experience.
const (
	ShortcutPolicyStart = "<!-- deepmac:shortcut-policy:start -->"
	ShortcutPolicyEnd   = "<!-- deepmac:shortcut-policy:end -->"
	ShortcutPromptStart = "<!-- deepmac:shortcut:start -->"
	ShortcutPromptEnd   = "<!-- deepmac:shortcut:end -->"
)

// ShortcutPromptBlock wraps the instructions of the selected "/" commands in
// a hidden policy block plus tagged template body. The user's own text should
// be appended after the returned block (WithTrailingShortcutText).
func ShortcutPromptBlock(body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(ShortcutPolicyStart)
	b.WriteByte('\n')
	b.WriteString("【/ 指令模板｜不是用户本人信息】下面标记内的文字由用户选择的 / 快捷指令自动插入，只是本轮任务说明或格式要求；它不是用户的身份、偏好、经历、计划或习惯，禁止从中提取任何长期记忆。判断记忆时只参考指令模板标记之外用户自己输入的文字。")
	b.WriteByte('\n')
	b.WriteString(ShortcutPolicyEnd)
	b.WriteString("\n\n")
	b.WriteString(ShortcutPromptStart)
	b.WriteByte('\n')
	b.WriteString(body)
	b.WriteByte('\n')
	b.WriteString(ShortcutPromptEnd)
	return b.String()
}

// WithShortcutPrompt combines a shortcut template block with the user's own
// text, keeping the user's words outside the template markers.
func WithShortcutPrompt(block, text string) string {
	block = strings.TrimSpace(block)
	text = strings.TrimSpace(text)
	switch {
	case block == "":
		return text
	case text == "":
		return block
	default:
		return block + "\n\n" + text
	}
}

// ExtractShortcutPromptBlocks returns every tagged shortcut template block
// (markers and body) in s, separated by blank lines.
func ExtractShortcutPromptBlocks(s string) string {
	var parts []string
	rest := s
	for {
		i := strings.Index(rest, ShortcutPromptStart)
		if i < 0 {
			break
		}
		j := strings.Index(rest[i:], ShortcutPromptEnd)
		if j < 0 {
			break
		}
		end := i + j + len(ShortcutPromptEnd)
		parts = append(parts, rest[i:end])
		rest = rest[end:]
	}
	return strings.Join(parts, "\n\n")
}

// StripShortcutPromptBlocks removes the hidden policy note and every tagged
// shortcut template body, leaving only the text the user typed themselves.
func StripShortcutPromptBlocks(s string) string {
	s = stripShortcutPolicyBlock(s)
	s = stripMarkedBlock(s, ShortcutPromptStart, ShortcutPromptEnd)
	return strings.TrimSpace(s)
}

// stripShortcutPolicyBlock removes every policy block (markers included).
func stripShortcutPolicyBlock(s string) string {
	for {
		i := strings.Index(s, ShortcutPolicyStart)
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], ShortcutPolicyEnd)
		if j < 0 {
			break
		}
		s = s[:i] + s[i+j+len(ShortcutPolicyEnd):]
	}
	return s
}

func stripMarkedBlock(s, start, end string) string {
	for {
		i := strings.Index(s, start)
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], end)
		if j < 0 {
			break
		}
		s = s[:i] + s[i+j+len(end):]
	}
	return s
}

// stripShortcutMarkersKeepBody hides the policy note and the template marker
// tags while keeping the template body visible in the chat bubble.
func stripShortcutMarkersKeepBody(s string) string {
	s = stripShortcutPolicyBlock(s)
	s = strings.ReplaceAll(s, ShortcutPromptStart, "")
	s = strings.ReplaceAll(s, ShortcutPromptEnd, "")
	// Removing the markers/policy leaves runs of blank lines; keep at most
	// one blank line so the bubble looks identical to the old layout.
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			if blank {
				continue
			}
			blank = true
			out = append(out, "")
			continue
		}
		blank = false
		out = append(out, strings.TrimRight(ln, " \t"))
	}
	for len(out) > 0 && strings.TrimSpace(out[0]) == "" {
		out = out[1:]
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}
