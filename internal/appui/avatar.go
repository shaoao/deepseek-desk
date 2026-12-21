package appui

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

const maxAvatarBytes = 2 << 20

// syncAvatar starts a single-flight background download when the signed-in
// user's avatar URL changes. It never blocks a frame and never logs the URL.
func (a *App) syncAvatar(u model.User) {
	raw := strings.TrimSpace(u.AvatarURL)
	a.avatarMu.Lock()
	if raw == "" {
		a.avatarKey, a.avatarSrc = "", nil
		a.avatarLoading, a.avatarFailedAt = false, time.Time{}
		a.avatarMu.Unlock()
		return
	}
	if a.avatarKey != raw {
		a.avatarKey, a.avatarSrc = raw, nil
		a.avatarLoading, a.avatarFailedAt = false, time.Time{}
	}
	if a.avatarLoading || a.avatarSrc != nil {
		a.avatarMu.Unlock()
		return
	}
	if !a.avatarFailedAt.IsZero() && time.Since(a.avatarFailedAt) < 20*time.Second {
		a.avatarMu.Unlock()
		return
	}
	a.avatarLoading = true
	a.avatarMu.Unlock()
	go a.loadAvatar(raw)
}

// avatarSource returns the decoded avatar for raw, or nil while loading or
// when unavailable (callers draw the placeholder icon).
func (a *App) avatarSource(raw string) ui.ImageSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	a.avatarMu.Lock()
	defer a.avatarMu.Unlock()
	if a.avatarKey == raw {
		return a.avatarSrc
	}
	return nil
}

func (a *App) clearAvatar() {
	a.avatarMu.Lock()
	a.avatarKey, a.avatarSrc = "", nil
	a.avatarLoading, a.avatarFailedAt = false, time.Time{}
	a.avatarMu.Unlock()
}

func (a *App) loadAvatar(raw string) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	data, err := a.fetchAvatar(ctx, raw)
	var src ui.ImageSource
	if err == nil && len(data) > 0 {
		src, err = ui.DecodeImage(data)
	}
	a.avatarMu.Lock()
	if a.avatarKey == raw {
		a.avatarLoading = false
		if err == nil && src != nil {
			a.avatarSrc = src
			a.avatarFailedAt = time.Time{}
		} else {
			a.avatarSrc = nil
			a.avatarFailedAt = time.Now()
		}
	}
	a.avatarMu.Unlock()
	if err == nil && src != nil {
		a.diag("avatar", "profile picture ready")
	} else {
		a.diag("avatar", "profile picture unavailable")
	}
	a.redraw()
}

// fetchAvatar tries a direct HTTPS image request first, then the logged-in
// page's own network stack as a fallback (keeps cross-origin image loading
// working even with strict CDN rules).
func (a *App) fetchAvatar(ctx context.Context, raw string) ([]byte, error) {
	if data, err := fetchAvatarDirect(ctx, raw); err == nil {
		return data, nil
	}
	if a.bridge != nil && a.bridge.Attached() {
		return a.bridge.FetchAvatarBytes(ctx, raw)
	}
	return nil, errors.New("avatar unavailable")
}

func fetchAvatarDirect(ctx context.Context, raw string) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil, errors.New("bad avatar url")
	}
	if u.Scheme == "" {
		u.Scheme = "https"
	}
	if u.Scheme != "https" {
		return nil, errors.New("avatar url must be https")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/*,*/*;q=0.8")
	req.Header.Set("Referer", "https://chat.deepseek.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("avatar http status")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAvatarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxAvatarBytes {
		return nil, errors.New("avatar size out of range")
	}
	return data, nil
}
