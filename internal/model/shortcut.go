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

// DefaultShortcuts are the built-in / commands seeded on first launch.
func DefaultShortcuts() []Shortcut {
	return []Shortcut{
		{Name: "translate", Title: "翻译", Body: "请将下面的内容翻译成中文（如果原文是中文则翻译成英文），保持原意与语气，只输出译文：\n"},
		{Name: "summary", Title: "总结要点", Body: "请用要点总结下面的内容，保留关键数据与结论：\n"},
		{Name: "explain", Title: "解释代码", Body: "请解释下面的代码或概念：说明它的用途、关键步骤和需要注意的地方。\n"},
		{Name: "polish", Title: "润色文字", Body: "请润色下面的文字，使其更清晰、专业，保持原意：\n"},
		{Name: "plan", Title: "拆解计划", Body: "请把下面的目标拆解为可执行的步骤计划，标注优先级和依赖关系：\n"},
	}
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
