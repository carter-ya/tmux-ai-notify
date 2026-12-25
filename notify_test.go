package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func isolated(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	return dir
}

func TestSharedCodex(t *testing.T) {
	isolated(t)
	// The daemon always reports the first pane, even when pane 2 is active.
	t.Setenv("TMUX_PANE", "%1")
	t.Setenv("TMUX", "/not-a-real-socket,100,0")
	const id = "11111111-1111-7111-8111-111110000000"
	const raw = "%1\t0\tcodex\t\t1.0\tai\tReady | 22222222-2222-7222-8222-22222...\n" +
		"%2\t0\tcodex\t\t1.1\tai\tThinking | 11111111-1111-7111-8111-11111..."
	if err := hook("codex", strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":"request_user_input","session_id":"`+id+`","prompt":"private"}`)); err != nil {
		t.Fatal(err)
	}
	p := parsePanes(raw)
	if len(p) != 2 || p[0].State != "idle" || p[1].State != "wait" {
		t.Fatal(p)
	}
	t.Setenv("TMUX", "")
	if err := hook("codex", strings.NewReader(`{"hook_event_name":"Stop","session_id":"`+id+`"}`)); err != nil {
		t.Fatal(err)
	}
	if p = parsePanes(strings.Replace(raw, "Thinking", "Ready", 1)); p[1].State != "done" {
		t.Fatal(p)
	}
	if err := recordCodex(id, "clear"); err != nil {
		t.Fatal(err)
	}
	if p = parsePanes(raw); p[0].State != "idle" || p[1].State != "run" {
		t.Fatal(p)
	}
	// Both IDs share the title prefix. Neither event should override the TUI.
	for _, thread := range []string{id, id[:35] + "1"} {
		if err := recordCodex(thread, "wait:input"); err != nil {
			t.Fatal(err)
		}
	}
	if p = parsePanes(raw); p[1].State != "run" {
		t.Fatal(p)
	}
	if got := codexState("project directory"); got != "unknown" {
		t.Fatal(got)
	}
}

func TestCodexResumeAfterServerRestart(t *testing.T) {
	isolated(t)
	const id = "11111111-1111-7111-8111-111110000000"
	cache, err := codexDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cache, id)
	old := time.Unix(99, 0)
	for _, tc := range []struct{ record, title, start, want string }{
		{"done:99999999999", "Ready", "100", "idle"},
		{"done:99999999999", "Idle", "100", "idle"},
		{"done:99999999999", "Action Required", "100", "wait"},
		{"done:100000000000", "Ready", "100", "done"},
		{"done:99999999999", "Ready", "", "done"},
		{"done:99999999999", "Ready", "invalid", "done"},
		{"done", "Ready", "100", "idle"},
		{"wait:input", "Working", "100", "run"},
		{"wait:input", "Working", "99", "wait"},
	} {
		put(t, path, tc.record)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		p, _ := parsePane("%1\t0\tcodex\t\t1.0\tai\t" + tc.title + " | " + id + "\t\t" + tc.start)
		if p.State != tc.want || (p.completion != "") != (tc.want == "done") {
			t.Errorf("%+v: got %+v", tc, p)
		}
	}
}

func TestPaneStopAcrossServerRestart(t *testing.T) {
	for _, agent := range []string{"claude", "agy"} {
		t.Run(agent, func(t *testing.T) {
			record := agent + ":done:" + agent
			row := func(suffix, read, start string) Pane {
				p, _ := parsePane("%1\t0\t" + agent + "\t" + record + suffix + "\t1.0\tai\t-\t" + read + "\t" + start)
				return p
			}
			// Reconnecting to the same server keeps both unread and read results.
			const stop = ":99999999999"
			token := digest([]byte(record + stop))
			if p := row(stop, "", "90"); p.State != "done" || p.completion != token {
				t.Fatalf("unread on reconnect: %+v", p)
			}
			if p := row(stop, token, "90"); p.State != "idle" {
				t.Fatalf("read on reconnect: %+v", p)
			}
			// A restored pane can have its hook option but no read receipt.
			if p := row(stop, "", "100"); p.Agent != agent || p.State != "idle" || p.completion != "" {
				t.Fatalf("restored old Stop: %+v", p)
			}
			for _, suffix := range []string{":100000000000", ":101000000000", "", ":invalid"} {
				if p := row(suffix, token, "100"); p.State != "done" || p.completion != digest([]byte(record+suffix)) || p.receipt != token {
					t.Errorf("lost current or undated Stop %q: %+v", suffix, p)
				}
			}
			for _, start := range []string{"", "invalid", "99999999999999999999"} {
				if p := row(stop, "", start); p.State != "done" {
					t.Errorf("lost Stop with unknown server start %q: %+v", start, p)
				}
			}
		})
	}
}

func TestAgyChangedForeground(t *testing.T) {
	ctx, call := configServer(t)
	// The pane now belongs to another command with its own matching record.
	// An old agy Stop must not authorize capturing the new command's output.
	call("set-option", "-pF", "-t", "%0", paneOption, "agy:done:#{pane_current_command}:100000000000")
	raw := "%0\t0\tagy\tagy:done:agy:100000000000\t0.0\tpersonal\t1:0:24\t\t100"
	got := activeSnapshot(ctx, raw)
	if len(got.Panes) != 1 || got.Panes[0].State != "unknown" || got.Panes[0].completion != "" {
		t.Fatalf("accepted different foreground command: %+v", got)
	}
}

func TestCodexBackgroundTerminal(t *testing.T) {
	isolated(t)
	const id = "11111111-1111-7111-8111-111110000000"
	const title = "Waiting | 11111111-1111-7111-8111-11111..."
	for _, status := range []string{"Waiting", "Waiting for background terminal", title, "⠇ " + title, "⠋ Working"} {
		if got := codexState(status); got != "run" {
			t.Errorf("%s: got %s, want run", status, got)
		}
	}
	for _, step := range []struct{ event, tool, want string }{
		{"PreToolUse", "Bash", "⠋1"},
		{"PermissionRequest", "Bash", "⠋1"},
		{"PostToolUse", "Bash", "⠋1"},
		{"PreToolUse", "request_user_input", "!1"},
		{"PostToolUse", "request_user_input", "⠋1"},
		{"PreToolUse", "ExitPlanMode", "!1"},
		{"PostToolUse", "ExitPlanMode", "⠋1"},
	} {
		input := `{"session_id":"` + id + `","hook_event_name":"` + step.event + `","tool_name":"` + step.tool + `"}`
		if err := hook("codex", strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
		s := Snapshot{Panes: parsePanes("%1\t0\tcodex\t\t1.0\tai\t" + title)}
		if got := tabSummary([]machine{{data: s}}, 0); got != step.want {
			t.Errorf("%s %s: got %q, want %q", step.event, step.tool, got, step.want)
		}
	}
	for _, status := range []string{"Waiting for input", "Waiting for approval", "Needs input",
		"Action Required", "[ ! ] Action Required", "[ . ] Action Required", "  .   Action Required"} {
		if got := codexState(status + " | " + id); got != "wait" {
			t.Errorf("%s: got %s, want wait", status, got)
		}
	}
}

func TestCodexApprovalAndPlanInput(t *testing.T) {
	isolated(t)
	const id = "11111111-1111-7111-8111-111110000000"
	check := func(event, tool, active, fallback string) {
		t.Helper()
		input := `{"session_id":"` + id + `","hook_event_name":"` + event + `","tool_name":"` + tool + `"}`
		if err := hook("codex", strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
		for title, want := range map[string]string{
			"⠙ Working": active, "Thinking": active, "Waiting": active,
			"Reviewing": active, "Waiting for background terminal": active,
			"[ ! ] Action Required": "wait", "[ . ] Action Required": "wait",
			"Waiting for approval": "wait", "Custom": fallback,
		} {
			if got := codexState(title + " | " + id); got != want {
				t.Errorf("%s %s with %s: got %s, want %s", event, tool, title, got, want)
			}
		}
	}
	check("PermissionRequest", "Bash", "run", "wait")
	check("PostToolUse", "Bash", "run", "run")
	check("PreToolUse", "request_user_input", "wait", "wait")
	check("PostToolUse", "request_user_input", "run", "run")
	check("PreToolUse", "ExitPlanMode", "wait", "wait")
	check("PostToolUse", "ExitPlanMode", "run", "run")
}

func TestEvents(t *testing.T) {
	for _, tc := range []struct {
		h    hookInput
		want string
	}{
		{hookInput{AgyEvent: "PreInvocation"}, "run"},
		{hookInput{AgyEvent: "Stop", Conversation: "child", Root: "root"}, ""},
		{hookInput{Event: "Stop", AgentID: "child"}, ""},
		{hookInput{Event: "Interrupt"}, "idle"},
		{hookInput{Event: "StopFailure"}, "error"},
		{hookInput{Event: "PreToolUse", Tool: "AskUserQuestion"}, "wait"},
		{hookInput{Event: "PostToolUse"}, "run"},
	} {
		if got := transition(tc.h); got != tc.want {
			t.Errorf("%v: got %s, want %s", tc.h, got, tc.want)
		}
	}
	for agent := range events {
		var out bytes.Buffer
		if err := hookConfig(agent, &out); err != nil {
			t.Fatal(err)
		}
		if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "hook "+agent) {
			t.Fatal(out.String())
		}
	}
}

func TestPaneScope(t *testing.T) {
	isolated(t)
	raw := "%1\t0\tclaude\tclaude:run:claude\t0.1\tdev\tprivate\n" +
		"%1\t0\tclaude\tclaude:run:claude\t0.1\tlinked\tprivate\n" +
		"%2\t0\tzsh\tagy:run:agy\t0.2\tdev\tprivate\n" +
		"%3\t1\tagy\t\t0.3\tdev\tprivate\n" +
		"%4\t0\tvim\tagy:run:vim\t0.4\tdev\tprivate\n" +
		"%5\t0\tagy\tagy:done:agy\t0.5\tdev\tprivate"
	p := parsePanes(raw)
	b, _ := json.Marshal(p)
	if len(p) != 2 || p[0].State != "run" || p[1].State != "done" || bytes.Contains(b, []byte("private")) {
		t.Fatal(string(b))
	}
}

func TestMultiHost(t *testing.T) {
	dir := isolated(t)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("TMUX_NOTIFY_SOCKET", filepath.Join(dir, "absent"))
	const mock = `#!/bin/sh
case "$*" in
  *" bad "*) exit 255 ;;
  *" broken "*) echo '{}' ;;
  *" missingSession "*) echo '{"panes":[{"window":"2.1","pane":"%1","agent":"claude","state":"wait"}]}' ;;
  *" emptySession "*) echo '{"panes":[{"session":"  ","window":"2.1","pane":"%1","agent":"claude","state":"wait"}]}' ;;
  *" missingWindow "*) echo '{"panes":[{"session":"test","pane":"%1","agent":"claude","state":"wait"}]}' ;;
  *" badWindow "*) echo '{"panes":[{"session":"test","window":"2-1","pane":"%1","agent":"claude","state":"wait"}]}' ;;
  *) echo '{"panes":[{"session":"dev\u001b]0;bad\u0007","window":"2.0","pane":"%0","agent":"claude","state":"wait"}]}' ;;
esac`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(mock), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := remote(ctx, "-V"); err == nil {
		t.Fatal("unexpected SSH option")
	}
	var result string
	monitor(ctx, []string{"local", "ok", "bad", "broken", "missingSession", "emptySession", "missingWindow", "badWindow"}, 0, monitorOptions{}, func(ms []machine, _ string) { result = table(ms, reportStyle{}) })
	if !strings.Contains(result, "AI WAIT 1  OFFLINE 6") || strings.ContainsAny(result, "\x1b\a") {
		t.Fatal(result)
	}
}

// Run the test executable under a known foreground name without starting a
// real agent, reading any user credentials or contacting a model.
func TestForegroundHelper(t *testing.T) {
	if os.Getenv("TN_FOREGROUND_TEST") == "1" {
		if name := filepath.Base(os.Args[0]); name == "codex" || name == "agy" {
			scan := bufio.NewScanner(os.Stdin)
			for scan.Scan() {
				// Redraw the simulated screen, then signal the completed frame.
				_, _ = os.Stdout.WriteString("\033[2J\033[H" + strings.ReplaceAll(scan.Text(), `\n`, "\n") + "\033]2;rendered\007")
			}
			return
		}
		time.Sleep(30 * time.Second)
	}
}

func TestTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	dir := isolated(t)
	// Short socket path for macOS.
	s, err := os.MkdirTemp("/tmp", "tn-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(s)
	socket := filepath.Join(s, "test")
	t.Setenv("TMUX_NOTIFY_SOCKET", socket)
	t.Setenv("TMUX", "")
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("TN_FOREGROUND_TEST", "1")
	t.Setenv("PATH", s+":"+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err = tmux(ctx, "-f", "/dev/null", "new-session", "-d", "-x", "120", "-y", "24", "-s", "ai", "-c", dir, "exec sleep 15"); err != nil {
		t.Fatal(err)
	}
	defer tmux(ctx, "kill-server")
	t.Setenv("TMUX", socket+",1,0")
	t.Setenv("TMUX_PANE", "%0")
	for i := 0; i < 2; i++ {
		if _, err = tmux(ctx, "source-file", "examples/tmux.conf", ";", "source-file", "examples/title.conf"); err != nil {
			t.Fatal(err)
		}
	}
	right, err := tmux(ctx, "show-options", "-gv", "status-right")
	if err != nil || strings.Count(string(right), "tmux-ai-notify status") != 1 {
		t.Fatalf("%s %v", right, err)
	}
	// A background hook may inherit this pane while sleep is still active.
	if err = hook("claude", strings.NewReader(`{"hook_event_name":"PermissionRequest"}`)); err != nil {
		t.Fatal(err)
	}
	if got, err := tmux(ctx, "show-options", "-pqv", "-t", "%0", paneOption); err != nil || len(got) != 0 {
		t.Fatalf("claimed sleep: %q %v", got, err)
	}
	if snap, err := local(ctx); err != nil || len(snap.Panes) != 0 {
		t.Fatalf("sleep reported as agent: %v %v", snap, err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"claude", "agy", "codex"} {
		name := agent
		if agent == "claude" {
			name = "2.1.294"
			if err = os.Symlink(name, filepath.Join(s, agent)); err != nil {
				t.Fatal(err)
			}
		}
		if err = os.WriteFile(filepath.Join(s, name), bin, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err = tmux(ctx, "respawn-pane", "-k", "-t", "%0", filepath.Join(s, name), "-test.run=^TestForegroundHelper$"); err != nil {
			t.Fatal(err)
		}
		for {
			cur, err := tmux(ctx, "display-message", "-p", "-t", "%0", "#{pane_current_command}")
			if err != nil || ctx.Err() != nil {
				t.Fatalf("waiting for %s: %s %v", name, cur, err)
			}
			if strings.TrimSpace(string(cur)) == name {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		render := func(screen string) {
			t.Helper()
			if _, err = tmux(ctx, "select-pane", "-t", "%0", "-T", "drawing", ";",
				"send-keys", "-t", "%0", "-l", strings.ReplaceAll(screen, "\n", `\n`), ";",
				"send-keys", "-t", "%0", "Enter"); err != nil {
				t.Fatal(err)
			}
			for {
				title, err := tmux(ctx, "display-message", "-p", "-t", "%0", "#{pane_title}")
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(string(title)) == "rendered" {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		assertState := func(want string) {
			t.Helper()
			snap, err := local(ctx)
			if err != nil || len(snap.Panes) != 1 || snap.Panes[0].Agent != agent || snap.Panes[0].State != want {
				t.Fatalf("%s: got %+v (%v); want %s", agent, snap, err, want)
			}
		}
		send := func(source, event string) {
			t.Helper()
			if err = hook(source, strings.NewReader(event)); err != nil {
				t.Fatal(err)
			}
		}
		assertIdentity := func(want string) {
			t.Helper()
			panes, err := sessionPanes(ctx)
			if err != nil || len(panes) != 1 || panes[0].identity != want {
				t.Fatalf("identity: %+v %v, want %q", panes, err, want)
			}
			snap, err := local(ctx)
			raw, marshalErr := json.Marshal(snap)
			if err != nil || marshalErr != nil || bytes.Contains(raw, []byte(sessionA)) {
				t.Fatal(string(raw), err, marshalErr)
			}
		}
		if agent != "codex" {
			// A restored pane option can name a versioned foreground command.
			if _, err = tmux(ctx, "set-option", "-p", "-t", "%0", paneOption, agent+":done:"+name+":1000000000"); err != nil {
				t.Fatal(err)
			}
			assertState("idle")
		}
		switch agent {
		case "claude":
			send("claude", `{"hook_event_name":"SessionStart","session_id":"`+sessionA+`"}`)
			send("claude", `{"hook_event_name":"Stop","agent_id":"child","session_id":"`+sessionB+`"}`)
			send("claude", `{"hook_event_name":"PermissionRequest"}`)
			assertState("wait")
			send("agy", `{"hookEventName":"Stop","conversationId":"`+sessionB+`"}`)
			assertIdentity("claude:" + sessionA)
			// The server may not have the interactive shell's CLI symlink.
			original := os.Getenv("PATH")
			t.Setenv("PATH", strings.TrimPrefix(original, s+":"))
			panes, err := sessionPanes(ctx)
			if err != nil || len(panes) != 1 || panes[0].Agent != "claude" || panes[0].identity != "claude:"+sessionA {
				t.Fatalf("lost verified Claude identity without CLI on PATH: %+v %v", panes, err)
			}
			t.Setenv("PATH", original)
			assertState("wait")
			send("claude", `{"hook_event_name":"Stop"}`)
			assertState("done")
			send("claude", `{"hook_event_name":"SessionEnd"}`)
			assertIdentity("")
			if got, err := tmux(ctx, "show-options", "-pqv", "-t", "%0", paneOption); err != nil || len(got) != 0 {
				t.Fatalf("SessionEnd retained %q %v", got, err)
			}
		case "agy":
			send("agy", `{"hookEventName":"SessionStart","conversationId":"`+sessionA+`"}`)
			send("agy", `{"hookEventName":"PreInvocation"}`)
			assertState("run")
			send("agy", `{"hookEventName":"PreToolUse","toolCall":{"name":"run_command"}}`)
			assertState("run")
			send("agy", `{"hookEventName":"PreToolUse","toolCall":{"name":"ask_question","args":{"questions":[]}}}`)
			assertState("wait")
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"name":"read_file"}}`)
			send("agy", `{"hookEventName":"PostToolUse","conversationId":"sub","rootConversationId":"main","toolCall":{"name":"ask_question"}}`)
			assertIdentity("agy:" + sessionA)
			assertState("wait")
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"name":"ask_question"},"result":"answer"}`)
			assertState("run")
			send("agy", `{"hookEventName":"PreToolUse","toolCall":{"name":"ask_question","id":"A"}}`)
			send("agy", `{"hookEventName":"Stop","terminationReason":"USER_CANCELED"}`)
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"name":"ask_question","id":"A"}}`)
			assertState("idle")
			// A delayed answer to A must not dismiss the new question B.
			send("agy", `{"hookEventName":"PreToolUse","toolCall":{"name":"ask_question","id":"B:#{pane_id},private"}}`)
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"name":"ask_question","id":"A"}}`)
			assertState("wait")
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"name":"ask_question"}}`)
			send("agy", `{"hookEventName":"PostToolUse","conversationId":"child","rootConversationId":"main","toolCall":{"name":"ask_question","id":"B:#{pane_id},private"}}`)
			assertState("wait")
			if got, err := tmux(ctx, "show-options", "-pqv", "-t", "%0", paneOption); err != nil || strings.TrimSpace(string(got)) != "agy:wait:agy:"+digest([]byte("B:#{pane_id},private")) {
				t.Fatalf("expected only a digest of the waiting call ID: %q %v", got, err)
			}
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"name":"ask_question","id":"B:#{pane_id},private"}}`)
			assertState("run")
			send("agy", `{"hookEventName":"PreToolUse","toolCall":{"name":"ask_question"}}`)
			send("agy", `{"hookEventName":"PostToolUse","toolCall":{"id":"old","name":"ask_question"}}`)
			assertState("wait")
			send("agy", `{"hookEventName":"PreInvocation"}`)
			send("claude", `{"hook_event_name":"SessionEnd"}`)
			assertState("run")
			for reason, want := range map[string]string{"NO_TOOL_CALL": "done", "ERROR": "error", "USER_CANCELED": "idle", "MAX_INVOCATIONS": "error", "OTHER": "unknown"} {
				send("agy", `{"hookEventName":"Stop","terminationReason":"`+reason+`"}`)
				assertState(want)
			}
			// A main conversation can stop while a background reviewer is still running.
			const review = "  ● Agent(research: Code Reviewer) · Gemini Neon  Checking changes... · 9m21s"
			const prompt = "────────────\n> \n────────────\n"
			const active = prompt + review + "\033[2;3H"
			render(active)
			// A restored Stop stays stale even if the screen already contains
			// a background task. Check the fast and ambiguous lookup paths.
			if _, err = tmux(ctx, "set-option", "-p", "-t", "%0", paneOption, "agy:done:agy:1000000000"); err != nil {
				t.Fatal(err)
			}
			assertState("idle")
			const history = review + "\n" + prompt
			render(history + review + "\033[3;3H")
			assertState("idle")
			// Stop times in the tmux startup second are still current.
			if _, err = tmux(ctx, "set-option", "-pF", "-t", "%0", paneOption, "agy:done:agy:#{start_time}000000000"); err != nil {
				t.Fatal(err)
			}
			assertState("run")
			render(active)
			assertState("run")
			send("agy", `{"hookEventName":"Stop","terminationReason":"NO_TOOL_CALL"}`)
			assertState("run")
			render(prompt)
			assertState("done")
			render(review + "\n" + prompt)
			assertState("done") // Same line in earlier output.
			render(history + review + "\033[3;3H")
			assertState("run") // Earlier output must not hide an active row.
			prev := "123"
			checkAlert := func(want string, count int) {
				t.Helper()
				current, all, err := tabSnapshots(ctx, tabClient{session: "$0"})
				if err != nil || len(current.Panes) != 1 || current.Panes[0].State != want {
					t.Fatalf("tab: %+v, %v; want %s", current, err, want)
				}
				alert, next := desktopUpdate(prev, "123", machine{data: all})
				if alert.count != count {
					t.Fatalf("got %d alerts for %s, want %d", alert.count, want, count)
				}
				prev = next
			}
			checkAlert("run", 0)
			render(history + "\n\n" + review + "\033[3;3H")
			assertState("run")
			render(history + "\033[3;3H")
			checkAlert("done", 1)
			checkAlert("done", 0)
			// A newer Stop can replace the original between list-panes and
			// capture-pane without changing the cursor or foreground command.
			before, err := localPaneData(ctx, "", paneFormat)
			if err != nil {
				t.Fatal(err)
			}
			send("agy", `{"hookEventName":"Stop","terminationReason":"NO_TOOL_CALL"}`)
			if got := activeSnapshot(ctx, string(before)); len(got.Panes) != 1 || got.Panes[0].State != "unknown" || got.Panes[0].completion != "" {
				t.Fatalf("announced a replaced Stop: %+v", got)
			}
			assertState("done")
			render(review + "\033[1;3H")
			assertState("done") // The cursor row itself doesn't count.
			render(prompt + "  ● Agent(research: Code Reviewer) · Gemini Neon  Finished\033[2;3H")
			assertState("done")
			render(prompt + "  ✓ Agent(research: Code Reviewer) · Gemini Neon  Finished · 9m21s\033[2;3H")
			assertState("done")
			render(strings.Repeat("\n", 6) + prompt + review + "\033[8;3H")
			assertState("run")
			send("agy", `{"hookEventName":"PreToolUse","toolCall":{"name":"ask_question"}}`)
			assertState("wait")
			send("agy", `{"hookEventName":"Stop","terminationReason":"ERROR"}`)
			assertState("error")
			render(prompt)
			send("agy", `{"hookEventName":"SessionStart","conversationId":"invalid"}`)
			assertIdentity("")
		case "codex":
			// Rebuilding tmux loses @tn_read but leaves the old Stop on disk.
			// A resumed TUI can show Ready before sending any new hooks.
			const id = "11111111-1111-7111-8111-111110000000"
			if err = recordCodex(id, "done:1000000000"); err != nil {
				t.Fatal(err)
			}
			if _, err = tmux(ctx, "select-pane", "-t", "%0", "-T", "Ready | "+id[:29]+"..."); err != nil {
				t.Fatal(err)
			}
			assertState("idle")
			send("codex", `{"hook_event_name":"Stop","session_id":"`+id+`"}`)
			assertState("done")

			if _, err = tmux(ctx, "select-pane", "-t", "%0", "-T", "Waiting | 11111111-1111-7111-8111-11111..."); err != nil {
				t.Fatal(err)
			}
			assertState("run")
			for _, prefix := range []string{"[ ! ] Action Required", "[ . ] Action Required", "⠙ Working"} {
				if _, err = tmux(ctx, "select-pane", "-t", "%0", "-T", prefix+" | 11111111-1111-7111-8111-11111..."); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(prefix, "Action Required") {
					assertState("wait")
				} else {
					assertState("run")
				}
			}
			send("codex", `{"hook_event_name":"PermissionRequest","session_id":"11111111-1111-7111-8111-111110000000"}`)
			assertState("run")
			for _, suffix := range []string{"...", "…"} {
				if _, err = tmux(ctx, "select-pane", "-t", "%0", "-T", "Thinking | 11111111-1111-7111-8111-11111"+suffix); err != nil {
					t.Fatal(err)
				}
				assertState("run")
			}
			send("codex", `{"hook_event_name":"PreToolUse","tool_name":"request_user_input","session_id":"11111111-1111-7111-8111-111110000000"}`)
			assertState("wait")
			send("codex", `{"hook_event_name":"PostToolUse","tool_name":"request_user_input","session_id":"11111111-1111-7111-8111-111110000000"}`)
			assertState("run")
			send("codex", `{"hook_event_name":"Stop","session_id":"11111111-1111-7111-8111-111110000000"}`)
			const planPicker = "  Implement this plan?\n\n\n› 1. Yes, implement this plan      Switch to Default and start coding"
			// Layouts from openai/codex rust-v0.179.0, tui/src/bottom_pane/snapshots/
			// codex_tui__bottom_pane__mcp_server_elicitation__tests__*.snap.
			const mcpHeader = "  Field 1/1\n  Server: cua_repl (environment local)\n\n"
			const mcpChoices = "  › 1. Allow                   Run the tool and continue\n" +
				"    2. Allow for this session  Run the tool and remember this choice for this session\n" +
				"    3. Always allow            Run the tool and remember this choice for future tool calls\n" +
				"    4. Cancel                  Cancel this tool call\n"
			const mcpFooter = "  enter to submit | esc to cancel"
			const computerUse = mcpHeader + "  Allow Computer Use to use \"Google Chrome\"?\n\n  App: Google Chrome\n\n" + mcpChoices + mcpFooter
			const noServer = "  Field 1/1\n  Allow this request?\n" + mcpChoices + "\n\n\n\n\n\n\n" + mcpFooter
			const booleanForm = "  Field 1/1 (1 required unanswered)\n  Server: server-1 (environment env-b)\n\n" +
				"  Allow this request?\n\n  Confirm\n  Approve the pending action.\n  › 1. True\n    2. False\n\n\n\n\n"
			const numericForm = "  Field 1/5 (2 required unanswered)\n  Server: server-1\n\n  Complete your order\n\n" +
				"  amount\n\n  › 9007199254740994\n\n  Enter a value of at most 9007199254740993. | enter to submit answer\n" +
				"  ⌃p / ⌃n change field | f6 to decline | esc to cancel"
			const lastField = "  Field 3/3\n  Server: server-1\n\n  Confirm\n  › 1. True\n    2. False\n" +
				"  enter to submit all | ←/→ to navigate fields | f6 to decline | esc to cancel"
			for _, tc := range []struct{ title, screen, want string }{
				{"Ready", "  Implement this plan?", "done"},
				{"Ready", planPicker, "wait"},
				{"Ready", "  Implement this plan?\n\n\n› 2. Yes, clear context and implement", "wait"},
				{"Ready", "  Implement this plan?\n\n\n› 3. No, stay in Plan mode", "wait"},
				{"Ready", "› 3. No, stay in Plan mode", "done"},
				{"Ready", "  Plan mode", "done"},
				{"● Ready", planPicker, "wait"},
				{"● ⠙ Working", planPicker, "run"},
				{"● Ready", "  Plan mode", "done"},
				{"● ⠙ Working", computerUse, "wait"},
				{"● ⠙ Working", "  Working", "run"},
				{"Working", noServer, "wait"},
				{"Thinking", strings.NewReplacer("› 1.", "  1.", "    3.", "  › 3.").Replace(noServer), "wait"},
				{"Working", "  Field 1/1\n  Allow this request?\n    1. Allow   Run the tool and continue\n  › 2. Cancel  Cancel this tool call\n" + mcpFooter, "wait"},
				{"Thinking", booleanForm + "  enter to submit | f6 to decline | esc to cancel", "wait"},
				{"Thinking", booleanForm + "  enter to submit | f6 to decline\n  esc to cancel", "wait"},
				{"Thinking", "  Field 1/1 (1 required unanswered)\n  Server: server-1\n\n  Enter a name\n\n  › Type your answer\n\n  ⌃x enter to submit | f6 to decline | esc to cancel", "wait"},
				{"Waiting", numericForm, "wait"},
				{"Waiting", lastField, "wait"},
				{"Ready", computerUse, "done"},
				{"Ready", mcpFooter + "\n" + mcpHeader + mcpChoices, "done"},
				{"Failed", noServer, "error"},
				{"Working", mcpFooter + "\n" + mcpHeader + mcpChoices, "run"},
				{"Thinking", booleanForm + "  f6 to decline | enter to submit | esc to cancel", "run"},
				{"Working", computerUse + "\n  More output", "run"},
				{"Working", computerUse + "\n  More output\033[?25l", "run"},
				{"Working", computerUse + "\n" + strings.Repeat(" ", 120) + "\033[?25l", "wait"},
				{"Working", "\033[?25h" + computerUse + "\n", "wait"},
				{"Working", computerUse + strings.Repeat("\n  More output", 10), "run"},
				{"Working", "  Server: other\n  Field 1/1\n  › Type your answer\n  enter to submit | f6 to decline | esc to cancel", "run"},
				{"Working", strings.Replace(noServer, "›", " ", 1), "run"},
				{"Working", mcpHeader + mcpFooter, "run"},
				{"Thinking", mcpHeader + mcpChoices, "run"},
				{"Thinking", mcpHeader + "  Hint: enter to submit | esc to cancel", "run"},
				{"Working", mcpChoices + mcpFooter, "run"},
				{"Working", "  Field 1/1\n" + mcpFooter, "run"},
				{"Working", "  Server: other\n" + mcpFooter, "run"},
			} {
				render(tc.screen)
				if _, err = tmux(ctx, "select-pane", "-t", "%0", "-T", tc.title+" | 11111111-1111-7111-8111-11111..."); err != nil {
					t.Fatal(err)
				}
				snap, err := local(ctx)
				if err != nil || len(snap.Panes) != 1 || snap.Panes[0].Agent != agent || snap.Panes[0].State != tc.want {
					t.Errorf("%s screen %q: got %+v (%v); want %s", tc.title, tc.screen, snap, err, tc.want)
				}
			}
		}
	}
}

func TestSessionScopeWithoutSignalSupport(t *testing.T) {
	dir := isolated(t)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("TMUX_NOTIFY_SOCKET", "")
	const fake = `#!/bin/sh
[ "$1" = -u ] && shift
case "$1" in
 list-clients) printf '1234\t/dev/tty1\t$9\t0\tdot\tlinux\t\t\n' ;;
 list-panes)
    case "$*" in
       *'-s -t $9'*) printf '%%1\t0\tagy\tagy:run:agy\t0.0\tselected\tx\n' ;;
       *) exit 1 ;;
    esac ;;
 *) touch "$HOME/unexpected-terminal-write"; exit 1 ;;
esac`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	s, _, err := clientStatus(context.Background(), "1234", time.Now())
	if err != nil || len(s.Panes) != 1 || s.Panes[0].Session != "selected" {
		t.Fatalf("scope lost: %v %v", s, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "unexpected-terminal-write")); !os.IsNotExist(err) {
		t.Fatalf("unexpected terminal write: %v", err)
	}
}

func TestHookSizeLimit(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	isolated(t)
	const id = "11111111-1111-7111-8111-111110000000"
	const event = `{"hook_event_name":"Stop","session_id":"` + id + `"}`
	payload := strings.Repeat(" ", maxHookBytes-len(event)) + event
	if err := hook("codex", strings.NewReader(" "+payload)); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversize event: %v", err)
	}
	if got := eventForThread(id); got != "" {
		t.Fatalf("oversize event recorded %q", got)
	}
	if err := hook("codex", strings.NewReader(payload)); err != nil || eventForThread(id) != "done" {
		t.Fatalf("event at limit: %v", err)
	}
}

func TestSnapshotSizeLimit(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	dir := isolated(t)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\ncat \"$HOME/response\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	const empty = `{"panes":[]}`
	response := empty + strings.Repeat(" ", maxSnapshotBytes-len(empty))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	put(t, filepath.Join(dir, "response"), response)
	if _, err := remote(ctx, "sample"); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "response"), response+" ")
	if _, err := remote(ctx, "sample"); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversize snapshot: %v", err)
	}
}
