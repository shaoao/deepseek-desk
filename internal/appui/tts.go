package appui

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// readState is one in-flight server read-aloud playback. gen lets callbacks
// from a superseded read ignore themselves. received counts PCM bytes sent to
// the player (24 kHz s16le mono) so the UI can map playback position to text.
// pcmCloser is what readState keeps of the pipe it closed on cancel.
type pcmCloser interface {
	Close() error
	CloseWithError(err error) error
}

// pcmPipe is an unbounded in-memory byte pipe between the TTS stream and the
// audio decoder. Unlike io.Pipe it never blocks the writer on playback, so the
// server can finish synthesizing (and record the exact audio duration) right
// away while the decoder drains at its own pace — keeping read-aloud smooth
// and the highlight in sync even at 2× playback speed.
type pcmPipe struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    []byte
	off    int
	closed bool
	err    error
}

func newPCMPipe() *pcmPipe {
	p := &pcmPipe{}
	p.cond = sync.NewCond(&p.mu)
	return p
}

func (p *pcmPipe) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, io.ErrClosedPipe
	}
	p.buf = append(p.buf, b...)
	p.cond.Broadcast()
	return len(b), nil
}

func (p *pcmPipe) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.off >= len(p.buf) && !p.closed {
		p.cond.Wait()
	}
	if p.off >= len(p.buf) {
		if p.err != nil {
			return 0, p.err
		}
		return 0, io.EOF
	}
	n := copy(b, p.buf[p.off:])
	p.off += n
	if p.off == len(p.buf) {
		p.buf = p.buf[:0]
		p.off = 0
	} else if p.off >= 64<<10 && p.off*2 >= len(p.buf) {
		rest := copy(p.buf, p.buf[p.off:])
		p.buf = p.buf[:rest]
		p.off = 0
	}
	return n, nil
}

func (p *pcmPipe) Close() error { return p.CloseWithError(nil) }

func (p *pcmPipe) CloseWithError(err error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		p.err = err
		p.cond.Broadcast()
	}
	return nil
}

type readState struct {
	id          string
	gen         int
	cancel      context.CancelFunc
	player      *audio.Player
	pipe        pcmCloser
	received    *atomic.Int64
	synthesized *atomic.Bool
}

func (a *App) readingLocked() bool {
	a.ttsMu.Lock()
	defer a.ttsMu.Unlock()
	return a.tts.cancel != nil
}

func (a *App) isSpeaking(id string) bool {
	if id == "" {
		return false
	}
	a.ttsMu.Lock()
	defer a.ttsMu.Unlock()
	return a.tts.id == id && a.tts.cancel != nil
}

// toggleRead starts or stops reading an assistant message with DeepSeek's
// server-side TTS voices.
func (a *App) toggleRead(sessionID string, m model.Message) {
	// Speed is read when playback starts; changing it in settings stops any
	// current read so the next click uses the new rate.
	a.ttsMu.Lock()
	same := a.tts.id == m.ID && a.tts.cancel != nil
	a.ttsMu.Unlock()
	if same {
		a.stopRead()
		return
	}
	a.stopRead()
	if m.ID == "" || isLocalMessage(m.ID) {
		if m.Status == model.StatusStream {
			a.showToast(T("回答生成完成后可朗读"))
		} else {
			a.showToast(T("该消息暂不支持朗读"))
		}
		return
	}
	if sessionID == "" {
		return
	}
	// Focus the reading view: collapse the reasoning trace while reading (and
	// restore it afterwards) and center the message in the transcript.
	a.readThinkID = ""
	a.readThinkWasOp = false
	if v, ok := a.thinkOpen[m.ID]; !ok || v {
		a.thinkOpen[m.ID] = false
		a.readThinkID = m.ID
		a.readThinkWasOp = true
	}
	a.readSegMsg = ""
	a.readActiveSeg = -1
	a.readActiveTok = -1
	a.readActiveFrac = 0
	a.readSegY = map[int]float32{}
	a.readSegCache = map[string]readSegCacheEntry{}
	a.readScroll = ui.ScrollState{}
	a.readMonotonic = 0
	a.readSmooth = 0
	a.readSmoothAt = time.Time{}
	a.readLastAudio = 0
	a.readCalibMsg = ""
	snap := a.svc.Snapshot()
	for i := range snap.Messages {
		if snap.Messages[i].ID == m.ID {
			// ScrollIntoView moves only as far as needed to show the reply,
			// then the reading view's own band keeps it in place. Centering
			// here produced a visible up/down jolt when starting a read.
			if !a.miniMode {
				a.list.ScrollIntoView(i)
			}
			break
		}
	}
	a.startRead(sessionID, m.ID)
}

// setReadSpeed applies a playback-rate change to the active read without
// restarting it. mygo's Position() is expressed in heard audio time, so the
// text highlight stays locked to the voice across the change.
func (a *App) setReadSpeed(v float64) {
	if v <= 0 {
		v = 1
	}
	a.readSpeed = v
	a.ttsMu.Lock()
	st := a.tts
	a.ttsMu.Unlock()
	if st.cancel != nil && st.player != nil {
		st.player.SetSpeed(v)
	}
}

// endReadUI restores the pre-read layout (thinking open state, scroll state).
func (a *App) endReadUI() {
	a.readSegMsg = ""
	a.readActiveSeg = -1
	a.readActiveTok = -1
	a.readActiveFrac = 0
	a.readSegY = map[int]float32{}
	a.readSegCache = map[string]readSegCacheEntry{}
	a.readTickAt = time.Time{}
	if a.readThinkID != "" && a.readThinkWasOp {
		a.thinkOpen[a.readThinkID] = true
	}
	a.readThinkID = ""
	a.readThinkWasOp = false
}

// startRead opens a PCM pipe fed by the transport's TTS stream and plays it
// through the native audio output. A 300 ms prebuffer keeps the first frames
// smooth while the server synthesizes.
func (a *App) startRead(sessionID, msgID string) {
	buf := newPCMPipe()
	pw := buf
	const prebufferBytes = 24000 * 2 * 300 / 1000 // s16le mono, 300 ms
	dec := &pcmStreamDecoder{r: buf, prebuf: prebufferBytes}
	player := audio.NewPlayer(dec)
	speed := a.svc.Settings().ReadSpeed
	if speed <= 0 {
		speed = 1
	}
	player.SetPreservesPitch(true).SetSpeed(speed)
	a.readSpeed = speed
	ctx, cancel := context.WithCancel(context.Background())
	received := &atomic.Int64{}
	synthesized := &atomic.Bool{}

	a.ttsMu.Lock()
	a.tts.gen++
	gen := a.tts.gen
	a.tts = readState{id: msgID, gen: gen, cancel: cancel, player: player, pipe: pw, received: received, synthesized: synthesized}
	a.ttsMu.Unlock()

	player.OnEnd(func() {
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() { a.finishRead(gen) })
	})
	player.Play()
	a.redraw()
	a.bridge.SetTTSAuth(a.ttsCookieHeader())

	go func() {
		var err error
		// A recycled WebView needs a moment to load the signed-in page again.
		// Waiting here keeps a read from firing into a page that is not ready.
		if werr := a.waitBridgeReady(ctx); werr != nil {
			err = werr
		} else {
			err = a.svc.Speak(ctx, sessionID, msgID, func(pcm []byte) error {
				_, werr := pw.Write(pcm)
				if werr == nil {
					received.Add(int64(len(pcm)))
				}
				return werr
			})
		}
		if err == nil {
			synthesized.Store(true)
			_ = pw.Close()
			return
		}
		if ctx.Err() != nil {
			return
		}
		win := a.win
		if win == nil || win.IsDestroyed() {
			_ = pw.CloseWithError(err)
			return
		}
		win.Update(func() {
			a.ttsMu.Lock()
			current := a.tts.gen == gen
			if current {
				a.tts = readState{gen: gen + 1}
			}
			a.ttsMu.Unlock()
			if !current {
				return
			}
			_ = pw.CloseWithError(err)
			player.Close()
			a.endReadUI()
			a.showToast(readErrorText(err))
		})
	}()
}

// finishRead clears state once the player drained normally.
func (a *App) finishRead(gen int) {
	a.ttsMu.Lock()
	if a.tts.gen != gen || a.tts.cancel == nil {
		a.ttsMu.Unlock()
		return
	}
	st := a.tts
	a.tts = readState{gen: gen + 1}
	a.ttsMu.Unlock()
	st.cancel()
	if st.pipe != nil {
		_ = st.pipe.Close()
	}
	if st.player != nil {
		st.player.Close()
	}
	a.endReadUI()
	a.redraw()
}

// stopRead cancels the active read and releases its audio player.
func (a *App) stopRead() {
	a.ttsMu.Lock()
	st := a.tts
	was := st.cancel != nil
	if was {
		a.tts = readState{gen: st.gen + 1}
	}
	a.ttsMu.Unlock()
	if !was {
		return
	}
	st.cancel()
	if st.pipe != nil {
		_ = st.pipe.CloseWithError(io.ErrClosedPipe)
	}
	if st.player != nil {
		st.player.Close()
	}
	a.endReadUI()
	a.redraw()
}

func readErrorText(err error) string {
	var te *transport.Error
	if errors.As(err, &te) && te.Op == "tts" && te.Code != 0 {
		switch te.Code {
		case 4:
			return T("今日朗读次数已达上限，请稍后再试")
		case 5:
			return T("操作过于频繁，请稍后再试")
		case 6, 12:
			return T("该内容暂不支持朗读")
		case 7:
			return T("当前语言暂不支持朗读，可尝试切换音色")
		case 8:
			return T("该音色不支持当前语言，请切换音色")
		case 11:
			return T("当前账号无法使用朗读功能")
		}
		return T("朗读失败，请稍后再试")
	}
	return T("朗读失败：") + shortErr(err)
}

// pcmStreamDecoder adapts the server's s16le mono 24 kHz PCM stream to the
// audio package's Decoder interface. It buffers briefly before the first
// read so playback starts with a few frames queued.
type pcmStreamDecoder struct {
	r       io.Reader
	buf     []byte
	tmp     []byte
	prebuf  int
	started bool
	eof     bool
}

func (d *pcmStreamDecoder) SampleRate() int         { return 24000 }
func (d *pcmStreamDecoder) Channels() int           { return 1 }
func (d *pcmStreamDecoder) Len() int64              { return -1 }
func (d *pcmStreamDecoder) SetPosition(int64) error { return io.EOF }

func (d *pcmStreamDecoder) Read(dst []float32) (int, error) {
	need := len(dst) * 2
	threshold := need
	if !d.started && d.prebuf > threshold {
		threshold = d.prebuf
	}
	if d.tmp == nil {
		d.tmp = make([]byte, 8192)
	}
	for !d.eof && len(d.buf) < threshold {
		n, err := d.r.Read(d.tmp)
		if n > 0 {
			d.buf = append(d.buf, d.tmp[:n]...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				d.eof = true
				break
			}
			return 0, err
		}
	}
	if len(d.buf) < 2 {
		if len(d.buf) == 1 {
			d.buf = nil
		}
		return 0, io.EOF
	}
	n := len(d.buf) / 2
	if n > len(dst) {
		n = len(dst)
	}
	for i := 0; i < n; i++ {
		v := int16(uint16(d.buf[2*i]) | uint16(d.buf[2*i+1])<<8)
		dst[i] = float32(v) / 32768
	}
	d.started = true
	d.buf = d.buf[2*n:]
	return n, nil
}

// ttsCookieHeader snapshots the chat.deepseek.com cookies for the native TTS
// WebSocket. Called on the UI thread just before a read starts.
func (a *App) ttsCookieHeader() string {
	list, err := mygo.Cookies.List(mygo.CookieFilter{URL: "https://chat.deepseek.com/"})
	if err != nil || len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, c := range list {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}
