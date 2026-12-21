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
	TargetPath string `json:"-"`
}

// SolvePow finds the smallest answer i in [0, difficulty) such that the
// 6-byte Keccak sponge digest of salt+"_"+signature+"_"+decimal(i) equals the
// hex challenge. This mirrors DeepSeek's DeepSeekHashV1 worker, which uses a
// rate-168 / capacity-32 sponge with domain byte 0x06 and a 48-bit digest.
func SolvePow(c PowChallenge) (int64, error) {
	if c.Algorithm != "" && c.Algorithm != "DeepSeekHashV1" {
		return 0, fmt.Errorf("pow: unsupported algorithm")
	}
	if c.Difficulty <= 0 {
		return 0, errors.New("pow: invalid difficulty")
	}
	if len(c.Challenge) == 0 || len(c.Challenge)%2 != 0 {
		return 0, errors.New("pow: invalid challenge")
	}
	want, err := hex.DecodeString(c.Challenge)
	if err != nil {
		return 0, errors.New("pow: challenge is not hex")
	}
	// The worker squeezes exactly 6 bytes before comparing the hex string.
	// Challenges longer than 12 hex chars could never match; keep the
	// comparison faithful to the frontend instead of truncating silently.
	prefix := c.Salt + "_" + c.Signature + "_"
	var buf []byte
	for i := int64(0); i < c.Difficulty; i++ {
		buf = append(buf[:0], prefix...)
		buf = strconv.AppendInt(buf, i, 10)
		sum := sponge6(buf)
		if len(want) == 6 && string(sum[:]) == string(want) {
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

const (
	keccakRate   = 168 // 200 - 2*16 (capacity 256 bits)
	keccakRounds = 24
)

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

func keccakF1600(a *[25]uint64) {
	var c [5]uint64
	var b [25]uint64
	for round := 0; round < keccakRounds; round++ {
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

func absorbBlock(a *[25]uint64, block []byte) {
	for i := 0; i < keccakRate/8; i++ {
		a[i] ^= binary.LittleEndian.Uint64(block[i*8:])
	}
	keccakF1600(a)
}

// sponge6 hashes data with the DeepSeekHashV1 sponge and returns 6 bytes.
func sponge6(data []byte) [6]byte {
	var a [25]uint64
	var block [keccakRate]byte
	for len(data) >= keccakRate {
		absorbBlock(&a, data[:keccakRate])
		data = data[keccakRate:]
	}
	copy(block[:], data)
	block[len(data)] ^= 0x06
	block[keccakRate-1] ^= 0x80
	absorbBlock(&a, block[:])
	var lane [8]byte
	var out [6]byte
	binary.LittleEndian.PutUint64(lane[:], a[0])
	copy(out[:], lane[:6]) // first 6 bytes of lane 0, little endian
	return out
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
