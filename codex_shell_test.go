package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexShellTitleScope(t *testing.T) {
	for _, shell := range []string{"zsh", "bash"} {
		t.Run(shell, func(t *testing.T) {
			exe, err := exec.LookPath(shell)
			if err != nil {
				t.Skip("shell unavailable")
			}
			home, p := sandboxHome(t, "codex")
			t.Setenv("SHELL", exe)
			bin := t.TempDir()
			stub := filepath.Join(bin, "codex")
			put(t, stub, "#!/bin/sh\nprintf '<%s>\\n' \"$@\"\n")
			if err := os.Chmod(stub, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			rc := p[shell+"rc"]
			block := codexShellBlock
			put(t, rc, "# personal")
			if shell == "bash" {
				block = codexBashrcBlock
				put(t, p["bash_login"], "# login\n")
			}
			mustSetup(t, "install", "--agents", "codex")
			mustSetup(t, "install", "--upgrade")
			if strings.Count(get(t, rc), block) != 1 || fileExists(p["title"]) {
				t.Fatal("unexpected shell or Codex configuration")
			}
			if shell == "bash" && (fileExists(p["bash_profile"]) || fileExists(p["profile"]) ||
				!strings.Contains(get(t, p["bash_login"]), codexBashProfileBlock)) {
				t.Fatal("did not use the active Bash login file")
			}
			run := func(want string) {
				t.Helper()
				args := []string{"-ic", `codex resume --last "a b"`}
				if shell == "bash" {
					args = append([]string{"--noprofile", "--rcfile", rc}, args...)
				}
				cmd := exec.Command(exe, args...)
				cmd.Dir = home
				got, err := cmd.Output()
				if err != nil || string(got) != want {
					t.Fatalf("codex argv: %q, want %q (%v)", got, want, err)
				}
			}
			const plain = "<resume>\n<--last>\n<a b>\n"
			run(plain)
			t.Setenv("TMUX", "/tmp/test,1,0")
			run(plain)
			t.Setenv("TMUX_PANE", "%1")
			run("<-c>\n<tui.terminal_title=[\"spinner\",\"status\",\"thread-id\"]>\n" + plain)
			for _, custom := range []string{"alias codex='codex --custom'", "codex() { command codex --custom \"$@\"; }"} {
				put(t, rc, custom+"\n"+block)
				run("<--custom>\n" + plain)
			}
			put(t, rc, "# personal\n"+block+"# added later\n")
			mustSetup(t, "uninstall")
			if get(t, rc) != "# personal\n# added later\n" ||
				shell == "bash" && get(t, p["bash_login"]) != "# login\n" {
				t.Fatal("did not preserve personal startup files")
			}
			run(plain)
		})
	}
}

func checkBashLogin(t *testing.T, bash, profile, want string) {
	t.Helper()
	// Keep login_shell set, but avoid /etc/profile and its changes to HOME.
	cmd := exec.Command(bash, "--noprofile", "--norc", "-lic", ". \"$1\"\ntype -t codex", "bash", profile)
	cmd.Dir = filepath.Dir(profile)
	if out, err := cmd.Output(); err != nil || string(out) != "finished\n"+want+"\n" {
		t.Fatalf("login profile: %q, want completed profile and %s (%v)", out, want, err)
	}
}

func TestCodexBashLoginProfile(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash unavailable")
	}
	for _, name := range []string{"bash_profile", "bash_login", "profile"} {
		t.Run(name, func(t *testing.T) {
			_, paths := sandboxHome(t, "codex")
			t.Setenv("SHELL", bash)
			t.Setenv("TMUX", "/tmp/test,1,0")
			t.Setenv("TMUX_PANE", "%1")
			const source = ". \"$HOME/.bashrc\"\n"
			const tail = "echo finished\n"
			profile := source + "codex() { echo custom; }\n" + tail
			put(t, paths[name], profile)
			mustSetup(t, "install", "--agents", "codex")
			checkBashLogin(t, bash, paths[name], "function")
			put(t, paths[name], source+tail+codexBashProfileBlock)
			checkBashLogin(t, bash, paths[name], "alias")
		})
	}
}

func legacyShellInstall(t *testing.T, home, key, block string) {
	t.Helper()
	state := filepath.Join(shareDir(home), "install.json")
	var m manifest
	if err := json.Unmarshal([]byte(get(t, state)), &m); err != nil {
		t.Fatal(err)
	}
	rec := m.Files[key]
	data, err := editBlock(rec.Original, block, false)
	if err != nil {
		t.Fatal(err)
	}
	put(t, rec.Path, string(data))
	rec.Digest = digest(data)
	m.Files[key] = rec
	m.Integrity = m.checksum()
	data, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, state, string(data))
}

func TestCodexBashProfileShadowed(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash unavailable")
	}
	home, paths := sandboxHome(t, "codex")
	t.Setenv("SHELL", bash)
	t.Setenv("TMUX", "/tmp/test,1,0")
	t.Setenv("TMUX_PANE", "%1")
	const original = ". \"$HOME/.bashrc\"\n"
	const outer = ". \"$HOME/.profile\"\ncodex() { echo custom; }\necho finished\n"
	put(t, paths["profile"], original)
	mustSetup(t, "install", "--agents", "codex")
	put(t, paths["bash_profile"], outer)
	checkBashLogin(t, bash, paths["bash_profile"], "function")

	legacyShellInstall(t, home, "profile", strings.Replace(codexShellBlock, `\"spinner\",`, "", 1))
	mustSetup(t, "install", "--upgrade")
	checkBashLogin(t, bash, paths["bash_profile"], "function")
	mustSetup(t, "uninstall")
	if get(t, paths["profile"]) != original || get(t, paths["bash_profile"]) != outer {
		t.Fatal("did not restore both Bash profiles")
	}
}

func TestCodexBashrcUpgrade(t *testing.T) {
	home, paths := sandboxHome(t, "codex")
	t.Setenv("SHELL", "/bin/bash")
	const original = "# personal\n"
	put(t, paths["bashrc"], original)
	mustSetup(t, "install", "--agents", "codex")
	// Reproduce the previous install and a later, unrelated user edit.
	legacy := strings.Replace(codexShellBlock, `\"spinner\",`, "", 1)
	legacyShellInstall(t, home, "bashrc", legacy)
	const extra = "# added later\n"
	put(t, paths["bashrc"], original+legacy+extra)
	mustSetup(t, "install", "--upgrade")
	if get(t, paths["bashrc"]) != original+codexBashrcBlock+extra {
		t.Fatal("did not migrate only the managed block")
	}
	mustSetup(t, "uninstall")
	if get(t, paths["bashrc"]) != original+extra {
		t.Fatal("lost user edits after migration")
	}

	// The same text supplied by the user on a fresh install is not legacy.
	mustSetup(t, "install", "--agents", "codex")
	custom := original + extra + legacy
	put(t, paths["bashrc"], custom)
	mustSetup(t, "install", "--upgrade")
	if get(t, paths["bashrc"]) != custom {
		t.Fatal("replaced a user-modified alias")
	}
	mustSetup(t, "uninstall")
	if get(t, paths["bashrc"]) != custom {
		t.Fatal("removed a user-modified alias")
	}
}

func TestCodexActivityUpgrade(t *testing.T) {
	for _, shell := range []string{"zsh", "bash"} {
		t.Run(shell, func(t *testing.T) {
			home, paths := sandboxHome(t, "codex")
			t.Setenv("SHELL", "/bin/"+shell)
			keys := []string{shell + "rc"}
			if shell == "bash" {
				keys = append(keys, "profile")
			}
			mustSetup(t, "install", "--agents", "codex")
			for _, key := range keys {
				old := strings.Replace(codexBlock(key), `\"spinner\",`, "", 1)
				legacyShellInstall(t, home, key, old)
				put(t, paths[key], old+"# personal\n")
			}
			mustSetup(t, "install", "--upgrade")
			mustSetup(t, "install", "--upgrade")
			for _, key := range keys {
				if get(t, paths[key]) != codexBlock(key)+"# personal\n" {
					t.Fatalf("failed to update %s", key)
				}
			}
			mustSetup(t, "uninstall")
			for _, key := range keys {
				if get(t, paths[key]) != "# personal\n" {
					t.Fatalf("lost personal edits in %s", key)
				}
			}
		})
	}
}
