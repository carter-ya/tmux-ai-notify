package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func pickerTerminal(in io.Reader, out io.Writer) (int, bool) {
	input, okIn := in.(*os.File)
	output, okOut := out.(*os.File)
	if !okIn || !okOut || os.Getenv("TERM") == "dumb" {
		return 0, false
	}
	fd := int(input.Fd())
	width, height, err := term.GetSize(int(output.Fd()))
	// Very small terminals cannot reliably redraw the rows in place.
	return fd, term.IsTerminal(fd) && term.IsTerminal(int(output.Fd())) && err == nil &&
		(width == 0 || width >= 30) && (height == 0 || height >= 8)
}

func pickerOptions(available, installed []string) (string, []string) {
	if len(installed) == 0 {
		return "选择要接入的 Agent", available
	}
	var added []string
	for _, name := range available {
		if !slices.Contains(installed, name) {
			added = append(added, name)
		}
	}
	if len(added) > 0 {
		return "选择要新增的 Agent", added
	}
	return "没有新增 CLI，可勾选更新已有接入", available
}

func pickAgents(ctx context.Context, fd int, out io.Writer, available, installed []string) (selected []string, err error) {
	err = withPicker(fd, out, func() error {
		var pickErr error
		selected, pickErr = runPicker(ctx, fd, out, available, installed)
		return pickErr
	})
	return selected, err
}

func withPicker(fd int, out io.Writer, run func() error) (err error) {
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer func() {
		_, disableErr := io.WriteString(out, "\x1b[?2004l")
		// A cancel key or Enter may be followed by more bytes in the
		// same paste. Never hand that queued input back to the shell.
		err = errors.Join(err, disableErr, flushPickerInput(fd), term.Restore(fd, state))
	}()
	if _, err := io.WriteString(out, "\x1b[?2004h"); err != nil {
		return err
	}
	return run()
}

const pasteStart, pasteEnd = "\x1b[200~", "\x1b[201~"

func runPicker(ctx context.Context, fd int, out io.Writer, available, installed []string) ([]string, error) {
	if len(installed) != 0 {
		fmt.Fprintf(out, "已接入并保留  %s\r\n", agentList(installed))
	}
	title, options := pickerOptions(available, installed)
	fmt.Fprintf(out, "%s\r\n  ↑/↓ 移动   空格勾选   A 全选/清空\r\n  Enter 确认   Esc 取消\r\n\r\n", title)
	checked := make([]bool, len(options))
	cursor := 0
	var beforeAll []bool
	rejected := false
	if _, err := io.WriteString(out, pickerRows(options, checked, cursor)); err != nil {
		return nil, err
	}
	for {
		key, err := pickerKey(ctx, fd)
		if err != nil {
			return nil, err
		}
		if key == "\x1b" || key == "\x03" || key == "\x04" {
			return nil, nil
		}
		// Plain text has no end marker. Require an arrow to resume so even
		// a delayed newline or pasted "A" cannot confirm a selection.
		if rejected && len(key) == 1 {
			continue
		}
		previous := beforeAll
		beforeAll = nil
		rejected = false
		hint := ""
		switch key {
		case "\x1b[A", "\x1bOA", "k":
			cursor = (cursor + len(options) - 1) % len(options)
		case "\x1b[B", "\x1bOB", "j":
			cursor = (cursor + 1) % len(options)
		case " ":
			checked[cursor] = !checked[cursor]
		case "a", "A", "\x01":
			beforeAll = slices.Clone(checked)
			all := slices.Contains(checked, false)
			for i := range checked {
				checked[i] = all
			}
		case "\r", "\n":
			var selected []string
			for i, name := range options {
				if checked[i] {
					selected = append(selected, name)
				}
			}
			return selected, nil
		default:
			// Undo an accidental select-all at the start of a name like "agy".
			if previous != nil && len(key) == 1 {
				checked = previous
			}
			rejected = true
			hint = "按 ↑/↓ 继续，Esc 取消"
		}
		if _, err = fmt.Fprintf(out, "\x1b[%dA\r\x1b[2K%s\r\n%s", len(options)+1, hint, pickerRows(options, checked, cursor)); err != nil {
			return nil, err
		}
	}
}

func pickerRows(options []string, checked []bool, cursor int) string {
	var rows strings.Builder
	for i, name := range options {
		pointer, box := " ", "[ ]"
		if i == cursor {
			pointer = ">"
		}
		if checked[i] {
			box = "[x]"
		}
		fmt.Fprintf(&rows, "\r\x1b[2K%s %s %s\r\n", pointer, box, agentLabels[name])
	}
	return rows.String()
}

// Poll so a signal can cancel an idle prompt and restore terminal settings.
// Wait briefly for the rest of a special key after its Escape prefix.
func pickerKey(ctx context.Context, fd int) (string, error) {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var key [32]byte
	n, pasted := 0, false
	pendingInterrupt := false
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		ready, err := unix.Poll(fds, 150)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return "", err
		}
		if ready == 0 {
			if pendingInterrupt {
				return "\x03", nil
			}
			if n == 1 && key[0] == 27 {
				return "\x1b", nil
			}
			continue
		}
		var input [1]byte
		read, err := unix.Read(fd, input[:])
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if err != nil {
			return "", err
		}
		if read == 0 {
			return "", io.EOF
		}
		b := input[0]
		// An interrupted escape sequence or missing paste-end marker must
		// not trap the user in raw mode.
		if b == 3 && !pasted {
			return "\x03", nil
		}
		if b == 27 {
			n = 0
		}
		if n < len(key) {
			key[n] = b
		}
		n++
		// Bracketed pastes can span reads and contain newlines or hotkeys.
		// Only the end marker matters. Never store or echo the pasted text.
		if pasted {
			// A literal Ctrl+C inside a paste is data. Only cancel an
			// incomplete paste if input goes quiet after the interrupt.
			pendingInterrupt = b == 3
			if b != pasteEnd[n-1] {
				n = 0
			}
			if n == len(pasteEnd) {
				return pasteStart, nil
			}
			continue
		}
		// CSI and SS3 keys, including SGR mouse reports, may have parameters
		// before the final byte. Consume even unsupported keys in one piece
		// so their suffixes cannot be typed into a window name.
		if key[0] == 27 {
			if n == 1 {
				continue
			}
			if key[1] == '[' || key[1] == 'O' {
				if n == 2 || (b >= 0x20 && b <= 0x3f) {
					continue
				}
				if n == 3 && key[1] == '[' && b == '[' { // Linux console F1–F5.
					continue
				}
			}
		}
		if n > len(key) {
			// Discard oversized sequences only after consuming the final byte.
			n = 0
			continue
		}
		seq := string(key[:n])
		if seq == pasteStart {
			pasted = true
			n = 0
			continue
		}
		return seq, nil
	}
}
