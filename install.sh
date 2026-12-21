#!/bin/sh
set -eu
cd "$(dirname "$0")"
# Only a local bundle or source checkout has a sibling uninstall script.
export TMUX_NOTIFY_INSTALL_SOURCE=local
# Release bundles contain the native binary next to this script.
if [ -x ./tmux-notify ]; then
    exec ./tmux-notify install "$@"
fi
if command -v go >/dev/null 2>&1; then
    go build -trimpath -o bin/tmux-notify .
    exec ./bin/tmux-notify install "$@"
fi
echo '源码安装建议使用 Go 1.27.5+。也可直接使用对应平台的二进制安装包。' >&2
exit 1
