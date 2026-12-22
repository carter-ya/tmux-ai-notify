package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherDoesNotReviveBashProfile(t *testing.T) {
	_, paths := sandboxHome(t, "codex")
	t.Setenv("SHELL", "/bin/bash")
	old := paths["bash_profile"]
	put(t, old, "# old login file\n")
	mustSetup(t, "install", "--agents", "codex")
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	const profile = "# new login file\n"
	put(t, paths["profile"], profile)
	check := func(want string) {
		t.Helper()
		if _, err := os.Lstat(old); !os.IsNotExist(err) {
			t.Fatalf("deleted .bash_profile was recreated: %v", err)
		}
		if got := get(t, paths["profile"]); got != want {
			t.Fatalf("unexpected .profile: %q", got)
		}
	}
	launcherRun(t, "add", "qwen-codex")
	check(profile + codexBashProfileBlock + launcherBlock("profile", "qwen-codex"))
	launcherRun(t, "remove", "qwen-codex")
	check(profile + codexBashProfileBlock)
	mustSetup(t, "uninstall")
	check(profile)
}

func TestLauncherRejectsShellKeywords(t *testing.T) {
	home, paths := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	state := filepath.Join(shareDir(home), "install.json")
	original, rc := get(t, state), get(t, paths["zshrc"])
	for _, name := range strings.Fields("do if in while function coproc repeat end foreach nocorrect export typeset alias") {
		if err := codexCommand(context.Background(), []string{"add", name}); err == nil {
			t.Fatalf("accepted shell keyword %q", name)
		}
	}
	if get(t, state) != original || get(t, paths["zshrc"]) != rc {
		t.Fatal("rejected launcher changed the installation")
	}
}

func TestLauncherCanRemoveLegacyKeyword(t *testing.T) {
	home, paths := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	state := filepath.Join(shareDir(home), "install.json")
	rc := get(t, paths["zshrc"])
	// Reproduce an older install that registered a Zsh keyword.
	launcherRun(t, "add", "old-codex")
	var m manifest
	if err := json.Unmarshal([]byte(get(t, state)), &m); err != nil {
		t.Fatal(err)
	}
	m.Launchers["do"] = m.Launchers["old-codex"]
	delete(m.Launchers, "old-codex")
	record := m.Files["zshrc"]
	legacy := rc + launcherBlock("zshrc", "do")
	put(t, record.Path, legacy)
	record.Digest = digest([]byte(legacy))
	m.Files["zshrc"] = record
	m.Integrity = m.checksum()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, state, string(data))

	t.Setenv("SHELL", "/bin/bash")
	if err := setup(context.Background(), []string{"install", "--upgrade"}); err == nil || fileExists(paths["bashrc"]) {
		t.Fatal("upgrade allowed a legacy keyword in a new shell")
	}
	launcherRun(t, "remove", "do")
	if get(t, record.Path) != rc {
		t.Fatal("legacy keyword block was not removed")
	}
	mustSetup(t, "uninstall")
}
