package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestDoctorPaneTable(t *testing.T) {
	isolated(t)
	t.Setenv("TMUX_NOTIFY_SOCKET", "")
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	const id = "11111111-1111-7111-8111-111111111111"
	const healthy = "%6\t0\tcodex\t\t0.0\t开发\tWorking | " + id + "\t"
	const problem = "%21\t0\tcodex\t\t5.0\t工作\tprivate prompt | private title\t"
	const raw = "集群\t服务\t" + healthy + "\ncodex\t长项目名称-测试\t" + problem +
		"\ncodex\t重复\t" + problem + "\nsh\t隐藏\t%1\t0\tzsh\t\t1.0\t本地\tReady"
	for _, width := range []int{40, 60, 100} {
		var b strings.Builder
		diagnoseTitles(setupOutput{Writer: &b, terminal: true}, raw, width)
		got := b.String()
		for _, want := range []string{"Codex 窗格 2 个", "标题异常 1 个", "!  工作:5.0", "✓  开发:0.0", "RUN", "UNKNOWN", "集群 · 服务", "长项目名称", "tmux switch-client -t %21"} {
			if !strings.Contains(got, want) {
				t.Fatalf("width %d missing %q\n%s", width, want, got)
			}
		}
		for _, secret := range []string{"重复", "隐藏", "private", id, "\x1b"} {
			if strings.Contains(got, secret) {
				t.Fatalf("unexpected %q\n%s", secret, got)
			}
		}
		if strings.Index(got, "工作:5.0") > strings.Index(got, "开发:0.0") {
			t.Fatal("problem not first")
		}
		table, _, _ := strings.Cut(got, "\n\n")
		for _, line := range strings.Split(table, "\n") {
			if uniseg.StringWidth(line) > width {
				t.Fatalf("overflow at width %d: %s", width, line)
			}
		}
	}
}

func TestDoctorSocketJump(t *testing.T) {
	isolated(t)
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, socket := range []string{"/tmp/it's $(printf wrong) ; $HOME", "/tmp/abc\n\x1b[31m", "link/../my socket"} {
		t.Setenv("TMUX_NOTIFY_SOCKET", socket)
		var out strings.Builder
		diagnoseTitles(setupStream(&out), "%7\t0\tcodex\t\t1.0\tdev\tcustom", 0)
		before, after, ok := strings.Cut(out.String(), "  tmux -S ")
		if !ok || !strings.Contains(before, "client on the checked tmux server") || strings.Contains(out.String(), "\x1b") {
			t.Fatalf("missing or unsafe socket hint: %q", out.String())
		}
		args, _, _ := strings.Cut(after, "\n")
		want := socket
		if !strings.HasPrefix(socket, "/") {
			want = wd + "/" + socket
		}
		for _, shell := range []string{"bash", "zsh"} {
			path, err := exec.LookPath(shell)
			if err != nil {
				continue
			}
			// Parse the printed command using a stub. Never contact a live server.
			cmd := exec.Command(path, "-f", "-c", `tmux() { printf '%s\0' "$@"; }; tmux -S `+args)
			got, err := cmd.Output()
			if err != nil || string(got) != "-S\x00"+want+"\x00switch-client\x00-t\x00%7\x00" {
				t.Fatalf("%s: command arguments %q for socket %q (%v)", shell, got, socket, err)
			}
		}
	}
}

func TestDoctorTitleChecks(t *testing.T) {
	isolated(t)
	t.Setenv("TMUX_NOTIFY_LANG", "en")
	const id = "11111111-1111-7111-8111-111111111111"
	for _, tc := range []struct{ title, want string }{
		{"Working", "Missing thread ID"}, {"unrecognized | " + id, "Unrecognized status"},
		{"custom", "No status or thread ID"}, {"Working | " + id[:29] + "...", ""},
	} {
		if got := titleIssue(tc.title); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	var b strings.Builder
	diagnoseTitles(setupStream(&b), "%3\t0\tcodex\tplan\t3.1\tsession\tReady | "+id+"\t", 0)
	got := b.String()
	if !strings.Contains(got, "session:3.1") || !strings.Contains(got, "WAIT") || !strings.Contains(got, "OK") ||
		strings.Contains(got, "switch-client") || strings.Contains(got, "Project") || strings.Contains(got, id) {
		t.Fatal(got)
	}
}
