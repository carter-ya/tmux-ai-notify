package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Only local terminal views read Codex's name index. Never open the
// conversation logs or persist this cache.
type codexTitles struct {
	indexes    map[string]*codexIndex
	record     os.FileInfo
	primary    string
	incomplete bool
}

type codexIndex struct {
	info  os.FileInfo
	names map[string]string
}

func (c *codexTitles) load() {
	home, err := os.UserHomeDir()
	if err != nil {
		*c = codexTitles{}
		return
	}
	primary := os.Getenv("CODEX_HOME")
	if primary == "" {
		primary = filepath.Join(home, ".codex")
	}
	// Re-read the install record (which also holds backups) only when it
	// changes, never on every dashboard refresh.
	info, err := os.Lstat(filepath.Join(shareDir(home), "install.json"))
	if err != nil && !os.IsNotExist(err) {
		*c = codexTitles{}
		return
	}
	if c.primary != primary || !sameIndexFile(c.record, info) {
		dirs := []string{primary}
		if info != nil {
			paths := configPaths(home)
			m, state, err := loadInstallation(home, paths, false)
			if err != nil || state.old == nil {
				// An incomplete set of homes can make an ambiguous ID look
				// unique. Fall back to project names and retry on the next poll.
				*c = codexTitles{}
				return
			}
			for _, key := range extraHookKeys(m.Launchers, paths) {
				dirs = append(dirs, filepath.Dir(paths[key]))
			}
		}
		c.primary, c.record = primary, info
		c.indexes = make(map[string]*codexIndex, len(dirs))
		for _, dir := range dirs {
			c.indexes[filepath.Join(dir, "session_index.jsonl")] = &codexIndex{}
		}
	}
	// Retry failed indexes without discarding a validated install record or
	// re-reading unchanged session indexes on every refresh.
	c.incomplete = false
	for path, idx := range c.indexes {
		if err := idx.load(path); err != nil {
			c.incomplete = true
		}
	}
}

func sameIndexFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (c *codexIndex) load(path string) error {
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
		*c = codexIndex{}
		return nil
	}
	if sameIndexFile(info, c.info) {
		return nil
	}
	*c = codexIndex{}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	names := make(map[string]string)
	scan := bufio.NewScanner(io.LimitReader(f, info.Size()))
	for scan.Scan() {
		var entry struct {
			ID   string `json:"id"`
			Name string `json:"thread_name"`
		}
		if json.Unmarshal(scan.Bytes(), &entry) == nil && threadID.MatchString(entry.ID) {
			// The index is append-only. The last record for each ID wins.
			names[entry.ID] = strings.TrimSpace(entry.Name)
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	c.info, c.names = info, names
	return nil
}

func (c *codexTitles) lookup(prefix string) string {
	// A pane carries no home identifier. Never guess between indexes.
	if c.incomplete {
		return ""
	}
	var name string
	found := false
	for _, idx := range c.indexes {
		if threadID.MatchString(prefix) {
			if value, ok := idx.names[prefix]; ok {
				if found {
					return ""
				}
				found, name = true, value
			}
			continue
		}
		for id, value := range idx.names {
			if strings.HasPrefix(id, prefix) {
				if found {
					return ""
				}
				found, name = true, value
			}
		}
	}
	return name
}

// Keep names separate from Pane so SSH and JSON never receive local titles.
func (c *codexTitles) paneTitles(ctx context.Context, panes []Pane) map[string]string {
	if len(panes) == 0 {
		return nil
	}
	const format = "#{pane_id}\t#{s/[\r\n\t]/ /:window_name}\t#{s/[\r\n\t]/ /:pane_title}\t#{b;s/[\r\n\t]/ /:pane_current_path}"
	raw, err := tmux(ctx, "list-panes", "-a", "-F", format)
	if err != nil {
		return nil
	}
	agents := make(map[string]string, len(panes))
	for _, p := range panes {
		agents[p.ID] = p.Agent
	}
	host, _ := os.Hostname()
	titles := make(map[string]string, len(panes))
	loaded := false
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) == 4 && agents[f[0]] != "" {
			agent := agents[f[0]]
			if f[2] == host || f[2] == strings.TrimSuffix(host, ".local") {
				f[2] = ""
			}
			if agent == "codex" && !loaded && (strings.Contains(f[2], " | ") || titleID.MatchString(f[2])) {
				c.load()
				loaded = true
			}
			titles[f[0]] = c.paneTitle(agent, f[1], f[2], f[3])
		}
	}
	return titles
}

func (c *codexTitles) paneTitle(agent, window, title, project string) string {
	window, title, project = strings.TrimSpace(window), strings.TrimSpace(title), strings.TrimSpace(project)
	if agent == "codex" {
		var thread string
		var description []string
		for _, part := range strings.Split(title, " | ") {
			if m := titleID.FindStringSubmatch(part); m != nil {
				thread = m[1]
			} else if codexState(part) == "unknown" && part != "" {
				description = append(description, part)
			}
		}
		title = strings.Join(description, " | ")
		if thread != "" && title == "" {
			title = c.lookup(thread)
		}
	}
	var parts []string
	for _, part := range []string{window, title} {
		if part != "" && part != agent && !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	if (title == "" || title == agent || title == window) && project != "" && project != "/" && !slices.Contains(parts, project) {
		parts = append(parts, project)
	}
	return clean(strings.Join(parts, " · "))
}
