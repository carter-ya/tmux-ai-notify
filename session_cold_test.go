package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run synchronously from the test tmux.conf, exactly when continuum can
// restore a layout before tmux processes its initial new-session command.
func TestSessionColdHook(t *testing.T) {
	if os.Getenv("TN_TEST_COLD_HOOK") != "1" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := sessionsCommand(ctx, []string{"prepare", "--resurrect"}, os.Stdout); err != nil {
		t.Fatal(err)
	}
	if _, err := tmux(ctx, "new-session", "-d", "-s", "work", "-c", os.Getenv("HOME")); err != nil {
		t.Fatal(err)
	}
	if err := sessionsCommand(ctx, []string{"restore", "--resurrect"}, os.Stdout); err != nil {
		t.Fatal(err)
	}
}

func TestSessionColdStart(t *testing.T) {
	ctx, call := configServer(t)
	home := os.Getenv("HOME")
	dir, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "team's claude"))
	bin := filepath.Join(home, "bin")
	stub := filepath.Join(bin, "claude")
	put(t, stub, "#!/bin/sh\nprintf '%s\\n' \"$CLAUDE_CONFIG_DIR\" \"$@\" > \"$HOME/received\"\n")
	if err := os.Chmod(stub, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	put(t, filepath.Join(home, ".bash_profile"), "export PATH=\"$HOME/bin:$PATH\"\n")
	mustSetup(t, "install", "--agents", "claude", "--sessions", "on")
	layout := filepath.Join(home, "layout")
	put(t, filepath.Join(layout, "first"), "saved layout")
	if err := os.Symlink("first", filepath.Join(layout, "last")); err != nil {
		t.Fatal(err)
	}
	call("set", "-g", "@resurrect-dir", layout)
	key, err := resurrectLayout(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	snap := sessionSnapshot{Version: 1, Layout: key, Saved: time.Now(), Panes: []sessionRecord{
		{Session: "work", Window: "0.0", Dir: dir, Agent: "claude", ID: sessionA},
	}}
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	socket := call("display-message", "-p", "#{socket_path}")
	put(t, filepath.Join(shareDir(home), "sessions", digest([]byte(socket+"\n"))+".auto.json"), string(b))
	call("kill-server")

	// A clean server does not see the interactive shell's configuration.
	want := os.Getenv("CLAUDE_CONFIG_DIR") + "\n--resume\n" + sessionA + "\n"
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TN_COLD_BINARY", exe)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	config := filepath.Join(home, "cold.conf")
	put(t, config, `set -g default-shell /bin/bash
set -g @resurrect-dir ~/layout
run-shell 'TN_TEST_COLD_HOOK=1 "$TN_COLD_BINARY" -test.run=^TestSessionColdHook$ > "$HOME/cold.log" 2>&1'
`)
	call("-f", config, "new-session", "-d", "-s", "startup")
	log := get(t, filepath.Join(home, "cold.log"))
	if !strings.Contains(log, "PASS") {
		t.Fatal(log)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if received, _ := os.ReadFile(filepath.Join(home, "received")); string(received) == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected %q, got log %s, pane %s", want, log, call("capture-pane", "-p", "-t", "work:0.0"))
}
