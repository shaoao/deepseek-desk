package service

import (
	"context"
	"errors"

	"deepmac/internal/transport"
)

var errDataUnsupported = errors.New(tr("当前连接不支持此操作"))

// DataPrivacy reads the account's "数据用于优化体验" setting from the server.
func (s *Service) DataPrivacy(ctx context.Context) (bool, error) {
	dm, ok := s.tr.(transport.DataManager)
	if !ok {
		return false, errDataUnsupported
	}
	return dm.TrainingAllowed(ctx)
}

// SetDataPrivacy updates the account's "数据用于优化体验" setting on the server.
func (s *Service) SetDataPrivacy(ctx context.Context, allowed bool) error {
	dm, ok := s.tr.(transport.DataManager)
	if !ok {
		return errDataUnsupported
	}
	return dm.SetTrainingAllowed(ctx, allowed)
}

// SharedLinks fetches one page of the account's public share links.
func (s *Service) SharedLinks(ctx context.Context, count int, before float64) ([]transport.ShareLinkItem, error) {
	dm, ok := s.tr.(transport.DataManager)
	if !ok {
		return nil, errDataUnsupported
	}
	return dm.ListSharedLinks(ctx, count, before)
}

// DeleteSharedLink revokes a public share link and returns the server's
// DeleteShareErrorCode (0 OK, 1 not found, 2 multiple deleted).
func (s *Service) DeleteSharedLink(ctx context.Context, shareID string) (int, error) {
	dm, ok := s.tr.(transport.DataManager)
	if !ok {
		return -1, errDataUnsupported
	}
	return dm.DeleteSharedLink(ctx, shareID)
}

// RequestHistoryExport asks the server to prepare a full history export and
// returns the ExportAllDataErrorCode (0 OK, 1 rate limited).
func (s *Service) RequestHistoryExport(ctx context.Context) (int, error) {
	dm, ok := s.tr.(transport.DataManager)
	if !ok {
		return -1, errDataUnsupported
	}
	return dm.RequestExport(ctx)
}

// HistoryExportStatus reads the account's current history export state.
func (s *Service) HistoryExportStatus(ctx context.Context) (transport.ExportInfo, error) {
	dm, ok := s.tr.(transport.DataManager)
	if !ok {
		return transport.ExportInfo{}, errDataUnsupported
	}
	return dm.ExportStatus(ctx)
}

// LoginDevices lists the devices currently signed in to the account.
func (s *Service) LoginDevices(ctx context.Context) ([]transport.LoginDevice, error) {
	dm, ok := s.tr.(transport.DeviceManager)
	if !ok {
		return nil, errDataUnsupported
	}
	return dm.ListLoginDevices(ctx)
}

// RevokeLoginDevice signs one device out remotely and returns the server's
// AuthTokenRevokeErrorCode (0 OK, 1 current device, 2 protected).
func (s *Service) RevokeLoginDevice(ctx context.Context, tokenID string) (int, error) {
	dm, ok := s.tr.(transport.DeviceManager)
	if !ok {
		return -1, errDataUnsupported
	}
	return dm.RevokeLoginDevice(ctx, tokenID)
}
