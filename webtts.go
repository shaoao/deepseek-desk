package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"nhooyr.io/websocket"
)

// 说明：本文件复刻 chat.deepseek.com 网页端的语音朗读协议。
// 网页端并不把文本发送给 TTS 服务，而是提交 chat_session_id + message_id，
// 由服务端朗读该消息。因此只有云端已存在的消息（带 ServerID）才能朗读。
// 音频格式为 24kHz / 单声道 / 小端 int16（format=pcm），二进制帧前 4 字节为大端 seq。

const (
	ttsSampleRate = 24000
	ttsWSEndpoint = "wss://chat.deepseek.com/api/v0/chat/tts/"
)

// webTTSVoice 是 /api/v0/chat/tts/voices 返回的一条音色记录。
type webTTSVoice struct {
	VoiceID   string            `json:"voice_id"`
	NameI18N  map[string]string `json:"name_i18n"`
	Gender    string            `json:"gender"`
	Languages []string          `json:"languages"`
	IsDefault bool              `json:"is_default"`
}

// fetchTTSVoices 读取网页端音色列表。
func (c *webClient) fetchTTSVoices(ctx context.Context) ([]webTTSVoice, string, error) {
	env, err := c.request(ctx, "GET", "/api/v0/chat/tts/voices", nil, nil, webBaseURL+"/")
	if err != nil {
		return nil, "", err
	}
	var d struct {
		Voices         []webTTSVoice `json:"voices"`
		DefaultVoiceID string        `json:"default_voice_id"`
		CurrentVoiceID string        `json:"current_voice_id"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return nil, "", err
	}
	return d.Voices, d.CurrentVoiceID, nil
}

// setTTSVoice 切换当前账号的朗读音色。
func (c *webClient) setTTSVoice(ctx context.Context, voiceID string) error {
	_, err := c.request(ctx, "POST", "/api/v0/chat/tts/voice", nil,
		map[string]any{"voice_id": voiceID}, webBaseURL+"/")
	return err
}

// fetchTTSTicket 申请 scope=tts 的 WebSocket 鉴权票据。
func (c *webClient) fetchTTSTicket(ctx context.Context) (string, error) {
	env, err := c.request(ctx, "POST", "/api/v0/auth/ticket", nil,
		map[string]any{"scope": "tts"}, webBaseURL+"/")
	if err != nil {
		return "", err
	}
	var d struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(env.Data.BizData, &d); err != nil {
		return "", err
	}
	if d.Ticket == "" {
		return "", errors.New("TTS 鉴权票据为空")
	}
	return d.Ticket, nil
}

// synthesizeWebTTS 通过网页协议朗读一条云端消息，返回 24kHz 单声道 PCM 采样。
func (c *webClient) synthesizeWebTTS(ctx context.Context, sessionID, messageID string) ([]float32, error) {
	if c.getToken() == "" {
		return nil, errors.New("尚未登录 DeepSeek 账号")
	}
	if sessionID == "" || messageID == "" {
		return nil, errors.New("该消息尚无云端 ID，无法使用网页朗读")
	}
	ticket, err := c.fetchTTSTicket(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("chat_session_id", sessionID)
	q.Set("message_id", messageID)
	q.Set("ticket", ticket)
	q.Set("mode", "manual")
	q.Set("format", "pcm")
	wsURL := ttsWSEndpoint + "?" + q.Encode()

	h := c.headers(webBaseURL + "/")
	h.Set("Origin", webBaseURL)
	h.Del("Content-Type")
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPClient: c.hc,
		HTTPHeader: h,
	})
	if err != nil {
		return nil, fmt.Errorf("连接语音服务失败：%w", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	var samples []float32
	readCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	finished := false
	for !finished {
		mt, r, err := conn.Reader(readCtx)
		if err != nil {
			if len(samples) > 0 {
				break
			}
			return nil, fmt.Errorf("读取语音流失败：%w", err)
		}
		if mt == websocket.MessageText {
			b, err := io.ReadAll(io.LimitReader(r, 1<<20))
			if err != nil {
				continue
			}
			var ev struct {
				Event string `json:"event"`
			}
			if json.Unmarshal(b, &ev) == nil && ev.Event == "finish" {
				finished = true
			}
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, 4<<20))
		if err != nil || len(b) < 4 {
			continue
		}
		samples = append(samples, decodePCMFrame(b)...)
	}
	if len(samples) == 0 {
		return nil, errors.New("语音服务未返回音频")
	}
	return samples, nil
}

// decodePCMFrame 解析一帧音频：前 4 字节为大端 seq，其后为小端 int16 采样。
func decodePCMFrame(frame []byte) []float32 {
	if len(frame) < 4 {
		return nil
	}
	payload := frame[4:]
	n := len(payload) / 2
	out := make([]float32, 0, n)
	for i := 0; i < n; i++ {
		v := int16(binary.LittleEndian.Uint16(payload[i*2:]))
		out = append(out, float32(v)/32768)
	}
	return out
}

// voiceLabel 返回音色的中文或英文名称。
func voiceLabel(v webTTSVoice) string {
	if n := v.NameI18N["zh"]; n != "" {
		return n
	}
	if n := v.NameI18N["zh_CN"]; n != "" {
		return n
	}
	if n := v.NameI18N["en"]; n != "" {
		return n
	}
	if n := v.NameI18N["en_US"]; n != "" {
		return n
	}
	if v.VoiceID != "" {
		return v.VoiceID
	}
	return strings.TrimSpace(v.Gender)
}
