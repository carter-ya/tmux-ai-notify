package main

import "path/filepath"

// tmux-resurrect inherits the server environment, which can predate the
// shell's CODEX_HOME, CLAUDE_CONFIG_DIR, ZDOTDIR and XDG_CONFIG_HOME. Read
// only the installed registry here. Install and uninstall must still check
// every destination against the caller's environment before writing.
func loadSessionSources(home string) (sessionSources, error) {
	paths := configPaths(home)
	m, state, err := readInstallation(home)
	if err != nil {
		return sessionSources{}, err
	}
	if state.old == nil {
		return sessionSources{primary: filepath.Dir(paths["codex"])}, nil
	}
	// validate checks the v2 checksum before using any launcher paths.
	// Legacy records without a checksum still need an exact environment.
	if m.Version == 2 {
		for _, key := range []string{"tmux", "zshrc", "codex", "claude", "title"} {
			path := m.Files[key].Path
			base := filepath.Base(path)
			if validSessionPath(path) && filepath.Clean(path) == path &&
				(base == filepath.Base(paths[key]) || key == "tmux" && (base == ".tmux.conf" || base == "tmux.conf")) {
				paths[key] = path
			}
		}
	}
	if err := m.validate(paths); err != nil {
		return sessionSources{}, errorf("invalid installation record %s, restore the original record (%w)", state.path, err)
	}
	s := sessionSources{primary: filepath.Dir(paths["codex"]), launchers: m.Launchers, agents: m.Agents}
	if _, ok := m.Files["claude"]; ok {
		s.claudeDir = filepath.Dir(paths["claude"])
	}
	return s, nil
}
