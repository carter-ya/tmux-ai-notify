package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"
)

type mouseInfo struct {
	version                      string
	supported, legacy            bool
	live, enabled, opted, linked bool
}

func mouseVersion(version string) mouseInfo {
	info := mouseInfo{version: clean(version)}
	var major, minor int
	if n, _ := fmt.Sscanf(strings.TrimPrefix(version, "next-"), "%d.%d", &major, &minor); n == 2 {
		info.supported = major > 3 || major == 3 && minor >= 4
		info.legacy = info.supported && major == 3 && minor < 7
	}
	return info
}

// Prefer the running server. The binary on PATH may have been upgraded
// since it started. A version check alone must never start a tmux server.
func inspectMouse(ctx context.Context) mouseInfo {
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	b, err := tmux(ctx, "display-message", "-p", "#{version} #{mouse} #{==:#{@tmux_notify_legacy_mouse},on}")
	if fields := strings.Fields(string(b)); err == nil && len(fields) == 3 {
		info := mouseVersion(fields[0])
		info.live, info.enabled, info.opted = true, fields[1] == "1", fields[2] == "1"
		right, _ := tmux(ctx, "show-options", "-Av", "status-right")
		info.linked = (strings.HasPrefix(string(right), "#[range=user|tn-ai]") ||
			strings.HasPrefix(string(right), "#[range=control|6]")) && strings.Contains(string(right), "tmux-notify status")
		return info
	}
	b, _ = tmux(ctx, "-V")
	return mouseVersion(strings.TrimPrefix(strings.TrimSpace(string(b)), "tmux "))
}

func (info mouseInfo) needsChoice() bool {
	return info.supported && (!info.enabled || info.legacy && !info.opted && !info.linked)
}

func (info mouseInfo) ask(ctx context.Context, fd int, out io.Writer) (on, cancelled bool, err error) {
	fmt.Fprintf(out, "\ntmux %s · 点击状态栏 AI 摘要打开面板\n", info.version)
	fmt.Fprintln(out, "开启后会启用 tmux 全局鼠标，影响滚轮和文本选择。")
	if info.legacy {
		fmt.Fprintln(out, "兼容模式只接管默认的 MouseDown1Status 命令。若给它加过注释，请保留原设置，旧版 tmux 无法恢复注释。")
	}
	err = withPicker(fd, out, func() error {
		if _, err := fmt.Fprint(out, "Y 开启 · Enter 保留原设置 · Esc 取消安装  "); err != nil {
			return err
		}
		for {
			key, err := pickerKey(ctx, fd)
			if err != nil {
				return err
			}
			switch key {
			case "y", "Y":
				on = true
			case "\r", "\n", "n", "N":
			case "\x1b", "\x03", "\x04":
				cancelled = true
			default:
				continue
			}
			switch {
			case on:
				fmt.Fprint(out, "开启\r\n")
			case cancelled:
				fmt.Fprint(out, "\r\n")
			default:
				fmt.Fprint(out, "保留原设置\r\n")
			}
			return nil
		}
	})
	return
}

func (info mouseInfo) notice(manage, preview bool) string {
	const fallback = "可用前缀键 + 大写 N 打开面板。"
	const enable = "\n  如需开启，运行 ~/.local/bin/tmux-notify install --upgrade --mouse on"
	prefix := fmt.Sprintf("tmux %s · 状态栏点击  ", info.version)
	switch {
	case info.version == "":
		return "未能检测 tmux 版本，状态栏点击需要 tmux 3.4 及以上。"
	case !info.supported:
		return prefix + "需要 tmux 3.4 及以上。" + fallback
	case preview || !info.live:
		if manage {
			plan := "绑定成功后将开启全局鼠标。"
			if info.legacy {
				plan = "绑定成功后将开启全局鼠标和兼容模式，默认绑定的注释无法恢复。"
			}
			return prefix + plan
		}
		if info.legacy && !info.opted {
			return prefix + "沿用原设置。兼容模式无法恢复默认绑定的注释。" + enable
		}
		return prefix + "沿用原设置，需开启 tmux 鼠标。" + enable
	case info.enabled && info.linked:
		return prefix + "已启用，左键点击 AI 摘要打开面板。"
	case !info.linked && (manage || !info.legacy || info.opted):
		return prefix + "未生效，请检查鼠标绑定和 status-right 配置。" + fallback
	case manage:
		return prefix + "当前会话关闭了鼠标，请检查会话的 mouse 设置。" + fallback
	case info.legacy && !info.linked:
		return prefix + "需要兼容模式，默认绑定的注释无法恢复。" + enable
	default:
		return prefix + "鼠标未开启。" + enable
	}
}
