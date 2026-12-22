package main

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func installerFunctions(t *testing.T) string {
	t.Helper()
	// Exercise the shell renderer without invoking the installer or network.
	script, ok := strings.CutSuffix(strings.TrimSpace(get(t, "pages/install.sh")), `main "$@"`)
	if !ok {
		t.Fatal("missing final installer invocation")
	}
	return script
}

func TestInstallerProgressFitsPane(t *testing.T) {
	script := installerFunctions(t)
	dir := t.TempDir()
	frame := func(cols int, header string) string {
		t.Helper()
		put(t, dir+"/headers", "HTTP/2 302\r\nContent-Length: 7\r\n\r\nHTTP/2 200\r\n"+header+"\r\n")
		cmd := exec.Command("sh", "-c", script+"\n"+`progress_frame "$1" 1048576 2`, "sh", strconv.Itoa(cols))
		cmd.Dir = dir
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		line := strings.TrimSuffix(strings.TrimPrefix(string(raw), "\r\033[K\033[36m"), "\033[0m")
		if strings.ContainsAny(line, "\r\n\033") || uniseg.StringWidth(line) >= cols {
			t.Fatalf("frame exceeds %d columns: %q", cols, line)
		}
		return line
	}
	for lang, eta := range map[string]string{"zh": "剩余约 2s", "en": "ETA 2s"} {
		t.Setenv("TMUX_NOTIFY_LANG", lang)
		for _, cols := range []int{20, 40, 50, 60, 80, 120} {
			got := frame(cols, "content-length: 2097152\r\n")
			if !strings.Contains(got, "1.00 / 2.00 MiB") || cols >= 40 && !strings.Contains(got, "50%") ||
				cols >= 80 && !strings.Contains(got, eta) {
				t.Fatalf("unexpected %d-column frame: %q", cols, got)
			}
			got = frame(cols, "")
			if !strings.Contains(got, "1.00 MiB") || strings.ContainsAny(got, "%剩") || strings.Contains(got, "ETA") {
				t.Fatalf("missing total in %d columns: %q", cols, got)
			}
		}
	}
}

func TestInstallerProgressResize(t *testing.T) {
	t.Setenv("TMUX_NOTIFY_LANG", "zh")
	// Change the reported tty size during the transfer. Render inside the
	// mock download so the test does not depend on a background timer.
	script := installerFunctions(t) + `
styled() { return 0; }
stty() { cat size; }
show_progress() { :; }
archive=demo
COLUMNS=80
printf '24 80' > size
download() {
    printf '24 %s' "$target" > size
    progress_frame "$(progress_width)" 1048576 2 >&2
    printf '2097152 1048576 2'
    return "$status"
}
target=$1
status=$2
download_archive
`
	dir := t.TempDir()
	put(t, dir+"/headers", "HTTP/2 200\r\nContent-Length: 2097152\r\n")
	for _, cols := range []int{0, 12, 19, 20, 80} {
		for _, status := range []int{0, 22} {
			cmd := exec.Command("sh", "-c", script, "sh", strconv.Itoa(cols), strconv.Itoa(status))
			cmd.Dir = dir
			raw, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status {
				t.Fatalf("%d columns: unexpected download status: %v, %q", cols, err, raw)
			}
			got := string(raw)
			if !strings.Contains(got, "正在连接") ||
				strings.Contains(got, "MiB") != (cols >= 20) ||
				strings.Contains(got, "100%") != (cols >= 20 && status == 0) {
				t.Fatalf("80 → %d columns, status %d: %q", cols, status, got)
			}
		}
	}
}
