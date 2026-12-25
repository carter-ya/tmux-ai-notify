package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionSourceEnvironment(t *testing.T) {
	home, _ := sandboxHome(t, "codex", "claude", "agy")
	codex := filepath.Join(home, "custom codex")
	claude := filepath.Join(home, "team's claude")
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("ZDOTDIR", filepath.Join(home, "shell"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	put(t, filepath.Join(home, "xdg", "tmux", "tmux.conf"), "# custom\n")
	mustSetup(t, "install", "--agents", "all", "--sessions", "on")
	// Simulate running from a tmux server started before the shell profile.
	for _, key := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "ZDOTDIR", "XDG_CONFIG_HOME"} {
		t.Setenv(key, "")
	}
	s, err := loadSessionSources(home)
	if err != nil || s.primary != codex || s.claudeDir != claude || len(s.agents) != 3 {
		t.Fatal(s, err)
	}
	// The relaxed lookup must never leak into operations that write files.
	if _, _, err = loadInstallation(home, configPaths(home), false); err == nil {
		t.Fatal("accepted different installation destinations")
	}
	record := filepath.Join(shareDir(home), "install.json")
	original := get(t, record)
	put(t, record, strings.Replace(original, "custom codex", "bad codex", 1))
	if _, err = loadSessionSources(home); err == nil {
		t.Fatal("ignored checksum change")
	}
	var m manifest
	if err := json.Unmarshal([]byte(original), &m); err != nil {
		t.Fatal(err)
	}
	file := m.Files["claude"]
	file.Path = filepath.Join(home, "not-settings.json")
	m.Files["claude"] = file
	m.Integrity = m.checksum()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, record, string(b))
	if _, err := loadSessionSources(home); err == nil {
		t.Fatal("accepted wrong file name")
	}
}

func TestSessionIdentityAcrossForegroundJobs(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash unavailable")
	}
	ctx, call := configServer(t)
	t.Setenv("TMUX", os.Getenv("TMUX_NOTIFY_SOCKET")+",1,0")
	t.Setenv("TMUX_PANE", "%0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("HOME")
	if err = os.WriteFile(filepath.Join(home, "agy"), data, 0700); err != nil {
		t.Fatal(err)
	}
	call("respawn-pane", "-k", "-t", "%0", "-c", home, "/usr/bin/env", "TN_FOREGROUND_TEST=1", "PS1=tn-ready>", bash, "--noprofile", "--norc", "--noediting", "-i")
	screen := func() string { return strings.TrimSpace(call("capture-pane", "-p", "-t", "%0")) }
	wait := func(command string) {
		t.Helper()
		// Match the basename used by the hook, including when tmux reports
		// "./agy". Bash may be foreground before it is ready for input.
		deadline := time.Now().Add(3 * time.Second)
		for {
			current := call("display-message", "-t", "%0", "-p", "#{b:pane_current_command}")
			if current == command && (command != "bash" || strings.HasSuffix(screen(), "tn-ready>")) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %s, got %q, pane: %s", command, current, screen())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	identify := func(want string) {
		t.Helper()
		panes, err := sessionPanes(ctx)
		if err != nil || len(panes) != 1 || panes[0].identity != want {
			t.Fatalf("wanted %q, got %+v (%v)", want, panes, err)
		}
	}
	start := func() {
		t.Helper()
		wait("bash")
		call("send-keys", "-t", "%0", "./agy -test.run=^TestForegroundHelper$", "Enter")
		wait("agy")
	}
	announce := func(id string) {
		t.Helper()
		if err := hook("agy", strings.NewReader(`{"hookEventName":"SessionStart","conversationId":"`+id+`"}`)); err != nil {
			t.Fatal(err)
		}
		identify("agy:" + id)
	}
	start()
	announce(sessionA)
	pid := call("display-message", "-p", "#{pane_pid}")
	call("send-keys", "-t", "%0", "C-c")
	wait("bash")
	// A pending hook from the old job runs on the same terminal, but in
	// a different process group. Release it only after the new SessionStart.
	call("send-keys", "-t", "%0", "./agy -test.run=^TestSessionLateStop$ >late.log 2>&1 &", "Enter")
	start()
	if pid != call("display-message", "-p", "#{pane_pid}") {
		t.Fatal("expected to keep the original shell")
	}
	identify("")
	var out bytes.Buffer
	if err = sessionsCommand(ctx, []string{"save"}, &out); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(shareDir(home), "sessions")) {
		t.Fatal("stale job resumed before its first hook", out.String())
	}
	announce(sessionB)
	put(t, filepath.Join(home, "release"), "")
	deadline := time.Now().Add(4 * time.Second)
	for !fileExists(filepath.Join(home, "done")) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !fileExists(filepath.Join(home, "done")) {
		t.Fatal(get(t, filepath.Join(home, "late.log")))
	}
	identify("agy:" + sessionB)
	call("set-option", "-p", "-t", "%0", "@tn_session", "agy:"+sessionA)
	identify("")
}

func TestSessionLateStop(t *testing.T) {
	if os.Getenv("TN_FOREGROUND_TEST") != "1" || filepath.Base(os.Args[0]) != "agy" {
		return
	}
	for !fileExists("release") {
		time.Sleep(10 * time.Millisecond)
	}
	if err := hook("agy", strings.NewReader(`{"hookEventName":"Stop","conversationId":"`+sessionA+`"}`)); err != nil {
		t.Fatal(err)
	}
	put(t, "done", "")
}
