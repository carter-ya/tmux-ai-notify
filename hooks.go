package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// One foreground agent per pane. Command arguments and prompts stay out of tmux.
const paneOption = "@tmux_notify"

const maxHookBytes = 8 << 20

var events = map[string][]string{
	"codex":  {"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PostToolUse", "Interrupt", "Stop", "SessionEnd"},
	"claude": {"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PostToolUse", "PostToolUseFailure", "StopFailure", "Interrupt", "Stop", "SessionEnd"},
	"agy":    {"SessionStart", "PreInvocation", "PreToolUse", "PostToolUse", "Stop"},
}

const agyQuestion = "ask_question"

func agyToolEvent(event string) bool {
	return event == "PreToolUse" || event == "PostToolUse"
}

type hookInput struct {
	Session  string `json:"session_id"`
	Event    string `json:"hook_event_name"`
	AgyEvent string `json:"hookEventName"`
	ToolCall struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"toolCall"`
	TerminationReason string `json:"terminationReason"`
	Tool              string `json:"tool_name"`
	AgentID           string `json:"agent_id"`
	Conversation      string `json:"conversationId"`
	Root              string `json:"rootConversationId"`
}

func transition(h hookInput) string {
	if h.AgentID != "" || (h.Root != "" && h.Conversation != h.Root) {
		return ""
	}
	event := h.Event
	if event == "" {
		event = h.AgyEvent
		// Native agy hooks nest the name in toolCall. Ignore other tools
		// even if a broader user matcher sends them during a question.
		if agyToolEvent(event) {
			if h.ToolCall.Name != agyQuestion {
				return ""
			}
			if event == "PreToolUse" {
				return "wait"
			}
			return "run"
		}
	}
	switch event {
	case "SessionStart", "Interrupt":
		return "idle"
	case "PreToolUse":
		switch h.Tool {
		case "AskUserQuestion", "ExitPlanMode", "request_user_input":
			return "wait"
		}
		return "run"
	case "UserPromptSubmit", "PreInvocation", "PostToolUse", "PostToolUseFailure":
		return "run"
	case "PermissionRequest":
		return "wait"
	case "Stop":
		switch h.TerminationReason {
		case "ERROR", "MAX_INVOCATIONS", "MAX_FORCED_INVOCATIONS", "MAX_TOKEN_BUDGET_EXCEEDED":
			return "error"
		case "USER_CANCELED":
			return "idle"
		case "", "NO_TOOL_CALL", "TERMINAL_STEP_TYPE", "TERMINAL_CUSTOM_HOOK", "INJECTED_RESPONSE":
			return "done"
		default:
			return "unknown"
		}
	case "StopFailure":
		return "error"
	case "SessionEnd":
		return "clear"
	}
	return ""
}

// On macOS tmux can report the versioned native binary behind a CLI
// symlink. Never accept arbitrary executables (e.g. node, sleep or vim).
var versionName = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`)

func nativeVersion(agent string) string {
	path, err := exec.LookPath(agent)
	if err != nil {
		return ""
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	if base := filepath.Base(path); versionName.MatchString(base) {
		return base
	}
	return ""
}

func hook(agent string, input io.Reader) error {
	if events[agent] == nil {
		return errorf("unknown agent %q", agent)
	}
	id := os.Getenv("TMUX_PANE")
	if agent != "codex" && (!paneID.MatchString(id) || os.Getenv("TMUX") == "") {
		return nil
	}
	var h hookInput
	// Read one event without waiting for the calling CLI to close stdin.
	limited := &io.LimitedReader{R: input, N: maxHookBytes + 1}
	decoder := json.NewDecoder(limited)
	err := decoder.Decode(&h)
	if decoder.InputOffset() > maxHookBytes || (err != nil && limited.N == 0) {
		return errorf("hook event exceeds %d bytes", maxHookBytes)
	}
	if err != nil {
		return err
	}
	state := transition(h)
	if state == "" {
		return nil
	}
	if agent == "codex" {
		// Only explicit questions can override a running title. A
		// PermissionRequest may be handled entirely by auto-review.
		if state == "wait" && h.Event == "PreToolUse" {
			state = "wait:input"
		}
		return recordCodex(h.Session, state)
	}
	// A background process also inherits TMUX_PANE. Evaluate the foreground
	// guard in tmux, including when clearing a pane on SessionEnd.
	match := "#{==:#{b:pane_current_command}," + agent + "}"
	if version := nativeVersion(agent); version != "" {
		match = "#{||:" + match + ",#{==:#{b:pane_current_command}," + version + "}}"
	}
	suffix := ""
	if state == "done" {
		suffix = fmt.Sprintf(":%d", time.Now().UnixNano())
	} else if agent == "agy" && agyToolEvent(h.AgyEvent) {
		// Never interpolate a raw ID into a tmux format. ID-less events
		// retain the old record format and only match ID-less waits.
		if h.ToolCall.ID != "" {
			suffix = ":" + digest([]byte(h.ToolCall.ID))
		}
		if h.AgyEvent == "PostToolUse" {
			// Compare in tmux so a late answer cannot clear a newer question.
			wait := "agy:wait:#{pane_current_command}" + suffix
			match = "#{&&:" + match + ",#{==:#{" + paneOption + "}," + wait + "}}"
			suffix = ""
		}
	}
	action := fmt.Sprintf(`set-option -pF -t %s %s "%s:%s:#{pane_current_command}%s"`, id, paneOption, agent, state, suffix)
	if state == "clear" {
		action = fmt.Sprintf("set-option -pu -t %s %s", id, paneOption)
	}
	// Keep the conversation separate from state and read receipts. The
	// foreground and subagent guards must apply to both updates together.
	session := h.Session
	if agent == "agy" {
		session = h.Conversation
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	owner := ""
	// The pane's shell usually survives many invocations of the same agent.
	raw, err := tmux(ctx, "display-message", "-p", "-t", id, "#{pane_pid}:#{b:pane_current_command}")
	if err != nil {
		return err
	}
	pid, cmd, _ := strings.Cut(strings.TrimSuffix(string(raw), "\n"), ":")
	if n, e := strconv.Atoi(pid); e == nil && n > 0 {
		if otherPaneJob(n) {
			return nil
		}
		if state != "clear" && threadID.MatchString(session) && agentCommand(agent, cmd) {
			owner = sessionOwner(n, cmd)
		}
	}
	if owner != "" {
		action += fmt.Sprintf(" ; set-option -p -t %s @tn_session %s:%s:%s", id, agent, session, owner)
	} else if state == "clear" || h.Event == "SessionStart" || h.AgyEvent == "SessionStart" || session != "" {
		action += " ; set-option -pu -t " + id + " @tn_session"
	}
	_, err = tmux(ctx, "if-shell", "-F", "-t", id, match, action)
	return err
}

// Print a mergeable fragment. The agent's existing configuration is never edited.
func hookConfig(agent string, out io.Writer) error {
	if events[agent] == nil {
		return errorf("unknown agent %q", agent)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	key, group := hookGroup(agent, exe)
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{key: group})
}

var eventBoundary = regexp.MustCompile(`([a-z])([A-Z])`)

func hookCommand(agent, exe string) string {
	return "'" + strings.ReplaceAll(exe, "'", "'\\''") + "' hook " + agent
}

func hookName(exe string) string {
	if filepath.Base(exe) == oldName {
		return oldName
	}
	return appName
}

func hookEntry(agent, exe, event string) map[string]any {
	handler := map[string]any{"type": "command", "command": hookCommand(agent, exe), "timeout": json.Number("2")}
	if agent == "agy" {
		if agyToolEvent(event) {
			return map[string]any{"matcher": "^" + agyQuestion + "$", "hooks": []any{handler}}
		}
		return handler
	}
	// Codex uses statusMessage as the title in /hooks. An empty event
	// reproduces the exact unnamed entry installed by older releases.
	if agent == "codex" && event != "" {
		handler["statusMessage"] = hookName(exe) + " · " + eventBoundary.ReplaceAllString(event, "$1 $2")
	}
	return map[string]any{"hooks": []any{handler}}
}

func hookGroup(agent, exe string) (string, map[string]any) {
	key := "hooks"
	if agent == "agy" {
		key = hookName(exe)
	}
	group := map[string]any{}
	for _, event := range events[agent] {
		group[event] = []any{hookEntry(agent, exe, event)}
	}
	return key, group
}
