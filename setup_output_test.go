package main

import (
	"strings"
	"testing"
)

func TestUpgradeOutput(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	m := manifest{Agents: []string{"codex"}, Tab: "emoji", Desktop: "title"}
	info := mouseInfo{version: "3.7", supported: true, live: true, enabled: true, linked: true}
	var buf strings.Builder
	out := setupOutput{Writer: &buf, terminal: true, styled: true}
	out.installResult(m, m.Agents, "0.1.0", true, true, info)
	got := buf.String()
	for _, want := range []string{
		"\033[1;32m✅ tmux-notify 已更新至 " + appVersion + "（原版本 0.1.0）\033[0m",
		"🔧 当前配置", "Codex CLI", "彩色圆点和数量", "显示项目名和任务标题",
		"状态栏点击", "已启用", "👉 下一步", "/hooks", "常用操作",
		"~/.local/bin/tmux-notify install", "~/.local/bin/tmux-notify list",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}

	buf.Reset()
	out.installResult(m, m.Agents, appVersion, true, false, info)
	if got := buf.String(); !strings.Contains(got, "无需更改") || strings.Contains(got, "下一步") || strings.Contains(got, "/hooks") {
		t.Fatalf("unexpected no-op guidance: %q", got)
	}
}

func TestUpgradePlainOutput(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	m := manifest{Agents: []string{"codex"}, Tab: "emoji"}
	for _, tty := range []bool{true, false} {
		var buf strings.Builder
		out := setupStream(&buf)
		out.terminal = tty // Also cover a terminal with styling disabled.
		out.installResult(m, m.Agents, "0.1.0", true, true, mouseVersion("3.7"))
		got := buf.String()
		if strings.ContainsAny(got, "\033✅🔧👉⌨") || !strings.Contains(got, "已接入  Codex CLI\n标签页状态  彩色圆点和数量") ||
			!strings.Contains(got, "/hooks") || strings.Contains(got, "一键卸载") == tty {
			t.Fatalf("unexpected plain output: %q", got)
		}
	}
}

func TestSetupExamplesFollowSettings(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	for mode, want := range map[string]string{
		"emoji": "🔴 !1 ⠋2 ✓1 ○1 dev01", "auto": "!1 ⠋2 ✓1 ○1 dev01", "title": "!1 ⠋2 ✓1 ○1 dev01",
		"dot": "红点", "color": "背景变红", "off": "开启彩色圆点后",
	} {
		got := tabExample(mode)
		if !strings.Contains(got, want) || mode != "emoji" && strings.Contains(got, "🔴") {
			t.Fatalf("tab %s: %q", mode, got)
		}
	}
	m := manifest{Agents: []string{"claude"}, Tab: "title", Desktop: "on"}
	info := mouseInfo{version: "3.7", supported: true, live: true, enabled: true, linked: true}
	render := func(preview bool) string {
		var buf strings.Builder
		out := setupOutput{Writer: &buf, terminal: true, styled: true}
		out.features(m, info, preview)
		got := buf.String()
		if strings.Count(got, "示例") != 3 || strings.Contains(got, "\033]") {
			t.Fatalf("expected three illustrative examples without terminal commands: %q", got)
		}
		return got
	}
	got := render(false)
	if !strings.Contains(got, "🟠 Claude Code · 等待你确认或输入") || !strings.Contains(got, "订单服务") ||
		strings.Contains(got, "校验支付接口") || !strings.Contains(got, "❯_ ! 1  ⠋ 2  ✓ 1  ○ 1") || !strings.Contains(got, "Enter 跳转") {
		t.Fatal(got)
	}
	m.Desktop = "title"
	if got = render(true); !strings.Contains(got, "订单服务 · 校验支付接口") || !strings.Contains(got, "启用后") {
		t.Fatal(got)
	}
	m.Desktop = ""
	info.enabled = false
	if got = render(false); strings.Contains(got, "订单服务") || !strings.Contains(got, "开启后") || !strings.Contains(got, "启用后") {
		t.Fatal(got)
	}
	info = mouseVersion("3.3")
	if got = render(false); strings.Contains(got, "左键点击") || !strings.Contains(got, "前缀键 + 大写 N") {
		t.Fatal(got)
	}
}

func TestAgyNotificationExample(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	for _, agents := range [][]string{{"agy"}, {"agy", "codex"}} {
		got := notificationExample(manifest{Agents: agents, Desktop: "title"})
		if !strings.Contains(got, "🟢 Antigravity · 任务已完成") || strings.Contains(got, "等待") {
			t.Fatalf("unexpected agy example: %q", got)
		}
	}
}
