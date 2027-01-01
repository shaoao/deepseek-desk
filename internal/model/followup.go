package model

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Hidden protocol markers for follow-up suggestions. When the user enables
// 追问建议, the task block is appended to the outgoing user message and the
// model ends its answer with a compact JSON list of exactly three user-voice
// suggestions wrapped in these markers. Everything between the markers is
// stripped from display, copy and export paths.
const (
	FollowupStart = "<!-- deepmac:followups:start -->"
	FollowupEnd   = "<!-- deepmac:followups:end -->"
	// The outgoing task uses distinct outer markers so its nested example
	// block never truncates hidden-task stripping.
	FollowupTaskStart = "<!-- deepmac:followuptask:start -->"
	FollowupTaskEnd   = "<!-- deepmac:followuptask:end -->"
)

// FollowupTaskBlock returns the hidden instruction appended after the user's
// message (before any memory-maintenance block) when follow-ups are enabled.
func FollowupTaskBlock() string {
	var b strings.Builder
	b.WriteString(FollowupTaskStart)
	b.WriteByte('\n')
	b.WriteString("【追问建议协议｜必须执行】先正常、完整地回答用户问题。回答正文全部结束后、输出其他隐藏协议块（如记忆块）之前，另起一行输出仅供程序读取的追问块；正文和代码块里不要提及它，也不要放进代码块。标记必须逐字照抄：\n")
	b.WriteString(FollowupStart)
	b.WriteByte('\n')
	b.WriteString(`["建议一","建议二","建议三"]`)
	b.WriteByte('\n')
	b.WriteString(FollowupEnd)
	b.WriteString("\n任务：站在用户视角，生成恰好 3 个接下来最可能想点的追问或操作，每条 6–18 个汉字、尽量简短，直接写问题或指令本身，不要编号、引号或“你可以问”等前缀。三条分别覆盖不同方向：一条深入原因或细节，一条具体怎么做或给例子，一条下一步延伸或换个角度；不要重复用户刚问过的问题，不要编造回答里没有的事实，不要写空泛的“还有什么”。即使对话只是寒暄或信息很少，也要给出 3 条自然、有价值的延伸。\n")
	b.WriteString(FollowupTaskEnd)
	return b.String()
}

// ExtractFollowupPayload returns the raw payload of the last follow-up block.
func ExtractFollowupPayload(s string) (string, bool) {
	s = stripMarkedBlocks(s, FollowupTaskStart, FollowupTaskEnd)
	found := false
	var last string
	rest := s
	for {
		i := strings.Index(rest, FollowupStart)
		if i < 0 {
			break
		}
		after := rest[i+len(FollowupStart):]
		j := strings.Index(after, FollowupEnd)
		if j < 0 {
			break
		}
		last = strings.TrimSpace(after[:j])
		found = true
		rest = after[j+len(FollowupEnd):]
	}
	return last, found
}

// ExtractFollowupsBlocks returns every hidden follow-up task/output block,
// with markers, separated by blank lines.
func ExtractFollowupsBlocks(s string) string {
	s = stripMarkedBlocks(s, FollowupTaskStart, FollowupTaskEnd)
	var blocks []string
	rest := s
	for {
		i := strings.Index(rest, FollowupStart)
		if i < 0 {
			break
		}
		j := strings.Index(rest[i:], FollowupEnd)
		if j < 0 {
			break
		}
		end := i + j + len(FollowupEnd)
		blocks = append(blocks, rest[i:end])
		rest = rest[end:]
	}
	return strings.Join(blocks, "\n\n")
}

// ParseFollowups extracts up to three clean suggestion strings from an
// assistant message. It accepts a JSON array, {"suggestions":[...]} or
// {"items":[...]}, and falls back to line-separated text when a model wraps
// the list in prose. Invalid or empty entries are discarded.
func ParseFollowups(s string) []string {
	payload, ok := ExtractFollowupPayload(s)
	if !ok || payload == "" {
		return nil
	}
	payload = cleanFollowupPayload(payload)
	if payload == "" {
		return nil
	}
	var cands []string
	var arr []string
	if json.Unmarshal([]byte(payload), &arr) == nil {
		cands = arr
	} else {
		var obj struct {
			Suggestions []string `json:"suggestions"`
			Items       []string `json:"items"`
			Followups   []string `json:"followups"`
			Questions   []string `json:"questions"`
		}
		if json.Unmarshal([]byte(payload), &obj) == nil {
			switch {
			case len(obj.Suggestions) > 0:
				cands = obj.Suggestions
			case len(obj.Items) > 0:
				cands = obj.Items
			case len(obj.Followups) > 0:
				cands = obj.Followups
			case len(obj.Questions) > 0:
				cands = obj.Questions
			}
		}
	}
	if len(cands) == 0 {
		for _, line := range strings.Split(payload, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				cands = append(cands, line)
			}
		}
	}
	out := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, c := range cands {
		c = cleanFollowupItem(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
		if len(out) == 3 {
			break
		}
	}
	return out
}

func cleanFollowupPayload(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "```") {
		if nl := strings.IndexByte(p, '\n'); nl >= 0 {
			p = p[nl+1:]
		} else {
			p = strings.TrimPrefix(p, "```")
		}
	}
	if strings.HasSuffix(strings.TrimSpace(p), "```") {
		p = strings.TrimSuffix(strings.TrimSpace(p), "```")
	}
	return strings.TrimSpace(p)
}

func cleanFollowupItem(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "-•·* \t")
	// Strip a leading numeric bullet like "1. " / "1、".
	for i, r := range s {
		if unicode.IsDigit(r) {
			continue
		}
		if r == '.' || r == '、' || r == ')' || r == '）' {
			s = strings.TrimSpace(s[i+utf8.RuneLen(r):])
		}
		break
	}
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"'“”‘’")
	s = strings.TrimSpace(s)
	if n := len([]rune(s)); n > 32 {
		s = string([]rune(s)[:32])
	}
	return s
}
