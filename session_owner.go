package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Only job-control metadata is needed. Never inspect the agent's argv,
// environment or terminal input.
type jobInfo struct {
	parent, group, foreground int
	tty, name, birth          string
}

func foregroundProcess(pid int) (int, string, string) {
	pane := processJob(pid)
	if pane.foreground <= 0 || pane.tty == "" {
		return 0, "", ""
	}
	fg := processJob(pane.foreground)
	if fg.tty != pane.tty || fg.group != pane.foreground || fg.foreground != pane.foreground {
		return 0, "", ""
	}
	return pane.foreground, fg.name, fg.birth
}

// A delayed hook from a previous job may see a new agent with the same
// command name in the foreground. Hooks on this tty must belong to the
// foreground job or a child it started in a separate process group.
func otherPaneJob(pid int) bool {
	pane, hook := processJob(pid), processJob(os.Getpid())
	if pane.tty == "" || hook.tty != pane.tty || pane.foreground <= 0 {
		return false
	}
	for depth := 0; depth < 32 && hook.tty == pane.tty; depth++ {
		if hook.group == pane.foreground {
			return false
		}
		if hook.parent <= 1 || hook.group == pane.group {
			break
		}
		hook = processJob(hook.parent)
	}
	return true
}

// A hook option survives Ctrl+C and even respawn-pane. Never reuse its ID
// unless the foreground process group leader and its birth time still match.
func sessionOwner(pid int, command string) string {
	group, name, birth := foregroundProcess(pid)
	if group <= 0 || birth == "" || name != filepath.Base(command) {
		return ""
	}
	return strconv.Itoa(group) + "." + birth
}

func currentSessionIdentity(field, command string) string {
	pid, raw, _ := strings.Cut(field, ":")
	agent, rest, _ := strings.Cut(raw, ":")
	id, owner, _ := strings.Cut(rest, ":")
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 || (agent != "agy" && agent != "claude") || !threadID.MatchString(id) || owner == "" || owner != sessionOwner(n, command) {
		return ""
	}
	return agent + ":" + id
}
