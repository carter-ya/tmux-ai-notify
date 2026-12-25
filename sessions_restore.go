package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// tmux-resurrect writes saved titles even on panes it leaves running. Keep
// a temporary copy of each live Codex title with its process identity.
type priorPane struct {
	pid          int
	owner, title string
}

func prepareRestore(ctx context.Context) error {
	count, err := tmux(ctx, "set-option", "-gu", "@tn_before_restore", ";", "display-message", "-p", "#{server_sessions}")
	if err != nil {
		return err
	}
	// During cold start there can be a live server but no current target.
	// Only an explicitly empty server can skip the pane census.
	baseline := "empty"
	if strings.TrimSpace(string(count)) != "0" {
		raw, err := tmux(ctx, "list-panes", "-a", "-F", "#{pane_id}\t#{pane_pid}\t#{b:pane_current_command}\t#{s/[\r\n\t]/ /:pane_title}")
		if err != nil {
			return err
		}
		var entries []string
		for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
			f := strings.SplitN(line, "\t", 4)
			if len(f) != 4 || !paneID.MatchString(f[0]) {
				return errorf("Invalid tmux pane ID")
			}
			entry := f[0]
			pid, err := strconv.Atoi(f[1])
			if err == nil && pid > 0 && f[2] == "codex" && len(f[3]) <= 256 && codexTitleID(f[3]) != "" && clean(f[3]) == f[3] {
				if owner := sessionOwner(pid, "codex"); owner != "" {
					entry += ":" + f[1] + ":" + owner + ":" + base64.RawStdEncoding.EncodeToString([]byte(f[3]))
				}
			}
			entries = append(entries, entry)
		}
		baseline = strings.Join(entries, " ")
	}
	token := strconv.FormatInt(time.Now().Unix(), 10) + " " + baseline
	_, err = tmux(ctx, "set-option", "-g", "@tn_before_restore", token)
	return err
}

func existingPanes(ctx context.Context) (map[string]priorPane, error) {
	raw, err := tmux(ctx, "show-options", "-gqv", "@tn_before_restore", ";", "set-option", "-gu", "@tn_before_restore")
	if err != nil {
		return nil, err
	}
	stamp, ids, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
	start, err := strconv.ParseInt(stamp, 10, 64)
	if age := time.Now().Unix() - start; err != nil || age < 0 || age > 300 || ids == "" {
		return nil, errorf("Missing or expired tmux-resurrect pre-restore hook. Skipping automatic restore.")
	}
	existing := map[string]priorPane{}
	if ids == "empty" {
		return existing, nil
	}
	for _, entry := range strings.Fields(ids) {
		id, rest, found := strings.Cut(entry, ":")
		if !paneID.MatchString(id) {
			return nil, errorf("Invalid tmux pane ID")
		}
		var prior priorPane
		if found {
			pidField, suffix, _ := strings.Cut(rest, ":")
			pid, pidErr := strconv.Atoi(pidField)
			owner, encoded, _ := strings.Cut(suffix, ":")
			text, err := base64.RawStdEncoding.DecodeString(encoded)
			title := string(text)
			if pidErr != nil || pid <= 0 || err != nil || owner == "" || len(title) > 256 || codexTitleID(title) == "" || clean(title) != title {
				return nil, errorf("Invalid tmux pane ID")
			}
			prior = priorPane{pid, owner, title}
		}
		existing[id] = prior
	}
	return existing, nil
}

// Repair a saved title on a still-running Codex pane. A different process
// or a fresh thread ID from the TUI wins. A non-Codex pane in the saved
// layout can also have erased the live thread ID entirely.
func (prior priorPane) restoreTitle(ctx context.Context, p sessionPane, snap sessionSnapshot) (string, error) {
	current := codexTitleID(p.title)
	original := codexTitleID(prior.title)
	if original == "" || current == original || sessionOwner(prior.pid, "codex") != prior.owner {
		return current, nil
	}
	if current != "" && !slices.ContainsFunc(snap.Panes, func(r sessionRecord) bool {
		return r.Session == p.Session && r.Window == p.Window && r.Agent == "codex" && strings.HasPrefix(r.ID, current)
	}) {
		return current, nil
	}
	// paneStatusTitle restricts the comparison to format-safe characters.
	guard := fmt.Sprintf("#{&&:#{==:#{pane_pid}:#{b:pane_current_command},%d:codex},#{==:%s,%s}}", prior.pid, paneStatusTitle, p.title)
	// select-pane expands tmux formats. Escape # before quoting for the
	// tmux command parser so the original title is always literal text.
	title := tmuxArg(strings.ReplaceAll(prior.title, "#", "##"))
	_, err := tmux(ctx, "if-shell", "-F", "-t", p.ID, guard, "select-pane -t "+p.ID+" -T "+title)
	return original, err
}

func (s sessionSources) resumeArgs(r sessionRecord) []string {
	if !threadID.MatchString(r.ID) || !s.enabled(r.Agent) {
		return nil
	}
	switch r.Agent {
	case "claude":
		args := []string{"claude", "--resume", r.ID}
		if s.claudeDir != "" {
			if !validSessionPath(s.claudeDir) {
				return nil
			}
			args = append([]string{"env", "CLAUDE_CONFIG_DIR=" + s.claudeDir}, args...)
		}
		return args
	case "agy":
		return []string{"agy", "--conversation", r.ID}
	case "codex":
		// Resolve from the current registry, never run a command from JSON.
		home := s.primary
		if r.Launcher != "codex" {
			if !validLauncher(r.Launcher) {
				return nil
			}
			home = s.launchers[r.Launcher]
		}
		if !validSessionPath(home) || home != r.Home || s.launcher(home) != r.Launcher {
			return nil
		}
		return []string{"env", "CODEX_HOME=" + home, r.Launcher, "-c", `tui.terminal_title=["spinner","status","thread-id"]`, "resume", r.ID}
	}
	return nil
}

func resumeShell(cmd string) bool {
	switch strings.TrimPrefix(cmd, "-") {
	case "bash", "zsh":
		return true
	}
	return false
}

// Only recreate ordinary interactive shells. A foreground Bash or Zsh
// process alone can also be a script waiting for input via read.
func shellArgs(cmd, defaultShell, start string) []string {
	args := []string{defaultShell, "-l", "-i"}
	if start != "" {
		args = strings.Fields(strings.Trim(start, `"`))
	}
	if len(args) == 0 || !resumeShell(cmd) || filepath.Base(args[0]) != strings.TrimPrefix(cmd, "-") {
		return nil
	}
	if args[0] != cmd && !validSessionPath(args[0]) {
		return nil
	}
	interactive := false
	for _, flag := range args[1:] {
		switch flag {
		case "-i", "-li", "-il":
			interactive = true
		case "--norc", "--noprofile", "-l", "-f":
		default:
			return nil
		}
	}
	if !interactive {
		args = append(args, "-i")
	}
	return args
}

// if-shell parses one tmux command string. Pass paths and CLI arguments
// as separate, quoted argv elements, never as part of the shell program.
func tmuxArg(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
}

// Never type into a shell or send Enter. Even an interactive shell can
// contain unfinished input. Only replace a plain shell created by this
// restore. For manual restores, move the untouched shell to its own window.
func queueResume(ctx context.Context, p sessionPane, args []string, auto, dry bool) (bool, string, error) {
	raw, err := tmux(ctx, "display-message", "-t", p.ID, "-p", "#{session_id}\t#{pane_pid}\t#{default-shell}\t#{@tn_resume_until}\t#{pane_start_command}")
	if err != nil {
		return false, "", err
	}
	f := strings.SplitN(strings.TrimSuffix(string(raw), "\n"), "\t", 5)
	if len(f) != 5 {
		return false, "", nil
	}
	start := f[4]
	// tmux remembers the launch command after our shell execs the prompt.
	// A subsequent manual restore may reuse just its original shell flags.
	if !auto && f[3] != "" && strings.Contains(start, "builtin cd -- ") {
		start, _, _ = strings.Cut(start, " -c ")
	}
	shell := shellArgs(p.cmd, f[2], start)
	pid, err := strconv.Atoi(f[1])
	if len(shell) == 0 || err != nil || pid <= 0 {
		return false, "", nil
	}
	// A foreground subshell can be running a script even if the pane
	// was originally launched with an ordinary interactive shell.
	if group, _, _ := foregroundProcess(pid); group != pid {
		return false, "", nil
	}
	now := time.Now().Unix()
	guard := fmt.Sprintf("#{&&:#{==:#{pane_pid}:#{pane_current_command},%d:%s},#{&&:#{==:#{pane_in_mode}#{pane_dead}#{synchronize-panes},000},#{<:#{?@tn_resume_until,#{@tn_resume_until},0},%d}}}", pid, p.cmd, now)
	action := "display-message -p ready"
	if !dry {
		// Use a fresh interactive shell for its PATH and return to the
		// prompt after the agent exits. Startup files may have changed cwd.
		program := `builtin cd -- "$1" && shift && command "$@"; exec "$0" ` + strings.Join(shell[1:], " ")
		argv := append(shell, "-c", program, shell[0], p.dir)
		argv = append(argv, args...)
		for i := range argv {
			argv[i] = tmuxArg(argv[i])
		}
		// -c accepts a tmux format, even inside single quotes.
		cwd := tmuxArg(strings.ReplaceAll(p.dir, "#", "##"))
		launch := "-c " + cwd + " " + strings.Join(argv, " ")
		lock := fmt.Sprintf("set-option -p -t %s @tn_resume_until %d", p.ID, now+30)
		if auto {
			action = "respawn-pane -k -t " + p.ID + " " + launch + " ; " + lock + " ; " + action
		} else {
			action = lock + " ; new-window -dP -F '#{pane_id} #{window_index}' -n original-shell -t " + tmuxArg(f[0]+":") + " " + launch
		}
	}
	raw, err = tmux(ctx, "if-shell", "-F", "-t", p.ID, guard, action)
	if err != nil || len(raw) == 0 {
		return false, "", err
	}
	if dry || auto {
		return strings.TrimSpace(string(raw)) == "ready", "", nil
	}
	newPane, window, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
	if !paneID.MatchString(newPane) {
		return false, "", errorf("Invalid tmux pane ID")
	}
	_, err = tmux(ctx, "set-option", "-p", "-t", newPane, "@tn_resume_until", strconv.FormatInt(now+30, 10),
		";", "swap-pane", "-dZ", "-s", newPane, "-t", p.ID)
	return err == nil, window, err
}

// A nil baseline is a manual restore. An empty but non-nil baseline
// means the pre-restore hook confirmed there were no existing sessions.
func (s sessionSources) restore(ctx context.Context, out io.Writer, snap sessionSnapshot, existing map[string]priorPane, dry bool) error {
	auto := existing != nil
	panes, err := sessionPanes(ctx)
	if err != nil {
		return err
	}
	type location struct{ session, window string }
	live := map[location]sessionPane{}
	active := map[string]bool{}
	var prefixes []string
	for _, p := range panes {
		live[location{p.Session, p.Window}] = p
		if p.Agent == "codex" {
			prefix, err := existing[p.ID].restoreTitle(ctx, p, snap)
			if err != nil {
				return err
			}
			if prefix != "" {
				prefixes = append(prefixes, prefix)
			}
		} else if p.Agent != "" && p.identity != "" {
			active[p.identity] = true
		}
	}
	for _, r := range snap.Panes {
		p, ok := live[location{r.Session, r.Window}]
		_, old := existing[p.ID]
		key := r.Agent + ":" + r.ID
		label := r.Session + ":" + r.Window + "  " + r.Agent
		args := s.resumeArgs(r)
		switch {
		case active[key] || r.Agent == "codex" && slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(r.ID, prefix) }):
			fmt.Fprintln(out, label, tr("Already open"))
		case !ok || old || p.inMode || !resumeShell(p.cmd) || p.dir != r.Dir:
			fmt.Fprintln(out, label, tr("Skipped, no matching free shell"))
		case len(args) == 0:
			fmt.Fprintln(out, label, tr("Skipped, agent or launcher configuration changed"))
		default:
			if dir, e := os.Stat(r.Dir); e != nil || !dir.IsDir() {
				fmt.Fprintln(out, label, tr("Skipped, working directory unavailable"))
				continue
			}
			// A second copy of this ID must not bypass a pending launch.
			active[key] = true
			ready, window, e := queueResume(ctx, p, args, auto, dry)
			if e != nil {
				return e
			}
			if !ready {
				fmt.Fprintln(out, label, tr("Skipped, pane busy or already restoring"))
			} else if dry {
				fmt.Fprintln(out, label, tr("Would resume"))
			} else if !auto {
				fmt.Fprint(out, label+" ")
				fmt.Fprintf(out, tr("Resumed in target pane. Original shell kept in window %s.\n"), window)
			} else {
				fmt.Fprintln(out, label, tr("Resume command sent"))
			}
		}
	}
	return nil
}
