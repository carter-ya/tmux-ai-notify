package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed examples/tmux.conf
var snippet string

const defaultTabMode = "emoji"

var agentNames = []string{"codex", "claude", "agy"}
var installTabModes = []string{"auto", "dot", "color", "title", "emoji", "off"}
var codexShellFiles = []string{"zshrc", "bashrc", "bash_profile", "bash_login", "profile"}

func selectAgents(ctx context.Context, request string, installed []string, in io.Reader, out io.Writer, menu *installMenu) ([]string, error) {
	var available []string
	for _, agent := range agentNames {
		if _, err := exec.LookPath(agent); err == nil {
			available = append(available, agent)
		}
	}
	if request == "" {
		if len(available) == 0 && (menu == nil || len(installed) == 0) {
			fmt.Fprintln(out, tr("No supported agents found. Configuration unchanged."))
			return nil, nil
		}
		if fd, ok := pickerTerminal(in, out); ok {
			selected, err := pickAgents(ctx, fd, out, available, installed, menu)
			if err == nil && len(selected) == 0 && (menu == nil || !menu.confirmed) {
				fmt.Fprintln(out, tr("Canceled. Configuration unchanged."))
			}
			return selected, err
		}
		for i, name := range available {
			fmt.Fprintf(out, "  %d. %s\n", i+1, agentLabels[name])
		}
		fmt.Fprint(out, tr("Choose agents by number or command, separated by commas (all selects all, Enter cancels) > "))
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		request = strings.TrimSpace(line)
		if request == "" {
			fmt.Fprintln(out, tr("Canceled. Configuration unchanged. For scripts, use --agents codex,claude"))
			return nil, nil
		}
	}
	if request == "all" {
		request = strings.Join(agentNames, ",")
	}
	var selected []string
	for _, name := range strings.FieldsFunc(request, func(r rune) bool { return strings.ContainsRune(",， \t", r) }) {
		if n, err := strconv.Atoi(name); err == nil && n >= 1 && n <= len(available) {
			name = available[n-1]
		}
		if !slices.Contains(agentNames, name) {
			return nil, errorf("unknown agent %q, choose codex, claude or agy", name)
		}
		if !slices.Contains(available, name) {
			fmt.Fprintln(out, setupStream(out).paint("33", fmt.Sprintf(tr("Skipping %s because it is missing from PATH."), name)))
			continue
		}
		if !slices.Contains(selected, name) {
			selected = append(selected, name)
		}
	}
	return selected, nil
}

type ownedFile struct {
	Path     string
	Original []byte
	Existed  bool
	Digest   string
}

type manifest struct {
	Version    int
	AppVersion string `json:",omitempty"`
	Tab        string
	Mouse      bool   `json:",omitempty"`
	Desktop    string `json:",omitempty"`
	Sessions   string `json:",omitempty"`
	Language   string `json:",omitempty"`
	Agents     []string
	Files      map[string]ownedFile
	Launchers  map[string]string `json:",omitempty"`
	Integrity  string            `json:",omitempty"`
	TPM        bool              `json:",omitempty"`
}

type change struct {
	checkSessionOrder bool
	kind              string
	path              string
	old, next         []byte
	mode              os.FileMode
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func readChange(path string) (change, error) {
	c := change{path: path, mode: 0600}
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if !fi.Mode().IsRegular() {
		return c, errorf("%s is not a regular file and was left unchanged", path)
	}
	c.mode = fi.Mode().Perm()
	c.old, err = os.ReadFile(path)
	return c, err
}

func replace(path string, data []byte, mode os.FileMode) error {
	if data == nil {
		return os.Remove(path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmux-ai-notify-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func same(a, b []byte) bool { return (a == nil) == (b == nil) && bytes.Equal(a, b) }

func (c change) checkUnchanged() error {
	curr, err := readChange(c.path)
	if err != nil {
		return err
	}
	if !same(curr.old, c.old) {
		return errorf("another process modified %s, please retry", c.path)
	}
	return nil
}

// Check even unchanged entries (notably install.json on a reinstall).
// Roll back preceding writes on failure. A nil slice means an absent path.
func commit(changes []change) error {
	var applied []change
	for _, c := range changes {
		err := c.checkUnchanged()
		if err == nil {
			if same(c.old, c.next) {
				continue
			}
			err = replace(c.path, c.next, c.mode)
		}
		if err != nil {
			for i := len(applied) - 1; i >= 0; i-- {
				a := applied[i]
				now, checkErr := readChange(a.path)
				if checkErr != nil || !same(now.old, a.next) {
					err = errors.Join(err, errorf("%s changed again before rollback, keeping the latest contents", a.path))
					continue
				}
				err = errors.Join(err, replace(a.path, a.old, a.mode))
			}
			return err
		}
		applied = append(applied, c)
	}
	return nil
}

func shareDir(home string) string { return filepath.Join(home, ".local", "share", appName) }

func configPaths(home string) map[string]string {
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(home, ".codex")
	}
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(home, ".claude")
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	zsh := os.Getenv("ZDOTDIR")
	if zsh == "" {
		zsh = home
	}
	rc := filepath.Join(home, ".tmux.conf")
	alt := filepath.Join(xdg, "tmux", "tmux.conf")
	if _, err := os.Stat(rc); os.IsNotExist(err) {
		if fileExists(alt) {
			rc, alt = alt, rc
		}
	}
	return map[string]string{
		"tmux":         rc,
		"tmuxAlt":      alt,
		"binary":       filepath.Join(home, ".local", "bin", appName),
		"snippet":      filepath.Join(shareDir(home), "tmux.conf"),
		"agents":       filepath.Join(shareDir(home), "agents"),
		"language":     filepath.Join(shareDir(home), "language"),
		"codex":        filepath.Join(codex, "hooks.json"),
		"title":        filepath.Join(codex, "config.toml"),
		"zshrc":        filepath.Join(zsh, ".zshrc"),
		"bashrc":       filepath.Join(home, ".bashrc"),
		"bash_profile": filepath.Join(home, ".bash_profile"),
		"bash_login":   filepath.Join(home, ".bash_login"),
		"profile":      filepath.Join(home, ".profile"),
		"claude":       filepath.Join(claude, "settings.json"),
		"agy":          filepath.Join(home, ".gemini", "config", "hooks.json"),
	}
}

// tmux normally starts a login shell. Bash reads only the first available
// profile, which may or may not source .bashrc. Do not shadow an existing one.
func codexStartupFiles(ctx context.Context, paths map[string]string) []string {
	shell := os.Getenv("SHELL")
	if raw, err := tmux(ctx, "show-options", "-gv", "default-shell"); err == nil && len(raw) > 0 {
		shell = strings.TrimSpace(string(raw))
	}
	switch filepath.Base(shell) {
	case "zsh":
		return []string{"zshrc"}
	case "bash":
		for _, key := range []string{"bash_profile", "bash_login", "profile"} {
			if _, err := os.Lstat(paths[key]); !os.IsNotExist(err) || key == "profile" {
				return []string{"bashrc", key}
			}
		}
	}
	return nil
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }

// Replay the installed version before migrating. A user edit may look just
// like an old block (e.g. removing the Bash login guard or the spinner).
func (r ownedFile) legacyCodexBlock(kind string) string {
	// v0.3.0 omitted the spinner that enables Action Required titles.
	// Earlier Bash installs used the same unguarded block as Zsh.
	for _, block := range []string{codexBlock(kind), codexShellBlock} {
		old := strings.Replace(block, `\"spinner\",`, "", 1)
		applied, err := editBlock(r.Original, old, false)
		if err == nil && digest(applied) == r.Digest {
			return old
		}
	}
	return ""
}

func (m *manifest) plan(kind, path, exe string, remove bool) (change, error) {
	return m.planFrom(kind, path, exe, remove, "")
}

func (m *manifest) planFrom(kind, path, exe string, remove bool, oldExe string) (c change, err error) {
	record, owned := m.Files[kind]
	if owned {
		if !remove && path != record.Path {
			return change{}, errorf("the %s configuration path changed from %s to %s, uninstall before selecting it again", kind, record.Path, path)
		}
		path = record.Path
	}
	if !filepath.IsAbs(path) {
		return change{}, errorf("expected an absolute path for %s", path)
	}
	c, err = readChange(path)
	if err != nil {
		return c, err
	}
	if remove && (c.old == nil || digest(c.old) == record.Digest) {
		if c.old != nil && record.Existed {
			c.next = record.Original
		}
		return c, nil
	}
	if oldExe != "" && owned && !dedicatedFile(kind) {
		// Plan against the translated config but compare and roll back
		// against the actual bytes read from disk.
		actual := c.old
		c.old, err = m.renameShared(kind, actual, record.Original, oldExe)
		if err != nil {
			return c, err
		}
		if record.Digest == digest(actual) {
			record.Digest = digest(c.old)
		}
		defer func() { c.old = actual }()
	}
	if !owned {
		record = ownedFile{Path: path, Original: c.old, Existed: c.old != nil}
	}
	target := kind
	if strings.HasPrefix(kind, "codex:") {
		target = "codex"
	}
	switch target {
	case "binary", "snippet", "agents", "language":
		if remove {
			return c, errorf("%s was modified and left untouched, move it aside before uninstalling", path)
		}
		if kind == "binary" {
			var src string
			src, err = os.Executable()
			if err == nil {
				c.next, err = os.ReadFile(src)
			}
			if c.old == nil {
				c.mode = 0755
			}
		} else if kind == "snippet" {
			config := strings.Replace(snippet, "@tn_tab "+defaultTabMode, "@tn_tab "+m.Tab, 1)
			if m.Desktop != "" {
				config = strings.Replace(config, "@tn_notify off", "@tn_notify "+m.Desktop, 1)
			}
			if m.Mouse {
				config = strings.Replace(config, "manage_mouse=keep", "manage_mouse=on", 1)
			}
			if m.Sessions != "" {
				config = strings.Replace(config, "sessions=inherit", "sessions="+m.Sessions, 1)
			}
			if m.TPM {
				config = "# tmux-ai-notify TPM " + appVersion + "\n" + config
			}
			c.next = []byte(config)
		} else if kind == "language" {
			c.next = []byte(m.Language + "\n")
		} else {
			c.next = []byte(strings.Join(m.Agents, ",") + "\n")
		}
		if c.old != nil && !same(c.old, c.next) && (!owned || record.Digest != digest(c.old)) {
			return c, errorf("%s differs from the managed version and was left unchanged", path)
		}
		// These are dedicated installation files, not shared configuration.
		record.Original = nil
		record.Existed = false
	case "tmux":
		c.next, err = editTmux(c.old, remove)
		if err == nil && !remove && m.Sessions == "on" {
			c.next, c.checkSessionOrder = beforeSessionPlugins(c.next)
		}
	case "zshrc", "bashrc", "bash_profile", "bash_login", "profile":
		block := codexBlock(kind)
		switch {
		case !owned:
			c.next, err = editBlock(c.old, block, false)
		case remove:
			if previous := record.legacyCodexBlock(kind); previous != "" {
				block = previous
			}
			c.next, err = editBlock(c.old, block, remove)
		default:
			// Migrate an intact legacy block without claiming later user edits.
			c.next = c.old
			previous := record.legacyCodexBlock(kind)
			if previous != "" && bytes.Contains(c.old, []byte(previous)) {
				c.next = bytes.Replace(c.old, []byte(previous), []byte(block), 1)
				var applied []byte
				applied, err = editBlock(record.Original, block, false)
				record.Digest = digest(applied)
			}
		}
		if err == nil && (!owned || remove) {
			for _, name := range launcherNames(m.Launchers) {
				c.next, err = editLauncher(c.next, kind, name, remove)
				if err != nil {
					break
				}
			}
		}
	case "title":
		// Only older installations own a global Codex title. New installs
		// pass the override at launch and never read the user's config.toml.
		c.next, err = editTitle(c.old, record.Original, true)
	case "codex", "claude", "agy":
		op := installHooks
		if remove {
			op = removeHooks
		}
		c.next, err = editHooks(c.old, record.Original, target, exe, op)
	default:
		return c, errorf("unknown installation entry %s", kind)
	}
	if err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if !remove {
		// Never claim edits made after installation as part of the original backup.
		if !owned || record.Digest == digest(c.old) || dedicatedFile(kind) {
			record.Digest = digest(c.next)
		}
		if owned || target == "codex" || !same(c.old, c.next) || dedicatedFile(kind) {
			m.Files[kind] = record
		}
	}
	return c, nil
}

func readInstallation(home string) (manifest, change, error) {
	return readRecord(shareDir(home))
}

func readRecord(dir string) (manifest, change, error) {
	state, err := readChange(filepath.Join(dir, "install.json"))
	if err != nil {
		return manifest{}, state, err
	}
	m := manifest{Version: 2, Tab: defaultTabMode, Files: map[string]ownedFile{}}
	if state.old != nil {
		m = manifest{}
		if err := json.Unmarshal(state.old, &m); err != nil {
			return manifest{}, state, errorf("invalid installation record %s, restore the original record (%w)", state.path, err)
		}
	}
	return m, state, nil
}

func loadInstallation(home string, paths map[string]string, remove bool) (manifest, change, error) {
	return loadRecord(shareDir(home), paths, remove)
}

func loadRecord(dir string, paths map[string]string, remove bool) (manifest, change, error) {
	m, state, err := readRecord(dir)
	if err != nil {
		return manifest{}, state, err
	}
	if state.old != nil {
		// A new ~/.tmux.conf can shadow the original XDG config. Uninstall
		// may still clean that known path without touching the new file.
		if remove && m.Files["tmux"].Path == paths["tmuxAlt"] {
			paths["tmux"] = paths["tmuxAlt"]
		}
		if err := m.validate(paths); err != nil {
			return manifest{}, state, errorf("invalid installation record %s, restore the original record (%w)", state.path, err)
		}
	}
	return m, state, nil
}

func (m *manifest) saveInstallation(paths map[string]string, state change) (change, error) {
	m.Integrity = m.checksum()
	if err := m.validate(paths); err != nil {
		return state, err
	}
	var err error
	state.next, err = json.Marshal(m)
	state.kind = "state"
	return state, err
}

func setup(ctx context.Context, args []string) error {
	return setupWithInput(ctx, args, os.Stdin)
}

func setupWithInput(ctx context.Context, args []string, in io.Reader) error {
	remove := args[0] == "uninstall"
	flags := commandFlags(args[0])
	var request, mode, mouse, desktop, sessions string
	var upgrade, tpm bool
	if !remove {
		flags.BoolVar(&tpm, "tpm", false, tr("let TPM load the plugin instead of adding a source line to tmux.conf"))
		flags.BoolVar(&upgrade, "upgrade", false, tr("upgrade only installed agents still on PATH"))
		flags.StringVar(&request, "agents", "", tr("comma-separated agent names or all, omit to select interactively"))
		flags.StringVar(&mouse, "mouse", "", tr("on enables global mouse mode and status bar clicks (older tmux versions lose default binding notes), keep preserves tmux settings"))
		flags.StringVar(&desktop, "desktop", "", tr("desktop notifications (off, on for project name, title to include task titles)"))
		flags.StringVar(&sessions, "sessions", "", tr("resume AI conversations with tmux-resurrect (on or off)"))
		flags.StringVar(&mode, "tab", "", tr("auto, emoji, color, dot, title, off"))
	}
	dry := flags.Bool("dry-run", false, tr("preview changes without writing files"))
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errorf("unexpected arguments %q", flags.Args())
	}
	if upgrade && request != "" {
		return errorf("--upgrade and --agents cannot be used together")
	}
	if mode != "" && !slices.Contains(installTabModes, mode) {
		return errorf("unknown tab mode %q", mode)
	}
	if desktop != "" && desktop != "off" && desktop != "on" && desktop != "title" {
		return errorf("unknown desktop mode %q, choose on, title or off", desktop)
	}
	if mouse != "" && mouse != "on" && mouse != "keep" {
		return errorf("unknown mouse mode %q, use --mouse on or --mouse keep", mouse)
	}
	if sessions != "" && sessions != "on" && sessions != "off" {
		return errorf("unknown session restore mode %q, use --sessions on or --sessions off", sessions)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	paths := configPaths(home)
	m, state, err := loadInstallation(home, paths, remove)
	if err != nil {
		return err
	}
	var oldExe string
	var previousPaths map[string]string
	newState := state
	if state.old == nil {
		previousPaths = oldPaths(home)
		old, saved, err := loadRecord(oldShareDir(home), previousPaths, remove)
		if err != nil {
			return err
		}
		if saved.old != nil {
			m, state, oldExe = old, saved, previousPaths["binary"]
			if remove {
				paths = previousPaths
			} else {
				// validate populated paths for registered Codex homes.
				for _, key := range extraHookKeys(m.Launchers, previousPaths) {
					paths[key] = previousPaths[key]
				}
				for _, kind := range []string{"binary", "snippet", "agents", "language"} {
					if _, err := os.Lstat(paths[kind]); !os.IsNotExist(err) {
						return errorf("%s differs from the managed version and was left unchanged", paths[kind])
					}
				}
			}
		}
	}
	// A regular settings change or upgrade keeps the existing loader.
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "tpm" {
			m.TPM = tpm
		}
	})
	previousVersion := m.AppVersion
	previousMouse := m.Mouse
	var info mouseInfo
	if upgrade {
		if state.old == nil {
			if err := checkOrphans(paths); err != nil {
				return err
			}
			return errorf("tmux-ai-notify is not installed, run the installer again without --upgrade")
		}
		request = strings.Join(m.Agents, ",")
	}
	var selected []string
	if !remove {
		var menu *installMenu
		if _, ok := pickerTerminal(in, os.Stdout); ok && request == "" && mode == "" && mouse == "" && desktop == "" && sessions == "" {
			info = inspectMouse(ctx)
			plugins := inspectSessions(ctx, home)
			menu = &installMenu{
				tab: m.Tab, desktop: m.Desktop, mouse: m.Mouse, preview: *dry,
				sessions: plugins.enabled(m.Sessions), plugins: plugins,
				offerMouse: m.Mouse || info.needsChoice(), legacyMouse: info.legacy,
			}
		} else if *dry {
			info = inspectMouse(ctx)
		}
		settingsOnly := sessions != "" && request == "" && state.old != nil
		if upgrade && m.TPM && oldExe == "" {
			// A tmux server can have a narrower PATH than the user's shell.
			// Even when no agents are visible, update the binary and snippet.
			settingsOnly = true
			for _, a := range m.Agents {
				if _, err := exec.LookPath(a); err == nil {
					selected = append(selected, a)
				}
			}
		}
		if !settingsOnly {
			selected, err = selectAgents(ctx, request, m.Agents, in, os.Stdout, menu)
			if err != nil || len(selected) == 0 && !(upgrade && oldExe != "") && (menu == nil || !menu.confirmed) {
				return err
			}
		}
		if menu != nil && menu.confirmed && menu.language != "" {
			m.Language = menu.language
			installLanguage = menu.language
			defer func() { installLanguage = "" }()
		}
		if _, err := exec.LookPath("tmux"); err != nil {
			return errorf("install tmux first, configuration unchanged")
		}
		if menu != nil && menu.confirmed {
			m.Tab, m.Desktop, m.Mouse = menu.tab, menu.desktop, menu.mouse
			if menu.sessions != menu.plugins.enabled(m.Sessions) {
				sessions = "off"
				if menu.sessions {
					sessions = "on"
				}
			}
		}
		if sessions != "" {
			m.Sessions = sessions
		}
		if mouse != "" {
			m.Mouse = mouse == "on"
		}
		if desktop != "" {
			m.Desktop = desktop
			if desktop == "off" {
				m.Desktop = ""
			}
		}
		// Another terminal may have installed or removed the files during selection.
		if err := state.checkUnchanged(); err != nil {
			return err
		}
	}
	if state.old == nil {
		if err := checkOrphans(paths); err != nil {
			return err
		}
		if remove {
			fmt.Println(tr("No installation record found. Nothing to uninstall."))
			return nil
		}
	}
	if mode != "" {
		m.Tab = mode
	}
	var retire []change
	if oldExe != "" && !remove {
		retire, err = m.retireOld(previousPaths, state)
		if err != nil {
			return err
		}
		state = newState
		// All registered hooks reference the old binary, including agents
		// temporarily missing from PATH and non-default Codex homes.
		for _, a := range m.Agents {
			if !slices.Contains(selected, a) {
				selected = append(selected, a)
			}
		}
	}
	kinds := []string{"binary", "snippet", "agents"}
	// Only an explicit switch from standalone to TPM needs to edit the
	// user's config. Retire that managed block in the same transaction.
	_, ownsConfig := m.Files["tmux"]
	if !m.TPM || ownsConfig {
		kinds = append(kinds, "tmux")
	}
	if m.Language != "" {
		kinds = append(kinds, "language")
	}
	for _, a := range selected {
		kinds = append(kinds, a)
		if !slices.Contains(m.Agents, a) {
			m.Agents = append(m.Agents, a)
		}
		if a == "codex" {
			kinds = append(kinds, extraHookKeys(m.Launchers, paths)...)
			startup := codexStartupFiles(ctx, paths)
			if len(startup) == 0 {
				fmt.Fprintln(os.Stderr, tr("Neither Zsh nor Bash was detected. In tmux, run codex -c 'tui.terminal_title=[\"spinner\",\"status\",\"thread-id\"]'."))
			}
			// A new .bash_profile may still source a previously active
			// .profile. Upgrade those managed blocks too.
			for _, key := range codexShellFiles {
				record, owned := m.Files[key]
				if !owned && slices.Contains(startup, key) || owned && (oldExe != "" || record.legacyCodexBlock(key) != "") {
					kinds = append(kinds, key)
				}
			}
			if _, owned := m.Files["title"]; owned {
				kinds = append(kinds, "title")
			}
		}
	}
	if remove {
		kinds = extraHookKeys(m.Launchers, paths)
		for _, k := range append([]string{"tmux", "title", "codex", "claude", "agy", "language", "agents", "snippet", "binary"}, codexShellFiles...) {
			if _, ok := m.Files[k]; ok {
				kinds = append(kinds, k)
			}
		}
	}
	out := setupStream(os.Stdout)
	tmuxConfig := change{path: paths["tmux"]}
	var changes []change
	for _, kind := range kinds {
		retireFile := kind == "title" || kind == "tmux" && m.TPM
		c, err := m.planFrom(kind, paths[kind], paths["binary"], remove || retireFile, oldExe)
		if err != nil {
			return err
		}
		if kind == "tmux" {
			tmuxConfig = c
			if c.checkSessionOrder {
				out.sessionOrderPath = c.path
			}
		}
		c.kind = kind
		changes = append(changes, c)
		if retireFile {
			delete(m.Files, kind)
		}
	}
	if !remove {
		m.Version = 2
		m.AppVersion = appVersion
		state, err = m.saveInstallation(paths, state)
		if err != nil {
			return err
		}
	}
	state.kind = "state"
	changes = append(changes, state)
	changes = append(changes, retire...)
	if *dry {
		out.preview(home, changes)
		if !remove {
			out.plugins = inspectSessionSetup(ctx, home, m.Sessions, tmuxConfig)
			out.features(m, info, true)
		}
		return nil
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = commit(changes); err != nil {
		return err
	}
	live, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if _, err := tmux(live, "list-sessions", "-F", "#{session_id}"); err == nil {
		if oldExe != "" && !remove {
			unloadCommands(live)
		} else if !remove && previousMouse && !m.Mouse {
			unloadMouse(live)
		}
		if remove {
			unload(live)
		} else if _, err = tmux(live, "source-file", paths["snippet"]); err != nil {
			fmt.Fprintln(os.Stderr, tr("Configuration saved but tmux could not load it. Check your tmux version."))
		} else if snapshot, err := local(live); err == nil {
			printExistingPanes(os.Stdout, snapshot)
		}
	}
	if oldExe != "" {
		_ = os.Remove(oldShareDir(home))
	}
	if remove {
		if slices.Contains(m.Agents, "codex") {
			cleanCache()
		}
		_ = os.Remove(shareDir(home))
		fmt.Printf(tr("Uninstalled tmux-ai-notify. Restart any running instances of %s to stop notifications.\n"), agentList(m.Agents))
	} else {
		changed := slices.ContainsFunc(changes, func(c change) bool { return !same(c.old, c.next) })
		out.plugins = inspectSessionSetup(ctx, home, m.Sessions, tmuxConfig)
		out.installResult(m, selected, previousVersion, state.old != nil || oldExe != "", changed, inspectMouse(ctx))
	}
	return nil
}

func printExistingPanes(out io.Writer, snapshot Snapshot) {
	unknown := 0
	for _, pane := range snapshot.Panes {
		if pane.State == "unknown" {
			unknown++
		}
	}
	if unknown > 0 {
		fmt.Fprintf(out, tr("AI panes on this tmux server: %d, unknown states: %d.\n"), len(snapshot.Panes), unknown)
		fmt.Fprintln(out, tr("If the status bar shows ?, restart the agent in an affected pane. You can leave tmux running."))
	}
}

func cleanCache() {
	dir, err := codexDir()
	if err != nil {
		return
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if f.Type().IsRegular() && threadID.MatchString(f.Name()) {
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
	_ = os.Remove(dir)
	_ = os.Remove(filepath.Dir(dir))
}
