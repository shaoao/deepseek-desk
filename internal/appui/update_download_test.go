package appui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func makeLargeFakeDMG(t *testing.T, size int) ([]byte, *updateAsset) {
	t.Helper()
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i*31 + i/251) % 251)
	}
	copy(data[size-512:], "koly")
	sum := sha256.Sum256(data)
	return data, &updateAsset{
		Name:   "DeepMac-test.dmg",
		Size:   int64(len(data)),
		Digest: "sha256:" + hex.EncodeToString(sum[:]),
	}
}

func serveRanges(data []byte, failAbove int64, slow time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if !strings.HasPrefix(rng, "bytes=") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
		parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
		start, err1 := strconv.ParseInt(parts[0], 10, 64)
		end, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil || start < 0 || end < start {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		if failAbove >= 0 && start > failAbove {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		if end >= int64(len(data)) {
			end = int64(len(data)) - 1
		}
		if slow > 0 {
			time.Sleep(slow)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(data[start : end+1])
	}
}

func TestDownloadUpdatePackageParallelRanges(t *testing.T) {
	size := 2*1024*1024 + 12345
	data, asset := makeLargeFakeDMG(t, size)
	var active, maxActive atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		for {
			old := maxActive.Load()
			if n <= old || maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		defer active.Add(-1)
		serveRanges(data, -1, 8*time.Millisecond)(w, r)
	}))
	defer srv.Close()
	oldPrefixes := updateCDNPrefixes
	updateCDNPrefixes = []string{srv.URL + "/fast/"}
	defer func() { updateCDNPrefixes = oldPrefixes }()

	asset.URL = "https://example.test/DeepMac-test.dmg"
	var lastProgress float64
	out, err := downloadUpdatePackage(&updateInfo{Version: "9.9.9"}, asset, t.TempDir(), func(p float64) {
		lastProgress = p
	})
	if err != nil {
		t.Fatalf("downloadUpdatePackage: %v", err)
	}
	if lastProgress != 1 {
		t.Fatalf("last progress = %v, want 1", lastProgress)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("downloaded data mismatch: got %d bytes, want %d", len(got), len(data))
	}
	if maxActive.Load() < 2 {
		t.Fatalf("expected parallel chunk requests, max active = %d", maxActive.Load())
	}
}

func TestDownloadUpdatePackageFallsBackFromFailingRangeMirror(t *testing.T) {
	size := 3*1024*1024 + 777
	data, asset := makeLargeFakeDMG(t, size)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/bad/") {
			// Probes succeed (start == 0) but real chunks fail, forcing a
			// mid-download switch to the healthy mirror.
			serveRanges(data, 0, 0)(w, r)
			return
		}
		serveRanges(data, -1, 2*time.Millisecond)(w, r)
	}))
	defer srv.Close()
	oldPrefixes := updateCDNPrefixes
	updateCDNPrefixes = []string{srv.URL + "/bad/", srv.URL + "/good/"}
	defer func() { updateCDNPrefixes = oldPrefixes }()

	asset.URL = "https://example.test/DeepMac-test.dmg"
	out, err := downloadUpdatePackage(&updateInfo{Version: "9.9.9"}, asset, t.TempDir(), nil)
	if err != nil {
		t.Fatalf("downloadUpdatePackage: %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded data mismatch")
	}
}

func TestDownloadUpdatePackageSingleStreamFallbackWhenNoRanges(t *testing.T) {
	size := 700 * 1024
	data, asset := makeLargeFakeDMG(t, size)
	var sawRange bool
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			mu.Lock()
			sawRange = true
			mu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	oldPrefixes := updateCDNPrefixes
	updateCDNPrefixes = []string{srv.URL + "/plain/"}
	defer func() { updateCDNPrefixes = oldPrefixes }()

	asset.URL = "https://example.test/DeepMac-test.dmg"
	var progress float64
	out, err := downloadUpdatePackage(&updateInfo{Version: "9.9.9"}, asset, t.TempDir(), func(p float64) {
		progress = p
	})
	if err != nil {
		t.Fatalf("downloadUpdatePackage: %v", err)
	}
	if !sawRange {
		t.Fatal("expected probe to send a ranged request")
	}
	if progress != 1 {
		t.Fatalf("progress = %v, want 1", progress)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded data mismatch")
	}
}

func TestDownloadUpdatePackageHonorsCanceledContext(t *testing.T) {
	_, asset := makeLargeFakeDMG(t, 1024)
	srv := httptest.NewServer(serveRanges(nil, -1, 0))
	defer srv.Close()
	oldPrefixes := updateCDNPrefixes
	updateCDNPrefixes = []string{srv.URL + "/fast/"}
	defer func() { updateCDNPrefixes = oldPrefixes }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	asset.URL = "https://example.test/DeepMac-test.dmg"
	dir := t.TempDir()
	if _, err := downloadUpdatePackageContext(ctx, &updateInfo{Version: "9.9.9"}, asset, dir, nil); err == nil {
		t.Fatal("expected canceled context to fail")
	}
	// No stale files should be left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("unexpected files left: %v", entries)
	}
}
