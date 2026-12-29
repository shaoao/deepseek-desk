package appui

import (
	"testing"

	"deepmac/internal/model"
)

func TestDefaultCodeFontIsMonacoEverywhere(t *testing.T) {
	if defaultCodeFont != "Monaco" {
		t.Fatalf("default code font = %q, want Monaco", defaultCodeFont)
	}
	// Empty setting means the default, not system mono.
	light := buildMDThemeWithPalette(lightPalette(), 15, 1.7)
	applyMDFonts(light, model.Settings{}, lightPalette())
	if light.CodeFont != "Monaco" {
		t.Fatalf("light markdown code font = %q, want Monaco", light.CodeFont)
	}
	pp := paperPalette()
	paper := buildThinkMDThemePalette(pp, 13.5, 1.7)
	applyMDFonts(paper, model.Settings{}, pp)
	if paper.CodeFont != "Monaco" {
		t.Fatalf("paper markdown code font = %q, want Monaco", paper.CodeFont)
	}
	if got := codeFontFor(palette{}); got != "Monaco" {
		t.Fatalf("palette fallback code font = %q", got)
	}
	// An explicit user choice still wins.
	custom := buildMDThemeWithPalette(lightPalette(), 15, 1.7)
	applyMDFonts(custom, model.Settings{CodeFont: "Menlo"}, lightPalette())
	if custom.CodeFont != "Menlo" {
		t.Fatalf("custom code font = %q, want Menlo", custom.CodeFont)
	}
}

func TestGenerationStatsRetainedFifteenDays(t *testing.T) {
	if model.GenerationStatDays != 15 {
		t.Fatalf("GenerationStatDays = %d, want 15", model.GenerationStatDays)
	}
}
