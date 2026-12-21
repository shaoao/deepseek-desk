package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/netproxy"
)

// ttsPlayer 负责播放合成好的 WAV 音频，同一时刻只播放一段。
type ttsPlayer struct {
	mu     sync.Mutex
	player *audio.Player
	hc     *http.Client
}

func newTTSPlayer() *ttsPlayer {
	return &ttsPlayer{hc: &http.Client{Transport: netproxy.Transport()}}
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

type deepseekTTSRequest struct {
	Text           string `json:"text"`
	VoiceID        string `json:"voice_id"`
	Format         string `json:"format"`
	FilterMarkdown bool   `json:"filter_markdown"`
}

// synthesizeDeepSeekVoice 调用 DeepSeek 官方语音合成接口，返回 WAV 音频。
func synthesizeDeepSeekVoice(ctx context.Context, hc *http.Client, base, key, text, voiceID string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("没有可朗读的文本")
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("尚未配置 API Key")
	}
	text = limitTTSChars(text, 9000)
	if voiceID == "" {
		voiceID = "stella"
	}
	payload, err := json.Marshal(deepseekTTSRequest{
		Text:           text,
		VoiceID:        voiceID,
		Format:         "wav",
		FilterMarkdown: true,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/tools/tts", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, parseAPIError(resp.StatusCode, resp.Body)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024*1024))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("语音服务未返回音频")
	}
	return data, nil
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
