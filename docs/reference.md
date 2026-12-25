# tmux-notify setup and troubleshooting

[Quick start](../README.md) · [简体中文](reference.zh-CN.md) · [Security](../SECURITY.md#security)

## Manual installation

For manual installation, download the [matching release archive](https://github.com/carter-ya/tmux-notify/releases/latest) and SHA256SUMS. Choose `darwin` for macOS or `linux` for Linux, then `arm64` for Apple Silicon or aarch64 and `amd64` for x86_64. Verify the checksum, extract the archive and run `./install.sh`. The same command builds from a source checkout with Go 1.27.5 or newer.

On macOS, use `shasum -a 256 FILE`. On Linux, use `sha256sum FILE`. Compare the result with the entry for your archive before extracting it. The macOS bundle also includes `安装.command` and `卸载.command` for installation and removal. macOS may block these unsigned scripts.

### Preview changes

Download and inspect the installer. The following example previews the files that would change for Codex.

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh -o tmux-notify-install.sh
cat tmux-notify-install.sh
sh tmux-notify-install.sh --agents codex --dry-run
```

The installer adds tmux configuration and hooks for the selected agents. For Codex it also updates the startup files of supported shells. The binary goes in `~/.local/bin`. Your `PATH` stays unchanged.

To upgrade from a newer archive, run `./install.sh --upgrade` in its directory. You can also run `./uninstall.sh` from a trusted archive or source checkout. Keep `~/.local/share/tmux-notify/install.json` until uninstall completes. It contains configuration backups that may include secrets. Restart running agents after removal.

## Language

The installer and CLI check `TMUX_NOTIFY_LANG`, `LC_ALL`, `LC_MESSAGES` and `LANG` in order. Chinese locales such as `zh_CN.UTF-8` use Simplified Chinese. All other locales, including C and POSIX, use English. Set `TMUX_NOTIFY_LANG=auto` to follow the terminal again.

```sh
TMUX_NOTIFY_LANG=en ~/.local/bin/tmux-notify list
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | TMUX_NOTIFY_LANG=en sh
```

To change the popup and future notifications on a running tmux server, run `tmux set-environment -g TMUX_NOTIFY_LANG en` and reopen the popup. Use `zh` for Chinese. To persist the choice, put `set-environment -g TMUX_NOTIFY_LANG en` in your tmux configuration. For CLI commands, export the variable in your shell.

The [documentation site](https://carter-ya.github.io/tmux-notify/) opens in English by default. Use the language button in the header to switch languages. The browser remembers your choice independently of the terminal.

## Alerts and settings

```sh
~/.local/bin/tmux-notify install --agents codex,claude,agy --tab emoji --desktop on
```

- **Tab indicators** default to `emoji`. Choose `title` for counts, `dot` or `color` for iTerm2, `auto` for terminal detection or `off` to disable.
- **Notifications** are off by default. Allow iTerm2 or Warp to send notifications. Use `--desktop on` for project names or `--desktop title` to include task titles, which may appear on your lock screen. Use `--desktop off` to disable them.
- **Status bar clicks** require tmux 3.4 or later. `--mouse on` enables global mouse mode, which affects scrolling and selection. On tmux 3.4–3.6, the installer cannot restore comments on default bindings. Use `--mouse keep` to preserve existing mouse settings.
- **Plain output** is automatic when piping reports. Set `NO_COLOR=1` to disable styling in a terminal.

### Missing or duplicate alerts

Allow iTerm2 or Warp to send notifications, then start a new task. The first refresh skips existing alerts. To test permissions, run this outside tmux and switch to another app.

```sh
sleep 3 && printf '\033]9;tmux-notify test\007'
```

Each connected client can send alerts. To receive just one copy, turn off notifications in the installer and run `~/.local/bin/tmux-notify watch -notify` in one tab outside tmux.

### Marking results as read

Press `r` on a DONE row in the panel. On tmux 3.6 or newer, a finished pane normally clears on the next refresh after 10 seconds of continuous keyboard focus. This requires terminal focus reporting. To change the delay, add `set -g @tmux_notify_done_timeout 10` before the tmux-notify block in your tmux configuration and reload it. Use `0` for manual confirmation only.

After a reboot or tmux server restart, tmux-notify ignores Codex hook records and timestamped Claude Code and agy completions that predate the current server, even if they were unread. This also applies when a session restore brings back the pane’s completion record without its read receipt. New completions trigger alerts as usual.

Detaching and reattaching to the same server preserves read and unread states. Since tmux reports its start time in whole seconds, completions from the second the server started are kept.

## Troubleshoot Codex

`tmux-notify doctor` lists panes with title issues first, showing each tmux location, pane ID, state and title check. Run the suggested command inside tmux to jump to the first affected pane. When using `TMUX_NOTIFY_SOCKET`, run the displayed `tmux -S …` command from a client connected to that server. Window and project names appear only in interactive terminals. Diagnostics omit conversation titles and thread IDs.

The configuration section checks startup files and configured hook commands. It cannot verify hook trust or the aliases active in an existing shell.

If the panel shows UNKNOWN, restart the agent and check that its hooks loaded. With Codex, check that the pane title includes the state and thread ID. The installer adds a tmux-only alias for interactive Bash and Zsh. If you use another shell or an existing alias, try the explicit command below.

```sh
command codex -c 'tui.terminal_title=["spinner","status","thread-id"]'
```

### Custom Codex launchers

After installing the Codex integration, register each wrapper with the `CODEX_HOME` it already uses. Omit `--home` for the primary home. Use a single command name and avoid Bash and Zsh reserved words such as `if` or `do`. The launcher must forward `-c` arguments and run `codex` in the foreground.

```sh
~/.local/bin/tmux-notify codex add qwen-codex --home ~/.local/share/codex-qwen --dry-run
~/.local/bin/tmux-notify codex add qwen-codex --home ~/.local/share/codex-qwen
~/.local/bin/tmux-notify codex list
~/.local/bin/tmux-notify doctor
```

Open a **new tmux pane**, check `type qwen-codex`, start `qwen-codex` and review the commands in `/hooks`. Existing shell aliases and functions take precedence.

Registration leaves your environment and model settings alone. Launchers pointing to the same directory share one set of hooks and a session index. Registration stops before writing if another integration already manages the target file. Local task names use unique matches across registered indexes. On a read error, `watch` falls back to project names and retries on the next refresh.

Use `tmux-notify codex remove qwen-codex` to unregister a launcher before changing its home. Add `--dry-run` to preview removal. The last removal cleans up managed hooks in an additional home. Upgrades and uninstallation include registered launchers.

## Monitor multiple hosts

Install tmux-notify on each host and check that non-interactive SSH works with verified host keys. Replace the aliases below with your own. Local panes are always included.

```sh
~/.local/bin/tmux-notify list dev-box build-box
~/.local/bin/tmux-notify watch -interval 5s dev-box
~/.local/bin/tmux-notify watch -notify -tab emoji dev-box
```

Put flags before hosts. Run the last command in a terminal outside tmux. Press Ctrl+C to stop. For a separate tmux server, set `TMUX_NOTIFY_SOCKET` to its socket path.

SSH snapshots include session names, pane locations, agent names and states. Task titles and project directories stay local. Pane IDs are local to each server.

Run `~/.local/bin/tmux-notify demo` to see this sample report without connecting to any hosts.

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
