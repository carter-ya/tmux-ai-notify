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
	info  os.FileInfo
	names map[string]string
}

func (c *codexTitles) load() {
	dir := os.Getenv("CODEX_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dir = filepath.Join(home, ".codex")
	}
	path := filepath.Join(dir, "session_index.jsonl")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
		*c = codexTitles{}
		return
	}
	if c.info != nil && os.SameFile(info, c.info) && info.Size() == c.info.Size() && info.ModTime().Equal(c.info.ModTime()) {
		return
	}
	*c = codexTitles{}
	f, err := os.Open(path)
	if err != nil {
		return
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
	if scan.Err() == nil {
		c.info, c.names = info, names
	}
}

func (c *codexTitles) lookup(prefix string) string {
	if threadID.MatchString(prefix) {
		return c.names[prefix]
	}
	var match string
	for id := range c.names {
		if strings.HasPrefix(id, prefix) {
			if match != "" {
				return ""
			}
			match = id
		}
	}
	return c.names[match]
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
