package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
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
	// Run the same inputs through the standalone installer and the CLI,
	// independent of the host's OS, locale files and saved preferences.
	for _, tc := range []struct {
		name, override, saved, apple, languages, all, messages, lang, want string
		files                                                              map[string]string
	}{
		{name: "empty", want: "en"},
		{name: "lang", lang: "zh_CN.UTF-8", want: "zh"},
		{name: "auto", override: "auto", saved: "en", messages: "zh-Hans", lang: "fr_FR", want: "zh"},
		{name: "C", all: "C", messages: "zh_CN", lang: "zh_CN", want: "en"},
		{name: "POSIX", all: "POSIX", lang: "zh", want: "en"},
		{name: "override", override: "zh", saved: "en", all: "en_US", want: "zh"},
		{name: "override english", override: "en", apple: "(zh-Hans)", want: "en"},
		{name: "override region", override: "ZH-TW", all: "en", want: "zh"},
		{name: "invalid", override: "zhang", lang: "zh", want: "en"},
		{name: "unsupported", override: "de", lang: "zh", want: "en"},
		{name: "mac", apple: "(\n    \"zh-Hans-CN\",\n    \"en-US\"\n)", all: "en_US.UTF-8", want: "zh"},
		{name: "mac first only", apple: "(\n    en,\n    \"zh-Hans\"\n)", lang: "zh_CN", want: "en"},
		{name: "mac fallback", apple: "()", lang: "zh_CN", want: "zh"},
		{name: "saved mac", saved: "en", apple: "(zh-Hans)", want: "en"},
		{name: "saved linux", saved: "zh", languages: "en:zh", want: "zh"},
		{name: "bad pref", saved: "xx", lang: "zh", want: "zh"},
		{name: "extra lines", saved: "en\nextra", lang: "zh", want: "zh"},
		{name: "language list", languages: "zh_CN:zh:en", all: "en_US", want: "zh"},
		{name: "first only", languages: "en:zh", lang: "zh", want: "en"},
		{name: "session", lang: "en_US.UTF-8", files: map[string]string{"locale.conf": "LANG=zh_CN"}, want: "en"},
		{name: "Debian 13 and Ubuntu 24", files: map[string]string{"locale.conf": "# LANG=en\nLANG=\"zh_CN.UTF-8\" # comment", "default/locale": "LANG=en"}, want: "zh"},
		{name: "Debian 12 and Ubuntu 22", files: map[string]string{"locale.conf": "LC_TIME=en", "default/locale": "LANG=en\nLANGUAGE='zh:en'"}, want: "zh"},
		{name: "Fedora RHEL Arch", files: map[string]string{"locale.conf": "LANG=en\nLC_MESSAGES=zh_CN.utf8"}, want: "zh"},
		{name: "legacy Red Hat", files: map[string]string{"sysconfig/i18n": "LANG=\"zh_CN.UTF-8\"\nSUPPORTED=\"en_US:en\""}, want: "zh"},
		{name: "openSUSE", files: map[string]string{"sysconfig/language": "RC_LANG=\"en_US\"\nRC_LC_MESSAGES=\"zh_CN\"", "locale.conf": "LANG=en"}, want: "zh"},
		{name: "SUSE empty overrides", files: map[string]string{"sysconfig/language": "RC_LANG=\"\"\nRC_LC_ALL=''", "locale.conf": "LANG=zh"}, want: "zh"},
		{name: "SUSE LC_ALL", files: map[string]string{"sysconfig/language": "RC_LANG=zh\nRC_LC_ALL=C"}, want: "en"},
		{name: "Gentoo", files: map[string]string{"env.d/02locale": "LANG=\"zh_CN.UTF-8\""}, want: "zh"},
		{name: "environment fallback", files: map[string]string{"environment": "OTHER=de_DE\n export  LANG = 'zh_CN.UTF-8' # user setting"}, want: "zh"},
		{name: "Alpine session", lang: "zh_CN.UTF-8", files: map[string]string{"environment": "LANG=C.UTF-8"}, want: "zh"},
		{name: "precedence", files: map[string]string{"locale.conf": "LC_MESSAGES=en\nLANG=zh", "default/locale": "LANG=zh"}, want: "en"},
		{name: "no shell evaluation", files: map[string]string{"locale.conf": "touch injected\nLANG=$(touch injected)", "default/locale": "LANG=zh"}, want: "zh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := isolated(t)
			if tc.saved != "" {
				put(t, filepath.Join(shareDir(home), "language"), tc.saved+"\n")
			}
			etc := filepath.Join(home, "etc")
			for name, content := range tc.files {
				put(t, filepath.Join(etc, name), content)
			}
			t.Setenv("TMUX_NOTIFY_LANG", tc.override)
			t.Setenv("LANGUAGE", tc.languages)
			t.Setenv("LC_ALL", tc.all)
			t.Setenv("LC_MESSAGES", tc.messages)
			t.Setenv("LANG", tc.lang)
			platform := "linux"
			if tc.apple != "" {
				platform = "darwin"
			}
			detect := func() string {
				return detectLanguage(platform, func() string { return firstAppleLanguage(tc.apple) }, etc)
			}
			if got := resolveLanguage(tc.override, readSavedLanguage, detect); got != tc.want {
				t.Errorf("CLI got %q, want %q", got, tc.want)
			}
			t.Setenv("APPLE_LANGUAGES", tc.apple)
			script := strings.NewReplacer("uname -s", "echo "+map[string]string{"linux": "Linux", "darwin": "Darwin"}[platform],
				"/usr/bin/defaults read -g AppleLanguages", `printf '%s\n' "$APPLE_LANGUAGES"`,
				"/etc/", `"$HOME"/etc/`).Replace(get(t, "pages/install.sh"))
			shells := []string{"/bin/sh"}
			if dash, err := exec.LookPath("dash"); err == nil && !samePath(dash, "/bin/sh") {
				shells = append(shells, dash)
			}
			for _, shell := range shells {
				cmd := exec.Command(shell, "-c", script, "sh", "--help")
				cmd.Dir = home
				out, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(out), map[string]string{"zh": "勾选", "en": "choose agents"}[tc.want]) {
					t.Errorf("installer %s: %v %s", shell, err, out)
				}
			}
			if _, err := os.Stat(filepath.Join(home, "injected")); !os.IsNotExist(err) {
				t.Fatal("executed locale file")
			}
		})
	}
}

func TestStandaloneLocaleBlocks(t *testing.T) {
	script := get(t, "pages/install.sh")
	block := script[strings.Index(script, "detect_locale()"):strings.Index(script, "msg()")]
	for _, name := range []string{"install.sh", "uninstall.sh"} {
		if !strings.Contains(get(t, name), strings.TrimSpace(block)) {
			t.Errorf("%s locale logic differs", name)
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
