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
	return s.demoStream("", answer, false)
}

// DemoStreamThink is DemoStream with a leading reasoning fragment, used by the
// frame-time harness to cover long thinking blocks next to a streaming answer.
func (s *Service) DemoStreamThink(think, answer string) bool {
	return s.demoStream(think, answer, false)
}

// DemoStreamLongThink pre-fills a long reasoning trace in the streaming
// message and then streams the answer, simulating the slowest visible state
// (a huge thinking block already on screen while new tokens arrive).
func (s *Service) DemoStreamLongThink(think, answer string) bool {
	return s.demoStream(think, answer, true)
}

func (s *Service) demoStream(think, answer string, prefillThink bool) bool {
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
	if prefillThink && think != "" {
		list[len(list)-1].Fragments = []model.Fragment{{Type: model.FragThink, Content: think, ElapsedSecs: 2.4}}
	}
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
		ticker := time.NewTicker(22 * time.Millisecond)
		defer ticker.Stop()
		step := func(runes []rune, idx int, typ string, per int, i *int) bool {
			if *i >= len(runes) {
				return true
			}
			n := per
			if *i+n > len(runes) {
				n = len(runes) - *i
			}
			chunk := string(runes[*i : *i+n])
			*i += n
			s.mu.Lock()
			if m := s.findMessageLocked(sessionID, active.assistLocalID); m != nil {
				applyFragment(m, transport.StreamEvent{
					Index: idx, FragTyp: typ, Op: "append", Text: chunk,
				})
			}
			s.mu.Unlock()
			s.changed()
			return *i >= len(runes)
		}
		thinkRunes := []rune(think)
		answerRunes := []rune(answer)
		ti, ai := 0, 0
		if prefillThink {
			ti = len(thinkRunes)
		}
		for ti < len(thinkRunes) || ai < len(answerRunes) {
			select {
			case <-ctx.Done():
				s.finalizeTurn(active, sessionID, nil)
				return
			case <-ticker.C:
				if ti < len(thinkRunes) {
					step(thinkRunes, 0, model.FragThink, 4, &ti)
				} else {
					step(answerRunes, 1, model.FragResponse, 2, &ai)
				}
			}
		}
		if sessionID != "" {
			s.persist(sessionID)
		}
		s.finalizeTurn(active, sessionID, nil)
	}()
	return true
}

// DemoIncomplete appends a synthetic unfinished answer (cut mid-code with a
// server hint) so the problem banner and 继续生成 button can be previewed
// offline. It never streams or touches the network.
func (s *Service) DemoIncomplete(answer, issue, finishReason string) bool {
	s.mu.Lock()
	if s.active != nil && s.active.running {
		s.mu.Unlock()
		return false
	}
	sessionID := s.current
	s.localSeq++
	uID := fmt.Sprintf("demo-u-%d", s.localSeq)
	aID := fmt.Sprintf("demo-a-%d", s.localSeq)
	now := model.NowMillis()
	list := append(s.msgs[sessionID],
		model.Message{
			ID: uID, Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now,
			Fragments: []model.Fragment{{Type: model.FragRequest, Content: "演示：回答被中断时的问题提示与继续生成"}},
		},
		model.Message{
			ID: aID, ParentID: uID, Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now + 1,
			FinishReason: finishReason, Issue: issue, IssueKind: "warning",
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: answer}},
		},
	)
	s.msgs[sessionID] = list
	s.mu.Unlock()
	s.changed()
	return true
}
