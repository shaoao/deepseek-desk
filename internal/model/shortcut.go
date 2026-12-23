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
