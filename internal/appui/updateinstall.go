package appui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// updateCDNPrefixes are mirror/CDN gateways that accelerate GitHub release
// downloads. Every prefix plus the original GitHub URL is probed in parallel
// and the fastest healthy channel wins, so the order here is only a tiebreak.
var updateCDNPrefixes = []string{
	// Preferred proxy the user asked to keep available.
	"https://gh-proxy.org/",
	// Stable GitHub acceleration gateways (including nodes configured from
	// github.akams.cn). They are all probed in parallel at update time, so
	// the list order only breaks ties — the fastest/lowest-latency channel
	// wins automatically.
	"https://gh-proxy.com/",
	"https://cdn.gh-proxy.com/",
	"https://ghproxy.net/",
	"https://ghfast.top/",
	"https://gh.llkk.cc/",
	"https://github.moeyy.xyz/",
	"https://ghproxy.cc/",
	"https://gh.monlor.com/",
	"https://fastgit.cc/",
	"https://ghproxy.icu/",
	"https://gh.dpik.top/",
	"https://gh.acmsz.top/",
	"https://ghm.078465.xyz/",
	"https://cdn.akaere.online/",
	"https://ghgo.de5.net/",
	"https://github.ednovas.xyz/",
	"https://g.blfrp.cn/",
	"https://gh.sixyin.com/",
	"https://free.cn.eu.org/",
	"https://git.669966.xyz/",
	"https://cfgh.ikgy.top/",
	"https://jiashu.1win.eu.org/",
	"https://gh.catmak.name/",
	"https://ghp.keleyaa.com/",
	"https://ghproxy.felicity.land/",
	"https://gitproxy.127731.xyz/",
	"https://ghproxy.monkeyray.net/",
	"https://pull.bhop.si/",
	"https://tvv.tw/",
	"https://gh.07150721.xyz/",
}

// updateAkamsNodeListURL is kept for reference/documentation: the mirror
// hosts above are the working nodes published by github.akams.cn. If that
// page adds new nodes, they can be appended here without touching the
// probing/switching logic.
const updateAkamsNodeListURL = "https://github.akams.cn/"

// acceleratedUpdateURLs returns the ordered download candidates for a release
// asset: CDN-accelerated links first, direct GitHub URL last.
func acceleratedUpdateURLs(original string) []string {
	original = strings.TrimSpace(original)
	if original == "" {
		return nil
	}
	out := make([]string, 0, len(updateCDNPrefixes)+1)
	seen := map[string]bool{}
	for _, prefix := range updateCDNPrefixes {
		u := strings.TrimRight(prefix, "/") + "/" + original
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	if !seen[original] {
		out = append(out, original)
	}
	return out
}

// currentAppBundlePath returns the .app bundle containing the running binary,
// or "" when the binary is not inside a bundle (e.g. `go run`).
func currentAppBundlePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	marker := ".app/Contents/MacOS/"
	if idx := strings.Index(exe, marker); idx >= 0 {
		return exe[:idx+len(".app")]
	}
	return ""
}

// dirWritable reports whether dir accepts new files, so an update can be
// installed there (the bundle may be running from a read-only mounted dmg).
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".deepmac-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// updateInstallDestination decides which DeepMac.app to replace. When running
// from a writable installed bundle we update that bundle in place; otherwise
// (read-only volume, Translocation, `go run`) we fall back to /Applications
// (or ~/Applications) so the relaunched app is the new version.
func updateInstallDestination() (string, error) {
	if p := currentAppBundlePath(); p != "" && dirWritable(filepath.Dir(p)) {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	candidates := []string{"/Applications", filepath.Join(home, "Applications")}
	for _, dir := range candidates {
		st, err := os.Stat(dir)
		if err != nil || !st.IsDir() {
			continue
		}
		if !dirWritable(dir) {
			continue
		}
		return filepath.Join(dir, "DeepMac.app"), nil
	}
	return "", errors.New(T("找不到可写入的应用程序目录，请手动安装更新"))
}

// installUpdateFromDMG mounts the downloaded dmg, replaces the destination
// app bundle atomically (keeping the old bundle as a backup until the new
// instance launches) and detaches the image. It returns the installed bundle
// path and the backup path to clean up after relaunch.
func installUpdateFromDMG(dmgPath string) (dest string, backup string, err error) {
	if _, statErr := os.Stat(dmgPath); statErr != nil {
		return "", "", statErr
	}
	dest, err = updateInstallDestination()
	if err != nil {
		return "", "", err
	}
	mountDir, err := os.MkdirTemp("", "deepmac-update-mount-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(mountDir)

	attach := exec.Command("/usr/bin/hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mountDir, dmgPath)
	if out, aerr := attach.CombinedOutput(); aerr != nil {
		return "", "", fmt.Errorf("%s: %s", T("无法挂载更新安装包"), strings.TrimSpace(string(out)))
	}
	defer func() {
		_ = exec.Command("/usr/bin/hdiutil", "detach", mountDir, "-force").Run()
	}()

	srcApp := filepath.Join(mountDir, "DeepMac.app")
	if st, statErr := os.Stat(srcApp); statErr != nil || !st.IsDir() {
		return "", "", errors.New(T("更新安装包内容无效"))
	}

	tmpDest := dest + ".updating"
	backup = dest + fmt.Sprintf(".old-%d", time.Now().Unix())
	_ = os.RemoveAll(tmpDest)
	_ = os.RemoveAll(backup)

	ditto := exec.Command("/usr/bin/ditto", srcApp, tmpDest)
	if out, derr := ditto.CombinedOutput(); derr != nil {
		_ = os.RemoveAll(tmpDest)
		return "", "", fmt.Errorf("%s: %s", T("解压更新失败"), strings.TrimSpace(string(out)))
	}
	// Verify the staged bundle before touching the installed copy.
	verify := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", tmpDest)
	if out, verr := verify.CombinedOutput(); verr != nil {
		_ = os.RemoveAll(tmpDest)
		return "", "", fmt.Errorf("%s: %s", T("更新包签名校验失败"), strings.TrimSpace(string(out)))
	}
	if _, statErr := os.Stat(filepath.Join(tmpDest, "Contents", "MacOS", "deepmac")); statErr != nil {
		_ = os.RemoveAll(tmpDest)
		return "", "", errors.New(T("更新包缺少可执行文件"))
	}

	hadOld := false
	if _, statErr := os.Stat(dest); statErr == nil {
		if rerr := os.Rename(dest, backup); rerr != nil {
			_ = os.RemoveAll(tmpDest)
			return "", "", fmt.Errorf("%s: %v", T("替换旧版本失败"), rerr)
		}
		hadOld = true
	}
	if rerr := os.Rename(tmpDest, dest); rerr != nil {
		if hadOld {
			_ = os.Rename(backup, dest)
		}
		_ = os.RemoveAll(tmpDest)
		return "", "", fmt.Errorf("%s: %v", T("安装更新失败"), rerr)
	}
	if !hadOld {
		backup = ""
	}
	return dest, backup, nil
}

// launchAfterQuit starts a detached helper that waits for this process to exit,
// opens the freshly installed app and then removes the backup bundle.
func launchAfterQuit(dest, backup string) error {
	openAndClean := fmt.Sprintf(`/usr/bin/open %q; /bin/rm -rf %q`, dest, backup)
	if backup == "" {
		openAndClean = fmt.Sprintf(`/usr/bin/open %q`, dest)
	}
	script := fmt.Sprintf(`while kill -0 %d 2>/dev/null; do sleep 0.08; done; %s`, os.Getpid(), openAndClean)
	cmd := exec.Command("/bin/sh", "-c", script)
	if devnull, derr := os.OpenFile(os.DevNull, os.O_RDWR, 0); derr == nil {
		cmd.Stdin = devnull
		cmd.Stdout = devnull
		cmd.Stderr = devnull
		defer devnull.Close()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return nil
}

// cleanupStaleUpdateFiles removes download staging folders left behind by an
// interrupted or crashed update. Folders touched within minAge are kept so a
// concurrently running second instance's active download is never disturbed.
func cleanupStaleUpdateFiles(tmpRoot string, minAge time.Duration) {
	entries, err := os.ReadDir(tmpRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "deepmac-update-") {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		if minAge > 0 && time.Since(info.ModTime()) < minAge {
			continue
		}
		_ = os.RemoveAll(filepath.Join(tmpRoot, name))
	}
}

// cleanupOldAppBundles removes staged or backup app bundles beside dest that
// earlier updates left behind. The running bundle itself is never touched.
func cleanupOldAppBundles(dest string) {
	if strings.TrimSpace(dest) == "" {
		return
	}
	dir, base := filepath.Dir(dest), filepath.Base(dest)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if name == base+".updating" || strings.HasPrefix(name, base+".old-") {
			_ = os.RemoveAll(filepath.Join(dir, name))
		}
	}
}

// cleanupUpdateArtifacts sweeps stale update downloads and backup bundles on
// startup so finished or interrupted updates never leave installers around.
func (a *App) cleanupUpdateArtifacts() {
	cleanupStaleUpdateFiles(os.TempDir(), 30*time.Minute)
	if dest := currentAppBundlePath(); dest != "" {
		cleanupOldAppBundles(dest)
	}
}
