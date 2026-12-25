package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestPaneMenuSelection(t *testing.T) {
	m := paneMenu{titles: map[string]string{"%2": "项目甲 · 处理报表"}}
	m.refresh(Snapshot{Panes: []Pane{
		{ID: "%1", State: "idle", Agent: "codex"},
		{ID: "%2", State: "wait", Agent: "agy"},
		{ID: "%3", State: "run", Agent: "codex"},
	}})
	text := m.render(80, 5)
	if !strings.Contains(text, "项目甲 · 处理报表") || strings.Contains(text, "HOST") || m.selectKey("\r") != "%2" {
		t.Fatal(text)
	}
	m.selectKey("\x1b[B")
	if m.selectKey("\r") != "%3" {
		t.Fatal("wrong pane on down")
	}
	m.selectKey("\x1bOB")
	m.render(80, 5)
	if m.selectKey("\x1b[<0;20;3M") != "%3" || m.selectKey("\x1b[<0;20;4M") != "%1" {
		t.Fatal("mouse did not account for scrolling")
	}
	for _, key := range []string{"\x1b[<0;7;2M", "\x1b[<0;7;4m", "\x1b[<0;7;5M", "\x1b[<2;7;4M"} {
		if m.selectKey(key) != "" {
			t.Fatalf("unexpected jump on %q", key)
		}
	}
	m.refresh(Snapshot{Panes: []Pane{{ID: "%1", State: "wait"}, {ID: "%2", State: "run"}}})
	m.render(80, 5)
	if m.selectKey("\r") != "%1" {
		t.Fatal("lost selected pane after reorder")
	}
	m.selectKey("\x1b[A")
	if m.selectKey("\r") != "%2" {
		t.Fatal("wrong pane on up")
	}
	m.refresh(Snapshot{})
	m.render(80, 5)
	if m.selectKey("\r") != "" {
		t.Fatal("selected absent pane")
	}
}

func TestPaneMenuReadShortcut(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	m := paneMenu{}
	for _, state := range states {
		m.rows = append(m.rows, Pane{ID: "%1", State: state})
	}
	text := m.render(80, 8)
	header, _, _ := strings.Cut(text, "\033[2;1H")
	header = strings.TrimPrefix(header, "\033[H\033[2J")
	if !strings.Contains(clipTitle(header, 32), "r 标记已读 (仅 DONE)  ? 帮助") || !strings.Contains(header, "R 改名") {
		t.Fatal(header)
	}
	if !strings.Contains(text, "\033[8;1H1/6  %1  |  ❯_ WAIT 1") {
		t.Fatal(text)
	}
	m.editing = true
	if strings.Contains(m.render(80, 8), "r 标记已读") {
		t.Fatal("advertised a shortcut while typing a window name")
	}
}

func TestPaneMenuHelp(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	m := paneMenu{rows: []Pane{{State: "run"}, {State: "done"}}, cursor: 1}
	for _, back := range []string{"?", "\x1b"} {
		if m.helpKey("r") || !m.helpKey("?") {
			t.Fatal("unexpected list key handling")
		}
		text := m.render(80, 20)
		for _, hint := range []string{"返回列表", "标记已读", "修改窗口名", "Ctrl+U", "跳转到窗格"} {
			if !strings.Contains(text, hint) {
				t.Fatal(text)
			}
		}
		if m.animate() != "" || m.helpKey("q") || m.helpKey("\x03") {
			t.Fatal("help allowed spinner updates or blocked closing the popup")
		}
		for _, key := range []string{"r", "R", "\r", "\x1b[<0;1;3M", "\x1b[B"} {
			if !m.helpKey(key) {
				t.Fatalf("key %q reached the list", key)
			}
		}
		if text := m.render(80, 4); !strings.Contains(text, "↑/↓ 滚动") || strings.Contains(text, "标记已读") {
			t.Fatal(text)
		}
		if !m.helpKey(back) || m.help || m.cursor != 1 || !strings.Contains(m.render(80, 8), "STATE") {
			t.Fatal("did not return to the selected row")
		}
	}
	m.refresh(Snapshot{})
	if !strings.Contains(m.render(80, 8), "? 帮助") || !m.helpKey("?") || !strings.Contains(m.render(80, 8), "快捷键") {
		t.Fatal("help unavailable on an empty list")
	}
}

func TestPaneTitle(t *testing.T) {
	for _, tc := range []struct{ window, title, project, want string }{
		{"清算", "Thinking | 11111111-1111-7111-8111-11111...", "ledger", "清算 · ledger"},
		{"codex", "Ready", "billing", "billing"},
		{"日报", "日报", "日报", "日报"},
		{"优化", "测试\x1b\a", "site", "优化 · 测试??"},
	} {
		if got := (&codexTitles{}).paneTitle("codex", tc.window, tc.title, tc.project); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// Alpine also ships snapshots with version strings such as "next-3.4".
const tmuxWithControlRanges = "#{>=:#{s/^next-//:version},3.7}"

func TestPopupBindingLifecycle(t *testing.T) {
	ctx, call := configServer(t)
	if width := call("display-message", "-p", "#{w:#{l:"+statusPrefix+"}}"); width != "" && width != "2" {
		t.Fatalf("tmux status prefix width: %s", width)
	}
	initial := call("list-keys", "-T", "root")
	right := call("show-options", "-gv", "status-right")
	call("set-option", "-g", "mouse", "on")
	if call("display-message", "-p", tmuxWithControlRanges) != "1" {
		call("set-option", "-g", "@tmux_notify_legacy_mouse", "on")
	}
	call("source-file", "examples/tmux.conf")
	call("source-file", "examples/tmux.conf")
	if !strings.Contains(currentBinding(ctx), "tmux-ai-notify choose") {
		t.Fatal("missing interactive picker")
	}
	if call("display-message", "-p", "#{>=:#{version},3.4}") == "1" {
		if got := call("show-options", "-gv", "status-right"); strings.Count(got, "#[range=") != 2 {
			t.Fatal(got)
		}
		if got := call("show-options", "-gqv", "@tn_mouse"); !strings.Contains(got, "tmux-ai-notify choose") {
			t.Fatal(got)
		}
	}
	unload(ctx)
	if call("list-keys", "-T", "root") != initial || call("show-options", "-gv", "status-right") != right || call("show-options", "-gv", "mouse") != "on" {
		t.Fatal("did not restore mouse bindings and summary")
	}
}

func TestPopupLeavesPaneControlIntact(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithControlRanges) != "1" {
		t.Skip("requires control ranges")
	}
	// Simulate the pane control introduced in tmux 3.8 on earlier servers too.
	call("bind-key", "-n", "MouseDown1Control7", "display-message", "pane-control")
	call("source-file", "examples/tmux.conf")
	if !strings.Contains(call("show-options", "-gv", "status-right"), "#[range=control|6]") {
		t.Fatal("pane control prevented summary clicks")
	}
	// Detached tmux 3.7 may suppress a single-key listing.
	if !strings.Contains(call("list-keys", "-T", "root"), "display-message pane-control") {
		t.Fatal("replaced the pane control")
	}
	unload(ctx)
	if !strings.Contains(call("list-keys", "-T", "root"), "display-message pane-control") {
		t.Fatal("removed the pane control")
	}
}

func TestPopupRespectsCustomMouseBindings(t *testing.T) {
	ctx, call := configServer(t)
	key := "MouseDown1Status"
	if call("display-message", "-p", tmuxWithControlRanges) == "1" {
		key = "MouseDown1Control6"
	} else {
		call("set-option", "-g", "@tmux_notify_legacy_mouse", "on")
	}
	call("bind-key", "-n", key, "display-message", "private")
	before := call("list-keys", "-T", "root")
	call("source-file", "examples/tmux.conf")
	if call("list-keys", "-T", "root") != before || call("show-options", "-gqv", "@tn_mouse") != "" {
		t.Fatal("overwrote custom click")
	}
	unload(ctx)
	if call("list-keys", "-T", "root") != before {
		t.Fatal("deleted custom click")
	}
}

func TestCodexPaneTitles(t *testing.T) {
	ctx, call := configServer(t)
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	path := filepath.Join(dir, "session_index.jsonl")
	const id = "11111111-1111-7111-8111-111111111111"
	const prefix = "11111111-1111-7111-8111-11111"
	record := func(id, name string) string {
		return `{"id":"` + id + `","thread_name":"` + name + `"}` + "\n"
	}
	save := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	call("rename-window", "-t", "%0", "清算")
	call("select-pane", "-t", "%0", "-T", "Thinking | "+prefix+"…")
	var c codexTitles
	title := func() string {
		return c.paneTitles(ctx, []Pane{{ID: "%0", Agent: "codex"}})["%0"]
	}
	save("invalid\n" + record(id, "初稿") + record(id, "结算状态"))
	if got := title(); got != "清算 · 结算状态" {
		t.Fatal(got)
	}
	save(record(id, "结算单复核"))
	if got := title(); got != "清算 · 结算单复核" {
		t.Fatal(got)
	}
	save(record(id, "复核") + record(prefix+"0000000", "其他任务"))
	if got := title(); strings.Contains(got, "复核") || strings.Contains(got, "其他任务") {
		t.Fatal("ambiguous prefix matched", got)
	}
	call("select-pane", "-t", "%0", "-T", "Thinking | "+id)
	if got := title(); got != "清算 · 复核" {
		t.Fatal(got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := title(); strings.Contains(got, "复核") {
		t.Fatal("stale title", got)
	}
}

func TestPopupRenameWidth(t *testing.T) {
	m := paneMenu{rows: []Pane{{ID: "%1", State: "idle"}}, editing: true}
	for _, tc := range []struct {
		lang  string
		width int
		input string
		want  string
	}{
		{"en", 43, "billing-api", "New window name > billing-api▏"},
		{"zh", 43, "核对订单", "新窗口名 > 核对订单▏"},
		{"en", 43, strings.Repeat("a", 42), strings.Repeat("a", 42) + "▏"},
		{"en", 43, strings.Repeat("x", 60) + "订单", "…" + strings.Repeat("x", 37) + "订单▏"},
		{"zh", 43, strings.Repeat("核对订单", 40), "…" + strings.Repeat("核对订单", 5) + "▏"},
		{"zh", 8, "项目订单e\u0301", "…订单e\u0301▏"},
		{"en", 3, "ab单", "单▏"},
		{"en", 1, "abc", "▏"},
	} {
		t.Setenv("TMUX_NOTIFY_LANG", tc.lang)
		m.input = tc.input
		header, line, ok := strings.Cut(m.render(tc.width, 8), "\033[8;1H")
		if !ok || line != tc.want || uniseg.StringWidth(line) > tc.width || m.input != tc.input {
			t.Fatalf("%s width %d: got %q, input %q", tc.lang, tc.width, line, m.input)
		}
		if tc.width == 43 && (!strings.Contains(header, "Enter") || !strings.Contains(header, "Esc")) {
			t.Fatal(header)
		}
		if !strings.HasSuffix(m.render(tc.width, 3), tc.want) {
			t.Fatal("lost rename input after shrinking popup height")
		}
	}
}

func TestPopupRename(t *testing.T) {
	ctx, call := configServer(t)
	call("new-window", "-d", "-n", "其他", "exec sleep 30")
	call("select-pane", "-t", "%1", "-T", "Thinking")
	m := paneMenu{rows: []Pane{{ID: "%1"}}, editing: true}
	for _, b := range []byte("-订单q?错\x7f#{pane_id};\r") {
		m.editKey(ctx, string([]byte{b}))
	}
	get := func() string { return call("display-message", "-t", "%1", "-p", "#{window_name} #{pane_title}") }
	if got := get(); got != "-订单q?#{pane_id}; Thinking" || m.editing {
		t.Fatal(got, m.notice)
	}
	m.editing, m.input = true, "不要保存"
	m.editKey(ctx, "\x1b")
	if m.editing || get() != "-订单q?#{pane_id}; Thinking" {
		t.Fatal("cancel failed")
	}
	long := strings.Repeat("核对订单", 8)
	m.editing, m.input = true, long
	m.render(43, 8)
	m.editKey(ctx, "\r")
	if got := get(); got != long+" Thinking" {
		t.Fatalf("saved a truncated name: %q", got)
	}
}

func loadLegacyWatch(t *testing.T, call func(...string) string) {
	t.Helper()
	call("bind-key", "N", "display-popup", "-E", "-w", "90%", "-h", "80%", `"$HOME/.local/bin/tmux-ai-notify" watch`)
	for _, line := range strings.Split(call("list-keys"), "\n") {
		if bindingPrefix.MatchString(line) {
			call("set-option", "-g", "@tn_binding", line)
			return
		}
	}
	t.Fatal("could not save the original watch binding")
}

func TestPopupUpgradeFromWatch(t *testing.T) {
	ctx, call := configServer(t)
	loadLegacyWatch(t, call)
	call("bind-key", "-T", "long-table-name-that-changes-column-widths", "x", "display-message", "hi")
	call("source-file", "examples/tmux.conf")
	call("source-file", "examples/tmux.conf")
	if !strings.Contains(currentBinding(ctx), "tmux-ai-notify choose") {
		t.Fatal(currentBinding(ctx))
	}
	unload(ctx)
	if got := currentBinding(ctx); got != "" {
		t.Fatal(got)
	}
}

func TestPopupUpgradeKeepsUserWatch(t *testing.T) {
	for _, edit := range []string{"note", "newline note", "command as note", "repeat", "arguments"} {
		t.Run(edit, func(t *testing.T) {
			ctx, call := configServer(t)
			loadLegacyWatch(t, call)
			switch edit {
			case "note":
				call("bind-key", "-T", "prefix", "-N", "display-popup private tmux-ai-notify watch", "N")
			case "newline note":
				call("bind-key", "-T", "prefix", "-N", "\nmy note", "N")
			case "command as note":
				call("bind-key", "-T", "prefix", "-N", currentBinding(ctx), "N")
			case "repeat":
				call("bind-key", "-r", "N", "display-popup", "-E", "-w", "90%", "-h", "80%", `"$HOME/.local/bin/tmux-ai-notify" watch`)
			case "arguments":
				call("bind-key", "N", "display-popup", "-E", "-w", "90%", "-h", "80%", `"$HOME/.local/bin/tmux-ai-notify"  watch`)
			}
			keys := call("list-keys", "-T", "prefix")
			notes := call("list-keys", "-Na", "-T", "prefix")
			call("source-file", "examples/tmux.conf")
			unload(ctx)
			if call("list-keys", "-T", "prefix") != keys || call("list-keys", "-Na", "-T", "prefix") != notes {
				t.Fatal("changed user-edited watch binding")
			}
		})
	}
}

func TestPopupKeepsMultilineMouseNote(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithControlRanges) != "1" {
		t.Skip("requires a dedicated control range")
	}
	call("source-file", "examples/tmux.conf")
	call("bind-key", "-n", "-N", "\nmy click", "MouseDown1Control6")
	before := call("list-keys", "-T", "root")
	unload(ctx)
	if call("list-keys", "-T", "root") != before {
		t.Fatal("deleted a mouse binding with a multiline note")
	}
}

func TestPopupKeepsLegacyMouseNote(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", tmuxWithControlRanges) == "1" {
		t.Skip("server uses a dedicated control range")
	}
	call("set-option", "-g", "mouse", "on")
	call("bind-key", "-n", "-N", "my window click", "MouseDown1Status")
	before := call("list-keys", "-T", "root")
	for i := 0; i < 2; i++ {
		call("source-file", "examples/tmux.conf")
		if call("list-keys", "-T", "root") != before || call("show-options", "-gqv", "@tn_mouse") != "" {
			t.Fatal("rebound a standard mouse command whose note cannot be checked")
		}
		if !strings.Contains(currentBinding(ctx), "tmux-ai-notify choose") {
			t.Fatal("keyboard popup unavailable")
		}
	}
	unload(ctx)
	if call("list-keys", "-T", "root") != before {
		t.Fatal("modified legacy mouse binding during unload")
	}
}

func TestPopupUnloadKeepsUnverifiableMouseBinding(t *testing.T) {
	ctx, call := configServer(t)
	if call("display-message", "-p", "#{>=:#{version},3.4}") != "1" ||
		call("display-message", "-p", tmuxWithControlRanges) == "1" {
		t.Skip("only applies to legacy named mouse ranges")
	}
	call("set-option", "-g", "@tmux_notify_legacy_mouse", "on")
	call("source-file", "examples/tmux.conf")
	if call("show-options", "-gqv", "@tn_mouse_prev") == "" {
		t.Fatal("no legacy binding recorded")
	}
	// Simulate a matching command from an older install with no opt-in.
	call("set-option", "-gu", "@tmux_notify_legacy_mouse")
	call("bind-key", "-n", "-N", "my window click", "MouseDown1Status")
	before := call("list-keys", "-T", "root")
	unload(ctx)
	if call("list-keys", "-T", "root") != before {
		t.Fatal("replaced an unverifiable binding during unload")
	}
}

func TestStateIcons(t *testing.T) {
	s := Snapshot{Panes: []Pane{
		{State: "unknown"}, {State: "done"}, {State: "run"}, {State: "error"},
		{State: "wait"}, {State: "idle"}, {State: "run"},
	}}
	if got := statusSummary(s, 0, false); got != "❯_ ! 1  ✗ 1  ⠋ 2  ✓ 1  ○ 1  ? 1" {
		t.Fatal(got)
	}
	styled := statusSummary(s, 1, true)
	if !strings.HasPrefix(styled, "❯_ ") || !strings.Contains(styled, "⠙ 2") || strings.Count(styled, "#[push-default]") != 6 ||
		strings.Count(styled, "#[pop-default]") != 6 || strings.Contains(styled, "\033") {
		t.Fatal(styled)
	}
	if got := summary([]machine{{data: s}}); got != "AI WAIT 1  ERROR 1  RUN 2  DONE 1  IDLE 1  ? 1" {
		t.Fatal(got)
	}
	m := paneMenu{color: true}
	m.refresh(s)
	output := m.render(80, len(s.Panes)+3)
	for _, state := range states {
		if !strings.Contains(output, stateIcon(state, 0, true)) {
			t.Fatalf("missing mark for %s: %q", state, output)
		}
	}
	m.color = false
	m.render(80, 6)
	if got := m.animate(); got != "\033[5;3H⠙" {
		t.Fatalf("only one RUN row should be visible: %q", got)
	}
	m.cursor = 4
	m.render(80, 6)
	if got := m.animate(); got != "\033[3;3H⠹\033[4;3H⠹" {
		t.Fatalf("wrong running rows after scrolling: %q", got)
	}
	m.refresh(Snapshot{})
	for _, height := range []int{2, 6} {
		m.render(80, height)
		if got := m.animate(); got != "" {
			t.Fatal(got)
		}
	}
}
