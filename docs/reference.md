# tmux-ai-notify setup and troubleshooting

[Quick start](../README.md) · [简体中文](reference.zh-CN.md) · [Security](../SECURITY.md#security)

## Manual installation

For manual installation, download the [matching release archive](https://github.com/carter-ya/tmux-ai-notify/releases/latest) and SHA256SUMS. Choose `darwin` for macOS or `linux` for Linux, then `arm64` for Apple Silicon or aarch64 and `amd64` for x86_64. Verify the checksum, extract the archive and run `./install.sh`. The same command builds from a source checkout with Go 1.27.5 or newer.

On macOS, use `shasum -a 256 FILE`. On Linux, use `sha256sum FILE`. Compare the result with the entry for your archive before extracting it. The macOS bundle also includes `安装.command` and `卸载.command` for installation and removal. macOS may block these unsigned scripts.

### Preview changes

Download and inspect the installer. The following example previews the files that would change for Codex.

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh -o tmux-ai-notify-install.sh
cat tmux-ai-notify-install.sh
sh tmux-ai-notify-install.sh --agents codex --dry-run
```

The installer adds tmux configuration and hooks for the selected agents. For Codex it also updates the startup files of supported shells. The binary goes in `~/.local/bin`. Your `PATH` stays unchanged.

To upgrade from a newer archive, run `./install.sh --upgrade` in its directory. You can also run `./uninstall.sh` from a trusted archive or source checkout. Keep `~/.local/share/tmux-ai-notify/install.json` until uninstall completes. It contains configuration backups that may include secrets. Restart running agents after removal.

## Language

Press **L** in the setup menu to switch between English and Chinese, then **Enter** to confirm. Only a successful save after switching writes `~/.local/share/tmux-ai-notify/language`. Canceling and `--dry-run` leave the preference unchanged. Future commands, popups, alerts, upgrades and uninstalls use this choice. Uninstalling removes the preference.

To select all agents immediately after switching languages, press **Ctrl+A**. The menu treats consecutive `AL`, `LA` or `LL` keys in either case as possible pasted text. It undoes the last shortcut and ignores Enter until you press **↑** or **↓** to continue.

`TMUX_NOTIFY_LANG=en` or `zh` overrides a saved choice. Set `TMUX_NOTIFY_LANG=auto` to temporarily bypass it. Without a saved choice, detection is automatic.

- **macOS** uses the first entry in the system’s `AppleLanguages` list, then falls back to the session locale.
- **Linux** uses the session locale first. An SSH session may inherit the client’s locale. If the session has no language setting, the installer and CLI use the first file below with a valid setting. This works without a running systemd instance.

| File in priority order | Common use |
| --- | --- |
| `/etc/sysconfig/language` | openSUSE and SUSE shell settings, including `RC_LANG`, `RC_LC_ALL` and `RC_LC_MESSAGES` |
| `/etc/locale.conf` | Debian 13, Ubuntu 24.04, Fedora, RHEL, Arch Linux and others |
| `/etc/default/locale` | Debian 12, Ubuntu 22.04 and others |
| `/etc/sysconfig/i18n` | Older Red Hat distributions |
| `/etc/env.d/02locale` | Gentoo |
| `/etc/environment` | General environment settings as a last resort |

Within the session or each file, the first nonempty value wins in this order — `LANGUAGE` (first nonempty colon-separated entry), `LC_ALL`, `LC_MESSAGES`, then `LANG`. Only literal assignments are read. Commands in these files never run. Chinese locales such as `zh_CN.UTF-8` use Simplified Chinese. Other locales, including C and POSIX, and missing locales use English.

```sh
TMUX_NOTIFY_LANG=en ~/.local/bin/tmux-ai-notify list
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | TMUX_NOTIFY_LANG=en sh
```

To change the popup and future notifications on a running tmux server, run `tmux set-environment -g TMUX_NOTIFY_LANG en` and reopen the popup. Use `zh` for Chinese. To persist the choice, put `set-environment -g TMUX_NOTIFY_LANG en` in your tmux configuration. For CLI commands, export the variable in your shell.

The [documentation site](https://carter-ya.github.io/tmux-ai-notify/) opens in English by default. Use the language button in the header to switch languages. The browser remembers your choice independently of the terminal.

## Alerts and settings

```sh
~/.local/bin/tmux-ai-notify install --agents codex,claude,agy --tab emoji --desktop on
```

- **Tab indicators** default to `emoji`. Choose `title` for counts, `dot` or `color` for iTerm2, `auto` for terminal detection or `off` to disable.
- **Notifications** are off by default. Allow iTerm2 or Warp to send notifications. Use `--desktop on` for the project and host names. Use `--desktop title` to include the task title or, when unavailable, a fixed window name. Both may appear on your lock screen. Use `--desktop off` to disable them.
- **Status bar clicks** require tmux 3.4 or later. `--mouse on` enables global mouse mode, which affects scrolling and selection. On tmux 3.4–3.6, the installer cannot restore comments on default bindings. Use `--mouse keep` to preserve existing mouse settings.
- **Plain output** is automatic when piping reports. Set `NO_COLOR=1` to disable styling in a terminal.

With task titles enabled, agy notifications verify the foreground process and look up the hook's conversation ID on the machine running agy. tmux-ai-notify uses `sqlite3` to query `~/.gemini/antigravity-cli/conversation_summaries.db` in read-only mode. If the command is unavailable or returns no title, it checks `cache/conversation_metadata.json` in the same directory (up to 8 MiB). If neither source provides a title, tmux-ai-notify tries the pane title, then a fixed window name. It skips numeric window names and coordinates. Conversation previews and message text stay out of notifications.

### Missing or duplicate alerts

Allow iTerm2 or Warp to send notifications, then start a new task. The first refresh skips existing alerts. To test permissions, run this outside tmux and switch to another app.

```sh
sleep 3 && printf '\033]9;tmux-ai-notify test\007'
```

Each connected client can send alerts. To receive just one copy, turn off notifications in the installer and run `~/.local/bin/tmux-ai-notify watch -notify` in one tab outside tmux.

### Marking results as read

When the main agy turn ends, tmux-ai-notify keeps showing RUN while a bulleted `Agent(...)` row with an elapsed time is visible below the input cursor. Once the row disappears, the latest hook event and read receipt determine the state. A narrow pane that clips or wraps the row can cause an early DONE.

If tmux finds the first matching row at or above the cursor, tmux-ai-notify checks the visible rows below the cursor in local memory. It skips scrollback and keeps screen text out of paste buffers, logs and SSH snapshots.

Press `r` on a DONE row in the panel. On tmux 3.6 or newer, a finished pane normally clears on the next refresh after 10 seconds of continuous keyboard focus. This requires terminal focus reporting. To change the delay, add `set -g @tmux_notify_done_timeout 10` before the tmux-ai-notify block in your tmux configuration and reload it. Use `0` for manual confirmation only.

After a reboot or tmux server restart, tmux-ai-notify ignores Codex hook records and timestamped Claude Code and agy completions that predate the current server, even if they were unread. This also applies when a session restore brings back the pane’s completion record without its read receipt. New completions trigger alerts as usual.

Detaching and reattaching to the same server preserves read and unread states. Since tmux reports its start time in whole seconds, completions from the second the server started are kept.

## Troubleshoot Codex

`tmux-ai-notify doctor` lists panes with title issues first, showing each tmux location, pane ID, state and title check. Run the suggested command inside tmux to jump to the first affected pane. When using `TMUX_NOTIFY_SOCKET`, run the displayed `tmux -S …` command from a client connected to that server. Window and project names appear only in interactive terminals. Diagnostics omit conversation titles and thread IDs.

The configuration section checks startup files and configured hook commands. It cannot verify hook trust or the aliases active in an existing shell.

If the panel shows UNKNOWN, restart the agent and check that its hooks loaded. With Codex, check that the pane title includes the state and thread ID. The installer adds a tmux-only alias for interactive Bash and Zsh. If you use another shell or an existing alias, try the explicit command below.

```sh
command codex -c 'tui.terminal_title=["spinner","status","thread-id"]'
```

### Custom Codex launchers

After installing the Codex integration, register each wrapper with the `CODEX_HOME` it already uses. Omit `--home` for the primary home. Use a single command name and avoid Bash and Zsh reserved words such as `if` or `do`. The launcher must forward `-c` arguments and run `codex` in the foreground.

```sh
~/.local/bin/tmux-ai-notify codex add qwen-codex --home ~/.local/share/codex-qwen --dry-run
~/.local/bin/tmux-ai-notify codex add qwen-codex --home ~/.local/share/codex-qwen
~/.local/bin/tmux-ai-notify codex list
~/.local/bin/tmux-ai-notify doctor
```

Open a **new tmux pane**, check `type qwen-codex`, start `qwen-codex` and review the commands in `/hooks`. Existing shell aliases and functions take precedence.

Registration leaves your environment and model settings alone. Launchers pointing to the same directory share one set of hooks and a session index. Registration stops before writing if another integration already manages the target file. Local task names use unique matches across registered indexes. On a read error, `watch` falls back to project names and retries on the next refresh.

Use `tmux-ai-notify codex remove qwen-codex` to unregister a launcher before changing its home. Add `--dry-run` to preview removal. The last removal cleans up managed hooks in an additional home. Upgrades and uninstallation include registered launchers.

## Resume after a restart

[tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect) rebuilds the layout. tmux-ai-notify opens each conversation by ID in its original pane and waits for input. It never replays prompts, commands or interrupted tasks. Integration is off by default.

### Setup and verification

**With tmux-resurrect already loaded**, run `~/.local/bin/tmux-ai-notify install`, select **Session restore** and press Enter. You can also run `~/.local/bin/tmux-ai-notify install --sessions on`. To enable it while upgrading, run `./install.sh --upgrade --sessions on` from the new source tree or archive and restart running agents. Future upgrades keep your choice.

**If tmux-resurrect was not found**, select **Session restore** and save, or preview the steps with `--sessions on --dry-run`. The installer does not download plugins. Choose one method below. Use the config path shown by the installer. These examples assume `~/.tmux.conf` and the default **Ctrl+b** prefix.

#### Install tmux-resurrect directly

You can restore sessions without a plugin manager. Download the plugin in a terminal. If you see “tmux-resurrect not loaded”, skip the download and use the existing plugin path.

```sh
git clone https://github.com/tmux-plugins/tmux-resurrect ~/.tmux/plugins/tmux-resurrect
```

Add this line at the end of `~/.tmux.conf` if missing.

```tmux
run-shell '~/.tmux/plugins/tmux-resurrect/resurrect.tmux'
```

In a tmux pane, run `tmux source-file ~/.tmux.conf`, then [verify restore](#verify-restore).

#### Install with TPM

**If you already use [TPM](https://github.com/tmux-plugins/tpm)**, add just `set -g @plugin 'tmux-plugins/tmux-resurrect'` above the command that starts TPM if missing.

**To start using TPM**, download it in a terminal.

```sh
git clone https://github.com/tmux-plugins/tpm ~/.tmux/plugins/tpm
```

Add the following lines at the end of `~/.tmux.conf`. Keep only one copy of each line. If switching from a direct installation, remove the separate `run-shell` line for `resurrect.tmux` to avoid loading it twice.

```tmux
set -g @plugin 'tmux-plugins/tpm'
set -g @plugin 'tmux-plugins/tmux-resurrect'
run '~/.tmux/plugins/tpm/tpm'
```

In a tmux pane, run `tmux source-file ~/.tmux.conf`. Press **Ctrl+b**, release it, then press **Shift+i** (uppercase I). Wait for TPM to finish installing. Use your own key bindings if customized.

### Optional startup restore

To reopen saved conversations automatically when tmux starts, enable [tmux-continuum](https://github.com/tmux-plugins/tmux-continuum). This example saves every five minutes. Adjust your existing settings to match the order shown and keep only one copy of each section.

```tmux
set -g @plugin 'tmux-plugins/tmux-resurrect'
set -g @plugin 'tmux-plugins/tmux-continuum'
set -g @continuum-save-interval '5'
set -g @continuum-restore 'on'

# >>> tmux-ai-notify >>>
source-file -q ~/.local/share/tmux-ai-notify/tmux.conf
# <<< tmux-ai-notify <<<

run '~/.tmux/plugins/tpm/tpm'
```

tmux-ai-notify needs to register its restore commands before tmux rebuilds the layout. Place the entire section starting with `# >>> tmux-ai-notify >>>` above the command that runs TPM or, for manual plugin installations, above the command that runs `continuum.tmux`. If you use TPM, reload the configuration and press the prefix followed by **Shift+i** to install new plugins.

The installer only moves an unmodified section immediately following a standalone plugin loader. It preserves the order for custom sections and conditional commands. If it detects startup restore and cannot confirm the order, the installer prompts you to check the file.

### Verify restore

Avoid other AI restore plugins and keep these agents and `:all:` out of `@resurrect-processes`.

1. Check `tmux show-options -gqv @tn_sessions`. A value of `1` means the hooks are registered. For `conflict`, check `@resurrect-hook-post-save-all`, `@resurrect-hook-pre-restore-all` and `@resurrect-hook-post-restore-all`. Existing hooks are preserved. To disable integration, uncheck **Session restore** or run `~/.local/bin/tmux-ai-notify install --sessions off`. Existing `@tmux_notify_sessions` settings apply until you explicitly change the installer setting.
2. Start the agents, press the prefix followed by **Ctrl+s**, then check the timestamp, pane locations, launchers and directories with `~/.local/bin/tmux-ai-notify sessions list`. If you customized the plugin shortcuts, use the keys shown by the installer. Save again before shutting down.
3. After rebooting, start tmux on the same socket path. If startup restore is off, press the prefix followed by **Ctrl+r**. Periodic saves require an active status bar with a positive `status-interval`. Multiple servers can prevent automatic operation.

### Manual recovery and limits

If you manage layouts separately, use the commands below. Manual saves only record conversation mappings. Recreate the layout and preview the restore with `--dry-run`. Manual restore starts the agent in a new pane and swaps it into the target position. The original Bash or Zsh shell and any unfinished input stay in a separate window in the same session. The command prints that window’s index.

```sh
~/.local/bin/tmux-ai-notify sessions save
~/.local/bin/tmux-ai-notify sessions list
~/.local/bin/tmux-ai-notify sessions restore --dry-run
~/.local/bin/tmux-ai-notify sessions restore
```

- Plugin restore starts agents only in newly created ordinary Bash or Zsh panes with the matching layout referenced by tmux-resurrect’s `last`. It never sends keystrokes to an existing terminal. Manual and plugin saves are separate. Listing and manual restore use the newest snapshot. Empty saves keep the previous snapshot.
- The session name, window and pane indices, and working directory must match. Copy mode, synchronized panes and conversations already identified as running are skipped. Local histories, credentials and CLI executables must still be available.
- Codex uses the thread ID in the pane title. Abbreviations must be unique across the hook cache and configured indexes. Multiple conversations can share a project directory. [Custom launchers](#custom-codex-launchers) must be on PATH and uniquely identifiable with their `CODEX_HOME` from the session index. An unreadable or oversized Codex index (over 8 MiB) can prevent saving Codex mappings. Other agents are still saved. Claude Code and agy bind the ID in `@tn_session` to the current foreground job. Each new process needs a fresh hook. Restore uses the registered Codex and Claude configuration directories.
- Private files under `~/.local/share/tmux-ai-notify/sessions/` (mode `0600`) contain local paths, pane locations, full IDs and launcher metadata. Prompts, output and original command lines are excluded. Files remain after uninstall and can be deleted manually. The pre-restore hook temporarily stores pane IDs, recognized Codex titles and process identities in `@tn_before_restore`. The post-restore hook reads and clears it. Process arguments and tmux pane launch commands can expose IDs locally. Keep tmux-resurrect’s own backups private as they may contain command arguments.

## Monitor multiple hosts

Install tmux-ai-notify on each host and check that non-interactive SSH works with verified host keys. Replace the aliases below with your own. Local panes are always included.

```sh
~/.local/bin/tmux-ai-notify list dev-box build-box
~/.local/bin/tmux-ai-notify watch -interval 5s dev-box
~/.local/bin/tmux-ai-notify watch -notify -tab emoji dev-box
```

Put flags before hosts. Run the last command in a terminal outside tmux. Press Ctrl+C to stop. For a separate tmux server, set `TMUX_NOTIFY_SOCKET` to its socket path.

SSH snapshots include session names, pane locations, agent names and states. Task titles and project directories stay local. Remote notifications show the agent, state and host. Press the tmux prefix followed by **N** on that host to see pane locations and jump to a task.

Run `~/.local/bin/tmux-ai-notify demo` to see this sample report without connecting to any hosts.

```text
❯_ WAIT 1  RUN 2  DONE 1  IDLE 1

STATE      HOST       AGENT    PANE  SESSION:WIN.PANE  Window · Title / Project
! WAIT     dev-box    claude   %2    infra:2.0
⠼ RUN      macbook    codex    %2    api:1.0           API · Check order status
⠼ RUN      dev-box    agy      %7    agent:0.0
✓ DONE     macbook    claude   %5    web:0.1           Web · Login page
○ IDLE     build-box  codex    %4    ci:3.0
```

In this example, connect to `dev-box` and open the panel there to reach `infra:2.0`. Pane IDs such as `%2` can refer to different panes on different servers.

## TPM

Add `set -g @plugin 'carter-ya/tmux-ai-notify'` before TPM starts and before tmux-continuum, then press **Prefix + I**. On first **Prefix + N**, the plugin downloads the release for the checkout’s `VERSION`, checks SHA-256 and opens setup. No Go compiler is required. If the binding is taken, run `sh "$(tmux show -gqv @tn_tpm_dir)/scripts/tpm.sh" setup` in a tmux pane. Use `~/.local/bin/tmux-ai-notify install` for later settings changes.

To skip the first-run menu, explicitly select agents in your tmux configuration. This authorizes setup to write their hooks and, for Codex, the shell integration. Only include tools you have installed.

```tmux
set -g @tmux_notify_agents 'codex,claude,agy'
set -g @tmux_notify_tab 'emoji'
set -g @tmux_notify_mouse 'keep'
set -g @plugin 'carter-ya/tmux-ai-notify'
```

These three options apply only during initial setup. Use the existing `@tmux_notify_desktop` and `@tmux_notify_sessions` options for runtime overrides. Restart your agents and verify Codex commands with `/hooks`. A regular reload uses the local installation. **Prefix + U** updates the checkout. If its version is newer, setup downloads the matching release in the background. A failed download leaves the previous installation in place. Reload to retry.

To migrate a standalone installation after installing the plugin, run `curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --tpm --upgrade`. Review changes first by appending `--dry-run`. Only the old managed loader is removed from tmux.conf. To switch back, remove the plugin declaration and run `~/.local/bin/tmux-ai-notify install --tpm=false --upgrade`.

To uninstall, remove the plugin declaration and its settings from your config, run `~/.local/bin/tmux-ai-notify uninstall`, then press **Prefix + Alt + u**. TPM removes the checkout only. The uninstall command uses the installation record to remove managed hooks and the binary. Restart affected agents.
