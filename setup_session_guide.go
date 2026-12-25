package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Only look for TPM when displaying actionable instructions. A plugins
// directory or TMUX_PLUGIN_MANAGER_PATH alone doesn't mean TPM is active.
func inspectSessionSetup(ctx context.Context, home, mode string, config change) sessionInfo {
	info := inspectSessions(ctx, home)
	if !info.enabled(mode) || info.loaded || info.conflict {
		return info
	}
	// list-keys can start a server on an unused socket, even in a dry run.
	var keys []byte
	if info.live {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		keys, _ = tmux(ctx, "-N", "list-keys", "-T", "prefix")
	}
	info.guide = info.installSteps(home, config.path, tpmInstallKey(string(keys), string(config.next)))
	return info
}

func tpmInstallKey(keys, config string) string {
	for _, line := range strings.Split(keys, "\n") {
		if !strings.Contains(line, "/bindings/install_plugins") {
			continue
		}
		words := tmuxWords.FindAllString(line, -1)
		n := len(words)
		if n >= 3 && words[n-2] == "run-shell" && strings.HasSuffix(tmuxUnquote.Replace(words[n-1]), "/bindings/install_plugins") {
			return clean(words[n-3])
		}
	}
	// A new server may not have loaded the configured TPM bindings yet.
	for _, line := range strings.Split(config, "\n") {
		words := tmuxWords.FindAllString(line, -1)
		if len(words) < 2 || (words[0] != "run" && words[0] != "run-shell") {
			continue
		}
		args := words[1:]
		if args[0] == "-b" {
			args = args[1:]
		}
		if len(args) > 0 && strings.HasSuffix(tmuxUnquote.Replace(args[0]), "/tpm") {
			return "I"
		}
	}
	return ""
}

func (info sessionInfo) installSteps(home, path, key string) string {
	rc := tmuxArg(clean(path))
	switch path {
	case filepath.Join(home, ".tmux.conf"):
		rc = "~/.tmux.conf"
	case filepath.Join(home, ".config", "tmux", "tmux.conf"):
		rc = "~/.config/tmux/tmux.conf"
	}
	reload := tr("In a tmux pane, run") + "\n  tmux source-file " + rc
	var steps []string
	if key != "" {
		if key == "I" {
			key = "Shift+i"
		}
		steps = append(steps, fmt.Sprintf(tr("In %s, check this line is present once before TPM starts"), rc)+
			"\n  set -g @plugin 'tmux-plugins/tmux-resurrect'", reload)
		if info.resurrectPath == "" {
			steps = append(steps, fmt.Sprintf(tr("Press your tmux prefix, then %s to install with TPM."), key))
		}
	} else {
		const dir = "~/.tmux/plugins/tmux-resurrect"
		if info.resurrectPath == "" {
			steps = append(steps, tr("Run in a terminal to download the plugin")+
				"\n  git clone https://github.com/tmux-plugins/tmux-resurrect "+dir)
		}
		switch info.resurrectPath {
		case "", filepath.Join(home, ".tmux/plugins/tmux-resurrect/resurrect.tmux"):
			steps = append(steps, fmt.Sprintf(tr("Add this line to %s if missing"), rc)+
				"\n  run-shell '"+dir+"/resurrect.tmux'")
		default:
			steps = append(steps, fmt.Sprintf(tr("Check that %s uses run-shell to load %s."), rc, clean(info.resurrectPath)))
		}
		steps = append(steps, reload)
	}
	var result strings.Builder
	for i, step := range steps {
		fmt.Fprintf(&result, "%d. %s\n", i+1, step)
	}
	return result.String()
}
