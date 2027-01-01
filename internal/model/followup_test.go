package model

import (
	"strings"
	"testing"
)

func TestParseFollowupsVariantsAndCleaning(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []string
	}{
		{"array", `["为什么会这样？", "具体怎么做", "还有别的办法吗"]`, []string{"为什么会这样？", "具体怎么做", "还有别的办法吗"}},
		{"object", `{"suggestions":["1. 第一个问题","2、“第二个问题”","- 第三个问题","第四个问题"]}`, []string{"第一个问题", "第二个问题", "第三个问题"}},
		{"lines", "怎么开始？\n\n怎么优化？\n和别的方案比呢？", []string{"怎么开始？", "怎么优化？", "和别的方案比呢？"}},
		{"dedupe", `["同样的问题","同样的问题","另一个问题","第三个"]`, []string{"同样的问题", "另一个问题", "第三个"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := "正文结束。\n\n" + FollowupStart + "\n" + tc.body + "\n" + FollowupEnd
			got := ParseFollowups(msg)
			if len(got) != len(tc.want) {
				t.Fatalf("got %q want %q", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("item %d = %q want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
	if got := ParseFollowups("没有隐藏块"); len(got) != 0 {
		t.Fatalf("expected nil for plain text, got %q", got)
	}
}

func TestFollowupBlockHiddenFromUserText(t *testing.T) {
	output := "这是回答正文。\n\n" + FollowupStart + "\n[\"建议一\",\"建议二\",\"建议三\"]\n" + FollowupEnd
	if got := StripToneBlocks(output); got != "这是回答正文。" {
		t.Fatalf("StripToneBlocks = %q", got)
	}
	if got := VisibleAssistantText(output, false); got != "这是回答正文。" {
		t.Fatalf("VisibleAssistantText = %q", got)
	}
	if got := VisibleAssistantText("这是回答正文。\n\n<!-- deepmac:follow", true); got != "这是回答正文。" {
		t.Fatalf("live partial marker leaked: %q", got)
	}
	if got := ExtractHiddenBlocks(output); !strings.Contains(got, FollowupStart) {
		t.Fatalf("ExtractHiddenBlocks missed followups: %q", got)
	}
}

func TestFollowupTaskStripsCleanlyAndKeepsNestedExample(t *testing.T) {
	msg := "你好" + "\n\n" + FollowupTaskBlock()
	got := StripToneBlocks(msg)
	if got != "你好" {
		t.Fatalf("task block leaked into visible text: %q", got)
	}
	task := FollowupTaskBlock()
	if !strings.HasPrefix(task, FollowupTaskStart) || !strings.HasSuffix(task, FollowupTaskEnd) {
		t.Fatalf("task block must use outer task markers")
	}
	if !strings.Contains(task, FollowupStart) || !strings.Contains(task, FollowupEnd) {
		t.Fatalf("task block should show the output example marker pair")
	}
	if ParseFollowups(msg) != nil {
		t.Fatalf("task block should not be parsed as suggestions")
	}
}
