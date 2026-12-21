package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestChooserClient(t *testing.T) {
	dir := isolated(t)
	t.Setenv("PATH", dir)
	t.Setenv("TMUX_NOTIFY_SOCKET", filepath.Join(dir, "socket"))
	const fake = `#!/bin/sh
[ "$1" = -u ] && shift
[ "$1" = -S ] && [ "$2" = "$HOME/socket" ] && [ "$3" = list-clients ] || exit 1
printf '1\t/dev/pts/7\t$2\t0\tdot\txterm\t\t\n'
printf '2\t/dev/tty1\t$3\t0\toff\tlinux\t\t\n'
printf '3\t/dev/tty2\t$4\t1\toff\tlinux\t\t\n'
printf '4\t/dev/tty3\t\t0\toff\tlinux\t\t\n'
`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, tty := range []string{"/dev/tty1", "/dev/pts/7"} {
		if got, err := chooserClient(ctx, []string{tty}); err != nil || got != tty {
			t.Errorf("client %q: got %q, %v", tty, got, err)
		}
	}
	for _, args := range [][]string{
		nil, {""}, {"/dev/tty1", "extra"}, {"/dev/tty"}, {"/dev/tty2"},
		{"/dev/tty3"}, {"/dev/pts/8"}, {"tty1"}, {"-t"},
	} {
		if _, err := chooserClient(ctx, args); err == nil {
			t.Errorf("accepted invalid client %q", args)
		}
	}
	if ttyPattern.MatchString("/dev/tty1") {
		t.Fatal("popup support must not enable direct Tab writes to a console")
	}
}
