package probe

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Row is one chat message in the long-list probe. Heights differ per row to
// exercise the list's variable-height measurement and anchoring.
type Row struct {
	ID     int
	Height float32
	Lines  int
	Mine   bool
}

// ListState is the long-list probe: 1000 variable-height messages, with
// older pages prepended above the current position and follow-end scrolling.
type ListState struct {
	Msgs  []Row
	State ui.ListState

	// Observed in the last frame.
	Built     int
	FirstID   int
	LastID    int
	FirstTop  float32
	LastBuild time.Duration
	Builds    int

	nextOld int
}

var rowTextSamples = []string{
	"帮我解释一下 Go 的调度器如何决定下一个运行的 goroutine，以及 work stealing 的触发条件。",
	"先看结论：把网络接收和渲染解耦，SSE 数据先进缓冲区，UI 按帧匀速吐字，积压越多吐得越快。",
	"这段回复会包含一个比较长的段落，用来模拟模型输出多行 Markdown 时的行高差异。第二行继续补充细节。",
	"Structured answer with a short English line and a little more context so the row wraps.",
	"短消息。",
	"1. 先确认版本组合\n2. 再验证输入法与列表\n3. 最后实测帧率和启动耗时，把结论写进文档。",
}

func listRow(id int) Row {
	n := 1 + ((id%3)+3)%3
	lines := make([]string, n)
	for i := 0; i < n; i++ {
		lines[i] = rowTextSamples[((id+i)%len(rowTextSamples)+len(rowTextSamples))%len(rowTextSamples)]
	}
	if id < 0 {
		for i := range lines {
			lines[i] = "（更早的上下文）" + lines[i]
		}
	}
	_ = lines
	return Row{
		ID:     id,
		Height: 50 + float32(((id%5)+5)%5)*15, // 50..110 DIP, varying heights
		Lines:  n,
		Mine:   id%2 == 0,
	}
}

func rowBody(r Row) []string {
	out := make([]string, r.Lines)
	for i := 0; i < r.Lines; i++ {
		out[i] = rowTextSamples[((r.ID+i)%len(rowTextSamples)+len(rowTextSamples))%len(rowTextSamples)]
	}
	if r.ID < 0 {
		for i := range out {
			out[i] = "（更早）" + out[i]
		}
	}
	return out
}

// NewListState builds the initial 1000-message history (IDs 1..1000).
func NewListState() ListState {
	s := ListState{}
	s.Msgs = make([]Row, 0, 1200)
	for id := 1; id <= 1000; id++ {
		s.Msgs = append(s.Msgs, listRow(id))
	}
	return s
}

// Prepend simulates loading an older page: n rows are inserted above what
// the user is currently reading.
func (s *ListState) Prepend(n int) {
	older := make([]Row, 0, n)
	for i := 0; i < n; i++ {
		s.nextOld--
		older = append(older, listRow(s.nextOld))
	}
	s.Msgs = append(older, s.Msgs...)
}

func (s *ListState) View(c *ui.Context) {
	tk := theme.TokensOf(c)
	// Bind the key to this state (a key function made in a constructor would
	// capture the constructor's local copy, not this value).
	s.State.Key = func(i int) any { return s.Msgs[i].ID }
	s.State.FollowEnd = true
	s.State.FollowAnimation = &ui.Smooth
	page(c, tk, "2 · 长列表虚拟化与滚动锚定",
		"1000 条变高消息：只构建视口内的行；在顶部加载更早消息时，阅读位置保持不动；位于底部时持续跟随新内容。", func() {
			cardBox(c, tk, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if action.Button(c, "上翻加载 20 条", action.ButtonProps{Variant: action.Primary}).Clicked() {
						s.Prepend(20)
					}
					if action.Button(c, "跳到底部", action.ButtonProps{}).Clicked() {
						s.State.ScrollToEnd()
					}
					ui.Text(c, "列表滚动区可拖动 / 滚轮 / 触控板；上滑离开底部后停止跟随").FontSize(11).TextColor(tk.TextTertiary)
				})
				ui.Column(c).Height(430).AlignSelf(ui.Stretch).Radius(10).Background(tk.BgLayout).Border(1, tk.BorderSecondary).Clip().Children(func() {
					built, firstID, lastID := 0, 0, 0
					first := true
					t0 := time.Now()
					ui.List(c, &s.State, len(s.Msgs), func(i int) {
						m := s.Msgs[i]
						if first {
							first = false
							firstID = m.ID
						}
						lastID = m.ID
						built++
						listRowView(c, tk, m)
					}).Grow(1).Basis(0).Padding(4, 10, 12, 10).Gap(8)
					s.Built, s.FirstID, s.LastID = built, firstID, lastID
					s.LastBuild = time.Since(t0)
					s.Builds++
				})
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				chip(c, tk, "总条数", fmt.Sprintf("%d", len(s.Msgs)))
				chip(c, tk, "本帧构建行", fmt.Sprintf("%d", s.Built))
				first, last := "-", "-"
				if s.Built > 0 {
					first, last = fmt.Sprintf("#%d", s.FirstID), fmt.Sprintf("#%d", s.LastID)
				}
				chip(c, tk, "首行 → 末行", first+" → "+last)
				chip(c, tk, "单帧构建耗时", fmt.Sprintf("%.2f ms", float64(s.LastBuild.Microseconds())/1000))
			})
			ui.Text(c, "注：紧接视口外的行由列表按已测高度估算；构建计数器只统计本帧实际调用行构建器的次数。").FontSize(12).TextColor(tk.TextTertiary)
		})
}

func listRowView(c *ui.Context, tk *theme.Tokens, m Row) {
	bg := tk.FillTertiary
	if m.Mine {
		bg = tk.FillQuaternary
	}
	row := ui.Column(c).Key(m.ID).AlignSelf(ui.Stretch).Height(m.Height).Padding(8, 12).Radius(10).Background(bg).Clip()
	row.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			badge := "DeepSeek"
			if m.Mine {
				badge = "你"
			}
			ui.Text(c, fmt.Sprintf("#%d", m.ID)).FontSize(10).FontWeight(600).TextColor(tk.TextTertiary)
			ui.Text(c, badge).FontSize(10).FontWeight(600).TextColor(tk.TextTertiary)
			ui.Text(c, fmt.Sprintf("%.0f DIP · %d 行", m.Height, m.Lines)).FontSize(10).TextColor(tk.TextQuaternary)
		})
		ui.Text(c, strings.Join(rowBody(m), "\n")).FontSize(13).LineHeight(1.45).TextColor(tk.Text).MaxLines(3)
	})
}
