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
# Match language() in i18n.go, including locales such as zh_CN.UTF-8.
locale_name=${TMUX_NOTIFY_LANG:-auto}
case "$locale_name" in
    [Aa][Uu][Tt][Oo]) locale_name=${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} ;;
esac
case "$locale_name" in
    [Zz][Hh]|[Zz][Hh][_.@-]*) echo '源码安装建议使用 Go 1.27.5+。也可直接使用对应平台的二进制安装包。' >&2 ;;
    *) echo 'Use Go 1.27.5+ to build from source, or download the binary release for your platform.' >&2 ;;
esac
exit 1
