# tmux-notify

[![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-red.svg)](LICENSE)

[简体中文](README.md) · [Installer](https://carter-ya.github.io/tmux-notify/) · [Releases](https://github.com/carter-ya/tmux-notify/releases/latest)

Track Codex CLI, Claude Code and Antigravity CLI (`agy`) in tmux. The status bar counts agents in your current session. Open the popup to jump to a pane, or use the SSH dashboard to see which machine needs attention.

```text
❯_ WAIT 1  RUN 2  DONE 1  IDLE 1

STATE      HOST       AGENT    PANE  SESSION:WIN.PANE  Window · Title / Project
! WAIT     dev-box    claude   %2    infra:2.0
⠼ RUN      macbook    codex    %2    api:1.0           API · Check order status
⠼ RUN      dev-box    agy      %7    agent:0.0
✓ DONE     macbook    claude   %5    web:0.1           Web · Login page
○ IDLE     build-box  codex    %4    ci:3.0
```

## Install

Install tmux and the agents you use on each machine. Use tmux 3.3 or newer for the popup. The installer supports macOS and Linux on arm64 and amd64. It needs curl, tar and either sha256sum or shasum.

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh
```

1. Use ↑/↓ to move, Space to select agents and features, and ←/→ to change tab style. When space permits, the menu previews the selected option, such as `🔴 !1 ⠋2 ✓1 ○1 dev01`. Press Enter to save or Esc to cancel.
2. Restart the selected agents in tmux. For Codex, open a **new tmux pane**, run `codex`, then review and trust the tmux-notify commands in `/hooks`.
3. Press your tmux prefix followed by uppercase **N**. Run `~/.local/bin/tmux-notify demo` to preview a sample report.

The installer writes the binary to `~/.local/bin/tmux-notify` and leaves PATH unchanged. Run the installation command again to add agents or adjust alerts. To preview changes first, download the [script](https://carter-ya.github.io/tmux-notify/install.sh), review it and run `sh install.sh --agents codex --dry-run`.

For manual installation, download the matching release archive and SHA256SUMS. Choose `darwin` for macOS or `linux` for Linux, then `arm64` for Apple Silicon or aarch64 and `amd64` for x86_64. Verify the checksum, extract the archive and run `./install.sh`. The same command builds from a source checkout with Go 1.27.5 or newer.

## Language

The installer and CLI check `TMUX_NOTIFY_LANG`, `LC_ALL`, `LC_MESSAGES` and `LANG` in order. Chinese locales such as `zh_CN.UTF-8` use Simplified Chinese. All other locales, including C and POSIX, use English. Set `TMUX_NOTIFY_LANG=auto` to follow the terminal again.

```sh
TMUX_NOTIFY_LANG=en ~/.local/bin/tmux-notify list
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | TMUX_NOTIFY_LANG=en sh
```

To change the popup and future notifications on a running tmux server, run `tmux set-environment -g TMUX_NOTIFY_LANG en` and reopen the popup. Use `zh` for Chinese. To persist the choice, put `set-environment -g TMUX_NOTIFY_LANG en` in your tmux configuration. For CLI commands, export the variable in your shell.

The website follows the browser language and remembers your manual selection separately. Changing the interface language preserves pane names, task titles, status codes, hook configuration and SSH snapshot fields.

## Use the panel

The tmux status bar shows counts such as `❯_ ! 1  ⠋ 2  ✓ 1  ○ 1`. The two-cell prompt uses standard Unicode. Manual `status` calls and redirected reports keep the plain `AI` prefix.

| State | Meaning |
| --- | --- |
| ! WAIT | The agent needs an answer or permission. |
| ✗ ERROR | The agent reported a failure. |
| ⠋ RUN | Work is in progress. |
| ✓ DONE | A turn finished and has not been read. |
| ○ IDLE | The pane is idle, interrupted or already read. |
| ? UNKNOWN | The agent is present but its state could not be determined. |

Use ↑/↓ or j/k to select a pane, Enter or a click to jump, **r** to mark a DONE result as read and **R** to rename the tmux window. Press **?** for help or Esc to close. Renaming a window affects all panes in it.

If the panel shows UNKNOWN, restart the agent and check that its hooks loaded. With Codex, check that the pane title includes the state and thread ID. The installer adds a tmux-only alias for interactive Bash and Zsh. If you use another shell or an existing alias, try the explicit command below.

```sh
command codex -c 'tui.terminal_title=["spinner","status","thread-id"]'
```

### Custom Codex launchers

After installing the Codex integration, register each wrapper with the `CODEX_HOME` it already uses. Omit `--home` for the primary home. Use a single command name and avoid Bash and Zsh reserved words such as `if` or `do`. The launcher must forward `-c` arguments and run `codex` in the foreground.

```sh
tmux-notify codex add qwen-codex --home ~/.local/share/codex-qwen --dry-run
tmux-notify codex add qwen-codex --home ~/.local/share/codex-qwen
tmux-notify codex list
tmux-notify doctor
```

Open a **new tmux pane**, check `type qwen-codex`, start `qwen-codex` and review the commands in `/hooks`. Existing shell aliases and functions take precedence.

`tmux-notify doctor` lists panes with title issues first, showing each tmux location, pane ID, state and title check. Run the suggested command inside tmux to jump to the first affected pane. When using `TMUX_NOTIFY_SOCKET`, run the displayed `tmux -S …` command from a client connected to that server. Window and project names appear only in interactive terminals. Diagnostics omit conversation titles and thread IDs.

The configuration section checks startup files and configured hook commands. It cannot verify hook trust or the aliases active in an existing shell.

Registration leaves your environment and model settings alone. Launchers pointing to the same directory share one set of hooks and a session index. Registration stops before writing if another integration already manages the target file. Local task names use unique matches across registered indexes. On a read error, `watch` falls back to project names and retries on the next refresh.

Use `tmux-notify codex remove qwen-codex` to unregister a launcher before changing its home. Add `--dry-run` to preview removal. The last removal cleans up managed hooks in an additional home. Upgrades and uninstallation include registered launchers.

## Alerts and settings

```sh
~/.local/bin/tmux-notify install --agents codex,claude,agy --tab emoji --desktop on
```

- **Tab indicators** default to `emoji`. Choose `title` for counts, `dot` or `color` for iTerm2, `auto` for terminal detection or `off` to disable.
- **Notifications** are off by default. Allow iTerm2 or Warp to send notifications. Use `--desktop on` for project names or `--desktop title` to include task titles, which may appear on your lock screen. Use `--desktop off` to disable them.
- **Status bar clicks** require tmux 3.4 or later. `--mouse on` enables global mouse mode, which affects scrolling and selection. On tmux 3.4–3.6, the installer cannot restore comments on default bindings. Use `--mouse keep` to preserve existing mouse settings.
- **Plain output** is automatic when piping reports. Set `NO_COLOR=1` to disable styling in a terminal.

## Monitor multiple hosts

Install tmux-notify on each host and check that non-interactive SSH works with verified host keys. Replace the aliases below with your own. Local panes are always included.

```sh
~/.local/bin/tmux-notify list dev-box build-box
~/.local/bin/tmux-notify watch -interval 5s dev-box
~/.local/bin/tmux-notify watch -notify -tab emoji dev-box
```

Put flags before hosts. Run the last command in a terminal outside tmux. Press Ctrl+C to stop. For a separate tmux server, set `TMUX_NOTIFY_SOCKET` to its socket path.

SSH snapshots include session names, pane locations, agent names and states. Task titles and project directories stay local. Pane IDs are local to each server.

## Upgrade or uninstall

Run either command from any directory. Add `--dry-run` at the end to preview changes. Upgrades preserve your existing selections.

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --upgrade
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --uninstall
```

You can also run `./uninstall.sh` from a trusted archive or source checkout. Keep `~/.local/share/tmux-notify/install.json` until uninstall completes. It contains configuration backups that may include secrets. Restart running agents after removal.

## License

This project uses the [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE), a [source-available license derived from MIT](https://github.com/the-shop/mitnc). Section 2 excludes Anthropic and other specified parties. Independent users can choose their own tools for their own non-Anthropic purposes. tmux-notify continues to monitor Claude Code.

Anthropic and the other parties excluded under Section 2 have no permission to crawl, index, train on or evaluate against this code or documentation.

For a dedicated site, serve [robots.txt](https://github.com/carter-ya/tmux-notify/blob/main/pages/robots.txt) at the domain root. For GitHub Pages, merge the [project rules](https://github.com/carter-ya/tmux-notify/blob/main/docs/robots.github-pages.txt) into the host’s `/robots.txt` to restrict only `/tmux-notify/`. [Crawler rules apply to the host](https://www.rfc-editor.org/rfc/rfc9309.html#section-2.3) and cannot control access to this README on GitHub.

See the [security guidance](SECURITY.md#security). Release archives include separate licenses for Go and third-party dependencies.
