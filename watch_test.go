package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWatchKeyboard(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	if os.Getenv("TN_WATCH_CHILD") == "1" {
		ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
		defer stop()
		if err := dashboard(ctx, []string{"watch", "-interval", "6s"}); err != nil || ctx.Err() != nil {
			t.Fatal("watch did not exit cleanly", err, ctx.Err())
		}
		return
	}
	_, call := configServer(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	call("set-environment", "-g", "TN_WATCH_CHILD", "1")
	call("set-environment", "-g", "GORACE", "atexit_sleep_ms=0")
	call("set-environment", "-g", "TN_WATCH_EXE", exe)
	call("respawn-pane", "-k", "-t", "%0", `before=$(stty -g); "$TN_WATCH_EXE" -test.run '^TestWatchKeyboard$' && [ "$(stty -g)" = "$before" ] && echo restored; sleep 15`)
	screen := func() string { return call("capture-pane", "-p", "-t", "%0") }
	await := func(s string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
			if strings.Contains(screen(), s) {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("missing %s: %s", s, screen())
	}
	await("Ctrl+C to exit")
	call("send-keys", "-t", "%0", "-l", "unwanted-input")
	time.Sleep(100 * time.Millisecond)
	if got := screen(); strings.Contains(got, "unwanted") || !strings.Contains(got, "Ctrl+C to exit") {
		t.Fatal(got)
	}
	call("send-keys", "-t", "%0", "C-c")
	await("restored")
}
