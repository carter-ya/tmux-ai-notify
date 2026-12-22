package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherHomeIdentity(t *testing.T) {
	home, paths := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	first, second := filepath.Join(home, "Foo"), filepath.Join(home, "foo")
	const id = "11111111-1111-7111-8111-111111111111"
	put(t, filepath.Join(first, "session_index.jsonl"), `{"id":"`+id+`","thread_name":"shared"}`)
	// Exercise both case-sensitive and case-insensitive filesystem semantics.
	shared := fileExists(second)
	launcherRun(t, "add", "first", "--home", first)
	launcherRun(t, "add", "second", "--home", second)
	m, _, err := loadInstallation(home, paths, false)
	if err != nil {
		t.Fatal(err)
	}
	if (m.Launchers["first"] == m.Launchers["second"]) != shared {
		t.Fatalf("unexpected homes: %v (shared %t)", m.Launchers, shared)
	}
	var titles codexTitles
	titles.load()
	if got := titles.lookup(id); got != "shared" {
		t.Fatalf("unexpected title %q", got)
	}
	if shared {
		launcherRun(t, "add", "first", "--home", second)
		primary := get(t, paths["codex"])
		launcherRun(t, "add", "default-alias", "--home", filepath.Join(home, ".CODEX"))
		launcherRun(t, "remove", "default-alias")
		if get(t, paths["codex"]) != primary {
			t.Fatal("primary hooks changed")
		}
	}
	launcherRun(t, "remove", "first")
	if len(missingCodexHooks(filepath.Join(second, "hooks.json"), paths["binary"])) != 0 {
		t.Fatal("remaining launcher lost hooks")
	}
	launcherRun(t, "remove", "second")
	if fileExists(filepath.Join(first, "hooks.json")) || fileExists(filepath.Join(second, "hooks.json")) {
		t.Fatal("managed hooks survived final removal")
	}
}

func TestLauncherHomeParentLink(t *testing.T) {
	home, _ := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	target := filepath.Join(home, "x", "y")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	decoy := filepath.Join(home, "z", "hooks.json")
	put(t, decoy, "{}")
	// Do not use filepath.Join here: it would collapse ".." before link.
	launcherRun(t, "add", "local-codex", "--home", link+"/../z/")
	real := filepath.Join(home, "x", "z", "hooks.json")
	if get(t, decoy) != "{}" || !hasHook([]byte(get(t, real)), "codex") {
		t.Fatal("unexpected hook target")
	}
	mustSetup(t, "uninstall")
	if fileExists(real) || get(t, decoy) != "{}" {
		t.Fatal("uninstall changed the wrong file")
	}
}

func TestLauncherHomeOwnership(t *testing.T) {
	for _, tc := range []string{"agy-first", "codex-first", "hardlink", "missing-hook", "missing-dirs"} {
		t.Run(tc, func(t *testing.T) {
			home, paths := sandboxHome(t, "codex", "agy")
			t.Setenv("TMUX_NOTIFY_LANG", "en")
			hook := paths["agy"]
			dir := filepath.Dir(hook)
			if tc == "codex-first" {
				mustSetup(t, "install", "--agents", "codex")
				launcherRun(t, "add", "local-codex", "--home", dir)
			} else {
				mustSetup(t, "install", "--agents", "codex,agy")
				switch tc {
				case "hardlink":
					dir = t.TempDir()
					if err := os.Link(hook, filepath.Join(dir, "hooks.json")); err != nil {
						t.Fatal(err)
					}
				case "missing-hook":
					if err := os.Remove(hook); err != nil {
						t.Fatal(err)
					}
					alias := filepath.Join(home, "alias")
					if err := os.Symlink(dir, alias); err != nil {
						t.Fatal(err)
					}
					dir = alias
				case "missing-dirs":
					if err := os.Rename(dir, filepath.Join(home, "moved")); err != nil {
						t.Fatal(err)
					}
					dir = filepath.Join(home, ".gemini", "Config")
				}
			}
			state := filepath.Join(shareDir(home), "install.json")
			before, rc := get(t, state), get(t, paths["zshrc"])
			var err error
			if tc == "codex-first" {
				err = setup(context.Background(), []string{"install", "--agents", "agy"})
			} else {
				err = codexCommand(context.Background(), []string{"add", "local-codex", "--home", dir})
			}
			if err == nil || !strings.Contains(err.Error(), "same path") {
				t.Fatalf("expected ownership conflict, got %v", err)
			}
			if before != get(t, state) || rc != get(t, paths["zshrc"]) {
				t.Fatal("failed operation wrote configuration")
			}
			if tc == "missing-dirs" && fileExists(dir) {
				t.Fatal("conflicting hook directory was created")
			}
			mustSetup(t, "uninstall")
			if fileExists(hook) {
				t.Fatal("orphaned hooks after uninstall")
			}
		})
	}
}
