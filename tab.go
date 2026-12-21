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

	"golang.org/x/sys/unix"
)

type tabClient struct {
	pid, tty, session, terminal, mode string
	viewer                            viewer
}

func clients(ctx context.Context) ([]tabClient, error) {
	format := "#{client_pid}\t#{client_tty}\t#{session_id}\t#{client_control_mode}\t#{@tn_tab}\t#{client_termtype}\t#{TERM_PROGRAM}\t#{LC_TERMINAL}\t" +
		"#{pane_id}\t#{focus-events}\t#{client_flags}\t#{@tmux_notify_done_timeout}\t#{@tn_stay}\t" + autoReadFormat + "\t#{pane_in_mode}\t#{status-interval}\t#{@tn_window}"
	raw, err := tmux(ctx, "list-clients", "-F", format)
	if err != nil {
		return nil, err
	}
	var out []tabClient
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Split(line, "\t")
		if (len(f) != 8 && len(f) != 17) || f[2] == "" {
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
		out = append(out, tabClient{f[0], f[1], f[2], term, f[4], focusedViewer(f)})
	}
	return out, nil
}

func tabMode(mode, term string) string {
	switch mode {
	case "color", "dot", "title", "emoji", "off":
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
	var run, done, offline bool
	for _, m := range ms {
		if m.problem != "" {
			offline = true
		}
		for _, p := range m.data.Panes {
			switch p.State {
			case "wait", "error":
				return "attention"
			case "run":
				run = true
			case "done":
				done = true
			}
		}
	}
	if run {
		return "run"
	}
	// A visible unknown pane doesn't invalidate another pane's completion.
	// Keep the separate safeguard for unreachable hosts in watch mode.
	if done && !offline {
		return "done"
	}
	return ""
}

// Only show a neutral emoji when there are agents to report.
func titleSignal(mode string, ms []machine) string {
	if signal := tabSignal(ms); mode != "emoji" || signal != "" {
		return signal
	}
	for _, m := range ms {
		if m.problem == "" && len(m.data.Panes) > 0 {
			return "idle"
		}
	}
	return "empty"
}

func tabSummary(ms []machine, frame int) string {
	parts := summaryParts(ms, func(state string, n int) string {
		return stateIcon(state, frame, false) + strconv.Itoa(n)
	})
	return strings.Join(parts, " ")
}

// Show all counts before the list of machines that need input.
func watchTitle(ms []machine, frame int) string {
	var names []string
	for _, m := range ms {
		if tabSignal([]machine{m}) == "attention" {
			names = append(names, clean(m.name))
		}
	}
	label := tabSummary(ms, frame)
	if label == "" {
		return "AI 0"
	}
	if len(names) > 0 {
		label += " " + clipTitle(strings.Join(names, ", "), 60)
	}
	return label
}

func tabSequence(mode, signal, title string) string {
	rgb := map[string]string{"attention": "E05252", "run": "ECA72C", "done": "20AE78"}[signal]
	switch mode {
	case "title+dot":
		return tabSequence("title", signal, title) + tabSequence("dot", signal, "")
	case "emoji":
		// The activity spinner can hide iTerm's native dot, but not title text.
		prefix := map[string]string{"attention": "🔴 ", "run": "🟡 ", "done": "🟢 ", "idle": "⚪ "}[signal]
		return tabSequence("title", signal, prefix+title)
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
		return "\033]0;" + clean(title) + "\007"
	}
	return ""
}

// Only write fixed control sequences to a live user's terminal, never stdout
// from a tmux status job. No path from an agent payload is accepted.
var ttyPattern = regexp.MustCompile(`^/dev/(pts/[0-9]+|ttys[0-9]+)$`)

func openTTY(path string) (*os.File, error) {
	if !ttyPattern.MatchString(path) {
		return nil, fmt.Errorf("invalid client tty")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NOCTTY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if info.Mode()&os.ModeCharDevice == 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		f.Close()
		return nil, fmt.Errorf("not an owned terminal")
	}
	return f, nil
}

func tabKey(path string) string { return "@tn_tty_" + filepath.Base(path) }

func clearTab(ctx context.Context, path string) {
	if !ttyPattern.MatchString(path) {
		return
	}
	_, _ = tmux(ctx, "set-option", "-gu", desktopKey(path))
	key := tabKey(path)
	prev, _ := tmux(ctx, "show-options", "-gqv", key)
	if len(prev) == 0 {
		return
	}
	f := strings.Fields(string(prev))
	if len(f) == 3 || len(f) == 4 {
		if tty, err := openTTY(path); err == nil {
			_, _ = tty.WriteString(tabSequence(f[1], "", ""))
			tty.Close()
		}
	}
	_, _ = tmux(ctx, "set-option", "-gu", key)
}

// A shell or tmux itself may overwrite the title between status jobs.
// Refresh titles occasionally without repainting the indicator on every poll.
const titleRefresh = 15 * time.Second

func tabUpdate(prev string, c tabClient, all Snapshot, host string, now time.Time) (data, record string) {
	mode := tabMode(c.mode, c.terminal)
	withTitle := mode == "title" || mode == "title+dot" || mode == "emoji"
	ms := []machine{{data: all}}
	signal := titleSignal(mode, ms)
	old := strings.Fields(prev)
	owned := (len(old) == 3 || len(old) == 4) && old[0] == c.pid
	if mode == "off" || signal == "" && !withTitle {
		if owned {
			return tabSequence(old[1], "", ""), ""
		}
		return "", ""
	}
	if signal == "" {
		signal = "idle"
	}
	record = c.pid + " " + mode + " " + signal
	var title, counts string
	if withTitle {
		// The rendered cache key changes with the frame only when RUN is present.
		label := tabSummary(ms, statusFrame(now))
		title = strings.TrimSpace(label + " " + host)
		// Preserve the four-field cache layout for cleanup by older clients.
		counts = strings.ReplaceAll(label, " ", "")
		record += " " + strconv.FormatInt(now.Unix(), 10) + ":" + counts
	}
	if owned && old[1] == mode && old[2] == signal {
		if !withTitle {
			return "", ""
		}
		if len(old) == 4 {
			stamp, previous, ok := strings.Cut(old[3], ":")
			sent, err := strconv.ParseInt(stamp, 10, 64)
			if age := now.Sub(time.Unix(sent, 0)); ok && previous == counts && err == nil && age >= 0 && age < titleRefresh {
				return "", ""
			}
		}
		if mode == "title+dot" {
			mode = "title"
		}
		return tabSequence(mode, signal, title), record
	}
	if owned && old[1] != mode {
		data = tabSequence(old[1], "", "")
	}
	return data + tabSequence(mode, signal, title), record
}

func hasRun(s Snapshot) bool {
	for _, p := range s.Panes {
		if p.State == "run" {
			return true
		}
	}
	return false
}

type terminalState struct {
	tab, desktop      string
	notify, showTitle bool
	notificationTerm  string
}

func readTerminalState(ctx context.Context, c tabClient) terminalState {
	if !ttyPattern.MatchString(c.tty) {
		return terminalState{}
	}
	raw, err := tmux(ctx, "display-message", "-p", "-t", c.session+":",
		"#{"+tabKey(c.tty)+"}\t#{"+desktopKey(c.tty)+"}\t#{@tmux_notify_desktop}\t#{@tmux_notify_desktop_title}\t#{@tn_notify}")
	fields := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\t")
	if err != nil || len(fields) != 5 {
		return terminalState{}
	}
	// Manual session settings take precedence over installer defaults.
	mode := fields[2]
	if mode == "" && (fields[4] == "on" || fields[4] == "title") {
		mode = "on"
	}
	state := terminalState{tab: fields[0], desktop: fields[1], showTitle: fields[3] == "on" || fields[3] == "" && fields[4] == "title"}
	switch mode {
	case "on":
		state.notify, state.notificationTerm = true, c.terminal
	case "iterm", "warp", "osc9":
		state.notify, state.notificationTerm = true, fields[2]
	}
	return state
}

func updateTerminal(ctx context.Context, c tabClient, prev terminalState, all Snapshot, now time.Time) func() {
	if !ttyPattern.MatchString(c.tty) {
		return nil
	}
	host, _ := os.Hostname()
	host = strings.Split(host, ".")[0]
	data, next := tabUpdate(prev.tab, c, all, host, now)
	var alert desktopAlert
	var record string
	if prev.notify {
		alert, record = desktopUpdate(prev.desktop, c.pid, machine{data: all})
	}
	if alert.count == 0 {
		// Silent baselines and cleanup don't depend on a terminal write.
		claimDesktop(ctx, c, prev.desktop, record)
		if data == "" {
			return nil
		}
	}
	tty, err := openTTY(c.tty)
	if err != nil {
		return nil
	}
	// Open first so an unavailable tty never consumes a pending alert.
	banner := alert.sequence(ctx, host, prev.notificationTerm, true, prev.showTitle)
	if !writeSignals(ctx, tty, c, prev.desktop, record, data, banner) || data == "" {
		tty.Close()
		return nil
	}
	key := tabKey(c.tty)
	if next == "" {
		_, _ = tmux(ctx, "set-option", "-gu", key)
	} else {
		_, err = tmux(ctx, "set-option", "-g", key, next)
	}
	mode := tabMode(c.mode, c.terminal)
	if mode == "title+dot" {
		mode = "title"
	}
	if err != nil || (mode != "title" && mode != "emoji") || !hasRun(all) {
		tty.Close()
		return nil
	}
	// Finish this status job on the same verified descriptor. Never reopen
	// a potentially reassigned tty or query tmux for an animation frame.
	return func() {
		defer tty.Close()
		// Uninstall removes the binary before clearing the title. A status
		// job already in progress must not put the old title back afterwards.
		exe, err := os.Executable()
		if err != nil {
			return
		}
		original, err := os.Stat(exe)
		if err != nil {
			return
		}
		ms := []machine{{data: all}}
		signal := tabSignal(ms)
		fds := []unix.PollFd{{Fd: int32(os.Stdout.Fd())}}
		ticker := time.NewTicker(titleFrameInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case tick := <-ticker.C:
				if ctx.Err() != nil || tick.Sub(now) >= 2*time.Second {
					return
				}
				// tmux closes the status output socket on detach or replacement.
				if n, err := unix.Poll(fds, 0); err != nil || n != 0 {
					return
				}
				if current, err := os.Stat(exe); err != nil || !os.SameFile(original, current) {
					return
				}
				label := tabSummary(ms, statusFrame(tick))
				title := strings.TrimSpace(label + " " + host)
				if _, err := tty.WriteString(tabSequence(mode, signal, title)); err != nil {
					return
				}
			}
		}
	}
}

// A linked window can appear under multiple sessions. Partition before pane
// deduplication so the status bar always uses the attached session's indices.
func tabSnapshots(ctx context.Context, c tabClient) (Snapshot, Snapshot, error) {
	raw, err := tmux(ctx, "list-panes", "-a", "-F", "#{session_id}\t"+paneFormat)
	if err != nil {
		return Snapshot{}, Snapshot{}, err
	}
	localIDs := make(map[string]bool)
	var here, other strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		id, fields, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		target := &other
		if id == c.session {
			target = &here
			pane, _, _ := strings.Cut(fields, "\t")
			localIDs[pane] = true
		}
		target.WriteString(fields)
		target.WriteByte('\n')
	}
	// parsePanes keeps the first occurrence of each pane ID. Parse once,
	// with the current session first, so linked panes count only once.
	all := activeSnapshot(here.String() + other.String())
	observeDone(ctx, c, all, time.Now())
	var current Snapshot
	for _, p := range all.Panes {
		if localIDs[p.ID] {
			current.Panes = append(current.Panes, p)
		}
	}
	return current, all, nil
}

func clientStatus(ctx context.Context, pid string, now time.Time) (Snapshot, func(), error) {
	cs, err := clients(ctx)
	if err != nil {
		return Snapshot{}, nil, err
	}
	for _, c := range cs {
		if c.pid != pid {
			continue
		}
		prev := readTerminalState(ctx, c)
		if !ttyPattern.MatchString(c.tty) || !prev.notify && tabMode(c.mode, c.terminal) == "off" {
			updateTerminal(ctx, c, prev, Snapshot{}, now)
			s, err := localSession(ctx, c.session)
			if err == nil {
				observeDone(ctx, c, s, time.Now())
			}
			return s, nil, err
		}
		s, all, err := tabSnapshots(ctx, c)
		if err != nil {
			return Snapshot{}, nil, err
		}
		return s, updateTerminal(ctx, c, prev, all, now), nil
	}
	return Snapshot{}, nil, fmt.Errorf("tmux client %q has no attached session", pid)
}
