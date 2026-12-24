package appui

import (
	"encoding/json"
	"strings"
)

// repairJSONSource returns a JSON string that is safe to hand to encoding/json.
// Valid JSON is returned unchanged. Model-written cards occasionally contain
// literal newlines inside string values (most often a multi-line card html
// payload) or unescaped double quotes inside HTML attributes; both are repaired
// here so a small formatting slip never turns a card into an error panel.
func repairJSONSource(src string) string {
	s := strings.TrimSpace(src)
	if json.Valid([]byte(s)) {
		return s
	}
	fixed := repairLooseJSON(s)
	if json.Valid([]byte(fixed)) {
		return fixed
	}
	// Tolerate leading/trailing prose around an otherwise complete object.
	if i := strings.IndexByte(fixed, '{'); i >= 0 {
		if j := strings.LastIndexByte(fixed, '}'); j > i {
			candidate := strings.TrimSpace(fixed[i : j+1])
			if json.Valid([]byte(candidate)) {
				return candidate
			}
		}
	}
	return fixed
}

// repairLooseJSON scans pseudo-JSON and fixes the two mistakes language models
// make most often while keeping all other bytes intact:
//   - raw control characters (newlines/tabs) inside a string literal;
//   - unescaped double quotes inside a string value (HTML attributes like
//     class="wrap"), detected by checking what follows the quote.
//
// It also drops line/block comments and trailing commas outside strings.
func repairLooseJSON(src string) string {
	var b strings.Builder
	b.Grow(len(src) + 64)
	inString := false
	for i := 0; i < len(src); {
		ch := src[i]
		if !inString {
			switch ch {
			case '"':
				inString = true
				b.WriteByte(ch)
				i++
				continue
			case '/':
				if i+1 < len(src) && src[i+1] == '/' {
					j := strings.IndexByte(src[i:], '\n')
					if j < 0 {
						return b.String()
					}
					i += j
					continue
				}
				if i+1 < len(src) && src[i+1] == '*' {
					j := strings.Index(src[i+2:], "*/")
					if j < 0 {
						return b.String()
					}
					i += j + 4
					continue
				}
			case ',':
				j := i + 1
				for j < len(src) && isJSONSpace(src[j]) {
					j++
				}
				if j < len(src) && (src[j] == '}' || src[j] == ']') {
					i++
					continue
				}
			}
			b.WriteByte(ch)
			i++
			continue
		}
		switch ch {
		case '\\':
			// Preserve valid JSON escapes; re-escape raw backslashes used by
			// HTML/CSS/JS (for example a regex \d or a CSS content escape).
			if i+1 < len(src) {
				next := src[i+1]
				switch next {
				case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
					b.WriteByte('\\')
					b.WriteByte(next)
					i += 2
					continue
				case 'u':
					if i+5 < len(src) && isHex4(src[i+2:i+6]) {
						b.WriteString(src[i : i+6])
						i += 6
						continue
					}
				case '\n':
					b.WriteString(`\n`)
					i += 2
					continue
				case '\r':
					if i+2 < len(src) && src[i+2] == '\n' {
						i += 3
					} else {
						i += 2
					}
					b.WriteString(`\n`)
					continue
				}
				b.WriteString(`\\`)
				b.WriteByte(next)
				i += 2
				continue
			}
			b.WriteString(`\\`)
			i++
		case '\n':
			b.WriteString(`\n`)
			i++
		case '\r':
			b.WriteString(`\r`)
			i++
		case '\t':
			b.WriteString(`\t`)
			i++
		case '"':
			// A closing quote is followed (after optional whitespace) by one
			// of , } ] : or end-of-input. Anything else means this quote is
			// part of the string payload (typically an HTML attribute).
			j := i + 1
			for j < len(src) && isJSONSpace(src[j]) {
				j++
			}
			if j >= len(src) || src[j] == ',' || src[j] == '}' || src[j] == ']' || src[j] == ':' {
				inString = false
				b.WriteByte(ch)
			} else {
				b.WriteString(`\"`)
			}
			i++
		default:
			if ch < 0x20 {
				const hex = "0123456789abcdef"
				b.WriteString(`\u00`)
				b.WriteByte(hex[ch>>4])
				b.WriteByte(hex[ch&0x0f])
			} else {
				b.WriteByte(ch)
			}
			i++
		}
	}
	return b.String()
}

func isHex4(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isJSONSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n'
}
