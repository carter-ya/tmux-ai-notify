package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEmojiTitle(t *testing.T) {
	now := time.Unix(100, 0)
	for _, term := range []string{"iTerm2", "WarpTerminal", ""} {
		c := tabClient{pid: "42", mode: "emoji", terminal: term}
		for states, want := range map[string]string{
			"wait wait run done": "🔴 !2 ⠋1 ✓1 dev01",
			"error run":          "🔴 ✗1 ⠋1 dev01",
			"run done unknown":   "🟡 ⠋1 ✓1 ?1 dev01",
			"done idle":          "🟢 ✓1 ○1 dev01",
			"done unknown":       "🟢 ✓1 ?1 dev01",
			"idle":               "⚪ ○1 dev01",
			"unknown":            "⚪ ?1 dev01",
			"idle unknown":       "⚪ ○1 ?1 dev01",
			"":                   "dev01",
		} {
			s := tabTestSnapshot(states)
			got, prev := tabUpdate("", c, s, "dev01", now)
			if got != "\x1b]0;"+want+"\a" {
				t.Errorf("%s %s: %q", term, states, got)
			}
			if data, _ := tabUpdate(prev, c, s, "dev01", now.Add(250*time.Millisecond)); data != "" {
				t.Fatal("repeated unchanged title", data)
			}
			if !hasRun(s) {
				if data, next := tabUpdate(prev, c, s, "dev01", now.Add(time.Hour)); data != "" || next != "" {
					t.Fatalf("repeated static title: %q %q", data, next)
				}
			}
		}
	}
}

func TestEmojiMixedDoneRefresh(t *testing.T) {
	c := tabClient{pid: "22468", mode: "emoji"}
	all := tabTestSnapshot("done done done idle idle idle unknown")
	prev := "22468 emoji idle 1797845176:✓3○3?1"
	data, _ := tabUpdate(prev, c, all, "mac-mini", time.Unix(1797845177, 0))
	if data != "\x1b]0;🟢 ✓3 ○3 ?1 mac-mini\a" {
		t.Fatalf("did not replace stale idle signal: %q", data)
	}
}

func TestRunningTitleFollowsStatusBar(t *testing.T) {
	if titleFrameInterval != 500*time.Millisecond {
		t.Fatal("expected two title frames per second")
	}
	start := time.Unix(100, 0)
	for _, mode := range []string{"emoji", "title", "auto"} {
		c := tabClient{pid: "11", mode: mode, terminal: "iTerm2"}
		running := tabTestSnapshot("run wait done")
		prefix := ""
		if mode == "emoji" {
			prefix = "🔴 "
		}
		prev := ""
		for i := 0; i <= len(spinner); i++ {
			now := start.Add(time.Duration(i) * titleFrameInterval)
			data, next := tabUpdate(prev, c, running, "dev", now)
			icon := string(spinner[i%len(spinner)])
			want := "\x1b]0;" + prefix + "!1 " + icon + "1 ✓1 dev\a"
			if mode == "auto" && i == 0 {
				want += "\x1b]21337;indicator=#E05252\a"
			}
			if data != want || !strings.Contains(statusSummary(running, statusFrame(now), false), icon+" 1") {
				t.Fatalf("%s frame %d: %q", mode, i, data)
			}
			if data, _ := tabUpdate(next, c, running, "dev", now.Add(250*time.Millisecond)); data != "" {
				t.Fatal("duplicate frame", data)
			}
			prev = next
		}
		// WAIT keeps the priority red even as the last RUN disappears.
		finished := tabTestSnapshot("wait done done")
		now := start.Add(time.Duration(len(spinner))*titleFrameInterval + time.Second)
		data, prev := tabUpdate(prev, c, finished, "dev", now)
		if data != "\x1b]0;"+prefix+"!1 ✓2 dev\a" {
			t.Fatalf("final frame: %q", data)
		}
		if data, _ := tabUpdate(prev, c, finished, "dev", now.Add(2*time.Second)); data != "" {
			t.Fatalf("animated after completion: %q", data)
		}
	}
}

func TestRunningTitleAcrossSpinnerCycles(t *testing.T) {
	now := time.Unix(100, 0)
	cycle := time.Duration(len(spinner)) * titleFrameInterval
	// WAIT keeps the native indicator red even while RUN animates.
	running := tabTestSnapshot("wait run")
	for _, mode := range []string{"emoji", "title", "auto", "dot", "color"} {
		c := tabClient{pid: "11", mode: mode, terminal: "iTerm2"}
		first, cache := tabUpdate("", c, running, "dev", now)
		want := "\x1b]0;!1 ⠋1 dev\a"
		switch mode {
		case "emoji":
			want = "\x1b]0;🔴 !1 ⠋1 dev\a"
		case "dot", "color":
			want = ""
		}
		if first == "" || cache == "" {
			t.Fatalf("%s: missing initial signal", mode)
		}
		// Only the first frame of each status job is cached. Later frames
		// are sent directly to the terminal before the next poll.
		for _, delay := range []time.Duration{cycle, 3 * cycle} {
			at := now.Add(delay)
			data, next := tabUpdate(cache, c, running, "dev", at)
			if data != want {
				t.Fatalf("%s after %s: got %q, want %q", mode, delay, data, want)
			}
			if next != "" {
				cache = next
			}
			if data, _ := tabUpdate(cache, c, running, "dev", at.Add(titleFrameInterval/2)); data != "" {
				t.Fatalf("%s: repeated same frame: %q", mode, data)
			}
		}
	}
}

func TestWatchFramesUseCachedSnapshot(t *testing.T) {
	dir := isolated(t)
	t.Setenv("PATH", dir)
	t.Setenv("TMUX_NOTIFY_SOCKET", "")
	const stub = `#!/bin/sh
echo poll >> "$HOME/polls"
printf '%%1\t0\tagy\tagy:run:agy\t0.0\tdev\t-\n'
`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	frames, draws := 0, 0
	monitor(ctx, []string{"dev"}, 10*time.Second, monitorOptions{animate: func(ms []machine) {
		frames++
		if frames == 2 {
			cancel()
		}
	}}, func(ms []machine, _ string) { draws++ })
	if frames != 2 || draws != 1 || get(t, filepath.Join(dir, "polls")) != "poll\n" {
		t.Fatalf("got %d frames and %d table draws", frames, draws)
	}
}

func TestEmojiModeTransitions(t *testing.T) {
	now := time.Unix(100, 0)
	c := tabClient{pid: "11", mode: "emoji"}
	for prev, clear := range map[string]string{
		"11 color run":           "\x1b]1337;SetColors=tab=default\a",
		"11 title+dot run 99:⠋1": "\x1b]0;\a\x1b]21337;indicator=\a",
	} {
		data, next := tabUpdate(prev, c, tabTestSnapshot("run"), "dev", now)
		if data != clear+"\x1b]0;🟡 ⠋1 dev\a" {
			t.Fatalf("switch: %q", data)
		}
		data, next = tabUpdate(next, c, tabTestSnapshot("run done"), "dev", now.Add(250*time.Millisecond))
		if data != "\x1b]0;🟡 ⠋1 ✓1 dev\a" {
			t.Fatalf("same priority: %q", data)
		}
		off := tabClient{pid: c.pid, mode: "off"}
		if data, _ = tabUpdate(next, off, Snapshot{}, "dev", now); data != "\x1b]0;\a" {
			t.Fatalf("cleanup: %q", data)
		}
	}
}

func TestEmojiInstallUpgrade(t *testing.T) {
	_, paths := sandboxHome(t, "codex")
	mustSetup(t, "install", "--agents", "codex")
	if !strings.Contains(get(t, paths["snippet"]), "@tn_tab emoji") {
		t.Fatal("new install did not default to emoji")
	}
	mustSetup(t, "install", "--upgrade")
	if !strings.Contains(get(t, paths["snippet"]), "@tn_tab emoji") {
		t.Fatal("upgrade lost emoji mode")
	}
	mustSetup(t, "install", "--upgrade", "--tab", "auto")
	mustSetup(t, "install", "--upgrade")
	if !strings.Contains(get(t, paths["snippet"]), "@tn_tab auto") {
		t.Fatal("upgrade replaced explicit auto mode")
	}
	mustSetup(t, "uninstall")
}
