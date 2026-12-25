package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Only a single executable name is interpolated into shell startup files.
// The launcher itself owns CODEX_HOME and forwards the CLI arguments.
var launcherName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]*$`)

// Older records can contain shell keywords. Keep them readable so removal
// and uninstall can strip the exact block that was installed.
func validRecordedLauncher(name string) bool {
	return launcherName.MatchString(name) && !slices.Contains(agentNames, name) && name != "tmux-ai-notify"
}

func validLauncher(name string) bool {
	// Zsh expands aliases even where a shell keyword is expected. Reject
	// both shells' keywords and the alias builtin used by our own blocks.
	switch name {
	case "if", "then", "elif", "else", "fi", "case", "in", "esac",
		"for", "select", "while", "until", "do", "done", "function", "time",
		"coproc", "foreach", "end", "repeat", "always", "nocorrect",
		"declare", "export", "float", "integer", "local", "private", "readonly", "typeset", "alias":
		return false
	}
	return validRecordedLauncher(name)
}

func launcherNames(launchers map[string]string) []string {
	var names []string
	for name := range launchers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Resolve directory aliases once, including a not-yet-created final directory.
// Never follow a link at hooks.json itself (readChange checks that separately).
func canonicalHome(dir string) (string, error) {
	if !filepath.IsAbs(dir) || clean(dir) != dir {
		return "", errorf("invalid Codex home %q, use an absolute directory", dir)
	}
	// Keep ".." intact until EvalSymlinks has resolved all preceding links.
	// Even a missing leaf may be below a path such as link/../new-home.
	if trimmed := strings.TrimRight(dir, string(filepath.Separator)); trimmed != "" {
		dir = trimmed
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		base, leaf := filepath.Split(dir)
		if leaf == ".." || leaf == "" {
			return "", err
		}
		parent, err := canonicalHome(base)
		if err != nil {
			return "", err
		}
		return filepath.Join(parent, leaf), nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		info, err = os.Stat(dir)
		if err != nil {
			return "", err
		}
	}
	if !info.IsDir() {
		return "", errorf("invalid Codex home %q, use an absolute directory", dir)
	}
	return filepath.EvalSymlinks(dir)
}

// EvalSymlinks preserves the spelling of each component on case-insensitive
// filesystems. Compare filesystem identities without folding distinct names on
// case-sensitive volumes.
func samePath(a, b string) bool {
	if a == b {
		return true
	}
	left, err := os.Lstat(a)
	if err != nil {
		return false
	}
	right, err := os.Lstat(b)
	return err == nil && os.SameFile(left, right)
}

func hookKey(dir string, paths map[string]string) string {
	primary, err := canonicalHome(filepath.Dir(paths["codex"]))
	if err == nil && samePath(dir, primary) {
		return "codex"
	}
	return "codex:" + dir
}

func extraHookKeys(launchers map[string]string, paths map[string]string) []string {
	var keys []string
	for _, dir := range launchers {
		if key := hookKey(dir, paths); key != "codex" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func launcherBlock(kind, name string) string {
	return strings.ReplaceAll(codexBlock(kind), "codex", name)
}

func editLauncher(data []byte, kind, name string, remove bool) ([]byte, error) {
	block := launcherBlock(kind, name)
	if remove {
		return editBlock(data, block, true)
	}
	// An upgrade can replay an older record into a newly selected profile.
	if !validLauncher(name) {
		return nil, errorf("invalid Codex launcher name %q", name)
	}
	if bytes.Contains(data, []byte(strings.SplitN(block, "\n", 2)[0])) {
		return nil, errorf("existing shell block for %s, check the startup file", name)
	}
	if len(data) != 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return append(data, block...), nil
}

func codexCommand(ctx context.Context, args []string) error {
	list := len(args) == 1 && args[0] == "list"
	if !list && (len(args) < 2 || args[0] != "add" && args[0] != "remove") {
		return errorf("use codex add NAME [--home DIR], codex remove NAME or codex list")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	paths := configPaths(home)
	m, state, err := loadInstallation(home, paths, false)
	if err != nil {
		return err
	}
	if !slices.Contains(m.Agents, "codex") || m.Version != 2 {
		return errorf("run tmux-ai-notify install --agents codex first")
	}
	if list {
		fmt.Println("codex\t" + clean(filepath.Dir(paths["codex"])))
		for _, name := range launcherNames(m.Launchers) {
			fmt.Printf("%s\t%s\n", name, m.Launchers[name])
		}
		return nil
	}
	remove, name := args[0] == "remove", args[1]
	if !remove && !validLauncher(name) {
		return errorf("invalid Codex launcher name %q", name)
	}
	flags := commandFlags("codex " + args[0] + " " + name)
	dir, registered := m.Launchers[name]
	if !remove {
		flags.StringVar(&dir, "home", filepath.Dir(paths["codex"]), tr("Codex home used by this launcher"))
	}
	dry := flags.Bool("dry-run", false, tr("preview changes without writing files"))
	if err := flags.Parse(args[2:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errorf("unexpected arguments %q", flags.Args())
	}
	if remove {
		if !registered {
			return errorf("unknown Codex launcher %q", name)
		}
		delete(m.Launchers, name)
	} else {
		dir, err = canonicalHome(dir)
		if err != nil {
			return err
		}
		// Keep the original spelling as the shared backup and index key,
		// including when the first launcher is later unregistered.
		for _, existing := range m.Launchers {
			if samePath(dir, existing) {
				dir = existing
				break
			}
		}
		if registered && m.Launchers[name] != dir {
			return errorf("remove %s before changing its Codex home", name)
		}
		if m.Launchers == nil {
			m.Launchers = map[string]string{}
		}
		m.Launchers[name] = dir
	}

	// Use the installer's transaction, without reinstalling the binary,
	// reloading tmux or changing unrelated agent settings.
	var changes []change
	startup := codexStartupFiles(ctx, paths)
	if !remove && len(startup) == 0 {
		return errorf("automatic launcher aliases require Bash or Zsh")
	}
	for _, kind := range codexShellFiles {
		rec, owned := m.Files[kind]
		if !owned {
			if remove || !slices.Contains(startup, kind) {
				continue
			}
			c, err := m.plan(kind, paths[kind], paths["binary"], false)
			if err != nil {
				return err
			}
			c.kind = kind
			changes = append(changes, c)
			continue
		}
		c, err := readChange(rec.Path)
		if err != nil {
			return err
		}
		// Recreating a deleted .bash_profile would shadow the user's
		// replacement .bash_login or .profile on every subsequent login.
		if c.old == nil && (remove || !slices.Contains(startup, kind)) {
			continue
		}
		c.kind = kind
		c.next = c.old
		if remove || !registered || !bytes.Contains(c.old, []byte(launcherBlock(kind, name))) {
			c.next, err = editLauncher(c.old, kind, name, remove)
			if err != nil {
				return fmt.Errorf("%s: %w", rec.Path, err)
			}
		}
		if rec.Digest == digest(c.old) {
			rec.Digest = digest(c.next)
			m.Files[kind] = rec
		}
		changes = append(changes, c)
	}
	key := hookKey(dir, paths)
	releaseHome := remove && key != "codex" && !slices.Contains(extraHookKeys(m.Launchers, paths), key)
	if !remove || releaseHome {
		path := paths["codex"]
		if key != "codex" {
			path = filepath.Join(dir, "hooks.json")
		}
		c, err := m.plan(key, path, paths["binary"], remove)
		if err != nil {
			return err
		}
		c.kind = "codex"
		changes = append(changes, c)
		if remove {
			delete(m.Files, key)
		}
	}
	state, err = m.saveInstallation(paths, state)
	if err != nil {
		return err
	}
	changes = append(changes, state)
	if *dry {
		setupStream(os.Stdout).preview(home, changes)
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := commit(changes); err != nil {
		return err
	}
	if remove {
		fmt.Printf(tr("Removed %s. Open a new pane to refresh aliases.\n"), name)
	} else {
		fmt.Printf(tr("Run %s in a new tmux pane and review the tmux-ai-notify commands in /hooks.\n"), name)
	}
	return nil
}
