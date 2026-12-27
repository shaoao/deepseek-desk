package appui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"deepmac/internal/model"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const updateReleasesAPI = "https://api.github.com/repos/shaoao/deepseek-desk/releases/latest"
const updateReleasesPage = "https://github.com/shaoao/deepseek-desk/releases/latest"

// updateAPIURL is a variable so tests can point the checker at a local server.
var updateAPIURL = updateReleasesAPI

type updateAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type updateInfo struct {
	Version     string
	Tag         string        `json:"tag_name"`
	Name        string        `json:"name"`
	URL         string        `json:"html_url"`
	Body        string        `json:"body"`
	PublishedAt time.Time     `json:"published_at"`
	Assets      []updateAsset `json:"assets"`
}

func parseVersion(s string) []int {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V"))
	if i := strings.IndexAny(s, "-+ "); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	out := make([]int, 0, 3)
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// compareVersions returns -1 if a < b, 0 if equal, 1 if a > b.
func compareVersions(a, b string) int {
	av, bv := parseVersion(a), parseVersion(b)
	if av == nil || bv == nil {
		return 0
	}
	n := len(av)
	if len(bv) > n {
		n = len(bv)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func isNewerVersion(latest, current string) bool {
	return compareVersions(latest, current) > 0
}

func parseUpdateRelease(data []byte) (*updateInfo, error) {
	var info updateInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	info.Version = strings.TrimPrefix(strings.TrimPrefix(info.Tag, "v"), "V")
	if parseVersion(info.Version) == nil || strings.TrimSpace(info.Tag) == "" {
		return nil, errors.New("invalid release tag")
	}
	return &info, nil
}

func fetchLatestRelease() (*updateInfo, error) {
	req, err := http.NewRequest(http.MethodGet, updateAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New(T("GitHub 接口暂时不可用，请稍后重试"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(T("检查更新失败（HTTP %d）"), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return parseUpdateRelease(body)
}

// preferredUpdateAsset picks the dmg matching this Mac's architecture.
func (u *updateInfo) preferredUpdateAsset() *updateAsset {
	if u == nil {
		return nil
	}
	arch := runtime.GOARCH
	var fallback *updateAsset
	var anyDMG *updateAsset
	for i := range u.Assets {
		a := &u.Assets[i]
		name := strings.ToLower(a.Name)
		if !strings.HasSuffix(name, ".dmg") {
			continue
		}
		if anyDMG == nil {
			anyDMG = a
		}
		if strings.Contains(name, "-"+arch+"-") || strings.Contains(name, arch+".dmg") || strings.Contains(name, "_"+arch) {
			fallback = a
		}
	}
	if fallback != nil {
		return fallback
	}
	return anyDMG
}

func (a *App) checkUpdates(manual bool) {
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	if !a.updateCheckInFlight.CompareAndSwap(false, true) {
		return
	}
	w.Update(func() {
		a.updateChecking = true
		a.updateErr = ""
		a.updateCurrent = false
		a.redraw()
	})
	go func() {
		info, err := fetchLatestRelease()
		w.Update(func() {
			a.updateCheckInFlight.Store(false)
			a.updateChecking = false
			a.updateCheckedAt = time.Now()
			if err != nil {
				a.updateErr = err.Error()
				a.redraw()
				return
			}
			if isNewerVersion(info.Version, Version) {
				a.updateRelease = info
				a.updateCurrent = false
				a.updateDownloaded = ""
				a.updateDownloadErr = ""
				a.updateDownloadProgress = 0
				if manual {
					a.showToast(fmt.Sprintf(T("发现新版本 v%s"), info.Version))
				}
			} else {
				a.updateRelease = nil
				a.updateCurrent = true
				if manual {
					a.showToast(T("当前已是最新版本"))
				}
			}
			a.redraw()
		})
	}()
}

// downloadUpdate downloads the release dmg into Downloads, showing progress in
// the About card. If no dmg asset exists it opens the release page instead.
func (a *App) downloadUpdate() {
	if a.updateDownloading {
		return
	}
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	if a.updateDownloaded != "" {
		_ = mygo.Shell.OpenPath(a.updateDownloaded)
		return
	}
	info := a.updateRelease
	if info == nil {
		return
	}
	asset := info.preferredUpdateAsset()
	if asset == nil || strings.TrimSpace(asset.URL) == "" {
		_ = mygo.Shell.OpenExternal(info.URL)
		return
	}
	if !a.updateDownloadInFlight.CompareAndSwap(false, true) {
		return
	}
	w.Update(func() {
		a.updateDownloading = true
		a.updateDownloadErr = ""
		a.updateDownloadProgress = 0
		a.redraw()
	})
	go func() {
		path, err := downloadReleaseAsset(info, asset, func(progress float64) {
			w.Update(func() {
				a.updateDownloadProgress = progress
				a.redraw()
			})
		})
		w.Update(func() {
			a.updateDownloadInFlight.Store(false)
			a.updateDownloading = false
			if err != nil {
				a.updateDownloadErr = err.Error()
				a.updateDownloadProgress = 0
				a.redraw()
				return
			}
			a.updateDownloaded = path
			a.updateDownloadProgress = 1
			a.showToast(T("更新安装包已下载完成"))
			a.redraw()
		})
	}()
}

func downloadReleaseAsset(info *updateInfo, asset *updateAsset, onProgress func(float64)) (string, error) {
	req, err := http.NewRequest(http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New(T("下载失败，请检查网络后重试"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf(T("下载失败（HTTP %d）"), resp.StatusCode)
	}
	name := filepath.Base(asset.Name)
	if !strings.HasSuffix(strings.ToLower(name), ".dmg") || name == "." || name == "" {
		name = fmt.Sprintf("DeepMac-%s-%s.dmg", info.Version, runtime.GOARCH)
	}
	dir := defaultExportDir()
	finalPath := uniqueExportPath(dir, name)
	tmpPath := finalPath + ".part"
	f, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}
	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}
	buf := make([]byte, 64*1024)
	var done int64
	last := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmpPath)
				return "", werr
			}
			done += int64(n)
			if time.Since(last) > 140*time.Millisecond {
				last = time.Now()
				progress := float64(0)
				if total > 0 {
					progress = float64(done) / float64(total)
					if progress > 1 {
						progress = 1
					}
				}
				if onProgress != nil {
					onProgress(progress)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmpPath)
			return "", errors.New(T("下载中断，请稍后重试"))
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	return finalPath, nil
}

// checkUpdateButton renders the compact 检查更新 / 更新日志 button pair used in
// the About hero.
func (a *App) checkUpdateButton(c *ui.Context, p palette) {
	btn := ui.Row(c).Height(28).Padding(0, 12).Radius(14).AlignItems(ui.Center).Gap(5).
		Cursor(ui.CursorPointer).Label(T("检查更新")).OnClick(func() {
		if !a.updateChecking {
			a.checkUpdates(true)
		}
	})
	bgT := p.accent
	if btn.Hovered() {
		bgT = p.accentHover
	}
	btn.Background(btn.AnimateColor("chkupd-bg", bgT, motionHover))
	sc := btn.AnimateTo("chkupd-sc", pressScale(btn.Pressed()), motionPress)
	btn.Scale(sc, sc)
	btn.Children(func() {
		if a.updateChecking {
			spinner(c, p, 11)
			ui.Text(c, T("检查中…")).FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
			return
		}
		ui.Icon(c, iconRefresh).Size(11, 11).TextColor(p.accentInk)
		label := T("检查更新")
		if a.updateRelease != nil {
			label = T("下载更新")
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
	})
}

// updateStatusCard is the calm update panel under the About hero: idle /
// checking / up-to-date / error / new-version with progress and actions.
func (a *App) updateStatusCard(c *ui.Context, p palette, openUpdates func()) {
	if a.updateChecking {
		card := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(10, 13, 10, 13).
			Radius(13).Background(p.sidebarSolid).Border(1, p.hairline)
		card.Children(func() {
			spinner(c, p, 14)
			ui.Text(c, T("正在检查更新…")).FontSize(12).TextColor(p.muted).Grow(1)
		})
		return
	}
	if a.updateRelease != nil {
		info := a.updateRelease
		card := ui.Column(c).Key("update-available").FillWidth().Padding(12, 14, 12, 14).Radius(15).
			Background(p.accent.Alpha(0.07)).Border(1, p.accent.Alpha(0.24)).Gap(9)
		card.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				tile := ui.Box(c).Size(32, 32).Radius(9).Center().Background(p.accent).Shrink(0)
				tile.Children(func() { ui.Icon(c, iconSpark).Size(16, 16).TextColor(p.accentInk) })
				ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
					ui.Text(c, fmt.Sprintf(T("发现新版本 v%s"), info.Version)).FontSize(13).FontWeight(650).TextColor(p.text).MaxLines(1)
					sub := T("当前版本 v") + Version
					if !info.PublishedAt.IsZero() {
						sub += " · " + info.PublishedAt.Local().Format("2006-01-02") + " " + T("发布")
					}
					ui.Text(c, sub).FontSize(10.5).TextColor(p.muted).MaxLines(1)
				})
				var actionLabel string
				switch {
				case a.updateDownloading:
					actionLabel = T("下载中…")
				case a.updateDownloaded != "":
					actionLabel = T("打开安装包")
				default:
					actionLabel = T("下载更新")
				}
				btn := ui.Row(c).Height(28).Padding(0, 12).Radius(14).AlignItems(ui.Center).Gap(5).
					Cursor(ui.CursorPointer).Label(actionLabel).OnClick(func() {
					if !a.updateDownloading {
						a.downloadUpdate()
					}
				})
				bgT := p.accent
				if btn.Hovered() {
					bgT = p.accentHover
				}
				btn.Background(btn.AnimateColor("updcard-act", bgT, motionHover))
				btn.Children(func() {
					if a.updateDownloading {
						spinner(c, p, 11)
					} else if a.updateDownloaded != "" {
						ui.Icon(c, iconCheck).Size(11, 11).TextColor(p.accentInk)
					} else {
						ui.Icon(c, iconDownload).Size(11, 11).TextColor(p.accentInk)
					}
					ui.Text(c, actionLabel).FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
				})
			})
			if a.updateDownloading {
				prog := clamp01(float32(a.updateDownloadProgress))
				if a.updateDownloadProgress <= 0 {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						spinner(c, p, 11)
						ui.Text(c, T("正在下载安装包…")).FontSize(11).TextColor(p.muted)
					})
				} else {
					wWrap := ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, T("正在下载安装包")).FontSize(11).TextColor(p.muted).Grow(1)
							ui.Text(c, fmt.Sprintf("%d%%", int(prog*100))).FontSize(11).FontWeight(600).TextColor(p.accent)
						})
						track := ui.Box(c).FillWidth().Height(4).Radius(2).Background(p.accent.Alpha(0.15))
						track.Children(func() {
							fill := ui.Box(c).Height(4).Radius(2).Background(p.accent).WidthPercent(prog * 100)
							_ = fill
						})
					})
					_ = wWrap
				}
			}
			if a.updateDownloaded != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, iconCheck).Size(12, 12).TextColor(p.ok).Shrink(0)
					ui.Text(c, filepath.Base(a.updateDownloaded)).FontSize(11).FontWeight(540).TextColor(p.ok).Grow(1).MaxLines(1)
					softButton(c, p, T("在访达中显示"), false, func() { mygo.Shell.ShowItemInFolder(a.updateDownloaded) })
				})
			}
			if a.updateDownloadErr != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, iconAlert).Size(11, 11).TextColor(p.danger).Shrink(0)
					ui.Text(c, a.updateDownloadErr).FontSize(11).LineHeight(1.35).TextColor(p.danger).Grow(1)
				})
			}
			if info.Body != "" && a.updateDownloaded == "" {
				notes := cleanReleaseExcerpt(info.Body, 3)
				if notes != "" {
					ui.Text(c, notes).FontSize(11.5).LineHeight(1.55).TextColor(p.muted).MaxLines(4)
				}
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				link := ui.Text(c, T("查看完整更新内容")).FontSize(11).FontWeight(540).TextColor(p.accent).
					Cursor(ui.CursorPointer).OnClick(func() { _ = mygo.Shell.OpenExternal(info.URL) })
				_ = link
				ui.Spacer(c)
				ghost := ui.Text(c, T("查看更新日志")).FontSize(11).TextColor(p.muted).
					Cursor(ui.CursorPointer).OnClick(openUpdates)
				_ = ghost
			})
		})
		return
	}
	if a.updateErr != "" {
		card := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Padding(10, 13, 10, 13).
			Radius(13).Background(p.sidebarSolid).Border(1, p.hairline)
		card.Children(func() {
			ui.Icon(c, iconAlert).Size(13, 13).TextColor(p.warn).Shrink(0)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, T("检查更新失败")).FontSize(12).FontWeight(560).TextColor(p.text)
				ui.Text(c, a.updateErr).FontSize(10.5).TextColor(p.muted).MaxLines(1)
			})
			softButton(c, p, T("重试"), false, func() { a.checkUpdates(true) })
		})
		return
	}
	if a.updateCurrent {
		card := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Padding(10, 13, 10, 13).
			Radius(13).Background(p.sidebarSolid).Border(1, p.hairline)
		card.Children(func() {
			ui.Icon(c, iconCheck).Size(13, 13).TextColor(p.ok).Shrink(0)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, T("当前已是最新版本")).FontSize(12).FontWeight(560).TextColor(p.text)
				if !a.updateCheckedAt.IsZero() {
					ui.Text(c, T("上次检查：")+a.updateCheckedAt.Local().Format("15:04")).FontSize(10.5).TextColor(p.faint)
				}
			})
			softButton(c, p, T("再次检查"), false, func() { a.checkUpdates(true) })
		})
	}
}

// cleanReleaseExcerpt turns a GitHub release body into a compact preview:
// strips markdown headings/bullets clutter and keeps the leading lines.
func cleanReleaseExcerpt(body string, maxLines int) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var out []string
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "---") || strings.HasPrefix(t, "**") && strings.HasSuffix(t, "**") {
			continue
		}
		t = strings.TrimSpace(strings.TrimPrefix(t, "- "))
		t = strings.TrimSpace(strings.TrimPrefix(t, "* "))
		if t != "" {
			out = append(out, t)
		}
		if len(out) >= maxLines {
			break
		}
	}
	return strings.Join(out, "\n")
}

// updateModalBanner renders a compact upgrade banner at the top of the
// changelog sheet when a newer release is available.
func (a *App) updateModalBanner(c *ui.Context, p palette) {
	if a.updateRelease == nil && a.updateChecking {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(0, 28, 10, 28).Children(func() {
			spinner(c, p, 12)
			ui.Text(c, T("正在检查更新…")).FontSize(11.5).TextColor(p.muted)
		})
		return
	}
	if a.updateRelease == nil {
		return
	}
	info := a.updateRelease
	row := ui.Row(c).Key("upd-modal-banner").FillWidth().AlignItems(ui.Center).Gap(9).
		Margin(0, 28, 12, 28).Padding(9, 12, 9, 12).Radius(12).
		Background(p.accent.Alpha(0.09)).Border(1, p.accent.Alpha(0.24))
	row.Children(func() {
		ui.Icon(c, iconSpark).Size(14, 14).TextColor(p.accent).Shrink(0)
		ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
			ui.Text(c, fmt.Sprintf(T("发现新版本 v%s"), info.Version)).FontSize(12.5).FontWeight(620).TextColor(p.text).MaxLines(1)
			ui.Text(c, T("当前版本 v")+Version+T("，可下载最新安装包")).FontSize(10.5).TextColor(p.muted).MaxLines(1)
		})
		softButton(c, p, T("下载更新"), true, func() {
			if !a.updateDownloading {
				a.downloadUpdate()
			}
		})
	})
}

var _ = model.Settings{}
