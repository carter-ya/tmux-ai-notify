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
# Match language() in i18n.go, including locales such as zh_CN.UTF-8.
locale_name=${TMUX_NOTIFY_LANG:-auto}
case "$locale_name" in
    [Aa][Uu][Tt][Oo]) locale_name=${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} ;;
esac
case "$locale_name" in
    [Zz][Hh]|[Zz][Hh][_.@-]*) echo '请从完整的原安装包或源码目录执行 ./uninstall.sh。' >&2 ;;
    *) echo 'Run ./uninstall.sh from the complete original release bundle or source directory.' >&2 ;;
esac
exit 1
