package transport

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// DataManager covers the account's privacy and data controls in
// Settings → Data, matching the web client's APIs:
//
//	GET  /api/v0/users/settings          training_allowed
//	POST /api/v0/users/update_settings   {training_allowed}
//	GET  /api/v0/share/list              shares (paginated by lte_date)
//	POST /api/v0/share/delete            {share_id}
//	GET  /api/v0/export_all              request a full history export
//	GET  /api/v0/download_export_history export state / download links
type DataManager interface {
	TrainingAllowed(ctx context.Context) (bool, error)
	SetTrainingAllowed(ctx context.Context, allowed bool) error
	ListSharedLinks(ctx context.Context, count int, before float64) ([]ShareLinkItem, error)
	DeleteSharedLink(ctx context.Context, shareID string) (int, error)
	RequestExport(ctx context.Context) (int, error)
	ExportStatus(ctx context.Context) (ExportInfo, error)
}

// ShareLinkItem is one public share link returned by /api/v0/share/list.
type ShareLinkItem struct {
	ShareID       string  `json:"share_id"`
	CreatedAt     float64 `json:"created_at"` // unix seconds, as the server sends it
	ChatSessionID string  `json:"chat_session_id,omitempty"`
	Hint          string  `json:"hint"`
}

// ExportInfo is the state of the account's history export. Status is one of
// "EMPTY" (no export or expired), "PENDING" (being prepared) or "FINISHED".
type ExportInfo struct {
	Status      string
	DownloadURL string
	LegacyURL   string
	ExportAt    int64 // unix milliseconds
	ExpireAt    int64 // unix milliseconds
}

// flexFloat decodes a number sent as a JSON number, numeric string or null.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	t := strings.TrimSpace(string(b))
	if t == "" || t == "null" {
		*f = 0
		return nil
	}
	if t[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		t = strings.TrimSpace(s)
		if t == "" {
			*f = 0
			return nil
		}
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return err
	}
	*f = flexFloat(v)
	return nil
}

// callAPIAny is callAPI but returns 2xx replies with a non-zero business code
// to the caller, since several data endpoints use biz_code as payload
// (export status NO_TASK/EXPIRED, share delete codes). Network errors and 5xx
// replies are still retried, and auth codes become ErrAuth.
func (b *BridgeTransport) callAPIAny(ctx context.Context, op, expr string) (jsReply, error) {
	var last error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			b.Metrics.Retries.Add(1)
			if err := sleepCtx(ctx, backoffDelay(attempt-1, last)); err != nil {
				if ctx.Err() == context.DeadlineExceeded {
					return jsReply{}, &Error{Kind: ErrTimeout, Op: op}
				}
				return jsReply{}, &Error{Kind: ErrCanceled, Op: op}
			}
		}
		r, err := b.callOnce(ctx, op, expr)
		if err != nil {
			last = err
			if !retryable(err) {
				return jsReply{}, err
			}
			continue
		}
		if r.Net || r.Status == 0 {
			last = &Error{Kind: ErrNetwork, Op: op}
			continue
		}
		if r.Status >= 500 {
			last = ClassifyHTTP(op, r.Status, r.Code)
			continue
		}
		if r.Status >= 200 && r.Status < 300 {
			if r.Code != 0 && AuthCodeSet[r.Code] {
				return jsReply{}, &Error{Kind: ErrAuth, Op: op, Status: r.Status, Code: r.Code}
			}
			return r, nil
		}
		return jsReply{}, ClassifyHTTP(op, r.Status, r.Code)
	}
	if last == nil {
		last = &Error{Kind: ErrUnknown, Op: op}
	}
	return jsReply{}, last
}

// TrainingAllowed reads whether the account allows chat content to improve
// DeepSeek (GET /api/v0/users/settings → biz_data.training_allowed).
func (b *BridgeTransport) TrainingAllowed(ctx context.Context) (bool, error) {
	const op = "users_settings"
	r, err := b.callAPI(ctx, op, `window.__deepmac.getJSON("/api/v0/users/settings")`)
	if err != nil {
		return false, err
	}
	var data struct {
		TrainingAllowed *bool `json:"training_allowed"`
	}
	if len(r.Data) == 0 || json.Unmarshal(r.Data, &data) != nil || data.TrainingAllowed == nil {
		return false, &Error{Kind: ErrProtocol, Op: op, Detail: "missing training_allowed"}
	}
	return *data.TrainingAllowed, nil
}

// SetTrainingAllowed updates the account's data-optimization setting
// (POST /api/v0/users/update_settings).
func (b *BridgeTransport) SetTrainingAllowed(ctx context.Context, allowed bool) error {
	body := `{"training_allowed":` + strconv.FormatBool(allowed) + `}`
	_, err := b.callAPI(ctx, "update_users_settings",
		`window.__deepmac.postJSON("/api/v0/users/update_settings", `+body+`)`)
	return err
}

// ListSharedLinks fetches one page of the account's public share links. Pass
// before = 0 for the first page, then the previous page's last CreatedAt.
func (b *BridgeTransport) ListSharedLinks(ctx context.Context, count int, before float64) ([]ShareLinkItem, error) {
	const op = "share_list"
	if count <= 0 {
		count = 20
	}
	path := "/api/v0/share/list?count=" + strconv.Itoa(count)
	if before > 0 {
		path += "&lte_date=" + strconv.FormatFloat(before, 'f', -1, 64)
	}
	r, err := b.callAPI(ctx, op, "window.__deepmac.getJSON("+jsStringLit(path)+")")
	if err != nil {
		return nil, err
	}
	var data struct {
		Shares []struct {
			ShareID       flexString `json:"share_id"`
			CreatedAt     flexFloat  `json:"created_at"`
			ChatSessionID flexString `json:"chat_session_id"`
			Hint          flexString `json:"hint"`
		} `json:"shares"`
	}
	if len(r.Data) == 0 || json.Unmarshal(r.Data, &data) != nil {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "malformed share list"}
	}
	out := make([]ShareLinkItem, 0, len(data.Shares))
	for _, s := range data.Shares {
		id := strings.TrimSpace(s.ShareID.String())
		if id == "" {
			continue
		}
		out = append(out, ShareLinkItem{
			ShareID:       id,
			CreatedAt:     float64(s.CreatedAt),
			ChatSessionID: s.ChatSessionID.String(),
			Hint:          s.Hint.String(),
		})
	}
	return out, nil
}

// DeleteSharedLink revokes a public share link and returns the server's
// DeleteShareErrorCode: 0 OK, 1 SHARE_NOT_FOUND, 2 MULTIPLE_SHARES_DELETED.
func (b *BridgeTransport) DeleteSharedLink(ctx context.Context, shareID string) (int, error) {
	body, err := json.Marshal(map[string]string{"share_id": shareID})
	if err != nil {
		return -1, &Error{Kind: ErrProtocol, Op: "share_delete", Detail: "encode request"}
	}
	r, err := b.callAPIAny(ctx, "share_delete",
		`window.__deepmac.postJSON("/api/v0/share/delete", `+string(body)+`)`)
	if err != nil {
		return -1, err
	}
	return r.Code, nil
}

// RequestExport asks DeepSeek to prepare a full history export. The returned
// code is the ExportAllDataErrorCode: 0 OK, 1 RATE_LIMIT.
func (b *BridgeTransport) RequestExport(ctx context.Context) (int, error) {
	r, err := b.callAPIAny(ctx, "export_all", `window.__deepmac.getJSON("/api/v0/export_all")`)
	if err != nil {
		return -1, err
	}
	return r.Code, nil
}

// ExportStatus reads the current history export state. biz_code 1 (NO_TASK)
// and 2 (EXPIRED) both mean EMPTY, as in the web client.
func (b *BridgeTransport) ExportStatus(ctx context.Context) (ExportInfo, error) {
	const op = "download_export_history"
	r, err := b.callAPIAny(ctx, op, `window.__deepmac.getJSON("/api/v0/download_export_history")`)
	if err != nil {
		return ExportInfo{}, err
	}
	if r.Code == 1 || r.Code == 2 {
		return ExportInfo{Status: "EMPTY"}, nil
	}
	if r.Code != 0 {
		return ExportInfo{}, &Error{Kind: ErrProtocol, Op: op, Status: r.Status, Code: r.Code, Detail: "business error"}
	}
	var data struct {
		Status          string     `json:"status"`
		HistoryDownload flexString `json:"history_download_url"`
		LegacyDownload  flexString `json:"legacy_history_download_url"`
		ExportedAt      flexFloat  `json:"exported_at"`
		ExpiresAt       flexFloat  `json:"expires_at"`
	}
	if len(r.Data) == 0 || json.Unmarshal(r.Data, &data) != nil {
		return ExportInfo{}, &Error{Kind: ErrProtocol, Op: op, Detail: "malformed export status"}
	}
	status := strings.ToUpper(strings.TrimSpace(data.Status))
	switch status {
	case "":
		status = "EMPTY"
	case "INIT", "CREATED", "PENDING":
		status = "PENDING"
	case "FINISHED":
		status = "FINISHED"
	default:
		status = "EMPTY"
	}
	return ExportInfo{
		Status:      status,
		DownloadURL: data.HistoryDownload.String(),
		LegacyURL:   data.LegacyDownload.String(),
		ExportAt:    secToMillis(float64(data.ExportedAt)),
		ExpireAt:    secToMillis(float64(data.ExpiresAt)),
	}, nil
}

// secToMillis converts server timestamps, which are unix seconds, to unix
// milliseconds. Values that are already in milliseconds pass through.
func secToMillis(v float64) int64 {
	if v <= 0 {
		return 0
	}
	if v > 1e12 {
		return int64(math.Round(v))
	}
	return int64(math.Round(v * 1000))
}
