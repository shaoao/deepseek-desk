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

	"deepmac/internal/i18n"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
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
	TimedOut  bool
	Output    string
	Exit      int
	Err       bool
	Dur       time.Duration
	Truncated bool
	Started   time.Time
	Finished  time.Time
	Cancel    context.CancelFunc
	lastPush  time.Time
	// lineAt[i] is when output line i last grew, so the terminal panel can
	// resolve each line from the same blur as streamed text. A partial
	// line's clock restarts as more of it arrives, like a text line whose
	// newest token fixes its clock.
	lineAt []time.Time
}

// shellOutputLineCount counts the display lines in output: a trailing
// newline does not start a new line until more text follows it.
func shellOutputLineCount(output string) int {
	if output == "" {
		return 0
	}
	n := strings.Count(output, "\n")
	if !strings.HasSuffix(output, "\n") {
		n++
	}
	return n
}

// noteOutputLines records first-growth times for lines that appeared since
// the last call and restarts the last line's clock. A burst of new lines is
// staggered backwards from now by blurStagger, keeping at most the last
// blurBacklogTail of them still resolving, as the text frontier folds a
// huge backlog instead of animating all of it.
func (r *shellRun) noteOutputLines(now time.Time) {
	total := shellOutputLineCount(r.Output)
	if total == 0 {
		return
	}
	if len(r.lineAt) < total {
		first := len(r.lineAt)
		for i := first; i < total; i++ {
			back := total - 1 - i
			if back > blurBacklogTail {
				back = blurBacklogTail
			}
			r.lineAt = append(r.lineAt, now.Add(-time.Duration(back)*blurStagger))
		}
	}
	r.lineAt[total-1] = now
}

const shellFeedbackWindow = 1800 * time.Millisecond

var (
	shellMu      sync.Mutex
	shellRuns    = map[string]*shellRun{}
	shellConfirm sync.Map // code key -> time.Time of the pending confirmation
	shellCopyAt  sync.Map // line key -> time.Time of the last per-line copy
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

// shellRunning reports whether the block's command is still running.
func shellRunning(key string) bool {
	shellMu.Lock()
	defer shellMu.Unlock()
	r := shellRuns[key]
	return r != nil && r.Running
}

var (
	shellPathOnce sync.Once
	shellLoginPAT string
)

// shellLoginPath reads PATH from the user's interactive login shell once.
// A GUI app inherits a minimal PATH (no Homebrew / Go / nvm), so running
// commands with a bare "/bin/zsh -c" failed with "command not found" even
// though the same command worked in Terminal.
func shellLoginPath() string {
	shellPathOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "/bin/zsh", "-ilc", `print -r -- "__DMPATH__${PATH}__DMPATH__"`)
		cmd.Stdin = nil
		cmd.Env = append(os.Environ(), "TERM=dumb", "NO_COLOR=1", "DISABLE_AUTO_UPDATE=true")
		out, err := cmd.Output()
		if err != nil {
			return
		}
		s := string(out)
		const a, b = "__DMPATH__", "__DMPATH__"
		i := strings.Index(s, a)
		if i < 0 {
			return
		}
		rest := s[i+len(a):]
		j := strings.Index(rest, b)
		if j < 0 {
			return
		}
		shellLoginPAT = strings.TrimSpace(rest[:j])
	})
	return shellLoginPAT
}

// shellCommandEnv returns the process environment plus the login shell PATH,
// so tools installed through Homebrew, Go, nvm, pyenv, cargo, etc. resolve
// exactly as they do in Terminal.
func shellCommandEnv() []string {
	env := os.Environ()
	path := shellLoginPath()
	if path == "" {
		home, _ := os.UserHomeDir()
		parts := []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin"}
		if home != "" {
			parts = append(parts, home+"/go/bin", home+"/.local/bin")
		}
		path = strings.Join(parts, ":") + ":" + os.Getenv("PATH")
	}
	replaced := false
	out := make([]string, 0, len(env)+4)
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			out = append(out, "PATH="+path)
			replaced = true
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, "PATH="+path)
	}
	return append(out, "TERM=dumb", "NO_COLOR=1", "CLICOLOR=0", "FORCE_COLOR=0")
}

// startShellRun executes the block's code with zsh in the user's home
// directory, streaming output into the block's terminal panel.
func startShellRun(app *App, key, code string) {
	ctx, cancel := context.WithTimeout(context.Background(), shellTimeout)
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-c", code)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	cmd.Env = shellCommandEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	run := &shellRun{Running: true, Started: time.Now(), Cancel: cancel}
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
		cur := shellRuns[key]
		var snap shellRun
		finished := false
		if cur == run {
			run.Running = false
			run.Dur = dur
			run.Exit = exit
			run.Finished = time.Now()
			run.Err = err != nil && !run.Stopped
			switch {
			case run.Stopped:
				if run.Output != "" && !strings.HasSuffix(run.Output, "\n") {
					run.Output += "\n"
				}
				run.Output += T("…（已停止）")
			case ctx.Err() == context.DeadlineExceeded:
				run.TimedOut = true
				run.Output += T("\n…（运行超时 120 秒，已终止）")
				run.Err = true
			case err != nil && strings.TrimSpace(run.Output) == "":
				run.Output = err.Error()
			}
			run.noteOutputLines(run.Finished)
			snap = *run
			finished = true
		}
		shellMu.Unlock()
		if app != nil {
			app.runOnUI(func() {
				app.redraw()
				if finished {
					app.shellRunFinished(key, snap)
				}
			})
			if finished {
				// Let the per-line button's success/failure mark fade out.
				time.AfterFunc(shellFeedbackWindow+200*time.Millisecond, func() {
					app.runOnUI(func() { app.redraw() })
				})
			}
		}
	}()
}

// shellRunFinished gives unmistakable feedback after a run: a toast with the
// outcome and duration, plus a brief success/failure mark on the line button.
func (a *App) shellRunFinished(key string, r shellRun) {
	dur := formatShellDur(r.Dur)
	switch {
	case r.Stopped:
		a.showToast(T("已停止运行"))
	case r.TimedOut:
		a.showToast(T("运行超时（") + dur + T("），已终止"))
	case r.Err || r.Exit != 0:
		if r.Exit > 0 {
			a.showToast(T("运行失败 · 退出码 ") + strconvItoa(r.Exit) + " · " + dur)
		} else {
			a.showToast(T("运行失败 · ") + dur)
		}
	default:
		a.showToast(T("运行成功 · ") + dur)
	}
}

// shellRunFor returns a copy of a run's state, safe to read on the UI thread.
func shellRunFor(key string) (shellRun, bool) {
	shellMu.Lock()
	defer shellMu.Unlock()
	r := shellRuns[key]
	if r == nil {
		return shellRun{}, false
	}
	return shellRun{
		Running: r.Running, Stopped: r.Stopped, TimedOut: r.TimedOut,
		Output: r.Output, Exit: r.Exit, Err: r.Err, Dur: r.Dur,
		Truncated: r.Truncated, Started: r.Started, Finished: r.Finished,
		lineAt: append([]time.Time(nil), r.lineAt...),
	}, true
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
			run.Output += T("\n…（输出过长，已截断）")
			run.Truncated = true
		} else {
			run.Output += text
		}
		now := time.Now()
		run.noteOutputLines(now)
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
	label, icon := T("运行"), iconPlay
	if running {
		label, icon = T("停止"), iconStop
	} else if confirming {
		label = T("确认运行")
	}
	btn := ui.Row(c).Height(26).Padding(0, 8).Radius(7).Gap(5).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Shrink(0).
		Disabled(open).Label(label)
	tip := T("在本机终端运行并显示输出")
	if running {
		tip = T("停止运行")
	} else if confirming {
		tip = T("再次点击确认，将在本机以 zsh 执行")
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
		appIcon(c, icon, 12, fg)
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).MaxLines(1).SingleLine()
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
	snap, exists := shellRunFor(key)
	if !exists {
		return
	}
	ui.Box(c).Height(1).FillWidth().Background(p.hairline)
	ui.Column(c).FillWidth().Background(p.bg).Padding(9, 14, 12, 14).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			// The status is one output line: a static dot (no breathing)
			// and label resolving from the same blur as everything else.
			statusRow := ui.Row(c).AlignItems(ui.Center).Gap(7)
			statusAt := snap.Started
			if !snap.Running && !snap.Finished.IsZero() {
				statusAt = snap.Finished
			}
			timedLineReveal(c, statusRow, statusAt)
			statusRow.Children(func() {
				if snap.Running {
					ui.Box(c).Size(6, 6).Radius(3).Background(p.accent).Shrink(0)
					ui.Text(c, T("运行中…")).FontSize(11.5).FontWeight(540).TextColor(p.muted)
				} else {
					status, color := shellStatusText(snap, p)
					appIcon(c, shellStatusIcon(snap), 12, color)
					ui.Text(c, status).FontSize(11.5).FontWeight(560).TextColor(color)
				}
				if !snap.Running && snap.Dur > 0 {
					ui.Text(c, formatShellDur(snap.Dur)).FontSize(11).TextColor(p.faint)
				}
			})
			ui.Spacer(c)
			if strings.TrimSpace(snap.Output) != "" {
				cp := ui.Row(c).Height(24).Padding(0, 7).Radius(6).Gap(4).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(T("复制输出"))
				cp.Background(cp.AnimateColor("shell-copy-bg", copyHoverColor(cp.Hovered(), p), motionHover))
				cp.Children(func() {
					appIcon(c, iconCopy, 12, p.muted)
					ui.Text(c, T("复制输出")).FontSize(11).FontWeight(500).TextColor(p.muted)
				})
				if cp.Clicked() {
					c.WriteClipboard(snap.Output)
					if current != nil {
						current.showToast(T("已复制终端输出"))
					}
				}
			}
			cl := ui.Row(c).Height(24).Width(24).Radius(6).Center().Cursor(ui.CursorPointer).Label(T("关闭终端输出"))
			cl.Background(cl.AnimateColor("shell-close-bg", copyHoverColor(cl.Hovered(), p), motionHover))
			cl.Children(func() {
				appIcon(c, iconX, 12, p.muted)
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
				wait := ui.Text(c, T("等待输出…")).Font(cardCodeFont(p)).FontSize(11.5).TextColor(p.faint)
				timedLineReveal(c, wait, snap.Started)
			}
			return
		}
		// Output resolves line by line from the same blur as streamed
		// text, each line on the clock of when it last grew.
		display := out
		firstLine := 0
		truncated := false
		if r := []rune(out); len(r) > shellShowRunes {
			truncated = true
			display = T("…（仅显示末尾 ") + strconvItoa(shellShowRunes) + T(" 字）\n") + string(r[len(r)-shellShowRunes:])
			// The truncation note is an extra display line; the partial
			// line after it is still its original output line.
			firstLine = shellOutputLineCount(out) - (len(strings.Split(display, "\n")) - 1)
			if firstLine < 0 {
				firstLine = 0
			}
		}
		ui.Column(c).FillWidth().Children(func() {
			for i, line := range strings.Split(display, "\n") {
				if line == "" {
					line = " "
				}
				el := ui.Text(c, line).Font(cardCodeFont(p)).FontSize(11.5).LineHeight(1.5).
					TextColor(p.text).FillWidth()
				idx := firstLine + i
				if truncated && i > 0 {
					idx--
				}
				if idx >= 0 && idx < len(snap.lineAt) {
					timedLineReveal(c, el, snap.lineAt[idx])
				}
			}
		})
	})
}

// shellStatusText returns the status label and its color for a finished run.
func shellStatusText(s shellRun, p palette) (string, ui.Color) {
	switch {
	case s.Stopped:
		return T("已停止"), p.muted
	case s.TimedOut:
		return T("运行超时"), p.danger
	case s.Err || s.Exit != 0:
		if s.Exit > 0 {
			return T("运行失败 · 退出码 ") + strconvItoa(s.Exit), p.danger
		}
		return T("运行失败"), p.danger
	default:
		return T("运行成功"), p.ok
	}
}

// shellStatusIcon picks the outcome glyph shown beside the status label.
func shellStatusIcon(s shellRun) *iconDef {
	switch {
	case s.Stopped:
		return iconStop
	case s.TimedOut, s.Err, s.Exit != 0:
		return iconAlert
	default:
		return iconCheck
	}
}

// formatShellDur formats a command duration compactly.
func formatShellDur(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

// shellLineCount returns the number of lines in a shell block.
func shellLineCount(code string) int {
	return len(splitShellLines(code))
}

// splitShellLines splits a shell block into lines without the trailing
// newline, keeping blank lines so line indices match the source.
func splitShellLines(code string) []string {
	code = strings.ReplaceAll(code, "\r\n", "\n")
	code = strings.TrimSuffix(code, "\n")
	if code == "" {
		return []string{""}
	}
	return strings.Split(code, "\n")
}

// shellRunnableLine reports whether a line is a command that can run on its
// own: non-empty and not a comment.
func shellRunnableLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return false
	}
	return true
}

// shellLineRunKey is the run key for line i of a block keyed key, so each
// line keeps its own terminal panel and running state.
func shellLineRunKey(key string, i int) string {
	return key + ":" + strconvItoa(i)
}

// shellCodeBody renders a shell block line by line so every command can be
// run on its own: hovering a command line reveals a quiet copy icon and a
// small 运行 control at its right edge; blank lines and comments show neither.
// The header's single 运行 button still runs the whole block. Syntax
// highlighting reuses the editor's shell tokenizer. When b is the block the
// code came from, each line's text resolves from the frontier blur; the
// button slot never blurs. b is nil for a derived script (command card),
// whose lines do not map to source lines.
func shellCodeBody(c *ui.Context, p palette, key, code string, open bool, b *markdown.CodeBlockView) {
	base := ui.LightTheme()
	if p.dark {
		base = ui.DarkTheme()
	}
	ct := editor.DefaultTheme(base)
	var tok editor.Tokenizer
	if l := editor.LanguageNamed("bash"); l != nil {
		tok = l.Tokenizer
	}
	lines := splitShellLines(code)
	col := ui.Column(c).Key("shell-body:"+key).FillWidth().Padding(2, 7, 9, 7).Gap(1)
	col.Children(func() {
		state := uint64(0)
		for i, line := range lines {
			i, line := i, line
			var toks []editor.Token
			if tok != nil {
				toks, state = tok.Tokenize(line, state, nil)
			}
			lineKey := shellLineRunKey(key, i)
			runnable := shellRunnableLine(line)
			// Only commands get a copy button; comments and blank lines stay
			// clean so the gutter is never noisy.
			copyable := runnable
			running := runnable && shellRunning(lineKey)
			row := ui.Row(c).Key("shline:"+key+":"+strconvItoa(i)).FillWidth().
				AlignItems(ui.Center).Gap(6).Padding(2, 6, 2, 6).Radius(8)
			hovered := row.Hovered()
			bgT := ui.Transparent
			if runnable && (hovered || running) {
				bgT = p.surfaceHov
				if running {
					bgT = p.accent.Alpha(0.10)
				}
			}
			row.Background(row.AnimateColor("shline-bg", bgT, motionHover))
			row.Children(func() {
				text := ui.Row(c).Grow(1).Font(cardCodeFont(p)).FontSize(12.5).LineHeight(1.55)
				if b != nil {
					b.ApplyLineReveal(text, i)
				}
				text.Children(func() {
					if line == "" {
						ui.Text(c, " ").Font(cardCodeFont(p)).FontSize(12.5).LineHeight(1.55)
					} else {
						ui.RichText(c, shellLineSpans(line, toks, ct)...)
					}
				})
				slotW := float32(76)
				if i18n.English() {
					// "Confirm" / "Failed" are wider than the two CJK glyphs.
					slotW = 90
				}
				slot := ui.Row(c).Width(slotW).Height(22).AlignItems(ui.Center).Justify(ui.End).Gap(2).Shrink(0)
				slot.Children(func() {
					if copyable {
						shellLineCopyButton(c, p, lineKey, line, hovered)
					}
					if runnable {
						shellLineRunButton(c, p, lineKey, line, open, hovered || running)
					}
				})
			})
		}
	})
}

// shellLineSpans turns one line's tokens into colored rich-text spans.
func shellLineSpans(line string, toks []editor.Token, ct *editor.Theme) []ui.Span {
	var spans []ui.Span
	start := 0
	for _, t := range toks {
		end := min(t.End, len(line))
		if end > start {
			sp := ui.Span{Text: line[start:end], Color: ct.TokenColor(t.Kind)}
			if s := ct.Tokens[t.Kind]; s.Bold {
				sp.Weight = 600
			} else if s.Italic {
				sp.Italic = true
			}
			spans = append(spans, sp)
		}
		start = max(start, end)
	}
	if start < len(line) {
		spans = append(spans, ui.Span{Text: line[start:], Color: ct.Text})
	}
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: " "})
	}
	return spans
}

// shellLineCopyButton copies just this line: a quiet icon that fades in on
// hover and morphs to a check mark for a moment after copying.
func shellLineCopyButton(c *ui.Context, p palette, key, line string, visible bool) {
	copied := false
	if v, ok := shellCopyAt.Load(key); ok {
		if t, ok := v.(time.Time); ok && c.Now().Sub(t) < 1450*time.Millisecond {
			copied = true
		}
	}
	showT := float32(0)
	if visible || copied {
		showT = 1
	}
	btn := ui.Box(c).Key("shcopy:"+key).Size(22, 22).Radius(6).Center().
		Cursor(ui.CursorPointer).Label(T("复制这一行")).Tooltip(T("复制这一行"))
	t := btn.AnimateTo("show", showT, motionHover)
	pop := btn.AnimateTo("copy-pop", pickF(copied, 1, 1.08), ui.Animation{
		Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.3},
	})
	bgT := copyHoverColor(btn.Hovered(), p)
	if copied {
		bgT = p.ok.Alpha(0.16)
	}
	btn.Background(btn.AnimateColor("shcopy-bg", bgT, motionHover)).
		Opacity(t).Scale(pop, pop).IgnoreInput(t < 0.5)
	btn.Children(func() {
		icon, col := iconCopy, p.muted
		if copied {
			icon, col = iconCheck, p.ok
		}
		appIcon(c, icon, 11, col)
	})
	if btn.Clicked() {
		c.WriteClipboard(line)
		shellCopyAt.Store(key, c.Now())
		c.After(1500 * time.Millisecond)
	}
}

// shellLineRunButton is the per-line run control: a quiet icon+label that
// fades in on hover, becomes 确认 on first click, and 停止 while running. Once
// a run finishes it briefly shows 成功 or 失败 so the result is unmistakable
// even when the command prints nothing.
func shellLineRunButton(c *ui.Context, p palette, key, line string, open, visible bool) {
	running := shellRunning(key)
	confirming := false
	if v, ok := shellConfirm.Load(key); ok {
		if t, ok := v.(time.Time); ok && c.Now().Sub(t) < shellConfirmWindow {
			confirming = true
		}
	}
	doneLabel, doneIcon, doneOK := "", iconCheck, false
	if !running && !confirming {
		if run, ok := shellRunFor(key); ok && !run.Finished.IsZero() &&
			c.Now().Sub(run.Finished) < shellFeedbackWindow && !run.Stopped {
			if run.TimedOut || run.Err || run.Exit != 0 {
				doneLabel, doneIcon = T("失败"), iconAlert
			} else {
				doneLabel, doneIcon, doneOK = T("成功"), iconCheck, true
			}
		}
	}
	label, icon := T("运行"), iconPlay
	if running {
		label, icon = T("停止"), iconStop
	} else if confirming {
		label = T("确认")
	} else if doneLabel != "" {
		label, icon = doneLabel, doneIcon
	}
	showT := float32(0)
	if visible || running || confirming || doneLabel != "" {
		showT = 1
	}
	btn := ui.Row(c).Key("shrun:"+key).Height(22).Padding(0, 6).Radius(6).Gap(3).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).
		Tooltip(T("运行这一行命令")).
		Disabled(open)
	t := btn.AnimateTo("show", showT, motionHover)
	fg := p.muted
	bgT := copyHoverColor(btn.Hovered(), p)
	if confirming && !running {
		fg = p.accent
		bgT = p.accent.Alpha(0.14)
	} else if doneLabel != "" {
		if doneOK {
			fg = p.ok
			bgT = p.ok.Alpha(0.12)
		} else {
			fg = p.danger
			bgT = p.danger.Alpha(0.12)
		}
	}
	btn.Background(btn.AnimateColor("shrun-bg", bgT, motionHover)).
		Opacity(t).IgnoreInput(t < 0.5)
	btn.Children(func() {
		appIcon(c, icon, 10, fg)
		ui.Text(c, label).FontSize(10.5).FontWeight(540).TextColor(fg)
	})
	if btn.Clicked() && !open && current != nil {
		switch {
		case running:
			stopShellRun(key)
			current.redraw()
		case confirming:
			shellConfirm.Delete(key)
			startShellRun(current, key, line)
		default:
			shellConfirm.Store(key, c.Now())
			c.After(shellConfirmWindow)
		}
	}
}

// shellRunPanelLatest renders the terminal panel of the most recently
// started run among a block and its lines.
func shellRunPanelLatest(c *ui.Context, p palette, key string, lineCount int) {
	keys := make([]string, 0, lineCount+1)
	keys = append(keys, key)
	for i := 0; i < lineCount; i++ {
		keys = append(keys, shellLineRunKey(key, i))
	}
	shellMu.Lock()
	best := ""
	var bestAt time.Time
	for _, k := range keys {
		if r := shellRuns[k]; r != nil && (best == "" || r.Started.After(bestAt)) {
			best, bestAt = k, r.Started
		}
	}
	shellMu.Unlock()
	if best != "" {
		shellRunPanel(c, p, best)
	}
}
