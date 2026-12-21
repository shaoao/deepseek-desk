package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeBackend 是可编程的假 ChatBackend，用于在测试中驱动界面而不访问网络。
type fakeBackend struct {
	mu       sync.Mutex
	lastReq  ChatRequest
	streamFn func(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error)
	balance  *BalanceInfo
	balErr   error
	models   []ModelInfo
	modErr   error
}

func (f *fakeBackend) Stream(ctx context.Context, req ChatRequest, onDelta func(Delta)) (*ChatResult, error) {
	f.mu.Lock()
	f.lastReq = req
	fn := f.streamFn
	f.mu.Unlock()
	if fn == nil {
		return &ChatResult{Content: "你好，我是 DeepSeek。"}, nil
	}
	return fn(ctx, req, onDelta)
}

func (f *fakeBackend) Balance(ctx context.Context) (*BalanceInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.balErr != nil {
		return nil, f.balErr
	}
	if f.balance == nil {
		return &BalanceInfo{IsAvailable: true, Infos: []BalanceEntry{{Currency: "CNY", Total: "42.50", ToppedUp: "40.00", Granted: "2.50"}}}, nil
	}
	return f.balance, nil
}

func (f *fakeBackend) Models(ctx context.Context) ([]ModelInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.modErr != nil {
		return nil, f.modErr
	}
	if len(f.models) == 0 {
		return fallbackModels, nil
	}
	return f.models, nil
}

func (f *fakeBackend) request() ChatRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastReq
}

// waitFor 轮询等待条件成立，超时则让测试失败。
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

var errBoom = errors.New("boom")
