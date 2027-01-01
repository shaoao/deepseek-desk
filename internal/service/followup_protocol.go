package service

import "deepmac/internal/model"

// followupTaskBlockLocked returns the hidden follow-up suggestion instruction
// appended to outgoing messages while 追问建议 is enabled. Must be called with
// s.mu held.
func (s *Service) followupTaskBlockLocked() string {
	if !s.settings.FollowUps {
		return ""
	}
	return model.FollowupTaskBlock()
}

// appendTrailingTasks applies the hidden follow-up task before the memory
// maintenance task so memory ops stay the very last block in the prompt.
func (s *Service) appendTrailingTasks(prompt string) string {
	if task := s.followupTaskBlockLocked(); task != "" {
		prompt = model.WithTrailingHidden(task, prompt)
	}
	if task := s.memoryOpsTaskBlockLocked(); task != "" {
		prompt = model.WithTrailingHidden(task, prompt)
	}
	return prompt
}
