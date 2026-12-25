package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/rivo/uniseg"
)

// A redirected report keeps the original columns and excludes local metadata.
// NO_COLOR only affects styling in a terminal.
type reportStyle struct {
	terminal, color bool
	width           int
}

// Overwrite in place. Clearing the whole screen before painting each refresh
// can expose a blank frame, particularly on a slow terminal connection.
func watchFrame(report string) string {
	report = strings.TrimSuffix(report, "\n")
	return "\033[H" + strings.ReplaceAll(report, "\n", "\033[K\r\n") + "\033[J"
}

// Pad by terminal cells rather than bytes or rune count (e.g. Chinese sessions).
func padCells(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-uniseg.StringWidth(s)))
}

func clipTitle(s string, width int) string {
	if width <= 0 || uniseg.StringWidth(s) <= width {
		return s
	}
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		width -= g.Width()
		if width < 1 {
			start, _ := g.Positions()
			return s[:start] + "…"
		}
	}
	return s
}

func table(machines []machine, style reportStyle) string {
	var b strings.Builder
	var unknownCodex, unknownOther bool
	prefix := "AI"
	if style.terminal {
		prefix = statusPrefix
	}
	fmt.Fprintf(&b, "%s\n\n", textSummary(prefix, machines))
	stateWidth, hostWidth, paneWidth := 8, 16, 5
	locationHeader := "SESSION:WINDOW.PANE"
	locationWidth := 0
	if style.terminal {
		stateWidth, hostWidth, paneWidth = 9, 0, 4
		locationHeader = "SESSION:WIN.PANE"
		locationWidth = len(locationHeader)
		for _, m := range machines {
			if len(machines) > 1 {
				hostWidth = max(hostWidth, len("HOST"), uniseg.StringWidth(clean(m.name)))
			}
			for _, p := range m.data.Panes {
				locationWidth = max(locationWidth, uniseg.StringWidth(clean(p.Session+":"+p.Window)))
				paneWidth = max(paneWidth, len(p.ID))
			}
		}
	}
	host := func(name string) string {
		if hostWidth == 0 {
			return ""
		}
		if !style.terminal {
			return fmt.Sprintf("%-16s  ", clean(name))
		}
		return padCells(clean(name), hostWidth) + "  "
	}
	header := fmt.Sprintf("%-*s  %s%-7s  %-*s  ", stateWidth, "STATE", host("HOST"), "AGENT", paneWidth, "PANE")
	titleHeader := tr("Window · Title / Project")
	// Put the title on a continuation line when the last column won't fit.
	titleWidth := style.width - uniseg.StringWidth(header) - locationWidth - 2
	stacked := style.width > 0 && titleWidth < uniseg.StringWidth(titleHeader) ||
		style.width == 0 && locationWidth > 80
	b.WriteString(header)
	if style.terminal && !stacked {
		b.WriteString(padCells(locationHeader, locationWidth) + "  " + titleHeader)
	} else {
		b.WriteString(locationHeader)
	}
	b.WriteByte('\n')
	frame := int(time.Now().UnixMilli() / 120 % int64(len(spinner)))
	for _, state := range states {
		label := fmt.Sprintf("%-8s", strings.ToUpper(state))
		if style.terminal {
			label = fmt.Sprintf("%s %-7s", stateIcon(state, frame, style.color), strings.ToUpper(state))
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
				fmt.Fprintf(&b, "%s  %s%-7s  %-*s  ", label, host(m.name), p.Agent, paneWidth, p.ID)
				location := clean(p.Session + ":" + p.Window)
				title := m.titles[p.ID]
				switch {
				case !style.terminal || title == "":
					b.WriteString(location)
				case stacked:
					b.WriteString(location + "\n  " + clipTitle(title, style.width-2))
				default:
					b.WriteString(padCells(location, locationWidth) + "  " + clipTitle(title, titleWidth))
				}
				b.WriteByte('\n')
			}
		}
	}
	for _, m := range machines {
		problem := m.problem
		if problem == "connecting" {
			problem = tr("connecting")
		}
		if problem == "" && len(m.data.Panes) == 0 {
			problem = tr("no agent panes")
			if style.terminal {
				problem = tr("No active AI agents")
			}
		}
		if problem != "" {
			fmt.Fprintf(&b, "%-*s  %s%s\n", stateWidth, "—", host(m.name), clean(problem))
		}
	}
	if unknownCodex || unknownOther {
		b.WriteString(tr("\n? means the agent was detected but its state is UNKNOWN.\n"))
		b.WriteString(tr("If the agent was running before installation, restart it in its pane. You can leave tmux running.\n"))
		if unknownCodex {
			b.WriteString(tr("For Codex, run tmux-ai-notify doctor to check titles and hook files, then verify trust in /hooks.\n"))
		}
		if unknownOther {
			b.WriteString(tr("For Claude Code or Antigravity, check that the hooks are loaded and try another action.\n"))
		}
	}
	return b.String()
}
