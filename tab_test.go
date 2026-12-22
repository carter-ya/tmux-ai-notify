package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tabTestSnapshot(states string) Snapshot {
	var s Snapshot
	for _, state := range strings.Fields(states) {
		s.Panes = append(s.Panes, Pane{State: state})
	}
	return s
}

func TestAutoTabTitle(t *testing.T) {
	now := time.Unix(100, 0)
	const title = "\x1b]0;!1 dev01\a"
	wait := tabTestSnapshot("wait")
	const red = "\x1b]21337;indicator=#E05252\a"
	for _, term := range []string{"iTerm2 3.7", "WarpTerminal", "xterm-256color", ""} {
		c := tabClient{pid: "10", terminal: term, mode: "auto"}
		want := title
		if strings.HasPrefix(term, "iTerm") {
			want += red
		}
		got, cache := tabUpdate("", c, wait, "dev01", now)
		if got != want || cache == "" {
			t.Fatalf("%q: %q %q", term, got, cache)
		}
		if data, _ := tabUpdate(cache, c, wait, "dev01", now.Add(2*time.Second)); data != "" {
			t.Fatalf("unexpected repeat %q", data)
		}
		if data, next := tabUpdate(cache, c, wait, "dev01", now.Add(15*time.Second)); data != "" || next != "" {
			t.Fatalf("repeated unchanged title: %q %q", data, next)
		}
		for state, prefix := range map[string]string{"run": "⠋1 ", "error": "✗1 ", "done": "✓1 ", "idle": "○1 ", "unknown": "?1 ", "": ""} {
			data, _ := tabUpdate(cache, c, tabTestSnapshot(state), "dev01", now)
			if !strings.HasPrefix(data, "\x1b]0;"+prefix+"dev01\a") {
				t.Fatalf("state %s: %q", state, data)
			}
		}
		c.mode = "off"
		data, next := tabUpdate(cache, c, wait, "dev01", now)
		if !strings.HasPrefix(data, "\x1b]0;\a") || next != "" || strings.Contains(data, "indicator=") != strings.HasPrefix(term, "iTerm") {
			t.Fatalf("cleanup: %q, %q", data, next)
		}
		c.pid = "11"
		if data, _ := tabUpdate(cache, c, wait, "dev01", now); data != "" {
			t.Fatal("cleared another client's signal")
		}
	}
	for _, mode := range []string{"off", "title", "dot", "color"} {
		c := tabClient{pid: "9", mode: mode, terminal: "iTerm2"}
		data, _ := tabUpdate("", c, wait, "dev01", now)
		if data != tabSequence(mode, "attention", "!1 dev01") {
			t.Fatalf("%s: %q", mode, data)
		}
	}
}

func TestIdleTitleOnlyUpdatesOnChangeOrAttach(t *testing.T) {
	now := time.Unix(100, 0)
	idle := tabTestSnapshot("idle")
	for _, mode := range []string{"emoji", "title", "auto"} {
		c := tabClient{pid: "10", mode: mode, terminal: "iTerm2"}
		first, cache := tabUpdate("", c, idle, "dev01", now)
		if first == "" || cache == "" {
			t.Fatalf("%s: missing initial title", mode)
		}
		later := now.Add(24 * time.Hour)
		if data, next := tabUpdate(cache, c, idle, "dev01", later); data != "" || next != "" {
			t.Fatalf("%s: repeated idle title: %q %q", mode, data, next)
		}
		if data, _ := tabUpdate(cache, c, idle, "dev02", later); !strings.Contains(data, "dev02") {
			t.Fatalf("%s: stale hostname: %q", mode, data)
		}
		c.pid = "11"
		if data, _ := tabUpdate(cache, c, idle, "dev01", later); data != first {
			t.Fatalf("%s: missing title on new client: %q", mode, data)
		}
	}
}

func TestTabServerScope(t *testing.T) {
	dir := isolated(t)
	t.Setenv("TMUX_NOTIFY_SOCKET", "")
	t.Setenv("PATH", dir)
	const fake = `#!/bin/sh
[ "$1" = -u ] && shift
[ "$1" = list-panes ] && [ "$2" = -a ] || exit 1
printf '$0\t%%1\t0\tagy\tagy:run:agy\t2.0\tother\t-\n'
printf '$0\t%%2\t0\tagy\tagy:wait:agy\t3.0\tother\t-\n'
printf '$1\t%%1\t0\tagy\tagy:run:agy\t4.0\tactive\t-\n'
`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	s, all, err := tabSnapshots(context.Background(), tabClient{session: "$1"})
	if err != nil || tabSummary([]machine{{data: all}}, 0) != "!1 ⠋1" || len(s.Panes) != 1 || s.Panes[0].Window != "4.0" || s.Panes[0].State != "run" {
		t.Fatal(s, all, err)
	}
}

func TestWatchTitle(t *testing.T) {
	var ms []machine
	for _, state := range []string{"run", "wait", "error", "idle"} {
		ms = append(ms, machine{name: state + "-box", data: Snapshot{Panes: []Pane{{State: state}}}})
	}
	if got := watchTitle(ms, 1); got != "!1 ✗1 ⠙1 ○1 wait-box, error-box" {
		t.Fatal(got)
	}
	if got := watchTitle(ms[:1], 0); got != "⠋1" {
		t.Fatal(got)
	}
}

func TestMixedTabCounts(t *testing.T) {
	now := time.Unix(100, 0)
	c := tabClient{pid: "21", terminal: "iTerm2", mode: "auto"}
	all := tabTestSnapshot("idle wait done unknown done run wait done run run done error")
	const red = "\x1b]21337;indicator=#E05252\a"
	const full = "\x1b]0;!2 ✗1 ⠋3 ✓4 ○1 ?1 dev01\a"
	data, prev := tabUpdate("", c, all, "dev01", now)
	if data != full+red {
		t.Fatal(data)
	}
	// The red indicator stays lit while lower-priority counts change.
	all.Panes[5].State = "done"
	data, next := tabUpdate(prev, c, all, "dev01", now.Add(250*time.Millisecond))
	if data != "\x1b]0;!2 ✗1 ⠋2 ✓5 ○1 ?1 dev01\a" || next == prev {
		t.Fatal(data, next)
	}
	if data, _ = tabUpdate(next, c, all, "dev01", now.Add(500*time.Millisecond)); data != "\x1b]0;!2 ✗1 ⠙2 ✓5 ○1 ?1 dev01\a" {
		t.Fatal("expected next frame without repainting the dot", data)
	}
	data, _ = tabUpdate("21 title+dot attention 100", c, all, "dev01", now)
	if !strings.HasPrefix(data, "\x1b]0;!2 ✗1 ⠋2") {
		t.Fatal("stale v0.2.3 title", data)
	}
	c.mode = "dot"
	_, prev = tabUpdate("", c, all, "dev01", now)
	if data, _ = tabUpdate(prev, c, tabTestSnapshot("wait"), "dev01", now.Add(time.Second)); data != "" {
		t.Fatal("redundant dot update", data)
	}
}

func TestWatchTitleCountsAcrossHosts(t *testing.T) {
	ms := []machine{
		{name: "one", data: Snapshot{Panes: []Pane{{ID: "%0", State: "wait"}}}},
		{name: "two", data: Snapshot{Panes: []Pane{{ID: "%0", State: "wait"}}}},
		{name: "down", problem: "timeout"},
	}
	if got := watchTitle(ms, 0); got != "!2 OFFLINE 1 one, two" {
		t.Fatal(got)
	}
	if got := watchTitle(nil, 0); got != "AI 0" {
		t.Fatal(got)
	}
}
