package appui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

	"deepmac/internal/i18n"
	"deepmac/internal/model"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const updateRepoURL = "https://github.com/shaoao/deepseek-desk"
const updateReleasesAPI = "https://api.github.com/repos/shaoao/deepseek-desk/releases/latest"
const updateReleasesListAPI = "https://api.github.com/repos/shaoao/deepseek-desk/releases?per_page=30"
const updateReleasesPage = "https://github.com/shaoao/deepseek-desk/releases/latest"

// These URLs are variables so tests can point the checker at a local server.
var (
	updateAPIURL     = updateReleasesAPI
	updateListAPIURL = updateReleasesListAPI
	updatePageURL    = updateReleasesPage
)

// publishedNote renders the release date suffix: "2026-01-02 发布" in Chinese,
// "Published 2026-01-02" in English.
func publishedNote(t time.Time) string {
	date := t.Local().Format("2006-01-02")
	if i18n.English() {
		return T("发布") + " " + date
	}
	return date + " " + T("发布")
}

type updateAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type updateInfo struct {
	Version     string
	Tag         string        `json:"tag_name"`
	Name        string        `json:"name"`
	URL         string        `json:"html_url"`
	Body        string        `json:"body"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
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

// githubGet fetches a GitHub URL with the updater's headers.
func githubGet(url string, timeout time.Duration) ([]byte, http.Header, int, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, 0, errors.New(T("无法连接更新服务，请检查网络后重试"))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, resp.Header, resp.StatusCode, errors.New(T("GitHub 接口暂时不可用，请稍后重试"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.Header, resp.StatusCode, fmt.Errorf(T("检查更新失败（HTTP %d）"), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.Header, resp.StatusCode, err
	}
	return body, resp.Header, resp.StatusCode, nil
}

// fetchReleaseList reads recent releases and picks the highest version, so a
// release published out of order (or a draft left behind) can never hide the
// real newest version.
func fetchReleaseList() (*updateInfo, error) {
	body, _, _, err := githubGet(updateListAPIURL, 8*time.Second)
	if err != nil {
		return nil, err
	}
	var list []updateInfo
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	var best *updateInfo
	for i := range list {
		info := &list[i]
		if info.Draft || info.Prerelease {
			continue
		}
		info.Version = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(info.Tag), "v"), "V")
		if strings.TrimSpace(info.Tag) == "" || parseVersion(info.Version) == nil {
			continue
		}
		hasDMG := false
		for _, as := range info.Assets {
			if strings.HasSuffix(strings.ToLower(as.Name), ".dmg") && strings.TrimSpace(as.URL) != "" {
				hasDMG = true
				break
			}
		}
		if !hasDMG {
			continue
		}
		if best == nil || compareVersions(info.Version, best.Version) > 0 {
			best = info
		}
	}
	if best == nil {
		return nil, errors.New(T("暂未找到可用的发布版本"))
	}
	return best, nil
}

func fetchLatestReleaseAPI() (*updateInfo, error) {
	body, _, _, err := githubGet(updateAPIURL, 8*time.Second)
	if err != nil {
		return nil, err
	}
	return parseUpdateRelease(body)
}

// fetchLatestReleaseRedirect is the last-resort check used when the GitHub
// API is rate-limited or blocked: github.com/releases/latest redirects to
// /releases/tag/vX.Y.Z, and our release assets follow a fixed name pattern.
func fetchLatestReleaseRedirect() (*updateInfo, error) {
	req, err := http.NewRequest(http.MethodGet, updatePageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New(T("无法连接更新服务，请检查网络后重试"))
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return nil, fmt.Errorf(T("检查更新失败（HTTP %d）"), resp.StatusCode)
	}
	i := strings.LastIndex(loc, "/tag/")
	if i < 0 {
		return nil, errors.New(T("暂未找到可用的发布版本"))
	}
	tag := strings.Trim(strings.TrimSpace(loc[i+len("/tag/"):]), "/")
	if q := strings.IndexAny(tag, "?#"); q >= 0 {
		tag = tag[:q]
	}
	ver := strings.TrimPrefix(strings.TrimPrefix(tag, "v"), "V")
	if strings.TrimSpace(tag) == "" || parseVersion(ver) == nil {
		return nil, errors.New(T("暂未找到可用的发布版本"))
	}
	assetName := fmt.Sprintf("DeepMac-%s-%s.dmg", ver, runtime.GOARCH)
	return &updateInfo{
		Version: ver,
		Tag:     "v" + ver,
		Name:    "DeepMac " + ver,
		URL:     updateRepoURL + "/releases/tag/v" + ver,
		Assets: []updateAsset{{
			Name: assetName,
			URL:  fmt.Sprintf("%s/releases/download/v%s/%s", updateRepoURL, ver, assetName),
		}},
	}, nil
}

// fetchLatestRelease checks the release list first, then the latest-release
// endpoint, then the releases page redirect, so one blocked or stale API
// response does not masquerade as "already up to date".
func fetchLatestRelease() (*updateInfo, error) {
	var firstErr error
	if info, err := fetchReleaseList(); err == nil {
		return info, nil
	} else {
		firstErr = err
	}
	if info, err := fetchLatestReleaseAPI(); err == nil {
		return info, nil
	}
	if info, err := fetchLatestReleaseRedirect(); err == nil {
		return info, nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, errors.New(T("检查更新失败，请稍后重试"))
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
	if a.updateApplying {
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
					// Show the full release notes right away so the user can
					// review what changed and then choose 更新并重启.
					a.updateNotesOpen = true
					a.updateNotesScroll = ui.ScrollState{}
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

// openUpdateNotes opens the release-notes sheet where the user can review
// the new version before choosing to update and restart.
func (a *App) openUpdateNotes() {
	if a.updateRelease == nil {
		return
	}
	a.updateNotesOpen = true
	a.updateNotesScroll = ui.ScrollState{}
	a.redraw()
}

func (a *App) closeUpdateNotes() {
	if a.updateApplying {
		return
	}
	a.updateNotesOpen = false
	a.redraw()
}

// updateStageLabel returns the current progress line for the apply flow.
func (a *App) updateStageLabel() string {
	switch a.updateStage {
	case "download":
		return T("正在通过加速通道下载更新…")
	case "install":
		return T("正在安装更新…")
	case "restart":
		return T("即将重启并启用新版本…")
	default:
		return T("准备更新…")
	}
}

// applyUpdateAndRestart is the one-click update path: download the dmg via a
// CDN-accelerated link, verify and swap the app bundle, then relaunch after
// the current process exits so the user lands directly on the new version.
func (a *App) applyUpdateAndRestart() {
	if a.updateApplying {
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
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	if !a.updateDownloadInFlight.CompareAndSwap(false, true) {
		return
	}
	w.Update(func() {
		a.updateApplying = true
		a.updateDownloading = true
		a.updateStage = "download"
		a.updateDownloadErr = ""
		a.updateDownloadProgress = 0
		a.updateNotesOpen = true
		a.redraw()
	})
	go func() {
		tmpDir, derr := os.MkdirTemp("", "deepmac-update-*")
		if derr != nil {
			w.Update(func() {
				a.updateDownloadInFlight.Store(false)
				a.updateApplying = false
				a.updateDownloading = false
				a.updateStage = ""
				a.updateDownloadErr = derr.Error()
				a.redraw()
			})
			return
		}
		defer os.RemoveAll(tmpDir)
		path, err := downloadUpdatePackage(info, asset, tmpDir, func(progress float64) {
			w.Update(func() {
				a.updateDownloadProgress = progress
				a.redraw()
			})
		})
		if err != nil {
			w.Update(func() {
				a.updateDownloadInFlight.Store(false)
				a.updateApplying = false
				a.updateDownloading = false
				a.updateStage = ""
				a.updateDownloadProgress = 0
				a.updateDownloadErr = err.Error()
				a.redraw()
			})
			return
		}
		w.Update(func() {
			a.updateDownloadProgress = 1
			a.updateStage = "install"
			a.redraw()
		})
		dest, backup, ierr := installUpdateFromDMG(path)
		if ierr != nil {
			w.Update(func() {
				a.updateDownloadInFlight.Store(false)
				a.updateApplying = false
				a.updateDownloading = false
				a.updateStage = ""
				a.updateDownloadErr = ierr.Error()
				a.redraw()
			})
			return
		}
		w.Update(func() {
			a.updateStage = "restart"
			a.updateDownloadErr = ""
			a.redraw()
		})
		if lerr := launchAfterQuit(dest, backup); lerr != nil {
			w.Update(func() {
				a.updateDownloadInFlight.Store(false)
				a.updateApplying = false
				a.updateDownloading = false
				a.updateStage = ""
				a.updateDownloadErr = lerr.Error()
				a.redraw()
			})
			return
		}
		// Give the main loop a beat to paint the "即将重启" state, then quit;
		// the detached helper opens the newly installed bundle as we exit.
		time.Sleep(360 * time.Millisecond)
		mygo.RunOnMain(func() {
			a.updateDownloadInFlight.Store(false)
			mygo.App.Quit()
		})
	}()
}

// verifyUpdatePackage checks a downloaded dmg before installing it: the
// size matches the release asset, the file ends with the UDIF "koly" trailer,
// and its SHA-256 matches the digest GitHub publishes when available. A
// mirror serving an error page or a truncated file fails here so the next
// candidate is tried.
func verifyUpdatePackage(path string, asset *updateAsset) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() < 512 {
		return errors.New(T("下载文件损坏，请重试"))
	}
	if asset != nil && asset.Size > 0 && st.Size() != asset.Size {
		return errors.New(T("下载不完整，请重试"))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	// UDIF images end with a 512-byte trailer whose first four bytes are
	// "koly".
	var tail [4]byte
	if _, err := f.ReadAt(tail[:], st.Size()-512); err != nil || string(tail[:]) != "koly" {
		return errors.New(T("下载文件损坏，请重试"))
	}
	if asset != nil {
		digest := strings.ToLower(strings.TrimSpace(asset.Digest))
		if strings.HasPrefix(digest, "sha256:") {
			want := strings.TrimPrefix(digest, "sha256:")
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return err
			}
			h := sha256.New()
			if _, err := io.Copy(h, f); err != nil {
				return err
			}
			if hex.EncodeToString(h.Sum(nil)) != want {
				return errors.New(T("更新包校验失败，请重试"))
			}
		}
	}
	return nil
}

// downloadUpdatePackage downloads the release dmg into dir, trying the
// CDN-accelerated URLs first and falling back to GitHub direct.
func downloadUpdatePackage(info *updateInfo, asset *updateAsset, dir string, onProgress func(float64)) (string, error) {
	name := filepath.Base(strings.TrimSpace(asset.Name))
	if !strings.HasSuffix(strings.ToLower(name), ".dmg") || name == "." || name == "" || strings.ContainsAny(name, `/\`) {
		name = fmt.Sprintf("DeepMac-%s-%s.dmg", info.Version, runtime.GOARCH)
	}
	finalPath := filepath.Join(dir, name)
	var lastErr error
	for _, candidate := range acceleratedUpdateURLs(asset.URL) {
		_ = os.Remove(finalPath)
		_ = os.Remove(finalPath + ".part")
		if onProgress != nil {
			onProgress(0)
		}
		if err := downloadUpdateURL(candidate, finalPath, asset.Size, onProgress); err == nil {
			if verr := verifyUpdatePackage(finalPath, asset); verr == nil {
				return finalPath, nil
			} else {
				lastErr = verr
			}
		} else {
			lastErr = err
		}
	}
	_ = os.Remove(finalPath)
	_ = os.Remove(finalPath + ".part")
	if lastErr == nil {
		lastErr = errors.New(T("下载失败，请检查网络后重试"))
	}
	return "", lastErr
}

// updateDownloadStall is how long a download may go without receiving any
// bytes before it is aborted and the next mirror is tried.
const updateDownloadStall = 20 * time.Second

func downloadUpdateURL(url, finalPath string, fallbackSize int64, onProgress func(float64)) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 15 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
	}
	defer transport.CloseIdleConnections()
	// Slow mirrors are fine as long as data keeps flowing from the network;
	// only a stall aborts the attempt. The overall cap stops runaway reads.
	client := &http.Client{Timeout: 30 * time.Minute, Transport: transport}
	stall := time.AfterFunc(updateDownloadStall, cancel)
	defer stall.Stop()
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return errors.New(T("下载超时，请稍后重试"))
		}
		return errors.New(T("下载失败，请检查网络后重试"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(T("下载失败（HTTP %d）"), resp.StatusCode)
	}
	tmpPath := finalPath + ".part"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	if total <= 0 {
		total = fallbackSize
	}
	buf := make([]byte, 64*1024)
	var done int64
	last := time.Now()
	stall.Reset(updateDownloadStall)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(updateDownloadStall)
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmpPath)
				return werr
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
			if ctx.Err() != nil {
				return errors.New(T("下载超时，请稍后重试"))
			}
			return errors.New(T("下载中断，请稍后重试"))
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if total > 0 && done < total {
		os.Remove(tmpPath)
		return errors.New(T("下载不完整，请重试"))
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if onProgress != nil {
		onProgress(1)
	}
	return nil
}

// checkUpdateButton renders the compact 检查更新 / 查看更新 button pair used in
// the About hero.
func (a *App) checkUpdateButton(c *ui.Context, p palette) {
	btn := ui.Row(c).Height(28).Padding(0, 12).Radius(14).AlignItems(ui.Center).Gap(5).
		Cursor(ui.CursorPointer).Label(T("检查更新")).OnClick(func() {
		if a.updateRelease != nil {
			a.openUpdateNotes()
			return
		}
		if !a.updateChecking && !a.updateApplying {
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
		appIcon(c, iconRefresh, 11, p.accentInk)
		label := T("检查更新")
		if a.updateRelease != nil {
			label = T("查看更新")
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.accentInk)
	})
}

// updateProgressBlock draws the shared download/install progress row.
func (a *App) updateProgressBlock(c *ui.Context, p palette) {
	if !a.updateApplying {
		return
	}
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			if a.updateStage == "install" || a.updateStage == "restart" {
				spinner(c, p, 11)
			}
			ui.Text(c, a.updateStageLabel()).FontSize(11.5).TextColor(p.muted).Grow(1)
			if a.updateStage == "download" && a.updateDownloadProgress > 0 {
				ui.Text(c, fmt.Sprintf("%d%%", int(clamp01(float32(a.updateDownloadProgress))*100))).
					FontSize(11).FontWeight(620).TextColor(p.accent)
			}
		})
		if a.updateStage == "download" {
			prog := clamp01(float32(a.updateDownloadProgress))
			track := ui.Box(c).FillWidth().Height(4).Radius(2).Background(p.accent.Alpha(0.15))
			track.Children(func() {
				ui.Box(c).Height(4).Radius(2).Background(p.accent).WidthPercent(prog * 100)
			})
		}
	})
}

// updateStatusCard is the calm update panel under the About hero: idle /
// checking / up-to-date / error / new-version with review + one-click update.
func (a *App) updateStatusCard(c *ui.Context, p palette, openUpdates func()) {
	if a.updateChecking {
		card := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(10, 13, 10, 13).
			Radius(13).Background(p.sidebarSolid)
		if p.paper {
			handOutline(card, p, 13, 0x59A1, handLineNormal)
		} else {
			card.Border(1, p.hairline)
		}
		card.Children(func() {
			spinner(c, p, 14)
			ui.Text(c, T("正在检查更新…")).FontSize(12).TextColor(p.muted).Grow(1)
		})
		return
	}
	if a.updateRelease != nil {
		info := a.updateRelease
		card := ui.Column(c).Key("update-available").FillWidth().Padding(12, 14, 12, 14).Radius(15).
			Background(p.accent.Alpha(0.07)).Gap(9)
		if p.paper {
			handOutline(card, p, 15, 0x59A2, handLineAccent)
		} else {
			card.Border(1, p.accent.Alpha(0.24))
		}
		card.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				tile := ui.Box(c).Size(32, 32).Radius(9).Center().Background(p.accent).Shrink(0)
				tile.Children(func() { appIcon(c, iconSpark, 16, p.accentInk) })
				ui.Column(c).Grow(1).Gap(2).Clip().Children(func() {
					ui.Text(c, fmt.Sprintf(T("发现新版本 v%s"), info.Version)).FontSize(13).FontWeight(650).TextColor(p.text).MaxLines(1)
					sub := T("当前版本 v") + Version
					if !info.PublishedAt.IsZero() {
						sub += " · " + publishedNote(info.PublishedAt)
					}
					ui.Text(c, sub).FontSize(10.5).TextColor(p.muted).MaxLines(1)
				})
				if !a.updateApplying {
					softButton(c, p, T("查看更新内容"), false, func() { a.openUpdateNotes() })
				}
			})
			if a.updateApplying {
				a.updateProgressBlock(c, p)
			} else {
				if info.Body != "" {
					notes := cleanReleaseExcerpt(info.Body, 3)
					if notes != "" {
						ui.Text(c, notes).FontSize(11.5).LineHeight(1.55).TextColor(p.muted).MaxLines(4)
					}
				}
				if a.updateDownloadErr != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
						appIcon(c, iconAlert, 11, p.danger).Shrink(0)
						ui.Text(c, a.updateDownloadErr).FontSize(11).LineHeight(1.35).TextColor(p.danger).Grow(1)
					})
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					updBtn := ui.Row(c).Height(30).Padding(0, 14).Radius(15).AlignItems(ui.Center).Gap(6).
						Cursor(ui.CursorPointer).Label(T("更新并重启")).OnClick(func() { a.applyUpdateAndRestart() })
					bgT := p.accent
					if updBtn.Hovered() {
						bgT = p.accentHover
					}
					updBtn.Background(updBtn.AnimateColor("updcard-act", bgT, motionHover))
					updBtn.Children(func() {
						appIcon(c, iconDownload, 11, p.accentInk)
						ui.Text(c, T("更新并重启")).FontSize(11.5).FontWeight(620).TextColor(p.accentInk)
					})
					ui.Spacer(c)
					ghost := ui.Text(c, T("查看更新日志")).FontSize(11).TextColor(p.muted).
						Cursor(ui.CursorPointer).OnClick(openUpdates)
					_ = ghost
				})
			}
		})
		return
	}
	if a.updateErr != "" {
		card := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Padding(10, 13, 10, 13).
			Radius(13).Background(p.sidebarSolid)
		if p.paper {
			handOutline(card, p, 13, 0x59A3, handLineNormal)
		} else {
			card.Border(1, p.hairline)
		}
		card.Children(func() {
			appIcon(c, iconAlert, 13, p.warn).Shrink(0)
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
			Radius(13).Background(p.sidebarSolid)
		if p.paper {
			handOutline(card, p, 13, 0x59A5, handLineNormal)
		} else {
			card.Border(1, p.hairline)
		}
		card.Children(func() {
			appIcon(c, iconCheck, 13, p.ok).Shrink(0)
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
		Background(p.accent.Alpha(0.09))
	if p.paper {
		handOutline(row, p, 12, 0x59A4, handLineAccent)
	} else {
		row.Border(1, p.accent.Alpha(0.24))
	}
	row.Children(func() {
		appIcon(c, iconSpark, 14, p.accent).Shrink(0)
		ui.Column(c).Grow(1).Gap(1).Clip().Children(func() {
			ui.Text(c, fmt.Sprintf(T("发现新版本 v%s"), info.Version)).FontSize(12.5).FontWeight(620).TextColor(p.text).MaxLines(1)
			ui.Text(c, T("当前版本 v")+Version+T("，可下载最新安装包")).FontSize(10.5).TextColor(p.muted).MaxLines(1)
		})
		softButton(c, p, T("查看更新"), true, func() {
			a.openUpdateNotes()
		})
	})
}

var _ = model.Settings{}

// updateNotesOverlay is the review-before-update sheet: full release notes
// rendered as calm native typography, with one primary action that downloads
// through the CDN mirror, installs the bundle and relaunches into it.
func (a *App) updateNotesOverlay(c *ui.Context, p palette) {
	if !a.updateNotesOpen || a.updateRelease == nil {
		return
	}
	info := a.updateRelease
	shadowA := float32(0.22)
	if p.dark {
		shadowA = 0.55
	}
	layer := ui.Box(c).Key("update-notes-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0)
	layer.Modal().Center().Background(ui.RGBA(0, 0, 0, p.scrimA)).
		OnClick(func() { a.closeUpdateNotes() })
	layer.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyEscape {
			a.closeUpdateNotes()
			return true
		}
		return false
	})
	layer.Children(func() {
		panel := ui.Column(c).Key("update-notes-panel").Width(560).MaxWidthPercent(92).
			MaxHeightPercent(86).Background(p.surface).Radius(24).
			Shadow(0, 28, 72, 0, ui.RGBA(0, 0, 0, shadowA)).Clip()
		if p.paper {
			handOutline(panel, p, 22, 0x59E, handLineStrong)
		} else {
			panel.Border(1, p.borderStrong)
		}
		panel.OnClick(func() {})
		panel.Children(func() {
			// Hero header.
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(12).Padding(22, 22, 12, 22).Children(func() {
				tile := ui.Box(c).Size(38, 38).Radius(11).Center().Background(p.accent).Shrink(0)
				tile.Children(func() { appIcon(c, iconSpark, 19, p.accentInk) })
				ui.Column(c).Grow(1).Gap(3).Clip().Children(func() {
					ui.Text(c, fmt.Sprintf(T("发现新版本 v%s"), info.Version)).
						FontSize(18).FontWeight(700).LetterSpacing(-0.3).TextColor(p.text).MaxLines(1)
					sub := T("当前版本 v") + Version
					if !info.PublishedAt.IsZero() {
						sub += " · " + publishedNote(info.PublishedAt)
					}
					ui.Text(c, sub).FontSize(11).TextColor(p.muted).MaxLines(1)
				})
				if !a.updateApplying {
					iconButton(c, p, iconX, 28, T("稍后"), func() { a.closeUpdateNotes() })
				}
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)

			// Release notes body, scrolling lazily only when opened.
			ui.Column(c).FillWidth().Grow(1).Padding(14, 22, 8, 22).Children(func() {
				ui.Scroll(c).Key("update-notes-scroll").FillWidth().Grow(1).
					TrackScroll(&a.updateNotesScroll).Children(func() {
					ui.Column(c).FillWidth().Gap(7).Padding(0, 4, 12, 4).Children(func() {
						lines := releaseBodyLines(info.Body)
						if len(lines) == 0 {
							ui.Text(c, T("此版本未附详细更新说明。")).
								FontSize(12).LineHeight(1.6).TextColor(p.muted)
						}
						for _, ln := range lines {
							switch ln.kind {
							case "heading":
								ui.Text(c, ln.text).FontSize(12.5).FontWeight(680).TextColor(p.text).
									Padding(8, 0, 2, 0)
							case "bullet":
								ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(9).Children(func() {
									ui.Box(c).Size(5, 5).Radius(2.5).Background(p.accent).Margin(6, 0, 0, 0)
									ui.Text(c, ln.text).FontSize(12).LineHeight(1.62).TextColor(p.muted).Grow(1)
								})
							default:
								ui.Text(c, ln.text).FontSize(12).LineHeight(1.62).TextColor(p.muted)
							}
						}
					})
				})
			})
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)

			// Footer: progress / error and actions.
			ui.Column(c).FillWidth().Padding(12, 22, 18, 22).Gap(9).Children(func() {
				if a.updateApplying {
					a.updateProgressBlock(c, p)
				}
				if a.updateDownloadErr != "" && !a.updateApplying {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(7).Padding(8, 10, 8, 10).Radius(10).
						Background(p.danger.Alpha(0.08)).Children(func() {
						appIcon(c, iconAlert, 12, p.danger).Shrink(0)
						ui.Text(c, a.updateDownloadErr).FontSize(11).LineHeight(1.4).TextColor(p.danger).Grow(1)
					})
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, T("更新完成后会自动重启并直接进入新版本")).FontSize(10.5).
						TextColor(p.faint).Grow(1).MaxLines(2)
					if !a.updateApplying {
						softButton(c, p, T("稍后"), false, func() { a.closeUpdateNotes() })
						btn := ui.Row(c).Height(32).Padding(0, 15).Radius(16).AlignItems(ui.Center).Gap(6).
							Cursor(ui.CursorPointer).Label(T("更新并重启")).OnClick(func() { a.applyUpdateAndRestart() })
						bgT := p.accent
						if btn.Hovered() {
							bgT = p.accentHover
						}
						btn.Background(btn.AnimateColor("updnotes-go", bgT, motionHover))
						btn.Children(func() {
							appIcon(c, iconDownload, 12, p.accentInk)
							ui.Text(c, T("更新并重启")).FontSize(12).FontWeight(620).TextColor(p.accentInk)
						})
					} else {
						ui.Text(c, a.updateStageLabel()).FontSize(11.5).FontWeight(560).
							TextColor(p.accent).Shrink(0)
					}
				})
			})
		})
	})
}

type releaseLine struct {
	kind string
	text string
}

// releaseBodyLines parses a GitHub release body into simple heading/bullet/
// paragraph lines for native rendering (light markdown cleanup only).
func releaseBodyLines(body string) []releaseLine {
	raw := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	out := make([]releaseLine, 0, len(raw))
	clean := func(s string) string {
		s = strings.ReplaceAll(s, "**", "")
		s = strings.ReplaceAll(s, "__", "")
		s = strings.ReplaceAll(s, "`", "")
		return strings.TrimSpace(s)
	}
	for _, ln := range raw {
		t := strings.TrimSpace(ln)
		if t == "" || t == "---" || t == "***" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			txt := clean(strings.TrimLeft(t, "#"))
			if txt != "" {
				out = append(out, releaseLine{kind: "heading", text: txt})
			}
			continue
		}
		if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
			txt := clean(t[2:])
			if txt != "" {
				out = append(out, releaseLine{kind: "bullet", text: txt})
			}
			continue
		}
		txt := clean(t)
		if txt != "" {
			out = append(out, releaseLine{kind: "text", text: txt})
		}
	}
	return out
}
