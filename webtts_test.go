package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestDecodePCMFrame(t *testing.T) {
	// seq = 7（大端），随后三个小端 int16：0, 16384, -16384
	frame := make([]byte, 4+6)
	binary.BigEndian.PutUint32(frame[:4], 7)
	neg := int16(-16384)
	binary.LittleEndian.PutUint16(frame[4:6], 0)
	binary.LittleEndian.PutUint16(frame[6:8], 16384)
	binary.LittleEndian.PutUint16(frame[8:10], uint16(neg))

	got := decodePCMFrame(frame)
	if len(got) != 3 {
		t.Fatalf("采样数不符：%d，期望 3", len(got))
	}
	want := []float32{0, 0.5, -0.5}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 1e-6 {
			t.Fatalf("采样 %d 不符：%f，期望 %f", i, got[i], want[i])
		}
	}
}

func TestDecodePCMFrameShort(t *testing.T) {
	if got := decodePCMFrame([]byte{1, 2, 3}); got != nil {
		t.Fatalf("过短帧应返回 nil，得到 %v", got)
	}
}
