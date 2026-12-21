package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ---------- 设置 ----------

// Settings 是持久化到 settings.json 的用户偏好。读取时先填充默认值再反序列化，
// 因此旧版本文件里缺失的字段会自动获得默认值。
type Settings struct {
	Theme        string  `json:"theme"`        // system | light | dark
	FontSize     float32 `json:"fontSize"`     // 13 ~ 18
	DefaultModel string  `json:"defaultModel"` // 模型 id，空表示使用服务端返回的第一个
	Thinking     bool    `json:"thinking"`     // 新对话默认开启深度思考
	Effort       string  `json:"effort"`       // low | high | max
	WebSearch    bool    `json:"webSearch"`    // 新对话默认开启联网搜索
	SystemPrompt string  `json:"systemPrompt"`
	Temperature  float64 `json:"temperature"` // 0 ~ 2，仅非思考模式生效

	TTSVoice   string `json:"ttsVoice"`   // deepseek | system
	TTSVoiceID string `json:"ttsVoiceId"` // stella | tide
	TTSRate    int    `json:"ttsRate"`    // 系统语音语速（词/分钟）
	AutoSpeak  bool   `json:"autoSpeak"`

	SidebarOpen bool `json:"sidebarOpen"`
}

func defaultSettings() Settings {
	return Settings{
		Theme:        "system",
		FontSize:     15,
		DefaultModel: "default",
		Thinking:     false,
		Effort:       "high",
		WebSearch:    false,
		Temperature:  1.0,
		TTSVoice:     "deepseek",
		TTSVoiceID:   "stella",
		TTSRate:      190,
		SidebarOpen:  true,
	}
}

func (s Settings) fontSize() float32 {
	if s.FontSize < 12 || s.FontSize > 20 {
		return 15
	}
	return s.FontSize
}

func (s Settings) model() string {
	if strings.TrimSpace(s.DefaultModel) == "" {
		return defaultModelID
	}
	return s.DefaultModel
}

func (s Settings) effort() string {
	if s.Effort == "" {
		return "high"
	}
	return s.Effort
}

// ---------- 模型 ----------

type ModelEffort struct {
	SupportedLevels []string `json:"supported_levels"`
	DefaultLevel    string   `json:"default_level"`
}

type ModelInfo struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	OwnedBy         string       `json:"owned_by"`
	ContextWindow   int          `json:"context_window"`
	MaxOutputTokens int          `json:"max_output_tokens"`
	Effort          *ModelEffort `json:"effort"`
}

const defaultModelID = "default"

// fallbackModels 在未登录或模型列表尚未加载时用于展示，与网页协议的类型一致。
var fallbackModels = []ModelInfo{
	{ID: "default", Name: "深度思考", ContextWindow: 1000000, Effort: &ModelEffort{SupportedLevels: []string{"low", "high", "max"}, DefaultLevel: "high"}},
	{ID: "vision", Name: "视觉理解", ContextWindow: 1000000},
	{ID: "expert", Name: "专家模式", ContextWindow: 1000000},
}

func (m ModelInfo) displayName() string {
	if n := strings.TrimSpace(m.Name); n != "" {
		return n
	}
	return prettifyModelID(m.ID)
}

func prettifyModelID(id string) string {
	parts := strings.Split(id, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		switch strings.ToLower(p) {
		case "deepseek":
			parts[i] = "DeepSeek"
		case "v4", "v3", "v2", "r1":
			parts[i] = strings.ToUpper(p)
		default:
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func (m ModelInfo) subtitle() string {
	var parts []string
	if m.ContextWindow > 0 {
		parts = append(parts, formatContext(m.ContextWindow)+" 上下文")
	}
	if m.Effort != nil && len(m.Effort.SupportedLevels) > 0 {
		parts = append(parts, "支持深度思考")
	}
	if len(parts) == 0 {
		return "DeepSeek 模型"
	}
	return strings.Join(parts, " · ")
}

func formatContext(n int) string {
	if n >= 1000000 && n%1000000 == 0 {
		return fmt.Sprintf("%dM", n/1000000)
	}
	if n >= 1000 {
		v := float64(n) / 1000
		if v == float64(int(v)) {
			return fmt.Sprintf("%dK", int(v))
		}
		return fmt.Sprintf("%.1fK", v)
	}
	return fmt.Sprintf("%d", n)
}

// effortLevels 返回某个模型支持的思考强度列表。
func effortLevels(m ModelInfo) []string {
	if m.Effort != nil && len(m.Effort.SupportedLevels) > 0 {
		return m.Effort.SupportedLevels
	}
	return []string{"low", "high", "max"}
}

func effortLabel(level string) string {
	switch strings.ToLower(level) {
	case "minimal":
		return "极简"
	case "low":
		return "低"
	case "medium":
		return "中"
	case "high":
		return "高"
	case "max", "xhigh", "ultra":
		return "最高"
	case "none":
		return "关闭"
	}
	return level
}

// ---------- 会话与消息 ----------

type Source struct {
	Title       string `json:"title,omitempty"`
	URL         string `json:"url"`
	Snippet     string `json:"snippet,omitempty"`
	SiteName    string `json:"siteName,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

type Usage struct {
	PromptTokens          int `json:"prompt_tokens"`
	CompletionTokens      int `json:"completion_tokens"`
	TotalTokens           int `json:"total_tokens"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens,omitempty"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens,omitempty"`
}

type Message struct {
	ID        string    `json:"id"`
	ServerID  string    `json:"serverId,omitempty"` // 网页协议返回的消息 ID
	Role      string    `json:"role"`               // user | assistant
	Content   string    `json:"content"`
	Reasoning string    `json:"reasoning,omitempty"`
	Model     string    `json:"model,omitempty"`
	CreatedAt time.Time `json:"createdAt"`

	ThinkingMs int64  `json:"thinkingMs,omitempty"`
	Error      string `json:"error,omitempty"`
	Stopped    bool   `json:"stopped,omitempty"`

	SearchQueries   []string        `json:"searchQueries,omitempty"`
	Sources         []Source        `json:"sources,omitempty"`
	ServerToolCalls json.RawMessage `json:"serverToolCalls,omitempty"`
	Annotations     json.RawMessage `json:"annotations,omitempty"`
	Usage           *Usage          `json:"usage,omitempty"`
}

func (m *Message) isUser() bool { return m.Role == roleUser }

type Conversation struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	Pinned    bool       `json:"pinned,omitempty"`
	Model     string     `json:"model,omitempty"`
	ModelType string     `json:"modelType,omitempty"` // default | vision | expert
	Thinking  bool       `json:"thinking"`
	Effort    string     `json:"effort,omitempty"`
	WebSearch bool       `json:"webSearch"`
	Messages  []*Message `json:"messages"`
}

func (c *Conversation) displayTitle() string {
	if t := strings.TrimSpace(c.Title); t != "" {
		return t
	}
	return "新对话"
}

func newID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + hex.EncodeToString(b[:])
}

// deriveTitle 从第一条用户消息生成标题：取第一行，压缩空白，截断到 28 个字符。
func deriveTitle(text string) string {
	line := strings.TrimSpace(text)
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	line = strings.Join(strings.Fields(line), " ")
	if line == "" {
		return "新对话"
	}
	const maxRunes = 28
	if utf8.RuneCountInString(line) > maxRunes {
		r := []rune(line)
		line = strings.TrimRight(string(r[:maxRunes]), " ，,。.、") + "…"
	}
	return line
}

// ---------- 存储 ----------

type store struct {
	dir string // 空字符串表示仅内存模式（测试用）
}

func (s *store) convPath() string     { return filepath.Join(s.dir, "conversations.json") }
func (s *store) settingsPath() string { return filepath.Join(s.dir, "settings.json") }

type convFile struct {
	Version int             `json:"version"`
	Convs   []*Conversation `json:"conversations"`
}

func (s *store) loadConversations() []*Conversation {
	if s.dir == "" {
		return nil
	}
	data, err := os.ReadFile(s.convPath())
	if err != nil {
		return nil
	}
	var f convFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil
	}
	out := make([]*Conversation, 0, len(f.Convs))
	for _, c := range f.Convs {
		if c == nil || c.ID == "" {
			continue
		}
		for _, m := range c.Messages {
			if m != nil && m.ID == "" {
				m.ID = newID("m")
			}
		}
		out = append(out, c)
	}
	return out
}

func (s *store) saveConversations(convs []*Conversation) error {
	if s.dir == "" {
		return nil
	}
	data, err := json.MarshalIndent(convFile{Version: 1, Convs: convs}, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.convPath(), data)
}

func (s *store) loadSettings() Settings {
	v := defaultSettings()
	if s.dir == "" {
		return v
	}
	data, err := os.ReadFile(s.settingsPath())
	if err != nil {
		return v
	}
	_ = json.Unmarshal(data, &v)
	if v.TTSRate < 100 || v.TTSRate > 320 {
		v.TTSRate = 190
	}
	if v.Temperature < 0 || v.Temperature > 2 {
		v.Temperature = 1.0
	}
	if v.Theme != "system" && v.Theme != "light" && v.Theme != "dark" {
		v.Theme = "system"
	}
	return v
}

func (s *store) saveSettings(v Settings) error {
	if s.dir == "" {
		return nil
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.settingsPath(), data)
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---------- 分组与搜索 ----------

type convGroup struct {
	Title string
	Convs []*Conversation
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// groupConversations 把会话按置顶、今天、昨天、近 7 天、近 30 天、更早分组。
func groupConversations(convs []*Conversation, now time.Time) []convGroup {
	pinned := make([]*Conversation, 0)
	rest := make([]*Conversation, 0, len(convs))
	for _, c := range convs {
		if c.Pinned {
			pinned = append(pinned, c)
		} else {
			rest = append(rest, c)
		}
	}
	byUpdated := func(list []*Conversation) {
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].UpdatedAt.After(list[j].UpdatedAt)
		})
	}
	byUpdated(pinned)
	byUpdated(rest)

	today := startOfDay(now)
	buckets := []struct {
		title string
		from  time.Time
	}{}
	_ = buckets

	var out []convGroup
	if len(pinned) > 0 {
		out = append(out, convGroup{Title: "置顶", Convs: pinned})
	}

	var gToday, gYesterday, gWeek, gMonth, gOlder []*Conversation
	for _, c := range rest {
		day := startOfDay(c.UpdatedAt.In(now.Location()))
		days := int(today.Sub(day).Hours() / 24)
		switch {
		case days <= 0:
			gToday = append(gToday, c)
		case days == 1:
			gYesterday = append(gYesterday, c)
		case days < 7:
			gWeek = append(gWeek, c)
		case days < 30:
			gMonth = append(gMonth, c)
		default:
			gOlder = append(gOlder, c)
		}
	}
	add := func(title string, list []*Conversation) {
		if len(list) > 0 {
			out = append(out, convGroup{Title: title, Convs: list})
		}
	}
	add("今天", gToday)
	add("昨天", gYesterday)
	add("近 7 天", gWeek)
	add("近 30 天", gMonth)
	add("更早", gOlder)
	return out
}

// filterConversations 按标题与消息内容进行不区分大小写的搜索。
func filterConversations(convs []*Conversation, query string) []*Conversation {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return convs
	}
	terms := strings.Fields(q)
	var out []*Conversation
	for _, c := range convs {
		hay := strings.ToLower(c.displayTitle())
		var body strings.Builder
		for _, m := range c.Messages {
			body.WriteString(m.Content)
			body.WriteByte('\n')
			body.WriteString(m.Reasoning)
			body.WriteByte('\n')
		}
		hay += "\n" + strings.ToLower(body.String())
		match := true
		for _, t := range terms {
			if !strings.Contains(hay, t) {
				match = false
				break
			}
		}
		if match {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

// ---------- 纯文本提取（朗读用） ----------

var (
	reFence     = regexp.MustCompile("(?s)```.*?```")
	reImage     = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	reLink      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	reHTML      = regexp.MustCompile(`<[^>]+>`)
	reInline    = regexp.MustCompile("`([^`]*)`")
	reHeading   = regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s*`)
	reQuote     = regexp.MustCompile(`(?m)^\s{0,3}>\s?`)
	reListMark  = regexp.MustCompile(`(?m)^\s{0,3}(?:[-*+]|\d+[.)])\s+`)
	reTableSep  = regexp.MustCompile(`(?m)^\s*\|?[\s:|-]+\|[\s:|-]*$`)
	reMultiNL   = regexp.MustCompile(`\n{3,}`)
	reSpaces    = regexp.MustCompile(`[ \t]{2,}`)
	reEmph      = regexp.MustCompile(`(\*\*|__|\*|_|~~)`)
	reMathBlock = regexp.MustCompile(`(?s)\$\$.*?\$\$`)
)

// plainText 把 Markdown 回答转换为适合语音朗读的纯文本：去掉代码块与标记符号。
func plainText(md string) string {
	s := md
	s = reFence.ReplaceAllString(s, " ")
	s = reMathBlock.ReplaceAllString(s, " ")
	s = reImage.ReplaceAllString(s, "$1")
	s = reLink.ReplaceAllString(s, "$1")
	s = reHTML.ReplaceAllString(s, " ")
	s = reInline.ReplaceAllString(s, "$1")
	s = reTableSep.ReplaceAllString(s, "")
	s = reHeading.ReplaceAllString(s, "")
	s = reQuote.ReplaceAllString(s, "")
	s = reListMark.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "|", "，")
	s = reEmph.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.Map(func(r rune) rune {
		switch r {
		case '　':
			return ' '
		}
		return r
	}, s)
	s = reSpaces.ReplaceAllString(s, " ")
	s = reMultiNL.ReplaceAllString(s, "\n\n")
	// 去掉行首行尾多余空白
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	s = strings.Join(lines, "\n")
	s = strings.TrimSpace(s)
	// 去掉控制字符
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
	return s
}

// truncateRunes 按字符数截断并追加省略号。
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:max]), " ") + "…"
}
