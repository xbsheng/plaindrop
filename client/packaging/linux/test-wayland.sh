#!/bin/sh
set -eu
work="$1"
weston --backend=x11-backend.so --use-pixman --socket="$WAYLAND_DISPLAY" --idle-time=0 >"$work/weston.log" 2>&1 &
weston_pid=$!
app_pid=
fixture_pid=
cleanup() {
    if [ -n "$app_pid" ]; then
        kill "$app_pid" 2>/dev/null || true
        wait "$app_pid" || true
    fi
    if [ -n "$fixture_pid" ]; then
        kill "$fixture_pid" 2>/dev/null || true
        wait "$fixture_pid" || true
    fi
    kill "$weston_pid" 2>/dev/null || true
    wait "$weston_pid" || true
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
count=0
until [ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]; do
    count=$((count+1))
    if [ "$count" -ge 80 ]; then cat "$work/weston.log"; exit 1; fi
    sleep 0.05
done
"$work/plaindrop" --settings &
app_pid=$!
gdbus wait --session --timeout 5 io.github.plaindrop.PlainDrop
timeout 5 "$work/plaindrop" --clean
"$work/fixture" rich 'X11 selection must not change' >"$work/ready" &
fixture_pid=$!
count=0
until grep -qx READY "$work/ready"; do
    count=$((count+1))
    [ "$count" -lt 80 ] || exit 1
    sleep 0.05
done
timeout 5 "$work/plaindrop" --clean
sleep 0.1
timeout 5 xclip -selection clipboard -o -t text/html >/dev/null
kill -TERM "$app_pid"
wait "$app_pid"
app_pid=
echo "Wayland settings and manual command forwarding passed"
