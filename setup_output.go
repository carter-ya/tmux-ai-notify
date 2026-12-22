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
	return strings.Join(names, "、")
}

// curl | sh uses stdin for the script. Style each output stream independently.
type setupOutput struct {
	io.Writer
	terminal, styled bool
}

func setupStream(w io.Writer) setupOutput {
	f, ok := w.(*os.File)
	tty := ok && term.IsTerminal(int(f.Fd()))
	return setupOutput{w, tty, tty && os.Getenv("TERM") != "dumb" && os.Getenv("NO_COLOR") == ""}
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
		const width = 10
		label = "  " + out.paint("1", padCells(label, width))
		value = strings.ReplaceAll(value, "\n", "\n"+strings.Repeat(" ", width+4))
	}
	fmt.Fprintf(out, "%s  %s\n", label, value)
}

func (out setupOutput) preview(home string, changes []change) {
	labels := map[string]string{
		"binary": "主程序", "snippet": "状态栏配置", "agents": "接入列表",
		"tmux": "tmux 配置", "title": "Codex 标题设置", "state": "安装记录和配置备份",
	}
	out.heading("📋", "变更预览")
	fmt.Fprintln(out, "以下是预计的文件变更，本次预览不会修改文件。")
	count := 0
	for _, c := range changes {
		if same(c.old, c.next) {
			continue
		}
		action := "修改"
		if c.old == nil {
			action = "创建"
		} else if c.next == nil {
			action = "删除"
		}
		label := labels[c.kind]
		if slices.Contains(codexShellFiles, c.kind) {
			label = "Codex 的 tmux 专用别名"
		}
		if agent, ok := agentLabels[c.kind]; ok {
			label = agent + " 通知设置"
		}
		path := c.path
		if rel, ok := strings.CutPrefix(path, filepath.Clean(home)+"/"); ok {
			path = "~/" + rel
		}
		fmt.Fprintf(out, "  %s %s  %s\n", out.paint("36", action), label, clean(path))
		count++
	}
	if count == 0 {
		fmt.Fprintln(out, "没有需要变更的文件。")
	}
}

// Use fictional data, never a live task title or terminal control sequence.
func tabExample(mode string) string {
	const counts = "!1 ⠋2 dev01   1 个等待输入，2 个运行中"
	switch mode {
	case "emoji":
		return "🔴 " + counts
	case "auto", "title":
		return counts
	case "dot":
		return "有任务等待确认时，iTerm2 标签页显示红点。"
	case "color":
		return "有任务等待确认时，iTerm2 标签页背景变红。"
	default:
		return "开启彩色圆点后，🟢 ✓1 dev01 表示有 1 个任务完成。"
	}
}

func notificationExample(m manifest) string {
	if m.Desktop == "" {
		return "开启后，任务完成时会收到「🟢 任务已完成」通知。"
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
	sample := label.icon + " " + agent + label.text + "\n订单服务"
	if m.Desktop == "title" {
		sample += " · 校验支付接口"
	}
	return sample + "  🖥 dev01 › api:1.0"
}

func (out setupOutput) example(text string) {
	out.row("", out.paint("36", "示例")+"  "+strings.ReplaceAll(text, "\n", "\n      "))
}

func (out setupOutput) features(m manifest, info mouseInfo, preview bool) {
	desktop := map[string]string{"": "关闭", "on": "显示项目名", "title": "显示项目名和任务标题"}
	if preview {
		out.heading("🔧", "预计配置")
	} else {
		out.heading("🔧", "当前配置")
		out.row("已接入", agentList(m.Agents))
	}
	if out.styled && info.version != "" {
		out.row("tmux 版本", info.version)
	}
	out.row("标签页状态", tabLabels[m.Tab])
	if out.styled {
		out.example(tabExample(m.Tab))
	}
	out.row("系统通知", desktop[m.Desktop])
	if out.styled {
		out.example(notificationExample(m))
		if m.Desktop != "" && !preview {
			out.row("", out.paint("33", "请允许 iTerm2 或 Warp 发送系统通知。"))
		}
	}
	if !out.styled {
		fmt.Fprintln(out, info.notice(m.Mouse, preview))
		return
	}
	details := info.clickDetails(m.Mouse, preview)
	if info.version == "" {
		details = info.notice(m.Mouse, preview)
	}
	out.row("状态栏点击", strings.ReplaceAll(details, "\n  ", "\n"))
	summary := out.paint("1;36", "AI ! 1  ⠋ 2")
	switch {
	case !info.supported:
		out.example("按前缀键 + 大写 N → 选择窗格 → Enter 跳转")
	case info.live && info.enabled && info.linked && !preview:
		out.example("点击 " + summary + " → 选择窗格 → Enter 跳转")
	default:
		out.example("启用后，左键点击 " + summary + " 即可打开面板。")
	}
}

func (out setupOutput) installResult(m manifest, selected []string, previous string, installed, changed bool, info mouseInfo) {
	var result string
	switch {
	case !installed:
		result = fmt.Sprintf("tmux-notify %s 安装完成", appVersion)
	case !changed:
		result = fmt.Sprintf("已安装 tmux-notify %s，无需更改。", appVersion)
	case previous != "" && previous != appVersion:
		result = fmt.Sprintf("tmux-notify 已更新至 %s（原版本 %s）", appVersion, clean(previous))
	default:
		result = fmt.Sprintf("tmux-notify %s 更新完成", appVersion)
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
		fmt.Fprintln(out, "请允许 iTerm2 或 Warp 发送系统通知。")
	}
	if changed && len(selected) > 0 {
		if out.styled {
			out.heading("👉", "下一步")
		} else {
			fmt.Fprintln(out)
		}
		// For Codex alone the new-pane instruction already covers restart.
		if !out.styled || len(selected) != 1 || selected[0] != "codex" {
			tools := " " + agentList(selected)
			if slices.Equal(m.Agents, selected) {
				tools = "上述工具"
			}
			fmt.Fprintf(out, "%s请在 tmux 中重新启动%s。\n", indent, tools)
		}
		if slices.Contains(selected, "codex") {
			fmt.Fprintf(out, "%s在 tmux 新窗格中启动 %s。\n", indent, out.paint("1;33", "codex"))
			fmt.Fprintf(out, "%s在 Codex 中输入 %s，核对并信任 tmux-notify 的命令。\n", indent, out.paint("1;33", "/hooks"))
		}
	}
	if out.styled {
		out.heading("⌨️", "常用操作")
		out.row("打开面板", out.paint("36", "前缀键 + 大写 N"))
	} else {
		fmt.Fprintln(out, "\n在 tmux 中按前缀键 + 大写 N 打开面板。")
	}
	out.row("修改设置", out.paint("36", "~/.local/bin/tmux-notify install"))
	out.row("查看状态", out.paint("36", "~/.local/bin/tmux-notify list"))
	if out.terminal {
		return
	}
	fmt.Fprintln(out, "\n一键卸载（可在任意目录运行，无需源码）")
	fmt.Fprintln(out, "  curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --uninstall")
	if os.Getenv("TMUX_NOTIFY_INSTALL_SOURCE") == "local" {
		fmt.Fprintln(out, "也可在本次 install.sh 所在目录运行 ./uninstall.sh。")
	}
}
