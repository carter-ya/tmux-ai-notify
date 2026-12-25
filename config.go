package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	tmuxStart      = "# >>> tmux-ai-notify >>>"
	tmuxSourcePath = "/.local/share/tmux-ai-notify/tmux.conf"
	tmuxSource     = "source-file -q ~" + tmuxSourcePath
	tmuxEnd        = "# <<< tmux-ai-notify <<<"
	tmuxBlock      = tmuxStart + "\n" + tmuxSource + "\n" + tmuxEnd + "\n"
)

// Keep the override local to interactive tmux shells. Let the shell resolve
// the original executable so version managers and CLI updates keep working.
const codexShellStart = `# >>> tmux-ai-notify codex >>>
case $- in
    *i*)
        if [ -n "${TMUX-}" ] && [ -n "${TMUX_PANE-}" ] &&`
const codexShellEnd = `
           ! alias codex >/dev/null 2>&1 && ! typeset -f codex >/dev/null 2>&1; then
            alias codex="codex -c 'tui.terminal_title=[\"spinner\",\"status\",\"thread-id\"]'"
        fi
        ;;
esac
# <<< tmux-ai-notify codex <<<
`

const codexShellBlock = codexShellStart + codexShellEnd

// A Bash login profile may source .bashrc or another profile and then declare
// codex(). Leave the alias to the outermost profile so Bash can parse that
// declaration. Check BASH_VERSION first because other shells also read .profile.
const codexBashrcBlock = codexShellStart + "\n           ! shopt -q login_shell &&" + codexShellEnd
const codexBashProfileBlock = codexShellStart + `
           [ -n "${BASH_VERSION-}" ] && [ -z "${BASH_SOURCE[1]-}" ] &&` + codexShellEnd

func codexBlock(kind string) string {
	switch kind {
	case "zshrc":
		return codexShellBlock
	case "bashrc":
		return codexBashrcBlock
	default:
		return codexBashProfileBlock
	}
}

// Keep quoted strings and escaped separators together so a comment or an
// option containing an example command is not treated as a second load.
var tmuxWords = regexp.MustCompile(`(?:"(?:\\.|[^"\\])*"|'[^']*'|\\.|[^\s;'"\\])+|;`)
var tmuxUnquote = strings.NewReplacer(`"`, "", "'", "")

// Recognize direct source-file commands without evaluating the user's config.
// Only the exact tmuxSource line may be removed by the installer.
func isTmuxSourceCommand(text string) bool {
	command := ""
	for _, word := range tmuxWords.FindAllString(text, -1) {
		switch {
		case strings.HasPrefix(word, "#"):
			return false
		case word == ";":
			command = ""
		case command == "":
			command = tmuxUnquote.Replace(word)
		case len(command) >= 2 && strings.HasPrefix("source-file", command): // so, source, source-file
			path := filepath.Clean(tmuxUnquote.Replace(word))
			base, ok := strings.CutSuffix(path, tmuxSourcePath)
			if !ok {
				continue
			}
			home, err := os.UserHomeDir()
			if base == "~" || base == "$HOME" || base == "${HOME}" || err == nil && base == filepath.Clean(home) {
				return true
			}
		}
	}
	return false
}

func editTmux(data []byte, remove bool) ([]byte, error) {
	// Only the two markers and the source command belong to the installer.
	// Settings before and after the source can have different effects.
	lines := strings.SplitAfter(string(data), "\n")
	start, end, source := -1, -1, -1
	unmarkedSource := false
	for i, line := range lines {
		text := strings.Trim(line, " \t\r\n")
		switch text {
		case tmuxStart:
			if start >= 0 {
				return nil, errorf("duplicate tmux-ai-notify start marker, keep only one pair of markers")
			}
			start = i
		case tmuxEnd:
			if end >= 0 {
				return nil, errorf("duplicate tmux-ai-notify end marker, keep only one pair of markers")
			}
			end = i
		default:
			if strings.HasPrefix(text, "# >>> tmux-ai-notify") || strings.HasPrefix(text, "# <<< tmux-ai-notify") {
				return nil, errorf("modified tmux-ai-notify marker on line %d, restore the markers to %s and %s", i+1, tmuxStart, tmuxEnd)
			}
			if !isTmuxSourceCommand(text) {
				continue
			}
			if start < 0 || end >= 0 {
				unmarkedSource = true
				continue
			}
			if source >= 0 {
				return nil, errorf("duplicate tmux-ai-notify source command, keep only one %s inside the block", tmuxSource)
			}
			source = i
		}
	}
	switch {
	case start < 0 && end < 0:
		if unmarkedSource {
			return nil, errorf("missing tmux-ai-notify markers, wrap the source command in %s and %s", tmuxStart, tmuxEnd)
		}
		return editBlock(data, tmuxBlock, remove)
	case start < 0:
		return nil, errorf("missing tmux-ai-notify start marker, insert %s before the source command", tmuxStart)
	case end < 0:
		return nil, errorf("missing tmux-ai-notify end marker, insert %s after the source command", tmuxEnd)
	case end < start:
		return nil, errorf("tmux-ai-notify markers out of order, put %s before the source command and %s after it", tmuxStart, tmuxEnd)
	case source < 0 || strings.Trim(lines[source], " \t\r\n") != tmuxSource:
		return nil, errorf("missing or modified tmux-ai-notify source command, restore %s between the markers", tmuxSource)
	}
	if !remove {
		return data, nil
	}
	lines[start], lines[source], lines[end] = "", "", ""
	return []byte(strings.Join(lines, "")), nil
}

// A synchronous TPM or continuum startup can finish restoring the layout
// before tmux reaches an appended source-file. Only move our exact block
// before a standalone loader. Preserve custom blocks and ambiguous syntax
// byte-for-byte and ask the user to check the order instead.
func beforeSessionPlugins(data []byte) (next []byte, checkOrder bool) {
	lines := strings.SplitAfter(string(data), "\n")
	loader, start, depth := -1, -1, 0
	for i, line := range lines {
		text := strings.TrimSpace(line)
		if text == tmuxStart {
			start = i
			continue
		}
		if start >= 0 && text == tmuxSource {
			if loader < 0 {
				return data, checkOrder
			}
			if depth != 0 || start+3 > len(lines) || strings.Join(lines[start:start+3], "") != tmuxBlock {
				return data, true
			}
			// Move only installer-owned lines. Do not reorder the user's
			// plugin declarations, settings or comments relative to each other.
			lines[start], lines[start+1], lines[start+2] = "", "", ""
			lines[loader] = tmuxBlock + lines[loader]
			return []byte(strings.Join(lines, "")), checkOrder
		}
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		// A later status-right, key binding or hook may override the
		// snippet if we move it across any intervening configuration.
		if loader >= 0 {
			return data, true
		}
		var words []string
		end := 0
		for _, span := range tmuxWords.FindAllStringIndex(text, -1) {
			if strings.TrimSpace(text[end:span[0]]) != "" {
				return data, true // incomplete quoting or a continuation
			}
			word := text[span[0]:span[1]]
			end = span[1]
			if strings.HasPrefix(word, "#") {
				end = len(text)
				break
			}
			words = append(words, tmuxUnquote.Replace(word))
		}
		if end != len(text) || len(words) == 0 {
			return data, true
		}
		if slices.Contains(words, ";") && (strings.Contains(text, "/tpm") || strings.Contains(text, "continuum.tmux")) {
			return data, true
		}
		switch words[0] {
		case "%if", "{":
			depth++
		case "%endif", "}":
			depth--
		case "run", "run-shell":
			args := words[1:]
			if len(args) == 2 && args[0] == "-b" {
				args = args[1:]
			}
			if len(args) != 1 || strings.ContainsAny(args[0], ";&|") {
				checkOrder = true
				continue
			}
			switch filepath.Base(args[0]) {
			case "tpm", "continuum.tmux":
				if depth != 0 {
					return data, true
				}
				if loader < 0 {
					loader = i
				}
			case "resurrect.tmux":
				// Installing tmux-resurrect's key bindings does not restore.
			default:
				checkOrder = true
			}
		case "so", "source", "source-file", "if", "if-shell":
			checkOrder = true
		}
		if len(words) > 1 && words[len(words)-1] == "{" {
			depth++
		}
	}
	return data, true
}

func editBlock(data []byte, block string, remove bool) ([]byte, error) {
	s := string(data)
	if remove {
		return []byte(strings.Replace(s, block, "", 1)), nil
	}
	if strings.Contains(s, block) {
		return data, nil
	}
	if strings.Contains(s, "# >>> tmux-ai-notify") {
		return nil, errorf("incomplete tmux-ai-notify configuration block")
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
		return nil, errorf("invalid JSON, file unchanged")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&obj); err != nil || obj == nil {
		return nil, errorf("expected a JSON object")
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
			return nil, errorf("%s must be an object", key)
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
			// Version 1 manifests predate the agy question matchers.
			if agent == "agy" && agyToolEvent(name) {
				continue
			}
			item = hookEntry(agent, exe, "")
		}
		match := func(v any) bool { return reflect.DeepEqual(v, item) }
		items, ok := group[name].([]any)
		if _, exists := group[name]; exists && !ok {
			return nil, errorf("%s.%s must be an array", key, name)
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
				return nil, errorf("a different tmux-ai-notify configuration already exists")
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
	return nil, errorf("could not safely update tui.terminal_title, file unchanged")
}
