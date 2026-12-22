#!/bin/sh
# Standalone installer for https://carter-ya.github.io/tmux-notify/
set -eu

styled() {
    [ -t "$1" ] && [ "${TERM:-}" != dumb ] && [ -z "${NO_COLOR:-}" ]
}

fail() {
    if styled 2; then
        printf '\033[1;31m❌ tmux-notify\033[0m  %s\n' "$*" >&2
    else
        printf 'tmux-notify: %s\n' "$*" >&2
    fi
    exit 1
}

download() {
    file=$1
    shift
    curl -q -fSL "$@" --proto '=https' --proto-redir '=https' --retry 2 \
        --connect-timeout 15 --max-time 180 "$base/$file" -o "$file"
}

step() {
    if styled 1; then
        printf '  \033[36m[%s/3]\033[0m  %s\n' "$1" "$2"
    fi
}

# stdin may be the installer script. Query the tty again on each frame so
# splitting/resizing a tmux pane also changes the available width.
progress_width() {
    # COLUMNS may still contain the starting width after a resize.
    size=$(stty size <&2 2>/dev/null) || size=
    cols=${size##* }
    case "$cols" in ''|*[!0-9]*) cols=0 ;; esac
    printf '%s' "$cols"
}

progress_fits() {
    [ "$1" -ge 20 ]
}

# Leave a spare column for terminals with automatic margins. With LC_ALL=C
# length counts bytes, a conservative bound for the Chinese labels.
progress_frame() {
    if ! progress_fits "$1"; then
        # Erase the previous frame once, then stay quiet until the pane grows.
        if [ "${meter_visible:-0}" = 1 ]; then
            printf '\r\033[K'
            meter_visible=0
        fi
        return 0
    fi
    meter_visible=1
    LC_ALL=C awk -v cols="$1" -v bytes="$2" -v elapsed="$3" '
        # Redirects may have their own Content-Length.
        /^HTTP\// { ok = ($2 == 200); total = 0 }
        ok && tolower($1) == "content-length:" && $2 ~ /^[0-9]+\r?$/ { total = $2 + 0 }
        END {
            small = sprintf("%.2f MiB", bytes/1048576)
            size = "已下载 " small
            if (total > 0 && total >= bytes) {
                pct = int(100 * bytes / total)
                n = int(pct / 10)
                bar = "[" substr("##########",1,n) substr("----------",1,10-n) "] "
                percent = sprintf("%3d%%  ", pct)
                size = sprintf("%.2f / %.2f MiB", bytes/1048576, total/1048576)
            }
            if (elapsed > 0 && bytes > 0) {
                speed = sprintf("  %.0f KiB/s", bytes/elapsed/1024)
                if (total > bytes) eta = sprintf("  剩余约 %ds", int(((total-bytes)*elapsed-1)/bytes)+1)
            }
            line = "         " bar percent size speed eta
            if (length(line) >= cols) line = "  " percent size speed eta
            if (length(line) >= cols) line = "  " percent size speed
            if (length(line) >= cols) line = "  " percent size
            if (length(line) >= cols) line = size
            if (length(line) >= cols) line = small
            if (length(line) >= cols) line = ""
            printf "\r\033[K\033[36m%s\033[0m", line
        }' headers
}

show_progress() {
    meter_visible=1
    start=$(date +%s)
    while [ -d "$tmp" ]; do
        if [ -f "$archive" ] && [ -f headers ]; then
            progress_frame "$(progress_width)" "$(wc -c < "$archive")" "$(( $(date +%s) - start ))"
        fi
        LC_ALL=C sleep 0.3 || sleep 1
    done
}

stop_progress() {
    kill "$meter" 2>/dev/null || :
    wait "$meter" 2>/dev/null || :
}

download_archive() (
    if ! styled 1 || ! styled 2 || ! progress_fits "$(progress_width)"; then
        download "$archive" --silent
        exit $?
    fi
    if ! command -v awk >/dev/null 2>&1; then
        download "$archive"
        exit $?
    fi
    printf '         正在连接…'
    show_progress &
    meter=$!
    trap stop_progress EXIT
    trap 'exit 1' HUP INT TERM
    rc=0
    stats=$(download "$archive" --silent --dump-header headers \
        --write-out '%{size_download} %{speed_download} %{time_total}') || rc=$?
    stop_progress
    trap - EXIT
    printf '\r\033[K'
    [ "$rc" -eq 0 ] || exit "$rc"
    cols=$(progress_width)
    progress_fits "$cols" || exit 0
    printf '%s\n' "$stats" | LC_ALL=C awk -v cols="$cols" 'NF == 3 {
        line = sprintf("100%%  %.2f MiB", $1/1048576)
        if (length(line) >= cols) next
        details = sprintf("  ·  %.2f MiB/s  ·  %.2f 秒", $2/1048576, $3)
        if (length(line details) < cols) line = line details
        full = "         [##########] " line
        printf "\033[32m%s\033[0m\n", (length(full) < cols ? full : line)
    }'
)

main() {
    case "${1:-}" in
        -h|--help)
            echo '直接运行 sh install.sh，勾选要接入的工具和提醒方式。再次运行可修改设置。'
            echo 'sh install.sh [--agents codex,claude,agy|all] [--tab auto|emoji|dot|color|title|off] [--mouse on|keep] [--desktop on|title|off] [--dry-run]'
            echo 'sh install.sh --upgrade [--mouse on|keep] [--desktop on|title|off] [--dry-run]'
            echo '--mouse on 开启全局鼠标和 AI 摘要点击，tmux 3.4–3.6 无法恢复默认绑定的注释。keep 沿用 tmux 设置。'
            echo 'sh install.sh --uninstall [--dry-run]'
            return ;;
        --uninstall) action=uninstall; shift ;;
        *) action=install ;;
    esac

    case "$(uname -s)" in
        Darwin) os=darwin ;;
        Linux) os=linux ;;
        *) fail '仅支持 macOS 和 Linux' ;;
    esac
    case "$(uname -m)" in
        arm64|aarch64) arch=arm64 ;;
        x86_64|amd64) arch=amd64 ;;
        *) fail '仅支持 arm64 和 amd64' ;;
    esac

    base=https://github.com/carter-ya/tmux-notify/releases/latest/download
    name=tmux-notify-$os-$arch
    archive=$name.tar.gz
    tmp=$(mktemp -d "${TMPDIR:-/tmp}/tmux-notify.XXXXXXXX")
    trap 'rm -rf "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    (
        cd "$tmp"
        export TMUX_NOTIFY_INSTALL_SOURCE=pages
        if styled 1; then
            tool=tmux-notify
            if [ "$action" = uninstall ]; then tool=卸载工具; fi
            printf '\033[1;36m📦 正在下载 %s\033[0m  %s/%s\n' "$tool" "$os" "$arch"
        elif [ "$action" = uninstall ]; then
            echo '正在下载并校验卸载工具…'
        else
            echo '正在下载并校验 tmux-notify…'
        fi
        step 1 '获取校验清单 SHA256SUMS'
        download SHA256SUMS --silent || fail '无法下载 SHA256SUMS'
        # Pass only the selected local filename to the checksum utility.
        grep -E "^[0-9a-f]{64}  $name[.]tar[.]gz$" SHA256SUMS > selected.sha256 ||
            fail '未找到对应平台的 SHA-256 校验值'
        [ "$(wc -l < selected.sha256)" -eq 1 ] || fail '校验值重复'
        step 2 "下载安装包 $archive"
        download_archive || fail "无法下载 $archive"
        step 3 '校验安装包 SHA-256'
        if command -v sha256sum >/dev/null 2>&1; then
            sha256sum -c selected.sha256 >/dev/null || fail '安装包校验失败，已停止'
        elif command -v shasum >/dev/null 2>&1; then
            shasum -a 256 -c selected.sha256 >/dev/null || fail '安装包校验失败，已停止'
        else
            fail '需要 sha256sum 或 shasum'
        fi
        if styled 1; then
            printf '         \033[32m✓ SHA-256 校验通过\033[0m，正在解压…\n'
        fi
        tar -xzf "$archive" "$name/tmux-notify" || fail '安装包解压失败'
        # With curl | sh, stdin belongs to the script. Restore the picker terminal.
        if [ ! -t 0 ] && ( : </dev/tty ) 2>/dev/null; then
            exec </dev/tty
        fi
        exec "./$name/tmux-notify" "$action" "$@"
    )
}

# Keep this invocation last so a partial download cannot start installation.
main "$@"
