package i18n

import (
	"strings"
	"testing"
	"unicode"
)

func TestEnglishCopyIsCompleteAndEnglish(t *testing.T) {
	required := []string{
		"快捷键", "手绘", "手绘主题色", "搜索对话", "发送（Enter）",
		"最近 %d 天", "代码", "压缩包", "图片", "音频", "视频",
		"关闭发送动画，消息直接出现，干净利落不打扰阅读",
		"更新日志", "全部版本", "最近 5 版", "最近 3 版", "当前版本",
	}
	for _, key := range required {
		val, ok := enText[key]
		if !ok || strings.TrimSpace(val) == "" {
			t.Errorf("missing English copy for %q", key)
		}
	}
	// Keep small segmented controls and buttons compact: these sit in tight
	// rows and must not be wide English words that clip.
	for key, maxRunes := range map[string]int{
		"微宽": 8, "确认运行": 10, "成功": 8, "运行成功": 8,
		"手绘": 10, "快捷键": 12, "快捷指令": 12,
	} {
		val := enText[key]
		if n := len([]rune(val)); n > maxRunes {
			t.Errorf("English copy for %q is too long for compact controls: %q (%d runes, max %d)", key, val, n, maxRunes)
		}
	}
	for key, val := range enText {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(val) == "" {
			t.Errorf("empty entry for %q", key)
		}
		for _, r := range val {
			if unicode.Is(unicode.Han, r) {
				t.Errorf("English copy for %q still contains Chinese: %q", key, val)
				break
			}
		}
	}
}

func TestEnglishToggleAndFallback(t *testing.T) {
	prev := English()
	defer SetEnglish(prev)
	SetEnglish(false)
	if got := T("快捷键"); got != "快捷键" {
		t.Fatalf("Chinese mode should keep source text, got %q", got)
	}
	SetEnglish(true)
	if got := T("快捷键"); got != enText["快捷键"] {
		t.Fatalf("English mode should translate, got %q", got)
	}
	if got := T("未知词条"); got != "未知词条" {
		t.Fatalf("unknown strings should fall back to the source, got %q", got)
	}
	if got := Tf("最近 %d 天", 7); !strings.Contains(got, "7") {
		t.Fatalf("Tf should format translated strings, got %q", got)
	}
}
