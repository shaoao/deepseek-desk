package appui

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo/ui"
)

type siteIconEntry struct {
	src     ui.ImageSource
	loading bool
	failed  time.Time
}

const (
	maxSiteIconBytes = 256 << 10
	siteIconRetry    = 30 * time.Second
)

// siteIconKey identifies one site icon in the cache. Prefer the server's icon
// URL but include the host so fallbacks are cached per site.
func siteIconKey(r model.SearchResult) string {
	primary := normalizeSiteIconURL(r.SiteIcon)
	return primary + "|" + r.Host()
}

// siteIcon renders a result favicon. Many DeepSeek search icons are ICO files
// on cdn.deepseek.com with a generic content type, which netimage cannot
// decode; they are fetched and decoded here with ICO support and a monogram
// fallback while loading or when unavailable.
func siteIcon(c *ui.Context, p palette, r model.SearchResult, size float32) ui.Element {
	key := siteIconKey(r)
	var src ui.ImageSource
	if current != nil {
		current.siteIconMu.Lock()
		if current.siteIcons == nil {
			current.siteIcons = map[string]*siteIconEntry{}
		}
		e := current.siteIcons[key]
		if e == nil {
			e = &siteIconEntry{}
			current.siteIcons[key] = e
		}
		if e.src != nil {
			src = e.src
		} else if !e.loading && (e.failed.IsZero() || time.Since(e.failed) > siteIconRetry) {
			e.loading = true
			primary := normalizeSiteIconURL(r.SiteIcon)
			host := r.Host()
			go current.loadSiteIcon(key, primary, host)
		}
		current.siteIconMu.Unlock()
	}
	if src != nil {
		box := ui.Box(c).Size(size, size).Radius(size * 0.26).Clip()
		box.Children(func() {
			ui.Image(c, src).Size(size, size).Fit(ui.Cover)
		})
		return box
	}
	box := ui.Box(c).Size(size, size).Radius(size * 0.28).Background(p.surfaceHov).Center()
	box.Children(func() {
		ui.Text(c, siteMonogram(r)).FontSize(size * 0.52).FontWeight(650).TextColor(p.muted)
	})
	return box
}

func normalizeSiteIconURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.String()
}

func (a *App) loadSiteIcon(key, primary, host string) {
	var src ui.ImageSource
	candidates := make([]string, 0, 4)
	if primary != "" {
		candidates = append(candidates, primary)
	}
	if host != "" {
		candidates = append(candidates, "https://cdn.deepseek.com/site-icons/"+url.PathEscape(host))
		candidates = append(candidates, "https://www.google.com/s2/favicons?domain="+url.QueryEscape(host)+"&sz=64")
		candidates = append(candidates, "https://icons.duckduckgo.com/ip3/"+url.PathEscape(host)+".ico")
	}
	seen := map[string]bool{}
	for _, u := range candidates {
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		data, err := fetchSiteIconBytes(u)
		if err != nil || len(data) == 0 {
			continue
		}
		if s := decodeSiteIconBytes(data); s != nil {
			src = s
			break
		}
	}
	a.siteIconMu.Lock()
	if e := a.siteIcons[key]; e != nil {
		e.loading = false
		if src != nil {
			e.src = src
			e.failed = time.Time{}
		} else {
			e.failed = time.Now()
		}
		if len(a.siteIcons) > 400 {
			// Keep memory bounded: drop decoded bitmaps; they reload on demand.
			a.siteIcons = map[string]*siteIconEntry{}
		}
	}
	a.siteIconMu.Unlock()
	a.redraw()
}

func fetchSiteIconBytes(raw string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, io.ErrUnexpectedEOF
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxSiteIconBytes+1))
}

func decodeSiteIconBytes(data []byte) ui.ImageSource {
	if len(data) == 0 || len(data) > maxSiteIconBytes {
		return nil
	}
	if len(data) >= 4 && data[0] == 0 && data[1] == 0 && data[2] == 1 && data[3] == 0 {
		if img, err := decodeICO(data); err == nil {
			return ui.NewBitmap(img)
		}
	}
	if src, err := ui.DecodeImage(data); err == nil {
		return src
	}
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		return ui.NewBitmap(img)
	}
	return nil
}
