package transport

import (
	"encoding/json"
	"testing"
)

func TestConvertEventFinishAndHint(t *testing.T) {
	s := &bridgeStream{}
	ev, ok := s.convertEvent(jsEvent{T: "finish", Reason: "insufficient_system_resource"})
	if !ok || ev.Kind != EvFinish || ev.Reason != "insufficient_system_resource" {
		t.Fatalf("finish event = %+v ok=%v", ev, ok)
	}
	raw, _ := json.Marshal("服务器繁忙，请稍后再试")
	ev, ok = s.convertEvent(jsEvent{T: "hint", V: raw, Typ: "warning", Fin: "insufficient_system_resource", Clear: true})
	if !ok || ev.Kind != EvHint || ev.Content != "服务器繁忙，请稍后再试" ||
		ev.HintType != "warning" || ev.Reason != "insufficient_system_resource" || !ev.Clear {
		t.Fatalf("hint event = %+v ok=%v", ev, ok)
	}
	// A frag event's typ must keep decoding into FragTyp (not be shadowed).
	ev, ok = s.convertEvent(jsEvent{T: "frag", I: 2, Typ: "RESPONSE", Op: "append", V: raw})
	if !ok || ev.FragTyp != "RESPONSE" || ev.Index != 2 {
		t.Fatalf("frag event = %+v ok=%v", ev, ok)
	}
}
