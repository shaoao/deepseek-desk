package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/tetratelabs/wazero"
)

//go:embed resources/sha3_wasm_bg.wasm
var powResources embed.FS

// powChallenge 是 /api/v0/chat/create_pow_challenge 返回的 biz_data.challenge。
type powChallenge struct {
	Algorithm  string  `json:"algorithm"`
	Challenge  string  `json:"challenge"`
	Salt       string  `json:"salt"`
	Difficulty float64 `json:"difficulty"`
	ExpireAt   int64   `json:"expire_at"`
	Signature  string  `json:"signature"`
}

type powResponse struct {
	Algorithm  string `json:"algorithm"`
	Challenge  string `json:"challenge"`
	Salt       string `json:"salt"`
	Answer     int64  `json:"answer"`
	Signature  string `json:"signature"`
	TargetPath string `json:"target_path"`
}

// powSolver 用网页端随附的 WASM 求解 DeepSeekHashV1，算法与官方一致。
type powSolver struct {
	once     sync.Once
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
	err      error
}

func (s *powSolver) init() error {
	s.once.Do(func() {
		b, err := powResources.ReadFile("resources/sha3_wasm_bg.wasm")
		if err != nil {
			s.err = err
			return
		}
		ctx := context.Background()
		s.runtime = wazero.NewRuntime(ctx)
		s.compiled, err = s.runtime.CompileModule(ctx, b)
		if err != nil {
			s.err = err
			return
		}
	})
	return s.err
}

// solve 返回 X-DS-PoW-Response 所需的 Base64(JSON) 值。
func (s *powSolver) solve(c powChallenge, targetPath string) (string, error) {
	if c.Challenge == "" || c.Algorithm != "DeepSeekHashV1" {
		return "", fmt.Errorf("不支持的工作量证明算法：%q", c.Algorithm)
	}
	if err := s.init(); err != nil {
		return "", err
	}
	ctx := context.Background()
	mod, err := s.runtime.InstantiateModule(ctx, s.compiled, wazero.NewModuleConfig())
	if err != nil {
		return "", err
	}
	defer mod.Close(ctx)

	mem := mod.Memory()
	sp := mod.ExportedFunction("__wbindgen_add_to_stack_pointer")
	alloc := mod.ExportedFunction("__wbindgen_export_0")
	solveFn := mod.ExportedFunction("wasm_solve")
	if sp == nil || alloc == nil || solveFn == nil || mem == nil {
		return "", errors.New("WASM 模块缺少必要导出")
	}

	neg16 := int32(-16)
	spRes, err := sp.Call(ctx, uint64(uint32(neg16)))
	if err != nil {
		return "", err
	}
	ret := uint32(spRes[0])
	defer func() { _, _ = sp.Call(ctx, 16) }()

	write := func(v string) (uint32, error) {
		res, err := alloc.Call(ctx, uint64(len(v)), 1)
		if err != nil {
			return 0, err
		}
		ptr := uint32(res[0])
		if !mem.Write(ptr, []byte(v)) {
			return 0, errors.New("写入 WASM 内存失败")
		}
		return ptr, nil
	}
	challengePtr, err := write(c.Challenge)
	if err != nil {
		return "", err
	}
	prefix := fmt.Sprintf("%s_%d_", c.Salt, c.ExpireAt)
	prefixPtr, err := write(prefix)
	if err != nil {
		return "", err
	}
	if _, err := solveFn.Call(ctx, uint64(ret), uint64(challengePtr), uint64(len(c.Challenge)),
		uint64(prefixPtr), uint64(len(prefix)), math.Float64bits(c.Difficulty)); err != nil {
		return "", err
	}
	buf, ok := mem.Read(ret, 16)
	if !ok || binary.LittleEndian.Uint32(buf[:4]) == 0 {
		return "", errors.New("工作量证明未找到解")
	}
	answer := int64(math.Floor(math.Float64frombits(binary.LittleEndian.Uint64(buf[8:16]))))
	resp, err := json.Marshal(powResponse{
		Algorithm:  c.Algorithm,
		Challenge:  c.Challenge,
		Salt:       c.Salt,
		Answer:     answer,
		Signature:  c.Signature,
		TargetPath: targetPath,
	})
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(resp), nil
}

// solveTestVector 仅用于测试，校验 WASM 求解结果与官方实现一致。
func solveTestVector() (int64, error) {
	c := powChallenge{
		Algorithm:  "DeepSeekHashV1",
		Challenge:  "b0000b22959bad0cc1ecbbfa07f97191b20332fa10d7341ff9c7ba6e7ed927f1",
		Salt:       "dde3ed472be5a2494ee0",
		Difficulty: 144000,
		ExpireAt:   1777057596443,
		Signature:  "test",
	}
	s := &powSolver{}
	v, err := s.solve(c, "/api/v0/chat/completion")
	if err != nil {
		return 0, err
	}
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return 0, err
	}
	var out powResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, err
	}
	return out.Answer, nil
}
