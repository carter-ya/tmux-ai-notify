package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run against a real, isolated tmux server, including the shell commands
// in the distributed config. Keep socket paths short for macOS.
func configServer(t *testing.T) (context.Context, func(...string) string) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	dir := isolated(t)
	s, err := os.MkdirTemp("/tmp", "tn-opt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(s) })
	t.Setenv("TMUX_NOTIFY_SOCKET", filepath.Join(s, "socket"))
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	t.Setenv("SHELL", "/bin/sh")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	call := func(args ...string) string {
		t.Helper()
		b, err := tmux(ctx, args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return strings.TrimSuffix(string(b), "\n")
	}
	call("-f", "/dev/null", "new-session", "-d", "-s", "personal", "-c", dir, "exec sleep 30")
	t.Cleanup(func() { _, _ = tmux(ctx, "kill-server") })
	return ctx, call
}

func TestConfigGlobalScopeAndReload(t *testing.T) {
	ctx, call := configServer(t)
	call("new-session", "-d", "-s", "other", "exec sleep 30")
	const global = `GLOBAL #[fg=blue]#{session_name} #H "$HOME" '$SHELL' \$literal ${VAR} $1` + "\n"
	call("set-option", "-g", "status-right", global)
	call("set-option", "-g", "status-interval", "15")
	call("set-option", "-g", "status-right-length", "40")
	local := map[string]string{"status-right": "PERSONAL", "status-interval": "17", "status-right-length": "110"}
	for key, value := range local {
		call("set-option", "-t", "personal", key, value)
	}
	checkLocal := func() {
		t.Helper()
		for key, value := range local {
			if got := call("show-options", "-v", "-t", "personal", key); got != value {
				t.Fatalf("%s: %q", key, got)
			}
		}
	}
	for i := 0; i < 2; i++ {
		// A theme resets just status-right before reloading our snippet.
		call("set-option", "-g", "status-right", global)
		call("source-file", "-t", "personal", "examples/tmux.conf")
		checkLocal()
		right := call("show-options", "-gv", "status-right")
		if !strings.HasSuffix(right, "  "+global) || strings.Count(right, "tmux-notify status") != 1 {
			t.Fatal(right)
		}
		if inherited := call("show-options", "-Av", "-t", "other", "status-right"); inherited != right {
			t.Fatal(inherited)
		}
		if call("show-options", "-gv", "status-interval") != "2" || call("show-options", "-gv", "status-right-length") != "80" {
			t.Fatal("unexpected live refresh settings")
		}
	}
	unload(ctx)
	checkLocal()
	for key, value := range map[string]string{"status-right": global, "status-interval": "15", "status-right-length": "40"} {
		if got := call("show-options", "-gv", key); got != value {
			t.Fatalf("restored %s: got %q, want %q", key, got, value)
		}
	}
}

func TestConfigWidthNumeric(t *testing.T) {
	ctx, call := configServer(t)
	for original, want := range map[string]string{"9": "80", "120": "120"} {
		call("set-option", "-g", "status-right-length", original)
		call("source-file", "examples/tmux.conf")
		if got := call("show-options", "-gv", "status-right-length"); got != want {
			t.Fatalf("width %s: %s, want %s", original, got, want)
		}
		unload(ctx)
		if got := call("show-options", "-gv", "status-right-length"); got != original {
			t.Fatalf("restored width %s, want %s", got, original)
		}
	}
}

func TestConfigBindingOwnership(t *testing.T) {
	ctx, call := configServer(t)
	const hook = "client-detached[73461]"
	list := func() string { return call("list-keys", "-T", "prefix") }
	load := func() { call("source-file", "examples/tmux.conf") }
	before := list()
	load()
	load()
	if list() == before || call("show-options", "-gqv", hook) == "" {
		t.Fatal("missing binding or detach hook")
	}
	// Another key can change list-keys padding for all bindings.
	call("bind-key", "C-M-S-F10", "display-message another-key")
	unload(ctx)
	call("unbind-key", "C-M-S-F10")
	if list() != before || call("show-options", "-gqv", hook) != "" {
		t.Fatal("owned binding or hook left behind")
	}
	for _, alreadyBound := range []bool{true, false} {
		if !alreadyBound {
			load()
		}
		call("bind-key", "N", "display-popup", "-E", `"$HOME/.local/bin/tmux-notify" list`)
		call("set-hook", "-g", hook, "display-message user")
		userKeys := list()
		load()
		unload(ctx)
		if list() != userKeys || call("show-options", "-gqv", hook) != "display-message user" {
			t.Fatalf("changed user binding or hook, alreadyBound=%t", alreadyBound)
		}
		call("unbind-key", "-T", "prefix", "N")
		call("set-hook", "-gu", hook)
	}
}

func TestConfigTrailingSemicolon(t *testing.T) {
	ctx, call := configServer(t)
	for _, value := range []string{";", "X;", `X\;`} {
		call("set-option", "-g", "status-right", strings.TrimSuffix(value, ";")+`\;`)
		call("source-file", "examples/tmux.conf")
		if got := call("show-options", "-gv", "status-right"); !strings.HasSuffix(got, "  "+value) {
			t.Fatalf("installed %q, want suffix %q", got, value)
		}
		unload(ctx)
		if got := call("show-options", "-gv", "status-right"); got != value {
			t.Fatalf("restored %q, want %q", got, value)
		}
	}
}

func TestConfigEmptyTableAndUserNote(t *testing.T) {
	ctx, call := configServer(t)
	call("unbind-key", "-a", "-T", "prefix")
	call("source-file", "examples/tmux.conf")
	if call("show-options", "-gqv", "@tn_binding") == "" {
		t.Fatal("empty prefix table prevented binding")
	}
	call("bind-key", "-N", "my note", "-T", "prefix", "N", "display-popup", "-E", "-w", "90%", "-h", "80%", `"$HOME/.local/bin/tmux-notify" watch`)
	unload(ctx)
	if !strings.Contains(call("list-keys", "-N", "-a"), "my note") {
		t.Fatal("removed user's annotated binding")
	}
	call("unbind-key", "-T", "prefix", "N")
	call("source-file", "examples/tmux.conf")
	unload(ctx)
	if currentBinding(ctx) != "" {
		t.Fatal("did not restore empty prefix table")
	}
	call("unbind-key", "-a", "-T", "root")
	call("source-file", "examples/tmux.conf")
	if currentBinding(ctx) == "" {
		t.Fatal("missing binding with both tables empty")
	}
	if _, err := tmux(ctx, "list-keys", "-F", "#{key_note}"); err != nil {
		t.Skip("tmux lacks formatted key listings")
	}
	unload(ctx)
	if currentBinding(ctx) != "" {
		t.Fatal("did not restore empty root and prefix tables")
	}
}
