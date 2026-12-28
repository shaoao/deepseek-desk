package appui

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

// historyImageCacheDir holds thumbnail/original image bytes of sent image
// attachments keyed by file id. It lives beside cache.db so restarting the
// app (or going offline) still paints every previously sent picture.
func historyImageCacheDir() string {
	return filepath.Join(DataDir(), "image-cache")
}

func historyImageCachePath(id string) string {
	sum := sha1.Sum([]byte(id))
	return filepath.Join(historyImageCacheDir(), hex.EncodeToString(sum[:])+".img")
}

// storeHistoryImage saves image bytes asynchronously (atomic write). The
// caller hands ownership of data to this function; it is never mutated.
func storeHistoryImage(id string, data []byte) {
	if id == "" || len(data) == 0 {
		return
	}
	go func() {
		dir := historyImageCacheDir()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return
		}
		tmp, err := os.CreateTemp(dir, ".img-*")
		if err != nil {
			return
		}
		name := tmp.Name()
		if _, err := tmp.Write(data); err != nil {
			tmp.Close()
			os.Remove(name)
			return
		}
		if err := tmp.Close(); err != nil {
			os.Remove(name)
			return
		}
		if err := os.Rename(name, historyImageCachePath(id)); err != nil {
			os.Remove(name)
		}
	}()
}

func readHistoryImageCache(id string) []byte {
	if id == "" {
		return nil
	}
	data, err := os.ReadFile(historyImageCachePath(id))
	if err != nil || len(data) == 0 {
		return nil
	}
	return data
}

// fileImageSource returns the decoded preview for an image attachment. On a
// cache miss it starts a single-flight background load: disk cache first,
// then the signed URL through the logged-in page's cookies. nil means "show
// the placeholder; a redraw follows when the image is ready".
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
	go a.loadHistoryImage(f)
	return nil
}

// loadHistoryImage resolves one image off the UI thread and posts the result
// back with win.Update.
func (a *App) loadHistoryImage(f model.FileInfo) {
	id := f.ID.String()
	src := decodeHistoryImage(readHistoryImageCache(id))
	var downloaded []byte
	if src == nil {
		if u := fileURL(f); u != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			data, err := a.fetchHistoryImage(ctx, u)
			cancel()
			if err == nil && len(data) > 0 {
				if s := decodeHistoryImage(data); s != nil {
					src, downloaded = s, data
				}
			}
		}
	}
	if len(downloaded) > 0 {
		storeHistoryImage(id, downloaded)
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

// fetchHistoryImage prefers the page's own network stack (it carries the
// login cookies the signed /file URL expects), falling back to a direct HTTPS
// request when the bridge is unavailable.
func (a *App) fetchHistoryImage(ctx context.Context, rawURL string) ([]byte, error) {
	var firstErr error
	if a.bridge != nil && a.bridge.Attached() {
		if data, err := a.bridge.FetchAvatarBytes(ctx, rawURL); err == nil && len(data) > 0 {
			return data, nil
		} else if err != nil {
			firstErr = err
		}
	}
	if data, err := fetchHistoryImageDirect(ctx, rawURL); err == nil && len(data) > 0 {
		return data, nil
	} else if firstErr == nil {
		firstErr = err
	}
	if firstErr == nil {
		firstErr = errors.New("image unavailable")
	}
	return nil, firstErr
}

func fetchHistoryImageDirect(ctx context.Context, rawURL string) ([]byte, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("empty image url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/*,*/*;q=0.8")
	req.Header.Set("Referer", chatOrigin+"/")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("image request failed")
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.HasPrefix(ct, "image/") {
		return nil, errors.New("not an image response")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil || len(data) == 0 {
		return nil, errors.New("empty image response")
	}
	return data, nil
}
