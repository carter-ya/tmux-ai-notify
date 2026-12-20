package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

type tabClient struct {
	pid, tty, session, terminal, mode string
}

func clients(ctx context.Context) ([]tabClient, error) {
	const format = "#{client_pid}\t#{client_tty}\t#{session_id}\t#{client_control_mode}\t#{@tn_tab}\t#{client_termtype}\t#{TERM_PROGRAM}\t#{LC_TERMINAL}"
	raw, err := tmux(ctx, "list-clients", "-F", format)
	if err != nil {
		return nil, err
	}
	var out []tabClient
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 8 || f[2] == "" {
			continue
		}
		// Retain the session even for clients without a writable terminal.
		if f[3] != "0" {
			f[1] = ""
		}
		// Prefer the terminal's own response over the session environment.
		term := f[5]
		if term == "" {
			term = f[6] + " " + f[7]
		}
		out = append(out, tabClient{f[0], f[1], f[2], term, f[4]})
	}
	return out, nil
}

func tabMode(mode, term string) string {
	switch mode {
	case "color", "dot", "title", "off":
		return mode
	case "auto":
		term = strings.ToLower(term)
		if strings.Contains(term, "iterm") {
			return "dot"
		}
		if strings.Contains(term, "warp") {
			return "title"
		}
	}
	return "off"
}

func tabSignal(ms []machine) string {
	var run, done, unknown bool
	for _, m := range ms {
		if m.problem != "" {
			unknown = true
		}
		for _, p := range m.data.Panes {
			switch p.State {
			case "wait", "error":
				return "attention"
			case "run":
				run = true
			case "done":
				done = true
			case "unknown":
				unknown = true
			}
		}
	}
	if run {
		return "run"
	}
	if done && !unknown {
		return "done"
	}
	return ""
}

func tabSequence(mode, signal, host string) string {
	rgb := map[string]string{"attention": "E05252", "run": "ECA72C", "done": "20AE78"}[signal]
	switch mode {
	case "dot":
		if rgb != "" {
			rgb = "#" + rgb
		}
		return "\033]21337;indicator=" + rgb + "\007"
	case "color":
		if rgb == "" {
			rgb = "default"
		}
		return "\033]1337;SetColors=tab=" + rgb + "\007"
	case "title":
		prefix := map[string]string{"attention": "! ", "run": "> ", "done": "✓ "}[signal]
		return "\033]0;" + prefix + clean(host) + "\007"
	}
	return ""
}

// Only write fixed control sequences to a live user's terminal, never stdout
// from a tmux status job. No path from an agent payload is accepted.
var ttyPattern = regexp.MustCompile(`^/dev/(pts/[0-9]+|ttys[0-9]+)$`)

func outputTTY(path, data string) error {
	if !ttyPattern.MatchString(path) {
		return fmt.Errorf("invalid client tty")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NOCTTY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeCharDevice == 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return fmt.Errorf("not an owned terminal")
	}
	_, err = f.WriteString(data)
	return err
}

func tabKey(path string) string { return "@tn_tty_" + filepath.Base(path) }

func clearTab(ctx context.Context, path string) {
	if !ttyPattern.MatchString(path) {
		return
	}
	key := tabKey(path)
	prev, _ := tmux(ctx, "show-options", "-gqv", key)
	if len(prev) == 0 {
		return
	}
	f := strings.Fields(string(prev))
	if len(f) == 3 {
		_ = outputTTY(path, tabSequence(f[1], "", ""))
	}
	_, _ = tmux(ctx, "set-option", "-gu", key)
}

func updateTab(ctx context.Context, c tabClient, signal string) {
	if !ttyPattern.MatchString(c.tty) {
		return
	}
	mode := tabMode(c.mode, c.terminal)
	key := tabKey(c.tty)
	prev, _ := tmux(ctx, "show-options", "-gqv", key)
	old := strings.Fields(string(prev))
	if len(old) == 3 && old[0] == c.pid && old[1] != mode {
		clearTab(ctx, c.tty)
	}
	if mode == "off" {
		return
	}
	if signal == "" && mode != "title" {
		if len(old) == 3 && old[0] == c.pid && old[1] == mode {
			clearTab(ctx, c.tty)
		}
		return
	}
	if signal == "" {
		signal = "idle"
	}
	next := c.pid + " " + mode + " " + signal
	if strings.TrimSpace(string(prev)) == next {
		return
	}
	host, _ := os.Hostname()
	if outputTTY(c.tty, tabSequence(mode, signal, strings.Split(host, ".")[0])) == nil {
		_, _ = tmux(ctx, "set-option", "-g", key, next)
	}
}

func clientStatus(ctx context.Context, pid string) (Snapshot, error) {
	cs, err := clients(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	for _, c := range cs {
		if c.pid != pid {
			continue
		}
		s, err := localSession(ctx, c.session)
		if err == nil {
			updateTab(ctx, c, tabSignal([]machine{{data: s}}))
		}
		return s, err
	}
	return Snapshot{}, fmt.Errorf("tmux client %q has no attached session", pid)
}
