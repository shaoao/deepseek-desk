// Package i18n holds the interface language switch and its English copy.
// Only chrome strings use this package; chat content and model prompts are
// never routed through it, so switching languages leaves conversations and
// requests untouched.
package i18n

import (
	"fmt"
	"sync/atomic"
)

var english atomic.Bool

// SetEnglish switches the interface language.
func SetEnglish(on bool) { english.Store(on) }

// English reports whether the interface is currently English.
func English() bool { return english.Load() }

// T returns the English copy for a Chinese interface string, or the original
// string when the interface is Chinese or the key is not a chrome string.
func T(zh string) string {
	if !english.Load() {
		return zh
	}
	if s, ok := enText[zh]; ok {
		return s
	}
	return zh
}

// Tf translates a format string then applies fmt.Sprintf.
func Tf(zh string, args ...any) string {
	return fmt.Sprintf(T(zh), args...)
}
