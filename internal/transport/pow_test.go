package transport

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// Vectors from directly calling the official DeepSeek WASM (DeepSeekHashV1:
// SHA3-256 with Keccak round 0 skipped).
func TestDeepSeekHashV1Vectors(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "e594808bc5b7151ac160c6d39a02e0a8e261ed588578403099e3561dc40c26b3"},
		{"testsalt_1700000000_42", "d4a2ea58c89e40887c933484868380c6f803eaa8dc53a3b9df8e431b921a4f09"},
		{"testsalt_1700000000_100000", "abea2f35796b65486e9be1b36f7878c66cab021e96faa473fdf4decd31f9ba30"},
		{"abc123salt_1700000000_12345", "74b3b7452745b70e85eb32ee7f0a9ec0381d42dd5137b695da915e104fc390e1"},
		{strings.Repeat("x", 300), ""},
	}
	for _, c := range cases[:4] {
		h := deepSeekHashV1([]byte(c.in))
		if got := hex.EncodeToString(h[:]); got != c.want {
			t.Errorf("hash(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestSolvePowAndHeader(t *testing.T) {
	cases := []struct {
		salt   string
		expire int64
		answer int64
		diff   int64
	}{
		{"testsalt", 1700000000, 42, 1000},
		{"testsalt", 1700000000, 500, 2000},
		{"abc123salt", 1700000000, 12345, 20000},
	}
	for _, tc := range cases {
		h := deepSeekHashV1([]byte(powPrefix(PowChallenge{Salt: tc.salt, ExpireAt: tc.expire}) + strconv.FormatInt(tc.answer, 10)))
		c := PowChallenge{
			Algorithm:  "DeepSeekHashV1",
			Challenge:  hex.EncodeToString(h[:]),
			Salt:       tc.salt,
			ExpireAt:   tc.expire,
			Signature:  "sig",
			Difficulty: tc.diff,
		}
		got, err := SolvePow(c)
		if err != nil || got != tc.answer {
			t.Fatalf("salt=%q answer=%d: got=%d err=%v", tc.salt, tc.answer, got, err)
		}
	}
	c := PowChallenge{
		Algorithm:  "DeepSeekHashV1",
		Challenge:  "d4a2ea58c89e40887c933484868380c6f803eaa8dc53a3b9df8e431b921a4f09",
		Salt:       "testsalt",
		ExpireAt:   1700000000,
		Signature:  "fixedsig",
		Difficulty: 1000,
	}
	ans, err := SolvePow(c)
	if err != nil || ans != 42 {
		t.Fatalf("answer = %d, err=%v", ans, err)
	}
	hdr, err := PowHeader(c, "/api/v0/chat/completion")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(hdr)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["answer"] != float64(42) || payload["target_path"] != "/api/v0/chat/completion" {
		t.Fatalf("unexpected payload keys: %v", payload)
	}
	if payload["salt"] != "testsalt" || payload["signature"] != "fixedsig" || payload["challenge"] != c.Challenge {
		t.Fatalf("header fields mismatch")
	}
	if _, ok := payload["expire_at"]; ok {
		t.Fatalf("expire_at must not be in header: %v", payload)
	}
}

func TestPowChallengeFromBiz(t *testing.T) {
	raw := json.RawMessage(`{"challenge":{"algorithm":"DeepSeekHashV1","challenge":"ab","salt":"s","signature":"g","difficulty":10,"expire_at":1700000000,"expire_after":2}}`)
	c, err := PowChallengeFromBiz(raw, "/api/v0/chat/completion")
	if err != nil {
		t.Fatal(err)
	}
	if c.Difficulty != 10 || c.ExpireAt != 1700000000 || c.TargetPath != "/api/v0/chat/completion" {
		t.Fatalf("bad challenge: %+v", c)
	}
	if _, err := PowChallengeFromBiz(json.RawMessage(`{}`), "x"); err == nil {
		t.Fatal("empty challenge accepted")
	}
}
