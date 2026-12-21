package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sandboxHome(t *testing.T, agents ...string) (string, map[string]string) {
	t.Helper()
	tmuxPath, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux not installed")
	}
	home := isolated(t)
	commands := t.TempDir()
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("ZDOTDIR", home)
	for _, key := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME", "TMUX", "TMUX_PANE"} {
		t.Setenv(key, "")
	}
	t.Setenv("TMUX_NOTIFY_SOCKET", filepath.Join(home, "absent"))
	t.Setenv("PATH", commands)
	if err := os.Symlink(tmuxPath, filepath.Join(commands, "tmux")); err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		if err := os.Symlink("/bin/sh", filepath.Join(commands, a)); err != nil {
			t.Fatal(err)
		}
	}
	return home, configPaths(home)
}

func put(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}
func get(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func mustSetup(t *testing.T, args ...string) {
	t.Helper()
	if err := setup(context.Background(), args); err != nil {
		t.Fatal(err)
	}
}

func TestAgentSelection(t *testing.T) {
	home, p := sandboxHome(t, "codex", "agy")
	for _, tc := range []struct {
		request, input string
		want           []string
	}{
		{"", "2\n", []string{"agy"}},
		{"", "1，2\n", []string{"codex", "agy"}},
		{"", "\n", nil},
		{"all", "", []string{"codex", "agy"}},
		{"claude,codex,codex", "", []string{"codex"}},
	} {
		got, err := selectAgents(context.Background(), tc.request, nil, strings.NewReader(tc.input), io.Discard)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("%v: %v %v", tc, got, err)
		}
	}
	mustSetup(t, "install", "--agents", "claude")
	mustSetup(t, "install", "--agents", "all", "--dry-run")
	if items, _ := os.ReadDir(home); len(items) != 0 {
		t.Fatal(items)
	}
	put(t, p["claude"], "invalid existing settings")
	put(t, p["agy"], "leave this unselected agent alone")
	mustSetup(t, "install", "--agents", "claude,codex")
	if get(t, p["agents"]) != "codex\n" || get(t, p["claude"]) != "invalid existing settings" || get(t, p["agy"]) != "leave this unselected agent alone" {
		t.Fatal("unexpected change")
	}
	mustSetup(t, "uninstall")
	for _, k := range []string{"binary", "agents", "tmux", "codex", "title", "snippet", "zshrc"} {
		if fileExists(p[k]) {
			t.Fatal(k)
		}
	}
}

// Run the other terminal's command exactly when the prompt reads its reply.
type agentReply func() string

func (reply agentReply) Read(p []byte) (int, error) {
	return copy(p, reply()), io.EOF
}

func TestInstallManifestChangedDuringSelection(t *testing.T) {
	for _, action := range []string{"uninstall", "update", "create"} {
		t.Run(action, func(t *testing.T) {
			home, paths := sandboxHome(t, "claude")
			state := filepath.Join(shareDir(home), "install.json")
			if action != "create" {
				mustSetup(t, "install", "--agents", "claude")
			}
			var latest string
			input := agentReply(func() string {
				if action == "uninstall" {
					mustSetup(t, "uninstall")
				} else {
					mustSetup(t, "install", "--agents", "claude", "--tab", "off")
					latest = get(t, state)
				}
				return "claude\n"
			})
			err := setupWithInput(context.Background(), []string{"install"}, input)
			if err == nil || !strings.Contains(err.Error(), "install.json 已被其他进程修改") {
				t.Fatalf("expected concurrent manifest change, got %v", err)
			}
			if action == "uninstall" {
				if fileExists(shareDir(home)) || fileExists(paths["binary"]) || fileExists(paths["claude"]) {
					t.Fatal("stale install recreated uninstalled files")
				}
			} else if get(t, state) != latest || !strings.Contains(get(t, paths["snippet"]), "@tn_tab off") {
				t.Fatal("stale install overwrote concurrent installation")
			}
		})
	}
}

func TestInstallLifecycle(t *testing.T) {
	home, p := sandboxHome(t, "codex", "claude", "agy")
	original := map[string]string{
		"tmux":   "# My setup\nset -g mouse on",
		"codex":  `{"hooks":{"Stop":[{"hooks":[{"command":"previous"}]}]}}`,
		"title":  "# custom\n[tui] # here\nterminal_title = [\n 'model',\n 'status'\n]\nother = true\n",
		"claude": `{"theme":"dark","n":9007199254740993}`,
		"agy":    `{"existing":{"Stop":[]}}`,
	}
	for k, v := range original {
		put(t, p[k], v)
	}
	mustSetup(t, "install", "--agents", "all", "--tab", "color")
	if !strings.Contains(get(t, p["codex"]), "previous") || !strings.Contains(get(t, p["snippet"]), "@tn_tab color") {
		t.Fatal("lost original hook or incorrect mode")
	}
	state := filepath.Join(shareDir(home), "install.json")
	before := get(t, state)
	mustSetup(t, "install", "--agents", "all")
	if get(t, state) != before {
		t.Fatal("installation is not idempotent")
	}
	for k := range original {
		if s := get(t, p[k]); strings.Count(s, "tmux-notify") < 1 && k != "title" {
			t.Fatal(k, s)
		}
	}
	if err := os.Remove(filepath.Join(os.Getenv("PATH"), "codex")); err != nil {
		t.Fatal(err)
	}
	mustSetup(t, "uninstall")
	mustSetup(t, "uninstall")
	for k, v := range original {
		if got := get(t, p[k]); got != v {
			t.Fatalf("%s: %q", k, got)
		}
	}
	if fileExists(state) {
		t.Fatal("install manifest left behind")
	}
}

func TestUserEditsSurvive(t *testing.T) {
	_, p := sandboxHome(t, "codex", "claude")
	put(t, p["title"], "[tui]\nterminal_title = ['model']\n")
	mustSetup(t, "install", "--agents", "codex")
	mustSetup(t, "install", "--agents", "claude")
	put(t, p["tmux"], get(t, p["tmux"])+"# later\n")
	put(t, p["title"], get(t, p["title"])+"theme = 'new'\n")
	put(t, p["claude"], strings.Replace(get(t, p["claude"]), "{", "{\"theme\":\"light\",", 1))
	mustSetup(t, "install", "--agents", "claude")
	mustSetup(t, "uninstall")
	if get(t, p["tmux"]) != "# later\n" {
		t.Fatal("lost tmux edit")
	}
	if v := get(t, p["title"]); !strings.Contains(v, "model") || !strings.Contains(v, "theme = 'new'") || strings.Contains(v, "thread-id") {
		t.Fatal(v)
	}
	if v := get(t, p["claude"]); !strings.Contains(v, "light") || strings.Contains(v, "tmux-notify") {
		t.Fatal(v)
	}
}

func TestInstallRefusesPartialChanges(t *testing.T) {
	_, p := sandboxHome(t, "codex", "claude")
	put(t, p["claude"], "not JSON")
	if err := setup(context.Background(), []string{"install", "--agents", "all"}); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	for _, k := range []string{"title", "codex", "binary", "tmux", "snippet"} {
		if fileExists(p[k]) {
			t.Fatal(k)
		}
	}
	put(t, p["tmux"], "before")
	a, _ := readChange(p["tmux"])
	b, _ := readChange(p["claude"])
	a.next = []byte("after")
	put(t, p["claude"], "concurrent update")
	for _, next := range [][]byte{[]byte("other"), b.old} {
		b.next = next
		if err := commit([]change{a, b}); err == nil || get(t, p["tmux"]) != "before" || get(t, p["claude"]) != "concurrent update" {
			t.Fatalf("rollback failed for planned content %q", next)
		}
	}
}

func TestTab(t *testing.T) {
	if tabMode("auto", "iTerm.app") != "title+dot" || tabMode("auto", "WarpTerminal") != "title" || tabMode("auto", "xterm") != "title" {
		t.Fatal("terminal detection")
	}
	for _, tc := range []struct{ states, want string }{
		{"done idle", "done"}, {"done unknown", ""}, {"done run", "run"}, {"error done", "attention"}, {"wait run", "attention"}, {"idle", ""},
	} {
		var m machine
		for _, s := range strings.Fields(tc.states) {
			m.data.Panes = append(m.data.Panes, Pane{State: s})
		}
		if got := tabSignal([]machine{m}); got != tc.want {
			t.Errorf("%v got %q", tc, got)
		}
	}
	if tabSequence("color", "", "") != "\x1b]1337;SetColors=tab=default\a" || tabSequence("dot", "attention", "") != "\x1b]21337;indicator=#E05252\a" {
		t.Fatal("escape sequence")
	}
}
