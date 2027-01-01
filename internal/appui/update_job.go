package appui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const updateNotificationID = "deepmac-update-ready"

// updateJobSnapshot is the immutable state handed from the background update
// goroutine to the UI thread.
type updateJobSnapshot struct {
	status   string // download, install, ready, error
	progress float64
	done     int64
	total    int64
	speed    float64
	err      string
	dest     string
	backup   string
	version  string
}

// updateJob is the shared state of one background update attempt. The
// download and installation run on a goroutine; the UI can be hidden and
// reopened at any time without interrupting the job.
type updateJob struct {
	mu       sync.Mutex
	info     *updateInfo
	asset    *updateAsset
	status   string
	progress float64
	done     int64
	total    int64
	speed    float64
	err      string
	dest     string
	backup   string
	cancel   context.CancelFunc
}

func newUpdateJob(info *updateInfo, asset *updateAsset) *updateJob {
	total := int64(0)
	if asset != nil {
		total = asset.Size
	}
	return &updateJob{info: info, asset: asset, status: "download", total: total}
}

func (j *updateJob) setCancel(cancel context.CancelFunc) {
	j.mu.Lock()
	j.cancel = cancel
	j.mu.Unlock()
}

func (j *updateJob) cancelJob() {
	j.mu.Lock()
	cancel := j.cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (j *updateJob) snapshot() updateJobSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := updateJobSnapshot{
		status:   j.status,
		progress: j.progress,
		done:     j.done,
		total:    j.total,
		speed:    j.speed,
		err:      j.err,
		dest:     j.dest,
		backup:   j.backup,
	}
	if j.info != nil {
		s.version = j.info.Version
	}
	return s
}

func (j *updateJob) setProgress(p updateProgress) {
	j.mu.Lock()
	j.status = "download"
	j.progress = p.Progress
	j.done = p.Done
	if p.Total > 0 {
		j.total = p.Total
	}
	j.speed = p.Speed
	j.err = ""
	j.mu.Unlock()
}

func (j *updateJob) setStage(stage string) {
	j.mu.Lock()
	j.status = stage
	if stage == "install" {
		j.progress = 1
		j.speed = 0
	}
	j.mu.Unlock()
}

func (j *updateJob) setReady(dest, backup string) {
	j.mu.Lock()
	j.status = "ready"
	j.progress = 1
	if j.total > 0 {
		j.done = j.total
	}
	j.speed = 0
	j.err = ""
	j.dest = dest
	j.backup = backup
	j.mu.Unlock()
}

func (j *updateJob) setError(err error) {
	j.mu.Lock()
	j.status = "error"
	j.speed = 0
	if err != nil {
		j.err = err.Error()
	} else {
		j.err = ""
	}
	j.mu.Unlock()
}

// cancelUpdateDownload stops the active download job. The job goroutine
// reports the canceled state back to the UI thread, returning the update card
// to its normal "立即更新" state so the user can retry later.
func (a *App) cancelUpdateDownload() {
	if a.updateJob == nil || a.updateReady {
		return
	}
	a.updateJob.cancelJob()
	a.showToast(T("正在取消更新…"))
}

// startBackgroundUpdate begins downloading/installing an update only when
// the user explicitly asks for it. It returns immediately; progress is
// reflected through the update card and modal, and the job keeps running if
// the modal or the main window is closed.
func (a *App) startBackgroundUpdate() {
	if a.updateRelease == nil || a.updateApplying || a.updateReady {
		return
	}
	info := a.updateRelease
	asset := info.preferredUpdateAsset()
	if asset == nil || strings.TrimSpace(asset.URL) == "" {
		_ = mygo.Shell.OpenExternal(info.URL)
		return
	}
	if !a.updateDownloadInFlight.CompareAndSwap(false, true) {
		return
	}
	job := newUpdateJob(info, asset)
	ctx, cancel := context.WithCancel(context.Background())
	job.setCancel(cancel)
	a.updateJob = job
	a.updateApplying = true
	a.updateReady = false
	a.updateRestarting = false
	a.updateStage = "download"
	a.updateDownloadErr = ""
	a.updateDownloadProgress = 0
	a.updateDownloadSpeed = 0
	a.updateDownloadedBytes = 0
	a.updateTotalBytes = asset.Size
	a.showToast(T("已开始后台下载更新，可继续使用或关闭窗口"))
	a.redraw()
	go a.runUpdateJob(ctx, job)
}

func (a *App) runUpdateJob(ctx context.Context, job *updateJob) {
	tmpDir, err := os.MkdirTemp("", "deepmac-update-*")
	if err != nil {
		job.setError(err)
		a.postUpdateSnapshot(job, true)
		return
	}
	defer os.RemoveAll(tmpDir)
	path, err := downloadUpdatePackageContext(ctx, job.info, job.asset, tmpDir, func(p updateProgress) {
		job.setProgress(p)
		a.postUpdateSnapshot(job, false)
	})
	if err != nil {
		if ctx.Err() != nil {
			// A real quit drops this update silently; a canceled quit shows
			// the canceled state so the user can simply retry.
			job.setError(errors.New(T("下载已取消")))
			a.postUpdateSnapshot(job, true)
			return
		}
		job.setError(err)
		a.postUpdateSnapshot(job, true)
		return
	}
	if ctx.Err() != nil {
		job.setError(errors.New(T("下载已取消")))
		a.postUpdateSnapshot(job, true)
		return
	}
	job.setStage("install")
	a.postUpdateSnapshot(job, true)
	dest, backup, ierr := installUpdateFromDMG(path)
	if ierr != nil {
		job.setError(ierr)
		a.postUpdateSnapshot(job, true)
		return
	}
	job.setReady(dest, backup)
	a.postUpdateSnapshot(job, true)
}

// applyUpdateSnapshot copies a job snapshot into the UI-thread fields the
// view renders from.
func (a *App) applyUpdateSnapshot(s updateJobSnapshot) {
	switch s.status {
	case "download":
		a.updateApplying = true
		a.updateReady = false
		a.updateStage = "download"
		a.updateDownloadProgress = s.progress
		a.updateDownloadSpeed = s.speed
		a.updateDownloadedBytes = s.done
		if s.total > 0 {
			a.updateTotalBytes = s.total
		}
		a.updateDownloadErr = ""
	case "install":
		a.updateApplying = true
		a.updateReady = false
		a.updateStage = "install"
		a.updateDownloadProgress = 1
		a.updateDownloadSpeed = 0
		a.updateDownloadErr = ""
	case "ready":
		a.updateApplying = false
		a.updateReady = true
		a.updateRestarting = false
		a.updateStage = "ready"
		a.updateDownloadProgress = 1
		a.updateDownloadSpeed = 0
		if s.total > 0 {
			a.updateDownloadedBytes = s.total
			a.updateTotalBytes = s.total
		}
		a.updateDownloadErr = ""
	case "error":
		a.updateApplying = false
		a.updateReady = false
		a.updateRestarting = false
		a.updateStage = ""
		a.updateDownloadProgress = 0
		a.updateDownloadSpeed = 0
		if s.err == T("下载已取消") {
			a.updateDownloadErr = ""
		} else {
			a.updateDownloadErr = s.err
		}
	}
}

// updateUIVisible reports whether the window currently shows any update
// progress UI (About card, update sheet or changelog banner). It must run on
// the UI thread.
func (a *App) updateUIVisible() bool {
	return a.updateNotesOpen || a.settingsOpen || a.updatesOpen
}

// postUpdateSnapshot pushes the job state to the UI thread. When the user is
// busy elsewhere (chat page, window hidden) progress snapshots update the
// state without scheduling any redraw, so a silent background download costs
// nothing; the update UI re-syncs from the job when it is opened again.
func (a *App) postUpdateSnapshot(job *updateJob, terminal bool) {
	snap := job.snapshot()
	mygo.RunOnMain(func() {
		w := a.win
		if w == nil || w.IsDestroyed() {
			return
		}
		a.applyUpdateSnapshot(snap)
		if !terminal {
			if a.winVisible.Load() && a.updateUIVisible() {
				w.Invalidate()
			}
			return
		}
		a.updateDownloadInFlight.Store(false)
		switch snap.status {
		case "ready":
			if w.IsVisible() {
				a.showToastFor(fmt.Sprintf(T("更新已就绪 v%s，可在「设置 → 关于」中立即重启"), snap.version), 6*time.Second)
				if !mygo.App.IsActive() {
					a.notifyUpdateReady(snap.version)
				}
			} else {
				a.notifyUpdateReady(snap.version)
			}
		case "error":
			if w.IsVisible() && snap.err != "" {
				if snap.err == T("下载已取消") {
					a.showToast(T("已取消更新"))
				} else {
					a.showToast(T("更新失败：") + snap.err)
				}
			}
		}
	})
}

func (a *App) syncUpdateUIFromJob() {
	if a.updateJob == nil {
		return
	}
	a.applyUpdateSnapshot(a.updateJob.snapshot())
}

func (a *App) notifyUpdateReady(version string) {
	go func() {
		n := mygo.NewNotification(mygo.NotificationOptions{
			ID:    updateNotificationID,
			Title: T("更新已就绪"),
			Body:  fmt.Sprintf(T("DeepMac v%s 已下载并安装，点击重启完成更新。"), version),
		})
		_ = n.Show()
	}()
}

// restartIntoUpdate relaunches the app from the already installed bundle. The
// old bundle stays as a backup until the new process opens, then the detached
// helper removes it.
func (a *App) restartIntoUpdate() {
	if a.updateRestarting || a.updateJob == nil {
		return
	}
	snap := a.updateJob.snapshot()
	if snap.status != "ready" || snap.dest == "" {
		return
	}
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	a.updateRestarting = true
	a.updateApplying = true
	a.updateReady = false
	a.updateStage = "restart"
	a.updateDownloadErr = ""
	a.redraw()
	go func() {
		time.Sleep(360 * time.Millisecond)
		if err := launchAfterQuit(snap.dest, snap.backup); err != nil {
			w.Update(func() {
				a.updateRestarting = false
				a.updateApplying = false
				a.updateReady = true
				a.updateStage = "ready"
				a.updateDownloadErr = err.Error()
			})
			return
		}
		mygo.RunOnMain(func() {
			mygo.App.Quit()
		})
	}()
}

func (a *App) cancelUpdateJob() {
	if a.updateJob != nil {
		a.updateJob.cancelJob()
	}
}

// setupUpdateWindowHooks wires the background update lifecycle into window
// close, Dock activation, quit and notification click events.
func (a *App) setupUpdateWindowHooks() {
	win := a.win
	if win == nil {
		return
	}
	a.winVisible.Store(true)
	win.OnShow(func() {
		a.winVisible.Store(true)
		a.syncUpdateUIFromJob()
		a.redraw()
	})
	win.OnHide(func() {
		a.winVisible.Store(false)
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.appQuitting {
			return
		}
		// Standard macOS behavior: the red close button (or Cmd+W) only
		// hides the main window and keeps DeepMac running in the Dock. Any
		// background update download continues, and clicking the Dock icon
		// brings the window back with its state intact.
		e.PreventDefault()
		if a.updateApplying || a.updateReady {
			a.updateHiddenByClose = true
		}
		win.Hide()
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		a.appQuitting = true
		a.cancelUpdateJob()
	})
	mygo.App.OnQuitCanceled(func() {
		a.appQuitting = false
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if a.win == nil || a.win.IsDestroyed() {
			return
		}
		if !a.win.IsVisible() {
			a.win.Show()
			a.win.Focus()
			if a.updateHiddenByClose {
				a.updateHiddenByClose = false
				if a.updateRelease != nil && !a.updateNotesOpen {
					a.settingsTab = "about"
					a.openSettings()
					a.openUpdateNotes()
				}
			}
		}
	})
	mygo.App.OnNotificationClick(func(id string) {
		if id != updateNotificationID {
			return
		}
		mygo.RunOnMain(func() {
			if a.win == nil || a.win.IsDestroyed() {
				return
			}
			a.win.Show()
			a.win.Focus()
			a.updateHiddenByClose = false
			a.settingsTab = "about"
			a.openSettings()
			if a.updateRelease != nil {
				a.openUpdateNotes()
			}
		})
	})
}
