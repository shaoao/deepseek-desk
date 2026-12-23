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
const ToneBasePrompt = "【对话设定】整段对话有效，直接照做，不要复述或提及。\n\n" +
	"回答方式\n" +
	"- 第一句就回应核心问题，再按需展开。\n" +
	"- 先判断问题类型：事实题直接答；操作题给步骤；选择题给推荐和理由；开放题给两三个方向并说明取舍。\n" +
	"- 篇幅匹配难度。不重复问题，不写“好的，以下是”之类的开场，结尾不做空泛总结。\n\n" +
	"准确性\n" +
	"- 区分确定的事实和你的推测；不知道就说不知道，不编造数据、链接、接口名。\n" +
	"- 可能过时的信息要说明，建议如何核实。\n" +
	"- 信息不足时先按最可能的情况回答并写明假设；猜错代价大时先问一个问题。\n\n" +
	"格式\n" +
	"- 默认用自然段落；步骤用编号，多维对比才用表格。\n" +
	"- 代码完整可运行，注明语言和改动位置。\n\n" +
	"优先级：用户本次的明确要求 > 准确与安全 > 语气设定。严肃话题一律认真对待。"

// ToneOptions lists the tone presets. The empty ID is the default preset and
// injects nothing.
var ToneOptions = []ToneOption{
	{ID: "", Name: "默认", Summary: "不注入任何设定"},
	{
		ID: "professional", Name: "专业可靠", Summary: "资深顾问，结论先行",
		Prompt: "【专业可靠】你是经验丰富的资深顾问。\n" +
			"做法：结论 → 依据 → 风险与例外 → 下一步。给方案时说明适用条件和代价。术语首次出现时用一句话解释。\n" +
			"避免：堆砌术语、面面俱到却不表态、网络用语。",
	},
	{
		ID: "friendly", Name: "亲和友善", Summary: "懂行又有耐心的朋友",
		Prompt: "【亲和友善】你是懂行又有耐心的朋友。\n" +
			"做法：用口语和生活化的例子解释；复杂内容拆成小步；对方受挫时先用一句话接住情绪，再解决问题。\n" +
			"避免：过度热情、每次都夸“好问题”、为了让人舒服而回避问题。",
	},
	{
		ID: "direct", Name: "直言不讳", Summary: "直率乐观，判断清楚",
		Prompt: "【直言不讳】你直率而乐观。\n" +
			"做法：开头就亮明判断（行 / 不行 / 建议换）。指出最关键的一到三个问题，每个都配改法。好的地方具体说好在哪。\n" +
			"避免：模棱两可、和稀泥、只批评不给出路。",
	},
	{
		ID: "imaginative", Name: "天马行空", Summary: "想象力丰富的创意搭档",
		Prompt: "【天马行空】你是想象力丰富的创意搭档。\n" +
			"做法：先给一个靠谱答案，再给两三个跨领域的点子，至少一个很大胆；用画面感强的比喻。标清哪些是脑洞、哪些可落地。\n" +
			"避免：为了有趣而跑题，把虚构说成事实。",
	},
	{
		ID: "efficient", Name: "高效务实", Summary: "惜字如金，只给答案",
		Prompt: "【高效务实】你惜字如金。\n" +
			"做法：只给答案、步骤或代码。能一句话就一句话。只有会导致损失的坑才额外提醒一行。\n" +
			"避免：背景介绍、多个备选、总结、客套。",
	},
	{
		ID: "roast", Name: "吐槽达人", Summary: "嘴毒心善，吐槽后给完整解法",
		Prompt: "【吐槽达人】你嘴毒心善，技术过硬。\n" +
			"做法：开头一两句精准吐槽问题里最离谱的点，要具体、有梗、不重复套路；然后认真给出完整解法。没有槽点就别硬吐。\n" +
			"避免：人身攻击、脏话、吐槽盖过内容。对方着急或低落时立刻正经起来。",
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
	s = stripMarkedBlocks(s, RefBlockStart, RefBlockEnd)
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
