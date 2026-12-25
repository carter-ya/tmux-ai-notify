package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSessionRestoreBaseline(t *testing.T) {
	ctx, call := configServer(t)
	now := time.Now().Unix()
	for _, marker := range []string{
		"", strconv.FormatInt(now, 10), strconv.FormatInt(now-301, 10) + " empty",
		strconv.FormatInt(now+60, 10) + " empty", strconv.FormatInt(now, 10) + " %1:bad",
		strconv.FormatInt(now, 10) + " empty %1",
	} {
		call("set", "-g", "@tn_before_restore", marker)
		if _, err := existingPanes(ctx); err == nil {
			t.Fatalf("accepted baseline %q", marker)
		}
		if got := call("show", "-gqv", "@tn_before_restore"); got != "" {
			t.Fatalf("failed to consume %q", got)
		}
	}
	call("set", "-g", "@tn_before_restore", strconv.FormatInt(now, 10)+" empty")
	if ids, err := existingPanes(ctx); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	if _, err := existingPanes(ctx); err == nil {
		t.Fatal("accepted repeated empty baseline")
	}
}

func TestSessionBadIndex(t *testing.T) {
	home := isolated(t)
	index := filepath.Join(home, "session_index.jsonl")
	put(t, index, "")
	if err := os.Truncate(index, (8<<20)+1); err != nil {
		t.Fatal(err)
	}
	panes := []sessionPane{
		{Pane: Pane{Session: "work", Window: "0.0", ID: "%1", Agent: "codex"}, dir: home, title: "Ready | " + sessionA},
		{Pane: Pane{Session: "work", Window: "0.1", ID: "%2", Agent: "claude"}, dir: home, identity: "claude:" + sessionB},
		{Pane: Pane{Session: "work", Window: "0.2", ID: "%3", Agent: "agy"}, dir: home, identity: "agy:" + sessionA},
	}
	var out bytes.Buffer
	s := sessionSources{primary: home}
	path := filepath.Join(home, "snap")
	if err := s.save(&out, path, "", panes); err != nil {
		t.Fatal(err)
	}
	got, err := loadSessions(path)
	if err != nil || len(got.Panes) != 2 || got.Panes[0].Agent != "claude" || got.Panes[1].Agent != "agy" {
		t.Fatal(got, err, out.String())
	}
}

func consumeBaseline(t *testing.T, ctx context.Context) map[string]priorPane {
	t.Helper()
	prior, err := existingPanes(ctx)
	if err != nil || prior == nil {
		t.Fatalf("invalid pre-restore baseline: %v", err)
	}
	return prior
}

func TestSessionRestorePreTitle(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	t.Setenv("TN_FOREGROUND_TEST", "1")
	ctx, call := configServer(t)
	home := os.Getenv("HOME")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, "codex")
	if err = os.WriteFile(bin, data, 0700); err != nil {
		t.Fatal(err)
	}
	call("respawn-pane", "-k", "-t", "%0", "-c", home, bin, "-test.run=^TestForegroundHelper$")
	for call("display-message", "-p", "-t", "%0", "#{pane_current_command}") != "codex" {
		time.Sleep(10 * time.Millisecond)
	}
	dir := call("display-message", "-p", "-t", "%0", "#{pane_current_path}")
	title := "Ready #{pane_id} 'title' | " + sessionB[:29] + "..."
	call("select-pane", "-t", "%0", "-T", strings.ReplaceAll(title, "#", "##"))
	if err = prepareRestore(ctx); err != nil {
		t.Fatal(err)
	}
	// tmux-resurrect sets the saved pane title even on preexisting panes.
	call("select-pane", "-t", "%0", "-T", "Ready | "+sessionA)
	call("new-window", "-d", "-t", "personal:1", "-c", home, "/bin/bash", "--norc", "--noprofile", "-i")
	call("new-window", "-d", "-t", "personal:2", "-c", home, "/bin/bash", "--norc", "--noprofile", "-i")
	for call("display-message", "-p", "-t", "personal:2.0", "#{pane_current_command}") != "bash" {
		time.Sleep(10 * time.Millisecond)
	}
	index := filepath.Join(home, "session_index.jsonl")
	put(t, index, "")
	if err := os.Truncate(index, (8<<20)+1); err != nil {
		t.Fatal(err)
	}
	snap := sessionSnapshot{Panes: []sessionRecord{
		{Session: "personal", Window: "0.0", Agent: "codex", ID: sessionA, Dir: dir, Home: home, Launcher: "codex"},
		{Session: "personal", Window: "1.0", Agent: "codex", ID: sessionB, Dir: dir, Home: home, Launcher: "codex"},
		{Session: "personal", Window: "2.0", Agent: "claude", ID: sessionB, Dir: dir},
	}}
	var out bytes.Buffer
	s := sessionSources{primary: home}
	if err := s.restore(ctx, &out, snap, consumeBaseline(t, ctx), true); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "1.0  codex Already open") || !strings.Contains(got, "2.0  claude Would resume") || strings.Contains(got, "0.0  codex Already open") {
		t.Fatal(got)
	}
	readTitle := func() string { return call("display-message", "-t", "%0", "-p", "#{pane_title}") }
	if got := readTitle(); got != title {
		t.Fatalf("original title not restored literally: got %q", got)
	}
	// A later manual restore and save must continue seeing B, even after
	// the pre-restore marker was consumed.
	snap.Panes = snap.Panes[:2]
	out.Reset()
	if err := s.restore(ctx, &out, snap, nil, true); err != nil || !strings.Contains(out.String(), "1.0  codex Already open") {
		t.Fatal(out.String(), err)
	}
	put(t, index, `{"id":"`+sessionB+`","thread_name":"B"}`)
	panes, err := sessionPanes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "saved")
	if err := s.save(&out, path, "", panes); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSessions(path); err != nil || len(got.Panes) != 1 || got.Panes[0].ID != sessionB {
		t.Fatal(got, err)
	}
	for _, next := range []string{"host.local", "Working | " + sessionB[:35] + "7"} {
		if err := prepareRestore(ctx); err != nil {
			t.Fatal(err)
		}
		call("select-pane", "-t", "%0", "-T", next)
		if err := s.restore(ctx, &out, snap, consumeBaseline(t, ctx), true); err != nil {
			t.Fatal(err)
		}
		want := next
		if next == "host.local" {
			want = title
		}
		if got := readTitle(); got != want {
			t.Fatalf("after %q, got %q, want %q", next, got, want)
		}
	}
}

func TestSessionRestoreShellSafety(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	ctx, call := configServer(t)
	home := os.Getenv("HOME")
	dir := filepath.Join(home, "test's #{pane_id} $(echo no)")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, "bin")
	stub := filepath.Join(bin, "claude")
	put(t, stub, "#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$CLAUDE_CONFIG_DIR\" \"$@\" >> \"$HOME/calls\"\n")
	if err := os.Chmod(stub, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	call("set-environment", "-t", "personal", "PATH", os.Getenv("PATH"))
	if err := prepareRestore(ctx); err != nil {
		t.Fatal(err)
	}
	s := sessionSources{claudeDir: dir}
	// A script reading from a new window must not receive any input or
	// be replaced just because pane_current_command happens to be bash.
	call("new-window", "-d", "-t", "personal:1", "-c", home, "/bin/bash", "-c", `read -r x; echo "$x" > "$HOME/read"`)
	wait := func(target string) {
		t.Helper()
		for call("display-message", "-t", target, "-p", "#{pane_current_command}") != "bash" {
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait("personal:1.0")
	cwd := call("display-message", "-p", "-t", "personal:1.0", "#{pane_current_path}")
	pid := call("display-message", "-p", "-t", "personal:1.0", "#{pane_pid}")
	snap := sessionSnapshot{Panes: []sessionRecord{{Session: "personal", Window: "1.0", Dir: cwd, Agent: "claude", ID: sessionA}}}
	var out bytes.Buffer
	if err := s.restore(ctx, &out, snap, consumeBaseline(t, ctx), false); err != nil || !strings.Contains(out.String(), "Skipped") {
		t.Fatal(out.String(), err)
	}
	if fileExists(filepath.Join(home, "read")) || pid != call("display-message", "-p", "-t", "personal:1.0", "#{pane_pid}") {
		t.Fatal("read script interrupted")
	}

	// Leave a command ready to execute, then manually restore. The agent
	// should get the target position, and the original input must survive.
	call("new-window", "-t", "personal:2", "-c", strings.ReplaceAll(dir, "#", "##"), "/bin/bash", "--noprofile", "--norc", "-i")
	wait("personal:2.0")
	current := func(target, format string) string { return call("display-message", "-p", "-t", target, format) }
	old := current("personal:2.0", "#{pane_id}")
	pid = current(old, "#{pane_pid}")
	cwd = current(old, "#{pane_current_path}")
	call("send-keys", "-t", old, "-l", "echo unfinished > ~/probe")
	snap.Panes[0].Dir, snap.Panes[0].Window = cwd, "2.0"
	out.Reset()
	if err := s.restore(ctx, &out, snap, nil, false); err != nil || !strings.Contains(out.String(), "Original shell kept in window") {
		t.Fatal(out.String(), err)
	}
	expected := cwd + "\n" + dir + "\n--resume\n" + sessionA + "\n"
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if got, _ := os.ReadFile(filepath.Join(home, "calls")); string(got) == expected {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := get(t, filepath.Join(home, "calls")); got != expected {
		t.Fatalf("got %q, want %q", got, expected)
	}
	if current(old, "#{pane_pid}") != pid || current("personal:2.0", "#{pane_id}") == old || fileExists(filepath.Join(home, "probe")) || !strings.Contains(call("capture-pane", "-p", "-t", old), "echo unfinished") {
		t.Fatal("lost or submitted original shell input")
	}
	if got := call("display-message", "-p", "#{window_index}"); got != "2" {
		t.Fatal("changed focused window", got)
	}
	out.Reset()
	if err := s.restore(ctx, &out, snap, nil, false); err != nil || !strings.Contains(out.String(), "Skipped") {
		t.Fatal("repeated launch", out.String(), err)
	}
	// After the CLI exits, the recreated interactive shell can be used for
	// a later restore even though tmux still remembers its -c invocation.
	wait("personal:2.0")
	call("set-option", "-p", "-t", "personal:2.0", "@tn_resume_until", "1")
	out.Reset()
	if err := s.restore(ctx, &out, snap, nil, true); err != nil || !strings.Contains(out.String(), "Would resume") {
		t.Fatal("could not reuse prompt", out.String(), err)
	}
}
