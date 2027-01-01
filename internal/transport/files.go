package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
)

// FetchFileBytes downloads an attachment (image preview or raw file) through
// the logged-in page. The helper refreshes the signed path via the account's
// file API first, then fetches from the file service the web client uses.
func (b *BridgeTransport) FetchFileBytes(ctx context.Context, fileID, signedPath string, image bool) ([]byte, error) {
	const op = "file"
	if err := b.inject(ctx, op); err != nil {
		return nil, err
	}
	kind := "raw"
	if image {
		kind = "image"
	}
	raw, err := b.evalString(ctx, op, "return await window.__deepmac.file("+jsStringLit(fileID)+","+jsStringLit(signedPath)+","+jsStringLit(kind)+")")
	if err != nil {
		return nil, err
	}
	var r struct {
		OK     bool   `json:"ok"`
		B64    string `json:"b64"`
		Code   int    `json:"code"`
		Status int    `json:"status"`
		Net    bool   `json:"net"`
		HTML   bool   `json:"html"`
		Big    bool   `json:"big"`
		Auth   bool   `json:"auth"`
	}
	if json.Unmarshal([]byte(raw), &r) != nil {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "malformed file reply"}
	}
	if r.Big {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "file too large"}
	}
	if r.Auth || r.Code == 40002 || r.Code == 40003 {
		return nil, &Error{Kind: ErrAuth, Op: op, Status: r.Status, Code: r.Code}
	}
	if r.Net {
		return nil, &Error{Kind: ErrNetwork, Op: op, Detail: "file network error"}
	}
	if !r.OK || r.B64 == "" {
		return nil, &Error{Kind: ErrNetwork, Op: op, Status: r.Status, Code: r.Code, Detail: "file unavailable"}
	}
	if len(r.B64) > 8<<20 {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "file too large"}
	}
	data, err := base64.StdEncoding.DecodeString(r.B64)
	if err != nil {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "bad file encoding"}
	}
	return data, nil
}

// RefreshFileURL gets a fresh signed download URL for an attachment from the
// account's file API. The returned URL points at the file service and opens
// in the default browser/system viewer without needing local cookies.
func (b *BridgeTransport) RefreshFileURL(ctx context.Context, fileID, signedPath string) (string, error) {
	const op = "file"
	if err := b.inject(ctx, op); err != nil {
		return "", err
	}
	raw, err := b.evalString(ctx, op, "return await window.__deepmac.fileURL("+jsStringLit(fileID)+","+jsStringLit(signedPath)+")")
	if err != nil {
		return "", err
	}
	var r struct {
		OK   bool   `json:"ok"`
		URL  string `json:"url"`
		Code int    `json:"code"`
		Auth bool   `json:"auth"`
	}
	if json.Unmarshal([]byte(raw), &r) != nil {
		return "", &Error{Kind: ErrProtocol, Op: op, Detail: "malformed file url reply"}
	}
	if r.Auth || r.Code == 40002 || r.Code == 40003 {
		return "", &Error{Kind: ErrAuth, Op: op, Code: r.Code}
	}
	if !r.OK || r.URL == "" {
		return "", &Error{Kind: ErrNetwork, Op: op, Detail: "file url unavailable"}
	}
	return r.URL, nil
}
