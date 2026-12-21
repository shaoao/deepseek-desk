package service

import (
	"context"
	"fmt"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

// DemoStream appends a synthetic streaming turn to the current conversation
// and plays a canned answer at a steady pace. It never touches the network:
// it exists for offline animation previews and for the UI frame-time harness
// (-perf), and goes through the same message/state path as a real completion.
func (s *Service) DemoStream(answer string) bool {
	s.mu.Lock()
	if s.active != nil && s.active.running {
		s.mu.Unlock()
		return false
	}
	sessionID := s.current
	s.localSeq++
	uID := fmt.Sprintf("local-u-%d", s.localSeq)
	aID := fmt.Sprintf("local-a-%d", s.localSeq)
	now := model.NowMillis()
	list := append(s.msgs[sessionID],
		model.Message{
			ID: uID, Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now,
			Fragments: []model.Fragment{{Type: model.FragRequest, Content: "演示：流式渲染一段包含公式、代码与表格的回答"}},
		},
		model.Message{
			ID: aID, ParentID: uID, Role: model.RoleAssistant, Status: model.StatusStream, CreatedAt: now + 1,
		},
	)
	s.msgs[sessionID] = list
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeStream{
		sessionID:     sessionID,
		userLocalID:   uID,
		assistLocalID: aID,
		cancel:        cancel,
		running:       true,
	}
	s.active = active
	s.notice, s.noticeKind = "", ""
	s.mu.Unlock()
	s.changed()

	go func() {
		runes := []rune(answer)
		ticker := time.NewTicker(22 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; i < len(runes); {
			select {
			case <-ctx.Done():
				s.finalizeTurn(active, sessionID, nil)
				return
			case <-ticker.C:
				n := 2
				if i+n > len(runes) {
					n = len(runes) - i
				}
				chunk := string(runes[i : i+n])
				i += n
				s.mu.Lock()
				if m := s.findMessageLocked(sessionID, active.assistLocalID); m != nil {
					applyFragment(m, transport.StreamEvent{
						Index: 0, FragTyp: model.FragResponse, Op: "append", Text: chunk,
					})
				}
				s.mu.Unlock()
				s.changed()
			}
		}
		if sessionID != "" {
			s.persist(sessionID)
		}
		s.finalizeTurn(active, sessionID, nil)
	}()
	return true
}
