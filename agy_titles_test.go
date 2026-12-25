package main

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAgyDesktopTitle(t *testing.T) {
	ctx, call := configServer(t)
	home := os.Getenv("HOME")
	t.Setenv("TMUX", os.Getenv("TMUX_NOTIFY_SOCKET")+",1,0")
	t.Setenv("TMUX_PANE", "%0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	agent := filepath.Join(home, "agy")
	if err = os.WriteFile(agent, data, 0700); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, "caishen")
	if err = os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	call("set-environment", "-g", "TN_FOREGROUND_TEST", "1")
	call("respawn-pane", "-k", "-t", "%0", "-c", project, agent, "-test.run=^TestForegroundHelper$")
	for end := time.Now().Add(3 * time.Second); call("display-message", "-p", "-t", "%0", "#{b:pane_current_command}") != "agy"; {
		if time.Now().After(end) {
			t.Fatal("waiting for agy")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop := func(id string) Pane {
		t.Helper()
		if err := hook("agy", strings.NewReader(`{"hookEventName":"Stop","conversationId":"`+id+`","terminationReason":"NO_TOOL_CALL"}`)); err != nil {
			t.Fatal(err)
		}
		s, err := local(ctx)
		if err != nil || len(s.Panes) != 1 || s.Panes[0].State != "done" || s.Panes[0].completion == "" {
			t.Fatalf("missing Stop snapshot: %+v, %v", s, err)
		}
		return s.Panes[0]
	}
	cache := filepath.Join(home, ".gemini", "antigravity-cli", "cache", "conversation_metadata.json")
	put(t, cache, `{"conversations":{
		"`+sessionA+`":{"summary":{"ID":"`+sessionA+`","Title":"修复报价\n导入;\u0007","Preview":"private"}},
		"`+sessionB+`":{"summary":{"ID":"`+sessionB+`","Title":"核对订单"}}
	}}`)
	a := desktopAlert{pane: stop(sessionA), count: 1}
	check := func(want string) {
		t.Helper()
		if got := desktopDetail(ctx, a.pane, true); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	for _, title := range []string{"", "agy", "caishen"} {
		call("select-pane", "-t", "%0", "-T", title)
		check("caishen · 修复报价 导入；?")
	}
	if got := desktopDetail(ctx, a.pane, false); got != "caishen" {
		t.Fatal(got)
	}
	if got := a.sequence(ctx, "host", "iterm", false, true); strings.Contains(got, "subtitle=") {
		t.Fatal(got)
	}
	// The same foreground process can switch conversations between the
	// snapshot and the notification, even with two consecutive Stops.
	call("select-pane", "-t", "%0", "-T", "新会话标题")
	call("rename-window", "-t", "%0", "新窗口名")
	first := a.pane
	if err := hook("agy", strings.NewReader(`{"hookEventName":"PreToolUse","conversationId":"`+sessionA+`","toolCall":{"name":"ask_question","id":"q1"}}`)); err != nil {
		t.Fatal(err)
	}
	waiting, err := local(ctx)
	if err != nil || len(waiting.Panes) != 1 || waiting.Panes[0].State != "wait" {
		t.Fatalf("missing question snapshot: %+v, %v", waiting, err)
	}
	a.pane = waiting.Panes[0]
	check("caishen · 修复报价 导入；?")
	if err := hook("agy", strings.NewReader(`{"hookEventName":"PreInvocation","conversationId":"`+sessionB+`"}`)); err != nil {
		t.Fatal(err)
	}
	check("caishen")
	a.pane = first
	check("caishen")
	next := stop(sessionB)
	check("caishen")
	a.pane = next
	want := base64.StdEncoding.EncodeToString([]byte("caishen · 核对订单"))
	if got := a.sequence(ctx, "host", "iterm", true, true); !strings.Contains(got, ";subtitle="+want+";") {
		t.Fatal(got)
	}
	call("select-pane", "-t", "%0", "-T", "caishen")
	call("rename-window", "-t", "%0", "agy")
	call("set-option", "-p", "-t", "%0", "@tn_session", "agy:"+sessionA+":1.1")
	check("caishen")
	a.pane = stop(sessionA)
	put(t, cache, `{"conversations":{"`+sessionA+`":{"summary":{"ID":"`+sessionB+`","Title":"wrong conversation","Preview":"private"}}}}`)
	check("caishen")
	put(t, cache, `{"conversations":{"`+sessionA+`":{"summary":{"Preview":"private"}}}}`)
	check("caishen")
	put(t, cache, "invalid")
	call("select-pane", "-t", "%0", "-T", "手动标题")
	check("caishen · 手动标题")
}

func TestAgyTitleDatabase(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 unavailable")
	}
	home := isolated(t)
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	put(t, filepath.Join(dir, "cache", "conversation_metadata.json"), `{"conversations":{"`+sessionA+`":{"summary":{"Title":"old"}}}}`)
	db := filepath.Join(dir, "conversation_summaries.db")
	sql := `CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, title TEXT, preview TEXT);
	INSERT INTO conversation_summaries VALUES ('` + sessionB + `', 'other', 'hidden'), ('` + sessionA + `', '报价接口', 'hidden');`
	if out, err := exec.Command("sqlite3", "-init", os.DevNull, db, sql).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	put(t, filepath.Join(home, ".sqliterc"), ".print unexpected\n")
	if got := agyTitle(context.Background(), sessionA); got != "报价接口" {
		t.Fatal(got)
	}
	if got := agyTitle(context.Background(), "invalid"); got != "" {
		t.Fatal(got)
	}
	put(t, db, "broken")
	if got := agyTitle(context.Background(), sessionA); got != "old" {
		t.Fatal(got)
	}
}
