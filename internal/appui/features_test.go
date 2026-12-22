package appui

import (
	"testing"

	"deepmac/internal/model"
)

func TestAttachFormatSupport(t *testing.T) {
	ok := []string{"a.pdf", "a.doc", "a.docx", "a.xlsx", "a.ppt", "a.pptx", "a.png", "a.jpg", "a.txt", "a.md", "main.go", "app.py", "x.tsx", "Dockerfile"}
	for _, name := range ok {
		if !isSupportedAttachName(name) {
			t.Fatalf("%s should be supported", name)
		}
	}
	bad := []string{"a.mp4", "a.mov", "a.avi", "a.mkv", "a.zip", "a.exe"}
	for _, name := range bad {
		if isSupportedAttachName(name) {
			t.Fatalf("%s should be rejected", name)
		}
	}
}

func TestUsageOutputTokensOnlyCountsOutput(t *testing.T) {
	u := &model.UsageBreakdown{Sections: []model.UsageSection{{Items: []model.UsageItem{
		{Title: "输入（缓存命中）", Quantity: "10,112.00 tokens"},
		{Title: "输入（缓存未命中）", Quantity: "566.00 tokens"},
		{Title: "输出", Quantity: "2,224.00 tokens"},
	}}}}
	if got := usageOutputTokens(u); got != 2224 {
		t.Fatalf("output tokens = %d, want 2224", got)
	}
	if got := usageOutputTokens(nil); got != 0 {
		t.Fatalf("nil output = %d", got)
	}
}

func TestCodeExtForDownloads(t *testing.T) {
	cases := map[string]string{"go": ".go", "python": ".py", "TypeScript": ".ts", "java": ".java", "": ".txt"}
	for lang, want := range cases {
		if got := codeExtForLang(lang); got != want {
			t.Fatalf("ext(%q) = %q, want %q", lang, got, want)
		}
	}
}
