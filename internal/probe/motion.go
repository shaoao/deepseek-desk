package probe

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// MotionState is the animation probe: a spring card whose target can be
// retargeted mid-flight, an ease-out bar, a 1.2 s breathing dot and an
// on-demand frame pacing sample.
type MotionState struct {
	Target     float32 // 0 or 200
	X          float32
	Velocity   float32
	EaseTarget float32 // 0 or 1
	EaseVal    float32

	Measuring bool
	Frames    int
	Total     int
	FPS       float32
	AvgFrame  time.Duration
	MaxFrame  time.Duration
	Sum       time.Duration
	started   time.Time
	last      time.Time
	Breath    float32

	autoStarted bool
	autoArmed   bool
}

const motionSampleFrames = 120

func (s *MotionState) View(c *ui.Context) {
	tk := theme.TokensOf(c)
	page(c, tk, "3 · 动画",
		"弹簧与曲线：Spring 在飞行中被改目标时继承当前速度；缓动用于状态颜色与显隐；空闲时不请求帧。", func() {
			// Frame pacing sample. It starts once, 1.2 s after the page first
			// shows, so a real run skips launch hitches and records the
			// display's steady pacing without needing a click.
			if !s.autoStarted {
				s.autoStarted = true
				s.autoArmed = true
				c.After(2500 * time.Millisecond)
			}
			if s.autoArmed && !s.Measuring && s.FPS == 0 {
				s.autoArmed = false
				s.Measuring = true
				s.Frames = 0
			}
			if s.Measuring {
				now := c.Now()
				if s.Frames == 0 {
					s.started = now
					s.last = now
					s.Sum, s.MaxFrame = 0, 0
				} else {
					dt := now.Sub(s.last)
					s.Sum += dt
					if dt > s.MaxFrame {
						s.MaxFrame = dt
					}
					s.last = now
				}
				s.Frames++
				if s.Frames >= motionSampleFrames {
					elapsed := now.Sub(s.started)
					s.AvgFrame = s.Sum / time.Duration(s.Frames-1)
					s.FPS = float32(float64(s.Frames-1) / elapsed.Seconds())
					s.Measuring = false
				} else {
					c.AnimationFrame()
				}
			}

			// 1.2 s breathing loop: the same phase every frame, no timers.
			phase := float64(c.Now().UnixNano()) / float64(time.Second)
			s.Breath = float32(0.5 + 0.5*math.Sin(2*math.Pi*phase/1.2))
			c.AnimationFrame() // keeps the demo breathing while this page is shown

			cardBox(c, tk, func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					targetLabel := "弹到右侧 →"
					if s.Target >= 100 {
						targetLabel = "← 弹回左侧（途中改目标）"
					}
					if action.Button(c, targetLabel, action.ButtonProps{Variant: action.Primary}).Clicked() {
						if s.Target >= 100 {
							s.Target = 0
						} else {
							s.Target = 200
						}
					}
					easeLabel := "缓动到 100%"
					if s.EaseTarget > 0.5 {
						easeLabel = "缓动回 0%"
					}
					if action.Button(c, easeLabel, action.ButtonProps{}).Clicked() {
						if s.EaseTarget > 0.5 {
							s.EaseTarget = 0
						} else {
							s.EaseTarget = 1
						}
					}
					if s.Measuring {
						ui.Text(c, fmt.Sprintf("采样中 %d / %d 帧…", s.Frames, motionSampleFrames)).FontSize(12).TextColor(tk.TextSecondary)
					} else if action.Button(c, "测量帧率（120 帧）", action.ButtonProps{}).Clicked() {
						s.Measuring = true
						s.Frames = 0
					}
				})

				// Stage: spring card + easing bar.
				stage := ui.Column(c).AlignSelf(ui.Stretch).Height(150).Padding(16, 16).Radius(10).
					Background(tk.BgLayout).Border(1, tk.BorderSecondary).Clip().Justify(ui.Center)
				stage.Children(func() {
					x := stage.AnimateTo("x", s.Target, ui.Snappy)
					vel := stage.Velocity("x")
					s.X, s.Velocity = x, vel
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(56, 56).Radius(14).Background(tk.Primary).Translate(x, 0)
					})
					ui.Box(c).AlignSelf(ui.Stretch).Height(8).Radius(4).Background(tk.FillTertiary).Margin(0, 0, 0, 6).Children(func() {
						e := stage.AnimateTo("ease", s.EaseTarget, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
						s.EaseVal = e
						ui.Box(c).Height(8).Radius(4).Background(tk.Primary).Width(8 + e*236)
					})
				})

				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Gap(6).Children(func() {
						chip(c, tk, "弹簧位置", fmt.Sprintf("%.1f DIP", s.X))
						chip(c, tk, "瞬时速度", fmt.Sprintf("%.0f DIP/s", s.Velocity))
					})
					ui.Column(c).Gap(6).Children(func() {
						chip(c, tk, "缓动进度", fmt.Sprintf("%.3f", s.EaseVal))
						chip(c, tk, "呼吸光点（1.2s 循环）", fmt.Sprintf("%.2f", s.Breath))
					})
					ui.Column(c).Gap(6).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(12, 12).Radius(6).Background(tk.Primary).Opacity(0.25 + 0.75*s.Breath)
							ui.Text(c, "等待首字时复用此光点").FontSize(11).TextColor(tk.TextTertiary)
						})
						reduce := "否"
						if c.Preferences().ReduceMotion {
							reduce = "是（弹簧立即到位，淡入保留）"
						}
						chip(c, tk, "系统减弱动态效果", reduce)
					})
				})
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				fps := "-"
				if s.FPS > 0 {
					fps = fmt.Sprintf("%.1f fps", s.FPS)
				}
				chip(c, tk, "实测采样帧率", fps)
				avg := "-"
				if s.AvgFrame > 0 {
					avg = fmt.Sprintf("%.2f ms", float64(s.AvgFrame.Microseconds())/1000)
				}
				chip(c, tk, "平均帧间隔", avg)
				maxF := "-"
				if s.MaxFrame > 0 {
					maxF = fmt.Sprintf("%.2f ms", float64(s.MaxFrame.Microseconds())/1000)
				}
				chip(c, tk, "最大帧间隔", maxF)
			})
			ui.Text(c, "帧率采样在本页请求 AnimationFrame 时按显示刷新节奏逐帧计数；当前显示器刷新率决定上限。").FontSize(12).TextColor(tk.TextTertiary)
		})
}
