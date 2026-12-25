#!/bin/sh
set -eu
cd "$(dirname "$0")"
# Only a local bundle or source checkout has a sibling uninstall script.
export TMUX_NOTIFY_INSTALL_SOURCE=local
# Release bundles contain the native binary next to this script.
if [ -x ./tmux-ai-notify ]; then
    exec ./tmux-ai-notify install "$@"
fi
if command -v go >/dev/null 2>&1; then
    go build -trimpath -o bin/tmux-ai-notify .
    exec ./bin/tmux-ai-notify install "$@"
fi
# Keep this standalone block in sync with i18n.go and the other installers.
detect_locale() {
    case "${TMUX_NOTIFY_LANG:-}" in
        '')
            pref=${HOME:-}/.local/share/tmux-ai-notify/language
            if [ ! -e "$pref" ] && [ -f "${HOME:-}/.local/share/tmux-notify/install.json" ]; then
                pref=${HOME:-}/.local/share/tmux-notify/language
            fi
            if [ -n "${HOME:-}" ] && [ -f "$pref" ] && [ ! -L "$pref" ] &&
                [ "$(wc -c 2>/dev/null < "$pref")" -eq 3 ] 2>/dev/null &&
                IFS= read -r saved 2>/dev/null < "$pref"; then
                case "$saved" in en|zh) printf '%s' "$saved"; return ;; esac
            fi ;;
        [Aa][Uu][Tt][Oo]) ;;
        *) printf '%s' "$TMUX_NOTIFY_LANG"; return ;;
    esac
    platform=$(uname -s 2>/dev/null || :)
    if [ "$platform" = Darwin ]; then
        apple=$(/usr/bin/defaults read -g AppleLanguages 2>/dev/null |
            awk -F '[(),"[:space:]]+' '{ for (i=1; i<=NF; i++) if ($i != "") {print $i; exit} }' 2>/dev/null) || apple=
        if [ -n "$apple" ]; then printf '%s' "$apple"; return; fi
    fi
    value=${LANGUAGE:-}
    while [ "${value#:}" != "$value" ]; do value=${value#:}; done
    value=${value%%:*}
    value=${value:-${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}}
    if [ -z "$value" ] && [ "$platform" = Linux ]; then
        # SUSE shell settings override the system-wide locale.conf.
        for file in /etc/sysconfig/language /etc/locale.conf /etc/default/locale \
            /etc/sysconfig/i18n /etc/env.d/02locale /etc/environment; do
            [ -f "$file" ] && [ -r "$file" ] || continue
            # Parse assignments as data. Never source a locale file.
            value=$(awk '
                {
                    sub(/#.*/, "")
                    sub(/^[[:space:]]+/, "")
                    sub(/[[:space:]]+$/, "")
                    sub(/^export[[:space:]]+/, "")
                    if (FILENAME ~ /\/sysconfig\/language$/) sub(/^RC_/, "")
                }
                /^(LANGUAGE|LC_ALL|LC_MESSAGES|LANG)[[:space:]]*=[[:space:]]*("[a-zA-Z0-9_.@:-]*"|\047[a-zA-Z0-9_.@:-]*\047|[a-zA-Z0-9_.@:-]*)$/ {
                    gsub(/[[:space:]"\047]/, "")
                    split($0, a, "=")
                    v[a[1]]=a[2]
                }
                END {
                    n=split(v["LANGUAGE"], a, ":")
                    for (i=1; i<=n; i++) if (a[i] != "") { print a[i]; exit }
                    print (v["LC_ALL"] != "" ? v["LC_ALL"] : v["LC_MESSAGES"] != "" ? v["LC_MESSAGES"] : v["LANG"])
                }' "$file" 2>/dev/null) || value=
            [ -z "$value" ] || break
        done
    fi
    printf '%s' "$value"
}
case "$(detect_locale)" in
    [Zz][Hh]|[Zz][Hh][_.@-]*) lang=zh ;;
    *) lang=en ;;
esac
if [ "$lang" = zh ]; then
    echo '源码安装建议使用 Go 1.27.5+。也可直接使用对应平台的二进制安装包。' >&2
else
    echo 'Use Go 1.27.5+ to build from source, or download the binary release for your platform.' >&2
fi
exit 1
