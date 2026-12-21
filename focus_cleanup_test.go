package main

import "testing"

func TestManualModeReload(t *testing.T) {
	_, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires popup focus reporting")
	}
	const view = "@tn_view_/dev/pts/42"
	const popup = "@tn_popup_/dev/ttys321"
	load := func() { call("source-file", "examples/tmux.conf") }
	call("new-session", "-d", "-s", "other", "exec sleep 30")
	load()
	for _, name := range focusHookNames {
		if call("show", "-gqv", name+"[73462]") == "" {
			t.Fatal("missing managed hook", name)
		}
	}
	call("set", "-g", view, "in")
	call("set", "-g", popup, "123")
	call("set", "-t", "personal", "@tn_window", "3")
	call("set", "-t", "other", "@tn_window", "5")
	call("set", "-p", "-t", "%0", "@tn_stay", "456")
	call("set", "-p", "-t", "%1", "@tn_stay", "out")
	call("set", "-p", "-t", "%0", "@tn_read", "receipt")
	call("set", "-p", "-t", "%0", paneOption, "agy:done:agy:14")
	call("set", "-g", "@tmux_notify_done_timeout", "0")
	load()
	load()
	if call("show", "-sv", "focus-events") != "off" {
		t.Fatal("manual mode did not restore focus reporting")
	}
	for _, name := range focusHookNames {
		if call("show", "-gqv", name+"[73462]") != "" || call("show", "-gqv", "@tn_hook_"+name) != "" {
			t.Fatal("left managed hook or ownership record", name)
		}
	}
	for _, key := range []string{"@tn_focus", "@tn_auto_read", view, popup} {
		if call("show", "-gqv", key) != "" {
			t.Fatal("left viewing state", key)
		}
	}
	for _, target := range []string{"personal", "other"} {
		if call("show", "-qv", "-t", target, "@tn_window") != "" ||
			call("show", "-pqv", "-t", target+":", "@tn_stay") != "" {
			t.Fatal("left session or pane timers", target)
		}
	}
	if call("show", "-pqv", "-t", "%0", "@tn_read") != "receipt" ||
		call("show", "-pqv", "-t", "%0", paneOption) != "agy:done:agy:14" ||
		call("show", "-gqv", "client-detached[73461]") == "" {
		t.Fatal("manual mode disturbed receipts, agent state or the tab cleanup hook")
	}
	call("set", "-g", "@tmux_notify_done_timeout", "30")
	load()
	if call("show", "-sv", "focus-events") != "on" || call("show", "-gqv", "@tn_auto_read") != "1" ||
		call("show", "-gqv", view) != "" {
		t.Fatal("auto-read did not restart with a clean viewing period")
	}
}

func TestFocusConflictRollback(t *testing.T) {
	_, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires popup focus reporting")
	}
	const conflict = "pane-mode-changed[73462]"
	call("set", "-s", "focus-events", "on")
	call("source-file", "examples/tmux.conf")
	call("set-hook", "-g", conflict, "display-message user")
	// Both a reload over a managed installation and a fresh, partial install
	// must roll back without taking ownership of the user's settings.
	for i := 0; i < 2; i++ {
		call("source-file", "examples/tmux.conf")
		if call("show", "-sv", "focus-events") != "on" || call("show", "-gqv", conflict) != "display-message user" {
			t.Fatal("changed pre-existing focus reporting or user hook")
		}
		if call("show", "-gqv", "@tn_auto_read") != "" || call("show", "-gqv", "@tn_focus") != "" ||
			call("show", "-gqv", "client-focus-in[73462]") != "" || call("show", "-gqv", "@tn_hook_pane-mode-changed") != "" {
			t.Fatal("left auto-read partially installed")
		}
	}
}
