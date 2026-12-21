#!/bin/sh
# Standalone installer for https://carter-ya.github.io/tmux-notify/
set -eu

fail() {
    printf 'tmux-notify: %s\n' "$*" >&2
    exit 1
}

download() {
    curl -q -fsSL --proto '=https' --proto-redir '=https' --retry 2 \
        --connect-timeout 15 --max-time 180 "$base/$1" -o "$1"
}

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
        if [ "$action" = uninstall ]; then
            echo '正在下载并校验卸载工具…'
        else
            echo '正在下载并校验 tmux-notify…'
        fi
        download SHA256SUMS
        download "$archive"
        # Pass only the selected local filename to the checksum utility.
        grep -E "^[0-9a-f]{64}  $name[.]tar[.]gz$" SHA256SUMS > selected.sha256 ||
            fail '未找到对应平台的 SHA-256 校验值'
        [ "$(wc -l < selected.sha256)" -eq 1 ] || fail '校验值重复'
        if command -v sha256sum >/dev/null 2>&1; then
            sha256sum -c selected.sha256 >/dev/null || fail '安装包校验失败，已停止'
        elif command -v shasum >/dev/null 2>&1; then
            shasum -a 256 -c selected.sha256 >/dev/null || fail '安装包校验失败，已停止'
        else
            fail '需要 sha256sum 或 shasum'
        fi
        tar -xzf "$archive" "$name/tmux-notify"
        # With curl | sh, stdin belongs to the script. Restore the picker terminal.
        if [ ! -t 0 ] && ( : </dev/tty ) 2>/dev/null; then
            exec </dev/tty
        fi
        exec "./$name/tmux-notify" "$action" "$@"
    )
}

# Keep this invocation last so a partial download cannot start installation.
main "$@"
