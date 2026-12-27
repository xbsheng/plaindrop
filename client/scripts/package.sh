#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
out=${1:-dist}
mkdir -p "$out"
os=$(go env GOOS)
arch=$(go env GOARCH)
version=$(cat VERSION)
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT
trap 'exit 1' HUP INT TERM
case "$os" in
	darwin)
		app="$temp/PlainDrop.app"
		sh packaging/macos/build.sh "$app"
		plutil -lint "$app/Contents/Info.plist"
		codesign --verify --strict "$app"
		ditto -c -k --norsrc --keepParent "$app" "$out/PlainDrop-$version-darwin-$arch.zip"
		;;
	linux)
		mkdir -p "$temp/PlainDrop/icons"
		CGO_ENABLED=1 go build -trimpath -o "$temp/PlainDrop/plaindrop" .
		cp README.md "$temp/PlainDrop/"
		cp packaging/icons/plaindrop.svg packaging/linux/plaindrop-symbolic.svg "$temp/PlainDrop/icons/"
		tar -C "$temp" -czf "$out/PlainDrop-$version-linux-$arch.tar.gz" PlainDrop
		;;
	*)
		echo "Use scripts/package.ps1 for Windows." >&2
		exit 1
		;;
esac
