package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var paneID = regexp.MustCompile(`^%[0-9]+$`)

type Pane struct {
	Session string `json:"session"`
	Window  string `json:"window"`
	ID      string `json:"pane"`
	Agent   string `json:"agent"`
	State   string `json:"state"`
}

type Snapshot struct {
	Panes []Pane `json:"panes"`
}

func tmux(ctx context.Context, args ...string) ([]byte, error) {
	if socket := os.Getenv("TMUX_NOTIFY_SOCKET"); socket != "" {
		args = append([]string{"-S", socket}, args...)
	}
	cmd := exec.CommandContext(ctx, "tmux", args...)
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

func parsePanes(raw string) []Pane {
	panes := []Pane{}
	seen := make(map[string]bool)
	for _, line := range strings.Split(raw, "\n") {
		f := strings.SplitN(line, "\t", 7)
		if len(f) != 7 || !paneID.MatchString(f[0]) || f[1] != "0" || seen[f[0]] {
			continue
		}
		p := Pane{ID: f[0], Window: f[4], Session: f[5]}
		cmd := strings.TrimPrefix(filepath.Base(f[2]), "-")
		if cmd == "codex" {
			p.Agent, p.State = "codex", codexState(f[6])
			seen[p.ID] = true
			panes = append(panes, p)
			continue
		}
		agent, value, _ := strings.Cut(f[3], ":")
		state, command, _ := strings.Cut(value, ":")
		// Also verify the recorded identity when reading options created by
		// older hooks, which could claim an unrelated foreground program.
		if agent != "codex" && events[agent] != nil && validState(state) && command == f[2] &&
			(cmd == agent || versionName.MatchString(cmd) && cmd == nativeVersion(agent)) {
			p.Agent, p.State = agent, state
		}
		if events[cmd] != nil && p.Agent != cmd {
			p.Agent, p.State = cmd, "unknown"
		}
		if p.Agent != "" {
			seen[p.ID] = true
			panes = append(panes, p)
		}
	}
	return panes
}

func local(ctx context.Context) (Snapshot, error) {
	return localSession(ctx, "")
}

func localSession(ctx context.Context, session string) (Snapshot, error) {
	format := "#{pane_id}\t#{pane_dead}\t#{pane_current_command}\t#{" + paneOption + "}\t#{window_index}.#{pane_index}\t#{session_name}\t#{s/[^a-zA-Z0-9 .|…-]/ /:pane_title}"
	args := []string{"list-panes", "-F", format}
	if session == "" {
		args = append(args, "-a")
	} else {
		args = append(args, "-s", "-t", session)
	}
	raw, err := tmux(ctx, args...)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			msg := strings.TrimSpace(string(exit.Stderr))
			if strings.Contains(msg, "no server running") || strings.Contains(msg, "no sessions") ||
				(strings.Contains(msg, "error connecting to") && strings.Contains(msg, "No such file or directory")) {
				return Snapshot{Panes: []Pane{}}, nil
			}
			return Snapshot{}, fmt.Errorf("tmux: %s", msg)
		}
		return Snapshot{}, err
	}
	panes := parsePanes(string(raw))
	if home, err := os.UserHomeDir(); err == nil {
		if b, err := os.ReadFile(filepath.Join(shareDir(home), "agents")); err == nil {
			active := strings.Split(strings.TrimSpace(string(b)), ",")
			panes = slices.DeleteFunc(panes, func(p Pane) bool { return !slices.Contains(active, p.Agent) })
		}
	}
	return Snapshot{Panes: panes}, nil
}
