package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rivo/uniseg"
)

// Inspect the installed commands, not the user's trust decisions or hook payloads.
func missingCodexHooks(path, exe string) []string {
	c, err := readChange(path)
	if err != nil {
		return events["codex"]
	}
	obj, err := jsonObject(c.old)
	if err != nil {
		return events["codex"]
	}
	group, _ := obj["hooks"].(map[string]any)
	var missing []string
	for _, event := range events["codex"] {
		items, _ := group[event].([]any)
		if !containsCommand(items, hookCommand("codex", exe)) {
			missing = append(missing, event)
		}
	}
	return missing
}

func doctor(ctx context.Context, out io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	paths := configPaths(home)
	m, _, err := loadInstallation(home, paths, false)
	if err != nil {
		return err
	}
	stream := setupStream(out)
	format := paneFormat
	width := 0
	if stream.terminal {
		// Keep project metadata out of redirected diagnostics. Never print the
		// pane title, which can contain a prompt instead of a status.
		format = "#{s/[\r\n\t]/ /:window_name}\t#{b;s/[\r\n\t]/ /:pane_current_path}\t" + format
		width = stdoutStyle().width
	}
	raw, paneErr := localPaneData(ctx, "", format)
	if paneErr == nil {
		diagnoseTitles(stream, string(raw), width)
		fmt.Fprintln(out)
	}
	fmt.Fprintln(out, stream.paint("1", tr("Codex configuration")))
	shortPath := func(path string) string {
		if rel, ok := strings.CutPrefix(path, home+"/"); ok {
			return clean("~/" + rel)
		}
		return clean(path)
	}
	if !slices.Contains(m.Agents, "codex") {
		fmt.Fprintln(out, tr("Codex integration is not installed."))
	} else {
		startup := codexStartupFiles(ctx, paths)
		for _, name := range append([]string{"codex"}, launcherNames(m.Launchers)...) {
			fmt.Fprintln(out, name)
			if _, err := exec.LookPath(name); err != nil {
				fmt.Fprintln(out, tr("  ! Command missing from PATH"))
			}
			if len(startup) == 0 {
				fmt.Fprintln(out, tr("  ! Automatic aliases require Bash or Zsh"))
			}
			for _, kind := range startup {
				c, err := readChange(paths[kind])
				if err != nil || !bytes.Contains(c.old, []byte(launcherBlock(kind, name))) {
					fmt.Fprintf(out, tr("  ! Alias block missing or modified in %s\n"), shortPath(paths[kind]))
				} else {
					fmt.Fprintf(out, tr("  ✓ Alias block in %s\n"), shortPath(paths[kind]))
				}
			}
		}
		for _, key := range append([]string{"codex"}, extraHookKeys(m.Launchers, paths)...) {
			if missing := missingCodexHooks(paths[key], paths["binary"]); len(missing) != 0 {
				fmt.Fprintf(out, tr("! Missing or unreadable hooks in %s (%s)\n"), shortPath(paths[key]), strings.Join(missing, ", "))
			} else {
				fmt.Fprintf(out, tr("✓ All Codex hook commands present in %s\n"), shortPath(paths[key]))
			}
		}
	}
	fmt.Fprintln(out, tr("Check aliases with type in a new tmux pane and verify trust in /hooks."))
	return paneErr
}

func titleIssue(title string) string {
	status, thread, _ := strings.Cut(title, " | ")
	badState := codexState(status) == "unknown"
	badID := !titleID.MatchString(thread)
	switch {
	case badState && badID:
		return tr("No status or thread ID")
	case badState:
		return tr("Unrecognized status")
	case badID:
		return tr("Missing thread ID")
	}
	return ""
}

// A client on the target server may have a different working directory.
// Keep '..' components intact in case the path traverses a symlink.
func socketArgument(socket string) string {
	if !filepath.IsAbs(socket) {
		if wd, err := os.Getwd(); err == nil {
			socket = wd + "/" + socket
		}
	}
	if clean(socket) == socket {
		return "'" + strings.ReplaceAll(socket, "'", "'\\''") + "'"
	}
	// Bash and Zsh both accept ANSI-C quoting. Never emit control bytes.
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(socket); i++ {
		fmt.Fprintf(&b, "\\x%02x", socket[i])
	}
	b.WriteByte('\'')
	return b.String()
}

func diagnoseTitles(out setupOutput, raw string, width int) {
	type row struct {
		location, id, state, issue, label string
	}
	var problems, healthy []row
	seen := make(map[string]bool)
	locationHead, stateHead, checkHead := tr("Session:Win.Pane"), tr("State"), tr("Title check")
	cells := uniseg.StringWidth
	locWidth, idWidth, stateWidth, checkWidth := cells(locationHead), 2, cells(stateHead), cells(checkHead)
	for _, line := range strings.Split(raw, "\n") {
		var window, project string
		if out.terminal {
			window, line, _ = strings.Cut(line, "\t")
			project, line, _ = strings.Cut(line, "\t")
		}
		p, title := parsePane(line)
		if p.Agent != "codex" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		r := row{
			location: clean(p.Session + ":" + p.Window), id: p.ID,
			state: strings.ToUpper(p.State), issue: titleIssue(title),
			label: (&codexTitles{}).paneTitle("codex", window, "", project),
		}
		locWidth, idWidth = max(locWidth, cells(r.location)), max(idWidth, len(r.id))
		stateWidth, checkWidth = max(stateWidth, cells(r.state)), max(checkWidth, cells(r.issue))
		if r.issue != "" {
			problems = append(problems, r)
		} else {
			healthy = append(healthy, r)
		}
	}

	count := len(problems) + len(healthy)
	if count == 0 {
		fmt.Fprintln(out, tr("No foreground Codex panes found."))
		return
	}
	fmt.Fprintln(out, out.paint("1", fmt.Sprintf(tr("Codex panes %d  ·  Title issues %d"), count, len(problems))))
	columns := func(location, id, state string) string {
		return padCells(location, locWidth) + "  " + padCells(id, idWidth) + "  " + padCells(state, stateWidth)
	}
	header := "   " + columns(locationHead, "ID", stateHead)
	labelHead := tr("Window · Project")
	labelWidth := width - cells(header) - checkWidth - 4
	stacked := width > 0 && labelWidth < cells(labelHead)
	compact := width > 0 && width < cells(header)+2+checkWidth
	if out.terminal && !stacked {
		checkHead = padCells(checkHead, checkWidth) + "  " + labelHead
	}
	if !compact {
		header += "  " + checkHead
	}
	fmt.Fprintln(out, out.paint("2", header))
	for _, r := range append(problems, healthy...) {
		mark, check := out.paint("32", "✓"), tr("OK")
		if r.issue != "" {
			mark, check = out.paint("1;33", "!"), r.issue
		}
		line := mark + "  " + columns(r.location, r.id, r.state)
		if compact {
			line = strings.TrimRight(line, " ") + "\n   " + tr("Title check") + "  " + check
		} else {
			line += "  " + check
		}
		if r.label != "" {
			if stacked {
				line += "\n   " + clipTitle(r.label, width-3)
			} else {
				line += strings.Repeat(" ", checkWidth-cells(check)+2) + clipTitle(r.label, labelWidth)
			}
		}
		fmt.Fprintln(out, line)
	}
	if len(problems) != 0 {
		fmt.Fprintln(out)
		if socket := os.Getenv("TMUX_NOTIFY_SOCKET"); socket != "" {
			fmt.Fprintf(out, tr("From a client on the checked tmux server, jump to %s with  tmux -S %s switch-client -t %s\n"), problems[0].location, socketArgument(socket), problems[0].id)
		} else {
			fmt.Fprintf(out, tr("Jump to %s from tmux with  tmux switch-client -t %s\n"), problems[0].location, problems[0].id)
		}
		fmt.Fprintln(out, tr("Start the launcher in a new pane. If the title still fails, check that it forwards -c tui.terminal_title."))
	}
}
