package appui

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	nativeLangOnce sync.Once
	nativeLangMu   sync.Mutex
)

// PrepareNativeLanguage stores the interface language as the app's own
// AppleLanguages preference. AppKit (NSOpenPanel / NSSavePanel, native alerts
// and menu items) resolves its localization from that preference, so the
// system file picker speaks Chinese for the Chinese interface and English for
// the English one instead of always falling back to the bundle's development
// region. It must run before AppKit first resolves a localization for the
// process to show the new language this launch; calling it again after a
// language switch persists the choice for the next launch.
func PrepareNativeLanguage(en bool) {
	tag := "zh-Hans"
	if en {
		tag = "en"
	}
	nativeLangMu.Lock()
	defer nativeLangMu.Unlock()
	defer func() { _ = recover() }()
	nativeLangOnce.Do(func() {
		// AppKit must be loaded first: the app's standard defaults domain is
		// resolved from the loaded bundle, and AppKit reads AppleLanguages
		// from it when it first resolves a localization.
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		_, _ = purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	})
	cls := objc.GetClass("NSUserDefaults")
	if cls == 0 {
		return
	}
	ud := objc.ID(cls).Send(objc.RegisterName("standardUserDefaults"))
	if ud == 0 {
		return
	}
	nsTag := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), tag)
	if nsTag == 0 {
		return
	}
	arr := objc.ID(objc.GetClass("NSArray")).Send(objc.RegisterName("arrayWithObject:"), nsTag)
	nsKey := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AppleLanguages")
	ud.Send(objc.RegisterName("setObject:forKey:"), arr, nsKey)
	ud.Send(objc.RegisterName("synchronize"))
}

// SyncNativeLanguage makes the native system dialogs follow the current
// interface language setting.
func (a *App) SyncNativeLanguage() {
	if a == nil || a.svc == nil {
		return
	}
	PrepareNativeLanguage(a.svc.Settings().Language == "en")
}
