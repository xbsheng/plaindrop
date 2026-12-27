# PlainDrop on Linux

Install the build prerequisites on Debian or Ubuntu.

```sh
sudo apt-get install build-essential pkg-config libgtk-3-dev libayatana-appindicator3-dev libxfixes-dev libxres-dev libxml2-dev
```

From the repository root, run `CGO_ENABLED=1 go build .` or build a local Debian package with `packaging/linux/build-deb.sh 0.1.0 dist`. The package includes a desktop launcher and a symbolic tray icon. Build packages on the oldest distribution where you intend to install them.

Start `plaindrop` to use the tray. The desktop launcher and `plaindrop --settings` open a settings window. Use the window on desktops without a StatusNotifier/AppIndicator host. Desktop shortcut settings can bind a key to `plaindrop --clean` or `plaindrop --settings`. Commands reuse the same instance on the session bus.

On native X11, PlainDrop listens to clipboard owner changes and waits for a fresh copy. The manual command can process the current eligible selection. The exclusion list uses executable basenames such as `firefox`. PlainDrop cannot identify browser extensions or original apps behind arbitrary clipboard proxies. It skips unknown owners, known password managers and clipboard proxies, and unrecognized targets. Rich text must include a plain UTF-8 representation and supported text-only HTML. Rich text with accompanying RTF, file/image targets, embedded media, incremental delivery, or data above 128 KiB stays with its original owner. Clipboard managers may retain prior entries independently. When PlainDrop owns the clipboard, its current text is served while the process runs. Without a clipboard manager that caches it, that selection expires on quit.

On Wayland, the tray and settings use native GTK. Background and one-click cleanup are disabled because replacing a compositor clipboard offer cannot be conditioned on that offer still being current. `plaindrop --clean` opens the plain-text pad in this mode. You can explicitly paste into the pad, select the text and copy it back. Many destination apps also provide a Paste as Plain Text shortcut. PlainDrop leaves the XWayland bridge alone.

To repeat the isolated checks on a container host, run the following from the repository root. Both display servers and the session bus are private to the test process.

```sh
docker build -t plaindrop-linux-test -f packaging/linux/Dockerfile packaging/linux
docker run --rm --network none --mount type=bind,src="$PWD",dst=/src,readonly \
  plaindrop-linux-test packaging/linux/test.sh
```

The test runner checks common Go and Linux code under the race detector, builds the Linux binary, and runs scripted X11 integration tests using synthetic selection owners and an isolated Xvfb display. If Weston is available it also starts the app under a headless native Wayland compositor and exercises command forwarding.
