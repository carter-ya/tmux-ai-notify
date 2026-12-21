#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p dist
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
for os in darwin linux; do
    for arch in arm64 amd64; do
        name=tmux-notify-$os-$arch
        mkdir -p "$build/$name"
        CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags='-s -w' -o "$build/$name/tmux-notify" .
        cp install.sh uninstall.sh README.md VERSION "$build/$name/"
        if [ "$os" = darwin ]; then
            cp install.sh "$build/$name/安装.command"
            cp uninstall.sh "$build/$name/卸载.command"
        fi
        cp -R examples docs "$build/$name/"
        cp "$(go list -m -f '{{.Dir}}' github.com/pelletier/go-toml/v2)/LICENSE" "$build/$name/go-toml-LICENSE"
        for module in sys term; do
            cp "$(go list -m -f '{{.Dir}}' "golang.org/x/$module")/LICENSE" "$build/$name/x-$module-LICENSE"
        done
        COPYFILE_DISABLE=1 tar -czf "dist/$name.tar.gz" -C "$build" "$name"
    done
done
