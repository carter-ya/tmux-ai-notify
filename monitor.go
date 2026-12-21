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
		return 0, fmt.Errorf("snapshot exceeds %d bytes", maxSnapshotBytes)
	}
	return s.data.Write(p)
}

func remote(ctx context.Context, host string) (Snapshot, error) {
	if !destination.MatchString(host) {
		return Snapshot{}, fmt.Errorf("invalid SSH host")
	}
	const command = `if [ -x "$HOME/.local/bin/tmux-notify" ]; then exec "$HOME/.local/bin/tmux-notify" snapshot; else exec tmux-notify snapshot; fi`
	cmd := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=3", "-o", "StrictHostKeyChecking=yes", "--", host, command)
	cmd.WaitDelay = time.Second
	var output snapshotOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if output.tooLarge {
		return Snapshot{}, fmt.Errorf("snapshot exceeds %d bytes", maxSnapshotBytes)
	}
	if err != nil {
		if ctx.Err() != nil {
			return Snapshot{}, ctx.Err()
		}
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 127 {
			return Snapshot{}, fmt.Errorf("remote command missing")
		}
		return Snapshot{}, fmt.Errorf("SSH or remote command failed")
	}
	var s Snapshot
	if json.Unmarshal(output.data.Bytes(), &s) != nil || s.Panes == nil {
		return Snapshot{}, fmt.Errorf("invalid snapshot")
	}
	for _, p := range s.Panes {
		if strings.TrimSpace(p.Session) == "" || !windowPane.MatchString(p.Window) ||
			!paneID.MatchString(p.ID) || events[p.Agent] == nil || !validState(p.State) {
			return Snapshot{}, fmt.Errorf("invalid pane")
		}
	}
	return s, nil
}

func collect(ctx context.Context, index int, name string) machine {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	m := machine{name: name}
	var err error
	if index == 0 {
		m.data, err = local(ctx)
	} else {
		m.data, err = remote(ctx, name)
	}
	if err != nil {
		m.problem = err.Error()
	}
	return m
}

// Each host refreshes independently, so a slow SSH connection can't stall local updates.
func monitor(ctx context.Context, names []string, interval time.Duration, display func([]machine)) {
	type update struct {
		index  int
		result machine
	}
	results := make(chan update)
	machines := make([]machine, len(names))
	for i, name := range names {
		machines[i] = machine{name: name, problem: "connecting"}
		go func() {
			for {
				m := collect(ctx, i, name)
				select {
				case results <- update{i, m}:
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
	for count := 1; ; count++ {
		select {
		case r := <-results:
			machines[r.index] = r.result
			if interval > 0 {
				display(machines)
			}
			if interval == 0 && count == len(names) {
				display(machines)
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

func summary(machines []machine) string {
	return formatSummary(machines, func(state string, n int) string {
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
	return formatSummary([]machine{{data: s}}, func(state string, n int) string {
		part := fmt.Sprintf("%s %d", stateIcon(state, frame, false), n)
		if !color {
			return part
		}
		return fmt.Sprintf("#[push-default]#[bg=colour235,fg=colour%d] %s #[default]#[pop-default]", stateMarks[state].color, part)
	})
}

func formatSummary(machines []machine, part func(string, int) string) string {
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
	if len(parts) == 0 {
		return "AI 0"
	}
	return "AI " + strings.Join(parts, "  ")
}

func table(machines []machine, color bool) string {
	var b strings.Builder
	var unknownCodex, unknownOther bool
	fmt.Fprintf(&b, "%s\n\n", summary(machines))
	width := 8
	if color {
		width = 9
	}
	fmt.Fprintf(&b, "%-*s  %-16s  %-7s  %-5s  %s\n", width, "STATE", "HOST", "AGENT", "PANE", "SESSION:WINDOW.PANE")
	frame := int(time.Now().Unix() % int64(len(spinner)))
	for _, state := range states {
		label := fmt.Sprintf("%-8s", strings.ToUpper(state))
		if color {
			label = fmt.Sprintf("%s %-7s", stateIcon(state, frame, true), strings.ToUpper(state))
		}
		for _, m := range machines {
			for _, p := range m.data.Panes {
				if p.State != state {
					continue
				}
				if state == "unknown" {
					if p.Agent == "codex" {
						unknownCodex = true
					} else {
						unknownOther = true
					}
				}
				fmt.Fprintf(&b, "%s  %-16s  %-7s  %-5s  %s:%s\n", label, clean(m.name), p.Agent, p.ID, clean(p.Session), clean(p.Window))
			}
		}
	}
	for _, m := range machines {
		switch {
		case m.problem != "":
			fmt.Fprintf(&b, "%-*s  %-16s  %s\n", width, "—", clean(m.name), clean(m.problem))
		case len(m.data.Panes) == 0:
			fmt.Fprintf(&b, "%-*s  %-16s  no agent panes\n", width, "—", clean(m.name))
		}
	}
	if unknownCodex || unknownOther {
		b.WriteString("\n? 表示已检测到工具，但暂时无法判断状态（UNKNOWN）。\n")
		b.WriteString("若工具在安装前就已运行，先重启对应窗格里的工具，无需重启 tmux。\n")
		if unknownCodex {
			b.WriteString("Codex 请检查 /hooks 和窗格标题中的状态与线程 ID。\n")
		}
		if unknownOther {
			b.WriteString("Claude Code 或 Antigravity 请检查通知钩子是否已加载，再观察下一次操作。\n")
		}
	}
	return b.String()
}
