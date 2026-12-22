package model

import (
	"strings"
	"testing"
)

func TestToneBlockInjectDefaultsAndReplacement(t *testing.T) {
	if ToneBlock("", false) != "" || ToneBlock("", true) != "" {
		t.Fatal("default tone must not inject anything")
	}
	if WithToneBlock("", "  hello ") != "hello" {
		t.Fatal("empty block should leave visible text unchanged")
	}
	block := ToneBlock("professional", false)
	if !HasToneBlock(block) || !strings.HasPrefix(block, ToneBlockStart) || !strings.HasSuffix(block, ToneBlockEnd) {
		t.Fatalf("tone block missing markers: %q", block)
	}
	for _, want := range []string{ToneBasePrompt, "【专业可靠】", "资深顾问"} {
		if !strings.Contains(block, want) {
			t.Fatalf("professional block missing %q", want)
		}
	}
	if strings.Contains(block, "以下设定替换之前的语气。") {
		t.Fatal("initial block must not say replacement")
	}
	rep := ToneBlock("friendly", true)
	if !strings.Contains(rep, "以下设定替换之前的语气。") || !strings.Contains(rep, ToneBasePrompt) || !strings.Contains(rep, "【亲和友善】") {
		t.Fatalf("replacement block malformed: %q", rep)
	}
	raw := WithToneBlock(block, "我的问题")
	if got := StripToneBlocks(raw); got != "我的问题" {
		t.Fatalf("StripToneBlocks = %q", got)
	}
	if got := ToneIDFromMessage(raw); got != "professional" {
		t.Fatalf("ToneIDFromMessage = %q", got)
	}
	// All six presets must round-trip and carry their exact name heading.
	for _, opt := range ToneOptions {
		if opt.ID == "" {
			continue
		}
		if !IsValidTone(opt.ID) || ToneName(opt.ID) != opt.Name {
			t.Fatalf("option %+v not discoverable", opt)
		}
		b := ToneBlock(opt.ID, false)
		if !strings.Contains(b, "【"+opt.Name+"】") || !strings.Contains(b, ToneBasePrompt) {
			t.Fatalf("preset %s incomplete", opt.ID)
		}
		if id := ToneIDFromMessage(WithToneBlock(b, "x")); id != opt.ID {
			t.Fatalf("preset %s detected as %s", opt.ID, id)
		}
		if StripToneBlocks(WithToneBlock(b, "可见")) != "可见" {
			t.Fatalf("preset %s visible text leaked", opt.ID)
		}
	}
	// Editing a message that only carries a block still leaves nothing visible.
	if got := StripToneBlocks(block); got != "" {
		t.Fatalf("block-only strip = %q", got)
	}
	if !IsValidTone("") || IsValidTone("nope") {
		t.Fatal("IsValidTone validation wrong")
	}
}
