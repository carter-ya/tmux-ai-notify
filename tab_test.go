package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAutoTabTitle(t *testing.T) {
	now := time.Unix(100, 0)
	const title = "\x1b]0;! dev01\a"
	const red = "\x1b]21337;indicator=#E05252\a"
	for _, term := range []string{"iTerm2 3.7", "WarpTerminal", "xterm-256color", ""} {
		c := tabClient{pid: "10", terminal: term, mode: "auto"}
		want := title
		if strings.HasPrefix(term, "iTerm") {
			want += red
		}
		got, cache := tabUpdate("", c, "attention", "dev01", now)
		if got != want || cache == "" {
			t.Fatalf("%q: %q %q", term, got, cache)
		}
		if data, _ := tabUpdate(cache, c, "attention", "dev01", now.Add(2*time.Second)); data != "" {
			t.Fatalf("unexpected repeat %q", data)
		}
		if data, _ := tabUpdate(cache, c, "attention", "dev01", now.Add(titleRefresh)); data != title {
			t.Fatalf("lost title after override: %q", data)
		}
		for signal, prefix := range map[string]string{"run": "> ", "done": "✓ ", "": ""} {
			data, _ := tabUpdate(cache, c, signal, "dev01", now)
			if !strings.HasPrefix(data, "\x1b]0;"+prefix+"dev01\a") {
				t.Fatalf("state %s: %q", signal, data)
			}
		}
		c.mode = "off"
		data, next := tabUpdate(cache, c, "attention", "dev01", now)
		if !strings.HasPrefix(data, "\x1b]0;\a") || next != "" || strings.Contains(data, "indicator=") != strings.HasPrefix(term, "iTerm") {
			t.Fatalf("cleanup: %q, %q", data, next)
		}
		c.pid = "11"
		if data, _ := tabUpdate(cache, c, "attention", "dev01", now); data != "" {
			t.Fatal("cleared another client's signal")
		}
	}
	for _, mode := range []string{"off", "title", "dot", "color"} {
		c := tabClient{pid: "9", mode: mode, terminal: "iTerm2"}
		data, _ := tabUpdate("", c, "attention", "dev01", now)
		if data != tabSequence(mode, "attention", "dev01") {
			t.Fatalf("%s: %q", mode, data)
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
	s, signal, err := tabSnapshots(context.Background(), "$1")
	if err != nil || signal != "attention" || len(s.Panes) != 1 || s.Panes[0].Window != "4.0" || s.Panes[0].State != "run" {
		t.Fatal(s, signal, err)
	}
}

func TestWatchTitle(t *testing.T) {
	var ms []machine
	for _, state := range []string{"run", "wait", "error", "idle"} {
		ms = append(ms, machine{name: state + "-box", data: Snapshot{Panes: []Pane{{State: state}}}})
	}
	if got := watchTitle(ms); !strings.HasPrefix(got, "! wait-box, error-box | AI WAIT 1  ERROR 1") {
		t.Fatal(got)
	}
	if got := watchTitle(ms[:1]); got != "AI RUN 1" {
		t.Fatal(got)
	}
}
