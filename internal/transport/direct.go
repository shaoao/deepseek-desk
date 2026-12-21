package transport

import (
	"context"

	"deepmac/internal/model"
)

// DirectTransport is the optional raw-HTTP path. It is deliberately disabled
// in this build: requests would leave from a non-browser client, which raises
// DeepSeek's risk-control scrutiny and would require moving cookies out of
// WebKit into Go — both contrary to DeepMac's default security posture. The
// type exists so the setting can be presented honestly and the Transport
// boundary stays testable.
//
// Every method returns a sanitized ErrProtocol explaining that direct mode is
// not available; callers must fall back to BridgeTransport.
type DirectTransport struct{}

// NewDirect returns the disabled experimental transport.
func NewDirect() *DirectTransport { return &DirectTransport{} }

func (d *DirectTransport) Name() string { return "direct" }

func directErr(op string) error {
	return &Error{
		Kind:   ErrProtocol,
		Op:     op,
		Detail: "direct mode is experimental and disabled in this build; using the in-page bridge avoids extra risk-control friction",
	}
}

func (d *DirectTransport) CurrentUser(ctx context.Context) (model.User, error) {
	return model.User{}, directErr("current_user")
}

func (d *DirectTransport) FetchSessions(ctx context.Context, cursor *model.Cursor, limit int) (SessionPage, error) {
	return SessionPage{}, directErr("fetch_sessions")
}

func (d *DirectTransport) FetchHistory(ctx context.Context, sessionID string) (History, error) {
	return History{}, directErr("fetch_history")
}

func (d *DirectTransport) CreateSession(ctx context.Context) (model.Session, error) {
	return model.Session{}, directErr("create_session")
}

func (d *DirectTransport) DeleteSession(ctx context.Context, sessionID string) error {
	return directErr("delete_session")
}

func (d *DirectTransport) RenameSession(ctx context.Context, sessionID, title string) error {
	return directErr("rename_session")
}

func (d *DirectTransport) Complete(ctx context.Context, req CompletionRequest) (Stream, error) {
	return nil, directErr("complete")
}

func (d *DirectTransport) StopStream(ctx context.Context, sessionID, responseMessageID string) error {
	return directErr("stop_stream")
}

func (d *DirectTransport) Logout(ctx context.Context) error { return directErr("logout") }
