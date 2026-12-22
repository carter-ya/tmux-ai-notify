package main

import (
	"strings"
	"testing"
)

func TestUnknownStatusGuidance(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	var snap Snapshot
	for i := 0; i < 7; i++ {
		snap.Panes = append(snap.Panes, Pane{Agent: "codex", State: "unknown"})
	}
	ms := []machine{{name: "local", data: snap}}
	if got := summary(ms); got != "AI ? 7" {
		t.Fatal(got)
	}
	report := table(ms, reportStyle{})
	if !strings.Contains(report, "UNKNOWN") || strings.Count(report, "/hooks") != 1 || strings.Contains(report, "Antigravity") {
		t.Fatal(report)
	}
	snap.Panes[0] = Pane{Agent: "agy", State: "unknown"}
	snap.Panes[1].State = "wait"
	if got := summary(ms); got != "AI WAIT 1  ? 6" {
		t.Fatal(got)
	}
	if got := table(ms, reportStyle{terminal: true, color: true}); !strings.Contains(got, "通知钩子") || !strings.Contains(got, "/hooks") {
		t.Fatal(got)
	}
	var out strings.Builder
	printExistingPanes(&out, snap)
	if !strings.Contains(out.String(), "7 个 AI 窗格，其中 6 个") || !strings.Contains(out.String(), "无需重启 tmux") {
		t.Fatal(out.String())
	}
	for i := range snap.Panes {
		snap.Panes[i].State = "idle"
	}
	out.Reset()
	printExistingPanes(&out, snap)
	if out.Len() != 0 || strings.Contains(table(ms, reportStyle{}), "UNKNOWN") || summary(ms) != "AI IDLE 7" {
		t.Fatal("unexpected guidance for known states")
	}
}
