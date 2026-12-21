package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 动效令牌：交互反馈用低回弹弹簧，颜色与透明度用指数缓出曲线。
var (
	motionSnap   = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}}
	motionSoft   = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0}}
	motionGentle = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.05}}
	motionLift   = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.2}}
	motionQuick  = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	motionColor  = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut, Oklab: true}

	pageTransition = ui.ElementTransition{
		Animation:    &motionGentle,
		Enter:        &ui.Motion{Y: 10},
		Exit:         &ui.Motion{Y: -6},
		ExitDuration: 150 * time.Millisecond,
	}
	sheetTransition = ui.ElementTransition{
		Animation:    &motionSnap,
		Enter:        &ui.Motion{Scale: 0.94, Y: 10},
		Exit:         &ui.Motion{Scale: 0.96, Y: 6},
		ExitDuration: 140 * time.Millisecond,
	}
	fadeTransition = ui.ElementTransition{
		Animation:    &motionQuick,
		Enter:        &ui.Motion{},
		Exit:         &ui.Motion{},
		ExitDuration: 120 * time.Millisecond,
	}
	rowTransition = ui.ElementTransition{
		Animation:    &motionSnap,
		Enter:        &ui.Motion{Y: 6, X: -6},
		Exit:         &ui.Motion{X: -10},
		ExitDuration: 120 * time.Millisecond,
	}
)

// palette 是界面用到的全部语义色，浅色与深色各一套。
type palette struct {
	dark bool

	bg        ui.Color // 内容区背景
	card      ui.Color // 卡片 / 气泡 / 输入框
	cardHover ui.Color
	cardPress ui.Color
	hairline  ui.Color // 发丝分割线
	line      ui.Color // 控件描边

	text  ui.Color
	muted ui.Color

	accent        ui.Color
	accentHover   ui.Color
	accentPressed ui.Color
	accentLight   ui.Color // 品牌渐变亮端
	accentText    ui.Color
	accentSoft    ui.Color // 选中态 / 标签底色
	accentSoftHi  ui.Color
	accentLine    ui.Color

	userBubble ui.Color
	userText   ui.Color

	sidebarSolid ui.Color // 无毛玻璃时的侧栏底色
	shadow       ui.Color
	shadowSoft   ui.Color
	backdrop     ui.Color

	danger     ui.Color
	dangerSoft ui.Color
	success    ui.Color
	warning    ui.Color
	codeBg     ui.Color
}

func paletteFor(dark bool) palette {
	if dark {
		return palette{
			dark:          true,
			bg:            ui.Hex("#1A1A1D"),
			card:          ui.Hex("#252529"),
			cardHover:     ui.Hex("#2F2F35"),
			cardPress:     ui.Hex("#3A3A41"),
			hairline:      ui.RGBA(255, 255, 255, 0.08),
			line:          ui.RGBA(255, 255, 255, 0.16),
			text:          ui.Hex("#F2F2F5"),
			muted:         ui.Hex("#9B9BA4"),
			accent:        ui.Hex("#6E8BFF"),
			accentHover:   ui.Hex("#829BFF"),
			accentPressed: ui.Hex("#5B78F2"),
			accentLight:   ui.Hex("#9AA9FF"),
			accentText:    ui.Hex("#FFFFFF"),
			accentSoft:    ui.RGBA(110, 139, 255, 0.16),
			accentSoftHi:  ui.RGBA(110, 139, 255, 0.24),
			accentLine:    ui.RGBA(110, 139, 255, 0.45),
			userBubble:    ui.Hex("#2A3354"),
			userText:      ui.Hex("#E7ECFF"),
			sidebarSolid:  ui.Hex("#1F1F23"),
			shadow:        ui.RGBA(0, 0, 0, 0.45),
			shadowSoft:    ui.RGBA(0, 0, 0, 0.30),
			backdrop:      ui.RGBA(0, 0, 0, 0.50),
			danger:        ui.Hex("#FF453A"),
			dangerSoft:    ui.RGBA(255, 69, 58, 0.16),
			success:       ui.Hex("#30D158"),
			warning:       ui.Hex("#FF9F0A"),
			codeBg:        ui.Hex("#202024"),
		}
	}
	return palette{
		dark:          false,
		bg:            ui.Hex("#FFFFFF"),
		card:          ui.Hex("#F5F5F7"),
		cardHover:     ui.Hex("#ECECEF"),
		cardPress:     ui.Hex("#E1E1E6"),
		hairline:      ui.RGBA(0, 0, 0, 0.08),
		line:          ui.RGBA(0, 0, 0, 0.14),
		text:          ui.Hex("#1D1D1F"),
		muted:         ui.Hex("#6E6E73"),
		accent:        ui.Hex("#4D6BFE"),
		accentHover:   ui.Hex("#4160F5"),
		accentPressed: ui.Hex("#3552E0"),
		accentLight:   ui.Hex("#7C93FF"),
		accentText:    ui.Hex("#FFFFFF"),
		accentSoft:    ui.RGBA(77, 107, 254, 0.10),
		accentSoftHi:  ui.RGBA(77, 107, 254, 0.16),
		accentLine:    ui.RGBA(77, 107, 254, 0.35),
		userBubble:    ui.Hex("#E9EEFF"),
		userText:      ui.Hex("#1B2559"),
		sidebarSolid:  ui.Hex("#F5F5F7"),
		shadow:        ui.RGBA(0, 0, 0, 0.14),
		shadowSoft:    ui.RGBA(0, 0, 0, 0.07),
		backdrop:      ui.RGBA(0, 0, 0, 0.28),
		danger:        ui.Hex("#FF3B30"),
		dangerSoft:    ui.RGBA(255, 59, 48, 0.10),
		success:       ui.Hex("#34C759"),
		warning:       ui.Hex("#FF9500"),
		codeBg:        ui.Hex("#F6F6F8"),
	}
}

// themeFor 基于系统浅/深主题派生应用主题：保留系统字体与度量，替换为品牌色板。
func themeFor(dark bool, fontSize float32) *ui.Theme {
	p := paletteFor(dark)
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	if fontSize < 12 || fontSize > 20 {
		fontSize = 15
	}
	t.Background = p.bg
	t.Surface = p.card
	t.SurfaceHover = p.cardHover
	t.SurfacePressed = p.cardPress
	t.Border = p.line
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accentPressed
	t.AccentText = p.accentText
	t.Danger = p.danger
	t.Warning = p.warning
	t.Success = p.success
	t.Selection = p.accent.Alpha(0.24)
	t.Focus = p.accent
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	if dark {
		t.Inverse = ui.Hex("#F2F2F5")
		t.InverseText = ui.Hex("#1A1A1D")
		t.Scrollbar = ui.RGBA(255, 255, 255, 0.22)
	} else {
		t.Inverse = ui.Hex("#1D1D1F")
		t.InverseText = ui.Hex("#FFFFFF")
		t.Scrollbar = ui.RGBA(0, 0, 0, 0.22)
	}
	t.ScrollbarWidth = 7
	t.Radius = 10
	t.Spacing = 4
	t.FontSize = fontSize
	t.TooltipDelay = 420 * time.Millisecond
	return t
}

func markdownThemeFor(p palette, fontSize float32) *markdown.Theme {
	return &markdown.Theme{
		FontSize:            fontSize + 1,
		LineHeight:          1.62,
		Text:                p.text,
		Muted:               p.muted,
		Link:                p.accent,
		Strong:              p.text,
		StrongWeight:        650,
		Code:                p.text,
		CodeBackground:      p.codeBg,
		BlockSpacing:        0.82,
		ItemSpacing:         0.32,
		CodeBlockBackground: p.codeBg,
		CodeBlockBorder:     p.hairline,
		CodeBlockRadius:     12,
		Rule:                p.hairline,
		QuoteBar:            p.accent.Alpha(0.45),
		QuoteText:           p.muted,
		TableBorder:         p.hairline,
		TableHeader:         p.codeBg,
		Checkbox:            p.accent,
		Headings: [6]markdown.HeadingStyle{
			{Size: 1.48, Weight: 700},
			{Size: 1.28, Weight: 700},
			{Size: 1.14, Weight: 650},
			{Size: 1.05, Weight: 650},
			{Size: 1, Weight: 650},
			{Size: 0.95, Weight: 650},
		},
	}
}
