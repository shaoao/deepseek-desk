package appui

import "testing"

func TestReleaseItemHeadSplitsShortLead(t *testing.T) {
	head, body := releaseItemHead("修复侧栏渐隐：恢复柔和渐变与底色一致")
	if head != "修复侧栏渐隐" || body != "恢复柔和渐变与底色一致" {
		t.Fatalf("unexpected split: head=%q body=%q", head, body)
	}
	head, body = releaseItemHead("这句话没有冒号可以拆分")
	if head != "" || body != "这句话没有冒号可以拆分" {
		t.Fatalf("colon-less item should stay one paragraph, got head=%q body=%q", head, body)
	}
	long := "这是一个特别特别长的前缀用来确认超过二十六个字的时候不会把小标题硬拆出来：正文"
	head, body = releaseItemHead(long)
	if head != "" || body != long {
		t.Fatalf("long lead should stay unsplit, got head=%q body=%q", head, body)
	}
	if h, _ := releaseItemHead("：只有正文"); h != "" {
		t.Fatalf("empty lead should not become headline, got %q", h)
	}
}

func TestLatestReleaseNotesUseCurrentVersion(t *testing.T) {
	if len(releaseNotes) == 0 {
		t.Fatal("release notes should not be empty")
	}
	if releaseNotes[0].Version != Version {
		t.Fatalf("top release note version = %q, want current %q", releaseNotes[0].Version, Version)
	}
	for _, rel := range releaseNotes {
		if len(rel.Items) == 0 {
			t.Errorf("version %s has no items", rel.Version)
		}
	}
}
