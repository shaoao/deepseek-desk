package transport

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

// PowChallenge is the workload-proof challenge DeepSeek's web frontend solves
// before posting /api/v0/chat/completion. Only public per-request fields are
// kept; none of them are credentials.
type PowChallenge struct {
	Algorithm  string `json:"algorithm"`
	Challenge  string `json:"challenge"`
	Salt       string `json:"salt"`
	Signature  string `json:"signature"`
	Difficulty int64  `json:"difficulty"`
	ExpireAt   int64  `json:"expire_at"`
	TargetPath string `json:"-"`
}

// DeepSeekHashV1 is SHA3-256 (Keccak-f[1600], rate 136, capacity 64, domain
// 0x06, 32-byte digest) with the first Keccak round skipped: rounds 1..23.
// The server picks answer in [0, difficulty) and publishes challenge =
// hash(salt + "_" + expire_at + "_" + decimal(answer)); clients search for it.
func deepSeekHashV1(data []byte) [32]byte {
	const rate = 136
	var s [25]uint64
	for len(data) >= rate {
		for i := 0; i < rate/8; i++ {
			s[i] ^= binary.LittleEndian.Uint64(data[i*8:])
		}
		keccakF23(&s)
		data = data[rate:]
	}
	var block [rate]byte
	copy(block[:], data)
	block[len(data)] ^= 0x06
	block[rate-1] ^= 0x80
	for i := 0; i < rate/8; i++ {
		s[i] ^= binary.LittleEndian.Uint64(block[i*8:])
	}
	keccakF23(&s)
	var out [32]byte
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint64(out[i*8:], s[i])
	}
	return out
}

// powPrefix is the pre-nonce input: salt + "_" + expire_at + "_".
func powPrefix(c PowChallenge) string {
	return c.Salt + "_" + strconv.FormatInt(c.ExpireAt, 10) + "_"
}

// SolvePow finds the answer i in [0, difficulty) whose DeepSeekHashV1 digest
// of prefix + decimal(i) equals the 32-byte challenge.
func SolvePow(c PowChallenge) (int64, error) {
	if c.Algorithm != "" && c.Algorithm != "DeepSeekHashV1" {
		return 0, fmt.Errorf("pow: unsupported algorithm")
	}
	if c.Difficulty <= 0 {
		return 0, errors.New("pow: invalid difficulty")
	}
	if len(c.Challenge) != 64 {
		return 0, errors.New("pow: challenge must be 64 hex chars")
	}
	want, err := hex.DecodeString(c.Challenge)
	if err != nil {
		return 0, errors.New("pow: challenge is not hex")
	}
	var target [32]byte
	copy(target[:], want)
	t0 := binary.LittleEndian.Uint64(target[0:])
	t1 := binary.LittleEndian.Uint64(target[8:])
	t2 := binary.LittleEndian.Uint64(target[16:])
	t3 := binary.LittleEndian.Uint64(target[24:])
	prefix := powPrefix(c)
	// Fast path: the whole prefix + up to 19 decimal digits fits one rate
	// block, so each nonce is one absorb and one permutation with no alloc.
	if len(prefix)+20 <= 136 {
		var numBuf [24]byte
		for i := int64(0); i < c.Difficulty; i++ {
			var block [136]byte
			copy(block[:], prefix)
			pos := len(prefix)
			num := strconv.AppendInt(numBuf[:0], i, 10)
			copy(block[pos:], num)
			pos += len(num)
			block[pos] ^= 0x06
			block[135] ^= 0x80
			var s [25]uint64
			for k := 0; k < 136/8; k++ {
				s[k] = binary.LittleEndian.Uint64(block[k*8:])
			}
			keccakF23(&s)
			if s[0] == t0 && s[1] == t1 && s[2] == t2 && s[3] == t3 {
				return i, nil
			}
		}
		return 0, errors.New("pow: no solution in difficulty range")
	}
	// Generic fallback for unusually long salts.
	buf := make([]byte, 0, len(prefix)+24)
	buf = append(buf, prefix...)
	for i := int64(0); i < c.Difficulty; i++ {
		b := strconv.AppendInt(buf[:len(prefix)], i, 10)
		if deepSeekHashV1(b) == target {
			return i, nil
		}
	}
	return 0, errors.New("pow: no solution in difficulty range")
}

// PowHeader builds the X-DS-PoW-Response value for targetPath.
func PowHeader(c PowChallenge, targetPath string) (string, error) {
	answer, err := SolvePow(c)
	if err != nil {
		return "", err
	}
	return PowHeaderWithAnswer(c, targetPath, answer)
}

// PowHeaderWithAnswer is PowHeader with a solution already computed in SolvePow.
func PowHeaderWithAnswer(c PowChallenge, targetPath string, answer int64) (string, error) {
	payload := struct {
		Algorithm  string `json:"algorithm"`
		Challenge  string `json:"challenge"`
		Salt       string `json:"salt"`
		Answer     int64  `json:"answer"`
		Signature  string `json:"signature"`
		TargetPath string `json:"target_path"`
	}{c.Algorithm, c.Challenge, c.Salt, answer, c.Signature, targetPath}
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

const keccakRounds = 24

var keccakRC = [keccakRounds]uint64{
	0x0000000000000001, 0x0000000000008082, 0x800000000000808a, 0x8000000080008000,
	0x000000000000808b, 0x0000000080000001, 0x8000000080008081, 0x8000000000008009,
	0x000000000000008a, 0x0000000000000088, 0x0000000080008009, 0x000000008000000a,
	0x000000008000808b, 0x800000000000008b, 0x8000000000008089, 0x8000000000008003,
	0x8000000000008002, 0x8000000000000080, 0x000000000000800a, 0x800000008000000a,
	0x8000000080008081, 0x8000000000008080, 0x0000000080000001, 0x8000000080008008,
}

// keccakRot[x+5y] is the rho rotation offset of lane (x,y).
var keccakRot = [25]int{
	0, 1, 62, 28, 27,
	36, 44, 6, 55, 20,
	3, 10, 43, 25, 39,
	41, 45, 15, 21, 8,
	18, 2, 61, 56, 14,
}

// keccakF23 is the Keccak-f[1600] permutation without round 0, as
// DeepSeekHashV1 defines it.
func keccakF23(a *[25]uint64) {
	var c [5]uint64
	var b [25]uint64
	for round := 1; round < keccakRounds; round++ {
		// theta
		for x := 0; x < 5; x++ {
			c[x] = a[x] ^ a[x+5] ^ a[x+10] ^ a[x+15] ^ a[x+20]
		}
		for x := 0; x < 5; x++ {
			d := c[(x+4)%5] ^ bits.RotateLeft64(c[(x+1)%5], 1)
			for y := 0; y < 5; y++ {
				a[x+5*y] ^= d
			}
		}
		// rho and pi: B[y][2x+3y] = rot(A[x][y], rho[x][y])
		for x := 0; x < 5; x++ {
			for y := 0; y < 5; y++ {
				b[y+5*((2*x+3*y)%5)] = bits.RotateLeft64(a[x+5*y], keccakRot[x+5*y])
			}
		}
		// chi
		for x := 0; x < 5; x++ {
			for y := 0; y < 5; y++ {
				a[x+5*y] = b[x+5*y] ^ (^b[(x+1)%5+5*y] & b[(x+2)%5+5*y])
			}
		}
		// iota
		a[0] ^= keccakRC[round]
	}
}

// PowChallengeFromBiz extracts the challenge from a create_pow_challenge
// response body's biz_data object.
func PowChallengeFromBiz(raw json.RawMessage, targetPath string) (PowChallenge, error) {
	var wrap struct {
		Challenge PowChallenge `json:"challenge"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return PowChallenge{}, errors.New("pow: malformed challenge payload")
	}
	c := wrap.Challenge
	c.TargetPath = targetPath
	if strings.TrimSpace(c.Challenge) == "" || strings.TrimSpace(c.Salt) == "" {
		return PowChallenge{}, errors.New("pow: challenge payload missing fields")
	}
	return c, nil
}
