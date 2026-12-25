#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 022
mkdir -p dist
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT

# Normalize ownership and omit macOS metadata with both GNU tar and bsdtar.
case "$(tar --version)" in
    *"GNU tar"*) set -- --owner=0 --group=0 --numeric-owner ;;
    *bsdtar*) set -- --uid 0 --gid 0 --uname root --gname root --no-xattrs --no-acls --no-fflags ;;
    *) echo '打包需要 GNU tar 或 bsdtar。' >&2; exit 1 ;;
esac

go mod download
for os in darwin linux; do
    for arch in arm64 amd64; do
        name=tmux-ai-notify-$os-$arch
        dir=$build/$name
        mkdir -p "$dir/examples" "$dir/docs"
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$dir/tmux-ai-notify" .
        cp install.sh uninstall.sh README.md README.zh-CN.md SECURITY.md LICENSE VERSION "$dir/"
        if [ "$os" = darwin ]; then
            cp install.sh "$dir/安装.command"
            cp uninstall.sh "$dir/卸载.command"
        fi
        # Never bundle untracked local files from docs or examples.
        cp examples/iterm-tab-preview.sh examples/title.conf examples/tmux.conf "$dir/examples/"
        cp docs/reference.md docs/reference.zh-CN.md docs/tab-colors.md "$dir/docs/"
        cp "$(go env GOROOT)/LICENSE" "$dir/go-LICENSE"
        cp "$(go list -m -f '{{.Dir}}' github.com/pelletier/go-toml/v2)/LICENSE" "$dir/go-toml-LICENSE"
        cp "$(go list -m -f '{{.Dir}}' github.com/rivo/uniseg)/LICENSE.txt" "$dir/uniseg-LICENSE"
        for module in sys term; do
            cp "$(go list -m -f '{{.Dir}}' "golang.org/x/$module")/LICENSE" "$dir/x-$module-LICENSE"
        done
        COPYFILE_DISABLE=1 tar "$@" -czf "$build/$name.tar.gz" -C "$build" "$name"
    done
done

cd "$build"
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum *.tar.gz > SHA256SUMS
else
    shasum -a 256 *.tar.gz > SHA256SUMS
fi
cd - >/dev/null
mv "$build"/*.tar.gz "$build/SHA256SUMS" dist/
