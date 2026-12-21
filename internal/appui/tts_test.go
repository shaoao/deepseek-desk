package appui

import (
	"errors"
	"io"
	"math"
	"os"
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

func TestHasVisibleTextSkipsWhitespaceAndRefs(t *testing.T) {
	if hasVisibleText("  \n[reference:0][reference:12]\t") {
		t.Fatal("markers only should not count as visible text")
	}
	if !hasVisibleText("前文[reference:0]") {
		t.Fatal("text before marker should be visible")
	}
	if !hasVisibleText("[reference:x]") {
		t.Fatal("malformed marker is ordinary text")
	}
}

func TestTrimPartialRefTailOnly(t *testing.T) {
	long := strings.Repeat("内容", 20000)
	if got := trimPartialRef(long + "[reference:"); got != long {
		t.Fatalf("partial marker not trimmed")
	}
	if got := trimPartialRef(long + "[reference:12]"); got != long+"[reference:12]" {
		t.Fatalf("complete marker changed: %q", got[len(got)-16:])
	}
}

func TestRefSourceIncrementalCache(t *testing.T) {
	a := &App{}
	first := a.refSource("m1", "增长[reference:0]")
	if !strings.Contains(first, "增长") || strings.Contains(first, "[reference:") {
		t.Fatalf("first = %q", first)
	}
	second := a.refSource("m1", "增长[reference:0]，下降[reference:1]")
	if !strings.Contains(second, "下降") || strings.Contains(second, "[reference:") {
		t.Fatalf("second = %q", second)
	}
	if !strings.HasPrefix(second, first) {
		t.Fatalf("incremental output does not extend previous: %q", second)
	}
}

func TestThinkTailBoundedWindow(t *testing.T) {
	s := strings.Repeat("思", 5000) + "\n\n最新结论"
	tail, truncated := thinkTail(s, 100)
	if !truncated {
		t.Fatal("expected truncation")
	}
	if len(tail) > 100*3+16 {
		t.Fatalf("tail too long: %d bytes", len(tail))
	}
	if !strings.Contains(tail, "最新结论") {
		t.Fatalf("tail lost latest content: %q", tail)
	}
	if small, tr := thinkTail("短思考", 100); tr || small != "短思考" {
		t.Fatalf("short content changed: %q %v", small, tr)
	}
}

func TestWriteHTMLPreview(t *testing.T) {
	path, err := writeHTMLPreview("<!doctype html><h1>预览</h1>")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "预览") || !strings.HasSuffix(path, ".html") {
		t.Fatalf("preview = %q (%s)", b, path)
	}
}
