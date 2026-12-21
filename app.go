package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/markdown"
)

// runState 是一次正在进行中的生成任务的运行态。
type runState struct {
	convID string
	msgID  string
	cancel context.CancelFunc

	startedAt        time.Time
	reasoningStarted time.Time
	contentStarted   time.Time

	searching string
	queries   []string
	sources   []Source
}

type app struct {
	win     *mygo.Window
	store   *store
	backend ChatBackend
	tts     *ttsPlayer

	useKeychain bool // 仅在真实运行时启用系统钥匙串

	settings Settings
	apiKey   string
	keyInput string
	showKey  bool

	keyChecking bool
	keyStatus   string // 成功或失败提示
	keyOK       bool

	balance        *BalanceInfo
	balanceErr     string
	balanceLoading bool

	models       []ModelInfo
	modelsLoaded bool

	convs      []*Conversation
	activeID   string
	query      string
	renamingID string
	renameText string
	menuFor    string

	// 尚未创建会话时的草稿设置
	draftModel     string
	draftThinking  bool
	draftEffort    string
	draftWebSearch bool

	input    string
	lastSent string

	list       ui.ListState
	sideScroll ui.ScrollState
	md         markdown.Options
	mdDark     bool
	mdFont     float32

	runs             map[string]*runState
	entered          map[string]bool
	reasoningOpen    map[string]bool
	reasoningTouched map[string]bool
	sourcesOpen      map[string]bool

	copiedID string
	copyAt   time.Time

	speakingID   string
	speakingConv string
	speakLoading bool

	showSettings bool
	settingsTab  int
	themeIdx     int
	clearArmed   bool

	palette       command.State
	toastMsg      string
	toastAction   *pendingToast
	modelMenuOpen bool
	welcomeAt     time.Time
	focusComposer bool
	testDark      bool // 仅测试使用：无窗口时模拟系统深色

	// 网页协议相关状态
	web               *webClient
	account           *webAccount
	webLogin          *webLoginSession // WebView 登录窗口会话
	loginMode         int              // 0 邮箱 1 手机号
	showPasswordLogin bool             // 是否展开账号密码登录表单
	loginEmail        string
	loginMobile       string
	loginPassword     string
	loginError        string
	loginBusy         bool
	historyLoading    bool
}

type pendingToast struct {
	msg    string
	action string
	fn     func()
}

func newApp(win *mygo.Window, dir string, backend ChatBackend, apiKey string) *app {
	a := &app{
		win:              win,
		store:            &store{dir: dir},
		backend:          backend,
		tts:              newTTSPlayer(),
		runs:             map[string]*runState{},
		entered:          map[string]bool{},
		reasoningOpen:    map[string]bool{},
		reasoningTouched: map[string]bool{},
		sourcesOpen:      map[string]bool{},
		models:           fallbackModels,
	}
	a.welcomeAt = time.Now()
	a.settings = a.store.loadSettings()
	a.apiKey = strings.TrimSpace(apiKey)
	a.keyInput = a.apiKey
	a.convs = a.store.loadConversations()
	a.resetDraft()
	a.themeIdx = themeIndex(a.settings.Theme)
	a.palette = command.State{
		Label:       "命令",
		Placeholder: "搜索命令…",
		EmptyText:   "没有匹配的命令",
		Width:       560,
		Height:      340,
	}
	a.md = markdown.Options{
		Theme:  markdownThemeFor(paletteFor(false), a.settings.fontSize()),
		OnLink: func(url string) { _ = mygo.Shell.OpenExternal(url) },
	}
	a.list.FollowEnd = true
	a.list.FollowAnimation = &ui.Smooth
	if wc, ok := backend.(*webClient); ok {
		a.web = wc
		wc.refresh = func(ctx context.Context) error {
			creds, err := loadWebCredentials()
			if err != nil || creds.Password == "" {
				return errors.New("需要重新登录")
			}
			token, _, err := wc.login(ctx, webLogin{
				Email: creds.Email, Mobile: creds.Mobile, AreaCode: creds.AreaCode, Password: creds.Password,
			})
			if err != nil {
				return err
			}
			a.dispatch(func() { a.apiKey = token })
			return nil
		}
	}
	return a
}

func themeIndex(name string) int {
	switch name {
	case "light":
		return 1
	case "dark":
		return 2
	}
	return 0
}

func themeName(idx int) string {
	switch idx {
	case 1:
		return "light"
	case 2:
		return "dark"
	}
	return "system"
}

// dark 返回当前应使用的明暗外观。
func (a *app) dark() bool {
	switch a.settings.Theme {
	case "light":
		return false
	case "dark":
		return true
	}
	if a.win == nil {
		return a.testDark
	}
	return mygo.Theme.IsDark()
}

// dispatch 把状态变更切回 UI 线程；测试环境（无窗口）下直接执行。
func (a *app) dispatch(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}

func (a *app) saveSettings() {
	_ = a.store.saveSettings(a.settings)
}

func (a *app) saveConvs() {
	_ = a.store.saveConversations(a.convs)
}

func (a *app) resetDraft() {
	a.draftModel = a.settings.model()
	a.draftThinking = a.settings.Thinking
	a.draftEffort = a.settings.effort()
	a.draftWebSearch = a.settings.WebSearch
}

func (a *app) activeConv() *Conversation {
	for _, c := range a.convs {
		if c.ID == a.activeID {
			return c
		}
	}
	return nil
}

func (a *app) activeRun() *runState {
	if a.activeID == "" {
		return nil
	}
	return a.runs[a.activeID]
}

func (a *app) convByID(id string) *Conversation {
	for _, c := range a.convs {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// currentModel 返回当前会话（或草稿）使用的模型 id。
func (a *app) currentModel() string {
	if c := a.activeConv(); c != nil && c.Model != "" {
		return c.Model
	}
	if a.draftModel != "" {
		return a.draftModel
	}
	return a.settings.model()
}

func (a *app) modelByID(id string) ModelInfo {
	for _, m := range a.models {
		if m.ID == id {
			return m
		}
	}
	for _, m := range fallbackModels {
		if m.ID == id {
			return m
		}
	}
	return ModelInfo{ID: id}
}

func (a *app) newConversation() {
	if rs := a.activeRun(); rs != nil {
		// 让当前生成继续在后台完成，仅切换视图
	}
	a.activeID = ""
	a.renamingID = ""
	a.menuFor = ""
	a.query = ""
	a.modelMenuOpen = false
	a.focusComposer = true
	a.welcomeAt = time.Now()
	a.resetDraft()
}

func (a *app) ensureConv() *Conversation {
	if c := a.activeConv(); c != nil {
		return c
	}
	now := time.Now()
	c := &Conversation{
		ID:        newID("c"),
		CreatedAt: now,
		UpdatedAt: now,
		Model:     a.draftModel,
		Thinking:  a.draftThinking,
		Effort:    a.draftEffort,
		WebSearch: a.draftWebSearch,
		ModelType: "default",
	}
	if a.web != nil && a.apiKey != "" {
		sess, err := a.web.createSession(context.Background())
		if err != nil {
			a.toast("创建会话失败：" + err.Error())
			return nil
		}
		c.ID = sess.ID
		c.Title = sess.Title
		c.Pinned = sess.Pinned
		c.CreatedAt = time.UnixMilli(sess.UpdatedAt)
		c.UpdatedAt = c.CreatedAt
		if sess.ModelType != "" {
			c.ModelType = sess.ModelType
		}
	}
	a.convs = append(a.convs, c)
	a.activeID = c.ID
	return c
}

// ---------- 发送与生成 ----------

func (a *app) send(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if a.activeRun() != nil {
		return
	}
	conv := a.ensureConv()
	if conv == nil {
		return
	}
	now := time.Now()
	if len(conv.Messages) == 0 {
		conv.Title = deriveTitle(text)
	}
	conv.Messages = append(conv.Messages, &Message{
		ID:        newID("m"),
		Role:      roleUser,
		Content:   text,
		CreatedAt: now,
	})
	conv.UpdatedAt = now
	a.input = ""
	a.lastSent = text
	a.focusComposer = true
	a.startReply(conv, len(conv.Messages))
}

// startReply 追加一条空的助手消息并启动流式请求；historyEnd 是需要带入上下文的消息数量。
func (a *app) startReply(conv *Conversation, historyEnd int) {
	now := time.Now()
	model := conv.Model
	if model == "" {
		model = a.settings.model()
	}
	effort := conv.Effort
	if effort == "" {
		effort = a.settings.effort()
	}
	msg := &Message{ID: newID("m"), Role: roleAssistant, Model: model, CreatedAt: now}
	conv.Messages = append(conv.Messages, msg)
	conv.UpdatedAt = now

	req := ChatRequest{
		Model:       model,
		Messages:    a.buildHistory(conv, historyEnd, conv.WebSearch),
		Thinking:    conv.Thinking,
		Effort:      effort,
		WebSearch:   conv.WebSearch,
		Temperature: -1,
		SessionID:   conv.ID,
		ModelType:   conv.ModelType,
	}
	for i := historyEnd - 1; i >= 0; i-- {
		m := conv.Messages[i]
		if m.isUser() && strings.TrimSpace(m.Content) != "" {
			req.Content = m.Content
			if m.ServerID != "" {
				req.ParentMessageID = m.ServerID
			}
			break
		}
	}
	if !conv.Thinking {
		req.Temperature = a.settings.Temperature
	}
	ctx, cancel := context.WithCancel(context.Background())
	rs := &runState{convID: conv.ID, msgID: msg.ID, cancel: cancel, startedAt: now}
	a.runs[conv.ID] = rs
	a.saveConvs()
	if a.win == nil {
		// 无窗口（测试）模式下同步执行，界面状态始终留在同一 goroutine。
		a.runStream(ctx, conv, msg, req, rs)
	} else {
		go a.runStream(ctx, conv, msg, req, rs)
	}
}

func (a *app) buildHistory(conv *Conversation, end int, webSearch bool) []ChatMessage {
	var out []ChatMessage
	if sp := strings.TrimSpace(a.settings.SystemPrompt); sp != "" {
		out = append(out, ChatMessage{Role: roleSystem, Content: sp})
	}
	if end > len(conv.Messages) {
		end = len(conv.Messages)
	}
	for _, m := range conv.Messages[:end] {
		switch m.Role {
		case roleUser:
			if strings.TrimSpace(m.Content) == "" {
				continue
			}
			out = append(out, ChatMessage{Role: roleUser, Content: m.Content})
		case roleAssistant:
			if m.Content == "" && m.Error != "" {
				continue // 失败的回复不进入上下文
			}
			if m.Content == "" && len(m.ServerToolCalls) == 0 {
				continue
			}
			cm := ChatMessage{
				Role:            roleAssistant,
				Content:         m.Content,
				ServerToolCalls: m.ServerToolCalls,
				Annotations:     m.Annotations,
			}
			if webSearch && m.Reasoning != "" {
				// 携带服务端工具时，思考模式下必须回传 reasoning_content。
				cm.ReasoningContent = m.Reasoning
			}
			out = append(out, cm)
		}
	}
	return out
}

func (a *app) runStream(ctx context.Context, conv *Conversation, msg *Message, req ChatRequest, rs *runState) {
	res, err := a.backend.Stream(ctx, req, func(d Delta) {
		a.dispatch(func() {
			if a.runs[conv.ID] != rs {
				return
			}
			if d.Reasoning != "" {
				if msg.Reasoning == "" {
					rs.reasoningStarted = time.Now()
				}
				msg.Reasoning += d.Reasoning
			}
			if d.Content != "" {
				if msg.Content == "" {
					rs.contentStarted = time.Now()
					if !rs.reasoningStarted.IsZero() {
						msg.ThinkingMs = time.Since(rs.reasoningStarted).Milliseconds()
					}
				}
				msg.Content += d.Content
			}
			if d.Event != nil && d.Event.Call != nil {
				addQueries(&rs.queries, d.Event.Call.Action.Queries)
				switch d.Event.Type {
				case "call_started":
					if q := d.Event.Call.Action.Queries; len(q) > 0 {
						rs.searching = strings.Join(q, " · ")
					} else if u := d.Event.Call.Action.URL; u != "" {
						rs.searching = u
					}
				case "call_completed":
					rs.searching = ""
					for _, s := range d.Event.Call.Sources {
						addSourceUnique(&rs.sources, s.source())
					}
					if d.Event.Call.Page != nil && d.Event.Call.Page.URL != "" {
						addSourceUnique(&rs.sources, Source{URL: d.Event.Call.Page.URL, Title: d.Event.Call.Page.Title, PublishedAt: d.Event.Call.Page.PublishedAt})
					}
				}
			}
			if d.Usage != nil {
				msg.Usage = d.Usage
			}
			msg.SearchQueries = append([]string(nil), rs.queries...)
			msg.Sources = append([]Source(nil), rs.sources...)
		})
	})
	a.dispatch(func() {
		if a.runs[conv.ID] == rs {
			delete(a.runs, conv.ID)
		}
		stopped := errors.Is(err, context.Canceled) || ctx.Err() != nil
		if res != nil {
			if res.MessageID != "" {
				msg.ServerID = res.MessageID
			}
			// 兜底：某些实现（或网络中间件）只在最后一帧给出完整内容。
			if res.Content != "" && len(msg.Content) < len(res.Content) {
				msg.Content = res.Content
			}
			if res.Reasoning != "" && len(msg.Reasoning) < len(res.Reasoning) {
				msg.Reasoning = res.Reasoning
			}
			if isJSONValue(res.ServerToolCalls) {
				msg.ServerToolCalls = res.ServerToolCalls
			}
			if isJSONValue(res.Annotations) {
				msg.Annotations = res.Annotations
			}
			if res.Usage != nil {
				msg.Usage = res.Usage
			}
			addQueries(&rs.queries, res.Queries)
			for _, s := range res.Sources {
				addSourceUnique(&rs.sources, s)
			}
			if res.FinishReason == "content_filter" && msg.Content == "" {
				msg.Error = "内容未通过安全审核，请调整后重试。"
			}
		}
		msg.SearchQueries = append([]string(nil), rs.queries...)
		msg.Sources = append([]Source(nil), rs.sources...)

		if msg.ThinkingMs == 0 && !rs.reasoningStarted.IsZero() {
			end := time.Now()
			if !rs.contentStarted.IsZero() {
				end = rs.contentStarted
			}
			msg.ThinkingMs = end.Sub(rs.reasoningStarted).Milliseconds()
		}
		switch {
		case stopped:
			msg.Stopped = msg.Content != "" || msg.Reasoning != ""
		case err != nil:
			msg.Error = friendlyError(err)
		}
		conv.UpdatedAt = time.Now()
		a.saveConvs()
		a.refreshBalance()
		if a.settings.AutoSpeak && !stopped && err == nil && msg.Error == "" && msg.Content != "" {
			a.speak(conv.ID, msg)
		}
	})
}

func (a *app) stop() {
	conv := a.activeConv()
	if conv == nil {
		return
	}
	if rs := a.runs[conv.ID]; rs != nil {
		rs.cancel()
	}
	if a.web != nil {
		for i := len(conv.Messages) - 1; i >= 0; i-- {
			m := conv.Messages[i]
			if !m.isUser() && m.ServerID != "" {
				go func(sessionID, messageID string) {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					_ = a.web.stopStream(ctx, sessionID, messageID)
				}(conv.ID, m.ServerID)
				break
			}
		}
	}
}

func (a *app) deleteRuntime(msgID string) {
	delete(a.entered, msgID)
	delete(a.reasoningOpen, msgID)
	delete(a.reasoningTouched, msgID)
	delete(a.sourcesOpen, msgID)
}

func (a *app) regenerate(msgID string) {
	conv := a.activeConv()
	if conv == nil || a.activeRun() != nil {
		return
	}
	idx := -1
	for i, m := range conv.Messages {
		if m.ID == msgID {
			idx = i
			break
		}
	}
	if idx < 0 || conv.Messages[idx].isUser() {
		return
	}
	for _, m := range conv.Messages[idx:] {
		a.deleteRuntime(m.ID)
	}
	conv.Messages = conv.Messages[:idx]
	a.startReply(conv, len(conv.Messages))
}

// ---------- 会话管理 ----------

func (a *app) selectConversation(id string) {
	if a.activeID == id {
		return
	}
	a.activeID = id
	a.menuFor = ""
	a.renamingID = ""
	a.query = ""
	if conv := a.convByID(id); conv != nil {
		a.loadHistory(conv)
	}
}

func (a *app) renameCommit() {
	if a.renamingID == "" {
		return
	}
	conv := a.convByID(a.renamingID)
	if conv != nil {
		if t := strings.TrimSpace(a.renameText); t != "" {
			conv.Title = truncateRunes(t, 60)
			a.webRename(conv, conv.Title)
		}
	}
	a.renamingID = ""
	a.saveConvs()
}

func (a *app) renameCancel() {
	a.renamingID = ""
}

func (a *app) togglePin(id string) {
	if conv := a.convByID(id); conv != nil {
		conv.Pinned = !conv.Pinned
		a.saveConvs()
		a.webPin(conv)
	}
}

func (a *app) deleteConversation(c *ui.Context, id string) {
	idx := -1
	var removed *Conversation
	for i, conv := range a.convs {
		if conv.ID == id {
			idx, removed = i, conv
			break
		}
	}
	if idx < 0 {
		return
	}
	if rs := a.runs[id]; rs != nil {
		rs.cancel()
		delete(a.runs, id)
	}
	if a.speakingConv == id {
		a.stopSpeaking()
	}
	a.convs = append(a.convs[:idx], a.convs[idx+1:]...)
	a.webDelete([]string{id})
	if a.activeID == id {
		a.activeID = ""
		a.resetDraft()
		a.welcomeAt = time.Now()
	}
	for _, m := range removed.Messages {
		a.deleteRuntime(m.ID)
	}
	if a.renamingID == id {
		a.renamingID = ""
	}
	a.saveConvs()
	if c != nil {
		msg := "已删除「" + truncateRunes(removed.displayTitle(), 14) + "」"
		c.ToastAction(msg, "撤销", func() {
			a.convs = append(a.convs, removed)
			a.activeID = removed.ID
			a.saveConvs()
		})
	}
}

func (a *app) clearAllConversations() {
	for id, rs := range a.runs {
		rs.cancel()
		delete(a.runs, id)
	}
	a.stopSpeaking()
	for _, conv := range a.convs {
		for _, m := range conv.Messages {
			a.deleteRuntime(m.ID)
		}
	}
	a.convs = nil
	a.activeID = ""
	a.resetDraft()
	a.saveConvs()
	a.clearArmed = false
}

// ---------- 模型、账户与设置 ----------

func (a *app) refreshBalance() {
	if a.backend == nil || a.apiKey == "" || a.balanceLoading {
		return
	}
	a.balanceLoading = true
	apply := func(b *BalanceInfo, err error) {
		a.balanceLoading = false
		if err != nil {
			a.balanceErr = friendlyError(err)
			return
		}
		a.balance = b
		a.balanceErr = ""
	}
	if a.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		b, err := a.backend.Balance(ctx)
		apply(b, err)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		b, err := a.backend.Balance(ctx)
		a.dispatch(func() { apply(b, err) })
	}()
}

func (a *app) loadModels() {
	if a.backend == nil || a.apiKey == "" || a.modelsLoaded {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := a.backend.Models(ctx)
		if err != nil || len(list) == 0 {
			return
		}
		a.dispatch(func() {
			a.models = list
			a.modelsLoaded = true
		})
	}()
}

func (a *app) validateKey() {
	key := strings.TrimSpace(a.keyInput)
	if key == "" {
		a.keyStatus = "请输入 API Key"
		a.keyOK = false
		return
	}
	if a.keyChecking {
		return
	}
	a.apiKey = key
	a.keyChecking = true
	a.keyStatus = ""
	if a.useKeychain {
		if err := storeKey(key); err != nil {
			a.keyStatus = "已生效，但写入钥匙串失败：" + err.Error()
		}
	}
	a.modelsLoaded = false
	apply := func(list []ModelInfo, mErr error, b *BalanceInfo, bErr error) {
		a.keyChecking = false
		switch {
		case mErr != nil:
			a.keyOK = false
			a.keyStatus = friendlyError(mErr)
		case bErr != nil:
			a.keyOK = true
			a.keyStatus = "API Key 可用，但余额查询失败：" + friendlyError(bErr)
		default:
			a.keyOK = true
			if len(list) > 0 {
				a.models = list
				a.modelsLoaded = true
			}
			a.balance = b
			a.balanceErr = ""
			if amount, _ := b.display(); amount != "" {
				a.keyStatus = "验证成功 · 当前余额 " + amount
			} else {
				a.keyStatus = "验证成功"
			}
		}
	}
	if a.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, mErr := a.backend.Models(ctx)
		b, bErr := a.backend.Balance(ctx)
		apply(list, mErr, b, bErr)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, mErr := a.backend.Models(ctx)
		b, bErr := a.backend.Balance(ctx)
		a.dispatch(func() { apply(list, mErr, b, bErr) })
	}()
}

func (a *app) updateSettings(mut func(s *Settings)) {
	mut(&a.settings)
	a.saveSettings()
}

func (a *app) toggleTheme() {
	a.settings.Theme = themeName((a.themeIdx + 1) % 3)
	a.themeIdx = themeIndex(a.settings.Theme)
	a.saveSettings()
}

// ---------- 朗读 ----------

func (a *app) toast(msg string) {
	a.toastMsg = msg
}

func (a *app) speak(convID string, msg *Message) {
	if msg == nil || strings.TrimSpace(msg.Content) == "" {
		return
	}
	if a.speakingID == msg.ID {
		a.stopSpeaking()
		return
	}
	a.stopSpeaking()
	text := plainText(msg.Content)
	if strings.TrimSpace(text) == "" {
		return
	}
	id := msg.ID
	a.speakingID = id
	a.speakingConv = convID
	a.speakLoading = true

	voice := a.settings.TTSVoice
	rate := a.settings.TTSRate

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()

		// 播放完成后统一回到 UI 线程复位状态。
		onEnd := func() {
			a.dispatch(func() {
				if a.speakingID == id {
					a.speakingID = ""
					a.speakingConv = ""
					a.speakLoading = false
				}
			})
		}
		playErr := func(err error) {
			a.dispatch(func() {
				if a.speakingID != id {
					return
				}
				a.speakLoading = false
				a.speakingID = ""
				a.speakingConv = ""
				a.toast("朗读失败：" + friendlyError(err))
			})
		}

		// 网页协议模式：优先使用 DeepSeek 官方音色朗读云端消息。
		// 只有服务端已存在的消息（带 ServerID）才能朗读，失败时回退系统语音。
		if voice == "deepseek" && a.web != nil && msg.ServerID != "" && convID != "" {
			samples, err := a.web.synthesizeWebTTS(ctx, convID, msg.ServerID)
			if err == nil {
				a.dispatch(func() {
					if a.speakingID != id {
						return
					}
					a.speakLoading = false
					if e := a.tts.PlaySamples(samples, ttsSampleRate, onEnd); e != nil {
						playErr(e)
					}
				})
				return
			}
			// 网页朗读失败，继续走系统语音兜底。
		}

		if voice == "deepseek" {
			// 无云端 ID（例如本地新消息、试听）时，无法走网页 TTS，直接用系统语音。
			wav, err := synthesizeSystemVoice(ctx, text, rate)
			if err != nil {
				playErr(err)
				return
			}
			a.dispatch(func() {
				if a.speakingID != id {
					return
				}
				a.speakLoading = false
				if e := a.tts.PlayWAV(wav, onEnd); e != nil {
					playErr(e)
				}
			})
			return
		}

		wav, err := synthesizeSystemVoice(ctx, text, rate)
		if err != nil {
			playErr(err)
			return
		}
		a.dispatch(func() {
			if a.speakingID != id {
				return
			}
			a.speakLoading = false
			if e := a.tts.PlayWAV(wav, onEnd); e != nil {
				playErr(e)
			}
		})
	}()
}

func (a *app) stopSpeaking() {
	a.speakingID = ""
	a.speakingConv = ""
	a.speakLoading = false
	a.tts.Stop()
}

// ---------- 导出 ----------

func (a *app) exportMarkdown() {
	conv := a.activeConv()
	if conv == nil || len(conv.Messages) == 0 {
		a.toast("当前没有可导出的对话")
		return
	}
	content := conversationMarkdown(conv)
	if a.win == nil {
		return
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			DefaultPath: safeFileName(conv.displayTitle()) + ".md",
			Filters:     []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md"}}},
		})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			a.dispatch(func() { a.toast("导出失败：" + err.Error()) })
			return
		}
		a.dispatch(func() { a.toast("已导出到 " + filepath.Base(path)) })
	}()
}

func conversationMarkdown(conv *Conversation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", conv.displayTitle())
	fmt.Fprintf(&b, "> 导出时间：%s\n\n", time.Now().Format("2006-01-02 15:04"))
	for _, m := range conv.Messages {
		if m.isUser() {
			fmt.Fprintf(&b, "## 用户\n\n%s\n\n", m.Content)
			continue
		}
		fmt.Fprintf(&b, "## DeepSeek\n\n")
		if strings.TrimSpace(m.Reasoning) != "" {
			fmt.Fprintf(&b, "<details>\n<summary>深度思考</summary>\n\n%s\n\n</details>\n\n", m.Reasoning)
		}
		if strings.TrimSpace(m.Content) != "" {
			fmt.Fprintf(&b, "%s\n\n", m.Content)
		}
		if m.Error != "" {
			fmt.Fprintf(&b, "> 错误：%s\n\n", m.Error)
		}
		if len(m.Sources) > 0 {
			fmt.Fprintf(&b, "### 来源\n\n")
			for i, s := range m.Sources {
				title := s.Title
				if title == "" {
					title = s.URL
				}
				fmt.Fprintf(&b, "%d. [%s](%s)\n", i+1, title, s.URL)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func safeFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "DeepSeek 对话"
	}
	repl := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "-", "\n", " ")
	name = repl.Replace(name)
	return truncateRunes(name, 40)
}
