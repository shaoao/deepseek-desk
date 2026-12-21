package main

import (
	"context"
	"strings"
	"time"
)

// login 用原生表单调用网页登录协议，成功后保存令牌并拉取云端会话。
func (a *app) login() {
	if a.web == nil || a.loginBusy {
		return
	}
	in := webLogin{Password: a.loginPassword}
	if a.loginMode == 0 {
		in.Email = strings.TrimSpace(a.loginEmail)
		if in.Email == "" {
			a.loginError = "请输入邮箱"
			return
		}
	} else {
		in.Mobile = strings.TrimSpace(a.loginMobile)
		in.AreaCode = "+86"
		if in.Mobile == "" {
			a.loginError = "请输入手机号"
			return
		}
	}
	if in.Password == "" {
		a.loginError = "请输入密码"
		return
	}
	a.loginBusy = true
	a.loginError = ""
	token, account, err := a.web.login(context.Background(), in)
	a.dispatch(func() {
		a.loginBusy = false
		if err != nil {
			a.loginError = friendlyError(err)
			return
		}
		a.apiKey = token
		a.keyInput = token
		a.keyOK = true
		a.keyStatus = "登录成功"
		a.loginPassword = ""
		a.account = account
		a.loginError = ""
		if a.useKeychain {
			_ = storeKey(token)
			_ = storeWebCredentials(webCredentials{
				Email: in.Email, Mobile: in.Mobile, AreaCode: in.AreaCode, Password: in.Password,
			})
		}
		a.convs = nil
		a.activeID = ""
		a.loadSessions()
	})
}

// loadSessions 从云端拉取会话列表。
func (a *app) loadSessions() {
	if a.web == nil || a.apiKey == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sessions, _, err := a.web.fetchSessions(ctx, 0, false, 60, false)
	if err != nil {
		a.dispatch(func() { a.toast("加载会话失败：" + err.Error()) })
		return
	}
	var pinned, rest []*Conversation
	for _, s := range sessions {
		c := &Conversation{
			ID:        s.ID,
			Title:     s.Title,
			CreatedAt: time.UnixMilli(s.UpdatedAt),
			UpdatedAt: time.UnixMilli(s.UpdatedAt),
			Pinned:    s.Pinned,
			ModelType: s.ModelType,
		}
		if s.Pinned {
			pinned = append(pinned, c)
		} else {
			rest = append(rest, c)
		}
	}
	a.dispatch(func() {
		a.convs = append(pinned, rest...)
		if a.activeID == "" && len(a.convs) > 0 {
			a.activeID = a.convs[0].ID
			a.loadHistory(a.convs[0])
		}
	})
}

// loadHistory 载入某个会话的完整消息树（取主分支）。
func (a *app) loadHistory(conv *Conversation) {
	if a.web == nil || conv == nil || len(conv.Messages) > 0 {
		return
	}
	a.historyLoading = true
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	msgs, sess, err := a.web.historyMessages(ctx, conv.ID)
	if err != nil {
		a.dispatch(func() {
			a.historyLoading = false
			a.toast("加载历史消息失败：" + err.Error())
		})
		return
	}
	var out []*Message
	for _, m := range msgs {
		var content, reasoning strings.Builder
		for _, f := range m.Fragments {
			if f.Type == "THINK" {
				reasoning.WriteString(f.Content)
			} else {
				content.WriteString(f.Content)
			}
		}
		role := roleUser
		if strings.EqualFold(m.Role, "assistant") {
			role = roleAssistant
		}
		out = append(out, &Message{
			ID:         m.MessageID,
			ServerID:   m.MessageID,
			Role:       role,
			Content:    content.String(),
			Reasoning:  reasoning.String(),
			CreatedAt:  time.UnixMilli(m.InsertedAt),
			ThinkingMs: 0,
		})
	}
	a.dispatch(func() {
		a.historyLoading = false
		conv.Messages = out
		if sess != nil && sess.Title != "" {
			conv.Title = sess.Title
		}
		if sess != nil && sess.ModelType != "" {
			conv.ModelType = sess.ModelType
		}
		for _, m := range out {
			a.entered[m.ID] = true
		}
	})
}

// logout 清除本地令牌与会话列表。
func (a *app) logout() {
	a.stopSpeaking()
	for id, rs := range a.runs {
		rs.cancel()
		delete(a.runs, id)
	}
	if a.web != nil {
		a.web.setToken("")
	}
	a.apiKey = ""
	a.keyInput = ""
	a.keyOK = false
	a.keyStatus = ""
	a.account = nil
	a.convs = nil
	a.activeID = ""
	a.saveConvs()
	if a.useKeychain {
		_ = storeKey("")
		_ = clearWebCredentials()
	}
}

// webRename 同步重命名到云端。
func (a *app) webRename(conv *Conversation, title string) {
	if a.web == nil || conv == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := a.web.renameSession(ctx, conv.ID, title); err != nil {
			a.dispatch(func() { a.toast("重命名失败：" + err.Error()) })
		}
	}()
}

// webDelete 同步删除到云端。
func (a *app) webDelete(ids []string) {
	if a.web == nil || len(ids) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := a.web.deleteSessions(ctx, ids); err != nil {
			a.dispatch(func() { a.toast("删除云端会话失败：" + err.Error()) })
		}
	}()
}

// webPin 同步置顶状态到云端。
func (a *app) webPin(conv *Conversation) {
	if a.web == nil || conv == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := a.web.pinSessions(ctx, []string{conv.ID}, conv.Pinned); err != nil {
			a.dispatch(func() { a.toast("置顶同步失败：" + err.Error()) })
		}
	}()
}
