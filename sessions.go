package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// These records are private to the local machine. Never add conversation
// identifiers, launcher names or working directories to the SSH snapshot.
type sessionRecord struct {
	Session  string `json:"session"`
	Window   string `json:"window"`
	Dir      string `json:"dir"`
	Agent    string `json:"agent"`
	ID       string `json:"id"`
	Launcher string `json:"launcher,omitempty"`
	Home     string `json:"home,omitempty"`
}

type sessionSnapshot struct {
	Version int             `json:"version"`
	Layout  string          `json:"layout,omitempty"`
	Saved   time.Time       `json:"saved"`
	Panes   []sessionRecord `json:"panes"`
}

type sessionPane struct {
	Pane
	dir, cmd, title, identity string
	inMode                    bool
}

const sessionPaneFormat = paneFormat + "\t#{pane_in_mode}\t#{pane_pid}:#{@tn_session}\t#{s/[\r\n]/\t/:pane_current_path}"

func sessionPanes(ctx context.Context) ([]sessionPane, error) {
	raw, err := localPaneData(ctx, "", sessionPaneFormat)
	if err != nil {
		return nil, err
	}
	var panes []sessionPane
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.SplitN(line, "\t", 12)
		if len(f) != 12 || !paneID.MatchString(f[0]) || f[1] != "0" ||
			!windowPane.MatchString(f[4]) || clean(f[5]) != f[5] || !validSessionPath(f[11]) {
			continue
		}
		p, title := parsePane(strings.Join(f[:9], "\t"))
		identity := currentSessionIdentity(f[10], f[2])
		// A tmux server started before shell initialization may lack the
		// symlink used by the foreground hook to verify a native version.
		// Only trust the same live job and matching hook state here.
		if p.Agent == "" && identity != "" && versionName.MatchString(f[2]) {
			agent, detail, _ := strings.Cut(f[3], ":")
			state, rest, _ := strings.Cut(detail, ":")
			cmd, _, _ := strings.Cut(rest, ":")
			if cmd == f[2] && validState(state) && strings.HasPrefix(identity, agent+":") {
				p.Agent = agent
			}
		}
		panes = append(panes, sessionPane{p, f[11], f[2], title, identity, f[9] != "0"})
	}
	return panes, nil
}

func validSessionPath(path string) bool {
	return filepath.IsAbs(path) && clean(path) == path
}

// A title identifies a thread, not a launcher. Only a single registered
// launcher for the matching home can be inferred without guessing.
type sessionSources struct {
	primary   string
	launchers map[string]string
	agents    []string
	claudeDir string
}

func (s sessionSources) launcher(dir string) string {
	name := ""
	if samePath(dir, s.primary) {
		name = "codex"
	}
	for candidate, home := range s.launchers {
		if samePath(home, dir) {
			if name != "" || !validLauncher(candidate) {
				return ""
			}
			name = candidate
		}
	}
	return name
}

// Index only IDs, never open the conversations. An abbreviated ID must
// resolve uniquely across both the hook cache and all configured homes.
type threadHomes map[string][]string

func (s sessionSources) threads() (threadHomes, error) {
	ids := threadHomes{}
	dir, err := codexDir()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, f := range files {
		if f.Type().IsRegular() && threadID.MatchString(f.Name()) {
			ids[f.Name()] = nil
		}
	}
	dirs := []string{s.primary}
	for _, home := range s.launchers {
		if !slices.ContainsFunc(dirs, func(d string) bool { return samePath(d, home) }) {
			dirs = append(dirs, home)
		}
	}
	for _, home := range dirs {
		var index codexIndex
		path := filepath.Join(home, "session_index.jsonl")
		if err := index.load(path); err != nil {
			return nil, err
		}
		if index.info == nil {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				return nil, errorf("Cannot verify Codex session index in %s", home)
			}
		}
		for id := range index.names {
			ids[id] = append(ids[id], home)
		}
	}
	return ids, nil
}

func codexTitleID(title string) string {
	_, id, _ := strings.Cut(title, " | ")
	if m := titleID.FindStringSubmatch(id); m != nil {
		return m[1]
	}
	return ""
}

func (s sessionSources) identify(p sessionPane, ids threadHomes) sessionRecord {
	r := sessionRecord{Session: p.Session, Window: p.Window, Dir: p.dir, Agent: p.Agent}
	if p.Agent != "codex" {
		agent, id, _ := strings.Cut(p.identity, ":")
		if agent == p.Agent && threadID.MatchString(id) {
			r.ID = id
		}
		return r
	}
	id := codexTitleID(p.title)
	if id == "" {
		return r
	}
	if !threadID.MatchString(id) {
		prefix := id
		id = ""
		for full := range ids {
			if strings.HasPrefix(full, prefix) {
				if id != "" {
					return r
				}
				id = full
			}
		}
	}
	if id == "" {
		return r
	}
	switch homes := ids[id]; {
	case len(homes) == 1:
		r.Home = homes[0]
	case len(homes) == 0 && len(s.launchers) == 0:
		r.Home = s.primary
	default:
		return r
	}
	if r.Launcher = s.launcher(r.Home); r.Launcher != "" {
		r.ID = id
	}
	return r
}

func (s sessionSources) enabled(agent string) bool {
	return len(s.agents) == 0 || slices.Contains(s.agents, agent)
}

func (s sessionSources) save(out io.Writer, path, layout string, panes []sessionPane) error {
	snap := sessionSnapshot{Version: 1, Layout: layout, Saved: time.Now().UTC()}
	seen := map[string]bool{}
	var ids threadHomes
	var indexErr error
	for _, p := range panes {
		if p.Agent == "" || !s.enabled(p.Agent) || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		if p.Agent == "codex" && ids == nil {
			if indexErr == nil {
				ids, indexErr = s.threads()
				if indexErr != nil {
					fmt.Fprintln(out, indexErr)
				}
			}
			// An incomplete index makes Codex IDs ambiguous, but has no
			// bearing on the validated Claude and agy foreground hooks.
			if indexErr != nil {
				continue
			}
		}
		r := s.identify(p, ids)
		if r.ID == "" {
			fmt.Fprintf(out, tr("Skipped %s:%s (%s), missing or ambiguous session ID or launcher.\n"), p.Session, p.Window, p.Agent)
			continue
		}
		snap.Panes = append(snap.Panes, r)
	}
	if len(snap.Panes) == 0 {
		fmt.Fprintln(out, tr("No identifiable conversations. Previous save kept."))
		return nil
	}
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	if len(b)+1 > maxSnapshotBytes {
		return errorf("Session file is too large")
	}
	if err = replace(path, append(b, '\n'), 0600); err != nil {
		return err
	}
	fmt.Fprintf(out, tr("Saved %d conversations.\n"), len(snap.Panes))
	return nil
}

func loadSessions(path string) (sessionSnapshot, error) {
	var snap sessionSnapshot
	fi, err := os.Lstat(path)
	if err != nil {
		return snap, err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > maxSnapshotBytes {
		return snap, errorf("Expected a private session file (0600)")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return snap, err
	}
	if json.Unmarshal(b, &snap) != nil || snap.Version != 1 || len(snap.Panes) == 0 || snap.Saved.IsZero() {
		return snap, errorf("Invalid session file")
	}
	for _, r := range snap.Panes {
		if !threadID.MatchString(r.ID) || !validSessionPath(r.Dir) || !windowPane.MatchString(r.Window) ||
			r.Session == "" || clean(r.Session) != r.Session || !slices.Contains(agentNames, r.Agent) ||
			(r.Agent == "codex" && (!validSessionPath(r.Home) || r.Launcher != "codex" && !validLauncher(r.Launcher))) ||
			(r.Agent != "codex" && (r.Home != "" || r.Launcher != "")) {
			return snap, errorf("Invalid session file")
		}
	}
	return snap, nil
}

// tmux-resurrect's last symlink points to a timestamped layout. Pair
// automatic restores with that file without reading any saved command lines.
func resurrectLayout(ctx context.Context, home string) (string, error) {
	raw, err := tmux(ctx, "show-options", "-gqv", "@resurrect-dir")
	if err != nil {
		return "", err
	}
	dir := strings.TrimSuffix(string(raw), "\n")
	if dir == "" {
		dir = filepath.Join(home, ".tmux", "resurrect")
		if fi, e := os.Stat(dir); e != nil || !fi.IsDir() {
			data := os.Getenv("XDG_DATA_HOME")
			if data == "" {
				data = filepath.Join(home, ".local", "share")
			}
			dir = filepath.Join(data, "tmux", "resurrect")
		}
	}
	host, _ := os.Hostname()
	dir = strings.NewReplacer("$HOME", home, "$HOSTNAME", host, "~", home).Replace(dir)
	last := filepath.Join(dir, "last")
	target, err := os.Readlink(last)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(last)
	if err != nil {
		return "", err
	}
	return digest([]byte(fmt.Sprintf("%s/%s:%d:%d", dir, target, info.Size(), info.ModTime().UnixNano()))), nil
}

// Manual saves must not detach a layout from its automatic snapshot.
func latestSessions(base string, auto bool) (sessionSnapshot, error) {
	snap, err := loadSessions(base + ".auto.json")
	if auto || err != nil && !os.IsNotExist(err) {
		return snap, err
	}
	manual, e := loadSessions(base + ".json")
	if e != nil && !os.IsNotExist(e) {
		return manual, e
	}
	if e == nil && manual.Saved.After(snap.Saved) {
		return manual, nil
	}
	return snap, err
}

func sessionsCommand(ctx context.Context, args []string, out io.Writer) error {
	auto, dry := false, false
	switch {
	case len(args) == 1 && slices.Contains([]string{"save", "list", "restore"}, args[0]):
	case slices.Equal(args, []string{"restore", "--dry-run"}):
		dry = true
	case len(args) == 2 && args[1] == "--resurrect" && slices.Contains([]string{"prepare", "save", "restore"}, args[0]):
		auto = true
	default:
		return errorf("Use sessions save, sessions list or sessions restore [--dry-run]")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if args[0] == "prepare" {
		return prepareRestore(ctx)
	}
	// Consume the one-shot baseline even if the layout or snapshot has
	// disappeared. Never leave previous titles available to a later restore.
	var existing map[string]priorPane
	if auto && args[0] == "restore" {
		var err error
		existing, err = existingPanes(ctx)
		if err != nil {
			return err
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	socket, err := tmux(ctx, "display-message", "-p", "#{socket_path}")
	if err != nil {
		return err
	}
	base := filepath.Join(shareDir(home), "sessions", digest(socket))
	var layout string
	if auto {
		layout, err = resurrectLayout(ctx, home)
		if err != nil {
			return err
		}
	}
	sources, err := loadSessionSources(home)
	if err != nil {
		return err
	}
	if args[0] == "save" {
		panes, err := sessionPanes(ctx)
		if err != nil {
			return err
		}
		if auto {
			base += ".auto"
		}
		return sources.save(out, base+".json", layout, panes)
	}
	snap, err := latestSessions(base, auto)
	if os.IsNotExist(err) {
		// Older snapshots remain at their original paths until a new save.
		snap, err = latestSessions(filepath.Join(oldShareDir(home), "sessions", digest(socket)), auto)
	}
	if os.IsNotExist(err) {
		fmt.Fprintln(out, tr("No saved conversations for this tmux server."))
		return nil
	}
	if err != nil {
		return err
	}
	if args[0] == "list" {
		fmt.Fprintln(out, snap.Saved.Local().Format(time.RFC3339))
		for _, r := range snap.Panes {
			name := r.Agent
			if r.Launcher != "" {
				name = r.Launcher
			}
			fmt.Fprintf(out, "%s:%s  %s  %s\n", r.Session, r.Window, name, r.Dir)
		}
		return nil
	}
	if auto && layout != snap.Layout {
		return errorf("The saved conversations belong to a different tmux layout. Skipping automatic restore.")
	}
	return sources.restore(ctx, out, snap, existing, dry)
}
