package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var desktopLabels = map[string]struct{ icon, text string }{
	"wait":  {"🟠", "Waiting for confirmation or input"},
	"error": {"🔴", "Task failed"},
	"done":  {"🟢", "Task complete"},
}

var desktopAgents = map[string]string{"codex": "Codex", "claude": "Claude Code", "agy": "Antigravity"}

type desktopAlert struct {
	pane  Pane
	count int
}

// Keep only the identities of alerts still present. The first successful
// snapshot for each client (or watch host) establishes a silent baseline.
func desktopUpdate(prev, owner string, m machine) (alert desktopAlert, next string) {
	if m.problem != "" {
		return alert, prev
	}
	base, pending, _ := strings.Cut(prev, "-")
	old := strings.Split(base, ":")
	if pending != "" && old[0] == owner {
		// An overlapping refresh must not treat an in-flight banner as
		// delivered, even when it also sees a second alert. A crashed job
		// leaves the last confirmed baseline available for a later retry.
		stamp, _, _ := strings.Cut(pending, "-")
		if ns, err := strconv.ParseInt(stamp, 10, 64); err == nil {
			if age := time.Since(time.Unix(0, ns)); age >= 0 && age < 5*time.Second {
				return alert, prev
			}
		}
	}
	seen := make(map[string]bool)
	for _, key := range old[1:] {
		seen[key] = true
	}
	var keys []string
	for _, p := range m.data.Panes {
		if _, ok := desktopLabels[p.State]; !ok {
			continue
		}
		// A second Stop can arrive between polls without a visible RUN.
		key := digest([]byte(p.ID + ":" + p.Agent + ":" + p.State + ":" + p.completion))[:32]
		keys = append(keys, key)
		if old[0] == owner && !seen[key] {
			// One banner per host per refresh. Give input requests priority.
			if alert.count == 0 || slices.Index(states, p.State) < slices.Index(states, alert.pane.State) {
				alert.pane = p
			}
			alert.count++
		}
	}
	slices.Sort(keys)
	next = strings.Join(append([]string{owner}, keys...), ":")
	return alert, next
}

// Query only the selected local pane, after deduplication. SSH snapshots
// have no project or title, and remote pane IDs can collide with local IDs.
func desktopDetail(ctx context.Context, p Pane, showTitle bool) string {
	if !paneID.MatchString(p.ID) {
		return ""
	}
	// Bound the optional tmux query for both status jobs and the local
	// watch poller. Slow details should not suppress the basic alert.
	ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	format := "#{pane_id}\t#{pane_dead}\t#{s/[\r\n\t]/ /:pane_current_command}\t#{b;s/[\r\n\t]/ /:pane_current_path}"
	if showTitle {
		// A fixed window name can stand in for a missing task title.
		format += "\t#{s/[\r\n\t]/ /:pane_title}\t#{?automatic-rename,,#{s/[\r\n\t]/ /:window_name}}"
		if p.Agent == "agy" {
			format += "\t#{pane_pid}:#{@tn_session}\t#{" + paneOption + "}"
		}
	}
	raw, err := tmux(ctx, "display-message", "-p", "-t", p.ID, format)
	fields := strings.SplitN(strings.TrimSuffix(string(raw), "\n"), "\t", 8)
	if err != nil || ctx.Err() != nil || len(fields) < 4 || fields[0] != p.ID || fields[1] != "0" ||
		!agentCommand(p.Agent, strings.TrimPrefix(filepath.Base(fields[2]), "-")) {
		return ""
	}
	project := filepath.Base(strings.TrimSpace(fields[3]))
	if project == "." || project == "/" {
		project = ""
	}
	if !showTitle || len(fields) < 5 {
		return desktopField(project, 30)
	}
	title := fields[4]
	if p.Agent == "agy" {
		// A single foreground process can switch conversations between
		// polls. Check the event before using any title from this pane.
		if len(fields) != 8 || !matchesAgyAlert(p, fields[2], fields[7]) {
			return desktopField(project, 30)
		}
		identity := currentSessionIdentity(fields[6], fields[2])
		if id, ok := strings.CutPrefix(identity, "agy:"); ok {
			if name := agyTitle(ctx, id); name != "" {
				title = name
			}
		}
	}
	host, _ := os.Hostname()
	if title == host || title == strings.TrimSuffix(host, ".local") {
		title = ""
	}
	var index codexTitles
	if p.Agent == "codex" && (strings.Contains(title, " | ") || titleID.MatchString(title)) {
		index.load()
	}
	task := index.paneTitle(p.Agent, "", title, "")
	var window string
	if len(fields) >= 6 {
		window = strings.TrimSpace(fields[5])
		if window == p.Agent || window == filepath.Base(fields[2]) || strings.Trim(window, "0123456789.:") == "" {
			window = ""
		}
	}
	return desktopSubtitle(project, task, window)
}

func matchesAgyAlert(p Pane, command, record string) bool {
	rest, ok := strings.CutPrefix(record, "agy:"+p.State+":")
	cmd, _, _ := strings.Cut(rest, ":")
	return ok && cmd == command && (p.State != "done" || digest([]byte(record)) == p.completion)
}

// Compare full names before applying the different display widths.
func desktopSubtitle(project, task, window string) string {
	project = clean(project)
	if task == "" || task == project {
		task = clean(window)
	}
	if task == "" || task == project {
		return desktopField(project, 30)
	}
	task = desktopField(task, 48)
	if project == "" {
		return task
	}
	return desktopField(project, 30) + " · " + task
}

// Bound combining marks as well as visible width. OSC 777 uses semicolons
// between fields, and no user-supplied control byte may terminate an OSC.
func desktopField(s string, width int) string {
	s = fmt.Sprintf("%.*s", width*2, strings.TrimSpace(s))
	return clipTitle(strings.ReplaceAll(clean(s), ";", "；"), width)
}

// watch runs outside tmux and cannot use its protocol override. Only use
// rich iTerm2 notifications when the matching version confirms support.
func watchNotificationTerm() string {
	for _, key := range []string{"TERM_PROGRAM", "LC_TERMINAL"} {
		name := strings.ToLower(os.Getenv(key))
		if strings.Contains(name, "warp") {
			return "warp"
		}
		if strings.Contains(name, "iterm") {
			var major, minor int
			if n, _ := fmt.Sscanf(os.Getenv(key+"_VERSION"), "%d.%d", &major, &minor); n == 2 {
				if major > 3 || major == 3 && minor >= 5 {
					return "iterm"
				}
				return "osc9"
			}
		}
	}
	return "osc9"
}

func (a desktopAlert) sequence(ctx context.Context, host, terminal string, local, showTitle bool) string {
	if a.count == 0 {
		return ""
	}
	p := a.pane
	label := desktopLabels[p.State]
	title := label.icon + " " + desktopAgents[p.Agent] + " · " + tr(label.text)
	if a.count > 1 {
		title += fmt.Sprintf(tr(" (%d total)"), a.count)
	}
	var detail string
	if local {
		detail = desktopDetail(ctx, p, showTitle)
	}
	location := "🖥 " + desktopField(host, 32)
	term := strings.ToLower(terminal)
	if strings.Contains(term, "iterm") {
		encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
		data := "\x1b]1337;Notification=title=" + encode(title)
		if detail != "" {
			data += ";subtitle=" + encode(detail)
		}
		return data + ";message=" + encode(location) + "\a"
	}
	body := location
	if detail != "" {
		body = detail + "  " + location
	}
	if strings.Contains(term, "warp") {
		return "\x1b]777;notify;" + title + ";" + body + "\a"
	}
	return "\x1b]9;" + title + "  " + body + "\a"
}

func desktopKey(path string) string { return "@tn_desktop_" + filepath.Base(path) }

var desktopRecord = regexp.MustCompile(`^[0-9]+(:[a-f0-9]{32})*(-[0-9]+-[0-9]+)?$`)

// Claim the change in the tmux command queue before writing the banner.
// Overlapping status jobs reading the same record must not both notify.
func claimDesktop(ctx context.Context, c tabClient, prev, next string) bool {
	if prev == next || prev != "" && !desktopRecord.MatchString(prev) ||
		next != "" && !desktopRecord.MatchString(next) {
		return false
	}
	key := desktopKey(c.tty)
	action := "set-option -gu " + key
	if next != "" {
		action = "set-option -g " + key + " " + next
	}
	out, err := tmux(ctx, "if-shell", "-F", "-t", c.session+":",
		"#{==:#{"+key+"},"+prev+"}", action, "display-message -p changed")
	return err == nil && len(out) == 0
}

func writeSignals(ctx context.Context, tty io.StringWriter, c tabClient, prev, record, data, banner string) bool {
	// Keep the confirmed baseline plus a unique token until the write
	// completes. A late rollback cannot undo another job's delivery.
	base, _, _ := strings.Cut(prev, "-")
	var pending string
	if banner != "" {
		pending = fmt.Sprintf("%s-%d-%d", base, time.Now().UnixNano(), os.Getpid())
		if !claimDesktop(ctx, c, prev, pending) {
			banner = ""
		}
	}
	if data == "" && banner == "" {
		return false
	}
	n, err := tty.WriteString(data + banner)
	sent := err == nil && n == len(data)+len(banner)
	if banner != "" {
		if !sent {
			record = base
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 500*time.Millisecond)
		defer cancel()
		claimDesktop(cleanup, c, pending, record)
	}
	return sent
}
