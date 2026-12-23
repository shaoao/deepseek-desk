package model

import (
	"regexp"
	"strings"
)

// openCallRe matches a line that ends inside a call expression, like
// `Math.max(0, 0` or `fn(a, b,`. It is one of the fallback signals that an
// answer was cut off mid-sentence when the server gave no finish reason.
var openCallRe = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$.]*\([^)]*$`)

// FinishReasonIncomplete reports whether a server finish_reason means the
// answer stopped before it was complete (length limit, server busy,
// interruption, ...). Normal completions are not incomplete.
func FinishReasonIncomplete(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "", "stop", "eos", "end_turn", "finished", "finish", "complete", "completed", "ok", "normal":
		return false
	}
	return true
}

// NeedsContinue reports whether an assistant message stopped before it was
// finished, so the UI should show the problem and offer 继续生成.
func (m Message) NeedsContinue() bool {
	if m.Role != RoleAssistant {
		return false
	}
	switch m.Status {
	case StatusStream:
		return false
	case StatusStopped, StatusError, StatusTimeout:
		return true
	case StatusFiltered:
		return false
	}
	if FinishReasonIncomplete(m.FinishReason) {
		return true
	}
	if strings.TrimSpace(m.Issue) != "" {
		return true
	}
	return AnswerLooksTruncated(m.Text())
}

// AnswerLooksTruncated is a conservative fallback for cached answers that
// predate finish_reason tracking: it flags text that ends inside an unclosed
// fenced code block, leaves a call expression open or ends on a dangling
// operator. Normal prose endings never match.
func AnswerLooksTruncated(text string) bool {
	t := strings.TrimRight(text, " \t\r\n")
	if t == "" {
		return false
	}
	fences := 0
	for _, line := range strings.Split(t, "\n") {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
			fences++
		}
	}
	if fences%2 == 1 {
		return true
	}
	lines := strings.Split(t, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		return false
	}
	for _, suf := range []string{"=", "=>", "->", "&&", "||"} {
		if strings.HasSuffix(last, suf) {
			return true
		}
	}
	return openCallRe.MatchString(last)
}
