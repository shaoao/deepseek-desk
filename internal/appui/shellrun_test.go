package appui

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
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

func TestShellOutputLineTimes(t *testing.T) {
	for out, want := range map[string]int{
		"":           0,
		"one":        1,
		"one\n":      1,
		"one\ntwo":   2,
		"one\ntwo\n": 2,
		"\n":         1,
	} {
		if got := shellOutputLineCount(out); got != want {
			t.Errorf("shellOutputLineCount(%q) = %d, want %d", out, got, want)
		}
	}

	now := time.Unix(1000, 0)
	r := &shellRun{Output: "first\nsecond"}
	r.noteOutputLines(now)
	if len(r.lineAt) != 2 {
		t.Fatalf("lineAt len = %d, want 2", len(r.lineAt))
	}
	// A burst staggers backwards: the last line starts now, earlier
	// lines are already part-way through their resolve.
	if !r.lineAt[1].Equal(now) || !r.lineAt[0].Equal(now.Add(-blurStagger)) {
		t.Fatalf("burst line times = %v, want [%v %v]", r.lineAt, now.Add(-blurStagger), now)
	}
	// Growing the partial last line restarts only its clock.
	later := now.Add(300 * time.Millisecond)
	r.Output += " more"
	r.noteOutputLines(later)
	if !r.lineAt[1].Equal(later) || !r.lineAt[0].Equal(now.Add(-blurStagger)) {
		t.Fatalf("partial line clock not restarted alone: %v", r.lineAt)
	}
	// A huge burst folds: only the last blurBacklogTail lines can still
	// be resolving, the rest start at least a full duration in the past
	// once the stagger is capped.
	big := &shellRun{Output: strings.Repeat("line\n", 200)}
	big.noteOutputLines(now)
	if len(big.lineAt) != 200 {
		t.Fatalf("big lineAt len = %d, want 200", len(big.lineAt))
	}
	if got := now.Sub(big.lineAt[0]); got != time.Duration(blurBacklogTail)*blurStagger {
		t.Fatalf("oldest burst line age = %v, want capped stagger %v", got, time.Duration(blurBacklogTail)*blurStagger)
	}
}
