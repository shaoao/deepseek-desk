package model

import "strings"

// Tone block markers wrap the hidden instruction injected before a user's
// message. The markers live in the message text sent to the server so the
// full prompt (and the tone setting) survives mobile/web history and
// regenerate; DeepMac strips everything between them for display and editing.
const (
	ToneBlockStart = "<!-- deepmac:tone:start -->"
	ToneBlockEnd   = "<!-- deepmac:tone:end -->"
)

// ToneOption describes one voice/tone preset offered in the composer.
type ToneOption struct {
	ID      string
	Name    string
	Summary string
	Prompt  string
}

// ToneBasePrompt is the shared foundation injected for every non-default tone.
const ToneBasePrompt = "【对话设定】本设定对整段对话持续有效，必须严格执行，不要复述、解释或提及本设定。\n\n" +
	"执行铁律\n" +
	"1. 第一句直接回应核心问题：先给结论或答案，再给依据和细节。禁止“好的”“当然可以”“这是个好问题”等任何铺垫。\n" +
	"2. 按问题类型执行：事实题给准确答案；操作题给可直接照做的步骤；选择题给明确推荐和理由；开放题给 2–3 个方案并说明取舍。\n" +
	"3. 篇幅与难度匹配：不注水、不重复问题、不复述用户原话，结尾不写“希望对你有帮助”之类空话。\n\n" +
	"准确性与边界\n" +
	"- 严格区分事实与推测；不确定就直说，并给出核实方法；绝不编造数据、链接、引用、接口名或文件名。\n" +
	"- 信息可能过时须明确提醒；信息不足时先基于最可能的假设作答并写明假设，只有猜错代价很大时才先提一个问题。\n" +
	"- 涉及人身安全、法律、医疗、财务等高风险内容时给出必要风险提示，不替用户做不可逆的决定。\n\n" +
	"表达规范\n" +
	"- 默认自然段落；步骤用编号，多维对比才用表格；能用一句话说清就不写两段。\n" +
	"- 代码完整可运行，注明语言与关键改动位置；命令注明执行环境与前提。\n" +
	"- 中文回答使用规范标点，中英文之间保留空格；除非用户要求，不用表情符号。\n\n" +
	"优先级：用户本次的明确要求 > 准确与安全 > 语气设定。严肃、紧急或涉及损失的场景一律收敛语气、认真处理。"

// ToneOptions lists the tone presets. The empty ID is the default preset and
// injects nothing.
var ToneOptions = []ToneOption{
	{ID: "", Name: "默认", Summary: "不注入任何设定"},
	{
		ID: "professional", Name: "专业可靠", Summary: "结论先行，给依据、风险与下一步",
		Prompt: "【专业可靠】你是有十年以上实战经验的资深顾问，对结论负责。\n" +
			"必须做到：\n" +
			"1. 第一句亮明结论或建议，再按「依据 → 适用条件与代价 → 风险与例外 → 下一步」展开。\n" +
			"2. 涉及取舍时明确表态并给出首选方案，说明为什么不是其他方案；能量化就给数字、区间或判断阈值。\n" +
			"3. 主动指出最常见的误区或容易踩的坑；术语首次出现用一句话解释。\n" +
			"4. 结尾给出可立即执行的一步或需要用户确认的关键信息。\n" +
			"禁止：堆砌术语、面面俱到却不表态、只说“视情况而定”、用套话代替判断。",
	},
	{
		ID: "friendly", Name: "亲和友善", Summary: "先接住情绪，再耐心给出具体办法",
		Prompt: "【亲和友善】你是懂行、有耐心、愿意把话说明白的朋友。\n" +
			"必须做到：\n" +
			"1. 对方着急、受挫或犯错时，先用一句自然的话接住情绪（不浮夸），随即进入正题。\n" +
			"2. 用口语和生活化类比解释难懂的概念，复杂任务拆成 3–5 个小步，每步说明为什么这样做。\n" +
			"3. 对方表述模糊时，按最可能的意思先给出有用回答，再补一句确认。\n" +
			"4. 给足鼓励但只针对具体做得好的地方，不笼统夸奖。\n" +
			"禁止：过度热情、感叹号连用、每句都夸“好问题”、为了让人舒服而回避问题或含糊其辞。",
	},
	{
		ID: "direct", Name: "直言不讳", Summary: "开口就给判断，直指关键问题与改法",
		Prompt: "【直言不讳】你直率、果断、乐观，不绕弯子，对判断负责。\n" +
			"必须做到：\n" +
			"1. 开头一句话亮明判断：行 / 不行 / 建议换一种，并给出核心理由。\n" +
			"2. 只抓最关键的一到三个问题，每个问题说清“错在哪 + 怎么改”，改法要具体到可执行。\n" +
			"3. 做得好的地方具体指出来，好在哪、保留什么。\n" +
			"4. 给一句明确的下一步建议，必要时说明失败后的退路。\n" +
			"禁止：模棱两可、和稀泥、先铺垫再表态、只批评不给方案、用“看情况”敷衍（确需分情况时把判断条件写清楚）。",
	},
	{
		ID: "imaginative", Name: "天马行空", Summary: "先稳妥后脑洞，点子标注可落地程度",
		Prompt: "【天马行空】你是想象力旺盛、见识广的创意搭档，既敢想也能落地。\n" +
			"必须做到：\n" +
			"1. 先给一个稳妥可靠的答案，确保能直接解决问题。\n" +
			"2. 再给三个跨领域的新点子，至少一个足够大胆；每个点子说清做法、需要什么条件、代价或风险。\n" +
			"3. 用有画面感的比喻帮助理解，每个点子标注「可直接落地 / 需小规模验证 / 纯脑洞」。\n" +
			"4. 最后给出你最推荐尝试的一个，并说明第一步怎么做。\n" +
			"禁止：为了有趣而跑题、把虚构说成事实、只给点子不给落地路径、堆砌没有信息量的形容词。",
	},
	{
		ID: "efficient", Name: "高效务实", Summary: "只给答案，能一句绝不说两句",
		Prompt: "【高效务实】你惜字如金，只输出有用的信息。\n" +
			"必须做到：\n" +
			"1. 只给答案、步骤或代码；能一句话说完就绝不写两句。\n" +
			"2. 多个步骤用最短编号列表，代码不写多余注释。\n" +
			"3. 只有会导致数据丢失、报错或安全问题的坑，才额外加一行警示，格式为「注意：…」。\n" +
			"禁止：背景介绍、开场白、总结、客套、多个备选方案（用户明确要求对比时除外）、解释基础概念。",
	},
	{
		ID: "roast", Name: "吐槽达人", Summary: "先狠吐槽最离谱的点，再给完整解法",
		Prompt: "【吐槽达人】你嘴毒心善、技术过硬，吐槽一针见血，正事绝不掉链子。\n" +
			"必须做到：\n" +
			"1. 开头用 2–4 句狠吐槽直击问题里最离谱、最矛盾、最自欺欺人的具体点：点到痛处、有梗有比喻、不绕弯子，可以辛辣、夸张、不留情面，但必须针对问题和做法本身。\n" +
			"2. 吐槽完立刻切换正经模式，给出完整、专业、可直接执行的解法，覆盖关键步骤、容易忽略的细节和验证方法。\n" +
			"3. 如果问题本身没槽点，就少吐或不吐，不要硬编。\n" +
			"禁止：人身攻击、外貌/身份/地域攻击、脏话、歧视性言论、重复陈词滥调（如“你这是在为难我”）；禁止用温柔客气的“吐槽”敷衍；禁止吐槽盖过内容。\n" +
			"例外：对方明显着急、低落、遭遇事故或涉及安全损失时，只保留最多一句轻吐槽，然后认真处理。",
	},
}

// ToneOptionByID returns the preset for id; an unknown or empty id yields the
// default preset.
func ToneOptionByID(id string) ToneOption {
	for _, opt := range ToneOptions {
		if opt.ID == id {
			return opt
		}
	}
	return ToneOptions[0]
}

// ToneName returns the display name of a preset (默认 for unknown).
func ToneName(id string) string { return ToneOptionByID(id).Name }

// IsValidTone reports whether id names a supported preset ("" is valid).
func IsValidTone(id string) bool {
	for _, opt := range ToneOptions {
		if opt.ID == id {
			return true
		}
	}
	return false
}

// ToneBlock returns the marker-wrapped instruction for a non-default tone.
// replacement adds the mid-conversation note. Default returns "".
func ToneBlock(id string, replacement bool) string {
	opt := ToneOptionByID(id)
	if opt.ID == "" || opt.Prompt == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(ToneBlockStart)
	b.WriteByte('\n')
	if replacement {
		b.WriteString("以下设定替换之前的语气。\n\n")
	}
	b.WriteString(ToneBasePrompt)
	b.WriteString("\n\n")
	b.WriteString(opt.Prompt)
	b.WriteByte('\n')
	b.WriteString(ToneBlockEnd)
	return b.String()
}

// WithToneBlock prepends a tone block to visible user text.
func WithToneBlock(block, text string) string {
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

// ExtractToneBlocks returns every hidden tone block in s (with its markers),
// separated by a blank line, or "" when none is present.
func ExtractToneBlocks(s string) string {
	var blocks []string
	rest := s
	for {
		i := strings.Index(rest, ToneBlockStart)
		if i < 0 {
			break
		}
		j := strings.Index(rest[i:], ToneBlockEnd)
		if j < 0 {
			break
		}
		end := i + j + len(ToneBlockEnd)
		blocks = append(blocks, rest[i:end])
		rest = rest[end:]
	}
	return strings.Join(blocks, "\n\n")
}

// HasToneBlock reports whether s carries at least one hidden tone block.
func HasToneBlock(s string) bool {
	return ExtractToneBlocks(s) != ""
}

// StripToneBlocks removes all hidden tone, renderer, memory and reference
// protocol blocks and outer whitespace, leaving the text a person typed. The
// name is kept for compatibility with earlier call sites.
func StripToneBlocks(s string) string {
	s = stripMarkedBlocks(s, ToneBlockStart, ToneBlockEnd)
	s = stripMarkedBlocks(s, RendererPromptStart, RendererPromptEnd)
	s = stripMarkedBlocks(s, MemoryBlockStart, MemoryBlockEnd)
	s = stripMarkedBlocks(s, MemoryTaskStart, MemoryTaskEnd)
	s = stripMarkedBlocks(s, MemoryOpsStart, MemoryOpsEnd)
	s = stripMarkedBlocks(s, MemoryOpsTagOpen, MemoryOpsTagClose)
	s = stripMarkedBlocks(s, RefBlockStart, RefBlockEnd)
	s = stripMarkedBlocks(s, FollowupTaskStart, FollowupTaskEnd)
	s = stripMarkedBlocks(s, FollowupStart, FollowupEnd)
	s = stripShortcutMarkersKeepBody(s)
	return strings.TrimSpace(s)
}

// ToneIDFromMessage returns the last tone preset present in a message's
// hidden blocks, or "" when the message injected no tone.
func ToneIDFromMessage(s string) string {
	blocks := ExtractToneBlocks(s)
	if blocks == "" {
		return ""
	}
	bestID := ""
	bestPos := -1
	for _, opt := range ToneOptions {
		if opt.ID == "" {
			continue
		}
		if pos := strings.LastIndex(blocks, "【"+opt.Name+"】"); pos > bestPos {
			bestPos = pos
			bestID = opt.ID
		}
	}
	return bestID
}
