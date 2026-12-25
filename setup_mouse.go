package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type mouseInfo struct {
	version                      string
	supported, legacy            bool
	live, enabled, opted, linked bool
	statusOff                    bool
}

func mouseVersion(version string) mouseInfo {
	info := mouseInfo{version: clean(version)}
	var major, minor int
	if n, _ := fmt.Sscanf(strings.TrimPrefix(version, "next-"), "%d.%d", &major, &minor); n == 2 {
		info.supported = major > 3 || major == 3 && minor >= 4
		info.legacy = info.supported && major == 3 && minor < 7
	}
	return info
}

// Prefer the running server. The binary on PATH may have been upgraded
// since it started. A version check alone must never start a tmux server.
func inspectMouse(ctx context.Context) mouseInfo {
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	b, err := tmux(ctx, "display-message", "-p", "#{version} #{mouse} #{==:#{@tmux_notify_legacy_mouse},on} #{status}")
	if fields := strings.Fields(string(b)); err == nil && len(fields) == 4 {
		info := mouseVersion(fields[0])
		info.live, info.enabled, info.opted = true, fields[1] == "1", fields[2] == "1"
		info.statusOff = fields[3] == "off" || fields[3] == "0"
		raw, _ := tmux(ctx, "show-options", "-Av", "status-right")
		_, right := splitContinuum(string(raw))
		info.linked = (strings.HasPrefix(right, "#[range=user|tn-ai]") ||
			strings.HasPrefix(right, "#[range=control|6]")) && strings.Contains(right, "tmux-ai-notify status")
		return info
	}
	b, _ = tmux(ctx, "-V")
	return mouseVersion(strings.TrimPrefix(strings.TrimSpace(string(b)), "tmux "))
}

func (info mouseInfo) needsChoice() bool {
	return info.supported && (!info.enabled || info.legacy && !info.opted && !info.linked)
}

func (info mouseInfo) notice(manage, preview bool) string {
	if info.version == "" {
		return tr("Could not detect the tmux version. Status bar clicks require tmux 3.4 or later.")
	}
	return "tmux " + info.version + tr(" · Status click  ") + info.clickDetails(manage, preview)
}

func (info mouseInfo) clickDetails(manage, preview bool) string {
	fallback := tr(" Press prefix + N to open the panel.")
	enable := tr("\n  Run the installer again and select “Click status for panel”.")
	switch {
	case !info.supported:
		return tr("Requires tmux 3.4 or later.") + fallback
	case info.statusOff && !preview:
		return tr("The status bar is off in this session.") + fallback
	case preview || !info.live:
		if manage {
			plan := tr("Global mouse mode will be enabled if the binding succeeds.")
			if info.legacy {
				plan = tr("A successful binding will enable global mouse and compatibility modes. Default binding notes cannot be restored.")
			}
			return plan
		}
		if info.legacy && !info.opted {
			return tr("Keeping existing settings. Compatibility mode cannot restore default binding notes.") + enable
		}
		return tr("Keeping existing settings. Enable mouse mode in tmux to use clicks.") + enable
	case info.enabled && info.linked:
		return tr("Enabled. Click the status summary to open the panel.")
	case !info.linked && (manage || !info.legacy || info.opted):
		return tr("Inactive. Check the mouse binding and status-right.") + fallback
	case manage:
		return tr("Mouse mode is off in this session. Check the session mouse option.") + fallback
	case info.legacy && !info.linked:
		return tr("Compatibility mode is required. Default binding notes cannot be restored.") + enable
	default:
		return tr("Mouse mode is off.") + enable
	}
}
