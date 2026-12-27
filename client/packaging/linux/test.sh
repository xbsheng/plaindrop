#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
suite="$(pwd)/packaging/linux"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

export HOME="$work/home"
export XDG_CONFIG_HOME="$work/config"
export XDG_RUNTIME_DIR="$work/runtime"
export XDG_CACHE_HOME="$work/cache"
export GOCACHE="$work/go-cache"
mkdir -m 700 "$HOME" "$XDG_RUNTIME_DIR"
unset DISPLAY WAYLAND_DISPLAY WAYLAND_SOCKET DBUS_SESSION_BUS_ADDRESS
export XDG_SESSION_TYPE=x11 GDK_BACKEND=x11
export NO_AT_BRIDGE=1 LANGUAGE=en_US

go vet ./...
go test -race ./...
if [ "$#" -gt 0 ]; then
    cp "$1" "$work/plaindrop"
else
    go build -trimpath -o "$work/plaindrop" .
fi
if [ "$#" -gt 1 ]; then
    cp "$2" "$work/fixture"
else
    cc -Wall -Wextra -Werror "$suite/fixture.c" -lX11 -o "$work/fixture"
fi
dbus-run-session -- xvfb-run -a python3 "$suite/test-x11.py" "$work"

if command -v weston >/dev/null 2>&1; then
    export XDG_SESSION_TYPE=wayland GDK_BACKEND=wayland WAYLAND_DISPLAY=plaindrop-test
    dbus-run-session -- xvfb-run -a "$suite/test-wayland.sh" "$work"
fi
