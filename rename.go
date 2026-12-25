package main

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
)

const oldName = "tmux-notify"
const appName = "tmux-ai-notify"

func oldShareDir(home string) string {
	return filepath.Join(home, ".local", "share", oldName)
}

// Derive both sets of destinations independently of the on-disk record.
func oldPaths(home string) map[string]string {
	paths := configPaths(home)
	paths["binary"] = filepath.Join(home, ".local", "bin", oldName)
	for _, k := range []string{"snippet", "agents", "language"} {
		paths[k] = filepath.Join(oldShareDir(home), filepath.Base(paths[k]))
	}
	return paths
}

func oldText(s string) string { return strings.ReplaceAll(s, appName, oldName) }

// Only translate our exact markers and source line. Leave user commands,
// comments, other plugin names and the original backup byte-for-byte intact.
func renameTmux(data []byte, path string) ([]byte, error) {
	lines := strings.SplitAfter(string(data), "\n")
	for i, line := range lines {
		text := strings.Trim(line, " \t\r\n")
		switch text {
		case oldText(tmuxStart), oldText(tmuxEnd), oldText(tmuxSource):
			lines[i] = strings.Replace(line, oldName, appName, 1)
		default:
			if strings.HasPrefix(text, "# >>> "+oldName) || strings.HasPrefix(text, "# <<< "+oldName) ||
				isTmuxSourceCommand(strings.ReplaceAll(text, oldText(tmuxSourcePath), tmuxSourcePath)) {
				return nil, errorf("Check the previous tmux-notify configuration in %s before upgrading.", path)
			}
		}
	}
	return []byte(strings.Join(lines, "")), nil
}

func (m *manifest) renameShared(kind string, data, original []byte, oldExe string) ([]byte, error) {
	switch {
	case kind == "tmux":
		return renameTmux(data, m.Files[kind].Path)
	case slices.Contains(codexShellFiles, kind):
		block := codexBlock(kind)
		for _, b := range []string{block, codexShellBlock} {
			for _, legacy := range []string{b, strings.Replace(b, `\"spinner\",`, "", 1)} {
				data = bytes.Replace(data, []byte(oldText(legacy)), []byte(block), 1)
			}
		}
		for _, name := range launcherNames(m.Launchers) {
			next := launcherBlock(kind, name)
			prev := strings.ReplaceAll(oldText(codexBlock(kind)), "codex", name)
			data = bytes.Replace(data, []byte(prev), []byte(next), 1)
		}
		return data, nil
	case kind == "title":
		return data, nil
	default:
		agent, _, _ := strings.Cut(kind, ":")
		cleaned, err := editHooks(data, original, agent, oldExe, removeHooks)
		if err != nil {
			return nil, err
		}
		if hasHook(cleaned, agent) {
			return nil, errorf("Check the previous tmux-notify configuration in %s before upgrading.", m.Files[kind].Path)
		}
		return cleaned, nil
	}
}

// Queue removals after the new installation and its backup have been
// written. commit checks for concurrent edits and rolls back both sides.
func (m *manifest) retireOld(paths map[string]string, state change) ([]change, error) {
	var changes []change
	for _, kind := range []string{"language", "agents", "snippet", "binary"} {
		if _, ok := m.Files[kind]; !ok {
			continue
		}
		c, err := m.plan(kind, paths[kind], paths["binary"], true)
		if err != nil {
			return nil, err
		}
		c.kind = kind
		changes = append(changes, c)
		delete(m.Files, kind)
	}
	state.kind = "state"
	return append(changes, state), nil
}
