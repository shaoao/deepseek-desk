package appui

import (
	"time"

	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// pruneMemory bounds UI-side caches and per-message state so long sessions do
// not keep growing. It runs at most once every 30 seconds.
func (a *App) pruneMemory(snap service.Snapshot) {
	if time.Since(a.lastPruneAt) < 30*time.Second {
		return
	}
	a.lastPruneAt = time.Now()
	if len(a.statAnim) > 192 {
		a.statAnim = map[string]*statAnimState{}
		a.statStart = map[string]time.Time{}
	}
	if len(a.thinkH) > 400 {
		a.thinkH = map[string]float32{}
	}
	if len(a.thinkOpen) > 600 {
		keep := map[string]bool{}
		for _, m := range snap.Messages {
			keep[m.ID] = true
		}
		for id := range a.thinkOpen {
			if !keep[id] {
				delete(a.thinkOpen, id)
			}
		}
		for id := range a.thinkAll {
			if !keep[id] {
				delete(a.thinkAll, id)
			}
		}
	}
	if len(a.fbAt) > 100 {
		for id, at := range a.fbAt {
			if time.Since(at) > 10*time.Minute {
				delete(a.fbAt, id)
			}
		}
	}
	if len(a.previews) > 180 {
		keep := map[string]bool{}
		for _, m := range snap.Messages {
			for _, f := range m.Fragments {
				for _, fi := range f.Files {
					keep[fi.ID.String()] = true
				}
			}
		}
		for _, att := range a.attachments {
			if att != nil && att.FileID != "" {
				keep[att.FileID] = true
			}
		}
		for _, d := range a.drafts {
			if d == nil {
				continue
			}
			for _, att := range d.Attachments {
				if att != nil && att.FileID != "" {
					keep[att.FileID] = true
				}
			}
		}
		for id := range a.previews {
			if !keep[id] {
				delete(a.previews, id)
			}
		}
	}
	if len(a.editPreviews) > 32 {
		a.editPreviews = map[string]ui.ImageSource{}
	}
}
