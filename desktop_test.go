package main

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopChanges(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	p := Pane{ID: "%0", Session: "项目", Window: "1.0", Agent: "codex", State: "wait"}
	m := machine{name: "dev", data: Snapshot{Panes: []Pane{p}}, titles: map[string]string{"%0": "private title"}}
	var prev string
	check := func(want string) {
		t.Helper()
		alert, next := desktopUpdate(prev, "123", m)
		got := alert.sequence(context.Background(), m.name, "", false, false)
		if got != want || !desktopRecord.MatchString(next) {
			t.Fatalf("%q -> %q, got %q, want %q", prev, next, got, want)
		}
		prev = next
	}
	check("") // Do not replay an existing request on attach.
	check("")
	m.problem = "offline"
	check("")
	m.problem = ""
	check("")
	m.data.Panes[0].State = "run"
	check("")
	m.data.Panes[0].State = "wait"
	check("\x1b]9;🟠 Codex · 等待你确认或输入  🖥 dev\a")
	check("")
	m.data.Panes[0].State = "error"
	check("\x1b]9;🔴 Codex · 任务执行失败  🖥 dev\a")
	m.data.Panes[0].State = "done"
	m.data.Panes[0].completion = "first"
	const done = "\x1b]9;🟢 Codex · 任务已完成  🖥 dev\a"
	check(done)
	check("")
	m.data.Panes[0].completion = "second"
	check(done)
	m.data.Panes[0].Session = "linked"
	check("")
	if data, _ := desktopUpdate(prev, "456", m); data.count != 0 {
		t.Fatalf("replayed on tty reuse: %+v", data)
	}
	m.data.Panes[0].State = "idle"
	check("")
}

func TestDesktopBatchAndEscaping(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	m := machine{name: "one\a\x1b]0;bad\n\u009c" + strings.Repeat("x", 1000), data: Snapshot{Panes: []Pane{
		{ID: "%1", State: "done", Agent: "claude"},
		{ID: "%2", State: "wait", Agent: "agy", Session: "private", Window: "2.3"},
	}}}
	alert, record := desktopUpdate("watch", "watch", m)
	got := alert.sequence(context.Background(), m.name, "WarpTerminal", false, true)
	if !strings.HasPrefix(got, "\x1b]777;notify;🟠 Antigravity · 等待你确认或输入（共 2 条）;🖥 one??]0；bad??") ||
		!strings.HasSuffix(got, "…\a") || strings.Contains(got, "private") || len(got) > 200 {
		t.Fatalf("unsafe or unbounded message %q", got)
	}
	m.data.Panes[0], m.data.Panes[1] = m.data.Panes[1], m.data.Panes[0]
	if data, next := desktopUpdate(record, "watch", m); data.count != 0 || next != record {
		t.Fatal("repeated after panes changed order")
	}
}

// Capture bytes written to a real, isolated PTY with the Tab feature off.
func TestDesktopTerminal(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	ctx, call := configServer(t)
	c := tabClient{pid: "123", tty: call("display-message", "-p", "#{pane_tty}"), session: "$0", mode: "off"}
	call("pipe-pane", "-t", "%0", `cat > "$HOME/output"`)
	if readTerminalState(ctx, c).notify {
		t.Fatal("notifications enabled by default")
	}
	call("set", "-g", "@tmux_notify_desktop", "on")
	state := readTerminalState(ctx, c)
	if !state.notify {
		t.Fatal("opt-in not detected")
	}
	updateTerminal(ctx, c, state, Snapshot{}, time.Now())
	state = readTerminalState(ctx, c)
	if state.desktop != c.pid {
		t.Fatalf("baseline not saved: %+v", state)
	}
	s := Snapshot{Panes: []Pane{{ID: "%1", Agent: "claude", State: "wait", Session: "infra", Window: "2.1"}}}
	for range 2 { // Simulate two jobs reading the same baseline.
		updateTerminal(ctx, c, state, s, time.Now())
	}
	state = readTerminalState(ctx, c)
	if state.desktop == c.pid || !desktopRecord.MatchString(state.desktop) {
		t.Fatalf("alert not saved: %+v", state)
	}
	updateTerminal(ctx, c, state, s, time.Now())
	call("set", "-g", "@tmux_notify_desktop", "off")
	updateTerminal(ctx, c, readTerminalState(ctx, c), s, time.Now())
	if readTerminalState(ctx, c).desktop != "" {
		t.Fatal("disabled client retained state")
	}
	host, _ := os.Hostname()
	want := "\x1b]9;🟠 Claude Code · 等待你确认或输入  🖥 " + desktopField(strings.Split(host, ".")[0], 32) + "\a"
	for end := time.Now().Add(2 * time.Second); ; {
		got, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "output"))
		if string(got) == want {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("terminal output %q, want %q: %v", got, want, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	call("set", "-g", desktopKey(c.tty), "123")
	clearTab(ctx, c.tty)
	if readTerminalState(ctx, c).desktop != "" {
		t.Fatal("desktop state survived detach")
	}
}

func TestDesktopDetailAndProtocols(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	ctx, call := configServer(t)
	const id = "11111111-1111-7111-8111-111111111111"
	dir := os.Getenv("HOME")
	t.Setenv("CODEX_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "session_index.jsonl"), []byte(`{"id":"`+id+`","thread_name":"校验支付接口"}`), 0600); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "订单服务")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	agent := filepath.Join(dir, "codex")
	if err := os.WriteFile(agent, bin, 0700); err != nil {
		t.Fatal(err)
	}
	call("set-environment", "-g", "TN_FOREGROUND_TEST", "1")
	call("respawn-pane", "-k", "-t", "%0", "-c", project, agent, "-test.run=^TestForegroundHelper$")
	awaitCommand := func(want string) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); call("display-message", "-p", "-t", "%0", "#{pane_current_command}") != want; {
			if time.Now().After(end) {
				t.Fatalf("foreground command did not become %s", want)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	awaitCommand("codex")
	call("rename-window", "-t", "%0", "结算;检查")
	call("select-pane", "-t", "%0", "-T", "Ready | "+id)
	a := desktopAlert{pane: Pane{ID: "%0", Agent: "codex", State: "done", Session: "api", Window: "1.0"}, count: 1}
	const title = "🟢 Codex · 任务已完成"
	const location = "🖥 dev-box"
	const detail = "订单服务 · 校验支付接口"
	const warp = "\x1b]777;notify;" + title + ";"
	if got := a.sequence(ctx, "dev-box", "WarpTerminal", true, false); got != warp+"订单服务  "+location+"\a" {
		t.Fatalf("default must show only the project: %q", got)
	}
	if got := a.sequence(ctx, "dev-box", "WarpTerminal", true, true); got != warp+detail+"  "+location+"\a" {
		t.Fatalf("missing local task: %q", got)
	}
	encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	iterm := "\x1b]1337;Notification=title=" + encode(title) + ";subtitle=" + encode(detail) + ";message=" + encode(location) + "\a"
	if got := a.sequence(ctx, "dev-box", "iTerm2 3.7", true, true); got != iterm {
		t.Fatalf("unexpected iTerm2 fields: %q", got)
	}
	if got := a.sequence(ctx, "dev-box", "WarpTerminal", false, true); got != warp+location+"\a" {
		t.Fatalf("remote pane inherited local details: %q", got)
	}
	// A fixed window name is only a fallback in title mode.
	call("select-pane", "-t", "%0", "-T", "Ready")
	if got := desktopDetail(ctx, a.pane, true); got != "订单服务 · 结算；检查" {
		t.Fatalf("missing window name: %q", got)
	}
	if got := desktopDetail(ctx, a.pane, false); got != "订单服务" {
		t.Fatalf("window name in project-only mode: %q", got)
	}
	call("rename-window", "-t", "%0", "0:0.0")
	if got := desktopDetail(ctx, a.pane, true); got != "订单服务" {
		t.Fatalf("numeric window name: %q", got)
	}
	// The same pane now belongs to another program. Neither the new
	// working directory nor the title belongs in the old notification.
	call("respawn-pane", "-k", "-t", "%0", "-c", project, "exec sleep 30")
	awaitCommand("sleep")
	call("select-pane", "-t", "%0", "-T", "private title")
	for _, showTitle := range []bool{false, true} {
		if got := a.sequence(ctx, "dev-box", "WarpTerminal", true, showTitle); got != warp+location+"\a" {
			t.Fatalf("included details of a different command: %q", got)
		}
	}
	c := tabClient{tty: call("display-message", "-p", "#{pane_tty}"), session: "$0", terminal: "xterm"}
	call("set", "-g", "@tmux_notify_desktop", "iterm")
	call("set", "-g", "@tmux_notify_desktop_title", "on")
	if state := readTerminalState(ctx, c); !state.notify || !state.showTitle || state.notificationTerm != "iterm" {
		t.Fatalf("forced terminal settings: %+v", state)
	}
}

func TestDesktopLongProject(t *testing.T) {
	project := strings.Repeat("订单", 9)
	short := desktopField(project, 30)
	for _, tc := range []struct{ title, window, want string }{
		{"", project, short},
		{project, "修复结算", short + " · 修复结算"},
		{project, project, short},
		{project + "测试", "修复结算", short + " · " + project + "测试"},
	} {
		if got := desktopSubtitle(project, tc.title, tc.window); got != tc.want {
			t.Errorf("title %q, window %q: got %q, want %q", tc.title, tc.window, got, tc.want)
		}
	}
}

type ttyWriter func(string) (int, error)

func (w ttyWriter) WriteString(s string) (int, error) { return w(s) }

func TestDesktopRetry(t *testing.T) {
	ctx, call := configServer(t)
	c := tabClient{tty: "/dev/pts/999999999", pid: "721", session: "$0", mode: "off"}
	key := desktopKey(c.tty)
	call("set", "-g", key, c.pid)
	call("set", "-g", "@tn_notify", "on")
	s := Snapshot{Panes: []Pane{{ID: "%0", Agent: "claude", State: "wait"}}}
	state := readTerminalState(ctx, c)
	updateTerminal(ctx, c, state, s, time.Now())
	alert, record := desktopUpdate(readTerminalState(ctx, c).desktop, c.pid, machine{data: s})
	if alert.count != 1 {
		t.Fatal("failed open consumed alert")
	}
	for _, err := range []error{io.ErrClosedPipe, nil} {
		sendCtx, cancel := context.WithCancel(ctx)
		attempted := false
		tty := ttyWriter(func(s string) (int, error) {
			attempted = true
			cancel() // Rollback must outlive a canceled status job.
			return len(s) - 1, err
		})
		sent := writeSignals(sendCtx, tty, c, c.pid, record, "tab", "banner")
		cancel()
		if sent || !attempted || call("show", "-gqv", key) != c.pid {
			t.Fatal("failed or partial write lost the pending alert")
		}
	}

	// Another poll discovers a second alert before the first write fails.
	// It must not acknowledge either one while the write is outstanding.
	both := machine{data: Snapshot{Panes: append(s.Panes, Pane{ID: "%1", Agent: "agy", State: "done"})}}
	var pending string
	tty := ttyWriter(func(string) (int, error) {
		pending = call("show", "-gqv", key)
		other, next := desktopUpdate(pending, c.pid, both)
		if pending == c.pid || other.count != 0 || next != pending {
			t.Fatalf("overlapping poll advanced the baseline: %q -> %q", pending, next)
		}
		return 0, io.ErrClosedPipe
	})
	writeSignals(ctx, tty, c, c.pid, record, "", "banner")
	if retry, _ := desktopUpdate(call("show", "-gqv", key), c.pid, both); retry.count != 2 {
		t.Fatal("overlapping refresh consumed a failed notification")
	}

	// A late failure must not undo a newer successful write of the very
	// same alert. An expired claim left by a crashed job is retryable.
	late := ttyWriter(func(string) (int, error) {
		if current := call("show", "-gqv", key); current == pending || current == c.pid {
			t.Fatal("missing unique delivery token")
		}
		call("set", "-g", key, record)
		return 0, io.ErrClosedPipe
	})
	writeSignals(ctx, late, c, c.pid, record, "", "banner")
	if call("show", "-gqv", key) != record {
		t.Fatal("rollback overwrote newer client state")
	}
	stale := c.pid + "-1-1"
	call("set", "-g", key, stale)
	retry, next := desktopUpdate(stale, c.pid, machine{data: s})
	var delivered strings.Builder
	if retry.count != 1 || !writeSignals(ctx, &delivered, c, stale, next, "", "banner") ||
		delivered.String() != "banner" || call("show", "-gqv", key) != record {
		t.Fatal("expired claim did not recover")
	}
}

func TestDesktopDetailTimeout(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	dir := isolated(t)
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nexec /bin/sleep 3\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	a := desktopAlert{count: 1, pane: Pane{Agent: "claude", ID: "%0", State: "wait", Session: "work", Window: "1.0"}}
	start := time.Now()
	got := a.sequence(context.Background(), "host", "osc9", true, true)
	if time.Since(start) > time.Second || got != "\x1b]9;🟠 Claude Code · 等待你确认或输入  🖥 host\a" {
		t.Fatalf("late or missing fallback after %v: %q", time.Since(start), got)
	}
}

func TestWatchNotificationTerm(t *testing.T) {
	a := desktopAlert{count: 1, pane: Pane{Agent: "codex", State: "done"}}
	for _, tc := range []struct{ program, version, lc, lcVersion, prefix string }{
		{"iTerm.app", "3.4.23", "", "", "\x1b]9;"},
		{"iTerm.app", "3.5.0", "", "", "\x1b]1337;Notification="},
		{"iTerm.app", "3.10.1", "", "", "\x1b]1337;Notification="},
		{"", "", "iTerm2", "3.4.0", "\x1b]9;"},
		{"", "", "iTerm2", "3.7.2", "\x1b]1337;Notification="},
		{"iTerm.app", "unknown", "", "", "\x1b]9;"},
		{"WarpTerminal", "3.4.0", "", "", "\x1b]777;notify;"},
	} {
		t.Setenv("TERM_PROGRAM", tc.program)
		t.Setenv("TERM_PROGRAM_VERSION", tc.version)
		t.Setenv("LC_TERMINAL", tc.lc)
		t.Setenv("LC_TERMINAL_VERSION", tc.lcVersion)
		got := a.sequence(context.Background(), "box", watchNotificationTerm(), false, false)
		if !strings.HasPrefix(got, tc.prefix) || strings.Count(got, "\x1b]") != 1 {
			t.Errorf("%+v: %q", tc, got)
		}
	}
}

func TestWatchSlowLocalDetailDoesNotDelayRemote(t *testing.T) {
	dir := isolated(t)
	t.Setenv("PATH", dir)
	t.Setenv("TMUX_NOTIFY_SOCKET", "")
	for name, body := range map[string]string{
		"tmux": `state=run
if [ -f "$HOME/local" ]; then state=wait; fi
: > "$HOME/local"
printf '%%0\t0\tclaude\tclaude:%s:claude\t1.0\twork\t-\n' "$state"
`,
		"ssh": `state=run
if [ -f "$HOME/remote" ]; then state=wait; fi
: > "$HOME/remote"
printf '{"panes":[{"pane":"%%0","agent":"claude","state":"%s","session":"work","window":"1.0"}]}' "$state"
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	opts := monitorOptions{notify: func(_ desktopAlert, host string, local bool) string {
		if local {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
			}
		} else {
			select {
			case <-started:
			case <-ctx.Done():
			}
		}
		return host
	}}
	var order []string
	monitor(ctx, []string{"local", "remote"}, 20*time.Millisecond, opts, func(_ []machine, banner string) {
		if banner == "" {
			return
		}
		order = append(order, banner)
		if len(order) == 1 && banner == "remote" {
			close(release)
		}
		if len(order) == 2 {
			cancel()
		}
	})
	if strings.Join(order, ",") != "remote,local" || ctx.Err() != context.Canceled {
		t.Fatal(order, ctx.Err())
	}
}
