#!/bin/sh
# Smoke-test the native bundle in an isolated home, never a user's installation.
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(
    cd dist
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -c SHA256SUMS
    else
        shasum -a 256 -c SHA256SUMS
    fi
)
native=tmux-ai-notify-$(go env GOHOSTOS)-$(go env GOHOSTARCH)
for os in darwin linux; do
    for arch in arm64 amd64; do
        name=tmux-ai-notify-$os-$arch
        dir=$tmp/$name
        grep -Eq "^[0-9a-f]{64}  $name[.]tar[.]gz$" dist/SHA256SUMS
        tar -xzf "dist/$name.tar.gz" -C "$tmp"
        for f in tmux-ai-notify install.sh uninstall.sh; do test -x "$dir/$f"; done
        if [ "$os" = darwin ]; then
            test -x "$dir/安装.command"
            test -x "$dir/卸载.command"
        fi
        for f in VERSION README.md README.zh-CN.md docs/reference.md docs/reference.zh-CN.md docs/tab-colors.md LICENSE SECURITY.md; do
            cmp "$f" "$dir/$f"
        done
        test -s "$dir/uniseg-LICENSE"
        go version -m "$dir/tmux-ai-notify" > "$tmp/buildinfo"
        grep -q "GOOS=$os$" "$tmp/buildinfo"
        grep -q "GOARCH=$arch$" "$tmp/buildinfo"
        grep -q -- '-trimpath=true' "$tmp/buildinfo"
    done
done

export HOME="$tmp/home" TMUX_NOTIFY_SOCKET="$tmp/absent" PATH="$tmp:$PATH"
unset TMUX TMUX_PANE XDG_CACHE_HOME XDG_CONFIG_HOME CODEX_HOME CLAUDE_CONFIG_DIR ZDOTDIR
export SHELL=/bin/bash TMUX_NOTIFY_LANG=zh
mkdir "$HOME"
for agent in codex agy; do
    printf '#!/bin/sh\nexit 1\n' > "$tmp/$agent"
    chmod +x "$tmp/$agent"
done
"$tmp/$native/install.sh" --agents codex --tab off > "$tmp/local.log"
test ! -e "$HOME/.codex/config.toml"
grep -Fq 'tui.terminal_title' "$HOME/.bashrc"
grep -Fq './uninstall.sh' "$tmp/local.log"
test "$("$HOME/.local/bin/tmux-ai-notify" --version)" = "tmux-ai-notify $(cat VERSION)"
"$tmp/$native/install.sh" --upgrade
"$tmp/$native/uninstall.sh"
test ! -e "$HOME/.bashrc"
test ! -e "$HOME/.profile"
test ! -e "$HOME/.local/bin/tmux-ai-notify"
test ! -e "$HOME/.local/share/tmux-ai-notify/install.json"

# Exercise the public installer without contacting GitHub or using a real CLI.
export PACKAGES="$PWD/dist" TMPDIR="$tmp/downloads"
mkdir "$TMPDIR"
cat > "$tmp/curl" <<'MOCK'
#!/bin/sh
set -eu
while [ "$#" -gt 3 ]; do shift; done
test "$1" = "https://github.com/carter-ya/tmux-ai-notify/releases/${EXPECTED_DOWNLOAD:-latest/download}/$3"
test "$2" = "-o"
cp "$PACKAGES/$3" "$3"
if [ "${CORRUPT:-}" = yes ] && [ "$3" != SHA256SUMS ]; then
    printf 'corrupt' >> "$3"
fi
MOCK
chmod +x "$tmp/curl"
if CORRUPT=yes sh pages/install.sh --agents codex > "$tmp/failed" 2>&1; then
    echo 'Accepted a modified package' >&2
    exit 1
fi
test ! -e "$HOME/.local/bin/tmux-ai-notify"
sh -s -- --agents codex --dry-run < pages/install.sh > "$tmp/preview.log"
grep -Fq '创建 主程序  ~/.local/bin/tmux-ai-notify' "$tmp/preview.log"
grep -Fq '安装记录和配置备份' "$tmp/preview.log"
test ! -e "$HOME/.local/bin/tmux-ai-notify"
sh -s -- --agents codex,agy < pages/install.sh > "$tmp/online.log"
grep -Fq 'Codex CLI、Antigravity (agy)' "$tmp/online.log"
grep -Fq '/hooks' "$tmp/online.log"
grep -Fq '~/.local/bin/tmux-ai-notify list' "$tmp/online.log"
grep -Fq 'curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --uninstall' "$tmp/online.log"
if grep -Eq 'uninstall[.]sh|install[.]json|hooks[.]json|[.]tmux[.]conf|原安装包' "$tmp/online.log"; then
    echo 'Online installation showed local-only instructions or raw file changes' >&2
    exit 1
fi
test "$("$HOME/.local/bin/tmux-ai-notify" --version)" = "tmux-ai-notify $(cat VERSION)"
TERM=xterm-256color NO_COLOR= sh -s -- --upgrade --mouse on < pages/install.sh > "$tmp/mouse.log"
grep -Fq '正在下载并校验 tmux-ai-notify' "$tmp/mouse.log"
if grep -F -e "$(printf '\033')" -e '📦' -e '✅' "$tmp/mouse.log" >/dev/null; then
    echo 'Redirected upgrade output contains terminal styling' >&2
    exit 1
fi
grep -Fq '状态栏点击' "$tmp/mouse.log"
grep -Fq 'manage_mouse=on' "$HOME/.local/share/tmux-ai-notify/tmux.conf"
TMUX_NOTIFY_LANG=en sh pages/install.sh --upgrade --mouse keep > "$tmp/en.log"
grep -Fq 'Downloading and verifying tmux-ai-notify' "$tmp/en.log"
grep -Fq 'Codex CLI, Antigravity (agy)' "$tmp/en.log"
grep -Fq 'Tab status' "$tmp/en.log"
grep -Fq 'manage_mouse=keep' "$HOME/.local/share/tmux-ai-notify/tmux.conf"
sh pages/install.sh --uninstall --dry-run > "$tmp/preview.log"
grep -Fq '删除 主程序' "$tmp/preview.log"
test -x "$HOME/.local/bin/tmux-ai-notify"
(cd "$tmp" && sh -s -- --uninstall) < pages/install.sh
test ! -e "$HOME/.local/bin/tmux-ai-notify"
test ! -e "$HOME/.local/share/tmux-ai-notify/install.json"
test -z "$(ls -A "$TMPDIR")"

# TPM installs use matching release assets, leave the user's config alone
# and retain the same loader for subsequent settings changes.
test -x ./tmux-ai-notify.tmux
sh -n tmux-ai-notify.tmux
sh -n scripts/tpm.sh
printf "%s\n" "set -g @plugin 'carter-ya/tmux-ai-notify'" > "$HOME/.tmux.conf"
cp "$HOME/.tmux.conf" "$tmp/original"
EXPECTED_DOWNLOAD="download/v$(cat VERSION)" TMUX_NOTIFY_TPM_VERSION="$(cat VERSION)" \
    sh pages/install.sh --tpm --agents codex > "$tmp/tpm.log"
grep -Fxq "# tmux-ai-notify TPM $(cat VERSION)" "$HOME/.local/share/tmux-ai-notify/tmux.conf"
"$HOME/.local/bin/tmux-ai-notify" install --upgrade > "$tmp/tpm-upgrade.log"
cmp "$tmp/original" "$HOME/.tmux.conf"
"$tmp/$native/uninstall.sh" > "$tmp/tpm-uninstall.log"
cmp "$tmp/original" "$HOME/.tmux.conf"
