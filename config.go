package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const tmuxBlock = "# >>> tmux-notify >>>\nsource-file -q ~/.local/share/tmux-notify/tmux.conf\n# <<< tmux-notify <<<\n"

// Keep the override local to interactive tmux shells. Let the shell resolve
// the original executable so version managers and CLI updates keep working.
const codexShellStart = `# >>> tmux-notify codex >>>
case $- in
    *i*)
        if [ -n "${TMUX-}" ] && [ -n "${TMUX_PANE-}" ] &&`
const codexShellEnd = `
           ! alias codex >/dev/null 2>&1 && ! typeset -f codex >/dev/null 2>&1; then
            alias codex="codex -c 'tui.terminal_title=[\"status\",\"thread-id\"]'"
        fi
        ;;
esac
# <<< tmux-notify codex <<<
`

const codexShellBlock = codexShellStart + codexShellEnd

// A Bash login profile may source .bashrc or another profile and then declare
// codex(). Leave the alias to the outermost profile so Bash can parse that
// declaration. Check BASH_VERSION first because other shells also read .profile.
const codexBashrcBlock = codexShellStart + "\n           ! shopt -q login_shell &&" + codexShellEnd
const codexBashProfileBlock = codexShellStart + `
           [ -n "${BASH_VERSION-}" ] && [ -z "${BASH_SOURCE[1]-}" ] &&` + codexShellEnd

func editTmux(data []byte, remove bool) ([]byte, error) {
	return editBlock(data, tmuxBlock, remove)
}

func editBlock(data []byte, block string, remove bool) ([]byte, error) {
	s := string(data)
	if remove {
		return []byte(strings.Replace(s, block, "", 1)), nil
	}
	if strings.Contains(s, block) {
		return data, nil
	}
	if strings.Contains(s, "# >>> tmux-notify") {
		return nil, fmt.Errorf("已有不完整的 tmux-notify 配置段")
	}
	if len(s) > 0 && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return []byte(s + block), nil
}

func jsonObject(data []byte) (map[string]any, error) {
	obj := map[string]any{}
	if len(bytes.TrimSpace(data)) == 0 {
		return obj, nil
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("JSON 无效，未修改")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&obj); err != nil || obj == nil {
		return nil, fmt.Errorf("需要 JSON 对象")
	}
	return obj, nil
}

type hookOperation int

const (
	installHooks hookOperation = iota
	removeHooks
	replayLegacyHooks
)

// Detect a user-edited Codex handler even when its title or timeout differs.
// Such handlers must not be overwritten or registered a second time.
func containsCommand(items []any, command string) bool {
	for _, item := range items {
		group, _ := item.(map[string]any)
		handlers, _ := group["hooks"].([]any)
		for _, h := range handlers {
			handler, _ := h.(map[string]any)
			if handler["command"] == command {
				return true
			}
		}
	}
	return false
}

// Remove only the entries that this install added. Keep sibling events,
// unrelated handlers and any pre-existing identical entries.
func editHooks(data, original []byte, agent, exe string, op hookOperation) ([]byte, error) {
	obj, err := jsonObject(data)
	if err != nil {
		return nil, err
	}
	before, err := jsonObject(original)
	if err != nil {
		return nil, err
	}
	key, want := hookGroup(agent, exe)
	group, ok := obj[key].(map[string]any)
	if !ok {
		if _, exists := obj[key]; exists {
			return nil, fmt.Errorf("%s 应为对象", key)
		}
		if op == removeHooks {
			return data, nil
		}
		group = map[string]any{}
		obj[key] = group
	}
	old, _ := before[key].(map[string]any)
	changed := false
	for name, handlers := range want {
		item := handlers.([]any)[0]
		if op == replayLegacyHooks {
			item = hookEntry(agent, exe, "")
		}
		match := func(v any) bool { return reflect.DeepEqual(v, item) }
		items, ok := group[name].([]any)
		if _, exists := group[name]; exists && !ok {
			return nil, fmt.Errorf("%s.%s 应为数组", key, name)
		}
		idx := slices.IndexFunc(items, match)
		previous, _ := old[name].([]any)
		if agent == "codex" && op != replayLegacyHooks {
			legacy := hookEntry(agent, exe, "")
			unnamed := func(v any) bool { return reflect.DeepEqual(v, legacy) }
			// Both variants represent the same command. A pre-existing
			// handler belongs to the user, regardless of its display name.
			if slices.ContainsFunc(previous, unnamed) || slices.ContainsFunc(previous, match) {
				continue
			}
			if oldIdx := slices.IndexFunc(items, unnamed); oldIdx >= 0 && idx < 0 {
				if op == installHooks {
					items[oldIdx] = item
					changed = true
					continue
				}
				idx = oldIdx
			}
			if op == installHooks && containsCommand(items, hookCommand(agent, exe)) {
				continue
			}
		}
		if op == removeHooks {
			if idx < 0 || slices.ContainsFunc(previous, match) {
				continue
			}
			items = slices.Delete(items, idx, idx+1)
			group[name] = items
			if len(items) == 0 && previous == nil {
				delete(group, name)
			}
		} else {
			if idx >= 0 {
				continue
			}
			if agent == "agy" && len(items) > 0 {
				return nil, fmt.Errorf("已存在不同的 tmux-notify 配置")
			}
			group[name] = append(items, item)
		}
		changed = true
	}
	if !changed {
		return data, nil
	}
	if len(group) == 0 && old == nil {
		delete(obj, key)
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	return append(out, '\n'), err
}

var tuiHeader = regexp.MustCompile(`(?m)^[ \t]*\[(?:[ \t]*)(?:tui|"tui"|'tui')[ \t]*\][ \t]*(?:#[^\n]*)?$`)
var titleKey = regexp.MustCompile(`(?m)^[ \t]*(?:tui[ \t]*\.[ \t]*)?(?:terminal_title|"terminal_title"|'terminal_title')[ \t]*=`)

func readTOML(data []byte) (map[string]any, error) {
	obj := map[string]any{}
	if err := toml.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

// Edit the title alone, preserving comments and formatting elsewhere. Check
// every proposed edit against the entire decoded document before accepting it.
func editTitle(data, original []byte, remove bool) ([]byte, error) {
	obj, err := readTOML(data)
	if err != nil {
		return nil, err
	}
	tui, _ := obj["tui"].(map[string]any)
	if tui == nil {
		tui = map[string]any{}
		obj["tui"] = tui
	}
	current, exists := tui["terminal_title"]
	desired := any([]any{"status", "thread-id"})
	if remove {
		if !reflect.DeepEqual(current, desired) {
			return data, nil
		}
		before, err := readTOML(original)
		if err != nil {
			return nil, err
		}
		old, _ := before["tui"].(map[string]any)
		desired = old["terminal_title"]
	}
	if reflect.DeepEqual(current, desired) {
		return data, nil
	}
	var value string
	if desired == nil {
		delete(tui, "terminal_title")
	} else {
		tui["terminal_title"] = desired
		v, err := toml.Marshal(map[string]any{"terminal_title": desired})
		if err != nil {
			return nil, err
		}
		value = strings.TrimSpace(strings.SplitN(string(v), "=", 2)[1])
	}
	valid := func(out string) bool {
		got, err := readTOML([]byte(out))
		return err == nil && reflect.DeepEqual(got, obj)
	}
	s := string(data)
	switch {
	case !exists:
		line := "terminal_title = " + value + "\n"
		for _, loc := range tuiHeader.FindAllStringIndex(s, -1) {
			i := loc[1]
			if i < len(s) {
				i++
			}
			out := s[:i]
			if !strings.HasSuffix(out, "\n") {
				out += "\n"
			}
			out += line + s[i:]
			if valid(out) {
				return []byte(out), nil
			}
		}
		out := s + "\n[tui]\n" + line
		if valid(out) {
			return []byte(out), nil
		}
	default:
		for _, loc := range titleKey.FindAllStringIndex(s, -1) {
			// A title array may span several lines.
			for i := loc[1]; i <= len(s); i++ {
				if i < len(s) && s[i] != '\n' {
					continue
				}
				left, end := s[:loc[0]], i
				if value != "" {
					left = s[:loc[1]] + " " + value
				} else if end < len(s) {
					end++
				}
				out := left + s[end:]
				if valid(out) {
					return []byte(out), nil
				}
				if i-loc[1] > 4096 {
					break
				}
			}
		}
	}
	return nil, fmt.Errorf("无法安全修改 tui.terminal_title，已保留原文件")
}
