package appui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// updateProgress is the richer progress report used by the background updater:
// byte counts let the UI show downloaded/total size, and Speed is smoothed
// bytes per second measured by the downloader itself.
type updateProgress struct {
	Progress float64
	Done     int64
	Total    int64
	Speed    float64
}

const (
	// updateDownloadStall aborts an attempt that stops receiving bytes so a
	// stalled mirror switches quickly to the next candidate.
	updateDownloadStall = 10 * time.Second
	// updateChunkTimeout caps one 512 KB range request. A mirror trickling
	// below ~17 KB/s is abandoned in favor of the next ranked channel.
	updateChunkTimeout = 30 * time.Second
	// updateSingleSlowGrace lets a single-stream fallback switch to the next
	// mirror if it barely delivered any data after this long.
	updateSingleSlowGrace = 10 * time.Second
	// updateProbeBytes is the small ranged sample fetched from every mirror to
	// measure latency and throughput before the real download starts.
	updateProbeBytes = 128 << 10
	// updateProbeTimeout bounds a single mirror probe.
	updateProbeTimeout = 1800 * time.Millisecond
	// updateProbeGrace lets other mirrors report after the first good one so a
	// fast-but-slightly-slower mirror can still win, without stalling startup
	// on dead mirrors that never answer.
	updateProbeGrace = 320 * time.Millisecond
	// updateChunkSize is the work unit for parallel ranged downloads.
	updateChunkSize = 512 << 10
	// updateDownloadWorkers is the number of parallel range connections.
	updateDownloadWorkers = 6
)

// downloadUpdatePackage downloads the release dmg into dir, probing every
// accelerated mirror plus the direct GitHub URL, using the fastest range-
// capable channel with parallel chunk downloads and falling back to the next
// channel on any failure or verification mismatch.
func downloadUpdatePackage(info *updateInfo, asset *updateAsset, dir string, onProgress func(float64)) (string, error) {
	return downloadUpdatePackageContext(context.Background(), info, asset, dir, func(p updateProgress) {
		if onProgress != nil {
			onProgress(p.Progress)
		}
	})
}

func downloadUpdatePackageContext(parent context.Context, info *updateInfo, asset *updateAsset, dir string, onProgress func(updateProgress)) (string, error) {
	if asset == nil || strings.TrimSpace(asset.URL) == "" {
		return "", errors.New(T("下载失败，请检查网络后重试"))
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Minute)
	defer cancel()

	name := filepath.Base(strings.TrimSpace(asset.Name))
	if !strings.HasSuffix(strings.ToLower(name), ".dmg") || name == "." || name == "" || strings.ContainsAny(name, `/\`) {
		ver := ""
		if info != nil {
			ver = info.Version
		}
		if ver == "" {
			ver = Version
		}
		name = fmt.Sprintf("DeepMac-%s-%s.dmg", ver, runtime.GOARCH)
	}
	finalPath := filepath.Join(dir, name)
	partPath := finalPath + ".part"

	urls := acceleratedUpdateURLs(asset.URL)
	candidates := probeUpdateCandidates(ctx, urls, asset.Size)
	total := asset.Size
	if total <= 0 {
		for _, c := range candidates {
			if c.ok && c.total > 0 {
				total = c.total
				break
			}
		}
	}

	var rangeCands []updateCandidate
	for _, c := range candidates {
		if c.ok && c.ranges {
			rangeCands = append(rangeCands, c)
		}
	}

	if onProgress != nil {
		onProgress(updateProgress{Progress: 0, Total: total})
	}

	// Fast path: parallel ranged download from the fastest range-capable
	// channel(s). Verification happens before the .part file is promoted.
	if total > 0 && len(rangeCands) > 0 && ctx.Err() == nil {
		_ = os.Remove(finalPath)
		_ = os.Remove(partPath)
		err := downloadUpdateRange(ctx, rangeCands, partPath, total, onProgress)
		if err == nil {
			if verr := verifyUpdatePackage(partPath, asset); verr == nil {
				if rerr := os.Rename(partPath, finalPath); rerr == nil {
					if onProgress != nil {
						onProgress(updateProgress{Progress: 1, Done: total, Total: total})
					}
					return finalPath, nil
				}
			}
		}
		_ = os.Remove(partPath)
		if ctx.Err() != nil {
			return "", updateContextError(ctx)
		}
	}

	// Fallback: single-stream downloads in probe-ranked order, each verified
	// before acceptance so a broken mirror (or an HTML error page served with
	// 200 OK) is skipped for the next candidate.
	var lastErr error
	for i, candidate := range candidates {
		if ctx.Err() != nil {
			return "", updateContextError(ctx)
		}
		_ = os.Remove(finalPath)
		_ = os.Remove(partPath)
		if onProgress != nil {
			onProgress(updateProgress{Progress: 0, Total: total})
		}
		err := downloadUpdateSingle(ctx, candidate.url, partPath, total, onProgress, i < len(candidates)-1)
		if err == nil {
			if verr := verifyUpdatePackage(partPath, asset); verr == nil {
				if rerr := os.Rename(partPath, finalPath); rerr == nil {
					if onProgress != nil {
						onProgress(updateProgress{Progress: 1, Done: total, Total: total})
					}
					return finalPath, nil
				} else {
					lastErr = rerr
				}
			} else {
				lastErr = verr
			}
		} else {
			lastErr = err
		}
		_ = os.Remove(partPath)
	}
	_ = os.Remove(finalPath)
	_ = os.Remove(partPath)
	if lastErr == nil {
		lastErr = errors.New(T("下载失败，请检查网络后重试"))
	}
	if ctx.Err() != nil && lastErr == nil {
		lastErr = updateContextError(ctx)
	}
	return "", lastErr
}

func updateContextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return errors.New(T("下载已取消"))
	}
	return errors.New(T("下载超时，请稍后重试"))
}

// updateNewHTTPClient builds the shared HTTP client for probing and chunk
// downloads: compression is disabled because the dmg is already compressed
// and ranged requests must keep byte offsets exact.
func updateNewHTTPClient() *http.Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{Transport: tr}
}

type updateCandidate struct {
	url    string
	ok     bool
	ranges bool
	score  float64 // bytes per second measured during the probe
	total  int64
	index  int
}

type updateProbeResult struct {
	candidate updateCandidate
	index     int
}

// probeUpdateCandidates fetches a small ranged sample from every candidate in
// parallel and returns them sorted fastest-first. Candidates that fail the
// probe are kept at the end as single-stream fallbacks, so an unusual server
// that rejects ranged probes still gets a chance.
func probeUpdateCandidates(ctx context.Context, urls []string, totalHint int64) []updateCandidate {
	if len(urls) == 0 {
		return nil
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	client := updateNewHTTPClient()
	defer client.CloseIdleConnections()

	results := make([]*updateCandidate, len(urls))
	ch := make(chan updateProbeResult, len(urls))
	for i, u := range urls {
		go func(i int, raw string) {
			c := probeUpdateCandidate(pctx, client, raw, totalHint)
			c.index = i
			ch <- updateProbeResult{candidate: c, index: i}
		}(i, u)
	}

	deadline := time.NewTimer(updateProbeTimeout)
	defer deadline.Stop()
	var grace *time.Timer
	var graceC <-chan time.Time
	received := 0
collect:
	for received < len(urls) {
		select {
		case r := <-ch:
			received++
			c := r.candidate
			results[r.index] = &c
			if c.ok && grace == nil {
				grace = time.NewTimer(updateProbeGrace)
				graceC = grace.C
			}
		case <-graceC:
			break collect
		case <-deadline.C:
			break collect
		case <-ctx.Done():
			break collect
		}
	}
	if grace != nil {
		grace.Stop()
	}
	cancel()

	out := make([]updateCandidate, 0, len(urls))
	for i, u := range urls {
		if results[i] != nil {
			out = append(out, *results[i])
		} else {
			out = append(out, updateCandidate{url: u, index: i})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.ok != b.ok {
			return a.ok
		}
		if a.ok && b.ok && a.score != b.score {
			return a.score > b.score
		}
		return a.index < b.index
	})
	return out
}

func probeUpdateCandidate(ctx context.Context, client *http.Client, rawURL string, totalHint int64) updateCandidate {
	c := updateCandidate{url: rawURL}
	pctx, cancel := context.WithTimeout(ctx, updateProbeTimeout)
	defer cancel()
	probeLen := int64(updateProbeBytes)
	if totalHint > 0 && totalHint < probeLen {
		probeLen = totalHint
	}
	if probeLen <= 0 {
		probeLen = updateProbeBytes
	}
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return c
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", probeLen-1))

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return c
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return c
	}
	// Some proxies answer with a 200/206 HTML error page; never let those
	// win a probe just because they respond quickly.
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/json") {
		return c
	}
	if resp.StatusCode == http.StatusPartialContent {
		c.ranges = true
	}
	if total := parseContentRangeTotal(resp.Header.Get("Content-Range")); total > 0 {
		c.total = total
	} else if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
		c.total = resp.ContentLength
	}
	if totalHint > 0 && c.total > 0 && c.total != totalHint {
		return c
	}
	var sample bytes.Buffer
	n, rerr := io.CopyN(&sample, resp.Body, probeLen)
	if n <= 0 {
		return c
	}
	head := strings.ToLower(strings.TrimSpace(string(sample.Bytes()[:minInt(len(sample.Bytes()), 256)])))
	if strings.HasPrefix(head, "<!doctype") || strings.HasPrefix(head, "<html") {
		return c
	}
	if rerr != nil && rerr != io.EOF {
		// A partial sample still proves the mirror is alive; its score
		// reflects the slower observed throughput.
		if !errors.Is(rerr, context.DeadlineExceeded) && !errors.Is(rerr, context.Canceled) {
			// keep going with whatever arrived before the error
		} else if n < probeLen/4 {
			return c
		}
	}
	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		elapsed = 0.001
	}
	c.score = float64(n) / elapsed
	c.ok = true
	return c
}

func parseContentRangeTotal(h string) int64 {
	i := strings.LastIndex(h, "/")
	if i < 0 || i+1 >= len(h) {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(h[i+1:]), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func contentRangeMatches(h string, start, end, total int64) bool {
	h = strings.TrimSpace(h)
	if !strings.HasPrefix(h, "bytes ") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(h, "bytes "))
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return false
	}
	rangePart, totalPart := rest[:slash], rest[slash+1:]
	dash := strings.IndexByte(rangePart, '-')
	if dash < 0 {
		return false
	}
	s, err1 := strconv.ParseInt(rangePart[:dash], 10, 64)
	e, err2 := strconv.ParseInt(rangePart[dash+1:], 10, 64)
	if err1 != nil || err2 != nil {
		return false
	}
	if s != start || e != end {
		return false
	}
	if totalPart != "*" {
		if t, err := strconv.ParseInt(totalPart, 10, 64); err == nil && total > 0 && t != total {
			return false
		}
	}
	return true
}

type updateProgressReporter struct {
	total      int64
	done       atomic.Int64
	onProgress func(updateProgress)
	stop       chan struct{}
	stopped    chan struct{}
}

func newUpdateProgressReporter(total int64, onProgress func(updateProgress)) *updateProgressReporter {
	r := &updateProgressReporter{
		total:      total,
		onProgress: onProgress,
		stop:       make(chan struct{}),
		stopped:    make(chan struct{}),
	}
	go r.loop()
	return r
}

func (r *updateProgressReporter) loop() {
	defer close(r.stopped)
	if r.onProgress == nil {
		<-r.stop
		return
	}
	emit := func(speed float64) {
		done := r.done.Load()
		if done < 0 {
			done = 0
		}
		p := 0.0
		if r.total > 0 {
			p = float64(done) / float64(r.total)
			if p < 0 {
				p = 0
			}
			if p > 1 {
				p = 1
			}
		}
		r.onProgress(updateProgress{Progress: p, Done: done, Total: r.total, Speed: speed})
	}
	emit(0)
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	lastAt := time.Now()
	lastDone := int64(0)
	speed := 0.0
	for {
		select {
		case <-r.stop:
			emit(0)
			return
		case now := <-ticker.C:
			done := r.done.Load()
			dt := now.Sub(lastAt).Seconds()
			if dt > 0 {
				inst := float64(done-lastDone) / dt
				if inst < 0 {
					inst = 0
				}
				if speed == 0 {
					speed = inst
				} else {
					speed = 0.7*speed + 0.3*inst
				}
			}
			lastAt = now
			lastDone = done
			emit(speed)
		}
	}
}

func (r *updateProgressReporter) finish() {
	close(r.stop)
	<-r.stopped
}

// downloadUpdateSingle streams the whole file from one URL. Used when no
// channel supports ranges, and as the verified fallback when a parallel
// attempt fails.
func downloadUpdateSingle(parent context.Context, rawURL, tmpPath string, totalHint int64, onProgress func(updateProgress), allowSwitch bool) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	started := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	req.Header.Set("Accept-Encoding", "identity")
	client := updateNewHTTPClient()
	defer client.CloseIdleConnections()
	stall := time.AfterFunc(updateDownloadStall, cancel)
	defer stall.Stop()
	chunkCap := time.AfterFunc(updateChunkTimeout, cancel)
	defer chunkCap.Stop()

	resp, err := client.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return updateContextError(parent)
		}
		if ctx.Err() != nil {
			return errors.New(T("下载超时，请稍后重试"))
		}
		return errors.New(T("下载失败，请检查网络后重试"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf(T("下载失败（HTTP %d）"), resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = totalHint
	}
	rep := newUpdateProgressReporter(total, onProgress)
	f, err := os.Create(tmpPath)
	if err != nil {
		rep.finish()
		return err
	}
	buf := make([]byte, 128*1024)
	var done int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(updateDownloadStall)
			if allowSwitch && time.Since(started) >= updateSingleSlowGrace && done < 128<<10 {
				f.Close()
				_ = os.Remove(tmpPath)
				rep.finish()
				return errors.New(T("下载速度过慢，已切换下一个线路"))
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				_ = os.Remove(tmpPath)
				rep.finish()
				return werr
			}
			done += int64(n)
			rep.done.Add(int64(n))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(tmpPath)
			rep.finish()
			if parent.Err() != nil {
				return updateContextError(parent)
			}
			if ctx.Err() != nil {
				return errors.New(T("下载超时，请稍后重试"))
			}
			return errors.New(T("下载中断，请稍后重试"))
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		rep.finish()
		return err
	}
	if total > 0 && done < total {
		_ = os.Remove(tmpPath)
		rep.finish()
		return errors.New(T("下载不完整，请重试"))
	}
	if total > 0 {
		rep.done.Store(total)
	}
	rep.finish()
	return nil
}

type rangeCandidatePool struct {
	mu    sync.Mutex
	cands []updateCandidate
	dead  []bool
}

func newRangeCandidatePool(cands []updateCandidate) *rangeCandidatePool {
	cp := make([]updateCandidate, len(cands))
	copy(cp, cands)
	return &rangeCandidatePool{cands: cp, dead: make([]bool, len(cp))}
}

func (p *rangeCandidatePool) alive() []updateCandidate {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]updateCandidate, 0, len(p.cands))
	for i, c := range p.cands {
		if !p.dead[i] {
			out = append(out, c)
		}
	}
	return out
}

func (p *rangeCandidatePool) markDead(rawURL string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, c := range p.cands {
		if c.url == rawURL {
			p.dead[i] = true
		}
	}
}

func downloadUpdateRange(parent context.Context, cands []updateCandidate, tmpPath string, total int64, onProgress func(updateProgress)) error {
	if total <= 0 || len(cands) == 0 {
		return errors.New("no ranged candidates")
	}
	f, err := os.OpenFile(tmpPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(total); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	rep := newUpdateProgressReporter(total, onProgress)
	pool := newRangeCandidatePool(cands)
	chunkSize := int64(updateChunkSize)
	if total < chunkSize {
		chunkSize = total
	}
	nChunks := int((total + chunkSize - 1) / chunkSize)
	workers := updateDownloadWorkers
	if nChunks < workers {
		workers = nChunks
	}
	if workers < 1 {
		workers = 1
	}

	client := updateNewHTTPClient()
	defer client.CloseIdleConnections()
	var next atomic.Int64
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				idx := int(next.Add(1) - 1)
				if idx >= nChunks {
					return
				}
				start := int64(idx) * chunkSize
				end := start + chunkSize - 1
				if end >= total {
					end = total - 1
				}
				if err := fetchUpdateChunk(ctx, client, pool, f, rep, start, end, total); err != nil {
					select {
					case errCh <- err:
					default:
					}
					cancel()
					return
				}
			}
		}()
	}
	wg.Wait()
	if err := firstErrFrom(errCh); err != nil {
		rep.finish()
		return err
	}
	if parent.Err() != nil {
		rep.finish()
		return updateContextError(parent)
	}
	rep.done.Store(total)
	rep.finish()
	return nil
}

func firstErrFrom(errCh chan error) error {
	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}

func fetchUpdateChunk(ctx context.Context, client *http.Client, pool *rangeCandidatePool, f *os.File, rep *updateProgressReporter, start, end, total int64) error {
	var lastErr error
	for {
		cands := pool.alive()
		if len(cands) == 0 {
			if lastErr != nil {
				return lastErr
			}
			return errors.New(T("下载中断，请稍后重试"))
		}
		for _, c := range cands {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			err := fetchUpdateRangeFrom(ctx, client, c.url, f, rep, start, end, total)
			if err == nil {
				return nil
			}
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			pool.markDead(c.url)
		}
	}
}

func fetchUpdateRangeFrom(parent context.Context, client *http.Client, rawURL string, f *os.File, rep *updateProgressReporter, start, end, total int64) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DeepMac/"+Version)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	stall := time.AfterFunc(updateDownloadStall, cancel)
	defer stall.Stop()

	resp, err := client.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return parent.Err()
		}
		if ctx.Err() != nil {
			return errors.New(T("下载超时，请稍后重试"))
		}
		return errors.New(T("下载失败，请检查网络后重试"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf(T("下载失败（HTTP %d）"), resp.StatusCode)
	}
	expect := end - start + 1
	if resp.ContentLength >= 0 && resp.ContentLength != expect {
		return errors.New(T("下载不完整，请重试"))
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if !contentRangeMatches(cr, start, end, total) {
			return errors.New(T("下载不完整，请重试"))
		}
	}
	buf := make([]byte, 128*1024)
	var off int64
	var written int64
	fail := func(err error) error {
		if written > 0 {
			rep.done.Add(-written)
		}
		return err
	}
	for off < expect {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(updateDownloadStall)
			if int64(n) > expect-off {
				return fail(errors.New(T("下载不完整，请重试")))
			}
			if _, werr := f.WriteAt(buf[:n], start+off); werr != nil {
				return fail(werr)
			}
			off += int64(n)
			written += int64(n)
			rep.done.Add(int64(n))
		}
		if rerr == io.EOF {
			if off < expect {
				return fail(errors.New(T("下载不完整，请重试")))
			}
			break
		}
		if rerr != nil {
			if parent.Err() != nil {
				return fail(parent.Err())
			}
			if ctx.Err() != nil {
				return fail(errors.New(T("下载超时，请稍后重试")))
			}
			return fail(errors.New(T("下载中断，请稍后重试")))
		}
	}
	return nil
}
