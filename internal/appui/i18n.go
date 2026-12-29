package appui

import (
	"deepmac/internal/i18n"
	"deepmac/internal/model"
	"errors"
)

// T translates an interface string through the shared dictionary. Chat text,
// session titles and model output never pass through it.
func T(zh string) string { return i18n.T(zh) }

// Tf translates a format string and applies fmt.Sprintf.
func Tf(zh string, args ...any) string { return i18n.Tf(zh, args...) }

// errf builds a translated error without using a non-constant format string.
func errf(zh string, args ...any) error { return errors.New(Tf(zh, args...)) }

// applyUILanguage syncs the current settings language into the dictionary,
// rebuilds the native menu with matching labels and repaints. Callers are on
// the UI/main thread (setting change or startup).
func (a *App) applyUILanguage(set model.Settings) {
	en := set.Language == "en"
	if i18n.English() == en {
		return
	}
	i18n.SetEnglish(en)
	a.SyncNativeLanguage()
	a.setupMenu()
	a.redraw()
}
