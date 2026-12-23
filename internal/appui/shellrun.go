package appui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

const (
	shellMaxOutput     = 64 << 10
	shellShowRunes     = 6000
	shellTimeout       = 120 * time.Second
	shellConfirmWindow = 4 * time.Second
)

// shellRun is the live state of one shell code block's execution.
type shellRun struct {
	Running   bool
	Stopped   bool
	Output    string
	Exit      int
	Err       bool
	Dur       time.Duration
	Truncated bool
	Cancel    context.CancelFunc
	lastPush  time.Time
}

var (
	shellMu      sync.Mutex
	shellRuns    = map[string]*shellRun{}
	shellConfirm sync.Map // code key -> time.Time of the pending confirmation
	shellANSIRe  = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)")
)

// isShellLang reports whether a fenced code block language runs as a local
// shell command.
func isShellLang(lang string) bool {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "bash", "sh", "zsh", "shell", "shellscript":
		return true
	}
	return false
}

// shellDescription returns the purpose stated by the leading comment lines of
// a shell block, so the card can show what the command does before the code.
func shellDescription(code string) string {
	var parts []string
	for _, raw := range strings.Split(code, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			if len(parts) == 0 {
				continue
			}
			break
		}
		if strings.HasPrefix(line, "#!") {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			break
		}
		t := strings.TrimSpace(strings.TrimLeft(line, "#"))
		for _, prefix := range []string{"用途：", "用途:", "说明：", "说明:", "作用：", "作用:", "Purpose:", "purpose:"} {
			t = strings.TrimSpace(strings.TrimPrefix(t, prefix))
		}
		if t == "" || strings.Trim(t, "-=*_ ") == "" {
			continue
		}
		parts = append(parts, t)
		if len(parts) >= 2 {
			break
		}
	}
	desc := strings.Join(parts, "；")
	if utf8.RuneCountInString(desc) > 110 {
		desc = string([]rune(desc)[:110]) + "…"
	}
	return desc
}

// shellRunning reports whether the block's command is still running.
func shellRunning(key string) bool {
	shellMu.Lock()
	defer shellMu.Unlock()
	r := shellRuns[key]
	return r != nil && r.Running
}

// startShellRun executes the block's code with zsh in the user's home
// directory, streaming output into the block's terminal panel.
func startShellRun(app *App, key, code string) {
	ctx, cancel := context.WithTimeout(context.Background(), shellTimeout)
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-c", code)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	cmd.Env = append(os.Environ(), "TERM=dumb", "NO_COLOR=1", "CLICOLOR=0", "FORCE_COLOR=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	run := &shellRun{Running: true, Cancel: cancel}
	shellMu.Lock()
	shellRuns[key] = run
	shellMu.Unlock()
	w := &shellWriter{key: key, app: app}
	cmd.Stdout = w
	cmd.Stderr = w
	start := time.Now()
	if app != nil {
		app.runOnUI(func() { app.redraw() })
	}
	go func() {
		err := cmd.Run()
		cancel()
		dur := time.Since(start)
		exit := 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				exit = ee.ExitCode()
			} else {
				exit = -1
			}
		}
		shellMu.Lock()
		if cur := shellRuns[key]; cur == run {
			run.Running = false
			run.Dur = dur
			run.Exit = exit
			run.Err = err != nil && !run.Stopped
			switch {
			case run.Stopped:
				if run.Output != "" && !strings.HasSuffix(run.Output, "\n") {
					run.Output += "\n"
				}
				run.Output += "…（已停止）"
			case ctx.Err() == context.DeadlineExceeded:
				run.Output += "\n…（运行超时 120 秒，已终止）"
				run.Err = true
			case err != nil && strings.TrimSpace(run.Output) == "":
				run.Output = err.Error()
			}
		}
		shellMu.Unlock()
		if app != nil {
			app.runOnUI(func() { app.redraw() })
		}
	}()
}

// stopShellRun kills the running command's process group.
func stopShellRun(key string) {
	shellMu.Lock()
	run := shellRuns[key]
	if run != nil && run.Running {
		run.Stopped = true
		if run.Cancel != nil {
			run.Cancel()
		}
	}
	shellMu.Unlock()
}

// dismissShellRun removes the terminal panel of a block.
func dismissShellRun(key string) {
	shellMu.Lock()
	if r := shellRuns[key]; r != nil {
		if r.Running && r.Cancel != nil {
			r.Stopped = true
			r.Cancel()
		}
		delete(shellRuns, key)
	}
	shellMu.Unlock()
}

// resetShellRuns cancels and forgets every run; called on shutdown.
func resetShellRuns() {
	shellMu.Lock()
	for k, r := range shellRuns {
		if r.Running && r.Cancel != nil {
			r.Stopped = true
			r.Cancel()
		}
		delete(shellRuns, k)
	}
	shellMu.Unlock()
}

// shellWriter appends process output to the run state, throttling redraws so
// a chatty command never floods the UI thread.
type shellWriter struct {
	key string
	app *App
}

func (w *shellWriter) Write(p []byte) (int, error) {
	text := cleanShellOutput(string(p))
	shellMu.Lock()
	run := shellRuns[w.key]
	push := false
	if run != nil && run.Running && !run.Truncated {
		if len(run.Output)+len(text) > shellMaxOutput {
			keep := shellMaxOutput - len(run.Output)
			if keep > 0 {
				run.Output += strings.ToValidUTF8(text[:keep], "")
			}
			run.Output += "\n…（输出过长，已截断）"
			run.Truncated = true
		} else {
			run.Output += text
		}
		now := time.Now()
		if now.Sub(run.lastPush) > 60*time.Millisecond {
			run.lastPush = now
			push = true
		}
	}
	shellMu.Unlock()
	if push && w.app != nil {
		w.app.runOnUI(func() { w.app.redraw() })
	}
	return len(p), nil
}

// cleanShellOutput strips ANSI escape sequences and normalizes line endings.
func cleanShellOutput(s string) string {
	if strings.ContainsRune(s, 0x1b) {
		s = shellANSIRe.ReplaceAllString(s, "")
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ToValidUTF8(s, "")
}

// shellRunButton renders the header 运行 / 确认运行 / 停止 control of a shell
// code block.
func shellRunButton(c *ui.Context, p palette, key, code string, open bool) {
	running := shellRunning(key)
	confirming := false
	if v, ok := shellConfirm.Load(key); ok {
		if t, ok := v.(time.Time); ok && c.Now().Sub(t) < shellConfirmWindow {
			confirming = true
		}
	}
	label, icon := "运行", iconPlay
	if running {
		label, icon = "停止", iconStop
	} else if confirming {
		label = "确认运行"
	}
	btn := ui.Row(c).Height(26).Padding(0, 8).Radius(7).Gap(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Disabled(open).Label(label)
	tip := "在本机终端运行并显示输出"
	if running {
		tip = "停止运行"
	} else if confirming {
		tip = "再次点击确认，将在本机以 zsh 执行"
	}
	btn.Tooltip(tip)
	fg := p.muted
	bgT := copyHoverColor(btn.Hovered(), p)
	if confirming && !running {
		fg = p.accent
		bgT = p.accent.Alpha(0.14)
	}
	btn.Background(btn.AnimateColor("shell-run-bg", bgT, motionHover))
	btn.Children(func() {
		ui.Icon(c, icon).Size(12, 12).TextColor(fg)
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
	if btn.Clicked() && !open && current != nil {
		switch {
		case running:
			stopShellRun(key)
			current.redraw()
		case confirming:
			shellConfirm.Delete(key)
			startShellRun(current, key, code)
		default:
			shellConfirm.Store(key, c.Now())
			c.After(shellConfirmWindow)
		}
	}
}

// shellRunPanel renders the terminal panel under a shell code block once it
// has been run: status, elapsed time, exit code and streamed output.
func shellRunPanel(c *ui.Context, p palette, key string) {
	shellMu.Lock()
	run := shellRuns[key]
	var snap shellRun
	exists := false
	if run != nil {
		snap = shellRun{
			Running: run.Running, Stopped: run.Stopped, Output: run.Output,
			Exit: run.Exit, Err: run.Err, Dur: run.Dur, Truncated: run.Truncated,
		}
		exists = true
	}
	shellMu.Unlock()
	if !exists {
		return
	}
	ui.Box(c).Height(1).FillWidth().Background(p.hairline)
	ui.Column(c).FillWidth().Background(p.bg).Padding(9, 14, 12, 14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, iconTerminal).Size(13, 13).TextColor(p.faint)
			status, color := shellStatusText(snap, p)
			if snap.Running {
				breathingDot(c, p, 6, 6, 0, p.accent)
				ui.Text(c, "运行中…").FontSize(11.5).FontWeight(540).TextColor(p.muted)
			} else {
				ui.Text(c, status).FontSize(11.5).FontWeight(540).TextColor(color)
			}
			if !snap.Running && snap.Dur > 0 {
				ui.Text(c, formatShellDur(snap.Dur)).FontSize(11).TextColor(p.faint)
			}
			ui.Spacer(c)
			if strings.TrimSpace(snap.Output) != "" {
				cp := ui.Row(c).Height(24).Padding(0, 7).Radius(6).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("复制输出")
				cp.Background(cp.AnimateColor("shell-copy-bg", copyHoverColor(cp.Hovered(), p), motionHover))
				cp.Children(func() {
					ui.Icon(c, iconCopy).Size(12, 12).TextColor(p.muted)
					ui.Text(c, "复制输出").FontSize(11).FontWeight(500).TextColor(p.muted)
				})
				if cp.Clicked() {
					c.WriteClipboard(snap.Output)
					if current != nil {
						current.showToast("已复制终端输出")
					}
				}
			}
			cl := ui.Row(c).Height(24).Width(24).Radius(6).Center().Cursor(ui.CursorPointer).Label("关闭终端输出")
			cl.Background(cl.AnimateColor("shell-close-bg", copyHoverColor(cl.Hovered(), p), motionHover))
			cl.Children(func() {
				ui.Icon(c, iconX).Size(12, 12).TextColor(p.muted)
			})
			if cl.Clicked() {
				dismissShellRun(key)
				if current != nil {
					current.redraw()
				}
			}
		})
		out := strings.TrimRight(snap.Output, "\n")
		if out == "" {
			if snap.Running {
				ui.Text(c, "等待输出…").Font(cardCodeFont(p)).FontSize(11.5).TextColor(p.faint)
			}
			return
		}
		display := out
		if r := []rune(out); len(r) > shellShowRunes {
			display = "…（仅显示末尾 " + strconvItoa(shellShowRunes) + " 字）\n" + string(r[len(r)-shellShowRunes:])
		}
		ui.Text(c, display).Font(cardCodeFont(p)).FontSize(11.5).LineHeight(1.5).
			TextColor(p.text).FillWidth()
	})
}

// shellStatusText returns the status label and its color for a finished run.
func shellStatusText(s shellRun, p palette) (string, ui.Color) {
	switch {
	case s.Stopped:
		return "已停止", p.muted
	case s.Err || s.Exit != 0:
		if s.Exit > 0 {
			return "退出码 " + strconvItoa(s.Exit), p.danger
		}
		return "运行失败", p.danger
	default:
		return "已完成 · 退出码 0", p.ok
	}
}

// formatShellDur formats a command duration compactly.
func formatShellDur(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}
