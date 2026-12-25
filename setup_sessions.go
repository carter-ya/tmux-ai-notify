package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Presence on disk is useful before the first server starts, but does not
// mean the plugin has installed its bindings in the current server.
type sessionInfo struct {
	manual, linked, conflict bool
	resurrectPath, guide     string
	live, continuum          bool
	loaded, periodic, auto   bool
	restoreRequested         bool
	saveKey, restoreKey      string
}

var sessionHooks = []struct{ key, op string }{
	{"@resurrect-hook-post-save-all", "save"},
	{"@resurrect-hook-pre-restore-all", "prepare"},
	{"@resurrect-hook-post-restore-all", "restore"},
}

func sessionHookCommand(op string) string {
	return "~/.local/bin/tmux-ai-notify sessions " + op + " --resurrect >/dev/null"
}

func pluginScript(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0111 != 0
}

func inspectSessions(ctx context.Context, home string) sessionInfo {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var info sessionInfo
	var serverPluginPath string
	fields := []string{"#{@tmux_notify_sessions}", "#{@tn_sessions}", "#{@resurrect-save-script-path}",
		"#{@resurrect-restore-script-path}", "#{@continuum-restore}", "#{@continuum-save-interval}",
		"#{m:*/scripts/continuum_save.sh*,#{status-right}}", "#{status}", "#{status-interval}",
		"#{s/[\r\n\t]/ /:@resurrect-save}", "#{s/[\r\n\t]/ /:@resurrect-restore}",
		"#{s/[\r\n\t]/ /:TMUX_PLUGIN_MANAGER_PATH}"}
	hookStart := len(fields)
	for _, h := range sessionHooks {
		fields = append(fields, "#{"+h.key+"}")
	}
	b, err := tmux(ctx, "display-message", "-p", strings.Join(fields, "\t"))
	if f := strings.Split(strings.TrimSuffix(string(b), "\n"), "\t"); err == nil && len(f) == len(fields) {
		info.live = true
		info.manual, info.linked = f[0] == "on", f[1] == "1"
		info.loaded = pluginScript(f[2]) && pluginScript(f[3])
		info.continuum = f[6] == "1"
		// Continuum schedules saves through the status line. With either
		// the line or its timer disabled the command can still be present.
		interval, _ := strconv.Atoi(f[5])
		refresh, _ := strconv.Atoi(f[8])
		info.periodic = info.continuum && (f[5] == "" || interval > 0) && f[7] != "off" && f[7] != "0" && refresh > 0
		// A custom status-right can hide Continuum's save command without
		// preventing startup restore. Warn about order even in that case,
		// but require evidence of a loaded plugin to advertise auto-restore.
		info.restoreRequested = f[4] == "on" && !fileExists(filepath.Join(home, "tmux_no_auto_restore"))
		info.auto = info.continuum && info.restoreRequested
		info.saveKey, info.restoreKey = f[9], f[10]
		serverPluginPath = f[11]
		for i, h := range sessionHooks {
			value := f[hookStart+i]
			if value != "" && (f[1] != "1" || value != sessionHookCommand(h.op)) {
				info.conflict = true
			}
			info.linked = info.linked && value == sessionHookCommand(h.op)
		}
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	for _, root := range []string{serverPluginPath, os.Getenv("TMUX_PLUGIN_MANAGER_PATH"), filepath.Join(home, ".tmux", "plugins"), filepath.Join(xdg, "tmux", "plugins")} {
		if !filepath.IsAbs(root) {
			continue
		}
		if script := filepath.Join(root, "tmux-resurrect", "resurrect.tmux"); info.resurrectPath == "" && pluginScript(script) {
			info.resurrectPath = script
		}
		info.continuum = info.continuum || pluginScript(filepath.Join(root, "tmux-continuum", "continuum.tmux"))
	}
	return info
}

func (info sessionInfo) shortcuts() string {
	// tmux-resurrect accepts a list of keys for each action. Show the
	// first, consistent with the single-shortcut hint used for the panel.
	key := func(value, fallback string) string {
		parts := strings.Fields(value)
		if len(parts) == 0 {
			return fallback
		}
		return strings.Replace(clean(parts[0]), "C-", "Ctrl+", 1)
	}
	return fmt.Sprintf(tr("Prefix + %s to save, prefix + %s to restore."), key(info.saveKey, "Ctrl+s"), key(info.restoreKey, "Ctrl+r"))
}

func (info sessionInfo) enabled(mode string) bool {
	return mode == "on" || mode == "" && info.manual
}

func (info sessionInfo) description() string {
	switch {
	case info.conflict:
		return tr("tmux-resurrect hook in use")
	case info.loaded && info.auto:
		return tr("Restore at startup")
	case info.loaded:
		return tr("Restore with a shortcut")
	default:
		return tr("Active once plugin is enabled")
	}
}

func (info sessionInfo) pluginStatus() string {
	if info.resurrectPath != "" {
		return tr("tmux-resurrect not loaded")
	}
	return tr("tmux-resurrect not found")
}

func (info sessionInfo) hint() string {
	privacy := tr("Stores IDs and paths here.")
	switch {
	case info.conflict:
		return tr("tmux-resurrect hook in use.\nExisting hooks are kept.")
	case !info.loaded:
		action := tr("Save for install steps.")
		if info.resurrectPath != "" {
			action = tr("Save for setup steps.")
		}
		return info.pluginStatus() + "\n" + action + "\n" + privacy
	case info.auto:
		return tr("Auto-restore at startup.") + "\n" + privacy
	default:
		return tr("Resumes AI conversations.") + "\n" + privacy
	}
}

func (info sessionInfo) notice(mode string, preview bool, orderPath string) string {
	if !info.enabled(mode) {
		return tr("Off")
	}
	switch {
	case info.conflict:
		return tr("Blocked by an existing tmux-resurrect hook. Existing hooks are kept.")
	case !info.loaded:
		status := tr("Preference saved. Restore will work once the plugin is enabled.")
		if preview {
			status = tr("You can save this preference before enabling the plugin.")
		}
		return status + "\n" + info.pluginStatus() + "\n" + info.guide + tr("Setup guide  https://github.com/carter-ya/tmux-ai-notify/blob/main/docs/reference.md#resume-after-a-restart")
	case !preview && !info.linked:
		return tr("Inactive. Check the tmux-resurrect hooks.")
	}
	keys := info.shortcuts()
	switch {
	case info.restoreRequested && orderPath != "":
		saves := tr("Periodic saves are disabled.")
		if info.periodic {
			saves = tr("tmux-continuum saves periodically.")
		}
		order := fmt.Sprintf(tr("Startup restore may skip AI conversations. Check the order in %s.\n  1. The section starting with %s\n  2. The command that runs tpm or continuum.tmux"), clean(orderPath), tmuxStart)
		return keys + "\n" + saves + "\n" + order
	case info.auto && info.periodic:
		return keys + tr("\ntmux-continuum saves periodically and restores at startup.")
	case info.auto:
		return keys + tr("\ntmux-continuum restores at startup. Periodic saves are disabled.")
	case info.periodic:
		return keys + tr("\ntmux-continuum saves periodically. Startup restore was not detected.")
	case info.continuum:
		return keys + tr("\ntmux-continuum found. Automatic restore was not detected.")
	default:
		return keys
	}
}
