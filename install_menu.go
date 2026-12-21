package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"golang.org/x/term"
)

// Keep edits in memory until Enter. A settings-only edit need not touch
// any existing agent's hooks, even when its CLI is no longer on PATH.
type installMenu struct {
	tab, desktop, lastTab     string
	mouse, preview, confirmed bool
	offerMouse, legacyMouse   bool
}

var tabLabels = map[string]string{
	"emoji": "彩色圆点和数量", "auto": "自动适配终端", "title": "仅显示数量",
	"dot": "iTerm2 小圆点", "color": "iTerm2 标签底色", "off": "关闭",
}

type installRow struct {
	key, label, hint string
	checked          bool
}

func (m *installMenu) rows(options []string, checked []bool) []installRow {
	var rows []installRow
	for i, name := range options {
		rows = append(rows, installRow{name, agentLabels[name], "只会为勾选的工具添加提醒。", checked[i]})
	}
	if m == nil {
		return rows
	}
	titleHint := "标题可能出现在锁屏上。"
	if m.desktop == "" {
		titleHint = "锁屏可能显示标题。勾选会同时开启系统通知。"
	}
	rows = append(rows,
		installRow{"desktop", "系统通知", "等待输入、出错或完成时，由 iTerm2 或 Warp 提醒你。", m.desktop != ""},
		installRow{"title", "  通知中显示任务标题", titleHint, m.desktop == "title"},
		installRow{"tab", "标签页状态 · " + tabLabels[m.tab], "空格开关，←/→ 切换样式。可在后台标签页看到任务状态。", m.tab != "off"},
	)
	if m.offerMouse {
		hint := "将开启全局鼠标，影响滚轮和文本选择。"
		if m.legacyMouse {
			hint = "全局鼠标影响滚轮和选区。\n默认绑定的注释无法恢复。"
		}
		rows = append(rows, installRow{"mouse", "点击状态栏打开面板", hint, m.mouse})
	}
	return rows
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
	action := "安装"
	if len(installed) > 0 {
		action = "保存"
	}
	if m != nil && m.preview {
		action = "预览"
	}
	lines = append(lines, "  tmux-notify   选择安装内容")
	if len(installed) > 0 {
		lines = append(lines, "  已接入并保留  "+agentList(installed))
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
		footer = append(footer, "  ↑/↓ 移动   空格勾选   Enter "+action+"   Esc 取消")
	} else {
		footer = append(footer, "  ↑↓ 移动   空格勾选", "  Enter "+action+"   Esc 取消")
	}
	space := height - len(lines) - len(footer)
	roomy := space >= len(rows)+6
	if roomy {
		lines = append(lines, "  已包含 tmux 状态栏和快捷面板（前缀键 + N）", "")
	}
	limit := max(1, space)
	start := max(0, cursor-limit+1)
	for i := start; i < min(len(rows), start+limit); i++ {
		r := rows[i]
		if roomy && i == 0 && r.key != "desktop" {
			lines = append(lines, "  接入工具   A 全选 / 清空")
		}
		if roomy && r.key == "desktop" {
			if i != 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "  提醒与操作")
		}
		pointer, box := " ", "[ ]"
		if i == cursor {
			pointer = ">"
		}
		if r.checked {
			box = "[x]"
		}
		line := fmt.Sprintf("%s %s %s", pointer, box, r.label)
		if width >= 72 {
			description := map[string]string{
				"desktop": "等待输入、失败或完成时提醒",
				"title":   "可能会显示在锁屏上",
				"tab":     "←/→ 切换样式",
				"mouse":   "会启用全局鼠标",
			}
			if text := description[r.key]; text != "" {
				line = padCells(line, 40) + text
			}
		}
		lines = append(lines, line)
	}
	if roomy {
		lines = append(lines, "")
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
