package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/audio"
)

// ttsPlayer 负责播放合成好的音频，同一时刻只播放一段。
type ttsPlayer struct {
	mu     sync.Mutex
	player *audio.Player
}

func newTTSPlayer() *ttsPlayer {
	return &ttsPlayer{}
}

// Stop 停止当前播放并释放音频设备。
func (t *ttsPlayer) Stop() {
	t.mu.Lock()
	p := t.player
	t.player = nil
	t.mu.Unlock()
	if p != nil {
		p.Stop()
		p.Close()
	}
}

// PlayWAV 解码并播放一段 WAV 数据，播放结束后回调 onEnd。
func (t *ttsPlayer) PlayWAV(data []byte, onEnd func()) error {
	sound, err := audio.DecodeSound(data)
	if err != nil {
		return fmt.Errorf("无法解码音频：%w", err)
	}
	p := sound.NewPlayer()
	p.OnEnd(func() {
		if onEnd != nil {
			onEnd()
		}
	})
	t.Stop()
	t.mu.Lock()
	t.player = p
	t.mu.Unlock()
	p.Play()
	return nil
}

// PlaySamples 播放 24kHz 单声道 PCM 采样，播放结束后回调 onEnd。
func (t *ttsPlayer) PlaySamples(samples []float32, sampleRate int, onEnd func()) error {
	if len(samples) == 0 {
		return errors.New("没有可播放的音频采样")
	}
	if sampleRate <= 0 {
		sampleRate = ttsSampleRate
	}
	sound := audio.NewSound(sampleRate, 1, samples)
	p := sound.NewPlayer()
	p.OnEnd(func() {
		if onEnd != nil {
			onEnd()
		}
	})
	t.Stop()
	t.mu.Lock()
	t.player = p
	t.mu.Unlock()
	p.Play()
	return nil
}

// limitTTSChars 按 DeepSeek TTS 的计费字符数（中文 2、其他 1）截断文本。
func limitTTSChars(text string, budget int) string {
	if budget <= 0 {
		budget = 9000
	}
	used := 0
	for i, r := range text {
		cost := 1
		if r >= 0x2E80 {
			cost = 2
		}
		if used+cost > budget {
			return strings.TrimSpace(text[:i])
		}
		used += cost
	}
	return text
}

// synthesizeSystemVoice 使用 macOS 自带的 say 命令离线合成 WAV 音频。
func synthesizeSystemVoice(ctx context.Context, text string, rate int) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("没有可朗读的文本")
	}
	if rate <= 0 {
		rate = 190
	}
	dir, err := os.MkdirTemp("", "dsdesk-tts-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "speech.wav")
	cmd := exec.CommandContext(ctx, "say",
		"-r", strconv.Itoa(rate),
		"--file-format=WAVE",
		"--data-format=LEI16@22050",
		"-o", out,
		text,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("系统语音合成失败：%s", msg)
	}
	return os.ReadFile(out)
}
