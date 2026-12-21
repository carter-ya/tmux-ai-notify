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
			if strings.ReplaceAll(name, " ", "") != "tmux-notify·"+event {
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
	const exe = "/test/tmux-notify"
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
