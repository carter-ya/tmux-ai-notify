# tmux-ai-notify

**[Interactive guide on GitHub Pages](https://carter-ya.github.io/tmux-ai-notify/)** · [简体中文](README.zh-CN.md) · [Releases](https://github.com/carter-ya/tmux-ai-notify/releases/latest)

See which agents need your input without checking every tmux pane. tmux-ai-notify tracks **Codex CLI**, **Claude Code** and **Antigravity CLI** (`agy`) in your status bar. Open the panel to see input requests and failed tasks first.

```text
  STATE     AGENT    SESSION:WIN.PANE  Window · Title / Project
> ! WAIT    codex    work:1.0          Orders · Test payments
  ⠋ RUN     claude   web:0.1           Web · Fix sign-in
  ✓ DONE    agy      work:2.0          Docs · Update setup
```

Here, Codex is waiting for you. Press **Enter** to jump to `work:1.0` while Claude keeps working.

## Quick start

On macOS or Linux (arm64 or amd64), install tmux (3.3+ recommended) and at least one of the supported CLIs. Run this on the machine where your agents run.

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh
```

1. **Choose your agents.** Move with ↑/↓, select with Space and press Enter to install. Press **L** to switch between English and Chinese before confirming. Tab indicators are on by default. Select **Notifications** if you also want desktop alerts.
2. **Start the selected agents in tmux.** Restart any that were already running. For Codex, open a **new tmux pane**, run `codex`, then use `/hooks` to review and trust the tmux-ai-notify commands.
3. **Open the panel.** Press your tmux prefix (default **Ctrl+b**), release it, then press uppercase **N**. Select a pane with ↑/↓ and press Enter to jump.

The installer downloads and verifies the latest release. It needs `curl`, `tar` and either `sha256sum` or `shasum`. [Preview changes](docs/reference.md#preview-changes) or [install from a release archive](docs/reference.md#manual-installation). No Go or sudo required.

## Install with TPM

If you use [TPM](https://github.com/tmux-plugins/tpm), add this line to your tmux config above the line that runs TPM. For automatic session restore, place it before tmux-continuum.

```tmux
set -g @plugin 'carter-ya/tmux-ai-notify'
```

Press **Prefix + I** (capital i) to install the plugin. Press **Prefix + N** to download and verify the matching release, then select your agents. Press **Enter** to save and again to close the receipt. Restart your agents and review the new commands in Codex `/hooks`. **Prefix + N** now opens the panel. If you already use that key, your binding is preserved. Run `sh "$(tmux show -gqv @tn_tpm_dir)/scripts/tpm.sh" setup` in a tmux pane to open setup manually.

Already using the standalone installer? After **Prefix + I**, run `curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --tpm --upgrade` once. This removes the managed loader and keeps your settings. Use **Prefix + U** to update. [Automation and removal](docs/reference.md#tpm)

## Read the status bar

`❯_ ! 1  ⠋ 2  ✓ 1` means one pane needs input, two are running and one has a new result. The status bar counts the **current session**. The panel and terminal tab cover **all sessions on the same tmux server**.

| State | Meaning |
| --- | --- |
| `! WAIT` | An agent needs an answer or permission. |
| `✗ ERROR` | A task failed. |
| `⠋ RUN` | Work is in progress. |
| `✓ DONE` | A new result is ready to read. |
| `○ IDLE` | The pane is idle, interrupted or already read. |
| `? UNKNOWN` | The agent was detected but its state is unclear. |

In the panel, press **r** to mark a DONE result as read, **R** to rename the tmux window, **?** for help or **Esc** to close. On tmux 3.6+, a finished pane normally [clears automatically](docs/reference.md#marking-results-as-read) after 10 seconds in focus.

To check once from the shell, run `~/.local/bin/tmux-ai-notify list`. If Codex stays in UNKNOWN, run `~/.local/bin/tmux-ai-notify doctor` and check `/hooks`. [Troubleshoot Codex](docs/reference.md#troubleshoot-codex) · [Custom launchers](docs/reference.md#custom-codex-launchers)

## Change notifications or add agents

Reopen the menu at any time. It keeps your current selections.

```sh
~/.local/bin/tmux-ai-notify install
```

- **Notifications** alert you when a task needs input, fails or finishes. Allow iTerm2 or Warp to send notifications. Task titles are hidden by default because they can appear on your lock screen.
- **Tabs** show counts such as `🔴 !1 ⠋2 ✓1 dev01`. Use ←/→ to change the style or Space to turn it off.
- **Click status for panel** enables global tmux mouse mode, which changes scrolling and text selection.

[Preview tab styles](https://carter-ya.github.io/tmux-ai-notify/#alerts) · [Troubleshoot alerts](docs/reference.md#missing-or-duplicate-alerts) · [Change the CLI language](docs/reference.md#language)

## Resume after a restart

Select **Session restore** and save. If tmux-resurrect is missing, follow the installer’s steps to [install it directly or with TPM](docs/reference.md#resume-after-a-restart). Once loaded, press the prefix followed by **Ctrl+s** to save the layout and conversations. After a restart, open tmux and press the prefix followed by **Ctrl+r** to reopen Codex, Claude Code and agy in their original panes. Optionally add tmux-continuum for periodic saves and automatic restore when tmux starts.

## Monitor multiple machines

Install tmux-ai-notify on each machine and verify that SSH can connect without prompting. Replace the host aliases below with yours. Run this in a local terminal **outside tmux** for a live list and desktop alerts.

```sh
~/.local/bin/tmux-ai-notify watch -notify dev-box build-box
```

The list includes your local machine. Press **Ctrl+C** to stop. SSH reports include session names and pane locations. Task titles and project directories stay on each host. [More SSH examples](docs/reference.md#monitor-multiple-hosts)

## Upgrade or uninstall

**Upgrading from tmux-notify (v0.8.3 or earlier)?** Use the command below without uninstalling first. It migrates your settings and hooks to `tmux-ai-notify`. Restart your agents and review the new command in Codex `/hooks`. Update any scripts that call the old binary. The `TMUX_NOTIFY_*` variables and `@tmux_notify_*` options still work.

**Upgrade** to the latest release and keep your settings.

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --upgrade
```

**Uninstall** using the installation record on this machine. Restart the affected agents afterward.

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --uninstall
```

Append `--dry-run` to either command to preview changes. Keep `~/.local/share/tmux-ai-notify/install.json` until removal finishes. It contains configuration backups that may include secrets. Keep it private.

## Security and license

[Security guidance](SECURITY.md#security) · [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE)

tmux-ai-notify supports Claude Code for independent users. Section 2 of the license prohibits Anthropic and the other excluded parties from crawling, indexing, training on or evaluating against this code and documentation. Release archives include separate licenses for Go and third-party dependencies.
