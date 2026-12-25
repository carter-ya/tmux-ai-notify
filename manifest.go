package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Original:null is intentional for a newly created file. A missing field is
// never equivalent to null, and Original:"" is an existing empty file.
func (f *ownedFile) UnmarshalJSON(data []byte) error {
	var raw struct {
		Path     string
		Original json.RawMessage
		Existed  *bool
		Digest   string
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Existed == nil || len(raw.Original) == 0 {
		return errorf("incomplete backup fields")
	}
	*f = ownedFile{Path: raw.Path, Existed: *raw.Existed, Digest: raw.Digest}
	if err := json.Unmarshal(raw.Original, &f.Original); err != nil {
		return err
	}
	if f.Existed != (f.Original != nil) {
		return errorf("file backup conflicts with the original file's existence")
	}
	return nil
}

// The checksum detects accidental damage, not an untrusted author. Validate
// paths against the active configuration independently of this checksum.
func (m manifest) checksum() string {
	m.Integrity = ""
	b, _ := json.Marshal(m) // manifest contains only JSON-compatible fields
	return digest(b)
}

func (m manifest) validate(paths map[string]string) error {
	switch m.Version {
	case 1:
		if m.Integrity != "" || m.AppVersion != "" || m.Mouse || m.Desktop != "" || m.Sessions != "" || m.Language != "" || m.TPM {
			return errorf("installation record version mismatch")
		}
	case 2:
		if m.Integrity != m.checksum() {
			return errorf("integrity check failed")
		}
	default:
		return errorf("unknown installation record version")
	}
	if m.Desktop != "" && m.Desktop != "on" && m.Desktop != "title" {
		return errorf("invalid desktop notification settings")
	}
	if m.Sessions != "" && m.Sessions != "on" && m.Sessions != "off" {
		return errorf("invalid session restore settings")
	}
	if !slices.Contains(installTabModes, m.Tab) || len(m.Agents) == 0 {
		return errorf("missing or invalid display mode or agent list")
	}
	required := map[string]bool{"binary": true, "snippet": true, "agents": true, "tmux": !m.TPM}
	if m.Language != "" {
		if (m.Language != "en" && m.Language != "zh") || m.Files["language"].Digest != digest([]byte(m.Language+"\n")) {
			return errorf("invalid language preference")
		}
		required["language"] = true
	}
	for _, agent := range m.Agents {
		if !slices.Contains(agentNames, agent) || required[agent] {
			return errorf("invalid or duplicate agent")
		}
		required[agent] = true
	}
	for name, dir := range m.Launchers {
		canonical, err := canonicalHome(dir)
		if m.Version != 2 || !required["codex"] || !validRecordedLauncher(name) || err != nil || canonical != dir {
			return errorf("invalid Codex launcher record for %q", name)
		}
		key := hookKey(dir, paths)
		if key != "codex" {
			required[key] = true
			paths[key] = filepath.Join(dir, "hooks.json")
		}
	}
	for key, needed := range required {
		if _, ok := m.Files[key]; needed && !ok {
			return errorf("missing file record for %s", key)
		}
	}
	// Old installations may own the title. New ones only manage the shell
	// startup files that were changed for Codex.
	for key, rec := range m.Files {
		codexFile := key == "title" || m.Version == 2 && slices.Contains(codexShellFiles, key)
		if !required[key] && !(codexFile && required["codex"]) {
			return errorf("unexpected file record for %s", key)
		}
		if !filepath.IsAbs(rec.Path) || rec.Path != paths[key] {
			return errorf("path mismatch for %s, use the same HOME and configuration directories as during installation", key)
		}
		if _, err := hex.DecodeString(rec.Digest); err != nil || len(rec.Digest) != 64 {
			return errorf("invalid file digest for %s", key)
		}
		if dedicatedFile(key) {
			if rec.Existed {
				return errorf("%s should not contain a user backup", key)
			}
			continue
		}
		if m.Version == 1 {
			// Legacy records have no checksum. Verify the saved original by
			// replaying the initial edit, not by trusting the live file.
			var applied []byte
			var err error
			switch key {
			case "tmux":
				block := tmuxBlock
				if filepath.Base(paths["binary"]) == oldName {
					block = oldText(block)
				}
				applied, err = editBlock(rec.Original, block, false)
			case "title":
				applied, err = editTitle(rec.Original, nil, false)
			default:
				applied, err = editHooks(rec.Original, nil, key, paths["binary"], replayLegacyHooks)
			}
			if err != nil || digest(applied) != rec.Digest || same(applied, rec.Original) {
				return errorf("could not verify the legacy backup for %s", key)
			}
		}
	}
	if m.Files["agents"].Digest != digest([]byte(strings.Join(m.Agents, ",")+"\n")) {
		return errorf("agent list does not match file records")
	}
	// Run on both load and save, so neither registration order can give a
	// Codex hooks file two independent backups or writes in one transaction.
	for key, hook := range m.Files {
		if key != "codex" && !strings.HasPrefix(key, "codex:") {
			continue
		}
		for other, rec := range m.Files {
			if other != key && sameHookDestination(hook.Path, rec.Path) {
				return errorf("managed files %q and %q refer to the same path", hook.Path, rec.Path)
			}
		}
	}
	return nil
}

func sameHookDestination(hook, path string) bool {
	if samePath(hook, path) {
		return true
	}
	// The file may not exist yet, even if both paths refer to the same
	// directory through different aliases.
	if filepath.Base(hook) != filepath.Base(path) {
		return false
	}
	a, err := canonicalHome(filepath.Dir(hook))
	if err != nil {
		return false
	}
	b, err := canonicalHome(filepath.Dir(path))
	if err != nil {
		return false
	}
	// Both directories may have been removed since installation. Without
	// directory identities we cannot safely create case-only variants under
	// the same ancestor. Existing, distinct directories stay independent.
	for !samePath(a, b) {
		if !strings.EqualFold(filepath.Base(a), filepath.Base(b)) {
			return false
		}
		_, left := os.Lstat(a)
		_, right := os.Lstat(b)
		if !os.IsNotExist(left) || !os.IsNotExist(right) {
			return false
		}
		a, b = filepath.Dir(a), filepath.Dir(b)
	}
	return true
}

func dedicatedFile(key string) bool {
	return key == "binary" || key == "agents" || key == "snippet" || key == "language"
}

// Missing metadata is not a clean install when managed files or our hooks
// survive. Do not reconstruct ownership from the user's current configuration.
func checkOrphans(paths map[string]string) error {
	for _, key := range codexShellFiles {
		// Only inspect ordinary files. Do not follow a dotfile symlink or
		// block on a special file when checking another shell's config.
		if info, err := os.Lstat(paths[key]); err == nil && info.Mode().IsRegular() {
			if data, err := os.ReadFile(paths[key]); err == nil && (bytes.Contains(data, []byte("# >>> tmux-ai-notify codex >>>")) || bytes.Contains(data, []byte("# >>> tmux-notify codex >>>"))) {
				return errorf("install.json is missing but %s shows signs of a previous installation. Restore the record or review and remove the remnants before retrying", paths[key])
			}
		}
	}
	for _, key := range []string{"binary", "agents", "snippet", "language", "tmux", "tmuxAlt", "codex", "claude", "agy"} {
		path := paths[key]
		dedicated := dedicatedFile(key)
		// Inspect linked configuration read-only. A link at a dedicated
		// destination is itself a conflict, even when its target is absent.
		stat := os.Stat
		if dedicated {
			stat = os.Lstat
		}
		fi, err := stat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !dedicated {
			if !fi.Mode().IsRegular() {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if key == "tmux" || key == "tmuxAlt" {
				if !bytes.Contains(data, []byte(oldText(tmuxStart))) &&
					!bytes.Contains(data, []byte(oldText(tmuxEnd))) &&
					!bytes.Contains(data, []byte(tmuxStart)) &&
					!bytes.Contains(data, []byte(tmuxEnd)) &&
					!slices.ContainsFunc(strings.Split(string(data), "\n"), isTmuxSourceCommand) {
					continue
				}
			} else if !hasHook(data, key) {
				continue
			}
		}
		return errorf("install.json is missing but %s shows signs of a previous installation. Restore the record or review and remove the remnants before retrying", path)
	}
	return nil
}

func hasHook(data []byte, agent string) bool {
	marker := "tmux-ai-notify' hook " + agent
	legacy := oldText(marker)
	if bytes.Contains(data, []byte(marker)) || bytes.Contains(data, []byte(legacy)) {
		return true
	}
	// JSON reformatters can escape characters in the command, e.g. \u0027.
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if s, ok := token.(string); ok && (strings.Contains(s, marker) || strings.Contains(s, legacy)) {
			return true
		}
	}
}
