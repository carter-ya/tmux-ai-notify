package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPickerKeys(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	for _, tc := range []struct {
		name, keys      string
		installed, want []string
	}{
		{"arrows", " \x1b[B\x1b[B \r", nil, []string{"codex", "agy"}},
		{"wrap", "\x1bOA \x1bOB \n", nil, []string{"codex", "agy"}},
		{"all", "a\r", nil, agentNames},
		{"clear", "aA\r", nil, nil},
		{"toggle", "  \r", nil, nil},
		{"cancel", "a\x1b", nil, nil},
		{"interrupt", " \x03", nil, nil},
		{"empty", "\r", nil, nil},
		{"resume after name", "claude\r\x1b[B \r", nil, []string{"claude"}},
		{"undo accidental select all", "agy\r\x1b[B \r", nil, []string{"claude"}},
		{"undo Ctrl+A before invalid text", "\x01gy\r\x1b[B \r", nil, []string{"claude"}},
		{"undo typed all", "all\r\x1b[B \r", nil, []string{"claude"}},
		{"undo typed ALL with selection", " ALL\n\x1b[B \r", nil, []string{"codex", "claude"}},
		{"multiline", "claude\r\rtest\r\nA\r\x03", nil, nil},
		{"bracketed paste", " " + pasteStart + "a\r\n\x03\x1b[B agy\r" + pasteEnd + "\r\x1b[B \r", nil, []string{"codex", "claude"}},
		{"interrupt unfinished paste", pasteStart + "text\x03", nil, nil},
		{"escape unfinished sequence", "\x1b[\x1b", nil, nil},
		{"only new", "a\r", []string{"codex"}, []string{"claude", "agy"}},
		{"update", " \r", agentNames, []string{"codex"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			defer w.Close()
			if _, err := io.WriteString(w, tc.keys); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			var out strings.Builder
			got, err := runPicker(ctx, int(r.Fd()), &out, agentNames, tc.installed, nil)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, %v, want %v", got, err, tc.want)
			}
			w.Close()
			if tail, err := io.ReadAll(r); err != nil || len(tail) != 0 {
				t.Fatalf("leftover input %q, %v", tail, err)
			}
			if tc.name == "only new" && (!strings.Contains(out.String(), "已接入并保留  Codex CLI") || strings.Contains(out.String(), "] Codex CLI") || !strings.Contains(out.String(), "[x] Claude Code")) {
				t.Fatal(out.String())
			}
		})
	}
}

func TestPickerCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pickerKey(ctx, -1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestPopupRenameSpecialKeys(t *testing.T) {
	ctx, call := configServer(t)
	for _, tc := range []struct{ name, keys, want string }{
		{"delete", "ABC\x1b[3~DEF", "ABCDEF"},
		{"navigation", "甲\x1b[5~\x1b[6~\x1b[1;5D\x1b[H乙", "甲乙"},
		{"function keys", "a\x1bOP\x1bO1;2Q\x1b[15~\x1b[[Ab", "ab"},
		{"extended keys", "c\x1b[97;5:1u\x1b[27;5;13~d", "cd"},
		{"mouse and paste", "e\x1b[<0;3;10M" + pasteStart + "abc\r\n" + pasteEnd + "f", "ef"},
		{"long CSI", "g\x1b[" + strings.Repeat("1;", 40) + "5~h", "gh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			_, err = io.WriteString(w, tc.keys+"\r")
			w.Close()
			if err != nil {
				t.Fatal(err)
			}
			m := paneMenu{rows: []Pane{{ID: "%0"}}, editing: true}
			for m.editing {
				key, err := pickerKey(ctx, int(r.Fd()))
				if err != nil {
					t.Fatal(err)
				}
				m.editKey(ctx, key)
			}
			if got := call("display-message", "-t", "%0", "-p", "#{window_name}"); got != tc.want {
				t.Fatalf("got %q, want %q (%s)", got, tc.want, m.notice)
			}
		})
	}
}

func TestIncrementalInstallAfterCLIAppears(t *testing.T) {
	home, p := sandboxHome(t, "codex")
	put(t, p["claude"], `{"theme":"dark"}`)
	mustSetup(t, "install", "--agents", "all", "--tab", "dot")
	if get(t, p["agents"]) != "codex\n" || get(t, p["claude"]) != `{"theme":"dark"}` || fileExists(p["agy"]) {
		t.Fatal("changed uninstalled agent")
	}
	put(t, p["title"], "[tui]\nterminal_title=['project']\n")
	original := map[string]string{}
	for _, k := range []string{"title", "codex", "snippet", "tmux"} {
		original[k] = get(t, p[k])
	}
	for _, name := range []string{"claude", "agy"} {
		if err := os.Symlink("/bin/sh", filepath.Join(os.Getenv("PATH"), name)); err != nil {
			t.Fatal(err)
		}
		mustSetup(t, "install", "--agents", name)
		if !strings.Contains(get(t, p[name]), "tmux-ai-notify") {
			t.Fatal(name)
		}
		for key, want := range original {
			if get(t, p[key]) != want {
				t.Fatalf("adding %s changed %s", name, key)
			}
		}
	}
	if get(t, p["agents"]) != "codex,claude,agy\n" {
		t.Fatal(get(t, p["agents"]))
	}
	mustSetup(t, "uninstall")
	if get(t, p["title"]) != original["title"] || get(t, p["claude"]) != `{"theme":"dark"}` || fileExists(p["agy"]) || fileExists(filepath.Join(shareDir(home), "install.json")) {
		t.Fatal("failed to restore incremental installation")
	}
}
