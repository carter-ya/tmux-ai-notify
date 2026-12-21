#!/bin/sh
# Run in a fresh, local iTerm2 tab. No agent or tmux configuration required.
set -eu

mode=${1:-color}
case "$mode" in
    color|dot|emoji) ;;
    *) echo "Usage: $0 [color|dot|emoji]" >&2; exit 2 ;;
esac

if [ ! -t 1 ] || [ "${TERM_PROGRAM:-}" != iTerm.app ] ||
   [ -n "${TMUX:-}${STY:-}${SSH_CONNECTION:-}${SSH_TTY:-}" ]; then
    echo '请在本机 iTerm2 新建的普通 Tab 中运行，避开 SSH、tmux 和 screen。' >&2
    exit 1
fi

if [ "$mode" = emoji ]; then
    trap 'printf "\033]0;\007"' EXIT
    trap 'exit 130' INT TERM HUP
    echo '标题预览 · 切换到另一个标签页，观察后台输出时的彩色圆点。'
    for state in run wait; do
        for frame in ⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏; do
            case "$state" in
                run) label="🟡 ${frame}1 dev-server" ;;
                wait) label="🔴 !2 ${frame}3 ✓4 production" ;;
            esac
            printf '\033]0;%s\007\r\033[K%s' "$label" "$label"
            sleep 0.5
        done
    done
    printf '\033]0;🟢 ✓5 ○4 TK-M6\007\r\033[K🟢 ✓5 ○4 TK-M6\n'
    sleep 6
    exit
fi

paint() {
    case "$mode" in
        color) printf '\033]1337;SetColors=tab=%s\007' "${1:-default}" ;;
        dot)   printf '\033]21337;indicator=%s\007' "${1:+#$1}" ;;
    esac
}

trap 'paint ""' EXIT
trap 'exit 130' INT TERM HUP
for state in RUN WAIT DONE; do
    case "$state" in
        RUN)  rgb=ECA72C ;;
        WAIT) rgb=E05252 ;;
        DONE) rgb=20AE78 ;;
    esac
    paint "$rgb"
    printf '%s  #%s\n' "$state" "$rgb"
    sleep 2
done
