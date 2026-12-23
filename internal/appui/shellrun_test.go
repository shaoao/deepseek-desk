package appui

import (
	"os/exec"
	"runtime"
	"testing"
)

// A GUI app inherits a minimal PATH, so shell blocks must resolve commands
// through the user's login shell just like Terminal does.
func TestShellCommandEnvResolvesLoginTools(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("zsh login PATH is macOS-specific")
	}
	if shellLoginPath() == "" {
		t.Skip("login shell PATH unavailable in this environment")
	}
	cmd := exec.Command("/bin/zsh", "-c", "command -v go")
	cmd.Env = shellCommandEnv()
	if out, err := cmd.Output(); err != nil || len(out) == 0 {
		t.Fatalf("go should resolve with shellCommandEnv: out=%q err=%v", out, err)
	}
}
