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

// Exercise both commands and verify that neither changes any managed file.
func expectRefusal(t *testing.T, paths map[string]string) {
	t.Helper()
	before := map[string]string{}
	for _, path := range paths {
		if fileExists(path) {
			before[path] = get(t, path)
		}
	}
	for _, args := range [][]string{{"uninstall"}, {"install", "--agents", "all"}} {
		if err := setup(context.Background(), args); err == nil {
			t.Fatalf("unexpected success: %v", args)
		}
		for _, path := range paths {
			v, ok := before[path]
			if ok != fileExists(path) || (ok && get(t, path) != v) {
				t.Fatalf("%s changed during %v", path, args)
			}
		}
	}
}

func TestManifestDamage(t *testing.T) {
	home, p := sandboxHome(t, "claude", "codex")
	p["state"] = filepath.Join(shareDir(home), "install.json")
	p["other"] = filepath.Join(home, "personal.json")
	put(t, p["other"], "personal data")
	put(t, p["claude"], `{"theme":"dark"}`)
	put(t, p["title"], "[tui]\nterminal_title = ['model']\n")
	mustSetup(t, "install", "--agents", "all")
	legacyTitleInstall(t, p)
	initial := get(t, p["state"])
	for _, field := range []string{"Original", "Existed", "Digest", "Path", "wrong-path", "missing-agent", "missing-snippet", "wrong-backup", "missing-title", "missing-backup-new-file", "original-on-new-file", "false-existed", "bad-hex"} {
		t.Run(field, func(t *testing.T) {
			var m map[string]any
			if err := json.Unmarshal([]byte(initial), &m); err != nil {
				t.Fatal(err)
			}
			files := m["Files"].(map[string]any)
			claude := files["claude"].(map[string]any)
			switch field {
			case "wrong-path":
				claude["Path"] = p["other"]
			case "missing-agent":
				delete(files, "claude")
			case "missing-snippet":
				delete(files, "snippet")
			case "wrong-backup":
				claude["Original"] = "e30="
			case "missing-title":
				delete(files, "title")
			case "missing-backup-new-file":
				delete(files["codex"].(map[string]any), "Original")
			case "original-on-new-file":
				files["codex"].(map[string]any)["Original"] = "e30="
			case "false-existed":
				claude["Existed"] = false
			case "bad-hex":
				claude["Digest"] = "oops"
			default:
				delete(claude, field)
			}
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			put(t, p["state"], string(raw))
			expectRefusal(t, p)
		})
	}
}
func TestMissingRecord(t *testing.T) {
	home, p := sandboxHome(t, "claude")
	p["state"] = filepath.Join(shareDir(home), "install.json")
	mustSetup(t, "install", "--agents", "all")
	for _, k := range []string{"state", "binary", "agents", "snippet", "tmux"} {
		if err := os.Remove(p[k]); err != nil {
			t.Fatal(err)
		}
		expectRefusal(t, p)
	}
}
func TestCodexUserTitleOnReinstall(t *testing.T) {
	for _, original := range []string{"['model']", "['status','thread-id']"} {
		_, p := sandboxHome(t, "codex")
		put(t, p["title"], "[tui]\nterminal_title = "+original+"\n")
		mustSetup(t, "install", "--agents", "codex")
		changed := "[tui]\nterminal_title = ['project']\n"
		put(t, p["title"], changed)
		mustSetup(t, "install", "--agents", "codex", "--tab", "off")
		if get(t, p["title"]) != changed {
			t.Fatal("reinstall overwrote the user title")
		}
		mustSetup(t, "uninstall")
		if get(t, p["title"]) != changed {
			t.Fatal("uninstall lost the later title")
		}
	}
}

func TestUninstallScriptUsesBundle(t *testing.T) {
	home, p := sandboxHome(t, "claude")
	mustSetup(t, "install", "--agents", "all")
	bundle := t.TempDir()
	script := filepath.Join(bundle, "uninstall.sh")
	put(t, script, get(t, "uninstall.sh"))
	put(t, filepath.Join(bundle, "tmux-ai-notify"), "#!/bin/sh\necho trusted \"$@\"\n")
	if err := os.Chmod(filepath.Join(bundle, "tmux-ai-notify"), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, p["binary"], "#!/bin/sh\necho replaced\n")
	t.Setenv("PATH", os.Getenv("PATH")+":/bin:/usr/bin")
	out, err := exec.Command("/bin/sh", script, "--dry-run").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "trusted uninstall --dry-run" {
		t.Fatalf("%v: %s", err, out)
	}
	if err := setup(context.Background(), []string{"uninstall"}); err == nil {
		t.Fatal("replaced binary should block uninstall")
	}
	if !fileExists(filepath.Join(shareDir(home), "install.json")) {
		t.Fatal("installation record removed")
	}
}

func TestLegacyRecordChecksAndUpgrade(t *testing.T) {
	for _, title := range []string{"['status','thread-id']", "['model']"} {
		home, p := sandboxHome(t, "claude", "codex")
		p["state"] = filepath.Join(shareDir(home), "install.json")
		originalTitle := "[tui]\nterminal_title = " + title + "\n"
		put(t, p["title"], originalTitle)
		put(t, p["claude"], "")
		put(t, p["codex"], `{"keep":true}`)
		mustSetup(t, "install", "--agents", "all")
		legacyTitleInstall(t, p)
		var m manifest
		if err := json.Unmarshal([]byte(get(t, p["state"])), &m); err != nil {
			t.Fatal(err)
		}
		m.Version, m.Integrity, m.AppVersion = 1, "", ""
		// The v1 installer generated Codex handlers without statusMessage.
		rec := m.Files["codex"]
		hooks, err := editHooks(rec.Original, nil, "codex", p["binary"], replayLegacyHooks)
		if err != nil {
			t.Fatal(err)
		}
		put(t, p["codex"], string(hooks))
		rec.Digest = digest(hooks)
		m.Files["codex"] = rec
		legacy, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		damaged := m.Files["codex"]
		damaged.Original = []byte(`{"keep":false}`)
		m.Files["codex"] = damaged
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		put(t, p["state"], string(raw))
		expectRefusal(t, p)

		put(t, p["state"], string(legacy))
		mustSetup(t, "install", "--agents", "all")
		m = manifest{}
		if err := json.Unmarshal([]byte(get(t, p["state"])), &m); err != nil || m.Version != 2 || m.Integrity != m.checksum() {
			t.Fatalf("failed to upgrade: %v", err)
		}
		if _, owned := m.Files["title"]; owned || get(t, p["title"]) != originalTitle {
			t.Fatal("legacy title was not released during migration")
		}
		mustSetup(t, "uninstall")
		if get(t, p["title"]) != originalTitle || get(t, p["claude"]) != "" || get(t, p["codex"]) != `{"keep":true}` {
			t.Fatal("legacy backup restoration failed")
		}
	}
}

func TestRecordPathChecksIndependentlyOfChecksum(t *testing.T) {
	home, p := sandboxHome(t, "claude")
	p["state"] = filepath.Join(shareDir(home), "install.json")
	mustSetup(t, "install", "--agents", "claude")
	p["other"] = filepath.Join(home, "other.json")
	put(t, p["other"], get(t, p["claude"]))
	var m manifest
	if err := json.Unmarshal([]byte(get(t, p["state"])), &m); err != nil {
		t.Fatal(err)
	}
	r := m.Files["claude"]
	r.Path = p["other"]
	m.Files["claude"] = r
	m.Integrity = m.checksum()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, p["state"], string(b))
	expectRefusal(t, p)
}

func TestOrphanedAlternateConfig(t *testing.T) {
	_, p := sandboxHome(t, "codex")
	put(t, p["tmux"], "# personal\n")
	put(t, p["tmuxAlt"], tmuxBlock)
	expectRefusal(t, p)
}

func TestOrphanedTmuxSource(t *testing.T) {
	_, p := sandboxHome(t, "codex")
	for _, line := range []string{
		tmuxSource + " # another copy",
		"source -q ~/.local/share/tmux-ai-notify/tmux.conf",
		`source-file -q "$HOME/.local/share/tmux-ai-notify/tmux.conf"`,
	} {
		put(t, p["tmux"], line+"\n")
		expectRefusal(t, p)
	}
}

func TestReinstallAfterCommentedTmuxSource(t *testing.T) {
	_, p := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	// Only the original source is active. Keep the user's examples on
	// uninstall without treating them as orphaned commands on reinstall.
	custom := "# " + tmuxSource + "\nset -g @example '" + tmuxSource + "'\n" +
		tmuxSource + ".bak\nsource-file -q ~/.config/other.conf # " + tmuxSource + "\n"
	put(t, p["tmux"], strings.Replace(tmuxBlock, tmuxSource, custom+tmuxSource, 1))
	mustSetup(t, "install", "--upgrade")
	mustSetup(t, "uninstall")
	if got := get(t, p["tmux"]); got != custom {
		t.Fatalf("uninstall changed unrelated lines: %q", got)
	}
	mustSetup(t, "install", "--agents", "codex")
	mustSetup(t, "uninstall")
	if got := get(t, p["tmux"]); got != custom {
		t.Fatalf("reinstallation changed unrelated lines: %q", got)
	}
}

func TestUninstallShadowedConfig(t *testing.T) {
	_, p := sandboxHome(t, "claude")
	put(t, p["tmuxAlt"], "# original\n")
	mustSetup(t, "install", "--agents", "claude")
	put(t, p["tmux"], "# new\n")
	mustSetup(t, "uninstall")
	if get(t, p["tmux"]) != "# new\n" || get(t, p["tmuxAlt"]) != "# original\n" {
		t.Fatal("failed to restore shadowed XDG configuration")
	}
}

func TestOrphanedLinkedHooks(t *testing.T) {
	home, p := sandboxHome(t, "claude", "codex")
	hooks, err := editHooks(nil, nil, "claude", p["binary"], installHooks)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "settings.json")
	put(t, target, strings.ReplaceAll(string(hooks), "'", `\u0027`))
	if err := os.MkdirAll(filepath.Dir(p["claude"]), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p["claude"]); err != nil {
		t.Fatal(err)
	}
	expectRefusal(t, p)
}
