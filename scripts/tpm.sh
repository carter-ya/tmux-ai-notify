#!/bin/sh
# Called from the initial popup or as an asynchronous, non-interactive job.
set -eu
root=$(CDPATH='' cd -P "$(dirname "$0")/.." && pwd)
TMUX_NOTIFY_TPM_VERSION=$(cat "$root/VERSION")
TMUX_NOTIFY_SOCKET=$(tmux display-message -p '#{socket_path}')
export TMUX_NOTIFY_TPM_VERSION TMUX_NOTIFY_SOCKET
share=$HOME/.local/share/tmux-ai-notify
mode=${1:-setup}
case "$mode" in
    setup) set -- --tpm ;;
    upgrade)
        [ -f "$share/install.json" ] || exit 0
        set -- --tpm --upgrade ;;
    provision)
        [ ! -f "$share/install.json" ] || exit 0
        agents=$(tmux show-options -gqv @tmux_notify_agents)
        [ -n "$agents" ] || exit 0
        set -- --tpm --agents "$agents"
        # Desktop and session settings already have native tmux options.
        for name in tab mouse; do
            value=$(tmux show-options -gqv "@tmux_notify_$name")
            if [ -n "$value" ]; then set -- "$@" "--$name" "$value"; fi
        done ;;
    *) exit 2 ;;
esac

# TPM may reload twice during one install. Serialize background downloads
# per server, and leave the current version available if a download fails.
if ! tmux set-option -go @tn_tpm_busy 1 2>/dev/null; then
    tmux display-message 'tmux-ai-notify: setup already running'
    exit 0
fi
trap 'tmux set-option -gu @tn_tpm_busy || :' EXIT
trap 'exit 1' HUP INT TERM

rc=0
sh "$root/pages/install.sh" "$@" || rc=$?
if [ "$mode" = setup ]; then
    printf '\n%s' 'Enter ↵ '
    read -r answer || :
elif [ "$rc" -ne 0 ] || [ ! -x "$HOME/.local/bin/tmux-ai-notify" ]; then
    tmux display-message 'tmux-ai-notify: setup failed. Run sh "#{@tn_tpm_dir}/scripts/tpm.sh" setup in a pane.'
    exit 1
elif [ "$mode" = provision ]; then
    tmux display-message 'tmux-ai-notify: restart agents, review Codex /hooks, then press prefix + N.'
fi
exit "$rc"
