package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestStatusPrefix(t *testing.T) {
	if uniseg.StringWidth(statusPrefix) != 2 {
		t.Fatalf("unexpected status prefix width: %q", statusPrefix)
	}
	for _, color := range []bool{false, true} {
		if got := statusSummary(Snapshot{}, 0, color); got != "❯_ 0" {
			t.Fatal(got)
		}
	}
	ms := []machine{{data: Snapshot{Panes: []Pane{{State: "idle"}}}}}
	if got := table(ms, reportStyle{terminal: true}); !strings.HasPrefix(got, "❯_ IDLE 1\n") || !strings.Contains(got, "○ IDLE") {
		t.Fatal(got)
	}
	if got := table(ms, reportStyle{}); !strings.HasPrefix(got, "AI IDLE 1\n") || strings.Contains(got, statusPrefix) {
		t.Fatal(got)
	}
}

func TestLocalReport(t *testing.T) {
	ms := []machine{{
		name: "my-host",
		data: Snapshot{Panes: []Pane{
			{Session: "项目", Window: "1.0", ID: "%1", Agent: "codex", State: "done"},
			{Session: "api", Window: "0.0", ID: "%2", Agent: "claude", State: "wait"},
		}},
		titles: map[string]string{"%1": "项目甲 · 处理报表", "%2": "项目乙 · 测试登录"},
	}}
	style := reportStyle{terminal: true, width: 80}
	got := table(ms, style)
	if strings.ContainsAny(got, "\x1b\a") || strings.Contains(got, "HOST") || strings.Contains(got, "my-host") ||
		!strings.Contains(got, "! WAIT") || !strings.Contains(got, "✓ DONE") ||
		!strings.Contains(got, "项目:1.0") || !strings.Contains(got, "项目甲 · 处理报表") ||
		!strings.Contains(got, "项目乙 · 测试登录") || strings.Index(got, "项目甲") < strings.Index(got, "项目乙") {
		t.Fatal(got)
	}
	lines := strings.Split(got, "\n")
	left1, _, _ := strings.Cut(lines[3], "项目乙")
	left2, _, _ := strings.Cut(lines[4], "项目甲")
	if uniseg.StringWidth(left1) != uniseg.StringWidth(left2) {
		t.Fatal(got)
	}
	style.color = true
	if got := table(ms, style); !strings.Contains(got, stateIcon("wait", 0, true)) || !strings.Contains(got, "项目甲") {
		t.Fatal(got)
	}
	style.color = false
	style.width = 50
	if got := table(ms, style); !strings.Contains(got, "\n  项目乙 · 测试登录") {
		t.Fatal(got)
	}
	if got := clipTitle("项e\u0301目测试", 4); got != "项e\u0301…" {
		t.Fatal(got)
	}
	plain := table(ms, reportStyle{})
	if strings.ContainsAny(plain, "\x1b✓") || strings.Contains(plain, "项目甲") || !strings.Contains(plain, "STATE     HOST              AGENT    PANE   SESSION:WINDOW.PANE") {
		t.Fatal(plain)
	}
}

func TestWatchFrame(t *testing.T) {
	got := watchFrame("short\nlast\n")
	if got != "\033[Hshort\033[K\r\nlast\033[J" {
		t.Fatalf("expected in-place repaint and trailing cleanup, got %q", got)
	}
}

func TestReportTitleScope(t *testing.T) {
	dir := isolated(t)
	t.Setenv("PATH", dir)
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("TMUX_NOTIFY_SOCKET", "")
	const id = "11111111-1111-7111-8111-111111111111"
	const fakeTmux = `#!/bin/sh
case "$*" in
    *window_name*) printf '%%0\t窗口\tThinking | ` + id + `\tproject\n' ; echo queried >> "$HOME/reads" ;;
    *) printf '%%0\t0\tcodex\t\t1.0\tdev\tThinking\n' ;;
esac
`
	const fakeSSH = `#!/bin/sh
echo '{"panes":[{"session":"shared","window":"2.0","pane":"%0","agent":"claude","state":"wait","title":"spoofed"}]}'
`
	for file, body := range map[string]string{
		"tmux": fakeTmux, "ssh": fakeSSH,
		"session_index.jsonl": `{"id":"` + id + `","thread_name":"修复登录\u001b\u0007"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	plain := collect(ctx, 0, "local", nil)
	if _, err := os.Stat(filepath.Join(dir, "reads")); !os.IsNotExist(err) || plain.titles != nil {
		t.Fatal("redirected output queried local titles")
	}
	var ms []machine
	monitor(ctx, []string{"local", "remote"}, 0, monitorOptions{titles: &codexTitles{}}, func(result []machine, _ string) { ms = result })
	got := table(ms, reportStyle{terminal: true, width: 100})
	if !strings.Contains(got, "HOST") || !strings.Contains(got, "remote") || !strings.Contains(got, "shared:2.0") ||
		strings.Count(got, "窗口 · 修复登录??") != 1 || strings.Contains(got, "spoofed") || strings.ContainsAny(got, "\x1b\a") || strings.Contains(got, id) {
		t.Fatal(got)
	}
	reads, err := os.ReadFile(filepath.Join(dir, "reads"))
	if err != nil || string(reads) != "queried\n" {
		t.Fatalf("unexpected title reads %q %v", reads, err)
	}
	raw, err := json.Marshal(ms[0].data)
	if err != nil || strings.Contains(string(raw), "修复登录") || strings.Contains(string(raw), "窗口") {
		t.Fatal(string(raw), err)
	}
}
