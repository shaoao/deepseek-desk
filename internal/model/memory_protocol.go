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
	b.WriteString("【长期记忆维护协议｜必须执行】先正常、完整地回答用户问题。回答全部写完后，必须在整条回答的最末尾另起一行，输出一个仅供程序读取的记忆块，正文里不要提及它，也不要放进代码块。标记必须逐字照抄：\n")
	b.WriteString(MemoryOpsStart)
	b.WriteByte('\n')
	b.WriteString(`<这里替换为本轮 JSON，不要照抄占位符>`)
	b.WriteByte('\n')
	b.WriteString(MemoryOpsEnd)
	b.WriteString("\n任务：分析本轮用户的话，像 ChatGPT 的长期记忆一样提取“关于用户本人、以后还用得上的信息”，生成记忆操作。没有可记内容时也要输出完整空块 {\"ops\":[]}，不能省略记忆块。\n\n")
	b.WriteString("一、必须 add 的内容（命中任意一项就记下来，每条单独 add）：\n")
	b.WriteString("1. 身份与背景：称呼、姓名、居住城市、家乡、职业、学校、年龄、语言。\n")
	b.WriteString("2. 关系与健康：家人、伴侣、孩子、宠物；过敏、疾病、饮食禁忌、用药。\n")
	b.WriteString("3. 偏好与习惯：喜欢的食物、音乐、品牌、城市，讨厌的东西，作息、运动、消费与旅行偏好。\n")
	b.WriteString("4. 技能与工具：常用编程语言、软件、设备、工作方式。\n")
	b.WriteString("5. 目标、计划与愿望：想去的地方、旅行计划、学习/工作/健身/财务目标。用户任何“我想去/我打算/下个月去/明年去/最近在学……”的表达都必须记，不能因为时间近、只是顺带一提就当成临时信息。\n")
	b.WriteString("6. 对助手的要求：回答简洁、先给结论、用中文、别用 emoji、固定格式等。\n")
	b.WriteString("7. 明确说“记住/记一下/别忘了”：必须记。\n\n")
	b.WriteString("二、不要记：\n")
	b.WriteString("- 对助手的任务请求（查天气、写代码、翻译、总结、普通问答）以及助手回答里的信息。\n")
	b.WriteString("- 与用户无关的泛泛内容、纯临时情绪（如“今天好累”）、一次性的操作指令。\n")
	b.WriteString("- 代码、命令、链接、大段粘贴文本、你的猜测。\n")
	b.WriteString("- 特别注意：用户自己的计划、想去的地方、偏好和经历不是一次性任务，必须记，不要自行判断为“临时计划”而丢弃。\n\n")
	b.WriteString("三、记忆写法：\n")
	b.WriteString("- 省略主语的简短中文事实，每条不超过 60 字，保留关键细节，一条只写一件事。\n")
	b.WriteString("- 例：「下个月想去东北玩」「计划明年去新疆」「住在杭州」「喜欢喝美式咖啡」「对花生过敏」「回答先给结论，少说套话」「常用 VS Code 写 Go」。\n")
	b.WriteString("- 不要写“用户说/本轮/刚才”这类叙述，不要编造用户没说的信息。\n\n")
	b.WriteString("四、更新与删除（已有记忆见上文【长期记忆】）：\n")
	b.WriteString("- 用户改口、搬家、换工作/学校、换工具、喜好变化、计划变化时，必须 update 或 delete 旧记忆，不能只 add。例：已有「住在杭州」，用户说“我搬到上海了” → {\"op\":\"update\",\"target\":\"住在杭州\",\"content\":\"住在上海\"}。\n")
	b.WriteString("- 用户说忘掉/删掉/别记某件事或“关于 X 的记忆”时，delete 语义匹配的所有旧记忆；删除全部用 {\"op\":\"delete\",\"target\":\"*\"}。\n")
	b.WriteString("- target 优先直接复制【长期记忆】里的原文或关键词；delete 也可直接给关键词，如 {\"op\":\"delete\",\"target\":\"新疆\"}。\n")
	b.WriteString("- 允许的操作只有 add / update / delete；没有变化时仍输出完整空块：{\"ops\":[]}。\n\n")
	b.WriteString("五、强制示例（按同样标准处理本轮用户消息）：\n")
	b.WriteString("用户：“下个月想去东北玩” → {\"ops\":[{\"op\":\"add\",\"content\":\"下个月想去东北玩\"}]}\n")
	b.WriteString("用户：“我对花生过敏” → {\"ops\":[{\"op\":\"add\",\"content\":\"对花生过敏\"}]}\n")
	b.WriteString("用户：“忘掉关于新疆的记忆” → {\"ops\":[{\"op\":\"delete\",\"target\":\"新疆\"}]}\n")
	b.WriteString("用户：“今天好累” → {\"ops\":[]}\n\n")
	if auto {
		b.WriteString("本轮自动整理已开启：即使没有说“记住”，也要主动逐句检查用户消息；只要出现以上任何一项可记信息就输出对应操作，不要因为只是顺带提一句或时间较近就漏记。\n")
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
	for _, marker := range []string{MemoryOpsStart, MemoryOpsTagOpen, MemoryTaskStart} {
		if i := strings.Index(s, marker); i >= 0 {
			s = s[:i]
		}
	}
	if live {
		for _, marker := range []string{MemoryOpsStart, MemoryOpsTagOpen} {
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
