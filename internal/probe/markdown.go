package probe

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// MarkdownState streams a sample reply into the Markdown view: headings,
// emphasis, inline code, links, lists, a fenced Go block, a GFM table,
// inline and display math.
type MarkdownState struct {
	Source string
	runes  []rune
	Shown  int
	Done   bool
	Active bool

	opts     markdown.Options
	revealed bool
	startAt  time.Time
}

const markdownSample = "# DeepMac 渲染探针\n\n" +
	"这是**流式 Markdown**：新增文本按词淡入，半截语法（如 `**粗体` 或未闭合的围栏）先按最可能的样子显示，闭合后不闪烁。\n\n" +
	"段落里还有 *斜体*、~~删除线~~、行内代码 `go test ./...` 与 [链接](https://example.com/docs)。\n\n" +
	"- 列表第一项：增量解析只重排最后一个未完成的块\n" +
	"- 第二项：代码块按行高亮，只更新最后一块\n" +
	"- [x] 已完成任务也显示为勾选框\n\n" +
	"> 引用块：先显示缓存，再与服务端同步，以服务端为准。\n\n" +
	"```go\n" +
	"func main() {\n" +
	"\tfmt.Println(\"hello, DeepMac\")\n" +
	"}\n" +
	"```\n\n" +
	"| 能力 | 状态 | 说明 |\n" +
	"| --- | --- | --- |\n" +
	"| 表格 | 支持 | GFM 对齐与边框 |\n" +
	"| 公式 | 待自研 | 目前显示 TeX 源码 |\n" +
	"| 复制 | 支持 | 纯文本 / HTML / Markdown |\n\n" +
	"行内公式 $x_i^2 + \\alpha$ 暂以 TeX 源码显示；块级公式：\n\n" +
	"$$\n\\int_0^1 x^2 \\, dx = \\frac{1}{3}\n$$\n\n" +
	"最后一段：用于验证跨段落选择的结尾。"

// NewMarkdownState returns the probe state that starts streaming the sample
// as soon as the probe is shown. It returns a pointer because markdown.Options
// carries a sync.Map and must not be copied.
func NewMarkdownState() *MarkdownState {
	s := &MarkdownState{Source: markdownSample}
	s.ensure()
	s.Restart()
	return s
}

func (s *MarkdownState) ensure() {
	if s.Source == "" {
		s.Source = markdownSample
	}
	if s.runes == nil {
		s.runes = []rune(s.Source)
	}
	if s.opts.Reveal == nil {
		s.opts.Reveal = &markdown.Reveal{Unit: markdown.ByWord, CatchUp: 250 * time.Millisecond, Fade: 300 * time.Millisecond}
	}
}

// Restart plays the source from the beginning once the next frame builds.
func (s *MarkdownState) Restart() {
	s.ensure()
	s.Shown, s.Done, s.Active, s.startAt = 0, false, true, time.Time{}
}

// Finish shows the whole source at once.
func (s *MarkdownState) Finish() {
	s.ensure()
	s.Shown, s.Done, s.Active = len(s.runes), true, false
}

// Text is the part of the source shown in this frame.
func (s *MarkdownState) Text() string {
	s.ensure()
	if s.Shown > len(s.runes) {
		s.Shown = len(s.runes)
	}
	return string(s.runes[:s.Shown])
}

// streamRate is how many runes the simulated network delivers per second.
const streamRate = 480

func (s *MarkdownState) View(c *ui.Context) {
	s.ensure()
	tk := theme.TokensOf(c)

	// Advance the simulated network stream by wall-clock time, not by frame
	// count, so test clocks and slow frames behave the same.
	if s.Active {
		now := c.Now()
		if s.startAt.IsZero() {
			s.startAt = now
		}
		n := int(now.Sub(s.startAt).Seconds() * streamRate)
		s.Shown = min(len(s.runes), n)
		if s.Shown >= len(s.runes) {
			s.Done, s.Active = true, false
		} else {
			c.After(16 * time.Millisecond)
		}
	}

	page(c, tk, "4 · 富文本与流式 Markdown",
		"增量解析与匀速吐字：只重排最后一个未完成的块；代码高亮、表格、任务列表、公式源码；跨块选择并复制。", func() {
			cardBox(c, tk, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if action.Button(c, "重新流式播放", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() {
						s.Restart()
					}
					if action.Button(c, "立即完成", action.ButtonProps{Size: theme.Small}).Clicked() {
						s.Finish()
					}
					state := "流式中"
					if s.Done {
						state = "已完成"
					}
					chip(c, tk, "渲染状态", state)
					chip(c, tk, "已显示", fmt.Sprintf("%d / %d 字符", s.Shown, len(s.runes)))
					if s.revealed {
						chip(c, tk, "已全部显示（Revealed）", "是")
					} else {
						chip(c, tk, "已全部显示（Revealed）", "否")
					}
				})
				ui.Column(c).AlignSelf(ui.Stretch).Padding(16, 18).Radius(10).Background(tk.BgLayout).Border(1, tk.BorderSecondary).Children(func() {
					var md ui.Element
					if s.Done {
						md = markdown.View(c, s.Text(), &s.opts)
					} else {
						md = markdown.Stream(c, s.Text(), &s.opts)
					}
					s.revealed = markdown.Revealed(md)
					if s.Done && !s.revealed {
						c.After(16 * time.Millisecond)
					}
				})
			})

			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, "复制验证").FontSize(13).FontWeight(600).TextColor(tk.Text)
				ui.Text(c, "在正文中拖动跨段落选择：⌘C 复制纯文本（段落间空行），⇧⌘C 复制 Markdown 源码；代码块右上角自带复制按钮。").
					FontSize(12).LineHeight(1.5).TextColor(tk.TextSecondary)
			})
		})
}
