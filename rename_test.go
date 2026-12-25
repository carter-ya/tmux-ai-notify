package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Rebuild a v0.8.3 record without shipping an old executable in the tests.
func previousInstall(t *testing.T) (string, map[string]string, map[string]string) {
	t.Helper()
	home, current := sandboxHome(t, "codex", "claude", "agy")
	put(t, current["claude"], `{"theme":"dark"}`)
	mustSetup(t, "install", "--agents", "all", "--tab", "dot", "--sessions", "on", "--desktop", "on")
	if err := codexCommand(context.Background(), []string{"add", "devcodex", "--home", filepath.Join(home, "second")}); err != nil {
		t.Fatal(err)
	}
	m, state, err := loadInstallation(home, current, false)
	if err != nil {
		t.Fatal(err)
	}
	prev := oldPaths(home)
	for k, r := range m.Files {
		if strings.HasPrefix(k, "codex:") {
			prev[k] = r.Path
		}
		data := "previous binary"
		if k != "binary" {
			data = oldText(get(t, r.Path))
		}
		if dedicatedFile(k) {
			if err := os.Remove(r.Path); err != nil {
				t.Fatal(err)
			}
		}
		r.Path = prev[k]
		put(t, r.Path, data)
		r.Digest = digest([]byte(data))
		m.Files[k] = r
	}
	if err := os.Remove(state.path); err != nil {
		t.Fatal(err)
	}
	m.AppVersion = "0.8.3"
	m.Integrity = m.checksum()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	prev["state"] = filepath.Join(oldShareDir(home), "install.json")
	put(t, prev["state"], string(raw))
	return home, prev, current
}

func TestRenameUpgrade(t *testing.T) {
	home, prev, next := previousInstall(t)
	const user = "# keep tmux-notify in this comment\n"
	for _, k := range []string{"tmux", "zshrc"} {
		put(t, prev[k], get(t, prev[k])+user)
	}
	if err := os.Remove(filepath.Join(os.Getenv("PATH"), "agy")); err != nil {
		t.Fatal(err)
	}
	before := get(t, prev["state"])
	mustSetup(t, "install", "--upgrade", "--dry-run")
	if get(t, prev["state"]) != before || fileExists(next["binary"]) {
		t.Fatal("preview changed installation")
	}
	mustSetup(t, "install", "--upgrade")
	for _, k := range []string{"state", "agents", "snippet", "binary"} {
		if fileExists(prev[k]) {
			t.Fatal("old file remains", k)
		}
	}
	m, _, err := loadInstallation(home, next, false)
	if err != nil || m.Tab != "dot" || m.Sessions != "on" || m.Desktop != "on" || len(m.Launchers) != 1 {
		t.Fatal("lost preferences or launcher", err)
	}
	for _, k := range append([]string{"codex", "claude", "agy"}, extraHookKeys(m.Launchers, next)...) {
		if data := get(t, next[k]); !strings.Contains(data, appName) || strings.Contains(data, oldName) {
			t.Fatal("hook did not migrate", k)
		}
	}
	mustSetup(t, "install", "--upgrade")
	mustSetup(t, "uninstall")
	if get(t, next["tmux"]) != user || get(t, next["zshrc"]) != user || get(t, next["claude"]) != `{"theme":"dark"}` {
		t.Fatal("uninstall lost user edits or original configuration")
	}
}

func TestRenameConflict(t *testing.T) {
	_, prev, next := previousInstall(t)
	put(t, next["binary"], "unrelated")
	if err := setup(context.Background(), []string{"install", "--upgrade"}); err == nil {
		t.Fatal("accepted unrelated binary")
	}
	if get(t, next["binary"]) != "unrelated" || get(t, prev["binary"]) != "previous binary" {
		t.Fatal("overwrote a binary")
	}
	mustSetup(t, "uninstall")
	if fileExists(prev["state"]) || fileExists(prev["binary"]) || get(t, next["binary"]) != "unrelated" {
		t.Fatal("uninstall did not respect ownership")
	}
}
