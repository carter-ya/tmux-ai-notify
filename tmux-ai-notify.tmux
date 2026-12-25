#!/bin/sh
# TPM executes this on every reload. Keep the synchronous path local.
set -eu
root=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
tmux set-option -g @tn_tpm_dir "$root"
share=$HOME/.local/share/tmux-ai-notify
version=$(cat "$root/VERSION")
if [ -f "$share/install.json" ]; then
    header=$(head -n 1 "$share/tmux.conf" 2>/dev/null || :)
    case "$header" in
        '# tmux-ai-notify TPM '*) installed=${header#"# tmux-ai-notify TPM "} ;;
        *) # A standalone install already owns its source-file block.
            exit 0 ;;
    esac
    if [ -x "$HOME/.local/bin/tmux-ai-notify" ]; then
        tmux source-file "$share/tmux.conf"
        # Never downgrade an installation shared with a newer checkout.
        if [ "$installed" = "$version" ] || ! awk -v have="$installed" -v want="$version" 'BEGIN {
            if (split(have, a, /[.]/) != 3 || split(want, b, /[.]/) != 3) exit 1
            for (i=1;i<=3;i++) if (a[i]+0 != b[i]+0) exit !(a[i]+0 < b[i]+0)
            exit 1
        }'; then exit 0; fi
    fi
    tmux run-shell -b 'sh #{q:@tn_tpm_dir}/scripts/tpm.sh upgrade'
    exit 0
fi

# Save the exact temporary binding. The installed snippet will only replace
# it if it is still ours and hasn't been annotated or made repeatable.
key_n() {
    tmux list-keys | sed -nE '/^bind-key[[:space:]]+(-r[[:space:]]+)?-T[[:space:]]+prefix[[:space:]]+N[[:space:]]+/p'
}
if [ -z "$(key_n)" ]; then
    tmux bind-key N display-popup -E -w 90% -h 80% sh "$root/scripts/tpm.sh" setup
    tmux set-option -g @tn_binding "$(key_n)"
fi
# Only an explicit list opts into unattended first-time changes to agent hooks.
if [ -n "$(tmux show-options -gqv @tmux_notify_agents)" ]; then
    tmux run-shell -b 'sh #{q:@tn_tpm_dir}/scripts/tpm.sh provision'
fi
