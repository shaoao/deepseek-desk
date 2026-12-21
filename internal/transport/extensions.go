package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
)

// numericID renders an id as a JSON number when it is numeric, keeping
// non-numeric ids as strings (message ids are integers on the wire).
func numericID(id string) any {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return id
}

// Regenerate implements Regenerator.
func (b *BridgeTransport) Regenerate(ctx context.Context, req RegenerateRequest) (Stream, error) {
	if strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.ChildMessageID) == "" {
		return nil, &Error{Kind: ErrProtocol, Op: "regenerate", Detail: "missing session or message id"}
	}
	body := map[string]any{
		"chat_session_id":  req.SessionID,
		"child_message_id": numericID(req.ChildMessageID),
		"search_enabled":   req.Search,
		"thinking_enabled": req.Thinking,
	}
	if len(req.UserOptions) > 0 {
		body["user_options"] = req.UserOptions
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: "regenerate", Detail: "encode request"}
	}
	return b.newStream(ctx, "/api/v0/chat/regenerate", raw, req.SessionID), nil
}

// EditMessage implements Editor.
func (b *BridgeTransport) EditMessage(ctx context.Context, req EditRequest) (Stream, error) {
	if strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.MessageID) == "" {
		return nil, &Error{Kind: ErrProtocol, Op: "edit_message", Detail: "missing session or message id"}
	}
	refIDs := req.RefFileIDs
	if refIDs == nil {
		refIDs = []string{}
	}
	body := map[string]any{
		"chat_session_id":  req.SessionID,
		"message_id":       numericID(req.MessageID),
		"ref_file_ids":     refIDs,
		"prompt":           req.Prompt,
		"search_enabled":   req.Search,
		"thinking_enabled": req.Thinking,
		"action":           nil,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: "edit_message", Detail: "encode request"}
	}
	return b.newStream(ctx, "/api/v0/chat/edit_message", raw, req.SessionID), nil
}

// SendFeedback implements FeedbackSender.
func (b *BridgeTransport) SendFeedback(ctx context.Context, sessionID, messageID, feedbackType string) error {
	body, err := json.Marshal(map[string]any{
		"chat_session_id": sessionID,
		"message_id":      numericID(messageID),
		"feedback_type":   feedbackType,
	})
	if err != nil {
		return &Error{Kind: ErrProtocol, Op: "feedback", Detail: "encode request"}
	}
	expr := "window.__deepmac.postJSON(\"/api/v0/chat/message_feedback\", " + string(body) + ")"
	_, err = b.callAPI(ctx, "feedback", expr)
	return err
}

// Share implements Sharer and returns the created share id.
func (b *BridgeTransport) Share(ctx context.Context, sessionID string, messageIDs []string) (string, error) {
	ids := make([]any, 0, len(messageIDs))
	for _, id := range messageIDs {
		ids = append(ids, numericID(id))
	}
	body, err := json.Marshal(map[string]any{
		"chat_session_id": sessionID,
		"message_ids":     ids,
	})
	if err != nil {
		return "", &Error{Kind: ErrProtocol, Op: "share", Detail: "encode request"}
	}
	expr := "window.__deepmac.postJSON(\"/api/v0/share/create\", " + string(body) + ")"
	r, err := b.callAPI(ctx, "share", expr)
	if err != nil {
		return "", err
	}
	var data struct {
		ShareID flexString `json:"share_id"`
	}
	if json.Unmarshal(r.Data, &data) == nil && data.ShareID.String() != "" {
		return data.ShareID.String(), nil
	}
	return "", &Error{Kind: ErrProtocol, Op: "share", Detail: "missing share id"}
}

// UploadFile implements Uploader: it solves a PoW challenge for the upload
// endpoint, streams the bytes to the page in base64 chunks and returns the
// server file id.
func (b *BridgeTransport) UploadFile(ctx context.Context, name, mime string, data []byte) (string, error) {
	const op = "upload_file"
	const target = "/api/v0/file/upload_file"
	if len(data) == 0 {
		return "", &Error{Kind: ErrProtocol, Op: op, Detail: "empty file"}
	}
	ch, err := b.PoWChallenge(ctx, target)
	if err != nil {
		return "", err
	}
	answer, err := SolvePow(ch)
	if err != nil {
		return "", &Error{Kind: ErrPoW, Op: op, Detail: "no solution"}
	}
	header, err := PowHeaderWithAnswer(ch, target, answer)
	if err != nil {
		return "", &Error{Kind: ErrPoW, Op: op, Detail: "encode header"}
	}
	if err := b.inject(ctx, op); err != nil {
		return "", err
	}
	raw, err := b.evalString(ctx, "upload_begin", "return await window.__deepmac.uploadBegin("+jsStringLit(name)+", "+jsStringLit(mime)+", "+jsStringLit(header)+")")
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(raw)
	if unq, uerr := strconv.Unquote(id); uerr == nil {
		id = unq
	}
	if id == "" {
		return "", &Error{Kind: ErrProtocol, Op: op, Detail: "missing upload id"}
	}
	// 1.5 MiB raw per chunk -> 2 MiB base64 strings.
	const chunkSize = 1536 * 1024
	for off := 0; off < len(data); off += chunkSize {
		if err := ctx.Err(); err != nil {
			return "", &Error{Kind: ErrCanceled, Op: op}
		}
		end := off + chunkSize
		if end > len(data) {
			end = len(data)
		}
		b64 := base64.StdEncoding.EncodeToString(data[off:end])
		if _, err := b.evalString(ctx, "upload_chunk", "return window.__deepmac.uploadChunk("+jsStringLit(id)+", "+jsStringLit(b64)+")"); err != nil {
			return "", err
		}
	}
	raw, err = b.evalString(ctx, "upload_finish", "return await window.__deepmac.uploadFinish("+jsStringLit(id)+")")
	if err != nil {
		return "", err
	}
	var r jsReply
	if raw == "" || json.Unmarshal([]byte(raw), &r) != nil {
		return "", &Error{Kind: ErrProtocol, Op: op, Detail: "malformed upload reply"}
	}
	if err := envelopeError(op, r); err != nil {
		return "", err
	}
	if fid := findFileID(r.Data, 0); fid != "" {
		return fid, nil
	}
	return "", &Error{Kind: ErrProtocol, Op: op, Detail: "missing file id"}
}

// findFileID walks a small JSON payload looking for the uploaded file id.
func findFileID(raw json.RawMessage, depth int) string {
	if len(raw) == 0 || depth > 4 {
		return ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"id", "file_id", "fileId"} {
		if v, ok := m[k]; ok {
			s := strings.TrimSpace(string(v))
			if s != "" && s != "null" {
				if s[0] == '"' {
					var str string
					if json.Unmarshal(v, &str) == nil && str != "" {
						return str
					}
				} else {
					var n json.Number
					if json.Unmarshal(v, &n) == nil && n.String() != "" {
						return n.String()
					}
					return s
				}
			}
		}
	}
	for _, k := range []string{"file", "biz_data", "data"} {
		if v, ok := m[k]; ok {
			if id := findFileID(v, depth+1); id != "" {
				return id
			}
		}
	}
	return ""
}

// TTSVoices implements VoiceProvider.
func (b *BridgeTransport) TTSVoices(ctx context.Context) ([]VoiceInfo, string, error) {
	expr := "window.__deepmac.getJSON(\"/api/v0/chat/tts/voices\")"
	r, err := b.callAPI(ctx, "tts_voices", expr)
	if err != nil {
		return nil, "", err
	}
	var data struct {
		Voices []struct {
			ID       flexString        `json:"voice_id"`
			NameI18n map[string]string `json:"name_i18n"`
			DescI18n map[string]string `json:"description_i18n"`
			Gender   string            `json:"gender"`
			IsDef    bool              `json:"is_default"`
		} `json:"voices"`
		DefaultVoice string `json:"default_voice_id"`
		CurrentVoice string `json:"current_voice_id"`
	}
	if json.Unmarshal(r.Data, &data) != nil {
		return nil, "", &Error{Kind: ErrProtocol, Op: "tts_voices", Detail: "unexpected voices payload"}
	}
	out := make([]VoiceInfo, 0, len(data.Voices))
	for _, v := range data.Voices {
		name := v.NameI18n["zh"]
		if name == "" {
			name = v.NameI18n["zh-CN"]
		}
		if name == "" {
			name = v.NameI18n["en"]
		}
		desc := v.DescI18n["zh"]
		if desc == "" {
			desc = v.DescI18n["en"]
		}
		out = append(out, VoiceInfo{ID: v.ID.String(), Name: name, Description: desc, Gender: v.Gender, IsDefault: v.IsDef})
	}
	return out, firstNonEmpty(data.CurrentVoice, data.DefaultVoice), nil
}

// SetVoice implements VoiceProvider.
func (b *BridgeTransport) SetVoice(ctx context.Context, voiceID string) error {
	body, _ := json.Marshal(map[string]string{"voice_id": voiceID})
	expr := "window.__deepmac.postJSON(\"/api/v0/chat/tts/voice\", " + string(body) + ")"
	_, err := b.callAPI(ctx, "set_voice", expr)
	return err
}
