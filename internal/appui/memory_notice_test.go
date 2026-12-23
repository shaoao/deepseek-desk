package appui

import (
	"testing"

	"deepmac/internal/service"
)

func TestMemoryNoticeLabelCombinesCounts(t *testing.T) {
	got := memoryNoticeLabel(service.Snapshot{MemoryRemembered: 2, MemoryUpdated: 1, MemoryForgotten: 3})
	want := "已记住 2 条 · 已更新 1 条 · 已忘掉 3 条"
	if got != want {
		t.Fatalf("label = %q, want %q", got, want)
	}
	if memoryNoticeLabel(service.Snapshot{}) != "" {
		t.Fatal("empty notice should produce no label")
	}
	if hasMemoryNotice(service.Snapshot{}) {
		t.Fatal("empty snapshot should have no memory notice")
	}
	if !hasMemoryNotice(service.Snapshot{MemoryForgotten: 1}) {
		t.Fatal("forgotten count should count as a notice")
	}
}
