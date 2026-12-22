package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func launcherRun(t *testing.T, args ...string) {
	t.Helper()
	if err := run(context.Background(), append([]string{"codex"}, args...)); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
}

func TestLauncherLifecycle(t *testing.T) {
	home, p := sandboxHome(t, "codex")
	state := filepath.Join(shareDir(home), "install.json")
	dir := filepath.Join(home, "my qwen")
	hooks := filepath.Join(dir, "hooks.json")
	const orig = `{"hooks":{"Stop":[{"hooks":[{"command":"personal"}]}]},"theme":"dark"}`
	put(t, hooks, orig)
	put(t, p["zshrc"], "# existing")
	mustSetup(t, "install", "--agents", "codex")
	before, primary := get(t, state), get(t, p["codex"])
	launcherRun(t, "add", "qwen-codex", "--home", dir, "--dry-run")
	if get(t, state) != before || get(t, hooks) != orig || strings.Contains(get(t, p["zshrc"]), "qwen-codex") {
		t.Fatal("preview wrote files")
	}
	launcherRun(t, "add", "qwen-codex", "--home", dir)
	after := get(t, state)
	launcherRun(t, "add", "qwen-codex", "--home", dir)
	if get(t, state) != after {
		t.Fatal("repeat addition changed record")
	}
	link := filepath.Join(home, "linked")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	launcherRun(t, "add", "codex-qwen", "--home", link)
	launcherRun(t, "add", "other-codex")
	launcherRun(t, "list")
	mustSetup(t, "install", "--upgrade")
	rc, installed := get(t, p["zshrc"]), get(t, hooks)
	if strings.Count(installed, "hook codex") != len(events["codex"]) || !strings.Contains(installed, "personal") || get(t, p["codex"]) != primary {
		t.Fatal("hooks duplicated or lost")
	}
	for _, name := range []string{"qwen-codex", "codex-qwen", "other-codex", "codex"} {
		if strings.Count(rc, launcherBlock("zshrc", name)) != 1 {
			t.Fatal(name, rc)
		}
	}
	launcherRun(t, "remove", "qwen-codex", "--dry-run")
	if get(t, p["zshrc"]) != rc {
		t.Fatal("preview changed aliases")
	}
	launcherRun(t, "remove", "qwen-codex")
	if get(t, hooks) != installed || strings.Contains(get(t, p["zshrc"]), "qwen-codex") {
		t.Fatal("shared home removed early")
	}
	launcherRun(t, "remove", "other-codex")
	if get(t, p["codex"]) != primary {
		t.Fatal("removed primary hooks")
	}
	launcherRun(t, "remove", "codex-qwen")
	if get(t, hooks) != orig || get(t, state) != before {
		t.Fatal("unregister did not restore original")
	}
	launcherRun(t, "add", "qwen-codex", "--home", dir)
	put(t, p["zshrc"], get(t, p["zshrc"])+"# later\n")
	put(t, hooks, strings.Replace(get(t, hooks), "dark", "light", 1))
	mustSetup(t, "uninstall")
	if get(t, p["zshrc"]) != "# existing\n# later\n" || !strings.Contains(get(t, hooks), "light") || hasHook([]byte(get(t, hooks)), "codex") {
		t.Fatal("user edits lost or managed settings remain")
	}
}

func TestLauncherShell(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			exe, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(err)
			}
			home, p := sandboxHome(t, "codex")
			t.Setenv("SHELL", exe)
			stub := filepath.Join(os.Getenv("PATH"), "qwen-codex")
			put(t, stub, "#!/bin/sh\nprintf '<%s>\\n' \"$@\"\n")
			if err := os.Chmod(stub, 0700); err != nil {
				t.Fatal(err)
			}
			mustSetup(t, "install", "--agents", "codex")
			launcherRun(t, "add", "qwen-codex", "--home", filepath.Join(home, "local"))
			rc := p[shell+"rc"]
			check := func(want string) {
				t.Helper()
				args := []string{"-ic", `qwen-codex resume "a b"`}
				if shell == "bash" {
					args = append([]string{"--noprofile", "--rcfile", rc}, args...)
				}
				cmd := exec.Command(exe, args...)
				cmd.Dir = home
				if b, err := cmd.Output(); err != nil || string(b) != want {
					t.Fatalf("got %q, want %q (%v)", b, want, err)
				}
			}
			const plain = "<resume>\n<a b>\n"
			check(plain)
			t.Setenv("TMUX", "socket,1,0")
			t.Setenv("TMUX_PANE", "%5")
			check("<-c>\n<tui.terminal_title=[\"spinner\",\"status\",\"thread-id\"]>\n" + plain)
			put(t, rc, "alias qwen-codex='qwen-codex --mine'\n"+get(t, rc))
			check("<--mine>\n" + plain)
			mustSetup(t, "uninstall")
			if get(t, rc) != "alias qwen-codex='qwen-codex --mine'\n" {
				t.Fatal("alias damaged")
			}
		})
	}
}

func TestLauncherSafety(t *testing.T) {
	home, p := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	state := filepath.Join(shareDir(home), "install.json")
	before, rc := get(t, state), get(t, p["zshrc"])
	dir := filepath.Join(home, "local")
	hooks := filepath.Join(dir, "hooks.json")
	put(t, hooks, "broken")
	for _, args := range [][]string{
		{"add", "test", "--home", dir}, {"add", "codex"}, {"add", "bad;echo"}, {"add", "/bin/bad"}, {"add", "bad\nname"},
		{"add", "bad", "--home", "relative"}, {"remove", "missing"},
	} {
		if err := codexCommand(context.Background(), args); err == nil {
			t.Fatal("accepted", args)
		}
		if get(t, state) != before || get(t, p["zshrc"]) != rc || get(t, hooks) != "broken" {
			t.Fatal("partial registration")
		}
	}
	put(t, hooks, "{}")
	launcherRun(t, "add", "local-codex", "--home", dir)
	var m manifest
	if err := json.Unmarshal([]byte(get(t, state)), &m); err != nil {
		t.Fatal(err)
	}
	for k, file := range m.Files {
		if strings.HasPrefix(k, "codex:") {
			file.Path = p["zshrc"]
			m.Files[k] = file
		}
	}
	m.Integrity = m.checksum()
	data, _ := json.Marshal(m)
	put(t, state, string(data))
	expectRefusal(t, p)
}

func TestLauncherDoctorAndTitles(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	home, p := sandboxHome(t, "codex", "local-codex")
	mustSetup(t, "install", "--agents", "codex")
	dir := filepath.Join(home, "local")
	launcherRun(t, "add", "local-codex", "--home", dir)
	const id = "11111111-1111-7111-8111-111111111111"
	const record = `{"id":"` + id + `","thread_name":"private task"}`
	put(t, filepath.Join(dir, "session_index.jsonl"), record)
	var titles codexTitles
	titles.load()
	if titles.lookup(id[:29]) != "private task" {
		t.Fatal("missing launcher title")
	}
	put(t, filepath.Join(filepath.Dir(p["codex"]), "session_index.jsonl"), record)
	titles.load()
	if titles.lookup(id) != "" || titles.lookup(id[:29]) != "" {
		t.Fatal("ambiguous match across homes")
	}
	put(t, filepath.Join(dir, "hooks.json"), "{}")
	var out strings.Builder
	if err := doctor(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	diagnoseTitles(setupStream(&out), "%4\t0\tcodex\t\t1.0\ts\tWorking | "+id+"\n%7\t0\tcodex\t\t2.0\ts\tprivate task | project", 0)
	for _, want := range []string{"Missing or unreadable", "Stop", "✓  s:1.0", "!  s:2.0", "RUN", "UNKNOWN", "tmux -S " + socketArgument(os.Getenv("TMUX_NOTIFY_SOCKET")) + " switch-client -t %7", "local-codex"} {
		if !strings.Contains(out.String(), want) {
			t.Fatal(out.String())
		}
	}
	if strings.Contains(out.String(), id) || strings.Contains(out.String(), "private task") {
		t.Fatal("private data in doctor")
	}
	mustSetup(t, "install", "--upgrade")
	if len(missingCodexHooks(filepath.Join(dir, "hooks.json"), p["binary"])) > 0 {
		t.Fatal("upgrade missed launcher hooks")
	}
	mustSetup(t, "uninstall")
}
