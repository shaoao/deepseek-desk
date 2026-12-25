package service

import "deepmac/internal/i18n"

// tr translates user-visible service messages; model prompts and chat content
// never go through it.
func tr(s string) string { return i18n.T(s) }
