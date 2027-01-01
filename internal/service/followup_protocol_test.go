package service

import (
	"strings"
	"testing"

	"deepmac/internal/model"
)

func TestAppendTrailingTasksOrderAndToggle(t *testing.T) {
	s := &Service{}
	prompt := s.appendTrailingTasks("用户问题")
	if prompt != "用户问题" {
		t.Fatalf("default should not append hidden tasks, got %q", prompt)
	}
	s.settings.FollowUps = true
	prompt = s.appendTrailingTasks("用户问题")
	if !strings.Contains(prompt, model.FollowupTaskStart) {
		t.Fatalf("expected followup task block")
	}
	if strings.Index(prompt, "用户问题") > strings.Index(prompt, model.FollowupTaskStart) {
		t.Fatalf("followup task must trail the user message")
	}
	if model.StripToneBlocks(prompt) != "用户问题" {
		t.Fatalf("visible text changed: %q", model.StripToneBlocks(prompt))
	}
	// When memory task is also active, memory stays last so its block remains
	// the very last thing the model sees.
	s.settings.MemoryEnabled = true
	prompt = s.appendTrailingTasks("用户问题")
	fi := strings.LastIndex(prompt, model.FollowupTaskStart)
	mi := strings.LastIndex(prompt, model.MemoryTaskStart)
	if fi < 0 || mi < 0 || fi > mi {
		t.Fatalf("order wrong: followup=%d memory=%d", fi, mi)
	}
}
