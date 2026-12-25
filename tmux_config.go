package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Keep in sync with focus_names in examples/tmux.conf.
var focusHookNames = []string{
	"client-attached", "client-detached", "client-focus-in", "client-focus-out", "client-session-changed",
	"session-window-changed", "pane-focus-in", "pane-focus-out", "pane-mode-changed",
}

// list-keys changes its column widths when other bindings are added.
// Ignore padding before the command but preserve its exact arguments.
var bindingPrefix = regexp.MustCompile(`^bind-key[[:space:]]+-T[[:space:]]+prefix[[:space:]]+N[[:space:]]+`)

func currentBinding(ctx context.Context) string {
	// Some tmux versions suppress single-result lists when detached. Include
	// all tables so this works even when N is the only prefix binding.
	keys, err := tmux(ctx, "list-keys")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(keys), "\n") {
		if bindingPrefix.MatchString(line) {
			return bindingPrefix.ReplaceAllString(line, "")
		}
	}
	return ""
}

func bindingUnannotated(ctx context.Context, command string) bool {
	return keyUnannotated(ctx, "prefix", "N", command)
}

func keyUnannotated(ctx context.Context, table, key, command string) bool {
	// Test emptiness in tmux because a note can start with a newline.
	// List all tables to avoid suppressed single results on detached servers.
	keys, err := tmux(ctx, "list-keys", "-F", "#{key_table} #{key_string} #{==:#{key_note},}")
	if err == nil {
		return slices.Contains(strings.Split(string(keys), "\n"), table+" "+key+" 1")
	}
	// tmux 3.4-3.6 omit mouse bindings entirely from -Na. Only the
	// explicit opt-in authorizes restoring the recorded default there.
	if table == "root" && key == "MouseDown1Status" {
		if managedMouse(ctx) != "" {
			return true
		}
		opt, err := tmux(ctx, "show-options", "-gqv", "@tmux_notify_legacy_mouse")
		return err == nil && strings.TrimSuffix(string(opt), "\n") == "on"
	}
	// A single-key listing joins N directly to the command on 3.4-3.6.
	// Notes have a separator even if the note equals the command.
	notes, err := tmux(ctx, "list-keys", "-Na", "-T", table, key)
	return err == nil && string(notes) == key+command+"\n"
}

func managedMouse(ctx context.Context) string {
	b, err := tmux(ctx, "show-options", "-gqv", "@tn_managed_mouse")
	if value := strings.TrimSpace(string(b)); err == nil && (value == "on" || value == "off") {
		return value
	}
	return ""
}

// Restore only a global switch that we turned on. Session overrides and
// changes made by the user after installation take precedence.
func unloadMouse(ctx context.Context) {
	saved, _ := tmux(ctx, "show-options", "-gqv", "@tn_mouse")
	previous, err := tmux(ctx, "show-options", "-gqv", "@tn_mouse_prev")
	if err == nil {
		removeMouseBinding(ctx, strings.TrimSuffix(string(saved), "\n"), strings.TrimSuffix(string(previous), "\n"))
	}
	if managedMouse(ctx) == "off" {
		if b, err := tmux(ctx, "show-options", "-gv", "mouse"); err == nil && string(b) == "on\n" {
			_, _ = tmux(ctx, "set-option", "-g", "mouse", "off")
		}
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_managed_mouse")
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_mouse")
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_mouse_prev")
}

func removeMouseBinding(ctx context.Context, saved, previous string) {
	if !strings.Contains(saved, "tmux-ai-notify choose") && !strings.Contains(saved, "tmux-notify choose") {
		return
	}
	key := "MouseDown1Control6"
	if previous != "" {
		if previous != "select-window -t =" && previous != "switch-client -t =" {
			return
		}
		key = "MouseDown1Status"
	}
	keys, err := tmux(ctx, "list-keys")
	if err != nil {
		return
	}
	prefix := regexp.MustCompile(`(?m)^bind-key[ \t]+-T[ \t]+root[ \t]+` + key + `[ \t]+(.+)$`)
	m := prefix.FindSubmatch(keys)
	if len(m) != 2 || string(m[1]) != saved || !keyUnannotated(ctx, "root", key, saved) {
		return
	}
	if previous == "" {
		_, _ = tmux(ctx, "unbind-key", "-n", key)
	} else {
		_, _ = tmux(ctx, "bind-key", "-n", key, strings.Fields(previous)[0], "-t", "=")
	}
}

// tmux-continuum may prepend its periodic save command after our snippet
// loads. Ignore exactly that command when locating our own status prefix.
func splitContinuum(right string) (string, string) {
	const suffix = "/scripts/continuum_save.sh)"
	if before, after, ok := strings.Cut(right, suffix); ok && strings.HasPrefix(before, "#(") && !strings.Contains(before, ")") {
		return before + suffix, after
	}
	return "", right
}

// Undo only the live options installed by our snippet. Re-sourcing a user's
// entire tmux configuration can restart unrelated plugins.
func unloadCommands(ctx context.Context) {
	get := func(args ...string) string {
		b, _ := tmux(ctx, args...)
		return strings.TrimSuffix(string(b), "\n")
	}
	const status = `#(TMUX_NOTIFY_SOCKET=#{q:socket_path} "$HOME/.local/bin"/tmux-ai-notify status #{client_pid})`
	continuum, right := splitContinuum(get("show-options", "-gv", "status-right"))
	for _, prefix := range []string{status + "  ", "#[range=control|6]" + status + "#[range=right]  ", "#[range=user|tn-ai]" + status + "#[range=right]  "} {
		if strings.HasPrefix(right, oldText(prefix)) {
			prefix = oldText(prefix)
		}
		if !strings.HasPrefix(right, prefix) {
			continue
		}
		right = strings.TrimPrefix(right, prefix)
		if strings.HasSuffix(right, ";") {
			right = strings.TrimSuffix(right, ";") + `\;`
		}
		_, _ = tmux(ctx, "set-option", "-g", "status-right", continuum+right)
		break
	}
	unloadMouse(ctx)
	for _, opt := range []struct{ key, backup, value string }{{"status-interval", "@tn_interval", "2"}, {"status-right-length", "@tn_length", "80"}} {
		if previous := get("show-options", "-gqv", opt.backup); previous != "" && get("show-options", "-gv", opt.key) == opt.value {
			_, _ = tmux(ctx, "set-option", "-g", opt.key, previous)
		}
		_, _ = tmux(ctx, "set-option", "-gu", opt.backup)
	}
	// Only remove a binding or hook that we created and that still matches.
	key := currentBinding(ctx)
	if saved := get("show-options", "-gqv", "@tn_binding"); bindingPrefix.MatchString(saved) && key == bindingPrefix.ReplaceAllString(saved, "") {
		if bindingUnannotated(ctx, key) {
			_, _ = tmux(ctx, "unbind-key", "-T", "prefix", "N")
		}
	} else if strings.Contains(key, "tmux-ai-notify") {
		fmt.Fprintln(os.Stderr, tr("Kept the existing prefix + N binding because its origin could not be verified."))
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_binding")
	const hook = "client-detached[73461]"
	current := get("show-options", "-gqv", hook)
	if saved := get("show-options", "-gqv", "@tn_detach"); saved != "" && saved == current {
		_, _ = tmux(ctx, "set-hook", "-gu", hook)
	} else if strings.Contains(current, "tmux-ai-notify") {
		fmt.Fprintln(os.Stderr, tr("Kept client-detached[73461] because its origin could not be verified. Temporary bindings and hooks from older versions expire when the tmux server restarts."))
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_detach")
	if get("show-options", "-gqv", "@tn_sessions") == "1" {
		for _, hook := range sessionHooks {
			if cmd := get("show-options", "-gqv", hook.key); cmd == sessionHookCommand(hook.op) || cmd == oldText(sessionHookCommand(hook.op)) {
				_, _ = tmux(ctx, "set-option", "-gu", hook.key)
			}
		}
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_sessions", ";", "set-option", "-gu", "@tn_before_restore")
}

// A rename only needs to rebind commands. Preserve pane state, read
// receipts, focus tracking and terminal titles across the upgrade.
func unload(ctx context.Context) {
	unloadCommands(ctx)
	get := func(args ...string) string {
		b, _ := tmux(ctx, args...)
		return strings.TrimSuffix(string(b), "\n")
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_tab")
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_notify")
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_auto_read")
	for _, name := range focusHookNames {
		key, saved := name+"[73462]", "@tn_hook_"+name
		if value := get("show-options", "-gqv", saved); value != "" && value == get("show-options", "-gqv", key) {
			_, _ = tmux(ctx, "set-hook", "-gu", key)
		}
		_, _ = tmux(ctx, "set-option", "-gu", saved)
	}
	if get("show-options", "-gqv", "@tn_focus") == "off" && get("show-options", "-sv", "focus-events") == "on" {
		_, _ = tmux(ctx, "set-option", "-s", "focus-events", "off")
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_focus")
	for _, id := range strings.Fields(get("list-sessions", "-F", "#{session_id}")) {
		_, _ = tmux(ctx, "set-option", "-u", "-t", id, "@tn_window")
	}
	cs, _ := clients(ctx)
	for _, c := range cs {
		clearTab(ctx, c.tty)
		if viewerTTY.MatchString(c.tty) {
			_, _ = tmux(ctx, "set-option", "-gu", "@tn_view_"+c.tty, ";", "set-option", "-gu", "@tn_popup_"+c.tty)
		}
	}
	for _, id := range strings.Fields(get("list-panes", "-a", "-F", "#{pane_id}")) {
		args := []string{"set-option", "-pu", "-t", id, paneOption}
		for _, key := range []string{"@tn_read", "@tn_stay", "@tn_session", "@tn_resume_until"} {
			args = append(args, ";", "set-option", "-pu", "-t", id, key)
		}
		_, _ = tmux(ctx, args...)
	}
}
