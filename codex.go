package main

import (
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
	return filepath.Join(dir, "tmux-notify", "codex"), nil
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
	state, _ := threadRecord(prefix)
	return state
}

func threadRecord(prefix string) (string, string) {
	dir, err := codexDir()
	if err != nil {
		return "", ""
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	// A shortened title must match exactly one recorded thread.
	var id string
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), prefix) || !threadID.MatchString(f.Name()) {
			continue
		}
		if id != "" {
			return "", ""
		}
		id = f.Name()
	}
	if id == "" {
		return "", ""
	}
	data, err := os.ReadFile(filepath.Join(dir, id))
	state, _, _ := strings.Cut(string(data), ":")
	if err != nil || !validState(state) {
		return "", ""
	}
	if state == "done" {
		return state, digest([]byte(id + ":" + string(data)))
	}
	return state, ""
}

func codexState(title string) string {
	state, _ := codexCompletion(title)
	return state
}

func codexCompletion(title string) (string, string) {
	status, thread, _ := strings.Cut(title, " | ")
	event, completion := "", ""
	if m := titleID.FindStringSubmatch(thread); m != nil {
		event, completion = threadRecord(m[1])
	}
	// Action Required can blink between [ ! ] and [ . ]. tmux's pane
	// format replaces the brackets and exclamation mark with spaces.
	// Local pane labels also see the raw progress spinner.
	switch strings.ToLower(strings.TrimLeft(strings.TrimSpace(status), "[!.] ●"+string(spinner))) {
	case "ready", "idle":
		if event == "done" || event == "error" {
			return event, completion
		}
		return "idle", completion
	case "thinking", "working", "running", "generating", "compacting", "reviewing",
		"waiting", "waiting for background terminal":
		// Codex shortens WaitingForBackgroundTerminal to "Waiting" in
		// the title. Only a matching prompt or approval hook needs input.
		if event == "wait" {
			return "wait", completion
		}
		return "run", completion
	case "waiting for input", "needs input", "approval", "needs approval", "waiting for approval",
		"action required":
		return "wait", completion
	case "done", "completed":
		return "done", completion
	case "error", "failed":
		return "error", completion
	}
	if event != "" {
		return event, completion
	}
	return "unknown", completion
}
