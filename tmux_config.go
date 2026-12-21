package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
)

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
	// The formatted list also works on a detached server when the only
	// binding left in the root and prefix tables is N.
	keys, err := tmux(ctx, "list-keys", "-F", "#{key_table} #{key_string} #{key_note}")
	if err == nil {
		for _, line := range strings.Split(string(keys), "\n") {
			if note, ok := strings.CutPrefix(line, "prefix N "); ok {
				return note == ""
			}
		}
	}
	// On older tmux, -Na displays the note or, for unannotated keys, the
	// command. If we cannot verify the binding, leave it alone.
	// With a single key tmux 3.6 may omit the separator after N, and
	// suppress the line altogether unless the table is named explicitly.
	notes, err := tmux(ctx, "list-keys", "-N", "-a", "-T", "prefix")
	if err == nil {
		for _, line := range strings.Split(string(notes), "\n") {
			if display, ok := strings.CutPrefix(line, "N"); ok && strings.TrimLeft(display, " \t") == command {
				return true
			}
		}
	}
	return false
}

// Undo only the live options installed by our snippet. Re-sourcing a user's
// entire tmux configuration can restart unrelated plugins.
func unload(ctx context.Context) {
	get := func(args ...string) string {
		b, _ := tmux(ctx, args...)
		return strings.TrimSuffix(string(b), "\n")
	}
	const prefix = `#(TMUX_NOTIFY_SOCKET=#{q:socket_path} "$HOME/.local/bin"/tmux-notify status #{client_pid})  `
	right := get("show-options", "-gv", "status-right")
	if strings.HasPrefix(right, prefix) {
		right = strings.TrimPrefix(right, prefix)
		if strings.HasSuffix(right, ";") {
			right = strings.TrimSuffix(right, ";") + `\;`
		}
		_, _ = tmux(ctx, "set-option", "-g", "status-right", right)
	}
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
	} else if strings.Contains(key, "tmux-notify") {
		fmt.Fprintln(os.Stderr, "保留现有的前缀键 + N 绑定，无法确认它由本次安装创建。")
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_binding")
	const hook = "client-detached[73461]"
	current := get("show-options", "-gqv", hook)
	if saved := get("show-options", "-gqv", "@tn_detach"); saved != "" && saved == current {
		_, _ = tmux(ctx, "set-hook", "-gu", hook)
	} else if strings.Contains(current, "tmux-notify") {
		fmt.Fprintln(os.Stderr, "保留无法确认归属的 client-detached[73461]，旧版加载的临时绑定和钩子会在该 tmux 服务下次启动时失效。")
	}
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_detach")
	_, _ = tmux(ctx, "set-option", "-gu", "@tn_tab")
	cs, _ := clients(ctx)
	for _, c := range cs {
		clearTab(ctx, c.tty)
	}
	for _, id := range strings.Fields(get("list-panes", "-a", "-F", "#{pane_id}")) {
		_, _ = tmux(ctx, "set-option", "-pu", "-t", id, paneOption)
	}
}
