package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const pluginLine = "set -g @plugin 'carter-ya/tmux-ai-notify'\n"

func TestTPMDoesNotOwnUserConfig(t *testing.T) {
	home, paths := sandboxHome(t, "codex")
	cfg := filepath.Join(home, "dotfiles", "tmux.conf")
	put(t, cfg, pluginLine)
	if err := os.Symlink(cfg, paths["tmux"]); err != nil {
		t.Fatal(err)
	}
	mustSetup(t, "install", "--tpm", "--agents", "codex", "--tab", "dot")
	mustSetup(t, "install", "--sessions", "on")
	mustSetup(t, "install", "--upgrade")
	m, _, err := loadInstallation(home, paths, false)
	if err != nil || !m.TPM || m.Tab != "dot" || m.Sessions != "on" {
		t.Fatalf("lost TPM preferences: %v", err)
	}
	if _, owns := m.Files["tmux"]; owns || !strings.HasPrefix(get(t, paths["snippet"]), "# tmux-ai-notify TPM "+appVersion+"\n") {
		t.Fatal("TPM must be the only loader")
	}
	mustSetup(t, "uninstall")
	if target, err := os.Readlink(paths["tmux"]); err != nil || target != cfg || get(t, cfg) != pluginLine || fileExists(paths["snippet"]) || fileExists(paths["codex"]) {
		t.Fatal("uninstall damaged dotfiles or left managed files")
	}
}

func TestTPMLoaderSwitch(t *testing.T) {
	_, paths := sandboxHome(t, "claude")
	mustSetup(t, "install", "--agents", "claude")
	put(t, paths["tmux"], tmuxBlock+pluginLine)
	mustSetup(t, "install", "--tpm", "--upgrade", "--dry-run")
	if get(t, paths["tmux"]) != tmuxBlock+pluginLine {
		t.Fatal("preview modified loader")
	}
	mustSetup(t, "install", "--tpm", "--upgrade")
	if get(t, paths["tmux"]) != pluginLine {
		t.Fatal("standalone block was not retired")
	}
	mustSetup(t, "install", "--tpm=false", "--upgrade")
	if get(t, paths["tmux"]) != pluginLine+tmuxBlock {
		t.Fatal("did not restore standalone loader")
	}
	mustSetup(t, "uninstall")
	if get(t, paths["tmux"]) != pluginLine {
		t.Fatal("lost plugin declaration")
	}
}

func TestTPMFirstLoad(t *testing.T) {
	ctx, call := configServer(t)
	home := os.Getenv("HOME")
	t.Setenv("TMUX", os.Getenv("TMUX_NOTIFY_SOCKET")+",0,0")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	dir := t.TempDir()
	if err := os.Symlink("/bin/sh", filepath.Join(dir, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	load := func() {
		t.Helper()
		if b, err := exec.Command("./tmux-ai-notify.tmux").CombinedOutput(); err != nil {
			t.Fatalf("plugin load: %v %s", err, b)
		}
	}
	call("bind-key", "N", "display-message", "mine")
	load()
	if !strings.Contains(currentBinding(ctx), "mine") {
		t.Fatal("overwrote user binding")
	}
	call("unbind-key", "N")
	load()
	load()
	if !strings.Contains(currentBinding(ctx), "tpm.sh") || fileExists(shareDir(home)) {
		t.Fatal("expected a setup binding and no installation")
	}
	mustSetup(t, "install", "--tpm", "--agents", "claude")
	load()
	load()
	if !strings.Contains(currentBinding(ctx), "tmux-ai-notify choose") || strings.Count(call("show", "-gv", "status-right"), "tmux-ai-notify status") != 1 {
		t.Fatal("missing panel or duplicate status")
	}
	mustSetup(t, "uninstall")
	if currentBinding(ctx) != "" || fileExists(filepath.Join(home, ".tmux.conf")) {
		t.Fatal("uninstall left a binding or config")
	}
}
