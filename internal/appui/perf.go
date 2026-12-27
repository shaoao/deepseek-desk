package appui

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// perfRecorder collects frame intervals and build durations, split into two
// phases: 0 = live streaming in a long conversation, 1 = switching sessions.
// It is only allocated when -perf runs.
type perfRecorder struct {
	mu        sync.Mutex
	phase     int
	last      time.Time
	intervals [2][]float64
	builds    [2][]float64
}

func (r *perfRecorder) begin(now time.Time) {
	r.mu.Lock()
	if !r.last.IsZero() {
		dt := float64(now.Sub(r.last).Microseconds()) / 1000
		if dt > 0 && dt < 5000 {
			r.intervals[r.phase] = append(r.intervals[r.phase], dt)
		}
	}
	r.last = now
	r.mu.Unlock()
}

func (r *perfRecorder) end(now time.Time, started time.Time) {
	r.mu.Lock()
	r.builds[r.phase] = append(r.builds[r.phase], float64(now.Sub(started).Microseconds())/1000)
	r.mu.Unlock()
}

func (r *perfRecorder) setPhase(p int) {
	r.mu.Lock()
	r.phase = p
	r.last = time.Time{}
	r.mu.Unlock()
}

type perfStats struct {
	Frames        int     `json:"frames"`
	FPS           float64 `json:"fps"`
	AvgIntervalMs float64 `json:"avg_interval_ms"`
	P50Ms         float64 `json:"p50_ms"`
	P95Ms         float64 `json:"p95_ms"`
	P99Ms         float64 `json:"p99_ms"`
	MaxMs         float64 `json:"max_ms"`
	BuildP50Ms    float64 `json:"build_p50_ms"`
	BuildP95Ms    float64 `json:"build_p95_ms"`
	BuildP99Ms    float64 `json:"build_p99_ms"`
	BuildMaxMs    float64 `json:"build_max_ms"`
	Over33ms      int     `json:"intervals_over_33ms"`
	Over50ms      int     `json:"intervals_over_50ms"`
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func summarize(intervals, builds []float64) perfStats {
	st := perfStats{Frames: len(intervals) + 1}
	if len(intervals) == 0 {
		return st
	}
	iv := append([]float64(nil), intervals...)
	sort.Float64s(iv)
	sum := 0.0
	for _, v := range iv {
		sum += v
		if v > 33.4 {
			st.Over33ms++
		}
		if v > 50 {
			st.Over50ms++
		}
	}
	st.AvgIntervalMs = round2(sum / float64(len(iv)))
	st.P50Ms = round2(percentile(iv, 0.50))
	st.P95Ms = round2(percentile(iv, 0.95))
	st.P99Ms = round2(percentile(iv, 0.99))
	st.MaxMs = round2(iv[len(iv)-1])
	st.FPS = round2(1000 / (sum / float64(len(iv))))
	if len(builds) > 0 {
		b := append([]float64(nil), builds...)
		sort.Float64s(b)
		st.BuildP50Ms = round3(percentile(b, 0.50))
		st.BuildP95Ms = round3(percentile(b, 0.95))
		st.BuildP99Ms = round3(percentile(b, 0.99))
		st.BuildMaxMs = round3(b[len(b)-1])
	}
	return st
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

type perfReport struct {
	GeneratedAt string    `json:"generated_at"`
	Mode        string    `json:"mode"`
	DurationSec float64   `json:"duration_sec"`
	StreamPhase perfStats `json:"streaming_long_conversation"`
	BrowsePhase perfStats `json:"switching_sessions"`
	Notes       string    `json:"notes"`
}

// RunPerf drives a seeded conversation through two phases and writes frame
// pacing statistics. Phase 0 streams a long synthetic answer into the
// "长对话与公式压测" session; phase 1 switches between two sessions.
func (a *App) RunPerf(outPath string, secs float64) {
	if secs < 4 {
		secs = 4
	}
	// Pick the long seeded session, or the session with the most cached turns.
	snap := a.svc.Snapshot()
	longID, otherID := "", ""
	bestLen := -1
	for _, s := range snap.Sessions {
		if s.Draft {
			continue
		}
		n := len(a.svc.MessagesFor(s.ID))
		if s.ID == "s-long" || n > bestLen {
			if longID == "" || s.ID == "s-long" || n > len(a.svc.MessagesFor(longID)) {
				if longID != "" && longID != s.ID {
					otherID = longID
				}
				if longID != s.ID {
					longID = s.ID
				}
				if n > bestLen {
					bestLen = n
				}
			}
		}
	}
	if longID == "" {
		log.Printf("[perf] no seeded session available")
		if w := a.win; w != nil && !w.IsDestroyed() {
			w.Close()
		}
		return
	}
	if otherID == "" {
		for _, s := range snap.Sessions {
			if !s.Draft && s.ID != longID {
				otherID = s.ID
				break
			}
		}
	}
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Focus()
		w.Update(func() {})
	}

	rec := &perfRecorder{}
	a.perfRec = rec
	a.svc.SelectSession(longID)
	time.Sleep(700 * time.Millisecond)
	// Phase 0: streaming in the long conversation.
	rec.setPhase(0)
	a.svc.DemoStreamLongThink(strings.Repeat(demoThink+"\n\n", 60), demoAnswer+"\n\n"+demoAnswer)
	time.Sleep(time.Duration(secs*0.55*1000) * time.Millisecond)

	// Phase 1: switching sessions every ~1.2 s.
	rec.setPhase(1)
	if otherID == "" {
		otherID = longID
	}
	toggle := false
	deadline := time.Now().Add(time.Duration(secs*0.45*1000) * time.Millisecond)
	for time.Now().Before(deadline) {
		if toggle {
			a.svc.SelectSession(longID)
		} else {
			a.svc.SelectSession(otherID)
		}
		toggle = !toggle
		time.Sleep(1200 * time.Millisecond)
	}
	a.svc.Stop()

	rec.mu.Lock()
	streamStats := summarize(rec.intervals[0], rec.builds[0])
	browseStats := summarize(rec.intervals[1], rec.builds[1])
	for i, v := range rec.intervals[0] {
		if v > 33.4 {
			log.Printf("[perf] stream outlier #%d: %.1fms", i, v)
		}
	}
	for i, v := range rec.intervals[1] {
		if v > 33.4 {
			log.Printf("[perf] browse outlier #%d: %.1fms", i, v)
		}
	}
	rec.mu.Unlock()
	a.perfRec = nil

	report := perfReport{
		GeneratedAt: time.Now().Format(time.RFC3339),
		Mode:        "local synthetic stream + seeded long conversation (no network)",
		DurationSec: round2(secs),
		StreamPhase: streamStats,
		BrowsePhase: browseStats,
		Notes: "Frame intervals are measured between view builds while animations request frames. " +
			"Phase 0 streams a long Markdown answer with LaTeX, code and tables into the 20-turn seeded session; " +
			"phase 1 switches between the long session and another session every 1.2s. " +
			"Frames are only built when something changes, so this reflects active-interaction pacing, not idle redraws. " +
			"build_*_ms is the Go view-construction time inside one frame; the remainder of each frame interval is the native renderer/raster pipeline.",
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Printf("[perf] marshal: %v", err)
		return
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		log.Printf("[perf] write: %v", err)
	} else {
		log.Printf("[perf] wrote %s: stream %s / browse %s", outPath, fmtStats(streamStats), fmtStats(browseStats))
	}
	mygo.App.Quit()
}

func fmtStats(s perfStats) string {
	return fmt.Sprintf("frames=%d fps=%.1f p95=%.2fms p99=%.2fms max=%.2fms", s.Frames, s.FPS, s.P95Ms, s.P99Ms, s.MaxMs)
}

// RunSidebarPerfDev toggles the sidebar several times in a narrow window and
// records frame intervals separately for closing (phase 0) and opening
// (phase 1). Development harness for checking 120 Hz sidebar motion.
func (a *App) RunSidebarPerfDev(outPath string) {
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Focus()
		w.Update(func() {})
	}
	rec := &perfRecorder{}
	a.perfRec = rec
	a.SetSidebarOpenDev(true)
	time.Sleep(500 * time.Millisecond)
	for cycle := 0; cycle < 4; cycle++ {
		rec.setPhase(0)
		a.toggleSidebar() // close
		time.Sleep(460 * time.Millisecond)
		rec.setPhase(1)
		a.toggleSidebar() // open
		time.Sleep(460 * time.Millisecond)
	}
	rec.mu.Lock()
	closeStats := summarize(rec.intervals[0], rec.builds[0])
	openStats := summarize(rec.intervals[1], rec.builds[1])
	var openOut, closeOut []float64
	for i, v := range rec.intervals[1] {
		if v > 20 {
			openOut = append(openOut, float64(i)+1)
			openOut = append(openOut, v)
		}
	}
	for i, v := range rec.intervals[0] {
		if v > 20 {
			closeOut = append(closeOut, float64(i)+1)
			closeOut = append(closeOut, v)
		}
	}
	rec.mu.Unlock()
	a.perfRec = nil
	report := map[string]any{
		"generated_at": time.Now().Format(time.RFC3339),
		"window":       "narrow preset from CLI (-win-size)",
		"close_phase":  closeStats,
		"open_phase":   openStats,
		"close_over20": closeOut,
		"open_over20":  openOut,
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	_ = os.WriteFile(outPath, data, 0o644)
	log.Printf("[sidebar-perf] %s", string(data))
	mygo.App.Quit()
}

// RunSidebarSelectPerfDev measures rebuild frames while switching selected
// conversations. The pill animation should be pose-only so a switch costs
// only the initial layout build and one retarget frame.
func (a *App) RunSidebarSelectPerfDev(outPath string) {
	time.Sleep(1200 * time.Millisecond)
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Focus()
		w.Update(func() {})
	}
	var ids []string
	mygo.RunOnMain(func() {
		for _, s := range a.svc.Snapshot().Sessions {
			if !s.Draft && s.ID != "" {
				ids = append(ids, s.ID)
			}
		}
	})
	if len(ids) < 2 {
		mygo.App.Quit()
		return
	}
	rec := &perfRecorder{}
	a.perfRec = rec
	time.Sleep(600 * time.Millisecond)
	log.Printf("[select-perf] idle frames=%d", len(rec.intervals[0]))
	start := len(rec.intervals[0])
	for i := 0; i < 8; i++ {
		id := ids[i%len(ids)]
		mygo.RunOnMain(func() {
			a.svc.SelectSession(id)
			a.redraw()
		})
		time.Sleep(450 * time.Millisecond)
	}
	rec.mu.Lock()
	n := len(rec.intervals[0]) - start
	builds := append([]float64(nil), rec.builds[0]...)
	rec.mu.Unlock()
	a.perfRec = nil
	stats := summarize(rec.intervals[0], builds)
	report := map[string]any{
		"switches":     8,
		"build_frames": n,
		"stats":        stats,
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	_ = os.WriteFile(outPath, data, 0o644)
	log.Printf("[select-perf] %s", string(data))
	mygo.App.Quit()
}
