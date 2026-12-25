package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestLanguage(t *testing.T) {
	for _, tc := range []struct{ override, all, messages, lang, want string }{
		{"", "", "", "", "en"},
		{"", "", "", "zh_CN.UTF-8", "zh"},
		{"auto", "", "zh-Hans", "fr_FR", "zh"},
		{"", "C", "zh_CN", "zh_CN", "en"},
		{"", "POSIX", "", "zh", "en"},
		{"zh", "en_US", "", "", "zh"},
		{"en", "zh_CN", "", "", "en"},
		{"ZH-TW", "en", "", "", "zh"},
		{"zhang", "", "", "zh", "en"},
		{"de", "", "", "zh", "en"},
	} {
		t.Setenv("TMUX_NOTIFY_LANG", tc.override)
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANG", tc.lang)
		if got := language(); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
		out, err := exec.Command("sh", "pages/install.sh", "--help").Output()
		if err != nil || !strings.Contains(string(out), map[string]string{"zh": "勾选", "en": "choose agents"}[tc.want]) {
			t.Errorf("installer %+v: %v %s", tc, err, out)
		}
	}
}

// English edits change the lookup key. Catch stale or missing translations
// and mismatched formatting verbs before they reach a terminal.
func TestMessageCatalog(t *testing.T) {
	keys := append([]string{usage}, paneHelp...)
	for _, label := range desktopLabels {
		keys = append(keys, label.text)
	}
	for _, label := range tabLabels {
		keys = append(keys, label)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok || fn.Name != "tr" && fn.Name != "errorf" {
				return true
			}
			if literal, ok := call.Args[0].(*ast.BasicLit); ok {
				key, _ := strconv.Unquote(literal.Value)
				keys = append(keys, key)
			}
			return true
		})
	}
	verbs := regexp.MustCompile("%.")
	for _, key := range keys {
		if chinese[key] == "" || !slices.Equal(verbs.FindAllString(key, -1), verbs.FindAllString(chinese[key], -1)) {
			t.Errorf("missing or invalid translation for %q", key)
		}
	}
	for key := range chinese {
		if !slices.Contains(keys, key) {
			t.Errorf("unused translation for %q", key)
		}
	}
}

func TestEnglishUI(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	t.Setenv("NO_COLOR", "1")
	menu := &installMenu{tab: "emoji", offerMouse: true, legacyMouse: true, preview: true}
	rows := menu.rows(nil, nil)
	for _, width := range []int{30, 52, 80} {
		titleScreen := menu.renderSize(width, 8, []string{"codex"}, rows, 1, "")
		if !strings.Contains(titleScreen, "Lock screen may show titles") || !strings.Contains(titleScreen, "Also enables notifications.") {
			t.Errorf("missing title warning: %q", titleScreen)
		}
		screen := menu.renderSize(width, 8, []string{"codex"}, rows, installOption(rows, "mouse"), "")
		for _, want := range []string{"Click status for panel", "notes cannot be restored.", "Enter preview", "Esc cancel"} {
			if !strings.Contains(screen, want) {
				t.Errorf("missing %q in %q", want, screen)
			}
		}
		lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(screen, "\033[H"), "\033[J"), "\033[K\r\n")
		if len(lines) > 8 {
			t.Errorf("too many lines: %q", screen)
		}
		for _, line := range lines {
			if uniseg.StringWidth(line) >= width {
				t.Errorf("overflow at %d: %q", width, line)
			}
		}
	}
	p := Pane{Session: "项目", Window: "2.0", ID: "%2", State: "done", Agent: "codex"}
	m := paneMenu{rows: []Pane{p}}
	if !strings.Contains(m.render(80, 8), "? help") || !m.helpKey("?") || !strings.Contains(m.render(80, 20), "Rename window") {
		t.Fatal("missing English popup help")
	}
	a := desktopAlert{pane: p, count: 2}
	if got := a.sequence(context.Background(), "host", "warp", false, false); !strings.Contains(got, "Task complete (2 total);🖥 host › 项目:2.0") {
		t.Fatal(got)
	}
	var output strings.Builder
	setupStream(&output).installResult(manifest{Agents: []string{"codex", "agy"}, Tab: "emoji"}, []string{"codex"}, "", false, true, mouseVersion("3.7"))
	if !strings.Contains(output.String(), "Restart Codex CLI in tmux.") || strings.Contains(output.String(), "%!") || regexp.MustCompile(`\p{Han}`).MatchString(output.String()) {
		t.Fatal(output.String())
	}
}
