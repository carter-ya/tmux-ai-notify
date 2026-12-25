package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Reproduce an older install without depending on today's install defaults.
func legacyTitleInstall(t *testing.T, paths map[string]string) {
	t.Helper()
	var m manifest
	if err := json.Unmarshal([]byte(get(t, paths["state"])), &m); err != nil {
		t.Fatal(err)
	}
	// Legacy versions did not install a shell alias.
	for _, key := range codexShellFiles {
		if _, ok := m.Files[key]; ok {
			c, err := m.plan(key, paths[key], paths["binary"], true)
			if err != nil {
				t.Fatal(err)
			}
			if err := commit([]change{c}); err != nil {
				t.Fatal(err)
			}
			delete(m.Files, key)
		}
	}
	c, err := readChange(paths["title"])
	if err != nil {
		t.Fatal(err)
	}
	applied, err := editTitle(c.old, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !same(applied, c.old) {
		m.Files["title"] = ownedFile{Path: c.path, Original: c.old, Existed: c.old != nil, Digest: digest(applied)}
		put(t, c.path, string(applied))
	}
	m.Integrity = m.checksum()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, paths["state"], string(raw))
}

func TestUpgradeReleasesCodexTitle(t *testing.T) {
	const original = "[tui]\nterminal_title = ['model']\n"
	const edited = "[tui]\nterminal_title = ['project']\n"
	for _, tc := range []struct{ name, before, after string }{
		{"absent", "", ""},
		{"original", original, original},
		{"user-edited", original, edited},
		{"other-edits", original, original + "theme = 'custom'\n"},
		{"user-deleted", original, "[tui]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, p := sandboxHome(t, "codex")
			p["state"] = filepath.Join(shareDir(home), "install.json")
			if tc.before != "" {
				put(t, p["title"], tc.before)
			}
			mustSetup(t, "install", "--agents", "codex")
			if fileExists(p["title"]) != (tc.before != "") || tc.before != "" && get(t, p["title"]) != tc.before {
				t.Fatal("fresh install touched the global title")
			}
			legacyTitleInstall(t, p)
			switch tc.name {
			case "user-edited", "user-deleted":
				put(t, p["title"], tc.after)
			case "other-edits":
				put(t, p["title"], get(t, p["title"])+"theme = 'custom'\n")
			}
			old, state := get(t, p["title"]), get(t, p["state"])
			mustSetup(t, "install", "--upgrade", "--dry-run")
			if get(t, p["title"]) != old || get(t, p["state"]) != state {
				t.Fatal("preview performed migration")
			}
			mustSetup(t, "install", "--upgrade")
			if fileExists(p["title"]) != (tc.after != "") || tc.after != "" && get(t, p["title"]) != tc.after {
				t.Fatal("migration lost user settings")
			}
			if strings.Contains(get(t, p["state"]), `"title":`) {
				t.Fatal("kept legacy title backup after migration")
			}
			put(t, p["title"], old)
			mustSetup(t, "install", "--upgrade")
			mustSetup(t, "uninstall")
			if get(t, p["title"]) != old {
				t.Fatal("reclaimed user settings after migration")
			}
		})
	}
}

func TestHookDisplayNames(t *testing.T) {
	for _, agent := range agentNames {
		var out strings.Builder
		if err := hookConfig(agent, &out); err != nil {
			t.Fatal(err)
		}
		if agent != "codex" {
			if strings.Contains(out.String(), "statusMessage") {
				t.Fatalf("unexpected Codex field for %s", agent)
			}
			continue
		}
		var config struct {
			Hooks map[string][]struct {
				Hooks []struct{ StatusMessage string }
			}
		}
		if err := json.Unmarshal([]byte(out.String()), &config); err != nil {
			t.Fatal(err)
		}
		for _, event := range events[agent] {
			groups := config.Hooks[event]
			if len(groups) != 1 || len(groups[0].Hooks) != 1 {
				t.Fatal(event, groups)
			}
			name := groups[0].Hooks[0].StatusMessage
			if strings.ReplaceAll(name, " ", "") != "tmux-ai-notify·"+event {
				t.Fatal(event, name)
			}
		}
	}
}

func TestUpgradeUnnamedCodexHooks(t *testing.T) {
	home, p := sandboxHome(t, "codex", "claude")
	state := filepath.Join(shareDir(home), "install.json")
	const orig = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo hello"}]}]}}`
	put(t, p["codex"], orig)
	mustSetup(t, "install", "--agents", "codex", "--tab", "dot")

	// Simulate a checksummed v2 install predating program version tracking.
	var m manifest
	if err := json.Unmarshal([]byte(get(t, state)), &m); err != nil {
		t.Fatal(err)
	}
	rec := m.Files["codex"]
	legacy, err := editHooks(rec.Original, nil, "codex", p["binary"], replayLegacyHooks)
	if err != nil {
		t.Fatal(err)
	}
	put(t, p["codex"], string(legacy))
	rec.Digest = digest(legacy)
	m.Files["codex"] = rec
	m.AppVersion = ""
	m.Integrity = m.checksum()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, state, string(raw))
	mustSetup(t, "install", "--upgrade", "--dry-run")
	if get(t, state) != string(raw) || get(t, p["codex"]) != string(legacy) {
		t.Fatal("dry run wrote files")
	}
	mustSetup(t, "install", "--upgrade")
	updated := get(t, state)
	if err := json.Unmarshal([]byte(updated), &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != 2 || m.AppVersion != appVersion || m.AppVersion == "" || m.Integrity != m.checksum() || m.Tab != "dot" || fileExists(p["claude"]) {
		t.Fatal("upgrade changed integration scope or failed to record the program version")
	}
	expected, err := editHooks([]byte(orig), nil, "codex", p["binary"], installHooks)
	if err != nil || get(t, p["codex"]) != string(expected) {
		t.Fatalf("upgrade differs from clean install: %v", err)
	}
	mustSetup(t, "install", "--upgrade")
	if get(t, state) != updated || get(t, p["codex"]) != string(expected) {
		t.Fatal("non-idempotent upgrade")
	}
	mustSetup(t, "uninstall")
	if get(t, p["codex"]) != orig {
		t.Fatal("lost original settings")
	}
}

func TestUpgradeRespectsUserHookEdits(t *testing.T) {
	const exe = "/test/tmux-ai-notify"
	legacy, err := editHooks(nil, nil, "codex", exe, replayLegacyHooks)
	if err != nil {
		t.Fatal(err)
	}
	custom := strings.Replace(string(legacy), `"timeout": 2`, `"timeout": 3, "statusMessage": "my hook"`, 1)
	custom = strings.Replace(custom, `"hooks": {`, `"description": "keep", "hooks": {`, 1)
	for _, op := range []hookOperation{installHooks, removeHooks} {
		got, err := editHooks([]byte(custom), nil, "codex", exe, op)
		if err != nil {
			t.Fatal(err)
		}
		want := len(events["codex"])
		if op == removeHooks {
			want = 1
		}
		if strings.Count(string(got), "hook codex") != want || !strings.Contains(string(got), "my hook") || !strings.Contains(string(got), "keep") {
			t.Fatal(string(got))
		}
	}
	// Matching entries in the original backup never become owned.
	for _, op := range []hookOperation{installHooks, removeHooks} {
		got, err := editHooks(legacy, legacy, "codex", exe, op)
		if err != nil || !reflect.DeepEqual(got, legacy) {
			t.Fatal("modified original hook", err)
		}
	}
}

func TestUpgradeRequiresExistingInstallation(t *testing.T) {
	home, _ := sandboxHome(t, "codex")
	for _, args := range [][]string{{"install", "--upgrade"}, {"install", "--upgrade", "--agents", "codex"}} {
		if err := setup(context.Background(), args); err == nil {
			t.Fatal("expected refusal", args)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
}

func TestUpgradeAgyQuestionHooks(t *testing.T) {
	home, paths := sandboxHome(t, "agy")
	state := filepath.Join(shareDir(home), "install.json")
	const original = `{"other":{"PreToolUse":[{"matcher":"run_command","hooks":[{"command":"echo test","type":"command"}]}]}}`
	put(t, paths["agy"], original)
	mustSetup(t, "install", "--agents", "agy")
	current := get(t, paths["agy"])
	var hooks map[string]map[string][]map[string]any
	if err := json.Unmarshal([]byte(current), &hooks); err != nil {
		t.Fatal(err)
	}
	group := hooks["tmux-ai-notify"]
	for _, event := range []string{"PreToolUse", "PostToolUse"} {
		items := group[event]
		if len(items) != 1 || items[0]["matcher"] != "^ask_question$" {
			t.Fatalf("%s matcher: %v", event, items)
		}
		handlers := items[0]["hooks"].([]any)
		if len(handlers) != 1 || handlers[0].(map[string]any)["command"] != hookCommand("agy", paths["binary"]) {
			t.Fatalf("%s handler: %v", event, handlers)
		}
		delete(group, event)
	}
	// Recreate a v1 manifest and its original three flat handlers. The
	// upgrade must validate that exact old digest before adding matchers.
	for _, event := range []string{"SessionStart", "PreInvocation", "Stop"} {
		if group[event][0]["command"] != hookCommand("agy", paths["binary"]) {
			t.Fatal(group[event])
		}
	}
	old, err := json.MarshalIndent(hooks, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	old = append(old, '\n')
	var m manifest
	if err := json.Unmarshal([]byte(get(t, state)), &m); err != nil {
		t.Fatal(err)
	}
	m.Version, m.Integrity, m.AppVersion = 1, "", ""
	rec := m.Files["agy"]
	rec.Digest = digest(old)
	m.Files["agy"] = rec
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, state, string(raw))
	put(t, paths["agy"], string(old))
	mustSetup(t, "install", "--upgrade", "--dry-run")
	if get(t, paths["agy"]) != string(old) {
		t.Fatal("preview changed agy hooks")
	}
	for i := 0; i < 2; i++ {
		mustSetup(t, "install", "--upgrade")
		if got := get(t, paths["agy"]); got != current {
			t.Fatalf("unexpected agy upgrade: %s", got)
		}
	}
	mustSetup(t, "uninstall")
	if get(t, paths["agy"]) != original {
		t.Fatal("lost previous agy settings")
	}
}
