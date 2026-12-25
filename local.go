package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var paneID = regexp.MustCompile(`^%[0-9]+$`)

type Pane struct {
	Session    string `json:"session"`
	Window     string `json:"window"`
	ID         string `json:"pane"`
	Agent      string `json:"agent"`
	State      string `json:"state"`
	completion string // Local identity of this Stop event. Never exported in snapshots.
	receipt    string // Pane's existing read receipt when this Stop was observed.
	agyStart   int    // First row to check when an earlier match can hide an active agent.
	agyRecord  string // Original Stop to recheck before capturing any rows.
}

type Snapshot struct {
	Panes []Pane `json:"panes"`
}

var escapedVariable = regexp.MustCompile(`\\(\$[A-Za-z_{])`)

func tmux(ctx context.Context, args ...string) ([]byte, error) {
	// Saved binding and hook strings were captured from tmux output.
	// Preserve the command listing itself for comparison with those strings.
	show := len(args) > 1 && args[0] == "show-options" &&
		slices.Contains([]string{"status-right", "@tn_binding", "@tn_detach"}, args[len(args)-1])
	if socket := os.Getenv("TMUX_NOTIFY_SOCKET"); socket != "" {
		args = append([]string{"-S", socket}, args...)
	}
	// Keep tab-separated output intact even under an SSH session with LANG=C.
	cmd := exec.CommandContext(ctx, "tmux", append([]string{"-u"}, args...)...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	// Undo the extra escaping added by tmux 3.4 when reading stored options.
	if err == nil && show && bytes.Contains(out, []byte(`\$`)) {
		probe, probeErr := tmux(ctx, "display-message", "-p", "$x")
		if probeErr != nil {
			return nil, probeErr
		}
		if string(probe) == "\\$x\n" {
			out = escapedVariable.ReplaceAll(out, []byte("$1"))
		}
	}
	return out, err
}

// Version-named native executables are accepted only when the installed
// agent resolves to that version. Codex is identified by its TUI command.
func agentCommand(agent, cmd string) bool {
	return cmd == agent || agent != "codex" && versionName.MatchString(cmd) && cmd == nativeVersion(agent)
}

func parsePanes(raw string) []Pane {
	panes := []Pane{}
	seen := make(map[string]bool)
	for _, line := range strings.Split(raw, "\n") {
		p, _ := parsePane(line)
		if p.Agent != "" && !seen[p.ID] {
			seen[p.ID] = true
			panes = append(panes, p)
		}
	}
	return panes
}

// Stop timestamps are nanoseconds, but tmux only reports whole seconds.
// Keep events in the startup second and distinguish undated legacy records.
func stopBeforeServer(stamp string, serverStart int64) (stale, timestamped bool) {
	ns, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return false, false
	}
	return serverStart > 0 && time.Unix(0, ns).Unix() < serverStart, true
}

// Keep the normalized title available for doctor without including it in snapshots.
func parsePane(line string) (Pane, string) {
	f := strings.SplitN(line, "\t", 7)
	if len(f) != 7 || !paneID.MatchString(f[0]) || f[1] != "0" {
		return Pane{}, ""
	}
	p := Pane{ID: f[0], Window: f[4], Session: f[5]}
	cmd := strings.TrimPrefix(filepath.Base(f[2]), "-")
	title, rest, _ := strings.Cut(f[6], "\t")
	read, start, _ := strings.Cut(rest, "\t")
	serverStart, err := strconv.ParseInt(start, 10, 64)
	if err != nil {
		serverStart = 0
	}
	if cmd == "codex" {
		p.Agent = "codex"
		p.State, p.completion = codexCompletion(title, serverStart)
		if f[3] == "plan" || p.State == "run" && codexMCPActive(f[3]) {
			p.State, p.completion = "wait", ""
		}
	} else {
		agent, value, _ := strings.Cut(f[3], ":")
		state, rest, _ := strings.Cut(value, ":")
		command, detail, _ := strings.Cut(rest, ":")
		// Also verify the recorded identity when reading options created by
		// older hooks, which could claim an unrelated foreground program.
		if agent != "codex" && events[agent] != nil && validState(state) && command == f[2] &&
			agentCommand(agent, cmd) {
			p.Agent, p.State = agent, state
			if state == "done" {
				if stale, _ := stopBeforeServer(detail, serverStart); stale {
					p.State = "idle"
				} else {
					p.completion = digest([]byte(f[3]))
				}
			}
		}
		if events[cmd] != nil && p.Agent != cmd {
			p.Agent, p.State = cmd, "unknown"
		}
	}
	if p.Agent == "agy" && p.State == "done" {
		// agy uses the title column for the first match and cursor position.
		var row, cursor, height int
		if _, err := fmt.Sscanf(title, "%d:%d:%d", &row, &cursor, &height); err == nil && row > 0 {
			if row > cursor+1 {
				p.State, p.completion = "run", ""
			} else if cursor+1 < height {
				p.agyStart = cursor + 1
				p.agyRecord = f[3]
			}
		}
	}
	if p.State == "done" {
		p.receipt = read
		if read != "" && read == p.completion {
			p.State = "idle"
		}
	}
	return p, title
}

func local(ctx context.Context) (Snapshot, error) {
	return localSession(ctx, "")
}

// Normalize status prefixes (including the microphone and spinner) before
// both the plan picker check and the Go title parser.
const paneStatusTitle = "#{s/[^a-zA-Z0-9 .|…-]/ /:pane_title}"

// Codex's post-turn plan picker can leave the title at Ready after Stop.
const codexPlanPrompt = "#{?#{m/ri:^[ .]*(Ready|Idle|Done|Completed)( |$)," + paneStatusTitle + "}," +
	"#{?#{C/r:^ *Implement this plan[?] *$}," +
	"#{C/r:^ *› [1-3][.] (Yes. (implement this plan|clear context and implement)|No. stay in Plan mode)},0},0}"

// Only a running title can mask an MCP prompt. Never scan completed output
// for forms. Keep the screen text in tmux and pass only positions to Go.
const codexMCPPrompt = "#{?#{m/ri:^[ .]*(Thinking|Working|Running|Generating|Compacting|Reviewing|Waiting|Waiting for background terminal) *([|]|$)," + paneStatusTitle + "}," +
	"#{cursor_y}:#{cursor_x}:#{?#{cursor_flag},-,#{pane_width}}:" + codexMCPFormat + ",}"

func codexMCPActive(signal string) bool {
	y, rest, _ := strings.Cut(signal, ":")
	x, rest, _ := strings.Cut(rest, ":")
	hiddenWidth, rows, _ := strings.Cut(rest, ":")
	footer := codexMCPFooter(rows)
	if footer == 0 {
		return false
	}
	// Inline forms can leave unused rows below them in a tall pane. On
	// the next row allow a newline or a full row of menu background with
	// the cursor hidden. Coordinates are zero-based, matches one-based.
	cursor, err := strconv.Atoi(y)
	padding := x == "0" || x == hiddenWidth
	return err == nil && cursor >= 0 && (cursor < footer || cursor == footer && padding)
}

// agy can stop the main turn while a background agent is still running.
// C returns only the first matching row (one-based), cursor_y is zero-based.
const agyAgentRow = "^ *(●|•|⏺) +Agent[(].+[)] +· +.+ +· +([0-9]+[hms])+ *$"
const agyDone = "#{m:agy:done:#{pane_current_command}:*,#{" + paneOption + "}:}"
const paneTitleOrAgy = "#{?" + agyDone + ",#{C/r:" + agyAgentRow + "}:#{cursor_y}:#{pane_height}," + paneStatusTitle + "}"

var agyAgentRows = regexp.MustCompile("(?m)" + agyAgentRow)
var agyStopRecord = regexp.MustCompile(`^agy:done:([a-zA-Z0-9./_-]+)(:[a-zA-Z0-9.+_-]*)?$`)

// Only an ambiguous first match needs a second query. Recheck the foreground
// record and cursor in tmux. Never read scrollback or use a paste buffer.
func checkAgyRows(ctx context.Context, p *Pane) {
	// Never interpolate arbitrary pane option text into a tmux format.
	record := agyStopRecord.FindStringSubmatch(p.agyRecord)
	p.agyRecord = ""
	if record == nil {
		p.State, p.completion, p.receipt = "unknown", "", ""
		return
	}
	guard := fmt.Sprintf("#{==:#{pane_dead}/#{cursor_y}/#{pane_current_command}/#{%s},0/%d/%s/%s}", paneOption, p.agyStart-1, record[1], record[0])
	capture := fmt.Sprintf("capture-pane -p -t %s -S %d", p.ID, p.agyStart)
	rows, err := tmux(ctx, "if-shell", "-F", "-t", p.ID, guard, capture)
	if err != nil || len(rows) == 0 {
		// The pane may have changed between queries. Don't announce a Stop.
		p.State = "unknown"
	} else if agyAgentRows.Match(rows) {
		p.State = "run"
	} else {
		return
	}
	p.completion, p.receipt = "", ""
}

// Codex uses thread records instead of pane hooks, so its otherwise unused
// hook column can carry prompt metadata without changing the receipt field.
const paneSignal = "#{?#{==:#{b:pane_current_command},codex}," +
	"#{?" + codexPlanPrompt + ",plan," + codexMCPPrompt + "},#{" + paneOption + "}}"

const paneFormat = "#{pane_id}\t#{pane_dead}\t#{pane_current_command}\t" + paneSignal + "\t#{window_index}.#{pane_index}\t#{session_name}\t" +
	paneTitleOrAgy + "\t#{@tn_read}\t#{start_time}"

func localSession(ctx context.Context, session string) (Snapshot, error) {
	raw, err := localPaneData(ctx, session, paneFormat)
	if err != nil {
		return Snapshot{}, err
	}
	return activeSnapshot(ctx, string(raw)), nil
}

func localPaneData(ctx context.Context, session, format string) ([]byte, error) {
	args := []string{"list-panes", "-F", format}
	if session == "" {
		args = append(args, "-a")
	} else {
		args = append(args, "-s", "-t", session)
	}
	raw, err := tmux(ctx, args...)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			msg := strings.TrimSpace(string(exit.Stderr))
			if strings.Contains(msg, "no server running") || strings.Contains(msg, "no sessions") ||
				(strings.Contains(msg, "error connecting to") && strings.Contains(msg, "No such file or directory")) {
				return nil, nil
			}
			return nil, fmt.Errorf("tmux: %s", msg)
		}
		return nil, err
	}
	return raw, nil
}

func activeSnapshot(ctx context.Context, raw string) Snapshot {
	panes := parsePanes(raw)
	if home, err := os.UserHomeDir(); err == nil {
		if b, err := os.ReadFile(filepath.Join(shareDir(home), "agents")); err == nil {
			active := strings.Split(strings.TrimSpace(string(b)), ",")
			panes = slices.DeleteFunc(panes, func(p Pane) bool { return !slices.Contains(active, p.Agent) })
		}
	}
	for i := range panes {
		if panes[i].agyStart > 0 {
			checkAgyRows(ctx, &panes[i])
		}
	}
	return Snapshot{Panes: panes}
}
