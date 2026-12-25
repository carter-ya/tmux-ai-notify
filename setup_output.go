package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/term"
)

var agentLabels = map[string]string{
	"codex": "Codex CLI", "claude": "Claude Code", "agy": "Antigravity (agy)",
}

func agentList(agents []string) string {
	names := make([]string, 0, len(agents))
	for _, agent := range agents {
		names = append(names, agentLabels[agent])
	}
	return strings.Join(names, tr(", "))
}

// curl | sh uses stdin for the script. Style each output stream independently.
type setupOutput struct {
	io.Writer
	terminal, styled bool
	plugins          sessionInfo
	sessionOrderPath string
}

func setupStream(w io.Writer) setupOutput {
	f, ok := w.(*os.File)
	tty := ok && term.IsTerminal(int(f.Fd()))
	return setupOutput{Writer: w, terminal: tty, styled: tty && os.Getenv("TERM") != "dumb" && os.Getenv("NO_COLOR") == ""}
}

func (out setupOutput) paint(code, text string) string {
	if !out.styled {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func (out setupOutput) heading(icon, title string) {
	if out.styled {
		fmt.Fprintln(out, "\n"+out.paint("1;36", icon+" "+title))
	}
}

func (out setupOutput) row(label, value string) {
	if out.styled {
		width := 10
		if language() == "en" {
			width = 13
		}
		label = "  " + out.paint("1", padCells(label, width))
		value = strings.ReplaceAll(value, "\n", "\n"+strings.Repeat(" ", width+4))
	}
	fmt.Fprintf(out, "%s  %s\n", label, value)
}

func (out setupOutput) preview(home string, changes []change) {
	labels := map[string]string{
		"binary": tr("program"), "snippet": tr("status bar configuration"), "agents": tr("agent list"),
		"language": tr("language preference"),
		"tmux":     tr("tmux configuration"), "title": tr("Codex title settings"), "state": tr("install record and backups"),
	}
	out.heading("📋", tr("Preview"))
	fmt.Fprintln(out, tr("These changes are a preview. No files will be modified."))
	count := 0
	for _, c := range changes {
		if same(c.old, c.next) {
			continue
		}
		action := tr("Update")
		if c.old == nil {
			action = tr("Create")
		} else if c.next == nil {
			action = tr("Delete")
		}
		label := labels[c.kind]
		if slices.Contains(codexShellFiles, c.kind) {
			label = tr("tmux-only Codex alias")
		}
		if agent, ok := agentLabels[strings.SplitN(c.kind, ":", 2)[0]]; ok {
			label = agent + tr(" notification settings")
		}
		path := c.path
		if rel, ok := strings.CutPrefix(path, filepath.Clean(home)+"/"); ok {
			path = "~/" + rel
		}
		fmt.Fprintf(out, "  %s %s  %s\n", out.paint("36", action), label, clean(path))
		count++
	}
	if count == 0 {
		fmt.Fprintln(out, tr("No files need to change."))
	}
}

// Use fictional data, never a live task title or terminal control sequence.
func exampleSnapshot() Snapshot {
	return Snapshot{Panes: []Pane{
		{State: "wait"}, {State: "run"}, {State: "run"}, {State: "done"}, {State: "idle"},
	}}
}

func tabExample(mode string) string {
	counts := tabSummary([]machine{{data: exampleSnapshot()}}, 0) + " dev01"
	switch mode {
	case "emoji":
		return "🔴 " + counts
	case "auto", "title":
		return counts
	case "dot":
		return tr("A red dot on the iTerm2 tab means a task needs your attention.")
	case "color":
		return tr("The iTerm2 tab turns red when a task needs your attention.")
	default:
		return tr("With colored dots enabled, 🟢 ✓1 dev01 means one task finished.")
	}
}

func notificationExample(m manifest) string {
	if m.Desktop == "" {
		return tr("Enable notifications to see “🟢 Task complete” when a task finishes.")
	}
	agent := ""
	if len(m.Agents) > 0 {
		agent = desktopAgents[m.Agents[0]] + " · "
	}
	label := desktopLabels["wait"]
	if len(m.Agents) > 0 && m.Agents[0] == "agy" {
		// agy reports explicit questions, not generic permission prompts.
		label = desktopLabels["done"]
	}
	sample := label.icon + " " + agent + tr(label.text) + tr("\nOrders")
	if m.Desktop == "title" {
		sample += tr(" · Check payment API")
	}
	return sample + "  🖥 dev01"
}

func (out setupOutput) example(text string) {
	out.row("", out.paint("36", tr("Example"))+"  "+strings.ReplaceAll(text, "\n", "\n      "))
}

func (out setupOutput) features(m manifest, info mouseInfo, preview bool) {
	desktop := map[string]string{"": tr("Off"), "on": tr("Project name"), "title": tr("Project name and task title")}
	if preview {
		out.heading("🔧", tr("Planned settings"))
	} else {
		out.heading("🔧", tr("Current settings"))
		out.row(tr("Agents"), agentList(m.Agents))
	}
	if out.styled && info.version != "" {
		out.row(tr("tmux"), info.version)
	}
	out.row(tr("Tab status"), tr(tabLabels[m.Tab]))
	if out.styled {
		out.example(tabExample(m.Tab))
	}
	out.row(tr("Notifications"), desktop[m.Desktop])
	if out.styled {
		out.example(notificationExample(m))
		if m.Desktop != "" && !preview {
			out.row("", out.paint("33", tr("Allow iTerm2 or Warp to send desktop notifications.")))
		}
	}
	out.row(tr("Session restore"), out.plugins.notice(m.Sessions, preview, out.sessionOrderPath))
	if !out.styled {
		fmt.Fprintln(out, info.notice(m.Mouse, preview))
		return
	}
	details := info.clickDetails(m.Mouse, preview)
	if info.version == "" {
		details = info.notice(m.Mouse, preview)
	}
	out.row(tr("Status click"), strings.ReplaceAll(details, "\n  ", "\n"))
	summary := out.paint("1;36", statusSummary(exampleSnapshot(), 0, false))
	switch {
	case !info.supported || info.statusOff:
		out.example(tr("Press prefix + N → choose a pane → press Enter to jump"))
	case info.live && info.enabled && info.linked && !preview:
		out.example(fmt.Sprintf(tr("Click %s → choose a pane → press Enter to jump"), summary))
	default:
		out.example(fmt.Sprintf(tr("Once enabled, click %s to open the panel."), summary))
	}
}

func (out setupOutput) installResult(m manifest, selected []string, previous string, installed, changed bool, info mouseInfo) {
	var result string
	switch {
	case !installed:
		result = fmt.Sprintf(tr("Installed tmux-ai-notify %s"), appVersion)
	case !changed:
		result = fmt.Sprintf(tr("tmux-ai-notify %s is already installed. No changes needed."), appVersion)
	case previous != "" && previous != appVersion:
		result = fmt.Sprintf(tr("Updated tmux-ai-notify to %s (previously %s)"), appVersion, clean(previous))
	default:
		result = fmt.Sprintf(tr("Updated tmux-ai-notify %s"), appVersion)
	}
	if out.styled {
		result = out.paint("1;32", "✅ "+result)
	}
	fmt.Fprintln(out, "\n"+result)
	out.features(m, info, false)
	indent := ""
	if out.styled {
		indent = "  "
	}
	if m.Desktop != "" && !out.styled {
		fmt.Fprintln(out, tr("Allow iTerm2 or Warp to send desktop notifications."))
	}
	if changed && len(selected) > 0 {
		if out.styled {
			out.heading("👉", tr("Next steps"))
		} else {
			fmt.Fprintln(out)
		}
		// For Codex alone the new-pane instruction already covers restart.
		if !out.styled || len(selected) != 1 || selected[0] != "codex" {
			if slices.Equal(m.Agents, selected) {
				fmt.Fprintln(out, indent+tr("Restart the agents listed above in tmux."))
			} else {
				fmt.Fprintf(out, tr("%sRestart %s in tmux.\n"), indent, agentList(selected))
			}
		}
		if slices.Contains(selected, "codex") {
			fmt.Fprintf(out, tr("%sRun %s in a new tmux pane.\n"), indent, out.paint("1;33", "codex"))
			fmt.Fprintf(out, tr("%sIn Codex, type %s to review and trust the tmux-ai-notify commands.\n"), indent, out.paint("1;33", "/hooks"))
		}
	}
	if out.styled {
		out.heading("⌨️", tr("Common actions"))
		out.row(tr("Open panel"), out.paint("36", tr("Prefix + N")))
	} else {
		fmt.Fprintln(out, tr("\nPress prefix + N in tmux to open the panel."))
	}
	out.row(tr("Settings"), out.paint("36", "~/.local/bin/tmux-ai-notify install"))
	out.row(tr("View status"), out.paint("36", "~/.local/bin/tmux-ai-notify list"))
	if out.terminal {
		return
	}
	fmt.Fprintln(out, tr("\nUninstall from any directory without the source code"))
	fmt.Fprintln(out, "  curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --uninstall")
	if os.Getenv("TMUX_NOTIFY_INSTALL_SOURCE") == "local" {
		fmt.Fprintln(out, tr("You can also run ./uninstall.sh from the directory containing install.sh."))
	}
}
