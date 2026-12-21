package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
		return fmt.Errorf("文件备份字段不完整")
	}
	*f = ownedFile{Path: raw.Path, Existed: *raw.Existed, Digest: raw.Digest}
	if err := json.Unmarshal(raw.Original, &f.Original); err != nil {
		return err
	}
	if f.Existed != (f.Original != nil) {
		return fmt.Errorf("文件备份与原始存在状态不一致")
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
		if m.Integrity != "" || m.AppVersion != "" || m.Mouse || m.Desktop != "" {
			return fmt.Errorf("安装记录版本不一致")
		}
	case 2:
		if m.Integrity != m.checksum() {
			return fmt.Errorf("完整性校验失败")
		}
	default:
		return fmt.Errorf("未知安装记录版本")
	}
	if m.Desktop != "" && m.Desktop != "on" && m.Desktop != "title" {
		return fmt.Errorf("无效的系统通知设置")
	}
	if !slices.Contains(installTabModes, m.Tab) || len(m.Agents) == 0 {
		return fmt.Errorf("缺少有效的显示模式或 Agent 列表")
	}
	required := map[string]bool{"binary": true, "snippet": true, "agents": true, "tmux": true}
	for _, agent := range m.Agents {
		if !slices.Contains(agentNames, agent) || required[agent] {
			return fmt.Errorf("无效或重复的 Agent")
		}
		required[agent] = true
	}
	for key := range required {
		if _, ok := m.Files[key]; !ok {
			return fmt.Errorf("缺少 %s 文件记录", key)
		}
	}
	// Old installations may own the title. New ones only manage the shell
	// startup files that were changed for Codex.
	for key, rec := range m.Files {
		codexFile := key == "title" || m.Version == 2 && slices.Contains(codexShellFiles, key)
		if !required[key] && !(codexFile && required["codex"]) {
			return fmt.Errorf("多余的 %s 文件记录", key)
		}
		if !filepath.IsAbs(rec.Path) || rec.Path != paths[key] {
			return fmt.Errorf("%s 的路径与当前配置不一致，请使用安装时的 HOME 和配置目录", key)
		}
		if _, err := hex.DecodeString(rec.Digest); err != nil || len(rec.Digest) != 64 {
			return fmt.Errorf("%s 的文件摘要无效", key)
		}
		if key == "binary" || key == "agents" || key == "snippet" {
			if rec.Existed {
				return fmt.Errorf("%s 不应包含用户备份", key)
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
				applied, err = editBlock(rec.Original, tmuxBlock, false)
			case "title":
				applied, err = editTitle(rec.Original, nil, false)
			default:
				applied, err = editHooks(rec.Original, nil, key, paths["binary"], replayLegacyHooks)
			}
			if err != nil || digest(applied) != rec.Digest || same(applied, rec.Original) {
				return fmt.Errorf("旧记录中 %s 的备份无法验证", key)
			}
		}
	}
	if m.Files["agents"].Digest != digest([]byte(strings.Join(m.Agents, ",")+"\n")) {
		return fmt.Errorf("Agent 列表与文件记录不一致")
	}
	return nil
}

// Missing metadata is not a clean install when managed files or our hooks
// survive. Do not reconstruct ownership from the user's current configuration.
func checkOrphans(paths map[string]string) error {
	for _, key := range codexShellFiles {
		// Only inspect ordinary files. Do not follow a dotfile symlink or
		// block on a special file when checking another shell's config.
		if info, err := os.Lstat(paths[key]); err == nil && info.Mode().IsRegular() {
			if data, err := os.ReadFile(paths[key]); err == nil && bytes.Contains(data, []byte("# >>> tmux-notify codex >>>")) {
				return fmt.Errorf("install.json 缺失，但 %s 存在安装痕迹。请恢复原安装记录或核对并清理残留后重试", paths[key])
			}
		}
	}
	for _, key := range []string{"binary", "agents", "snippet", "tmux", "tmuxAlt", "codex", "claude", "agy"} {
		path := paths[key]
		dedicated := key == "binary" || key == "agents" || key == "snippet"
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
				if !bytes.Contains(data, []byte(tmuxStart)) &&
					!bytes.Contains(data, []byte(tmuxEnd)) &&
					!slices.ContainsFunc(strings.Split(string(data), "\n"), isTmuxSourceCommand) {
					continue
				}
			} else if !hasHook(data, key) {
				continue
			}
		}
		return fmt.Errorf("install.json 缺失，但 %s 存在安装痕迹。请恢复原安装记录或核对并清理残留后重试", path)
	}
	return nil
}

func hasHook(data []byte, agent string) bool {
	marker := "tmux-notify' hook " + agent
	if bytes.Contains(data, []byte(marker)) {
		return true
	}
	// JSON reformatters can escape characters in the command, e.g. \u0027.
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if s, ok := token.(string); ok && strings.Contains(s, marker) {
			return true
		}
	}
}
