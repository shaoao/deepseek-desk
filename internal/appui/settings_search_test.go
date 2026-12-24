package appui

import "testing"

func TestSettingsSearchMatch(t *testing.T) {
	if got := settingsSearchMatch(""); got != nil {
		t.Fatalf("empty query should return nil, got %d", len(got))
	}
	if got := settingsSearchMatch("深色"); len(got) == 0 || got[0].Tab != "appearance" {
		t.Fatalf("expected appearance match for 深色, got %+v", got)
	}
	if got := settingsSearchMatch("mermaid"); len(got) == 0 || got[0].Title != "内容渲染器" {
		t.Fatalf("expected 内容渲染器 for mermaid, got %+v", got)
	}
	if got := settingsSearchMatch("不存在的设置xyz"); len(got) != 0 {
		t.Fatalf("expected 0 results, got %d", len(got))
	}
}
