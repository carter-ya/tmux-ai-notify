package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionInstallSettings(t *testing.T) {
	home, paths := sandboxHome(t, "claude", "agy")
	if err := setup(context.Background(), []string{"install", "--agents", "claude", "--sessions", "bad"}); err == nil {
		t.Fatal("accepted unknown mode")
	}
	mustSetup(t, "install", "--agents", "claude", "--sessions", "on", "--dry-run")
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	check := func(mode, snippet string) {
		t.Helper()
		m, _, err := loadInstallation(home, paths, false)
		if err != nil || m.Sessions != mode || !strings.Contains(get(t, paths["snippet"]), "sessions="+snippet+"\n") {
			t.Fatalf("saved mode %q, want %q (%v)", m.Sessions, mode, err)
		}
	}
	mustSetup(t, "install", "--agents", "claude")
	check("", "inherit")
	original := get(t, paths["tmux"])
	mustSetup(t, "install", "--sessions", "on")
	check("on", "on")
	if get(t, paths["tmux"]) != original || fileExists(paths["agy"]) {
		t.Fatal("session-only change edited unrelated settings")
	}
	mustSetup(t, "install", "--agents", "agy")
	mustSetup(t, "install", "--upgrade")
	check("on", "on")
	mustSetup(t, "install", "--sessions", "off", "--dry-run")
	check("on", "on")
	mustSetup(t, "install", "--upgrade", "--sessions", "off")
	check("off", "off")
	mustSetup(t, "uninstall")
	if fileExists(paths["snippet"]) || fileExists(paths["tmux"]) {
		t.Fatal("settings left after uninstall")
	}
}

func TestSessionPluginDetection(t *testing.T) {
	home, _ := sandboxHome(t)
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	t.Setenv("TMUX_PLUGIN_MANAGER_PATH", "")
	detect := func() sessionInfo { return inspectSessions(context.Background(), home) }
	if p := detect(); p.loaded || p.resurrectPath != "" || p.continuum || !strings.Contains(p.notice("on", true, ""), "tmux-resurrect not found") {
		t.Fatal(p)
	}
	install := func(root, name string) {
		path := filepath.Join(root, "tmux-"+name, name+".tmux")
		put(t, path, "#!/bin/sh\nexit 1")
		if err := os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	install(filepath.Join(home, ".tmux", "plugins"), "resurrect")
	install(filepath.Join(home, ".config", "tmux", "plugins"), "continuum")
	if p := detect(); p.resurrectPath == "" || !p.continuum || p.auto || p.loaded || !strings.Contains(p.notice("on", false, ""), "tmux-resurrect not loaded") {
		t.Fatal(p)
	}
	custom := t.TempDir()
	t.Setenv("TMUX_PLUGIN_MANAGER_PATH", custom)
	install(custom, "resurrect")
	if p := inspectSessions(context.Background(), t.TempDir()); p.resurrectPath == "" || p.continuum {
		t.Fatal(p)
	}
}

func TestSessionInstallLive(t *testing.T) {
	ctx, call := configServer(t)
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	home := os.Getenv("HOME")
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := os.Symlink("/bin/sh", filepath.Join(dir, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	detect := func() sessionInfo { return inspectSessions(ctx, home) }
	call("set", "-g", "@tmux_notify_sessions", "on")
	call("set", "-g", "@resurrect-save-script-path", "/bin/sh")
	call("set", "-g", "@resurrect-restore-script-path", "/bin/sh")
	if p := detect(); !p.loaded || !p.enabled("") || p.enabled("off") || p.linked {
		t.Fatal(p)
	}
	call("set", "-g", "@continuum-restore", "on")
	call("set", "-g", "status-right", "#(/tmp/tmux-continuum/scripts/continuum_save.sh)")
	mustSetup(t, "install", "--agents", "claude", "--sessions", "on")
	if p := detect(); !p.loaded || !p.linked || !p.periodic || !p.auto || p.conflict || !strings.Contains(p.notice("on", false, ""), "restores at startup") {
		t.Fatal(p)
	}
	// A status-right override after TPM removes the save command, but
	// continuum can still run startup restore before our hooks are loaded.
	call("set", "-g", "status-right", "MY_STATUS")
	checkOrder := func(want bool) {
		t.Helper()
		p := detect()
		if p.periodic {
			t.Fatal("reported periodic saves with a custom status line")
		}
		for _, preview := range []bool{true, false} {
			got := p.notice("on", preview, "~/.tmux.conf")
			if strings.Contains(got, tmuxStart) != want {
				t.Fatalf("preview=%v, want order warning=%v, got %q", preview, want, got)
			}
		}
	}
	checkOrder(true)
	call("set", "-g", "@continuum-restore", "off")
	checkOrder(false)
	call("set", "-g", "@continuum-restore", "on")
	call("set", "-g", "@continuum-save-interval", "0")
	put(t, filepath.Join(home, "tmux_no_auto_restore"), "")
	checkOrder(false)
	call("set", "-g", "status-right", "#(/tmp/tmux-continuum/scripts/continuum_save.sh)")
	if p := detect(); p.periodic || p.auto {
		t.Fatal(p)
	}
	mustSetup(t, "install", "--sessions", "off")
	if p := detect(); p.linked || !p.manual || call("show", "-gqv", sessionHooks[0].key) != "" {
		t.Fatal(p)
	}
	call("set", "-g", sessionHooks[0].key, "other")
	mustSetup(t, "install", "--sessions", "on")
	if p := detect(); !p.conflict || p.linked || !strings.Contains(p.notice("on", false, ""), "Blocked") {
		t.Fatal(p)
	}
	mustSetup(t, "uninstall")
	if call("show", "-gqv", sessionHooks[0].key) != "other" || call("show", "-gqv", "@continuum-restore") != "on" {
		t.Fatal("modified plugin settings")
	}
}

func TestSessionPluginOrder(t *testing.T) {
	const tpm = "run '~/.tmux/plugins/tpm/tpm'  # TPM\n"
	const direct = "run-shell -b \"$HOME/.tmux/plugins/tmux-continuum/continuum.tmux\"\n"
	const config = "set -g @continuum-restore on\nrun-shell '/tmp/resurrect/resurrect.tmux'\n"
	for _, loader := range []string{tpm, direct, "run-shell '/tmp/continuum/continuum.tmux'\n"} {
		input := config + loader + tmuxBlock + "# keep trailing comment"
		want := config + tmuxBlock + loader + "# keep trailing comment"
		got, warn := beforeSessionPlugins([]byte(input))
		if warn || string(got) != want {
			t.Fatalf("unexpected order %q (warn=%v)", got, warn)
		}
		if again, warn := beforeSessionPlugins(got); warn || string(again) != want {
			t.Fatalf("not idempotent %q (warn=%v)", again, warn)
		}
	}
	for _, input := range []string{
		tpm + "set -g status-right 'MY_STATUS'\n" + tmuxBlock,
		tpm + "bind-key N display-message reserved\n" + tmuxBlock,
		tpm + "set -g @resurrect-hook-post-save-all custom\n" + tmuxBlock,
		tpm + strings.Replace(tmuxBlock, tmuxEnd, "# custom\n"+tmuxEnd, 1),
		strings.Replace(tmuxBlock, tmuxSource, tpm+tmuxSource, 1),
		"set -g @continuum-restore on ; " + tpm + tmuxBlock,
		"%if 1\n" + tpm + "%endif\n" + tmuxBlock,
		"if-shell 'true' {\n" + tpm + "}\n" + tmuxBlock,
		"run-shell '\n" + tpm + "'\n" + tmuxBlock,
		"source-file ~/.tmux-plugins.conf\n" + tmuxBlock,
		tpm + "%if 1\n" + tmuxBlock + "%endif\n",
	} {
		if got, warn := beforeSessionPlugins([]byte(input)); !warn || string(got) != input {
			t.Fatalf("modified or missed ambiguous config %q (warn=%v)", got, warn)
		}
	}
}

func TestSessionPluginOrderLifecycle(t *testing.T) {
	const plugin = "run '~/.tmux/plugins/tpm/tpm'\n"
	const settings = "set -g @plugin 'tmux-plugins/tmux-continuum'\n"
	const original = settings + plugin
	const ordered = settings + tmuxBlock + plugin
	for _, upgrade := range []bool{false, true} {
		_, paths := sandboxHome(t, "claude")
		put(t, paths["tmux"], original)
		if upgrade {
			mustSetup(t, "install", "--agents", "claude")
			mustSetup(t, "install", "--upgrade", "--sessions", "on", "--dry-run")
			if got := get(t, paths["tmux"]); got != original+tmuxBlock {
				t.Fatal("moved source before opt-in", got)
			}
			mustSetup(t, "install", "--upgrade", "--sessions", "on")
		} else {
			mustSetup(t, "install", "--agents", "claude", "--sessions", "on")
		}
		mustSetup(t, "install", "--upgrade")
		if got := get(t, paths["tmux"]); got != ordered {
			t.Fatal("wrong session startup order", got)
		}
		mustSetup(t, "uninstall")
		if got := get(t, paths["tmux"]); got != original {
			t.Fatal("failed to preserve configuration", got)
		}
	}
}

func TestSessionPluginStatusAndKeys(t *testing.T) {
	ctx, call := configServer(t)
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	home := os.Getenv("HOME")
	call("set", "-g", "@resurrect-save-script-path", "/bin/sh")
	call("set", "-g", "@resurrect-restore-script-path", "/bin/sh")
	call("set", "-g", "@continuum-restore", "on")
	call("set", "-g", "status-right", "#(/tmp/tmux-continuum/scripts/continuum_save.sh)")
	detect := func() sessionInfo { return inspectSessions(ctx, home) }
	if !strings.Contains(detect().shortcuts(), "Ctrl+s") {
		t.Fatal("missing default key")
	}
	call("set", "-g", "@resurrect-save", "F5 F7")
	call("set", "-g", "@resurrect-restore", "F6")
	call("set", "-g", "status", "off")
	info := detect()
	if info.periodic || !info.auto || !strings.Contains(info.notice("on", true, ""), "Periodic saves are disabled") {
		t.Fatal(info)
	}
	menu := &installMenu{plugins: info}
	for _, got := range []string{menu.example("sessions"), info.notice("on", true, "")} {
		if !strings.Contains(got, "F5") || !strings.Contains(got, "F6") || strings.Contains(got, "Ctrl+") {
			t.Fatal(got)
		}
	}
	call("set", "-g", "status", "2")
	if !detect().periodic {
		t.Fatal("two-line status bar should support periodic saves")
	}
	call("set", "-g", "status-interval", "0")
	if detect().periodic {
		t.Fatal("reported periodic saves without refresh")
	}
}

func TestSessionContinuumMouseDetection(t *testing.T) {
	ctx, call := configServer(t)
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	call("set", "-g", "mouse", "on")
	call("set", "-g", "@tmux_notify_legacy_mouse", "on")
	call("source-file", "examples/tmux.conf")
	if !inspectMouse(ctx).supported {
		t.Skip("server lacks clickable status ranges")
	}
	right := call("show-options", "-gv", "status-right")
	call("set", "-g", "status-right", "#(/tmp/tmux-continuum/scripts/continuum_save.sh)"+right)
	if m := inspectMouse(ctx); !m.linked || !m.enabled {
		t.Fatal("missed mouse binding after continuum load", m)
	}
	call("set", "-g", "status", "off")
	if m := inspectMouse(ctx); !m.linked || !strings.Contains(m.clickDetails(true, false), "status bar is off") {
		t.Fatal("reported clickable status while hidden", m)
	}
}

func TestSessionRestoreGuidance(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	const path = "/home/example/.tmux.conf"
	for _, info := range []sessionInfo{{}, {resurrectPath: "/plugins/tmux-resurrect/resurrect.tmux"}, {auto: true, continuum: true}} {
		preview, saved := info.notice("on", true, path), info.notice("on", false, path)
		if strings.Contains(preview, "已保存") || !strings.Contains(saved, "设置已保存") {
			t.Fatal(preview, saved)
		}
		for _, got := range []string{preview, saved} {
			if !strings.Contains(got, "启用插件后生效") || !strings.Contains(got, "reference.zh-CN.md#重启后恢复对话") || strings.Count(got, "tmux-resurrect") != 1 {
				t.Fatal(got)
			}
			if (info.resurrectPath != "") != strings.Contains(got, "未加载") {
				t.Fatal(got)
			}
			if strings.Contains(got, path) || strings.Contains(got, "continuum") || strings.Contains(got, "Ctrl+") {
				t.Fatal(got)
			}
		}
	}
	info := sessionInfo{loaded: true, linked: true}
	if got := info.notice("on", false, path); got != info.shortcuts() {
		t.Fatal(got)
	}
	info.auto, info.continuum, info.restoreRequested = true, true, true
	for _, preview := range []bool{true, false} {
		if got := info.notice("on", preview, path); !strings.Contains(got, "定时保存已关闭") || !strings.Contains(got, path) || !strings.Contains(got, tmuxStart) || !strings.Contains(got, "continuum.tmux") {
			t.Fatal(got)
		}
		if got := info.notice("on", preview, ""); strings.Contains(got, tmuxStart) {
			t.Fatal(got)
		}
		if got := info.notice("off", preview, path); got != tr("Off") {
			t.Fatal(got)
		}
	}
}
