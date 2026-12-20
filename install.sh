#!/bin/sh
set -eu
cd "$(dirname "$0")"
# Release bundles contain the native binary next to this script.
if [ -x ./tmux-notify ]; then
    exec ./tmux-notify install "$@"
fi
if command -v go >/dev/null 2>&1; then
    go build -o bin/tmux-notify .
    exec ./bin/tmux-notify install "$@"
fi
echo '源码安装需要 Go 1.22+。也可直接使用对应平台的二进制安装包。' >&2
exit 1
