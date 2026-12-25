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
		if !strings.HasSuffix(right, "  "+global) || strings.Count(right, "tmux-ai-notify status") != 1 {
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

func TestClientSessionChangeResetsOnlyItsViewer(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires popup focus reporting")
	}
	call("new-session", "-d", "-s", "other", "exec sleep 30")
	call("set", "-g", "status", "off")
	call("source-file", "examples/tmux.conf")

	// Two detached sessions provide real PTYs for two clients watching %0.
	attach := func(name string) string {
		return call("new-session", "-d", "-s", name, "-PF", "#{pane_tty}",
			"env", "TMUX=", "TMUX_PANE=", "TERM=xterm-256color",
			"tmux", "-S", os.Getenv("TMUX_NOTIFY_SOCKET"), "attach", "-t", "personal")
	}
	first, second := attach("host1"), attach("host2")
	deadline := time.Now().Add(3 * time.Second)
	for len(strings.Fields(call("list-clients", "-F", "#{client_tty}"))) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("clients did not attach")
		}
		time.Sleep(10 * time.Millisecond)
	}
	key1, key2 := "@tn_view_"+first, "@tn_view_"+second
	call("switch-client", "-c", first, "-t", "other")
	call("switch-client", "-c", first, "-t", "personal")
	if call("show", "-gqv", key1) != "" {
		t.Fatal("session switch counted as terminal focus-in")
	}
	call("set", "-g", key1, "123:first:100:104")
	call("set", "-g", key2, "123:second:100:104")
	call("set", "-p", "-t", "%0", "@tn_stay", "123")
	for _, session := range []string{"other", "personal"} {
		call("switch-client", "-c", first, "-t", session)
		if call("show", "-gqv", key1) != "in" || call("show", "-gqv", key2) != "123:second:100:104" ||
			call("show", "-pqv", "-t", "%0", "@tn_stay") != "123" {
			t.Fatalf("incorrect viewer reset on switch to %s", session)
		}
	}

	// With the window linked, switching windows also leaves the pane
	// focused in the other session. Only the first client's timer restarts.
	call("link-window", "-s", "personal:0", "-t", "other:1")
	call("switch-client", "-c", second, "-t", "other")
	call("new-window", "-d", "-t", "personal:1", "exec sleep 30")
	call("set", "-g", key1, "in")
	call("set", "-g", key2, "in")
	s := Snapshot{Panes: parsePanes("%0\t0\tagy\tagy:done:agy:14\t0.0\tpersonal\t-")}
	observe := func(tty string, second int64) {
		t.Helper()
		cs, err := clients(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if c.tty == tty {
				c.viewer.timeout = time.Second
				observeDone(ctx, c, s, time.Unix(second, 0))
				return
			}
		}
		t.Fatal("missing viewer", tty)
	}
	observe(first, 100)
	observe(second, 100)
	call("select-window", "-t", "personal:1")
	call("select-window", "-t", "personal:0")
	observe(first, 101)
	if s.Panes[0].State != "done" || !strings.HasSuffix(call("show", "-gqv", key1), ":101000:101000") {
		t.Fatal("window switch did not reset the returning viewer")
	}
	resume := pauseForChooser(ctx, first)
	observe(first, 102)
	if s.Panes[0].State != "done" || call("show", "-gqv", key1) != "in" {
		t.Fatal("chooser allowed a background read")
	}
	observe(second, 102)
	resume()
	if s.Panes[0].State != "idle" || call("show", "-gqv", "@tn_popup_"+first) != "" {
		t.Fatal("chooser affected another client's continuous view or did not release its marker")
	}
}

func TestFocusHookUpgradeAndOwnership(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires popup focus reporting")
	}
	const old = "pane-focus-out[73462]"
	const changed = "client-session-changed[73462]"
	call("set-hook", "-g", old, "set-option -pu @tn_stay")
	call("set", "-g", "@tn_hook_pane-focus-out", call("show", "-gqv", old))
	call("source-file", "examples/tmux.conf")
	if call("show", "-gqv", "@tn_auto_read") != "1" || !strings.Contains(call("show", "-gqv", old), "@tn_stay out") {
		t.Fatal("did not upgrade the managed focus hook")
	}
	for stay, want := range map[string]string{"123": "", "out": "out"} {
		call("set", "-p", "-t", "%0", "@tn_stay", stay)
		call("copy-mode", "-t", "%0")
		call("send-keys", "-t", "%0", "-X", "cancel")
		if got := call("show", "-pqv", "-t", "%0", "@tn_stay"); got != want {
			t.Fatalf("copy-mode round trip changed %q to %q, want %q", stay, got, want)
		}
	}
	call("set-hook", "-g", changed, "display-message custom")
	call("source-file", "examples/tmux.conf")
	if call("show", "-gqv", "@tn_auto_read") != "" {
		t.Fatal("auto-read still enabled with a conflicting hook")
	}
	unload(ctx)
	if call("show", "-gqv", changed) != "display-message custom" || call("show", "-gqv", "@tn_hook_client-session-changed") != "" {
		t.Fatal("did not preserve the user hook or remove the saved hook")
	}
	for _, name := range []string{"session-window-changed", "pane-mode-changed", "pane-focus-in", "pane-focus-out"} {
		if call("show", "-gqv", name+"[73462]") != "" {
			t.Fatalf("managed hook %s left behind", name)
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
		call("bind-key", "N", "display-popup", "-E", `"$HOME/.local/bin/tmux-ai-notify" list`)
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
	call("bind-key", "-N", "my note", "-T", "prefix", "N", "display-popup", "-E", "-w", "90%", "-h", "80%", `"$HOME/.local/bin/tmux-ai-notify" watch`)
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
