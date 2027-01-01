package appui

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestUpdateJobSnapshotTransitions(t *testing.T) {
	a := &App{}
	info := &updateInfo{Version: "9.9.9"}
	asset := &updateAsset{Name: "DeepMac-test.dmg", Size: 1000}
	job := newUpdateJob(info, asset)

	job.setProgress(updateProgress{Progress: 0.4, Done: 400, Total: 1000, Speed: 2048})
	a.applyUpdateSnapshot(job.snapshot())
	if !a.updateApplying || a.updateReady || a.updateStage != "download" {
		t.Fatalf("download state = applying:%v ready:%v stage:%q", a.updateApplying, a.updateReady, a.updateStage)
	}
	if a.updateDownloadProgress != 0.4 || a.updateDownloadedBytes != 400 || a.updateTotalBytes != 1000 || a.updateDownloadSpeed != 2048 {
		t.Fatalf("progress fields = %+v", a)
	}

	job.setStage("install")
	a.applyUpdateSnapshot(job.snapshot())
	if !a.updateApplying || a.updateStage != "install" || a.updateDownloadProgress != 1 {
		t.Fatalf("install state = applying:%v stage:%q progress:%v", a.updateApplying, a.updateStage, a.updateDownloadProgress)
	}

	job.setReady("/Applications/DeepMac.app", "/Applications/DeepMac.app.old-1")
	a.applyUpdateSnapshot(job.snapshot())
	if a.updateApplying || !a.updateReady || a.updateStage != "ready" {
		t.Fatalf("ready state = applying:%v ready:%v stage:%q", a.updateApplying, a.updateReady, a.updateStage)
	}
	if a.updateDownloadProgress != 1 || a.updateDownloadedBytes != 1000 || a.updateDownloadSpeed != 0 {
		t.Fatalf("ready fields = %+v", a)
	}
	snap := job.snapshot()
	if snap.dest != "/Applications/DeepMac.app" || snap.backup != "/Applications/DeepMac.app.old-1" {
		t.Fatalf("restart targets = %+v", snap)
	}

	job.setError(errors.New("boom"))
	a.applyUpdateSnapshot(job.snapshot())
	if a.updateApplying || a.updateReady || a.updateStage != "" || a.updateDownloadErr != "boom" || a.updateDownloadProgress != 0 {
		t.Fatalf("error fields = %+v", a)
	}
}

func TestUpdateDownloadCandidatesRankHealthyFirst(t *testing.T) {
	// acceleratedUpdateURLs must keep CDN prefixes first and the direct URL
	// last, deduplicated, so probes have every candidate to race.
	old := updateCDNPrefixes
	updateCDNPrefixes = []string{"https://a.example/", "https://a.example/", "https://b.example"}
	defer func() { updateCDNPrefixes = old }()
	got := acceleratedUpdateURLs("https://github.com/x/y.dmg")
	want := []string{
		"https://a.example/https://github.com/x/y.dmg",
		"https://b.example/https://github.com/x/y.dmg",
		"https://github.com/x/y.dmg",
	}
	if len(got) != len(want) {
		t.Fatalf("urls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("url[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCancelUpdateDownloadCancelsActiveJob(t *testing.T) {
	a := &App{}
	info := &updateInfo{Version: "9.9.9"}
	job := newUpdateJob(info, &updateAsset{Name: "DeepMac-test.dmg", Size: 1000})
	ctx, cancel := context.WithCancel(context.Background())
	job.setCancel(cancel)
	a.updateJob = job
	a.cancelUpdateDownload()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("cancelUpdateDownload did not cancel the job context")
	}
}
