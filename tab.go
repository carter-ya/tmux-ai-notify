package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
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
		// SSH often forwards only TERM=xterm-256color. OSC 0 works without
		// knowing the terminal brand. Use vendor extensions only for iTerm.
		if strings.Contains(strings.ToLower(term), "iterm") {
			return "title+dot"
		}
		return "title"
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

// Put the machines that need input first, where short tab labels stay visible.
func watchTitle(ms []machine) string {
	var names []string
	for _, m := range ms {
		if tabSignal([]machine{m}) == "attention" {
			names = append(names, clean(m.name))
		}
	}
	if len(names) == 0 {
		return summary(ms)
	}
	return "! " + clipTitle(strings.Join(names, ", "), 60) + " | " + summary(ms)
}

func tabSequence(mode, signal, host string) string {
	rgb := map[string]string{"attention": "E05252", "run": "ECA72C", "done": "20AE78"}[signal]
	switch mode {
	case "title+dot":
		return tabSequence("title", signal, host) + tabSequence("dot", signal, host)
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
	if len(f) == 3 || len(f) == 4 {
		_ = outputTTY(path, tabSequence(f[1], "", ""))
	}
	_, _ = tmux(ctx, "set-option", "-gu", key)
}

// A shell or tmux itself may overwrite the title between status jobs.
// Refresh titles occasionally without repainting the indicator on every poll.
const titleRefresh = 15 * time.Second

func tabUpdate(prev string, c tabClient, signal, host string, now time.Time) (data, record string) {
	mode := tabMode(c.mode, c.terminal)
	title := mode == "title" || mode == "title+dot"
	old := strings.Fields(prev)
	owned := (len(old) == 3 || len(old) == 4) && old[0] == c.pid
	if mode == "off" || signal == "" && !title {
		if owned {
			return tabSequence(old[1], "", ""), ""
		}
		return "", ""
	}
	if signal == "" {
		signal = "idle"
	}
	record = c.pid + " " + mode + " " + signal
	if title {
		record += " " + strconv.FormatInt(now.Unix(), 10)
	}
	if owned && old[1] == mode && old[2] == signal {
		if !title {
			return "", ""
		}
		if len(old) == 4 {
			sent, err := strconv.ParseInt(old[3], 10, 64)
			if age := now.Sub(time.Unix(sent, 0)); err == nil && age >= 0 && age < titleRefresh {
				return "", ""
			}
		}
		return tabSequence("title", signal, host), record
	}
	if owned && old[1] != mode {
		data = tabSequence(old[1], "", "")
	}
	return data + tabSequence(mode, signal, host), record
}

func updateTab(ctx context.Context, c tabClient, signal string) {
	if !ttyPattern.MatchString(c.tty) {
		return
	}
	key := tabKey(c.tty)
	prev, err := tmux(ctx, "show-options", "-gqv", key)
	if err != nil {
		return
	}
	host, _ := os.Hostname()
	data, next := tabUpdate(string(prev), c, signal, strings.Split(host, ".")[0], time.Now())
	if data == "" || outputTTY(c.tty, data) != nil {
		return
	}
	if next == "" {
		_, _ = tmux(ctx, "set-option", "-gu", key)
	} else {
		_, _ = tmux(ctx, "set-option", "-g", key, next)
	}
}

// A linked window can appear under multiple sessions. Partition before pane
// deduplication so the status bar always uses the attached session's indices.
func tabSnapshots(ctx context.Context, session string) (Snapshot, string, error) {
	raw, err := tmux(ctx, "list-panes", "-a", "-F", "#{session_id}\t"+paneFormat)
	if err != nil {
		return Snapshot{}, "", err
	}
	var here, other strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		id, fields, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		target := &other
		if id == session {
			target = &here
		}
		target.WriteString(fields)
		target.WriteByte('\n')
	}
	current := activeSnapshot(here.String())
	signal := tabSignal([]machine{{data: current}, {data: activeSnapshot(other.String())}})
	return current, signal, nil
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
		if !ttyPattern.MatchString(c.tty) || tabMode(c.mode, c.terminal) == "off" {
			updateTab(ctx, c, "")
			return localSession(ctx, c.session)
		}
		s, signal, err := tabSnapshots(ctx, c.session)
		if err == nil {
			updateTab(ctx, c, signal)
		}
		return s, err
	}
	return Snapshot{}, fmt.Errorf("tmux client %q has no attached session", pid)
}
