package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const tmuxWithPopupFocus = "#{>=:#{s/^next-//:version},3.6}"

func TestReadRequiresContinuousFocus(t *testing.T) {
	fields := strings.Split("42 /dev/pts/7 $1 0 off xterm - - %1 1 attached,focused,UTF-8 30 55 1 0 2 1", " ")
	if got := focusedViewer(fields).timeout; got != 30*time.Second {
		t.Fatalf("custom timeout = %v", got)
	}
	fields[11] = ""
	v := focusedViewer(fields)
	if v.timeout != 10*time.Second || v.interval != 2*time.Second {
		t.Fatal(v)
	}
	for i, value := range map[int]string{3: "1", 8: "", 9: "0", 10: "attached,UTF-8", 11: "0", 12: "out", 13: "", 14: "1"} {
		f := append([]string{}, fields...)
		f[i] = value
		if focusedViewer(f).timeout != 0 {
			t.Fatalf("unexpected viewer for %v", f)
		}
	}
	fields[10] = "attached,focused,active-pane,UTF-8"
	if focusedViewer(fields).timeout != 0 {
		t.Fatal("used the window default pane for a client with an independent active pane")
	}
	start := time.Unix(100, 0)
	prev := "in"
	for i := 0; i < 10; i += 2 {
		var read bool
		prev, read = viewProgress(prev, "55", "first", start.Add(time.Duration(i)*time.Second), v.timeout, v.interval)
		if read {
			t.Fatalf("early read at %d", i)
		}
	}
	for _, tc := range []struct {
		record, stay, completion string
		after                    int
		want                     bool
	}{
		{prev, "55", "first", 10, true},
		{"in", "55", "first", 10, false},
		{prev, "77", "first", 10, false},
		{prev, "55", "second", 10, false},
		{prev, "55", "first", 100, false},
	} {
		if _, got := viewProgress(tc.record, tc.stay, tc.completion, start.Add(time.Duration(tc.after)*time.Second), v.timeout, v.interval); got != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestViewProgressSessionInterval(t *testing.T) {
	start := time.Unix(100, 0)
	const timeout = 30 * time.Second
	const interval = 10 * time.Second
	prev := "in"
	for elapsed := time.Duration(0); elapsed < timeout; elapsed += interval {
		var read bool
		prev, read = viewProgress(prev, "55", "first", start.Add(elapsed), timeout, interval)
		if read {
			t.Fatalf("early read at %v", elapsed)
		}
	}
	if _, read := viewProgress(prev, "55", "first", start.Add(timeout), timeout, interval); !read {
		t.Fatal("normal 10s refreshes interrupted continuous viewing")
	}
	if _, read := viewProgress(prev, "55", "first", start.Add(timeout), timeout, 2*time.Second); read {
		t.Fatal("10s gap counted as continuous with 2s refreshes")
	}
	if _, read := viewProgress(prev, "55", "first", start.Add(timeout+interval), timeout, interval); read {
		t.Fatal("missed 10s refresh counted as continuous")
	}
}

func TestReadReceipts(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	ctx, call := configServer(t)
	call("source-file", "examples/tmux.conf")
	call("source-file", "examples/tmux.conf")
	if call("display-message", "-p", tmuxWithPopupFocus) == "1" {
		if call("show", "-sv", "focus-events") != "on" {
			t.Fatal("focus reporting not enabled")
		}
	} else if call("show", "-gqv", "@tn_auto_read") != "" || call("show", "-sv", "focus-events") != "off" {
		t.Fatal("auto-read enabled without popup focus reporting")
	}
	const id = "11111111-1111-7111-8111-111110000000"
	if err := recordCodex(id, "done"); err != nil {
		t.Fatal(err)
	}
	raw := "%0\t0\tcodex\t\t0.0\tdev\tReady | " + id
	p := parsePanes(raw)[0]
	data, _ := json.Marshal(p)
	if p.completion == "" || strings.Contains(string(data), p.completion) {
		t.Fatal("invalid private completion token")
	}
	if !strings.Contains(markRead(ctx, p), "已标记") {
		t.Fatal("manual read failed")
	}
	read := call("show", "-pqv", "-t", "%0", "@tn_read")
	raw += "\t" + read
	if parsePanes(raw)[0].State != "idle" {
		t.Fatal("manual read not applied")
	}
	if err := recordCodex(id, "done"); err != nil {
		t.Fatal(err)
	}
	if parsePanes(raw)[0].State != "done" {
		t.Fatal("lost next completion")
	}
	for _, state := range []string{"wait", "error", "run", "idle", "unknown"} {
		p.State = state
		if !strings.Contains(markRead(ctx, p), "只能") {
			t.Fatalf("acknowledged %s", state)
		}
	}
	call("set-hook", "-g", "client-focus-out[73462]", "display-message custom")
	unload(ctx)
	if call("show", "-sv", "focus-events") != "off" || call("show", "-gqv", "client-focus-in[73462]") != "" ||
		call("show", "-gqv", "pane-focus-out[73462]") != "" ||
		!strings.Contains(call("show", "-gqv", "client-focus-out[73462]"), "custom") || call("show", "-pqv", "-t", "%0", "@tn_read") != "" {
		t.Fatal("unload did not preserve or restore settings")
	}
}

func TestObservedStop(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires popup focus reporting")
	}
	call("source-file", "examples/tmux.conf")
	c := tabClient{tty: "/dev/pts/44", session: "$0", viewer: viewer{pane: "%0", timeout: 4 * time.Second}}
	const row = "%0\t0\tagy\tagy:done:agy:14\t0.0\tdev\t-"
	s := Snapshot{Panes: parsePanes(row)}
	key := "@tn_view_" + c.tty
	start := time.Unix(100, 0)
	observeDone(ctx, c, s, start)
	if call("show", "-pqv", "-t", "%0", "@tn_stay") != "" {
		t.Fatal("assumed initial focus")
	}
	call("set", "-g", key, "in")
	observeDone(ctx, c, s, start)
	c.viewer.stay = call("show", "-pqv", "-t", "%0", "@tn_stay")
	if c.viewer.stay == "" {
		t.Fatal("no viewing period")
	}
	other := c
	other.tty = "/dev/pts/45"
	call("set", "-g", "@tn_view_"+other.tty, "in")
	observeDone(ctx, other, s, start.Add(4*time.Second))
	if s.Panes[0].State != "done" {
		t.Fatal("mixed client timers")
	}
	// Copy mode can start after list-clients, before a pending receipt.
	// Leave the stay unchanged here to exercise the server-side guard.
	call("copy-mode", "-t", "%0")
	call("set", "-p", "-t", "%0", "@tn_stay", c.viewer.stay)
	observeDone(ctx, c, s, start.Add(4*time.Second))
	if s.Panes[0].State != "done" || call("show", "-pqv", "-t", "%0", "@tn_read") != "" {
		t.Fatal("acknowledged a pane while copy mode was active")
	}
	call("send-keys", "-t", "%0", "-X", "cancel")
	call("set", "-p", "-t", "%0", "@tn_stay", c.viewer.stay)
	observeDone(ctx, c, s, start.Add(4*time.Second))
	read := call("show", "-pqv", "-t", "%0", "@tn_read")
	if s.Panes[0].State != "idle" || parsePanes(row + "\t" + read)[0].State != "idle" {
		t.Fatal("did not acknowledge")
	}
	if parsePanes(strings.Replace(row, ":14", ":15", 1) + "\t" + read)[0].State != "done" {
		t.Fatal("acknowledged later event")
	}
}

func TestReadFocusSettings(t *testing.T) {
	ctx, call := configServer(t)
	const hook = "client-focus-in[73462]"
	call("set", "-g", "@tmux_notify_done_timeout", "0")
	call("source-file", "examples/tmux.conf")
	if call("show", "-sv", "focus-events") != "off" || call("show", "-gqv", hook) != "" {
		t.Fatal("manual-only mode changed focus reporting")
	}
	call("set", "-g", "@tmux_notify_done_timeout", "60")
	call("set-hook", "-g", hook, "display-message custom")
	call("source-file", "examples/tmux.conf")
	if call("show", "-sv", "focus-events") != "off" || !strings.Contains(call("show", "-gqv", hook), "custom") {
		t.Fatal("occupied hook was not respected")
	}
	call("set-hook", "-gu", hook)
	call("set", "-s", "focus-events", "on")
	call("source-file", "examples/tmux.conf")
	unload(ctx)
	if call("show", "-sv", "focus-events") != "on" {
		t.Fatal("disabled an existing focus reporting setting")
	}
}

func TestLocalHookShadowsAutoRead(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires popup focus reporting")
	}
	call("new-session", "-d", "-s", "other", "exec sleep 30")
	call("source-file", "examples/tmux.conf")
	enabled := func(session string) string {
		return call("display-message", "-p", "-t", session+":", autoReadFormat)
	}
	for _, name := range focusHookNames {
		// A different local index can still hide our global hook.
		call("set-hook", "-t", "personal", name+"[7]", "display-message custom")
		if enabled("personal") != "0" || enabled("other") != "1" {
			t.Fatalf("incorrect scope for local %s", name)
		}
		call("set-hook", "-u", "-t", "personal", name)
		if enabled("personal") != "1" {
			t.Fatalf("lost inherited %s", name)
		}
	}
	c := tabClient{session: "$0", tty: "/dev/pts/44", viewer: viewer{pane: "%0", timeout: time.Second}}
	s := Snapshot{Panes: parsePanes("%0\t0\tagy\tagy:done:agy:14\t0.0\tpersonal\t-")}
	key := "@tn_view_" + c.tty
	call("set", "-g", key, "in")
	// A pending poll must not start either timer once hooks are hidden.
	call("set-hook", "-t", "personal", "pane-focus-out", "display-message custom")
	observeDone(ctx, c, s, time.Unix(99, 0))
	if call("show", "-pqv", "-t", "%0", "@tn_stay") != "" || call("show", "-gqv", key) != "in" {
		t.Fatal("stale status job started a viewing period")
	}
	call("set-hook", "-u", "-t", "personal", "pane-focus-out")
	observeDone(ctx, c, s, time.Unix(100, 0))
	c.viewer.stay = call("show", "-pqv", "-t", "%0", "@tn_stay")
	if !strings.HasSuffix(call("show", "-gqv", key), ":100000:100000") {
		t.Fatal("initial observation did not start timer")
	}
	// The override may appear between list-clients and the final write.
	call("set-hook", "-t", "personal", "pane-focus-out[73462]", "display-message custom")
	observeDone(ctx, c, s, time.Unix(101, 0))
	if s.Panes[0].State != "done" || call("show", "-pqv", "-t", "%0", "@tn_read") != "" {
		t.Fatal("stale status job acknowledged a hidden pane")
	}
	fields := make([]string, 17)
	fields[13] = enabled("personal")
	c.viewer = focusedViewer(fields)
	observeDone(ctx, c, s, time.Unix(102, 0))
	if call("show", "-gqv", key) != "" {
		t.Fatal("retained untrusted focus after a local override")
	}
	if !strings.Contains(markRead(ctx, s.Panes[0]), "已标记") {
		t.Fatal("local hook prevented a manual receipt")
	}
}
