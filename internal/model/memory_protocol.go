package model

import "strings"

// Hidden protocol markers for model-assisted long-term memory. The task block
// is appended to the end of a user prompt; the model answers with an ops block
// at the very end of its reply. Both live in the raw message text so the
// conversation stays self-describing, while display/copy paths strip them.
const (
	MemoryTaskStart = "<!-- deepmac:memtask:start -->"
	MemoryTaskEnd   = "<!-- deepmac:memtask:end -->"
	MemoryOpsStart  = "<!-- deepmac:memops:start -->"
	MemoryOpsEnd    = "<!-- deepmac:memops:end -->"
	// Short XML-style aliases are accepted as a fallback when a model does not
	// reproduce the comment markers exactly.
	MemoryOpsTagOpen  = "<dm-memory>"
	MemoryOpsTagClose = "</dm-memory>"
)

// MemoryOpsTaskBlock returns the hidden instruction appended to the end of the
// user's message when long-term memory is enabled. auto controls whether the
// model should proactively extract durable facts or only handle explicit
// remember/update/forget requests.
func MemoryOpsTaskBlock(auto bool) string {
	var b strings.Builder
	b.WriteString(MemoryTaskStart)
	b.WriteByte('\n')
	b.WriteString("【长期记忆维护协议｜必须执行】先正常、完整地回答用户问题。回答全部写完后，在整条回答的最末尾另起一行，输出仅供程序读取的记忆块；正文里不要提及它，也不要放进代码块。标记必须逐字照抄：\n")
	b.WriteString(MemoryOpsStart)
	b.WriteByte('\n')
	b.WriteString(`<这里替换为本轮 JSON，不要照抄占位符>`)
	b.WriteByte('\n')
	b.WriteString(MemoryOpsEnd)
	b.WriteString("\n任务：结合本轮用户消息和上文【长期记忆】，像 ChatGPT 的长期记忆一样，提取用户本人透露的、以后有助于个性化回答的信息，生成记忆操作。没有可记内容时也要输出完整空块 {\"ops\":[]}，不能省略记忆块。\n\n")
	b.WriteString("判断原则（最重要）：\n")
	b.WriteString("- 只要信息描述的是用户本人的事实、状态、偏好、需求、关系、经历、目标或计划，并且以后可能用于更懂用户，就记；不要等用户说“记住”。\n")
	b.WriteString("- 不要求永久不变：会变化的信息也先记，之后用户改口时再 update/delete；不要因为只是顺口一提、时间近或还不确定会不会去做而漏记。\n")
	b.WriteString("- 要从语义理解并合理提炼，不必逐字照抄；但不要编造或扩大用户没表达的意思。一句话包含多个独立事实时拆成多条 add；每条不超过 60 字、省略主语、一条一件事，不要写“用户说/本轮/刚才”。\n\n")
	b.WriteString("优先提取（命中任意一项就记）：\n")
	b.WriteString("- 身份背景：称呼、姓名、性别、年龄、居住城市、家乡、职业、学校、专业、语言。\n")
	b.WriteString("- 家庭关系：父母、伴侣、孩子、宠物及其名字，重要人际关系。\n")
	b.WriteString("- 健康与饮食：过敏、疾病、用药、体检情况、饮食禁忌、睡眠与运动状况。\n")
	b.WriteString("- 偏好与厌恶：喜欢的食物饮品、音乐影视、品牌、城市、审美、消费观、旅行偏好；讨厌的事物或做法。\n")
	b.WriteString("- 习惯、技能与工具：作息、通勤、常用软件/设备/编程语言、工作与学习方式。\n")
	b.WriteString("- 目标、计划与经历：旅行或出行打算（目的地、时间、同行人）、学习/工作/健身/理财目标、搬家或换工作等决定、重要经历、正在做的事。\n")
	b.WriteString("- 对助手的要求：称呼方式、语言、长度、格式、先给结论、别用 emoji 等。\n")
	b.WriteString("- 用户明确要求记住的内容。\n\n")
	b.WriteString("不要记：\n")
	b.WriteString("- 给助手的任务指令和查询本身（查天气、写代码、翻译、总结、普通问答），以及助手回答里的内容。\n")
	b.WriteString("- 用户通过 / 快捷指令插入的【/ 指令模板】（标签 " + ShortcutPromptStart + " … " + ShortcutPromptEnd + " 内的文字）：那只是本轮任务说明或格式要求，不是用户本人信息；绝不能从模板里提取偏好、身份、习惯或计划，只根据模板之外用户自己输入的文字判断。\n")
	b.WriteString("- 与用户本人无关的讨论、纯客套或瞬时情绪（短句感慨且不含偏好、计划或事实）。\n")
	b.WriteString("- 代码、命令、链接、大段粘贴文本、你的猜测。\n")
	b.WriteString("- 注意：用户本人的计划、偏好、经历不属于以上排除项，不能归为临时信息。\n\n")
	b.WriteString("更新、去重与删除（已有记忆见上文【长期记忆】）：\n")
	b.WriteString("- add 前先核对已有记忆，重复的不要重复添加；与旧记忆冲突、更具体或旧信息已过时，用 update 或 delete。例：已有「住在杭州」，用户说“我搬到上海了” → {\"op\":\"update\",\"target\":\"住在杭州\",\"content\":\"住在上海\"}。\n")
	b.WriteString("- 用户改口、计划变化、换城市/工作/工具、喜好变化时，必须同步更新或删除旧条，不能只 add 造成矛盾。\n")
	b.WriteString("- 用户要求忘掉/删掉/别记某件事或“关于 X 的记忆”时，delete 语义匹配的所有旧条；删除全部用 {\"op\":\"delete\",\"target\":\"*\"}。target 优先复制旧记忆原文或关键词。\n")
	b.WriteString("- 允许的操作只有 add / update / delete。\n\n")
	b.WriteString("格式示例（只示范判断标准，不要照抄文字，一切以用户本轮内容为准）：\n")
	b.WriteString("用户：“我是做前端的，平时用 VS Code” → {\"ops\":[{\"op\":\"add\",\"content\":\"职业是前端开发\"},{\"op\":\"add\",\"content\":\"常用 VS Code\"}]}\n")
	b.WriteString("用户：“我打算下个月休年假去海边玩” → {\"ops\":[{\"op\":\"add\",\"content\":\"计划下个月休年假去海边旅行\"}]}\n")
	b.WriteString("用户：“以后回答直接给结论，别用 emoji” → {\"ops\":[{\"op\":\"add\",\"content\":\"希望回答先给结论，不用 emoji\"}]}\n")
	b.WriteString("用户：“忘掉关于新疆的记忆” → {\"ops\":[{\"op\":\"delete\",\"target\":\"新疆\"}]}\n")
	b.WriteString("用户：“帮我查一下明天天气” → {\"ops\":[]}\n\n")
	if auto {
		b.WriteString("本轮自动整理已开启：即使没有说“记住”，也要主动逐句理解用户消息，并自然遵守上述判断原则。\n")
	} else {
		b.WriteString("自动整理已关闭：只有用户本轮明确要求记住、修改或忘记记忆时才输出操作，否则 ops 为空。\n")
	}
	b.WriteString(MemoryTaskEnd)
	return b.String()
}

// ExtractMemoryOpsPayload returns the raw JSON payload of the last memory ops
// block in s. It accepts the canonical comment markers, the <dm-memory>
// fallback and a fenced ```memory block used at the end of an answer.
func ExtractMemoryOpsPayload(s string) (string, bool) {
	if payload, ok := lastMarkedPayload(s, MemoryOpsStart, MemoryOpsEnd); ok {
		return payload, true
	}
	if payload, ok := lastMarkedPayload(s, MemoryOpsTagOpen, MemoryOpsTagClose); ok {
		return payload, true
	}
	if payload, ok := trailingMemoryFence(s); ok {
		return payload, true
	}
	return "", false
}

func lastMarkedPayload(s, start, end string) (string, bool) {
	found := false
	var last string
	rest := s
	for {
		i := strings.Index(rest, start)
		if i < 0 {
			break
		}
		after := rest[i+len(start):]
		j := strings.Index(after, end)
		if j < 0 {
			break
		}
		last = strings.TrimSpace(after[:j])
		found = true
		rest = after[j+len(end):]
	}
	if found {
		return last, true
	}
	// A truncated stream may carry an opening marker without the closing one;
	// treat everything after the last opening marker as the payload candidate.
	if i := strings.LastIndex(s, start); i >= 0 {
		return strings.TrimSpace(s[i+len(start):]), true
	}
	return "", false
}

// trailingMemoryFence accepts a fenced block labelled memory / dm-memory /
// memory-ops at the very end of the answer, in case markers were omitted.
func trailingMemoryFence(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if !strings.HasSuffix(t, "```") {
		return "", false
	}
	before := strings.TrimRight(t[:len(t)-3], " \t\r\n")
	openStart := -1
	if before == "```" || strings.HasPrefix(before, "```") {
		openStart = 0
	} else if idx := strings.LastIndex(before, "\n```"); idx >= 0 {
		openStart = idx + 1
	}
	if openStart < 0 {
		return "", false
	}
	nl := strings.IndexByte(before[openStart:], '\n')
	if nl < 0 {
		return "", false
	}
	openLine := strings.TrimSpace(before[openStart : openStart+nl])
	lang := strings.ToLower(strings.TrimPrefix(openLine, "```"))
	if !isMemoryFenceLang(lang) {
		return "", false
	}
	return strings.TrimSpace(before[openStart+nl+1:]), true
}

func isMemoryFenceLang(lang string) bool {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "memory", "dm-memory", "memory-ops", "memops":
		return true
	}
	return false
}

// StripMemoryOpsBlocks removes complete memory ops blocks (canonical markers,
// XML fallback and trailing memory fence) from s. If the markers were wrapped
// in a code fence that is now empty, the leftover empty fence is removed too.
func StripMemoryOpsBlocks(s string) string {
	orig := s
	s = stripMarkedBlocks(s, MemoryOpsStart, MemoryOpsEnd)
	s = stripMarkedBlocks(s, MemoryOpsTagOpen, MemoryOpsTagClose)
	if s != orig {
		s = stripTrailingEmptyCodeFence(s)
	}
	t := strings.TrimSpace(s)
	if !strings.HasSuffix(t, "```") {
		return s
	}
	before := strings.TrimRight(t[:len(t)-3], " \t\r\n")
	openStart := -1
	if before == "```" || strings.HasPrefix(before, "```") {
		openStart = 0
	} else if idx := strings.LastIndex(before, "\n```"); idx >= 0 {
		openStart = idx + 1
	}
	if openStart < 0 {
		return s
	}
	nl := strings.IndexByte(before[openStart:], '\n')
	if nl < 0 {
		return s
	}
	openLine := strings.TrimSpace(before[openStart : openStart+nl])
	if !isMemoryFenceLang(strings.TrimPrefix(openLine, "```")) {
		return s
	}
	return strings.TrimRight(before[:openStart], " \t\r\n")
}

func stripTrailingEmptyCodeFence(s string) string {
	t := strings.TrimSpace(s)
	if !strings.HasSuffix(t, "```") {
		return s
	}
	before := strings.TrimRight(t[:len(t)-3], " \t\r\n")
	openStart := -1
	if before == "```" || strings.HasPrefix(before, "```") {
		openStart = 0
	} else if idx := strings.LastIndex(before, "\n```"); idx >= 0 {
		openStart = idx + 1
	}
	if openStart < 0 {
		return s
	}
	rest := before[openStart:]
	nl := strings.IndexByte(rest, '\n')
	body := ""
	if nl >= 0 {
		body = rest[nl+1:]
	}
	if strings.TrimSpace(body) != "" {
		return s
	}
	return strings.TrimRight(before[:openStart], " \t\r\n")
}

// VisibleAssistantText returns the text a person should see for an assistant
// message: all hidden protocol blocks and any unclosed memory ops tail are
// removed. While streaming it also hides a partially received start marker so
// protocol syntax never flashes at the end of the answer.
func VisibleAssistantText(s string, live bool) string {
	// Strip ops blocks before generic hidden blocks so a fence that wrapped only
	// the ops block is recognised as empty and cleaned up.
	s = StripMemoryOpsBlocks(s)
	s = StripToneBlocks(s)
	for _, marker := range []string{MemoryOpsStart, MemoryOpsTagOpen, MemoryTaskStart, FollowupTaskStart, FollowupStart} {
		if i := strings.Index(s, marker); i >= 0 {
			s = s[:i]
		}
	}
	if live {
		for _, marker := range []string{MemoryOpsStart, MemoryOpsTagOpen, FollowupTaskStart, FollowupStart} {
			s = trimTrailingPartialMarker(s, marker)
		}
	}
	return strings.TrimSpace(s)
}

func trimTrailingPartialMarker(s, marker string) string {
	max := len(marker) - 1
	if max > len(s) {
		max = len(s)
	}
	for n := max; n >= 2; n-- {
		tail := s[len(s)-n:]
		if strings.HasPrefix(marker, tail) {
			return strings.TrimRight(s[:len(s)-n], " \t\n\r")
		}
	}
	return s
}

// WithTrailingHidden appends a hidden instruction block after visible text.
func WithTrailingHidden(block, text string) string {
	block = strings.TrimSpace(block)
	text = strings.TrimSpace(text)
	switch {
	case block == "":
		return text
	case text == "":
		return block
	default:
		return text + "\n\n" + block
	}
}
