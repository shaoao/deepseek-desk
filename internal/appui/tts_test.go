package appui

import (
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"deepmac/internal/transport"
)

func TestPCMDecoderPrebuffersAndConverts(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	d := &pcmStreamDecoder{r: pr, prebuf: 8}
	dst := make([]float32, 2)
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := d.Read(dst)
		done <- result{n, err}
	}()
	// First 4 bytes are fewer than the 8-byte prebuffer: Read must wait.
	if _, err := pw.Write([]byte{0x00, 0x80, 0x00, 0x00}); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		t.Fatalf("Read returned early: %+v", r)
	case <-time.After(40 * time.Millisecond):
	}
	// 0x4000 = 0.5, 0x7fff ≈ 1.0.
	if _, err := pw.Write([]byte{0x00, 0x40, 0xff, 0x7f}); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil || r.n != 2 {
			t.Fatalf("first Read = %+v", r)
		}
	case <-time.After(time.Second):
		t.Fatal("Read did not release after prebuffer")
	}
	if dst[0] != -1 || dst[1] != 0 {
		t.Fatalf("samples = %v %v, want -1 0", dst[0], dst[1])
	}
	n, err := d.Read(dst)
	if err != nil || n != 2 {
		t.Fatalf("second Read = %d %v", n, err)
	}
	if math.Abs(float64(dst[0]-0.5)) > 1e-4 || math.Abs(float64(dst[1]-1)) > 2e-4 {
		t.Fatalf("samples = %v %v, want 0.5 ~1", dst[0], dst[1])
	}
	_ = pw.Close()
	if n, err := d.Read(dst); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("final Read = %d %v, want EOF", n, err)
	}
}

func TestPCMDecoderDropsTrailingOddByte(t *testing.T) {
	d := &pcmStreamDecoder{r: strings.NewReader("\x01\x00\x02"), prebuf: 1}
	dst := make([]float32, 4)
	n, err := d.Read(dst)
	if err != nil || n != 1 {
		t.Fatalf("Read = %d %v", n, err)
	}
	if n, err := d.Read(dst); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("Read after odd byte = %d %v", n, err)
	}
}

func TestReadErrorText(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{4, "今日朗读次数已达上限，请稍后再试"},
		{5, "操作过于频繁，请稍后再试"},
		{6, "该内容暂不支持朗读"},
		{7, "当前语言暂不支持朗读，可尝试切换音色"},
		{8, "该音色不支持当前语言，请切换音色"},
		{11, "当前账号无法使用朗读功能"},
		{3, "朗读失败，请稍后再试"},
	}
	for _, tc := range cases {
		err := &transport.Error{Kind: transport.ErrProtocol, Op: "tts", Code: tc.code}
		if got := readErrorText(err); got != tc.want {
			t.Fatalf("code %d = %q, want %q", tc.code, got, tc.want)
		}
	}
	if got := readErrorText(&transport.Error{Kind: transport.ErrNetwork, Op: "tts"}); !strings.HasPrefix(got, "朗读失败：") {
		t.Fatalf("network error text = %q", got)
	}
}

func TestFallbackVoicesMatchServerIDs(t *testing.T) {
	want := map[string]string{"mira": "贝壳", "echo": "白浪", "stella": "海星", "tide": "暗潮"}
	if len(fallbackVoices) != len(want) {
		t.Fatalf("fallback voices = %+v", fallbackVoices)
	}
	for _, v := range fallbackVoices {
		if want[v.ID] != v.Name {
			t.Fatalf("voice %s = %q, want %q", v.ID, v.Name, want[v.ID])
		}
	}
}
