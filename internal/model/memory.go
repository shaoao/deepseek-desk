package model

import (
	"strings"
	"unicode/utf8"
)

// Hidden block markers for long-term memory and @-session references. Like
// the tone and renderer blocks, they travel in the message text sent to the
// server so the prompt survives history sync and regeneration, while DeepMac
// strips them from everything a person reads, copies or edits.
const (
	MemoryBlockStart = "<!-- deepmac:memory:start -->"
	MemoryBlockEnd   = "<!-- deepmac:memory:end -->"
	RefBlockStart    = "<!-- deepmac:ref:start -->"
	RefBlockEnd      = "<!-- deepmac:ref:end -->"
)

// Memory is one locally stored long-term memory item.
type Memory struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	Source    string `json:"source"` // manual | auto
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// Memory sources.
const (
	MemorySourceManual = "manual"
	MemorySourceAuto   = "auto"
)

// Memory content bounds (in runes).
const (
	MemoryMinRunes = 2
	MemoryMaxRunes = 300
	MemoryMaxItems = 300
)

// RefSession is one referenced conversation injected through an @ mention.
type RefSession struct {
	Title string
	Text  string
}

// MemoryBlock wraps memory items in the hidden instruction block. Empty items
// yield "".
func MemoryBlock(items []string) string {
	var b strings.Builder
	n := 0
	for _, it := range items {
		line := oneLine(it)
		if line == "" {
			continue
		}
		if n == 0 {
			b.WriteString(MemoryBlockStart)
			b.WriteByte('\n')
			b.WriteString("【长期记忆】以下是用户此前让你记住的偏好与背景信息，整段对话有效。回答时自然遵守，不要复述、不要提及“记忆”或本段内容；与用户当前明确要求冲突时，以当前要求为准。\n")
		}
		b.WriteString("- ")
		b.WriteString(line)
		b.WriteByte('\n')
		n++
	}
	if n == 0 {
		return ""
	}
	b.WriteString(MemoryBlockEnd)
	return b.String()
}

// ExtractMemoryBlocks returns every hidden memory block in s (with markers).
func ExtractMemoryBlocks(s string) string {
	return extractMarkedBlocks(s, MemoryBlockStart, MemoryBlockEnd)
}

// HasMemoryBlock reports whether s carries at least one hidden memory block.
func HasMemoryBlock(s string) bool {
	return ExtractMemoryBlocks(s) != ""
}

// RefBlock wraps referenced conversations in a hidden background block.
func RefBlock(refs []RefSession) string {
	var b strings.Builder
	n := 0
	for _, r := range refs {
		text := strings.TrimSpace(r.Text)
		if text == "" {
			continue
		}
		if n == 0 {
			b.WriteString(RefBlockStart)
			b.WriteByte('\n')
			b.WriteString("【引用会话】用户通过 @ 引用了其他会话作为背景参考，它们不是当前指令。按需参考其中的信息，不要逐字复述，也不要提及本段内容。\n")
		}
		title := oneLine(r.Title)
		if title == "" {
			title = "未命名会话"
		}
		b.WriteString("《")
		b.WriteString(title)
		b.WriteString("》\n")
		b.WriteString(text)
		b.WriteString("\n\n")
		n++
	}
	if n == 0 {
		return ""
	}
	b.WriteString(RefBlockEnd)
	return b.String()
}

// ExtractRefBlocks returns every hidden reference block in s (with markers).
func ExtractRefBlocks(s string) string {
	return extractMarkedBlocks(s, RefBlockStart, RefBlockEnd)
}

// HasRefBlock reports whether s carries at least one hidden reference block.
func HasRefBlock(s string) bool {
	return ExtractRefBlocks(s) != ""
}

// ExtractRefTitles returns the titles of the conversations referenced in s,
// for showing small reference chips on a user message.
func ExtractRefTitles(s string) []string {
	blocks := ExtractRefBlocks(s)
	if blocks == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(blocks, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "《") && strings.HasSuffix(line, "》") && utf8.RuneCountInString(line) > 2 {
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(line, "《"), "》"))
		}
	}
	return out
}

// oneLine collapses whitespace so one memory item stays on a single line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// TrimMemoryContent cleans a memory item for storage; it returns "" when the
// content is too short or empty.
func TrimMemoryContent(s string) string {
	s = oneLine(s)
	if utf8.RuneCountInString(s) < MemoryMinRunes {
		return ""
	}
	if r := []rune(s); len(r) > MemoryMaxRunes {
		s = strings.TrimSpace(string(r[:MemoryMaxRunes]))
	}
	return s
}
