package appui

import (
	"encoding/json"
	"log"
	"os"
	"time"

	"deepmac/internal/service"

	"github.com/egoist/mygo"
)

// scrollTraceSample is one frame's transcript scroll offset.
type scrollTraceSample struct {
	T       float64 `json:"t_ms"`
	Offset  float64 `json:"offset"`
	Goal    float64 `json:"goal"`
	Streams bool    `json:"streaming"`
}

// traceScrollFrame records the transcript offset when a trace is running.
func (a *App) traceScrollFrame(snap service.Snapshot) {
	if !a.scrollTraceOn {
		return
	}
	a.scrollTraceData = append(a.scrollTraceData, scrollTraceSample{
		T:       float64(time.Since(a.scrollTraceAt)) / float64(time.Millisecond),
		Offset:  a.list.ScrollOffset(),
		Goal:    a.list.FollowGoal(),
		Streams: snap.Streaming,
	})
}

// RunScrollTraceDev samples the transcript's laid-out scroll offset on each
// view build for dur, writes the samples as JSON to path and quits. It is a
// dev verification harness like -perf: run it with -demo-stream to measure
// the real streaming scroll pacing frame by frame.
func (a *App) RunScrollTraceDev(path string, dur time.Duration) {
	a.scrollTraceOn = true
	// Let the synthetic answer start before sampling begins.
	time.Sleep(1200 * time.Millisecond)
	a.scrollTraceAt = time.Now()
	a.scrollTraceData = a.scrollTraceData[:0]
	time.Sleep(dur)
	a.scrollTraceOn = false
	data, err := json.MarshalIndent(map[string]any{
		"duration_ms": float64(dur) / float64(time.Millisecond),
		"samples":     a.scrollTraceData,
	}, "", "  ")
	if err != nil {
		log.Printf("[scroll-trace] marshal: %v", err)
	} else if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Printf("[scroll-trace] write: %v", err)
	} else {
		log.Printf("[scroll-trace] wrote %s (%d samples)", path, len(a.scrollTraceData))
	}
	mygo.App.Quit()
}
