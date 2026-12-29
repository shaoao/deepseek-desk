package appui

import (
	"runtime"
	"runtime/debug"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/service"

	"github.com/egoist/mygo/ui"
)

// pruneMemory bounds UI-side caches and per-message state so long sessions do
// not keep growing. It runs at most once every 30 seconds.
func (a *App) pruneMemory(snap service.Snapshot) {
	now := time.Now()
	if now.Sub(a.lastPruneAt) < 30*time.Second {
		a.maybeReclaimHeap(now, snap)
		return
	}
	a.lastPruneAt = now
	// Generation speed / tokens / elapsed samples live for 15 days on disk;
	// drop expired ones from memory as well so old chats stop showing them.
	if len(a.genStats) > 0 {
		cutoff := time.Now().AddDate(0, 0, -model.GenerationStatDays).UnixMilli()
		for id, g := range a.genStats {
			if g.CreatedAt < cutoff {
				delete(a.genStats, id)
				delete(a.statAnim, id)
			}
		}
	}
	if len(a.statAnim) > 128 {
		// Keep only stats for messages still in the current transcript instead
		// of dropping all of them; cached final speeds stay available while a
		// conversation is open and are freed once it leaves memory.
		keep := map[string]bool{}
		for i := range snap.Messages {
			m := &snap.Messages[i]
			keep[m.ID] = true
			// Earlier answer versions keep their own generation samples so
			// paging back still shows their speed and token count.
			for _, p := range m.Previous {
				if p != nil {
					keep[p.ID] = true
				}
			}
			if m.AltAnswer != nil {
				keep[m.AltAnswer.ID] = true
			}
		}
		for id, st := range a.statAnim {
			if !keep[id] || (!st.live && st.rateWindow == nil && len(a.statAnim) > 96) {
				delete(a.statAnim, id)
				delete(a.statStart, id)
			}
		}
	}
	if len(a.thinkH) > 240 {
		a.thinkH = map[string]float32{}
	}
	if len(a.readSegCache) > 10 {
		a.readSegCache = map[string]readSegCacheEntry{}
	}
	if len(a.mdSrcCache) > 56 {
		a.mdSrcCache = map[string]mdSrcEntry{}
	}
	if len(a.thinkOpen) > 600 {
		keep := map[string]bool{}
		for i := range snap.Messages {
			m := &snap.Messages[i]
			keep[m.ID] = true
			// Earlier answer versions keep their own generation samples so
			// paging back still shows their speed and token count.
			for _, p := range m.Previous {
				if p != nil {
					keep[p.ID] = true
				}
			}
			if m.AltAnswer != nil {
				keep[m.AltAnswer.ID] = true
			}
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
	a.maybeReclaimHeap(now, snap)
}

// maybeReclaimHeap runs a full GC and hands freed spans back to the system
// while the app is idle. Go's background scavenger returns memory lazily, so
// after a long conversation, a big preview or a streaming burst the resident
// heap can stay well above the live set for a long time; macOS reports that
// resident size as the app's memory. Doing it only when nothing is streaming,
// uploading, reading aloud or verifying keeps it off the hot paths and out of
// the middle of animations the user is watching.
//
// The interval backs off from 1.5 s to 20 s: right after launch (and right
// after a burst settles) the transient startup allocations are handed back
// within a couple of seconds instead of lingering until the first slow tick,
// then the checks thin out so an idle window is not collecting in a loop.
func (a *App) maybeReclaimHeap(now time.Time, snap service.Snapshot) {
	gap := a.scavengeGap
	if gap <= 0 {
		gap = 1500 * time.Millisecond
	}
	if now.Sub(a.lastScavengeAt) < gap {
		return
	}
	if snap.Generating || snap.Streaming || snap.LoadingMore || a.searchLoading || a.ttsBusy() || a.verifyOpenState() {
		return
	}
	for _, att := range a.attachments {
		if att != nil && att.Uploading {
			return
		}
	}
	a.lastScavengeAt = now
	gap *= 2
	if gap > 20*time.Second {
		gap = 20 * time.Second
	}
	a.scavengeGap = gap
	// Only collect when the runtime actually holds pages it could return:
	// a window sitting idle with nothing new allocated skips the STW pause.
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	if ms.HeapIdle-ms.HeapReleased < 4<<20 {
		return
	}
	go debug.FreeOSMemory()
}

// idleReclaimLoop polls for idleness on its own timer: the window only
// rebuilds on input or data changes, so without a tick a quiet app would
// never run maybeReclaimHeap and the memory left over from launch or from a
// finished stream would stay resident until the user touched it. It only
// reads thread-safe service state and runtime counters; when a reclaim looks
// worthwhile it asks for one frame so maybeReclaimHeap runs on the UI thread
// with the same busy checks every other frame uses.
func (a *App) idleReclaimLoop() {
	gap := 3 * time.Second
	next := time.Now().Add(gap)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		now := time.Now()
		if now.Before(next) {
			continue
		}
		snap := a.svc.Snapshot()
		if snap.Generating || snap.Streaming || snap.LoadingMore {
			continue // try again next second while work is in flight
		}
		next = now.Add(gap)
		if gap < 20*time.Second {
			gap *= 2
			if gap > 20*time.Second {
				gap = 20 * time.Second
			}
		}
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		if ms.HeapIdle-ms.HeapReleased < 4<<20 {
			continue
		}
		w := a.win
		if w == nil || w.IsDestroyed() {
			continue
		}
		w.Update(func() {})
	}
}
