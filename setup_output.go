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

func printPreview(out io.Writer, home string, changes []change) {
	labels := map[string]string{
		"binary": "主程序", "snippet": "状态栏配置", "agents": "接入列表",
		"tmux": "tmux 配置", "title": "Codex 标题设置", "state": "安装记录和配置备份",
	}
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
		fmt.Fprintf(out, "  %s %s  %s\n", action, label, clean(path))
		count++
	}
	if count == 0 {
		fmt.Fprintln(out, "没有需要变更的文件。")
	}
}

func printFeatures(out io.Writer, m manifest) {
	desktop := map[string]string{"": "关闭", "on": "显示项目名", "title": "显示项目名和任务标题"}
	fmt.Fprintf(out, "标签页状态  %s\n系统通知  %s\n", tabLabels[m.Tab], desktop[m.Desktop])
}

func printInstallResult(out io.Writer, m manifest, selected []string, previous string, installed, changed bool, mouse string) {
	switch {
	case !installed:
		fmt.Fprintf(out, "\ntmux-notify %s 安装完成\n", appVersion)
	case !changed:
		fmt.Fprintf(out, "\n已安装 tmux-notify %s，无需更改。\n", appVersion)
	case previous != "" && previous != appVersion:
		fmt.Fprintf(out, "\ntmux-notify 已更新至 %s（原版本 %s）\n", appVersion, clean(previous))
	default:
		fmt.Fprintf(out, "\ntmux-notify %s 更新完成\n", appVersion)
	}
	fmt.Fprintf(out, "已接入  %s\n", agentList(m.Agents))
	printFeatures(out, m)
	fmt.Fprintln(out, mouse)
	if m.Desktop != "" {
		fmt.Fprintln(out, "请允许 iTerm2 或 Warp 发送系统通知。")
	}
	if changed && len(selected) > 0 {
		if slices.Equal(m.Agents, selected) {
			fmt.Fprintln(out, "\n请在 tmux 中重新启动上述工具。")
		} else {
			fmt.Fprintf(out, "\n请在 tmux 中重新启动 %s。\n", agentList(selected))
		}
		if slices.Contains(selected, "codex") {
			fmt.Fprintln(out, "在 tmux 新窗格中启动 codex。")
			fmt.Fprintln(out, "在 Codex 中输入 /hooks，核对并信任 tmux-notify 的命令。")
		}
	}
	fmt.Fprintln(out, "\n在 tmux 中按前缀键 + 大写 N 打开面板。")
	fmt.Fprintln(out, "修改设置  ~/.local/bin/tmux-notify install")
	fmt.Fprintln(out, "查看状态  ~/.local/bin/tmux-notify list")
	if f, ok := out.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return
	}
	fmt.Fprintln(out, "\n一键卸载（可在任意目录运行，无需源码）")
	fmt.Fprintln(out, "  curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --uninstall")
	if os.Getenv("TMUX_NOTIFY_INSTALL_SOURCE") == "local" {
		fmt.Fprintln(out, "也可在本次 install.sh 所在目录运行 ./uninstall.sh。")
	}
}
