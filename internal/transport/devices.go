package transport

import (
	"context"
	"encoding/json"
	"strings"
)

// DeviceManager covers the account's signed-in device controls shown in the
// web client's Settings → Account → 登录设备管理:
//
//	GET  /api/v0/users/auth_token/list    list devices holding a login token
//	POST /api/v0/users/auth_token/revoke  sign one other device out
type DeviceManager interface {
	ListLoginDevices(ctx context.Context) ([]LoginDevice, error)
	RevokeLoginDevice(ctx context.Context, tokenID string) (int, error)
}

// LoginDeviceLabel is the optional badge a device carries (for example
// "Harness" or "开放平台"). Style "primary" renders as the blue tag in the
// web client; anything else renders as the neutral tag.
type LoginDeviceLabel struct {
	Style string
	Text  string
}

// LoginDevice is one entry of /api/v0/users/auth_token/list.
type LoginDevice struct {
	TokenID        string
	IsCurrent      bool
	Label          *LoginDeviceLabel
	ClientPlatform string
	DeviceName     string
	OS             string
	CreatedAt      float64 // unix seconds; 0 when the server sends null
}

// ListLoginDevices returns the devices currently signed in to the account.
func (b *BridgeTransport) ListLoginDevices(ctx context.Context) ([]LoginDevice, error) {
	const op = "auth_token_list"
	r, err := b.callAPIAny(ctx, op, `window.__deepmac.getJSON("/api/v0/users/auth_token/list")`)
	if err != nil {
		return nil, err
	}
	if r.Code != 0 {
		return nil, &Error{Kind: ErrProtocol, Op: op, Status: r.Status, Code: r.Code, Detail: "business error"}
	}
	var data struct {
		Tokens []struct {
			TokenID   flexString `json:"token_id"`
			IsCurrent bool       `json:"is_current"`
			Label     *struct {
				Style flexString `json:"style"`
				Text  flexString `json:"text"`
			} `json:"label"`
			ClientPlatform flexString `json:"client_platform"`
			DeviceName     flexString `json:"device_name"`
			OS             flexString `json:"os"`
			CreatedAt      flexFloat  `json:"created_at"`
		} `json:"auth_tokens"`
	}
	if len(r.Data) == 0 || json.Unmarshal(r.Data, &data) != nil {
		return nil, &Error{Kind: ErrProtocol, Op: op, Detail: "malformed device list"}
	}
	out := make([]LoginDevice, 0, len(data.Tokens))
	for _, t := range data.Tokens {
		id := strings.TrimSpace(t.TokenID.String())
		if id == "" {
			continue
		}
		d := LoginDevice{
			TokenID:        id,
			IsCurrent:      t.IsCurrent,
			ClientPlatform: strings.TrimSpace(t.ClientPlatform.String()),
			DeviceName:     strings.TrimSpace(t.DeviceName.String()),
			OS:             strings.TrimSpace(t.OS.String()),
			CreatedAt:      float64(t.CreatedAt),
		}
		if t.Label != nil {
			if txt := strings.TrimSpace(t.Label.Text.String()); txt != "" {
				d.Label = &LoginDeviceLabel{
					Style: strings.ToLower(strings.TrimSpace(t.Label.Style.String())),
					Text:  txt,
				}
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// RevokeLoginDevice signs the device holding tokenID out of the account and
// returns the server's AuthTokenRevokeErrorCode: 0 OK, 1 the current device
// cannot be revoked here, 2 protected (the current device signed in less
// than 12 hours ago, so other devices cannot be revoked yet).
func (b *BridgeTransport) RevokeLoginDevice(ctx context.Context, tokenID string) (int, error) {
	if strings.TrimSpace(tokenID) == "" {
		return -1, &Error{Kind: ErrProtocol, Op: "auth_token_revoke", Detail: "missing token id"}
	}
	body, err := json.Marshal(map[string]string{"token_id": tokenID})
	if err != nil {
		return -1, &Error{Kind: ErrProtocol, Op: "auth_token_revoke", Detail: "encode request"}
	}
	r, err := b.callAPIAny(ctx, "auth_token_revoke",
		`window.__deepmac.postJSON("/api/v0/users/auth_token/revoke", `+string(body)+`)`)
	if err != nil {
		return -1, err
	}
	return r.Code, nil
}
