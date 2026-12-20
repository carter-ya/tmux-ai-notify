package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	dir, err := codexDir()
	if err != nil {
		return ""
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	// A shortened title must match exactly one recorded thread.
	var id string
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), prefix) || !threadID.MatchString(f.Name()) {
			continue
		}
		if id != "" {
			return ""
		}
		id = f.Name()
	}
	if id == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, id))
	if err != nil || !validState(string(data)) {
		return ""
	}
	return string(data)
}

func codexState(title string) string {
	status, thread, _ := strings.Cut(title, " | ")
	event := ""
	if m := titleID.FindStringSubmatch(thread); m != nil {
		event = eventForThread(m[1])
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "ready", "idle":
		if event == "done" || event == "error" {
			return event
		}
		return "idle"
	case "thinking", "working", "running", "generating", "compacting", "reviewing":
		if event == "wait" {
			return "wait"
		}
		return "run"
	case "waiting", "waiting for input", "needs input", "approval", "needs approval", "waiting for approval":
		return "wait"
	case "done", "completed":
		return "done"
	case "error", "failed":
		return "error"
	}
	if event != "" {
		return event
	}
	return "unknown"
}
