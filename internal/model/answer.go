package model

import (
	"regexp"
	"strings"
	"unicode/utf8"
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
	// A stream that ended cleanly is authoritative: never second-guess it from
	// the text (code answers can contain lone triple-backtick runs, etc.).
	if m.Completed {
		return false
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
	lines := strings.Split(t, "\n")
	// Track the fence delimiter properly: a fence only closes with at least
	// as many of the same character as opened it, so triple backticks inside
	// a longer (or differently marked) code fence no longer flip the parity.
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for _, line := range lines {
		s := strings.TrimSpace(line)
		n := 0
		for n < len(s) && (s[n] == '`' || s[n] == '~') {
			n++
		}
		if !inFence {
			if n >= 3 {
				inFence = true
				fenceChar = s[0]
				fenceLen = n
			}
			continue
		}
		if n >= fenceLen && s[0] == fenceChar && strings.TrimSpace(s[n:]) == "" {
			inFence = false
		}
	}
	if inFence {
		return true
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		return false
	}
	for _, suf := range []string{"=", "=>", "->", "&&", "||"} {
		if strings.HasSuffix(last, suf) {
			return true
		}
	}
	// Only treat a dangling call as truncation on an ASCII code tail; prose
	// lines (CJK, full-width punctuation, inline code quotes) are complete.
	for _, r := range last {
		if r >= utf8.RuneSelf {
			return false
		}
	}
	return openCallRe.MatchString(last)
}
