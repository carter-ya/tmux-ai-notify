package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStaleReadReceipt(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	ctx, call := configServer(t)
	const row = "%0\t0\tagy\tagy:done:agy:14\t0.0\tdev\t-\t"
	current := func() string { return call("show", "-pqv", "-t", "%0", "@tn_read") }
	for _, previous := range []string{"", digest([]byte("earlier"))} {
		call("set", "-p", "-t", "%0", "@tn_read", previous)
		// Both clients observed the same receipt, but only the second
		// client's panel has refreshed since the latest Stop.
		old := parsePanes(row + previous)[0]
		latest := parsePanes(strings.Replace(row, ":14", ":15", 1) + previous)[0]
		data, err := json.Marshal(old)
		if err != nil || previous != "" && strings.Contains(string(data), previous) {
			t.Fatal("receipt leaked into snapshot", err)
		}
		for i := 0; i < 2; i++ {
			if msg := markRead(ctx, latest); !strings.Contains(msg, "已标记") || current() != latest.completion {
				t.Fatalf("could not acknowledge the same event twice: %q", msg)
			}
		}
		if msg := markRead(ctx, old); current() != latest.completion || strings.Contains(msg, "已标记") {
			t.Fatalf("stale chooser rolled back the latest receipt: %q", msg)
		}
	}
	// Pane options are user-editable. Never interpolate a malformed receipt
	// into the server-side command, even if it matches the live option.
	const malformed = "#{pane_id}"
	call("set", "-p", "-t", "%0", "@tn_read", malformed)
	if msg := markRead(ctx, parsePanes(row + malformed)[0]); strings.Contains(msg, "已标记") || current() != malformed {
		t.Fatal("accepted malformed receipt", msg)
	}
}

func TestStaleAutoReadReceipt(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithPopupFocus) != "1" {
		t.Skip("requires automatic read support")
	}
	call("source-file", "examples/tmux.conf")
	const row = "%0\t0\tagy\tagy:done:agy:14\t0.0\tdev\t-"
	s := Snapshot{Panes: parsePanes(row)}
	c := tabClient{session: "$0", tty: "/dev/pts/44", viewer: viewer{pane: "%0", timeout: time.Second}}
	call("set", "-g", "@tn_view_"+c.tty, "in")
	observeDone(ctx, c, s, time.Unix(100, 0))
	c.viewer.stay = call("show", "-pqv", "-t", "%0", "@tn_stay")
	if c.viewer.stay == "" || !strings.HasSuffix(call("show", "-gqv", "@tn_view_"+c.tty), ":100000:100000") {
		t.Fatal("auto-read timer did not start")
	}
	latest := parsePanes(strings.Replace(row, ":14", ":15", 1))[0]
	markRead(ctx, latest)
	observeDone(ctx, c, s, time.Unix(101, 0))
	if call("show", "-pqv", "-t", "%0", "@tn_read") != latest.completion || s.Panes[0].State != "done" {
		t.Fatal("delayed status job rolled back a newer manual receipt")
	}
}
