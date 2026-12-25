package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	sessionA = "11111111-1111-7111-8111-111110000000"
	sessionB = "22222222-2222-7222-8222-222220000000"
)

func TestSessionSources(t *testing.T) {
	home := isolated(t)
	base, extra := filepath.Join(home, ".codex"), filepath.Join(home, "other home")
	s := sessionSources{primary: base, launchers: map[string]string{"other-codex": extra}}
	index := func(dir, id string) {
		put(t, filepath.Join(dir, "session_index.jsonl"), `{"id":"`+id+`","thread_name":"secret"}`)
	}
	index(base, sessionA)
	index(extra, sessionB)
	ids, err := s.threads()
	if err != nil {
		t.Fatal(err)
	}
	a := sessionPane{Pane: Pane{ID: "%1", Session: "test", Window: "1.0", Agent: "codex"}, dir: home, title: "Ready | " + sessionA[:29] + "..."}
	b := sessionPane{Pane: Pane{ID: "%2", Session: "test", Window: "1.1", Agent: "codex"}, dir: home, title: "Working | " + sessionB[:29] + "…"}
	if r := s.identify(a, ids); r.ID != sessionA || r.Launcher != "codex" || r.Home != base {
		t.Fatal(r)
	}
	r := s.identify(b, ids)
	if r.ID != sessionB || r.Home != extra || r.Launcher != "other-codex" {
		t.Fatal(r)
	}
	if cmd := strings.Join(s.resumeArgs(r), " "); !strings.Contains(cmd, "other-codex -c ") || !strings.Contains(cmd, "CODEX_HOME="+extra) || !strings.HasSuffix(cmd, "resume "+sessionB) {
		t.Fatal(cmd)
	}
	// The title changes in place when the TUI switches conversations.
	a.title = b.title
	if got := s.identify(a, ids); got.ID != sessionB {
		t.Fatal(got)
	}
	ids[sessionB[:35]+"1"] = nil
	if got := s.identify(b, ids); got.ID != "" {
		t.Fatal("ambiguous prefix", got)
	}
	b.title = "Idle | " + sessionB
	if got := s.identify(b, ids); got.ID != sessionB {
		t.Fatal(got)
	}
	ids[sessionB] = []string{base, extra}
	if got := s.identify(b, ids); got.ID != "" {
		t.Fatal("duplicate across homes", got)
	}
	s.launchers["alias-codex"] = extra
	if s.resumeArgs(r) != nil {
		t.Fatal("guessed between launchers")
	}
	delete(s.launchers, "other-codex")
	if s.resumeArgs(r) != nil {
		t.Fatal("used a removed launcher")
	}
}

func TestSessionStorage(t *testing.T) {
	home := isolated(t)
	path := filepath.Join(home, "save", "sessions.json")
	s := sessionSources{primary: home}
	p := sessionPane{Pane: Pane{Session: "work", Window: "0.0", ID: "%1", Agent: "codex"}, dir: home, title: "Ready | " + sessionA}
	if err := s.save(io.Discard, path, "layout", []sessionPane{p, p}); err != nil {
		t.Fatal(err)
	}
	snap, err := loadSessions(path)
	if err != nil || len(snap.Panes) != 1 || snap.Panes[0].ID != sessionA {
		t.Fatal(snap, err)
	}
	base := strings.TrimSuffix(path, ".json")
	if err = s.save(io.Discard, base+".auto.json", "auto", []sessionPane{p}); err != nil {
		t.Fatal(err)
	}
	if err = s.save(io.Discard, path, "", []sessionPane{p}); err != nil {
		t.Fatal(err)
	}
	if got, err := latestSessions(base, true); err != nil || got.Layout != "auto" {
		t.Fatal("manual save replaced automatic snapshot", got, err)
	}
	if got, err := latestSessions(base, false); err != nil || got.Layout != "" {
		t.Fatal("missed newer manual save", got, err)
	}
	first := get(t, path)
	p.title = "private task with no ID"
	for _, panes := range [][]sessionPane{nil, {p}} {
		if err = s.save(io.Discard, path, "new", panes); err != nil || get(t, path) != first {
			t.Fatal("lost previous save", err)
		}
	}
	for _, bad := range []string{
		strings.Replace(first, sessionA, "wrong; command", 1),
		strings.ReplaceAll(first, "codex", "bash"),
		strings.Replace(first, `"launcher": "codex"`, `"launcher": "x; echo"`, 1),
		strings.Replace(first, `"window": "0.0"`, `"window": "0;0"`, 1),
		"{}",
	} {
		put(t, path, bad)
		if _, err = loadSessions(path); err == nil {
			t.Fatal("accepted invalid record", bad)
		}
	}
	put(t, path, first)
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = loadSessions(path); err == nil {
		t.Fatal("accepted public session file")
	}
}

func TestSessionHooksOptIn(t *testing.T) {
	ctx, call := configServer(t)
	const save = "@resurrect-hook-post-save-all"
	const restore = "@resurrect-hook-post-restore-all"
	call("set", "-g", "status-right", "original")
	call("source-file", "examples/tmux.conf")
	getHook := func(key string) string { return call("show", "-gqv", key) }
	const continuum = "#(/tmp/tmux-continuum/scripts/continuum_save.sh)"
	call("set", "-g", "status-right", continuum+call("show-options", "-gv", "status-right"))
	if getHook(save) != "" {
		t.Fatal("installed without permission")
	}
	call("set", "-g", save, "existing")
	call("set", "-g", "@tmux_notify_sessions", "on")
	call("source-file", "examples/tmux.conf")
	if getHook(save) != "existing" || getHook(restore) != "" || getHook("@tn_sessions") != "conflict" {
		t.Fatal("overwrote or partially registered hooks")
	}
	call("set", "-gu", save)
	for i := 0; i < 2; i++ {
		call("source-file", "examples/tmux.conf")
	}
	if !strings.Contains(getHook(save), "sessions save") || !strings.Contains(getHook(restore), "sessions restore") || !strings.Contains(getHook("@resurrect-hook-pre-restore-all"), "sessions prepare") {
		t.Fatal("missing hooks")
	}
	call("set", "-g", "@tmux_notify_sessions", "off")
	call("source-file", "examples/tmux.conf")
	if getHook(save) != "" || getHook(restore) != "" {
		t.Fatal("failed to disable")
	}
	call("set", "-g", "@tmux_notify_sessions", "on")
	call("source-file", "examples/tmux.conf")
	call("set", "-g", restore, "custom")
	if right := getHook("status-right"); strings.Count(right, "tmux-ai-notify status") != 1 || !strings.HasPrefix(right, continuum) {
		t.Fatal(right)
	}
	unload(ctx)
	if right := getHook("status-right"); right != continuum+"original" {
		t.Fatal(right)
	}
	if getHook(save) != "" || getHook(restore) != "custom" {
		t.Fatal("failed hook cleanup")
	}
}

func TestSessionRestore(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash unavailable")
	}
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	t.Setenv("CODEX_HOME", "")
	ctx, call := configServer(t)
	home := os.Getenv("HOME")
	dir := filepath.Join(home, "work dir")
	bin := filepath.Join(home, "cli")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range agentNames {
		path := filepath.Join(bin, name)
		put(t, path, "#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$HOME/${0##*/}.out\"\n")
		if err = os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	call("set-environment", "-t", "personal", "PATH", os.Getenv("PATH"))
	start := func(target string) {
		call("new-window", "-d", "-t", target, "-c", dir, bash, "--norc", "--noprofile", "-i")
		for call("display-message", "-t", target+".0", "-p", "#{pane_current_command}") != "bash" {
			time.Sleep(10 * time.Millisecond)
		}
	}
	start("personal:1")
	layout := filepath.Join(home, "layout")
	put(t, filepath.Join(layout, "layout1"), "first")
	if err = os.Symlink("layout1", filepath.Join(layout, "last")); err != nil {
		t.Fatal(err)
	}
	call("set", "-g", "@resurrect-dir", layout)
	key, err := resurrectLayout(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	command := func(args ...string) string {
		t.Helper()
		out.Reset()
		if err := sessionsCommand(ctx, args, &out); err != nil {
			t.Fatal(args, err)
		}
		return out.String()
	}
	command("prepare", "--resurrect")
	start("personal:2")
	start("personal:3")
	start("personal:4")
	start("personal:5")
	panes, err := sessionPanes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s := sessionSources{primary: filepath.Join(home, ".codex")}
	var saved []sessionPane
	for _, p := range panes {
		if p.Window == "0.0" {
			continue
		}
		switch p.Window {
		case "1.0":
			p.Agent = "claude"
			p.identity = "claude:" + sessionB
		case "2.0":
			p.Agent = "claude"
			p.identity = "claude:" + sessionA
		case "3.0":
			p.Agent = "agy"
			p.identity = "agy:" + sessionB
		case "4.0", "5.0":
			p.Agent = "codex"
			p.title = "Ready | " + sessionA
		}
		saved = append(saved, p)
	}
	if len(saved) != 5 {
		t.Fatalf("got %d panes", len(saved))
	}
	socket := call("display-message", "-p", "#{socket_path}")
	path := filepath.Join(shareDir(home), "sessions", digest([]byte(socket+"\n"))+".auto.json")
	if err = s.save(io.Discard, path, key, saved); err != nil {
		t.Fatal(err)
	}
	if got := command("list"); strings.Contains(got, sessionA) || !strings.Contains(got, "personal:2.0") {
		t.Fatal(got)
	}
	if got := command("restore", "--dry-run"); strings.Count(got, "Would resume") != 4 || fileExists(filepath.Join(home, "codex.out")) {
		t.Fatal(got)
	}
	call("set-window-option", "-t", "personal:1", "synchronize-panes", "on")
	if got := command("restore", "--dry-run"); strings.Count(got, "Would resume") != 3 {
		t.Fatal(got)
	}
	call("set-window-option", "-t", "personal:1", "synchronize-panes", "off")
	originalDir := saved[0].dir
	saved[0].dir = home
	if err = s.save(io.Discard, path, key, saved); err != nil {
		t.Fatal(err)
	}
	if got := command("restore", "--dry-run"); strings.Count(got, "Would resume") != 3 {
		t.Fatal(got)
	}
	saved[0].dir = originalDir
	if err = s.save(io.Discard, path, key, saved); err != nil {
		t.Fatal(err)
	}
	// The existing shell is never touched. One duplicate is skipped.
	if got := command("restore", "--resurrect"); strings.Count(got, "Resume command sent") != 3 {
		t.Fatal(got)
	}
	for name, want := range map[string]string{
		"claude": "--resume\n" + sessionA + "\n",
		"agy":    "--conversation\n" + sessionB + "\n",
		"codex":  "-c\ntui.terminal_title=[\"spinner\",\"status\",\"thread-id\"]\nresume\n" + sessionA + "\n",
	} {
		path := filepath.Join(home, name+".out")
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if b, _ := os.ReadFile(path); string(b) == want {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if got := get(t, path); got != want {
			t.Fatalf("%s got %q", name, got)
		}
	}
	call("set-window-option", "-t", "personal:1", "synchronize-panes", "on")
	if got := command("restore"); strings.Contains(got, "Resumed in target pane") {
		t.Fatal("repeated launch", got)
	}
	if err = sessionsCommand(ctx, []string{"restore", "--resurrect"}, &out); err == nil {
		t.Fatal("reused pre-restore marker")
	}
	put(t, filepath.Join(layout, "layout1"), "unrelated")
	command("prepare", "--resurrect")
	if err = sessionsCommand(ctx, []string{"restore", "--resurrect"}, &out); err == nil {
		t.Fatal("accepted a different layout")
	}
	if call("show", "-gqv", "@tn_before_restore") != "" {
		t.Fatal("unmatched layout retained pre-restore metadata")
	}
	previous := get(t, path)
	command("save", "--resurrect")
	if get(t, path) != previous {
		t.Fatal("lost previous snapshot")
	}
}

func TestSessionArguments(t *testing.T) {
	if err := sessionsCommand(context.Background(), []string{"restore", "--bad"}, io.Discard); err == nil {
		t.Fatal("unexpected arguments accepted")
	}
}
