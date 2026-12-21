package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Only the local popup reads Codex's name index. Never open the conversation
// logs, and keep the cache only for the lifetime of the popup.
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
