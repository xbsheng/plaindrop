#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    echo "Usage: sh packaging/macos/build.sh /path/to/PlainDrop.app" >&2
    exit 2
fi
case "$1" in
    *.app) ;;
    *) echo "The destination must end in .app" >&2; exit 2 ;;
esac
case "$1" in
    /*) destination=$1 ;;
    *) destination=$PWD/$1 ;;
esac
if [ -e "$destination" ] || [ -L "$destination" ]; then
    echo "The destination already exists" >&2
    exit 1
fi

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
parent=$(dirname -- "$destination")
scratch=$(mktemp -d "$parent/.plaindrop.XXXXXX")
trap 'rm -rf "$scratch"' EXIT
bundle="$scratch/PlainDrop.app"
mkdir -p "$bundle/Contents/MacOS" "$bundle/Contents/Resources"
cp "$root/packaging/macos/PlainDrop.icns" "$root/packaging/icons/PlainDropTray.png" "$bundle/Contents/Resources/"
cp "$root/packaging/macos/Info.plist" "$bundle/Contents/Info.plist"
cd "$root"
MACOSX_DEPLOYMENT_TARGET=14.0 CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o "$bundle/Contents/MacOS/PlainDrop" .
codesign --force --sign - "$bundle"
mv -n "$bundle" "$destination"
test ! -e "$bundle"
