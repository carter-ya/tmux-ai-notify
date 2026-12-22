package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMouseVersion(t *testing.T) {
	for _, tc := range []struct {
		version           string
		supported, legacy bool
	}{
		{"", false, false}, {"3.3a", false, false}, {"3.4", true, true}, {"next-3.6a", true, true},
		{"3.7b", true, false}, {"3.10", true, false}, {"4.0", true, false},
	} {
		got := mouseVersion(tc.version)
		if got.supported != tc.supported || got.legacy != tc.legacy {
			t.Errorf("%s: %+v", tc.version, got)
		}
	}
}

func TestInstallMouseChoice(t *testing.T) {
	home, p := sandboxHome(t, "codex", "claude")
	if err := setup(context.Background(), []string{"install", "--agents", "codex", "--mouse", "typo"}); err == nil {
		t.Fatal("invalid mouse option accepted")
	}
	mustSetup(t, "install", "--agents", "codex", "--mouse", "on", "--dry-run")
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	mustSetup(t, "install", "--agents", "codex")
	keep := get(t, p["snippet"])
	if !strings.Contains(keep, "manage_mouse=keep") {
		t.Fatal("opted in without consent")
	}
	mustSetup(t, "install", "--upgrade", "--mouse", "on")
	enabled := get(t, p["snippet"])
	if !strings.Contains(enabled, "manage_mouse=on") {
		t.Fatal("did not save choice")
	}
	mustSetup(t, "install", "--agents", "claude")
	mustSetup(t, "install", "--upgrade")
	if get(t, p["snippet"]) != enabled {
		t.Fatal("upgrade lost mouse choice")
	}
	mustSetup(t, "install", "--upgrade", "--mouse", "keep")
	if get(t, p["snippet"]) != keep {
		t.Fatal("did not return to default")
	}
	mustSetup(t, "uninstall")
}

func TestMousePromptConditions(t *testing.T) {
	for _, tc := range []struct {
		version             string
		enabled, opted, ask bool
	}{
		{"3.3", false, false, false},
		{"3.4", false, false, true},
		{"3.4", true, false, true},
		{"3.6", true, true, false},
		{"3.7b", false, false, true},
		{"3.7b", true, false, false},
	} {
		info := mouseVersion(tc.version)
		info.enabled, info.opted = tc.enabled, tc.opted
		if info.needsChoice() != tc.ask {
			t.Errorf("wrong prompt decision for %+v", info)
		}
	}
}

func TestManagedMouseLifecycle(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	for _, original := range []string{"on", "off"} {
		t.Run(original, func(t *testing.T) {
			ctx, call := configServer(t)
			info := inspectMouse(ctx)
			if !info.live {
				t.Fatal("missing live version")
			}
			if !info.supported {
				t.Skip("server lacks clickable ranges")
			}
			call("set", "-g", "mouse", original)
			initial := call("list-keys", "-T", "root")
			right := call("show", "-gv", "status-right")
			cfg := filepath.Join(t.TempDir(), "tmux.conf")
			put(t, cfg, strings.Replace(snippet, "manage_mouse=keep", "manage_mouse=on", 1))
			for i := 0; i < 2; i++ {
				call("source-file", cfg)
				got := inspectMouse(ctx)
				if !got.linked || !got.enabled || managedMouse(ctx) != original || !strings.Contains(got.notice(true, false), "已启用") {
					t.Fatalf("unexpected live state %+v, saved %q, right %q", got, managedMouse(ctx), call("show", "-gv", "status-right"))
				}
			}
			call("set", "mouse", "off")
			if got := inspectMouse(ctx); got.enabled || !strings.Contains(got.notice(true, false), "当前会话") {
				t.Fatal(got)
			}
			unload(ctx)
			if call("show", "-gv", "mouse") != original || managedMouse(ctx) != "" || call("list-keys", "-T", "root") != initial || call("show", "-gv", "status-right") != right || call("show", "-v", "mouse") != "off" {
				t.Fatal("did not preserve mouse settings")
			}
		})
	}
}

func TestManagedMouseConflict(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	ctx, call := configServer(t)
	info := inspectMouse(ctx)
	if !info.supported {
		t.Skip("server lacks clickable ranges")
	}
	key := "MouseDown1Control6"
	if info.legacy {
		key = "MouseDown1Status"
	}
	call("set", "-g", "mouse", "off")
	call("bind-key", "-n", key, "display-message", "custom")
	initial := call("list-keys", "-T", "root")
	cfg := filepath.Join(t.TempDir(), "tmux.conf")
	put(t, cfg, strings.Replace(snippet, "manage_mouse=keep", "manage_mouse=on", 1))
	call("source-file", cfg)
	if got := inspectMouse(ctx); got.enabled || got.linked || managedMouse(ctx) != "" || !strings.Contains(got.notice(true, false), "未生效") {
		t.Fatal(got)
	}
	unload(ctx)
	if call("list-keys", "-T", "root") != initial {
		t.Fatal("overwrote custom binding")
	}
}
