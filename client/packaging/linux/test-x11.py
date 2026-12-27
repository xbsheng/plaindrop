#!/usr/bin/env python3
"""Exercise the application and synthetic selections on an isolated X server."""
import json
import os
import selectors
import shutil
import subprocess
import sys
import time
from pathlib import Path

import dbus

work = Path(sys.argv[1])
app = work / "plaindrop"
fixture = work / "fixture"
assert os.environ["DISPLAY"]
assert os.environ["DBUS_SESSION_BUS_ADDRESS"]


def start(*argv):
    process = subprocess.Popen(argv, stdout=subprocess.PIPE)
    children.append(process)
    assert read_message(process) == b"READY\n"
    return process


def read_message(process):
    with selectors.DefaultSelector() as waiting:
        waiting.register(process.stdout, selectors.EVENT_READ)
        assert waiting.select(5), f"startup timed out for {process.args}"
        return process.stdout.readline()


def clipboard(target):
    return subprocess.run(
        ["xclip", "-selection", "clipboard", "-o", "-t", target],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        timeout=2,
        check=True,
    ).stdout


def offers():
    return set(clipboard("TARGETS").decode().splitlines())


def wait_for(condition, description):
    deadline = time.monotonic() + 3
    while time.monotonic() < deadline:
        if condition():
            return
        time.sleep(0.025)
    raise AssertionError(description)


def check_preserved(mode, extra=None, binary=fixture):
    start(binary, mode, "Synthetic unsafe data")
    time.sleep(0.12)
    assert "text/html" in offers(), mode
    if extra:
        assert extra in offers(), mode


def command(option):
    subprocess.run([app, option], timeout=3, check=True)


children = []
try:
    watcher = start(sys.executable, Path(__file__).with_name("mock-tray.py"))
    start(fixture, "rich", "already present")
    daemon = subprocess.Popen([app])
    children.append(daemon)
    wait_for(
        lambda: "'io.github.plaindrop.PlainDrop'".encode() in subprocess.check_output(
            ["gdbus", "call", "--session", "--dest", "org.freedesktop.DBus",
             "--object-path", "/org/freedesktop/DBus", "--method",
             "org.freedesktop.DBus.ListNames"]
        ),
        "primary D-Bus instance did not register",
    )
    name, path = json.loads(read_message(watcher))
    bus = dbus.SessionBus()
    indicator = bus.get_object(name, path)
    properties = dbus.Interface(indicator, "org.freedesktop.DBus.Properties")
    exported_menu = properties.Get("org.kde.StatusNotifierItem", "Menu")
    menu = dbus.Interface(bus.get_object(name, exported_menu), "com.canonical.dbusmenu")
    expected_entries = {
        "Clean automatically", "Skip next eligible copy", "Clean clipboard now",
        "Remove URL tracking", "Settings…", "Quit",
    }
    entries = {}

    def exported_entries_ready():
        _, layout = menu.GetLayout(0, 1, dbus.Array([], signature="s"))
        entries.update({entry[1]["label"]: entry[0] for entry in layout[2] if "label" in entry[1]})
        return set(entries) == expected_entries

    wait_for(exported_entries_ready, "the D-Bus menu did not export all entries")

    def click(label):
        menu.Event(entries[label], "clicked", dbus.Int32(0), dbus.UInt32(0))

    def skip_state():
        return menu.GetProperty(entries["Skip next eligible copy"], "toggle-state")

    config = Path(os.environ["XDG_CONFIG_HOME"]) / "PlainDrop" / "config.json"

    def setting_is(key, value):
        return config.exists() and json.loads(config.read_text()).get(key) == value

    assert "text/html" in offers(), "startup processed the previous selection"
    command("--clean")
    wait_for(lambda: "text/html" not in offers(), "manual cleaning did not remove HTML")
    assert clipboard("UTF8_STRING") == b"already present"
    assert daemon.poll() is None, "primary daemon exited after second launch"
    command("--settings")

    start(fixture, "rich", "你好, PlainDrop!")
    wait_for(lambda: "text/html" not in offers(), "automatic cleaning did not remove HTML")
    assert clipboard("UTF8_STRING") == "你好, PlainDrop!".encode()
    assert offers() == {"TARGETS", "TIMESTAMP", "UTF8_STRING", "text/plain;charset=utf-8"}

    start(fixture, "plain", "plain text")
    time.sleep(0.12)
    assert offers() == {"TARGETS", "UTF8_STRING"}
    assert clipboard("UTF8_STRING") == b"plain text"

    check_preserved("mixed", "image/png")
    check_preserved("files", "text/uri-list")
    check_preserved("sensitive", "x-kde-passwordManagerHint")
    check_preserved("unknown", "application/x-custom")
    check_preserved("embedded")
    check_preserved("bad-utf8")
    check_preserved("incremental")
    sensitive_exe = work / "keepassxc-synthetic"
    shutil.copy2(fixture, sensitive_exe)
    check_preserved("rich", binary=sensitive_exe)

    start(fixture, "race", "old data")
    wait_for(lambda: "image/png" in offers(), "same-owner replacement was lost")
    assert clipboard("UTF8_STRING") == b"newer copy"

    click("Skip next eligible copy")
    wait_for(lambda: skip_state() == 1, "skip did not arm")
    check_preserved("mixed", "image/png")
    assert skip_state() == 1
    check_preserved("rich")
    wait_for(lambda: skip_state() == 0, "eligible copy did not consume skip")
    start(fixture, "rich", "after skip")
    wait_for(lambda: "text/html" not in offers(), "skip remained armed")

    click("Remove URL tracking")
    wait_for(lambda: setting_is("cleanURLs", True), "URL setting did not persist")
    start(fixture, "plain", "https://example.org/?utm_source=test")
    wait_for(lambda: clipboard("UTF8_STRING") == b"https://example.org/", "URL was not cleaned")

    click("Clean automatically")
    wait_for(lambda: setting_is("auto", False), "automatic setting did not persist")
    check_preserved("rich")
    click("Clean clipboard now")
    wait_for(lambda: "text/html" not in offers(), "tray manual clean did not run")
    persisted = json.loads(config.read_text())
    assert "skipNext" not in persisted
    persisted.update(auto=True, excluded=["fixture"])
    config.write_text(json.dumps(persisted))
    click("Quit")
    daemon.wait(timeout=3)
    assert daemon.returncode == 0

    daemon = subprocess.Popen([app])
    children.append(daemon)
    json.loads(read_message(watcher))
    check_preserved("rich")
    command("--clean")
    wait_for(lambda: "text/html" not in offers(), "manual clean did not bypass exclusions")
    daemon.terminate()
    assert daemon.wait(timeout=3) == 0
    specific = work / "Editor, Inc"
    specific.mkdir()
    exact_only = specific / "fixture"
    shutil.copy2(fixture, exact_only)
    persisted["excluded"] = [str(exact_only)]
    config.write_text(json.dumps(persisted))
    daemon = subprocess.Popen([app])
    children.append(daemon)
    json.loads(read_message(watcher))
    check_preserved("rich", binary=exact_only)
    start(fixture, "rich", "identical executable name, different path")
    wait_for(lambda: "text/html" not in offers(), "exact path exclusion matched another app")
    daemon.terminate()
    assert daemon.wait(timeout=3) == 0
    print("X11 integration passed")
finally:
    for child in reversed(children):
        if child.poll() is None:
            child.terminate()
        child.wait(timeout=3)
