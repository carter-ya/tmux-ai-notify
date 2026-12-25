package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/rivo/uniseg"
	"golang.org/x/term"
)

// Keep edits in memory until Enter. A settings-only edit need not touch
// any existing agent's hooks, even when its CLI is no longer on PATH.
type installMenu struct {
	tab, desktop, lastTab     string
	language                  string
	mouse, preview, confirmed bool
	offerMouse, legacyMouse   bool
	sessions                  bool
	plugins                   sessionInfo
}

var tabLabels = map[string]string{
	"emoji": "Dots and counts", "auto": "Auto", "title": "Counts only",
	"dot": "iTerm2 dot", "color": "iTerm2 tab color", "off": "Off",
}

type installRow struct {
	key, label, hint string
	checked          bool
}

func (m *installMenu) rows(options []string, checked []bool) []installRow {
	var rows []installRow
	for i, name := range options {
		rows = append(rows, installRow{name, agentLabels[name], tr("Only selected agents will get new hooks."), checked[i]})
	}
	if m == nil {
		return rows
	}
	titleHint := tr("Lock screen may show titles")
	if m.desktop == "" {
		titleHint = tr("Lock screen may show titles\nAlso enables notifications.")
	}
	rows = append(rows,
		installRow{"desktop", tr("Notifications"), tr("Get iTerm2 or Warp alerts for input requests, errors and completions."), m.desktop != ""},
		installRow{"title", tr("  Include task titles"), titleHint, m.desktop == "title"},
		installRow{"tab", tr("Tabs · ") + tr(tabLabels[m.tab]), tr("Use ←/→ to change tab style"), m.tab != "off"},
	)
	if m.offerMouse {
		hint := tr("Global mouse mode affects\nscrolling and selection.")
		if m.legacyMouse {
			hint = tr("Global mouse affects scroll\nand selection. Default key\nnotes cannot be restored.")
		}
		rows = append(rows, installRow{"mouse", tr("Click status for panel"), hint, m.mouse})
	}
	return append(rows, installRow{"sessions", tr("Session restore"), m.plugins.hint(), m.sessions})
}

func (m *installMenu) toggle(key string, step int) {
	switch key {
	case "desktop":
		if m.desktop == "" {
			m.desktop = "on"
		} else {
			m.desktop = ""
		}
	case "title":
		if m.desktop == "title" {
			m.desktop = "on"
		} else {
			m.desktop = "title"
		}
	case "mouse":
		m.mouse = !m.mouse
	case "sessions":
		m.sessions = !m.sessions
	case "tab":
		if step != 0 {
			styles := []string{"emoji", "title", "auto", "dot", "color"}
			i := slices.Index(styles, m.tab)
			if i < 0 && step < 0 {
				i = 0
			}
			m.tab = styles[(i+step+len(styles))%len(styles)]
		} else if m.tab == "off" {
			m.tab = m.lastTab
			if m.tab == "" {
				m.tab = defaultTabMode
			}
		} else {
			m.lastTab, m.tab = m.tab, "off"
		}
	}
}

func (m *installMenu) example(key string) string {
	switch key {
	case "sessions":
		if !m.plugins.loaded || m.plugins.conflict {
			return tr("After a restart, resume an AI chat in its original pane.")
		}
		return m.plugins.shortcuts()
	case "tab":
		return tabExample(m.tab)
	case "desktop", "title":
		return notificationExample(manifest{Desktop: m.desktop})
	default:
		return statusSummary(exampleSnapshot(), 0, false)
	}
}

// Redraw only inside the alternate screen. Keep the selected row and the
// confirmation keys visible even in a short split pane.
func (m *installMenu) render(fd int, installed []string, rows []installRow, cursor int, hint string) string {
	width, height, _ := term.GetSize(fd)
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	return m.renderSize(width, height, installed, rows, cursor, hint)
}

func (m *installMenu) renderSize(width, height int, installed []string, rows []installRow, cursor int, hint string) string {
	var lines []string
	action := tr("install")
	if len(installed) > 0 {
		action = tr("save")
	}
	if m != nil && m.preview {
		action = tr("preview")
	}
	title := tr("  tmux-ai-notify   Setup")
	if m != nil {
		target := "L 中文"
		if language() == "zh" {
			target = "L English"
		}
		if uniseg.StringWidth(title)+2+uniseg.StringWidth(target) >= width {
			title = "  tmux-ai-notify"
		}
		title += "  " + target
	}
	lines = append(lines, title)
	if len(installed) > 0 {
		lines = append(lines, tr("  Keeping  ")+agentList(installed))
	}
	// Reserve the warning and key hints first, even in a 30x8 split.
	if hint == "" {
		hint = rows[cursor].hint
	}
	var footer []string
	for _, line := range strings.Split(hint, "\n") {
		footer = append(footer, "  "+line)
	}
	if width >= 52 {
		footer = append(footer, tr("  ↑/↓ move  Space toggle  Enter ")+action+tr("  Esc cancel"))
	} else {
		footer = append(footer, tr("  ↑↓ move   Space toggle"), "  Enter "+action+tr("  Esc cancel"))
	}
	space := height - len(lines) - len(footer)
	roomy := space >= len(rows)+6
	if roomy {
		lines = append(lines, tr("  Includes tmux status and the panel (prefix + N)"), "")
	}
	limit := max(1, space)
	start := max(0, cursor-limit+1)
	for i := start; i < min(len(rows), start+limit); i++ {
		r := rows[i]
		if roomy && i == 0 && r.key != "desktop" {
			lines = append(lines, tr("  Agents   A select all / clear"))
		}
		if roomy && r.key == "desktop" {
			if i != 0 {
				lines = append(lines, "")
			}
			lines = append(lines, tr("  Alerts and controls"))
		}
		pointer, box := " ", "[ ]"
		if i == cursor {
			pointer = ">"
		}
		if r.checked {
			box = "[x]"
		}
		line := fmt.Sprintf("%s %s %s", pointer, box, r.label)
		if width >= 72 && m != nil {
			description := map[string]string{
				"desktop":  tr("Input, error or completion"),
				"title":    tr("May appear on the lock screen"),
				"tab":      tr("←/→ change style"),
				"mouse":    tr("Enables global mouse mode"),
				"sessions": m.plugins.description(),
			}
			if text := description[r.key]; text != "" {
				line = padCells(line, 40) + text
			}
		}
		lines = append(lines, line)
	}
	if roomy {
		lines = append(lines, "")
		// Keep the hint, warnings and confirmation keys visible in small panes.
		if m != nil {
			example := "  " + tr("Example") + "  " + strings.ReplaceAll(m.example(rows[cursor].key), "\n", "\n      ")
			sample := strings.Split(example, "\n")
			if len(lines)+len(sample)+len(footer) <= height && !slices.ContainsFunc(sample, func(line string) bool {
				return uniseg.StringWidth(line) >= width
			}) {
				lines = append(lines, sample...)
			}
		}
	}
	lines = append(lines, footer...)
	for i := range lines {
		lines[i] = clipTitle(lines[i], max(1, width-1))
		if os.Getenv("NO_COLOR") == "" {
			switch {
			case i == 0:
				lines[i] = "\x1b[1m" + lines[i] + "\x1b[0m"
			case strings.HasPrefix(lines[i], ">"):
				lines[i] = "\x1b[1;36m" + lines[i] + "\x1b[0m"
			}
		}
	}
	return "\x1b[H" + strings.Join(lines, "\x1b[K\r\n") + "\x1b[J"
}
