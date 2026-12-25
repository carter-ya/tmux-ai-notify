package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionInstallSteps(t *testing.T) {
	home, paths := sandboxHome(t)
	t.Setenv("TMUX_PLUGIN_MANAGER_PATH", "")
	cfg := change{path: paths["tmux"], next: []byte("# run '~/.tmux/plugins/tpm/tpm'\nrun-shell '~/.tmux/plugins/tmux-scout/tmux-scout.tmux'\n")}
	getInfo := func(mode string) sessionInfo { return inspectSessionSetup(context.Background(), home, mode, cfg) }
	if got := getInfo("off").guide; got != "" {
		t.Fatal(got)
	}
	for _, lang := range []string{"zh", "en"} {
		t.Setenv("TMUX_NOTIFY_LANG", lang)
		info := getInfo("on")
		for _, preview := range []bool{true, false} {
			got := info.notice("on", preview, "")
			for _, want := range []string{"git clone https://github.com/tmux-plugins/tmux-resurrect ~/.tmux/plugins/tmux-resurrect", "run-shell '~/.tmux/plugins/tmux-resurrect/resurrect.tmux'", "tmux source-file ~/.tmux.conf"} {
				if !strings.Contains(got, want) || strings.Contains(got, "TPM") || strings.Contains(got, "Shift+i") {
					t.Fatal(got)
				}
			}
		}
	}
	if fileExists(filepath.Join(home, ".tmux")) || fileExists(cfg.path) {
		t.Fatal("guide modified files")
	}
	cfg.path = filepath.Join(home, ".config/tmux/tmux.conf")
	cfg.next = []byte("run-shell -b \"$HOME/.tmux/plugins/tpm/tpm\" # TPM\n")
	got := getInfo("on").guide
	if !strings.Contains(got, "set -g @plugin 'tmux-plugins/tmux-resurrect'") || !strings.Contains(got, "tmux source-file ~/.config/tmux/tmux.conf") || !strings.Contains(got, "Shift+i") || strings.Contains(got, "git clone") {
		t.Fatal(got)
	}
	script := filepath.Join(home, ".config/tmux/plugins/tmux-resurrect/resurrect.tmux")
	put(t, script, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	if got = getInfo("on").guide; strings.Contains(got, "git clone") || strings.Contains(got, "Shift+i") || !strings.Contains(got, "tmux source-file") {
		t.Fatal(got)
	}
	cfg.next = nil
	cfg.path = "/tmp/test folder/it's mine/tmux.conf"
	if got = getInfo("on").guide; strings.Contains(got, "git clone") || !strings.Contains(got, script) || !strings.Contains(got, "tmux source-file '/tmp/test folder/it'\\''s mine/tmux.conf'") {
		t.Fatal(got)
	}
}

func TestSessionInstallStepsLiveTPM(t *testing.T) {
	// The isolated server inherits the parent environment at startup.
	t.Setenv("TMUX_PLUGIN_MANAGER_PATH", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	ctx, call := configServer(t)
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	home := os.Getenv("HOME")
	cfg := change{path: filepath.Join(home, ".tmux.conf")}
	detect := func() sessionInfo { return inspectSessionSetup(ctx, home, "on", cfg) }
	call("bind-key", "F7", "run-shell", "/opt/tpm/bindings/install_plugins")
	if got := detect().guide; !strings.Contains(got, "F7") || !strings.Contains(got, "TPM") || strings.Contains(got, "git clone") {
		t.Fatal(got)
	}
	root := t.TempDir()
	script := filepath.Join(root, "tmux-resurrect", "resurrect.tmux")
	put(t, script, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(script, 0700); err != nil {
		t.Fatal(err)
	}
	call("set-environment", "-g", "TMUX_PLUGIN_MANAGER_PATH", root)
	if info := detect(); info.resurrectPath != script || strings.Contains(info.guide, "F7") {
		t.Fatal(info)
	}
	call("set", "-g", "@resurrect-save-script-path", "/bin/sh")
	call("set", "-g", "@resurrect-restore-script-path", "/bin/sh")
	if got := detect().guide; got != "" {
		t.Fatal(got)
	}
}
