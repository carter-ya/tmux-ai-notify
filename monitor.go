package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

var states = []string{"wait", "error", "run", "done", "idle", "unknown"}
var stateMarks = map[string]struct {
	icon  string
	color int // xterm-256 palette, shared with tmux
}{
	"wait":    {"!", 208},
	"error":   {"✗", 203},
	"run":     {"⠋", 220},
	"done":    {"✓", 78},
	"idle":    {"○", 250},
	"unknown": {"?", 245},
}
var spinner = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

const titleFrameInterval = 500 * time.Millisecond

func titleFrameNumber(now time.Time) int64 {
	return now.UnixMilli() / titleFrameInterval.Milliseconds()
}

func statusFrame(now time.Time) int {
	return int(titleFrameNumber(now) % int64(len(spinner)))
}

func stateIcon(state string, frame int, color bool) string {
	mark := stateMarks[state]
	icon := mark.icon
	if state == "run" {
		icon = string(spinner[frame%len(spinner)])
	}
	if !color {
		return icon
	}
	return fmt.Sprintf("\033[38;5;%dm%s\033[39m", mark.color, icon)
}

var destination = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@:-]*$`)
var windowPane = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

func validState(s string) bool { return slices.Contains(states, s) }

type machine struct {
	name    string
	data    Snapshot
	problem string
	titles  map[string]string // Local display metadata, never part of a snapshot.
}

const maxSnapshotBytes = 1 << 20

// Bound memory while ssh is still running, before JSON decoding.
type snapshotOutput struct {
	data     bytes.Buffer
	tooLarge bool
}

func (s *snapshotOutput) Write(p []byte) (int, error) {
	if len(p) > maxSnapshotBytes-s.data.Len() {
		s.tooLarge = true
		return 0, errorf("snapshot exceeds %d bytes", maxSnapshotBytes)
	}
	return s.data.Write(p)
}

func remote(ctx context.Context, host string) (Snapshot, error) {
	if !destination.MatchString(host) {
		return Snapshot{}, errorf("invalid SSH host")
	}
	const command = `if [ -x "$HOME/.local/bin/tmux-ai-notify" ]; then exec "$HOME/.local/bin/tmux-ai-notify" snapshot; elif command -v tmux-ai-notify >/dev/null; then exec tmux-ai-notify snapshot; elif [ -x "$HOME/.local/bin/tmux-notify" ]; then exec "$HOME/.local/bin/tmux-notify" snapshot; else exit 127; fi`
	cmd := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=3", "-o", "StrictHostKeyChecking=yes", "--", host, command)
	cmd.WaitDelay = time.Second
	var output snapshotOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if output.tooLarge {
		return Snapshot{}, errorf("snapshot exceeds %d bytes", maxSnapshotBytes)
	}
	if err != nil {
		if ctx.Err() != nil {
			return Snapshot{}, ctx.Err()
		}
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 127 {
			return Snapshot{}, errorf("remote command missing")
		}
		return Snapshot{}, errorf("SSH or remote command failed")
	}
	var s Snapshot
	if json.Unmarshal(output.data.Bytes(), &s) != nil || s.Panes == nil {
		return Snapshot{}, errorf("invalid snapshot")
	}
	for _, p := range s.Panes {
		if strings.TrimSpace(p.Session) == "" || !windowPane.MatchString(p.Window) ||
			!paneID.MatchString(p.ID) || events[p.Agent] == nil || !validState(p.State) {
			return Snapshot{}, errorf("invalid pane")
		}
	}
	return s, nil
}

func collect(ctx context.Context, index int, name string, titles *codexTitles) machine {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	m := machine{name: name}
	var err error
	if index == 0 {
		m.data, err = local(ctx)
		if err == nil && titles != nil {
			m.titles = titles.paneTitles(ctx, m.data.Panes)
		}
	} else {
		m.data, err = remote(ctx, name)
	}
	if err != nil {
		m.problem = err.Error()
	}
	return m
}

type monitorOptions struct {
	titles  *codexTitles
	animate func([]machine)
	notify  func(alert desktopAlert, host string, local bool) string
}

// Each host refreshes independently, so a slow SSH connection can't stall local updates.
func monitor(ctx context.Context, names []string, interval time.Duration, opts monitorOptions, display func([]machine, string)) {
	type update struct {
		index  int
		result machine
		banner string
	}
	results := make(chan update)
	machines := make([]machine, len(names))
	for i, name := range names {
		machines[i] = machine{name: name, problem: "connecting"}
		go func() {
			// Each host owns its baseline. Resolve optional local metadata
			// here so slow tmux or disk I/O cannot stall SSH or animation.
			var previous string
			for {
				m := collect(ctx, i, name, opts.titles)
				var banner string
				if opts.notify != nil {
					alert, next := desktopUpdate(previous, "watch", m)
					previous = next
					if alert.count > 0 {
						banner = opts.notify(alert, m.name, i == 0)
					}
				}
				select {
				case results <- update{i, m, banner}:
				case <-ctx.Done():
					return
				}
				if interval == 0 {
					return
				}
				select {
				case <-time.After(interval):
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	// Serialize title-only frames with table output. The per-host polling
	// goroutines never wake for an animation frame.
	var frames <-chan time.Time
	if opts.animate != nil {
		ticker := time.NewTicker(titleFrameInterval)
		defer ticker.Stop()
		frames = ticker.C
	}
	count := 0
	for {
		select {
		case <-frames:
			if slices.ContainsFunc(machines, func(m machine) bool { return hasRun(m.data) }) {
				opts.animate(machines)
			}
		case r := <-results:
			count++
			machines[r.index] = r.result
			if interval > 0 {
				display(machines, r.banner)
			}
			if interval == 0 && count == len(names) {
				display(machines, r.banner)
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

// Match the terminal prompt on the project site. Keep the existing two-cell
// footprint in the status line, without requiring a private-use icon font.
const statusPrefix = "❯_"

// Preserve the plain-text header for scripts and manual status calls.
func summary(machines []machine) string {
	return textSummary("AI", machines)
}

func textSummary(prefix string, machines []machine) string {
	return formatSummary(prefix, machines, func(state string, n int) string {
		label := strings.ToUpper(state)
		if state == "unknown" {
			label = "?"
		}
		return fmt.Sprintf("%s %d", label, n)
	})
}

// Emit tmux styles only for the installed status job. Keep shell output,
// window titles and machine-readable snapshots free of formatting.
func statusSummary(s Snapshot, frame int, color bool) string {
	return formatSummary(statusPrefix, []machine{{data: s}}, func(state string, n int) string {
		part := fmt.Sprintf("%s %d", stateIcon(state, frame, false), n)
		if !color {
			return part
		}
		return fmt.Sprintf("#[push-default]#[bg=colour235,fg=colour%d] %s #[default]#[pop-default]", stateMarks[state].color, part)
	})
}

func formatSummary(prefix string, machines []machine, part func(string, int) string) string {
	parts := summaryParts(machines, part)
	if len(parts) == 0 {
		return prefix + " 0"
	}
	return prefix + " " + strings.Join(parts, "  ")
}

func summaryParts(machines []machine, part func(string, int) string) []string {
	counts := make(map[string]int)
	var missing, pending int
	for _, m := range machines {
		if m.problem == "connecting" {
			pending++
			continue
		}
		if m.problem != "" {
			missing++
			continue
		}
		for _, p := range m.data.Panes {
			counts[p.State]++
		}
	}
	var parts []string
	for _, s := range states {
		if n := counts[s]; n > 0 {
			parts = append(parts, part(s, n))
		}
	}
	if missing > 0 {
		parts = append(parts, fmt.Sprintf("OFFLINE %d", missing))
	}
	if pending > 0 {
		parts = append(parts, fmt.Sprintf("… %d", pending))
	}
	return parts
}
