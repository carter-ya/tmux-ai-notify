package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rivo/uniseg"
)

func installOption(rows []installRow, key string) int {
	return slices.IndexFunc(rows, func(r installRow) bool { return r.key == key })
}

func TestInstallMenu(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	run := func(m *installMenu, available, installed []string, keys string) ([]string, string) {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		defer w.Close()
		if _, err = io.WriteString(w, keys); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		var out strings.Builder
		got, err := runPicker(ctx, int(r.Fd()), &out, available, installed, m)
		if err != nil {
			t.Fatal(err)
		}
		return got, out.String()
	}
	m := &installMenu{tab: "emoji", offerMouse: true}
	got, screen := run(m, agentNames, nil, "\ra\r")
	if !slices.Equal(got, agentNames) || !m.confirmed || m.mouse || m.desktop != "" || !strings.Contains(screen, "请先勾选") {
		t.Fatal(got, m, screen)
	}
	m = &installMenu{tab: "emoji", offerMouse: true}
	got, _ = run(m, []string{"codex"}, nil, " jj j\x1b[Cj \r")
	if !slices.Equal(got, []string{"codex"}) || m.desktop != "title" || !m.mouse || m.tab != "title" || !m.confirmed {
		t.Fatal(got, m)
	}
	m = &installMenu{tab: "color", mouse: true, offerMouse: true, desktop: "title"}
	got, screen = run(m, nil, agentNames, " jj  j \r")
	if len(got) != 0 || !m.confirmed || m.tab != "color" || m.mouse || m.desktop != "" || !strings.Contains(screen, "[x] 系统通知") {
		t.Fatal(m, screen)
	}
	m = &installMenu{tab: "auto", preview: true}
	got, screen = run(m, agentNames, agentNames[:2], " j \x03")
	if m.confirmed || len(got) != 0 || !strings.Contains(screen, "Enter 预览") {
		t.Fatal(m, screen)
	}
	m = &installMenu{tab: "emoji"}
	got, screen = run(m, nil, agentNames, "k \r")
	if !m.confirmed || len(got) != 0 || !m.sessions || !strings.Contains(screen, "[x] 会话恢复") || !strings.Contains(screen, "未检测到 tmux-resurrect") {
		t.Fatal(m, screen)
	}
	m.plugins = sessionInfo{loaded: true, auto: true}
	_, screen = run(m, nil, agentNames, "k \r")
	if m.sessions || !strings.Contains(screen, "启动时自动恢复对话") {
		t.Fatal(m, screen)
	}
}

func TestInstallMenuExamples(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	m := &installMenu{tab: "emoji", desktop: "on"}
	render := func(cursor, height int) string {
		rows := m.rows([]string{"codex"}, []bool{true})
		return m.renderSize(80, height, nil, rows, cursor, "")
	}
	if got := render(0, 24); !strings.Contains(got, "Example  ❯_ ! 1  ⠋ 2  ✓ 1  ○ 1") {
		t.Fatal(got)
	}
	if got := render(3, 24); !strings.Contains(got, "Example  🔴 !1 ⠋2 ✓1 ○1 dev01") || strings.Contains(got, "\x1b]") {
		t.Fatal(got)
	}
	m.toggle("tab", 1)
	if got := render(3, 24); !strings.Contains(got, "Example  !1 ⠋2 ✓1 ○1 dev01") || strings.Contains(got, "🔴") {
		t.Fatal(got)
	}
	m.toggle("title", 0)
	if got := render(2, 24); !strings.Contains(got, "Check payment API") {
		t.Fatal(got)
	}
	if got := render(3, 8); strings.Contains(got, "Example") || !strings.Contains(got, "Esc cancel") {
		t.Fatal(got)
	}
}

func TestNarrowEnglishTabHint(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	t.Setenv("NO_COLOR", "1")
	m := &installMenu{tab: "emoji"}
	rows := m.rows(nil, nil)
	screen := m.renderSize(30, 8, []string{"codex"}, rows, installOption(rows, "tab"), "")
	for _, want := range []string{"> [x] Tabs", "←/→ to change tab style", "Space toggle", "Enter save", "Esc cancel"} {
		if !strings.Contains(screen, want) {
			t.Errorf("30x8: missing %q in %q", want, screen)
		}
	}
	if strings.Count(screen, "\r\n") >= 8 {
		t.Errorf("30x8: too many lines in %q", screen)
	}
}

func TestSessionMenuSmallTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, lang := range []string{"en", "zh"} {
		t.Setenv("TMUX_NOTIFY_LANG", lang)
		for _, plugins := range []sessionInfo{{}, {resurrect: true}, {loaded: true}, {auto: true, loaded: true}, {conflict: true}} {
			menu := &installMenu{plugins: plugins, sessions: true, tab: "emoji"}
			rows := menu.rows(nil, nil)
			screen := menu.renderSize(30, 8, []string{"codex"}, rows, installOption(rows, "sessions"), "")
			if strings.Count(screen, "\r\n") >= 8 || !strings.Contains(screen, "> [x] "+tr("Session restore")) || !strings.Contains(screen, "Enter") {
				t.Fatal(screen)
			}
			for _, hint := range strings.Split(plugins.hint(), "\n") {
				if !strings.Contains(screen, hint) {
					t.Fatalf("clipped %q in %q", hint, screen)
				}
			}
		}
	}
}

func TestDesktopInstallLifecycle(t *testing.T) {
	home, paths := sandboxHome(t, "claude", "agy")
	if err := setup(context.Background(), []string{"install", "--agents", "claude", "--desktop", "bad"}); err == nil {
		t.Fatal("accepted invalid choice")
	}
	mustSetup(t, "install", "--agents", "claude", "--desktop", "title", "--dry-run")
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	mustSetup(t, "install", "--agents", "claude", "--desktop", "title")
	check := func(mode string) {
		t.Helper()
		if !strings.Contains(get(t, paths["snippet"]), "set-option -g @tn_notify "+mode+"\n") {
			t.Fatal(mode)
		}
	}
	check("title")
	mustSetup(t, "install", "--agents", "agy")
	mustSetup(t, "install", "--upgrade")
	check("title")
	mustSetup(t, "install", "--upgrade", "--desktop", "on")
	check("on")
	mustSetup(t, "install", "--upgrade", "--desktop", "off")
	check("off")
	mustSetup(t, "uninstall")
	if fileExists(filepath.Join(shareDir(home), "install.json")) || fileExists(paths["snippet"]) {
		t.Fatal("left desktop settings behind")
	}
}

func TestInstalledDesktopDefaults(t *testing.T) {
	ctx, call := configServer(t)
	c := tabClient{session: "$0", tty: call("display-message", "-p", "#{pane_tty}"), terminal: "WarpTerminal"}
	call("set", "-g", "@tn_notify", "title")
	if st := readTerminalState(ctx, c); !st.notify || !st.showTitle || st.notificationTerm != c.terminal {
		t.Fatal(st)
	}
	call("set", "-g", "@tmux_notify_desktop_title", "off")
	if st := readTerminalState(ctx, c); !st.notify || st.showTitle {
		t.Fatal(st)
	}
	call("set", "-g", "@tmux_notify_desktop", "off")
	if readTerminalState(ctx, c).notify {
		t.Fatal("ignored explicit override")
	}
	unload(ctx)
	if call("show", "-gqv", "@tn_notify") != "" || call("show", "-gqv", "@tmux_notify_desktop") != "off" {
		t.Fatal("uninstall disturbed manual setting")
	}
}

func TestLegacyMouseWarningFits(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	t.Setenv("NO_COLOR", "1")
	m := &installMenu{offerMouse: true, legacyMouse: true, tab: "emoji"}
	rows := m.rows(agentNames, make([]bool, len(agentNames)))
	for _, width := range []int{30, 40, 52, 55, 80} {
		for _, height := range []int{8, 16, 24} {
			for _, installed := range [][]string{nil, {"codex"}} {
				screen := m.renderSize(width, height, installed, rows, installOption(rows, "mouse"), "")
				for _, want := range []string{"> [ ] 点击状态栏打开面板", "全局鼠标影响滚轮和选区。", "默认绑定的注释无法恢复。", "Enter", "Esc"} {
					if !strings.Contains(screen, want) {
						t.Fatalf("%dx%d: missing %q: %q", width, height, want, screen)
					}
				}
				lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(screen, "\x1b[H"), "\x1b[J"), "\x1b[K\r\n")
				if len(lines) > height {
					t.Fatalf("%dx%d: too many lines (%d)", width, height, len(lines))
				}
				for _, line := range lines {
					if uniseg.StringWidth(line) >= width {
						t.Fatalf("overflows %d: %q", width, line)
					}
				}
			}
		}
	}
}
