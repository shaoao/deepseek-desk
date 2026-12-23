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
	b.WriteString("【长期记忆维护协议】先完整回答用户的问题；回答全部结束后，必须在整条回答的最末尾追加一个仅供程序读取的记忆块，正文中不要提及它。格式必须原样使用下面的标记（不要放进代码块）：\n")
	b.WriteString(MemoryOpsStart)
	b.WriteByte('\n')
	b.WriteString(`{"ops":[{"op":"add","content":"住在杭州"}]}`)
	b.WriteByte('\n')
	b.WriteString(MemoryOpsEnd)
	b.WriteString("\nJSON 中 ops 可以为空数组。只支持三种操作：add 新增记忆；update 用 target（旧记忆原文）与 content（新内容）替换旧记忆；delete 按 target（旧记忆原文或关键片段）删除匹配的记忆，删除全部记忆用 {\"op\":\"delete\",\"target\":\"*\"}。\n")
	b.WriteString("规则：\n")
	b.WriteString("1. 记忆写成省略主语的中文简短事实（每条不超过 60 字），如「住在杭州」「喜欢喝美式咖啡」「计划明年去新疆」「对花生过敏」；不要写“用户说/本轮/刚才”这类叙述，不要编造，不要记一次性问题、临时情绪、代码、网址、粘贴文本或助手自己的猜测。\n")
	b.WriteString("2. 值得长期记住的稳定信息：称呼、城市、职业/学校、家人宠物、健康与过敏、长期偏好与禁忌、常用工具与技能、目标和计划（含旅行意向）、沟通风格与格式要求。用户明确说“记住/记一下”的内容必须 add。\n")
	b.WriteString("3. 必须做语义更新与删除：用户改口、搬家、换工作、换工具、不再喜欢某物时，同步 delete 或 update 旧记忆，不能只 add 新内容；用户说“忘掉/删掉/别记关于 X 的记忆”时，删除语义匹配的所有旧记忆；用户说删掉全部记忆时 target 用 \"*\"。\n")
	b.WriteString("4. target 优先直接复制上文【长期记忆】中的原文；没有出现可长期记住的新信息且用户未要求修改记忆时，输出 {\"ops\":[]}。\n")
	if auto {
		b.WriteString("5. 自动整理已开启：每轮都留意对话中值得长期记住的新信息或变化并输出对应操作。\n")
	} else {
		b.WriteString("5. 自动整理已关闭：只有用户本轮明确要求记住、修改或忘记记忆时才输出操作，否则 ops 为空。\n")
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
