#!/bin/sh
set -eu
cd "$(dirname "$0")"

# Verify the installed binary as data. Never use it to verify itself.
if [ -f ./go.mod ]; then
    exec go run . uninstall "$@"
fi
if [ -x ./tmux-notify ] && ! [ ./tmux-notify -ef "$HOME/.local/bin/tmux-notify" ]; then
    exec ./tmux-notify uninstall "$@"
fi
echo '请从完整的原安装包或源码目录执行 ./uninstall.sh。' >&2
exit 1
