package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Codex's managed daemon can inherit the first client's TMUX_PANE. The TUI,
// however, writes its own status and (possibly abbreviated) UUID to its PTY.
var threadID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var titleID = regexp.MustCompile(`^([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4,12})(?:\.\.\.|…)?$`)

func codexDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tmux-ai-notify", "codex"), nil
}

func recordCodex(id, state string) error {
	if !threadID.MatchString(id) {
		return nil
	}
	dir, err := codexDir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, id)
	if state == "clear" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".event-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if state == "done" {
		state += ":" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	_, err = file.WriteString(state)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func eventForThread(prefix string) string {
	return threadRecord(prefix, 0).state
}

type codexEvent struct {
	state      string
	input      bool
	completion string
}

func threadRecord(prefix string, serverStart int64) codexEvent {
	dir, err := codexDir()
	if err != nil {
		return codexEvent{}
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return codexEvent{}
	}
	// A shortened title must match exactly one recorded thread.
	var id string
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), prefix) || !threadID.MatchString(f.Name()) {
			continue
		}
		if id != "" {
			return codexEvent{}
		}
		id = f.Name()
	}
	if id == "" {
		return codexEvent{}
	}
	file, err := os.Open(filepath.Join(dir, id))
	if err != nil {
		return codexEvent{}
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	state, detail, _ := strings.Cut(string(data), ":")
	if err != nil || !validState(state) {
		return codexEvent{}
	}
	// The cache survives a reboot, but tmux's pane receipts do not.
	// Only Stop carries a timestamp. For other events and legacy records,
	// stat the open file since hooks replace records by atomic rename.
	if serverStart > 0 {
		if stale, timestamped := stopBeforeServer(detail, serverStart); state == "done" && timestamped {
			if stale {
				return codexEvent{}
			}
		} else if info, err := file.Stat(); err != nil || info.ModTime().Unix() < serverStart {
			return codexEvent{}
		}
	}
	event := codexEvent{state: state, input: state == "wait" && detail == "input"}
	if state == "done" {
		event.completion = digest([]byte(id + ":" + string(data)))
	}
	return event
}

func codexState(title string) string {
	state, _ := codexCompletion(title, 0)
	return state
}

func codexCompletion(title string, serverStart int64) (string, string) {
	status, thread, _ := strings.Cut(title, " | ")
	var event codexEvent
	if m := titleID.FindStringSubmatch(thread); m != nil {
		event = threadRecord(m[1], serverStart)
	}
	// Action Required can blink between [ ! ] and [ . ]. tmux's pane
	// format replaces the brackets and exclamation mark with spaces.
	// Local pane labels also see the raw progress spinner.
	switch strings.ToLower(strings.TrimLeft(strings.TrimSpace(status), "[!.] ●"+string(spinner))) {
	case "ready", "idle":
		if event.state == "done" || event.state == "error" {
			return event.state, event.completion
		}
		return "idle", ""
	case "thinking", "working", "running", "generating", "compacting", "reviewing",
		"waiting", "waiting for background terminal":
		// "Waiting" includes background terminals. Bare wait records
		// (including legacy ones) cannot distinguish automatic approval.
		if event.input {
			return "wait", ""
		}
		return "run", ""
	case "waiting for input", "needs input", "approval", "needs approval", "waiting for approval",
		"action required":
		return "wait", ""
	case "done", "completed":
		return "done", event.completion
	case "error", "failed":
		return "error", ""
	}
	if event.state != "" {
		return event.state, event.completion
	}
	return "unknown", ""
}
