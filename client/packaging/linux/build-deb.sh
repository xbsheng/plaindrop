#!/bin/sh
set -eu
if [ "$#" -ne 2 ]; then
    echo "Usage: $0 VERSION OUTPUT_DIRECTORY" >&2
    exit 2
fi
version=$1
if ! dpkg --validate-version "$version"; then exit 2; fi
output=$2
mkdir -p "$output"
output="$(cd "$output" && pwd)"
cd "$(dirname "$0")/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
pkg="$work/root"
arch="$(dpkg --print-architecture)"
build_arch="$(CGO_ENABLED=1 go env GOARCH)"
case "$arch:$build_arch" in
    amd64:amd64|arm64:arm64|i386:386|armhf:arm|ppc64el:ppc64le|s390x:s390x) ;;
    *) echo "Go architecture $build_arch does not match Debian architecture $arch." >&2; exit 2 ;;
esac

mkdir -p "$pkg/DEBIAN" "$pkg/usr/bin"
CGO_ENABLED=1 go build -trimpath -o "$pkg/usr/bin/plaindrop" .
install -Dm644 packaging/linux/plaindrop.desktop "$pkg/usr/share/applications/plaindrop.desktop"
install -Dm644 packaging/icons/plaindrop.svg "$pkg/usr/share/icons/hicolor/scalable/apps/plaindrop.svg"
install -Dm644 packaging/linux/plaindrop-symbolic.svg "$pkg/usr/share/icons/hicolor/scalable/apps/plaindrop-symbolic.svg"
install -Dm644 packaging/linux/README.md "$pkg/usr/share/doc/plaindrop/README.md"
printf '%s\n' \
    'Package: plaindrop' \
    "Version: $version" \
    'Section: utils' \
    'Priority: optional' \
    "Architecture: $arch" \
    'Maintainer: PlainDrop maintainers' \
    'Depends: libc6, libglib2.0-0, libgtk-3-0, libayatana-appindicator3-1, libx11-6, libxfixes3, libxres1, libxml2, librsvg2-common' \
    'Description: Plain text clipboard utility for X11 with a Linux desktop tray' \
    > "$pkg/DEBIAN/control"
dpkg-deb --root-owner-group --build "$pkg" "$output"
