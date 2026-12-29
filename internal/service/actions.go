package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/transport"
)

// preservePreviousLocked appends a read-only snapshot of the message's
// current answer to its version history before it is regenerated. The
// snapshot carries its own synthetic id so UI state (copied check, keyed
// transitions) never collides with the live answer. When withAlt is set the
// legacy AltAnswer mirror is filled as well.
func (s *Service) preservePreviousLocked(m *model.Message, withAlt bool) {
	if len(m.Fragments) == 0 {
		return
	}
	snap := m.Clone()
	snap.AltAnswer = nil
	snap.Previous = nil
	snap.ID = fmt.Sprintf("%s:v%d", m.ID, len(m.Previous)+1)
	m.Previous = append(m.Previous, &snap)
	if withAlt {
		alt := snap.Clone()
		m.AltAnswer = &alt
	}
}

// Regenerate asks the server to regenerate the assistant answer assistantID
// in place, streaming the new answer into the same message row.
func (s *Service) Regenerate(sessionID, assistantID string) bool {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(assistantID) == "" {
		return false
	}
	rg, ok := s.tr.(transport.Regenerator)
	if !ok {
		s.SetNotice("warn", tr("当前连接不支持重新生成。"))
		return false
	}
	s.mu.Lock()
	if s.active != nil && s.active.running {
		s.mu.Unlock()
		return false
	}
	list := s.msgs[sessionID]
	idx := -1
	for i := range list {
		if list[i].ID == assistantID {
			idx = i
			break
		}
	}
	if idx < 0 || list[idx].Role != model.RoleAssistant || isLocalID(assistantID) {
		s.mu.Unlock()
		return false
	}
	m := &list[idx]
	// A failed or timed-out answer that never produced any content has no
	// server-side message to regenerate (the server dropped the turn). Retry
	// it as a fresh send of the same user prompt so retry actually works.
	if !messageHasContent(m) && (isLocalID(m.ID) || deadAssistantTurn(m)) {
		uIdx := firstUserIndexBefore(list, idx)
		if uIdx < 0 {
			s.mu.Unlock()
			return false
		}
		prompt := model.StripToneBlocks(list[uIdx].Text())
		var atts []OutAttachment
		for _, f := range list[uIdx].Fragments {
			if f.Type != "FILE" {
				continue
			}
			for _, fi := range f.Files {
				if fi.ID.String() == "" {
					continue
				}
				atts = append(atts, OutAttachment{
					ID: fi.ID.String(), Name: fi.FileName, Mime: fi.MimeType,
					Size: fi.FileSize, IsImage: fi.IsImage, Width: fi.Width, Height: fi.Height,
				})
			}
		}
		if prompt == "" && len(atts) == 0 {
			s.mu.Unlock()
			return false
		}
		s.msgs[sessionID] = append([]model.Message(nil), list[:uIdx]...)
		s.mu.Unlock()
		return s.SendWithAttachments(prompt, atts)
	}
	// Regenerating the first answer must keep both hidden tone and renderer
	// protocol settings. If the first user message predates either feature (or
	// came from web) and lacks a block that should be present now, re-send it
	// through edit_message so the server regenerates from the complete prompt.
	if pIdx := firstUserIndexBefore(list, idx); pIdx >= 0 && isFirstUserMessageLocked(list, pIdx) {
		raw := list[pIdx].Text()
		needTone := s.settings.Tone != "" && !model.HasToneBlock(raw)
		needRenderer := s.settings.ContentRenderers && s.rendererPrompt != nil && !model.HasRendererPrompt(raw)
		if needTone || needRenderer {
			if _, ok := s.tr.(transport.Editor); ok {
				uid := list[pIdx].ID
				visible := model.StripToneBlocks(raw)
				s.mu.Unlock()
				return s.editMessageInternal(sessionID, uid, visible, nil, true, true)
			}
		}
	}
	old := m.Clone()
	old.AltAnswer = nil
	if old.ID == assistantID {
		old.ID = assistantID + ":old"
	}
	// Preserve the previous answer read-only so the version pager in the
	// action bar can step back to it while the regenerated answer streams
	// into m.
	s.preservePreviousLocked(m, s.settings.KeepRegenCompare)
	m.Fragments = []model.Fragment{}
	m.Status = model.StatusStream
	m.Error = ""
	m.FinishReason = ""
	m.Issue = ""
	m.IssueKind = ""
	m.Feedback = ""
	m.Completed = false
	m.UsageBreakdown = nil
	m.AccumulatedTokenUsage = 0
	thinking, search := s.settings.Thinking, s.settings.Search
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeStream{
		sessionID:     sessionID,
		assistLocalID: assistantID,
		cancel:        cancel,
		running:       true,
		startedAt:     time.Now(),
		regenOld:      &old,
	}
	s.active = active
	s.notice, s.noticeKind = "", ""
	s.mu.Unlock()
	s.changed()
	go func() {
		stream, err := rg.Regenerate(ctx, transport.RegenerateRequest{
			SessionID:      sessionID,
			ChildMessageID: assistantID,
			Thinking:       thinking,
			Search:         search,
		})
		if err != nil {
			s.finalizeTurn(active, sessionID, err)
			return
		}
		s.consumeStream(ctx, active, stream, sessionID)
	}()
	return true
}

// EditMessage replaces the text (and optional attachments) of a user message
// and streams a fresh assistant answer after it. The user message is updated
// optimistically so the UI reacts immediately.
func (s *Service) EditMessage(sessionID, userMsgID, newText string, atts []OutAttachment) bool {
	newText = strings.TrimSpace(newText)
	if newText == "" && len(atts) == 0 {
		return false
	}
	return s.editMessageInternal(sessionID, userMsgID, newText, atts, false, false)
}

// isFirstUserMessageLocked reports whether idx is the first user turn.
func firstUserIndexBefore(list []model.Message, before int) int {
	for i := before - 1; i >= 0; i-- {
		if list[i].Role == model.RoleUser {
			return i
		}
	}
	return -1
}

func isFirstUserMessageLocked(list []model.Message, idx int) bool {
	for i := 0; i < idx && i < len(list); i++ {
		if list[i].Role == model.RoleUser {
			return false
		}
	}
	return true
}

func (s *Service) editMessageInternal(sessionID, userMsgID, newText string, atts []OutAttachment, keepCompare, allowEmpty bool) bool {
	newText = strings.TrimSpace(newText)
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(userMsgID) == "" {
		return false
	}
	if !allowEmpty && newText == "" && len(atts) == 0 {
		return false
	}
	ed, ok := s.tr.(transport.Editor)
	if !ok {
		s.SetNotice("warn", tr("当前连接不支持编辑消息。"))
		return false
	}
	s.mu.Lock()
	if s.active != nil && s.active.running {
		s.mu.Unlock()
		return false
	}
	list := s.msgs[sessionID]
	idx := -1
	for i := range list {
		if list[i].ID == userMsgID {
			idx = i
			break
		}
	}
	if idx < 0 || list[idx].Role != model.RoleUser || isLocalID(userMsgID) {
		s.mu.Unlock()
		return false
	}
	// Rewrite the user message fragments: REQUEST text, then FILE (if any).
	var files []model.FileInfo
	refIDs := make([]string, 0, len(atts))
	for _, a := range atts {
		refIDs = append(refIDs, a.ID)
		files = append(files, model.FileInfo{
			ID: model.FlexString(a.ID), FileName: a.Name, FileSize: a.Size,
			IsImage: a.IsImage, Width: a.Width, Height: a.Height, Status: "SUCCESS",
		})
	}
	user := &list[idx]
	// Preserve the hidden tone instruction attached to this message; editing
	// works on visible text only. Editing the first message when it predates
	// the tone feature re-attaches the currently selected tone.
	oldRaw := user.Text()
	hidden := model.ExtractHiddenBlocks(oldRaw)
	visibleNew := model.StripToneBlocks(newText)
	if isFirstUserMessageLocked(list, idx) {
		if !model.HasToneBlock(hidden) && s.settings.Tone != "" {
			tb := model.ToneBlock(s.settings.Tone, false)
			if hidden != "" {
				hidden = hidden + "\n\n" + tb
			} else {
				hidden = tb
			}
		}
		if s.settings.ContentRenderers && s.rendererPrompt != nil && !model.HasRendererPrompt(hidden) {
			if txt := strings.TrimSpace(s.rendererPrompt()); txt != "" {
				rb := model.RendererPromptBlock(txt)
				if hidden != "" {
					hidden = rb + "\n\n" + hidden
				} else {
					hidden = rb
				}
			}
		}
	}
	fullText := model.WithHiddenBlocks(hidden, visibleNew)
	if task := s.memoryOpsTaskBlockLocked(); task != "" {
		fullText = model.WithTrailingHidden(task, fullText)
	}
	frags := make([]model.Fragment, 0, 2)
	// Keep non-request fragments that are not FILE (e.g. older attachments
	// are replaced when new ones are supplied, otherwise preserved).
	oldFiles := []model.Fragment{}
	for _, f := range user.Fragments {
		if f.Type == "FILE" {
			oldFiles = append(oldFiles, f)
		}
	}
	if fullText == "" && len(atts) == 0 && len(oldFiles) == 0 {
		s.mu.Unlock()
		return false
	}
	if fullText != "" {
		frags = append(frags, model.Fragment{Type: model.FragRequest, Content: fullText})
	}
	if len(files) > 0 {
		frags = append(frags, model.Fragment{Type: "FILE", Files: files})
	} else if len(oldFiles) > 0 {
		frags = append(frags, oldFiles...)
		for _, f := range oldFiles {
			for _, fi := range f.Files {
				refIDs = append(refIDs, fi.ID.String())
			}
		}
	}
	user.Fragments = frags

	// Locate or create the assistant placeholder right after the user turn.
	aIdx := idx + 1
	var editOld *model.Message
	if aIdx >= len(list) || list[aIdx].Role != model.RoleAssistant {
		s.localSeq++
		placeholder := model.Message{
			ID: fmt.Sprintf("local-a-%d", s.localSeq), ParentID: userMsgID,
			Role: model.RoleAssistant, Status: model.StatusStream,
			Fragments: []model.Fragment{}, CreatedAt: model.NowMillis(),
		}
		list = append(list[:aIdx], append([]model.Message{placeholder}, list[aIdx:]...)...)
		s.msgs[sessionID] = list
	} else {
		am := &list[aIdx]
		prior := am.Clone()
		prior.AltAnswer = nil
		editOld = &prior
		s.preservePreviousLocked(am, keepCompare && s.settings.KeepRegenCompare)
		am.ParentID = userMsgID
		am.Fragments = []model.Fragment{}
		am.Status = model.StatusStream
		am.Error = ""
		am.FinishReason = ""
		am.Issue = ""
		am.IssueKind = ""
		am.Feedback = ""
		am.Completed = false
		am.UsageBreakdown = nil
		am.AccumulatedTokenUsage = 0
	}
	assistID := list[aIdx].ID
	thinking, search := s.settings.Thinking, s.settings.Search
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeStream{
		sessionID:     sessionID,
		userLocalID:   userMsgID,
		assistLocalID: assistID,
		cancel:        cancel,
		running:       true,
		startedAt:     time.Now(),
		regenOld:      editOld,
	}
	s.active = active
	s.notice, s.noticeKind = "", ""
	s.mu.Unlock()
	s.changed()
	go func() {
		stream, err := ed.EditMessage(ctx, transport.EditRequest{
			SessionID:  sessionID,
			MessageID:  userMsgID,
			Prompt:     fullText,
			RefFileIDs: refIDs,
			Thinking:   thinking,
			Search:     search,
		})
		if err != nil {
			s.finalizeTurn(active, sessionID, err)
			return
		}
		s.consumeStream(ctx, active, stream, sessionID)
	}()
	return true
}

// SetFeedback records a like/dislike for a message in the background and
// updates the cached transcript on success.
func (s *Service) SetFeedback(sessionID, messageID, feedbackType string) {
	fs, ok := s.tr.(transport.FeedbackSender)
	if !ok {
		s.SetNotice("warn", tr("当前连接不支持消息反馈。"))
		return
	}
	if sessionID == "" || messageID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := fs.SendFeedback(ctx, sessionID, messageID, feedbackType); err != nil {
			s.SetNotice("warn", tr("反馈提交失败：")+sanitizeErr(err))
			return
		}
		s.mu.Lock()
		if m := s.findMessageLocked(sessionID, messageID); m != nil {
			m.Feedback = feedbackType
		}
		s.mu.Unlock()
		s.persist(sessionID)
		s.changed()
	}()
}

// RenameSession updates a session title on the server and locally.
func (s *Service) RenameSession(ctx context.Context, sessionID, title string) error {
	title = strings.TrimSpace(title)
	if sessionID == "" || title == "" {
		return &transport.Error{Kind: transport.ErrProtocol, Op: "rename_session", Detail: "empty title"}
	}
	if err := s.tr.RenameSession(ctx, sessionID, title); err != nil {
		return err
	}
	s.mu.Lock()
	for i := range s.sessions {
		if s.sessions[i].ID == sessionID {
			s.sessions[i].Title = title
			s.sessions[i].UpdatedAt = model.NowMillis()
		}
	}
	s.mu.Unlock()
	s.persistSession(sessionID)
	s.changed()
	return nil
}

// SetPinned pins or unpins a session on the server and locally.
func (s *Service) SetPinned(ctx context.Context, sessionID string, pinned bool) error {
	pinner, ok := s.tr.(transport.Pinner)
	if !ok {
		return &transport.Error{Kind: transport.ErrProtocol, Op: "pin_session", Detail: "not supported"}
	}
	if sessionID == "" {
		return &transport.Error{Kind: transport.ErrProtocol, Op: "pin_session", Detail: "empty session"}
	}
	if err := pinner.SetPinned(ctx, sessionID, pinned); err != nil {
		return err
	}
	s.mu.Lock()
	for i := range s.sessions {
		if s.sessions[i].ID == sessionID {
			s.sessions[i].Pinned = pinned
		}
	}
	model.SortSessions(s.sessions)
	s.mu.Unlock()
	s.persistSession(sessionID)
	s.changed()
	return nil
}

// ShareSession creates a public share for all question/answer pairs in a
// session and returns the share id. DeepSeek only accepts message ids in
// user/assistant pairs.
func (s *Service) ShareSession(ctx context.Context, sessionID string) (string, error) {
	sh, ok := s.tr.(transport.Sharer)
	if !ok {
		return "", &transport.Error{Kind: transport.ErrProtocol, Op: "share", Detail: "not supported"}
	}
	s.mu.RLock()
	list := append([]model.Message(nil), s.msgs[sessionID]...)
	st := s.st
	s.mu.RUnlock()
	if len(list) == 0 && st != nil && sessionID != "" {
		if cached, err := st.LoadMessages(sessionID); err == nil {
			list = cached
		}
	}
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if id == "" || strings.HasPrefix(id, "local-") || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	userByID := map[string]bool{}
	for _, m := range list {
		if m.Role == model.RoleUser && m.ID != "" && !strings.HasPrefix(m.ID, "local-") {
			userByID[m.ID] = true
		}
	}
	for _, m := range list {
		if m.Role != model.RoleAssistant || m.ID == "" || strings.HasPrefix(m.ID, "local-") {
			continue
		}
		if m.ParentID != "" && userByID[m.ParentID] {
			add(m.ParentID)
			add(m.ID)
		} else {
			add(m.ID)
		}
		if len(ids) >= 200 {
			break
		}
	}
	if len(ids) == 0 {
		return "", &transport.Error{Kind: transport.ErrProtocol, Op: "share", Detail: "no messages to share"}
	}
	id, err := sh.Share(ctx, sessionID, ids)
	if err != nil {
		return "", err
	}
	title := ""
	s.mu.RLock()
	for _, item := range s.sessions {
		if item.ID == sessionID {
			title = item.DisplayTitle()
			break
		}
	}
	s.mu.RUnlock()
	if title == "" {
		title = "分享的对话"
	}
	runes := []rune(title)
	if len(runes) > 80 {
		title = string(runes[:80]) + "…"
	}
	if st != nil {
		_ = st.UpsertSharedLink(model.SharedLink{ID: id, Title: title, CreatedAt: model.NowMillis()})
	}
	return id, nil
}

// Search runs DeepSeek's full-text conversation search.
func (s *Service) Search(ctx context.Context, query, beforeSeq string) (transport.SearchResponse, error) {
	searcher, ok := s.tr.(transport.Searcher)
	if !ok {
		return transport.SearchResponse{}, &transport.Error{Kind: transport.ErrProtocol, Op: "search", Detail: "not supported"}
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return transport.SearchResponse{Reason: "success"}, nil
	}
	return searcher.Search(ctx, query, beforeSeq)
}

// ShareMessage creates a public share for one message and returns the share
// id (the link is https://chat.deepseek.com/share/<id>). DeepSeek requires
// messages to be shared in user/assistant pairs, so an assistant answer is
// sent together with its parent question.
func (s *Service) ShareMessage(ctx context.Context, sessionID, messageID string) (string, error) {
	sh, ok := s.tr.(transport.Sharer)
	if !ok {
		return "", &transport.Error{Kind: transport.ErrProtocol, Op: "share", Detail: "not supported"}
	}
	ids := []string{messageID}
	title := ""
	s.mu.RLock()
	for _, m := range s.msgs[sessionID] {
		if m.ID != messageID {
			continue
		}
		if m.Role == model.RoleAssistant && m.ParentID != "" {
			ids = []string{m.ParentID, m.ID}
		}
		for _, cand := range s.msgs[sessionID] {
			if cand.ID == ids[0] {
				title = strings.TrimSpace(model.StripToneBlocks(cand.Text()))
				break
			}
		}
		break
	}
	s.mu.RUnlock()
	id, err := sh.Share(ctx, sessionID, ids)
	if err != nil {
		return "", err
	}
	if title == "" {
		title = "分享的对话"
	}
	runes := []rune(title)
	if len(runes) > 80 {
		title = string(runes[:80]) + "…"
	}
	if s.st != nil {
		_ = s.st.UpsertSharedLink(model.SharedLink{ID: id, Title: title, CreatedAt: model.NowMillis()})
	}
	return id, nil
}

// UploadAttachment uploads one file through the logged-in page.
func (s *Service) UploadAttachment(ctx context.Context, name, mime string, data []byte) (string, error) {
	up, ok := s.tr.(transport.Uploader)
	if !ok {
		return "", &transport.Error{Kind: transport.ErrProtocol, Op: "upload_file", Detail: "not supported"}
	}
	return up.UploadFile(ctx, name, mime, data)
}

// Voices lists the server's read-aloud voices and returns the current id.
func (s *Service) Voices(ctx context.Context) ([]transport.VoiceInfo, string, error) {
	vp, ok := s.tr.(transport.VoiceProvider)
	if !ok {
		return nil, "", &transport.Error{Kind: transport.ErrProtocol, Op: "tts_voices", Detail: "not supported"}
	}
	return vp.TTSVoices(ctx)
}

// SetVoice tells the server about the selected voice (best effort).
func (s *Service) SetVoice(ctx context.Context, voiceID string) error {
	vp, ok := s.tr.(transport.VoiceProvider)
	if !ok {
		return &transport.Error{Kind: transport.ErrProtocol, Op: "set_voice", Detail: "not supported"}
	}
	return vp.SetVoice(ctx, voiceID)
}

// Speak streams server-side read-aloud PCM for an assistant message.
func (s *Service) Speak(ctx context.Context, sessionID, messageID string, onPCM func([]byte) error) error {
	sp, ok := s.tr.(transport.Synthesizer)
	if !ok {
		return &transport.Error{Kind: transport.ErrProtocol, Op: "tts", Detail: "not supported"}
	}
	return sp.Speak(ctx, sessionID, messageID, onPCM)
}
