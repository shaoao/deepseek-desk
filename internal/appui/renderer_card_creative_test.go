package appui

import (
	"testing"
	"time"
)

func TestCountdownParseAndDefaultIndex(t *testing.T) {
	for _, s := range []string{"2027-02-06", "2027/02/06", "2027-2-6", "2027/2/6"} {
		dt, ok := countdownParseDate(s)
		if !ok || dt.Year() != 2027 || dt.Month() != 2 || dt.Day() != 6 {
			t.Fatalf("parse date %q = %v ok=%v", s, dt, ok)
		}
	}
	for _, s := range []string{"09:30", "9:30", "9:30 AM", "9:30AM"} {
		h, m, ok := countdownParseClock(s)
		if !ok || h != 9 || m != 30 {
			t.Fatalf("parse clock %q = %d:%d ok=%v", s, h, m, ok)
		}
	}
	spec, err := cardParse(`{"type":"countdown","title":"重要日子","events":[{"name":"已过去","date":"2026-01-01"},{"name":"最近的未来","date":"2027-01-05"},{"name":"更远","date":"2027-06-01"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.CDEvents) != 3 {
		t.Fatalf("events = %d", len(spec.CDEvents))
	}
	now := time.Date(2027, 1, 1, 15, 0, 0, 0, time.Local)
	if idx := countdownDefaultIdx(spec.CDEvents, now); idx != 1 {
		t.Fatalf("default idx = %d, want 1", idx)
	}
	if d := countdownDays(now, time.Date(2027, 1, 5, 9, 30, 0, 0, time.Local)); d != 4 {
		t.Fatalf("days = %d, want 4", d)
	}
	if got := countdownMetaText(0); got != "就是今天" {
		t.Fatalf("meta today = %q", got)
	}

	single, err := cardParse(`{"type":"days-until","name":"元旦","date":"2027-01-01","note":"新一年"}`)
	if err != nil {
		t.Fatal(err)
	}
	if single.Type != "countdown" || len(single.CDEvents) != 1 || single.CDEvents[0].Name != "元旦" {
		t.Fatalf("single countdown parse = %+v", single.CDEvents)
	}
}

func TestPaletteNormalizeAndParse(t *testing.T) {
	for in, want := range map[string]string{"#abc": "#AABBCC", "abc": "#AABBCC", "#f6bd60": "#F6BD60", " #123456 ": "#123456"} {
		got, ok := normalizePaletteHex(in)
		if !ok || got != want {
			t.Fatalf("normalize %q = %q ok=%v, want %q", in, got, ok, want)
		}
	}
	if _, ok := normalizePaletteHex("not-a-color"); ok {
		t.Fatal("invalid hex accepted")
	}
	if _, err := cardParse(`{"type":"swatches","title":"暖阳","colors":["#f6bd60","zzz"]}`); err == nil {
		t.Fatal("invalid palette color should be rejected")
	}
	spec, err := cardParse(`{"type":"swatches","title":"暖阳","colors":["#f6bd60","#abc","#123456"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Type != "palette" {
		t.Fatalf("type = %q", spec.Type)
	}
	if len(spec.Colors) != 3 || spec.Colors[0] != "#F6BD60" || spec.Colors[1] != "#AABBCC" {
		t.Fatalf("colors = %q", spec.Colors)
	}
}

func TestTimelineStillParsesEventsAfterRawFieldSplit(t *testing.T) {
	spec, err := cardParse(`{"type":"timeline","title":"时间线","events":[{"time":"2024","title":"开始"},{"time":"2025","title":"上线"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Events) != 2 || spec.Events[0].Title != "开始" {
		t.Fatalf("timeline events = %+v", spec.Events)
	}
}
