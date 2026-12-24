package appui

import (
	"regexp"
	"strings"
)

var (
	thinkFenceOpenRe  = regexp.MustCompile("^\\s{0,3}(`{3,}|~{3,})\\s*([^`\\s]*)(?:\\s+.*)?$")
	thinkFenceCloseRe = regexp.MustCompile("^\\s{0,3}(`{3,}|~{3,})\\s*$")
)

// normalizeThinkMarkdown keeps reasoning text readable. Models occasionally wrap
// prose in a ```text / bare fence or leave a stray ``` line while thinking; the
// markdown parser would then style all remaining reasoning as a code block. In
// thinking we unwrap text/plain/bare fences, drop stray fence lines, and close
// any still-open real code fence at the end so it can never swallow later text.
func normalizeThinkMarkdown(s string) string {
	if s == "" || (!strings.Contains(s, "```") && !strings.Contains(s, "~~~")) {
		return s
	}
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	unwrap := false
	fenceToken := ""
	fenceChar := byte(0)
	for _, line := range lines {
		if !inFence {
			if m := thinkFenceOpenRe.FindStringSubmatch(line); m != nil {
				token, lang := m[1], strings.ToLower(strings.TrimSpace(m[2]))
				if isThinkTextFenceLang(lang) {
					// Bare / text fences are presentation noise in reasoning;
					// skip the marker and render the enclosed prose normally.
					inFence = true
					unwrap = true
					fenceToken = token
					fenceChar = token[0]
					continue
				}
				inFence = true
				unwrap = false
				fenceToken = token
				fenceChar = token[0]
				out = append(out, line)
				continue
			}
			out = append(out, line)
			continue
		}
		if isThinkFenceClose(line, fenceChar, len(fenceToken)) {
			if !unwrap {
				out = append(out, line)
			}
			inFence = false
			unwrap = false
			fenceToken = ""
			fenceChar = 0
			continue
		}
		out = append(out, line)
	}
	if inFence && !unwrap && fenceToken != "" {
		out = append(out, fenceToken)
	}
	return strings.Join(out, "\n")
}

func isThinkTextFenceLang(lang string) bool {
	switch lang {
	case "", "text", "txt", "plain", "plaintext", "text/plain", "md", "markdown":
		return true
	}
	return false
}

func isThinkFenceClose(line string, ch byte, openLen int) bool {
	m := thinkFenceCloseRe.FindStringSubmatch(line)
	if m == nil || len(m[1]) < openLen || m[1][0] != ch {
		return false
	}
	return true
}
