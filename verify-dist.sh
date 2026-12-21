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
native=tmux-notify-$(go env GOHOSTOS)-$(go env GOHOSTARCH)
for os in darwin linux; do
    for arch in arm64 amd64; do
        name=tmux-notify-$os-$arch
        dir=$tmp/$name
        grep -Eq "^[0-9a-f]{64}  $name[.]tar[.]gz$" dist/SHA256SUMS
        tar -xzf "dist/$name.tar.gz" -C "$tmp"
        for f in tmux-notify install.sh uninstall.sh; do test -x "$dir/$f"; done
        if [ "$os" = darwin ]; then
            test -x "$dir/安装.command"
            test -x "$dir/卸载.command"
        fi
        for f in VERSION README.md LICENSE SECURITY.md; do cmp "$f" "$dir/$f"; done
        go version -m "$dir/tmux-notify" > "$tmp/buildinfo"
        grep -q "GOOS=$os$" "$tmp/buildinfo"
        grep -q "GOARCH=$arch$" "$tmp/buildinfo"
        grep -q -- '-trimpath=true' "$tmp/buildinfo"
    done
done

export HOME="$tmp/home" TMUX_NOTIFY_SOCKET="$tmp/absent" PATH="$tmp:$PATH"
unset TMUX TMUX_PANE XDG_CACHE_HOME XDG_CONFIG_HOME CODEX_HOME CLAUDE_CONFIG_DIR
mkdir "$HOME"
ln -s /bin/false "$tmp/codex"
"$tmp/$native/install.sh" --agents codex --tab off
test "$("$HOME/.local/bin/tmux-notify" --version)" = "tmux-notify $(cat VERSION)"
"$tmp/$native/install.sh" --upgrade
"$tmp/$native/uninstall.sh"
test ! -e "$HOME/.local/bin/tmux-notify"
test ! -e "$HOME/.local/share/tmux-notify/install.json"
