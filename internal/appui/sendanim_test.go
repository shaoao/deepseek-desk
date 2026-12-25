package appui

import (
	"strings"
	"testing"
	"time"
)

func TestSendAnimStylesAreCompleteAndUnique(t *testing.T) {
	if len(sendAnimStyles) != 5 {
		t.Fatalf("want 5 send animations, got %d", len(sendAnimStyles))
	}
	seen := map[string]bool{}
	for _, st := range sendAnimStyles {
		if st.ID == "" || st.Name == "" || len([]rune(st.Desc)) < 12 {
			t.Errorf("incomplete style metadata: %+v", st)
		}
		if seen[st.ID] {
			t.Errorf("duplicate style id %q", st.ID)
		}
		seen[st.ID] = true
		if sendAnimDuration(st.ID) < 600*time.Millisecond {
			t.Errorf("style %s is too short to read", st.ID)
		}
		if got := sendAnimIndex(st.ID); sendAnimStyles[got].ID != st.ID {
			t.Errorf("index roundtrip failed for %s: got %d", st.ID, got)
		}
	}
	if normalizeSendAnim("") != defaultSendAnimID || normalizeSendAnim("nope") != defaultSendAnimID {
		t.Fatalf("unknown/empty style should fall back to %q", defaultSendAnimID)
	}
	if normalizeSendAnim("confetti") != "confetti" {
		t.Fatalf("known style not preserved")
	}
}

func TestWelcomeGreetingUsesNameAndTimeOfDay(t *testing.T) {
	base := time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)
	seen := map[string]bool{}
	for hour := 0; hour < 24; hour++ {
		g := welcomeGreeting(base.Add(time.Duration(hour)*time.Hour), "小奥")
		if !strings.Contains(g, "小奥") {
			t.Errorf("hour %d greeting %q lost the user name", hour, g)
		}
		seen[g] = true
	}
	if len(seen) < 5 {
		t.Errorf("expected time-of-day variants, got %d: %v", len(seen), seen)
	}
	if g := welcomeGreeting(base, "  "); !strings.Contains(g, "朋友") {
		t.Errorf("empty name should use 朋友, got %q", g)
	}
	long := welcomeGreeting(base, "一二三四五六七八九十")
	if !strings.Contains(long, "一二三四五六七八…") {
		t.Errorf("long name should be truncated, got %q", long)
	}
}

func TestFormatStatSeconds(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{7.23, "7.23 秒"},
		{59.9, "59.90 秒"},
		{60, "1 分 00.0 秒"},
		{75.4, "1 分 15.4 秒"},
		{1362.04, "22 分 42.0 秒"},
	}
	for _, c := range cases {
		if got := formatStatSeconds(c.in); got != c.want {
			t.Errorf("formatStatSeconds(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSendParticleGlyphs(t *testing.T) {
	if got := sendParticleGlyphs("", 12); len(got) == 0 {
		t.Fatal("empty text should still provide fallback sparkles")
	}
	text := "你好呀，今天也想和你聊聊星星"
	got := sendParticleGlyphs(text, 12)
	if len(got) != 12 {
		t.Fatalf("want 12 particles, got %d", len(got))
	}
	if len(sendParticleGlyphs("短", 12)) != 1 {
		t.Fatal("short text should keep all glyphs")
	}
}
