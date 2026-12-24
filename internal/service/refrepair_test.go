package service

import (
	"testing"

	"deepmac/internal/model"
)

func TestMessagesNeedRefRepair(t *testing.T) {
	complete := model.Message{Role: model.RoleAssistant, Fragments: []model.Fragment{{
		Type: model.FragResponse, Content: "见[reference:0]和[reference:1]",
		References: []model.FragmentRef{{ID: "1"}, {ID: "2"}},
	}}}
	if messagesNeedRefRepair([]model.Message{complete}) {
		t.Fatal("complete references flagged for repair")
	}
	truncated := model.Message{Role: model.RoleAssistant, Fragments: []model.Fragment{{
		Type: model.FragResponse, Content: "前[reference:0]后[reference:10]",
		References: []model.FragmentRef{{ID: "10"}},
	}}}
	if !messagesNeedRefRepair([]model.Message{truncated}) {
		t.Fatal("truncated references not flagged for repair")
	}
	// Older payloads with no references table at all are not the streaming
	// truncation case and must not trigger refresh loops.
	noTable := model.Message{Role: model.RoleAssistant, Fragments: []model.Fragment{{
		Type: model.FragResponse, Content: "见[reference:0]",
	}}}
	if messagesNeedRefRepair([]model.Message{noTable}) {
		t.Fatal("payload without references table flagged")
	}
	if maxReferenceMarker("x[reference:12]y[reference:3]") != 12 {
		t.Fatal("maxReferenceMarker mismatch")
	}
}
