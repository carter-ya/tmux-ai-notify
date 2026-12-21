package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// The popup only lists panes on this server. Keep the selection by pane ID
// when a change of state reorders the rows.
type paneMenu struct {
	rows                   []Pane
	titles                 map[string]string
	cursor, first, visible int
	editing                bool
	input, notice          string
	frame                  int
	color                  bool
}

// Only the on-screen local chooser needs these names. Keep them out of Pane
// and Snapshot so neither SSH nor JSON consumers receive terminal metadata.
func (c *codexTitles) menuTitles(ctx context.Context, panes []Pane) map[string]string {
	if len(panes) == 0 {
		return nil
	}
	const format = "#{pane_id}\t#{s/[\r\n\t]/ /:window_name}\t#{s/[\r\n\t]/ /:pane_title}\t#{b;s/[\r\n\t]/ /:pane_current_path}"
	raw, err := tmux(ctx, "list-panes", "-a", "-F", format)
	if err != nil {
		return nil
	}
	agents := make(map[string]string, len(panes))
	for _, p := range panes {
		agents[p.ID] = p.Agent
	}
	host, _ := os.Hostname()
	titles := make(map[string]string, len(panes))
	loaded := false
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) == 4 && agents[f[0]] != "" {
			agent := agents[f[0]]
			if f[2] == host || f[2] == strings.TrimSuffix(host, ".local") {
				f[2] = ""
			}
			if agent == "codex" && !loaded && (strings.Contains(f[2], " | ") || titleID.MatchString(f[2])) {
				c.load()
				loaded = true
			}
			titles[f[0]] = c.menuTitle(agent, f[1], f[2], f[3])
		}
	}
	return titles
}

func (c *codexTitles) menuTitle(agent, window, title, project string) string {
	window, title, project = strings.TrimSpace(window), strings.TrimSpace(title), strings.TrimSpace(project)
	if agent == "codex" {
		var thread string
		var description []string
		for _, part := range strings.Split(title, " | ") {
			if m := titleID.FindStringSubmatch(part); m != nil {
				thread = m[1]
			} else if codexState(part) == "unknown" && part != "" {
				description = append(description, part)
			}
		}
		title = strings.Join(description, " | ")
		if thread != "" && title == "" {
			title = c.lookup(thread)
		}
	}
	var parts []string
	for _, part := range []string{window, title} {
		if part != "" && part != agent && !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	if (title == "" || title == agent || title == window) && project != "" && project != "/" && !slices.Contains(parts, project) {
		parts = append(parts, project)
	}
	return clean(strings.Join(parts, " · "))
}

func (m *paneMenu) refresh(s Snapshot) {
	var id string
	if len(m.rows) > 0 {
		id = m.rows[m.cursor].ID
	}
	m.rows = s.Panes
	slices.SortStableFunc(m.rows, func(a, b Pane) int {
		return slices.Index(states, a.State) - slices.Index(states, b.State)
	})
	m.cursor = max(0, slices.IndexFunc(m.rows, func(p Pane) bool { return p.ID == id }))
}

func (m *paneMenu) render(height int) string {
	var b strings.Builder
	b.WriteString("\033[H\033[2J")
	if height < 4 {
		m.first, m.visible = 0, 0
		return b.String() + "请放大终端窗口，Esc 退出"
	}
	m.visible = min(len(m.rows), height-3)
	m.first = max(0, min(m.first, len(m.rows)-m.visible, m.cursor))
	if m.visible > 0 && m.cursor >= m.first+m.visible {
		m.first = m.cursor - m.visible + 1
	}
	fmt.Fprintf(&b, "%s  |  ↑/↓ 选择  Enter 或点击跳转  r 改窗口名  Esc 关闭", summary([]machine{{data: Snapshot{Panes: m.rows}}}))
	b.WriteString("\033[2;1H  STATE     AGENT    SESSION:WIN.PANE  窗口名 · 标题 / 项目")
	if len(m.rows) == 0 {
		b.WriteString("\033[3;1H当前没有正在运行的 AI 工具")
		return b.String()
	}
	for i, p := range m.rows[m.first : m.first+m.visible] {
		fmt.Fprintf(&b, "\033[%d;1H", i+3)
		if m.first+i == m.cursor {
			b.WriteString("\033[7m> \033[27m")
		} else {
			b.WriteString("  ")
		}
		b.WriteString(stateIcon(p.State, m.frame, m.color))
		if m.first+i == m.cursor {
			b.WriteString("\033[7m")
		}
		location := clean(p.Session + ":" + p.Window)
		fmt.Fprintf(&b, " %-7s %-8s %-17s %s\033[0m", strings.ToUpper(p.State), p.Agent, location, m.titles[p.ID])
	}
	fmt.Fprintf(&b, "\033[%d;1H", height)
	if m.editing {
		fmt.Fprintf(&b, "新窗口名（Enter 保存，Esc 取消）> %s▏", clean(m.input))
		return b.String()
	}
	fmt.Fprintf(&b, "%d/%d  %s", m.cursor+1, len(m.rows), m.rows[m.cursor].ID)
	if m.notice != "" {
		b.WriteString("  " + m.notice)
	} else if m.rows[m.cursor].State == "unknown" {
		b.WriteString("  ? 状态未知，检查标题和通知钩子，无需重启 tmux")
	}
	return b.String()
}

// Only repaint the spinner cells. Animation never polls tmux or the index.
func (m *paneMenu) animate() string {
	m.frame = (m.frame + 1) % len(spinner)
	var b strings.Builder
	for i, p := range m.rows[m.first : m.first+m.visible] {
		if p.State == "run" {
			fmt.Fprintf(&b, "\033[%d;3H%s", i+3, stateIcon("run", m.frame, m.color))
		}
	}
	return b.String()
}

// Keep the selected pane fixed during editing. A pane ID remains unique
// across window reordering and cannot be reused if that pane exits.
func (m *paneMenu) editKey(ctx context.Context, key string) {
	switch key {
	case "\x1b", "\x03":
		m.editing = false
	case "\r", "\n":
		m.editing = false
		name := strings.TrimSpace(m.input)
		if name == "" {
			return
		}
		if !utf8.ValidString(name) || clean(name) != name {
			m.notice = "窗口名包含无效字符，未修改"
			return
		}
		// rename-window expands tmux formats. Keep the supplied text literal.
		name = strings.ReplaceAll(name, "#", "##")
		// tmux interprets even an argv element ending in ; as a separator.
		if strings.HasSuffix(name, ";") {
			name = strings.TrimSuffix(name, ";") + "\\;"
		}
		id := m.rows[m.cursor].ID
		if _, err := tmux(ctx, "rename-window", "-t", id, "--", name); err != nil {
			m.notice = "修改失败，请确认目标窗格仍存在"
		} else {
			m.notice = "已修改 tmux 窗口名"
		}
	case "\x7f", "\b":
		_, size := utf8.DecodeLastRuneInString(m.input)
		m.input = m.input[:len(m.input)-size]
	case "\x15":
		m.input = ""
	default:
		if len(key) == 1 && key[0] >= ' ' && len(m.input) < 512 {
			m.input += key
		}
	}
}

func (m *paneMenu) selectKey(key string) string {
	if len(m.rows) == 0 || m.visible == 0 {
		return ""
	}
	switch key {
	case "\x1b[A", "\x1bOA", "k":
		m.cursor = (m.cursor + len(m.rows) - 1) % len(m.rows)
	case "\x1b[B", "\x1bOB", "j":
		m.cursor = (m.cursor + 1) % len(m.rows)
	case "\r", "\n":
		return m.rows[m.cursor].ID
	default:
		if !strings.HasPrefix(key, "\x1b[<") || !strings.HasSuffix(key, "M") {
			return ""
		}
		fields := strings.Split(key[3:len(key)-1], ";")
		if len(fields) != 3 {
			return ""
		}
		switch fields[0] {
		case "64":
			m.cursor = max(0, m.cursor-1)
		case "65":
			m.cursor = min(len(m.rows)-1, m.cursor+1)
		case "0":
			if row, err := strconv.Atoi(fields[2]); err == nil && row >= 3 && row < 3+m.visible {
				return m.rows[m.first+row-3].ID
			}
		}
	}
	return ""
}

func choosePane(ctx context.Context, client string) error {
	fd := int(os.Stdin.Fd())
	original, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, original)
	// Disable wrapping so long session names cannot move the mouse targets.
	fmt.Print("\033[?25l\033[?7l\033[?2004h\033[?1000h\033[?1006h")
	defer fmt.Print("\033[0m\033[?1006l\033[?1000l\033[?2004l\033[?7h\033[?25h")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	keys := make(chan string)
	go func() {
		defer close(keys)
		for {
			key, err := pickerKey(ctx, fd)
			if err != nil {
				return
			}
			select {
			case keys <- key:
			case <-ctx.Done():
				return
			}
		}
	}()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	spin := time.NewTicker(120 * time.Millisecond)
	defer spin.Stop()
	menu := paneMenu{color: os.Getenv("NO_COLOR") == ""}
	var titles codexTitles
	refresh := true
	redraw := true
	var frames <-chan time.Time
	for {
		if refresh {
			query, stop := context.WithTimeout(ctx, 1500*time.Millisecond)
			s, err := local(query)
			menu.titles = titles.menuTitles(query, s.Panes)
			stop()
			if err != nil {
				return err
			}
			menu.refresh(s)
			refresh = false
		}
		if redraw {
			_, height, err := term.GetSize(fd)
			if err != nil {
				return err
			}
			fmt.Print(menu.render(height))
			frames = nil
			visible := menu.rows[menu.first : menu.first+menu.visible]
			if !menu.editing && slices.ContainsFunc(visible, func(p Pane) bool { return p.State == "run" }) {
				frames = spin.C
			}
		}
		redraw = true
		select {
		case <-frames:
			fmt.Print(menu.animate())
			redraw = false
		case <-ctx.Done():
			return nil
		case <-tick.C:
			refresh = !menu.editing
		case key, ok := <-keys:
			if !ok {
				return nil
			}
			if menu.editing {
				menu.editKey(ctx, key)
				refresh = !menu.editing
				continue
			}
			menu.notice = ""
			if key == "r" && menu.visible > 0 {
				menu.editing, menu.input = true, ""
				continue
			}
			if key == "\x1b" || key == "\x03" || key == "q" {
				return nil
			}
			if id := menu.selectKey(key); paneID.MatchString(id) {
				// Target exactly the client which opened the popup, even
				// when another user has attached to this tmux server.
				_, err := tmux(ctx, "switch-client", "-c", client, "-t", id)
				if err == nil {
					return nil
				}
				refresh = true
			}
		}
	}
}
