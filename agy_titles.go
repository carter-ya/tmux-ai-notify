package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Only resolve a confirmed local conversation for an opted-in notification.
// Never substitute Preview or a recent conversation from the same workspace.
func agyTitle(ctx context.Context, id string) string {
	home, err := os.UserHomeDir()
	if err != nil || !threadID.MatchString(id) || ctx.Err() != nil {
		return ""
	}
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	db := filepath.Join(dir, "conversation_summaries.db")
	if info, err := os.Lstat(db); err == nil && info.Mode().IsRegular() {
		// Pass the validated UUID on stdin, keeping it out of process listings.
		cmd := exec.CommandContext(ctx, "sqlite3", "-batch", "-init", os.DevNull, "-readonly", "-list", db)
		cmd.Stdin = strings.NewReader("SELECT substr(title,1,128) FROM conversation_summaries WHERE conversation_id = '" + id + "' LIMIT 1;\n")
		cmd.WaitDelay = 20 * time.Millisecond
		if out, err := cmd.Output(); err == nil {
			if title := strings.Join(strings.Fields(string(out)), " "); title != "" {
				return title
			}
		}
	}

	// Some installations have the CLI metadata cache but no sqlite3 command.
	const maxBytes = 8 << 20
	path := filepath.Join(dir, "cache", "conversation_metadata.json")
	info, err := os.Lstat(path)
	if ctx.Err() != nil || err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var cache struct {
		Conversations map[string]struct {
			Summary struct{ ID, Title string }
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(data) > maxBytes || json.Unmarshal(data, &cache) != nil || ctx.Err() != nil {
		return ""
	}
	s := cache.Conversations[id].Summary
	if s.ID != "" && s.ID != id {
		return ""
	}
	return strings.Join(strings.Fields(s.Title), " ")
}
