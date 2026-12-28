package appui

import (
	"context"
	"errors"
	"log"
	"runtime/debug"
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// fileImageSource returns the decoded preview for an image attachment. Images
// sent in this process are already in a.previews; anything older is fetched
// only through the logged-in page (the account's own authenticated request),
// never from a local disk cache. Fetches run one at a time so switching into
// a picture-heavy conversation cannot flood WebKit or spike memory.
func (a *App) fileImageSource(f model.FileInfo) ui.ImageSource {
	id := f.ID.String()
	if id == "" {
		return nil
	}
	if src, ok := a.previews[id]; ok {
		return src
	}
	if a.imgLoading == nil {
		a.imgLoading = map[string]bool{}
	}
	if a.imgTries == nil {
		a.imgTries = map[string]int{}
	}
	if a.imgFailedAt == nil {
		a.imgFailedAt = map[string]time.Time{}
	}
	if a.imgLoading[id] {
		return nil
	}
	if t := a.imgFailedAt[id]; !t.IsZero() {
		interval := 2 * time.Second
		if a.imgTries[id] >= 2 {
			interval = 8 * time.Second
		}
		if time.Since(t) < interval {
			return nil
		}
	}
	if a.imgTries[id] >= 6 {
		return nil
	}
	a.imgLoading[id] = true
	a.imgTries[id]++
	a.enqueueHistoryImage(f)
	return nil
}

// enqueueHistoryImage appends a render miss to the single serial worker.
func (a *App) enqueueHistoryImage(f model.FileInfo) {
	a.imgQueueMu.Lock()
	a.imgQueue = append(a.imgQueue, f)
	if a.imgWorking {
		a.imgQueueMu.Unlock()
		return
	}
	a.imgWorking = true
	a.imgQueueMu.Unlock()
	go a.runImageQueue()
}

func (a *App) runImageQueue() {
	for {
		a.imgQueueMu.Lock()
		if len(a.imgQueue) == 0 {
			a.imgWorking = false
			a.imgQueueMu.Unlock()
			return
		}
		f := a.imgQueue[0]
		a.imgQueue = a.imgQueue[1:]
		a.imgQueueMu.Unlock()
		a.safeLoadHistoryImage(f)
	}
}

// safeLoadHistoryImage isolates one image's fetch/decode so a malformed
// picture can never take down the whole app.
func (a *App) safeLoadHistoryImage(f model.FileInfo) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ui] recovered history image panic: %v\n%s", r, debug.Stack())
		}
	}()
	a.loadHistoryImage(f)
}

// loadHistoryImage resolves one image off the UI thread and posts the result
// back with win.Update. It only uses the logged-in page's network stack: the
// page carries the account cookies the image endpoint expects, so restored
// conversations show the same pictures as the website.
func (a *App) loadHistoryImage(f model.FileInfo) {
	id := f.ID.String()
	var src ui.ImageSource
	u := fileURL(f)
	if u != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		data, err := a.fetchHistoryImage(ctx, u)
		cancel()
		if err == nil && len(data) > 0 {
			src = decodeHistoryImage(data)
		}
	}
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		delete(a.imgLoading, id)
		if src != nil {
			a.previews[id] = src
			delete(a.imgFailedAt, id)
			delete(a.imgTries, id)
			a.redraw()
			return
		}
		a.imgFailedAt[id] = time.Now()
		if a.imgTries[id] < 6 {
			delay := 2 * time.Second
			if a.imgTries[id] >= 2 {
				delay = 8 * time.Second
			}
			time.AfterFunc(delay, func() {
				w := a.win
				if w == nil || w.IsDestroyed() {
					return
				}
				w.Update(func() {
					delete(a.imgFailedAt, id)
					a.redraw()
				})
			})
		}
	})
}

func decodeHistoryImage(data []byte) ui.ImageSource {
	if len(data) == 0 {
		return nil
	}
	src, _, _ := decodeAttachmentPreview(data)
	return src
}

// fetchHistoryImage waits for the logged-in page bridge and asks it to fetch
// the image with the page's own cookies. There is no direct/offline fallback:
// if the account is not signed in, the placeholder simply stays until a later
// retry succeeds.
func (a *App) fetchHistoryImage(ctx context.Context, rawURL string) ([]byte, error) {
	wctx, wcancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	err := a.waitImageBridge(wctx)
	wcancel()
	if err != nil {
		return nil, err
	}
	if a.bridge == nil {
		return nil, errors.New("page unavailable")
	}
	data, err := a.bridge.FetchAvatarBytes(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("empty image response")
	}
	return data, nil
}

// waitImageBridge polls briefly until the login WebView and its bridge are
// attached (the window may still be booting right after launch).
func (a *App) waitImageBridge(ctx context.Context) error {
	for {
		if a.bridge != nil && a.bridge.Attached() {
			if w := a.loginWeb; w != nil && !w.IsDestroyed() {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(220 * time.Millisecond):
		}
	}
}
