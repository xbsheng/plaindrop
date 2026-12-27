# PlainDrop

PlainDrop is a lightweight menu-bar and tray utility that removes formatting from newly copied rich text. Paste with the usual shortcut to use the plain text supplied by the source application. PlainDrop preserves the underlying Unicode text and line endings. It does not keep a clipboard history or send clipboard contents over the network.

## Use

- **Automatically clean** is on by default. Plain text is left alone by default.
- **Skip next copy** skips the next eligible automatic copy and resets for the current session. Unsafe and excluded items leave the switch armed.
- **Clean now** handles the current safe text on demand, even when automatic cleaning is off or the source is excluded.
- **Remove link tracking** is off by default. It removes known tracking keys such as `utm_source` and `fbclid` from eligible HTTP(S) URLs. If a URL contains credentials, a malformed query, or a key outside the tracking and ordinary search-key lists, PlainDrop leaves the entire URL intact. Kept query parameters retain their original order and encoding.
- **Settings** lets you follow the system language or switch immediately between 简体中文 and English. Open **Excluded Apps** to search for local applications, select several, and save the list. Use the file picker for apps outside the usual installation locations. Older exclusions and currently unavailable applications remain selectable. The list stays on your device. Windows discovers Start menu shortcuts, registered executables, and packaged apps from the Shell Applications folder. On X11, PlainDrop can identify Snap and Flatpak applications when their source metadata is available. The file picker can select the actual source executable when a desktop launcher starts it through a wrapper.

PlainDrop requires a plain-text representation before rewriting a clipboard item. It leaves unsupported formats, files, images, mixed data, and items marked sensitive untouched. Source application and sensitivity detection depend on clipboard metadata supplied by the operating system and the copying app.

## Build and package

Use Go 1.23 or newer. Go code uses the standard library. macOS and Linux also link to native desktop libraries.

- **macOS 14 or later** requires the Xcode Command Line Tools. Run `./scripts/package.sh`, then extract the ZIP and open `PlainDrop.app`. The bundle has an ad hoc local signature.
- **Windows** uses the native Win32 API. Run `./scripts/package.ps1` in PowerShell, then extract and run `PlainDrop.exe`.
- **Linux** requires an X11 desktop session with a StatusNotifier/AppIndicator tray host. On Debian or Ubuntu, install `build-essential pkg-config libgtk-3-dev libayatana-appindicator3-dev libxfixes-dev libxres-dev libxml2-dev`, then run `./scripts/package.sh`. Extract the archive and run `plaindrop` on a system with the corresponding runtime libraries. On Wayland, the app offers a manual plain-text pad.

Archives are written to `dist/` by default. Settings are stored in `PlainDrop/config.json` within the OS user configuration directory. The skip switch is session-only.

The [icon source](packaging/icons/plaindrop.svg) and [preview](packaging/icons/plaindrop.png) live in the client. Regenerate the rasters with `python3 packaging/icons/render.py --iconset /tmp/PlainDrop.iconset` and use `iconutil -c icns /tmp/PlainDrop.iconset -o packaging/macos/PlainDrop.icns` on macOS. The Windows resource objects are generated with `rsrc` v0.10.2 from the manifest and ICO:

```sh
for arch in amd64 arm64 386; do
  rsrc -arch "$arch" -manifest packaging/windows/PlainDrop.exe.manifest \
    -ico packaging/icons/plaindrop.ico -o "icon_windows_$arch.syso"
done
```

## Development checks

Run `go test ./...` and `go vet ./...`. On Linux, use `dbus-run-session -- xvfb-run -a go test -race ./...` for display-dependent tests. Run the shared benchmarks with `go test -run '^$' -bench BenchmarkProcess -benchmem`. Use synthetic payloads or an isolated clipboard for clipboard tests. Running the normal app starts monitoring the active desktop clipboard.

Inspired by [Pure Paste](https://sindresorhus.com/pure-paste).

## 中文快速上手

- **macOS**：Apple 芯片选 arm64，Intel 芯片选 amd64。解压 ZIP 后打开 `PlainDrop.app`，在菜单栏使用。应用为本地临时签名，未经 Apple 公证。全局立即清理为 ⌘⌥⇧P，取决于系统是否允许注册。
- **Windows**：普通 Intel/AMD 设备选 amd64，Windows on Arm 选 arm64。解压后运行 `PlainDrop.exe`，在任务栏托盘或折叠菜单中找到图标。快捷键可用时，Ctrl+Alt+V 立即清理，Ctrl+Alt+K 切换跳过下次。
- **Linux**：Debian 12 或兼容系统优先选对应架构的 DEB，用 `sudo apt install ./plaindrop_0.2.0_架构.deb` 安装。`tar.gz` 可直接解压，需先安装 GTK 3、Ayatana AppIndicator、X11、XFixes、XRes、libxml2 及 SVG 渲染运行库。托盘需要 StatusNotifier/AppIndicator 支持。没有托盘时可运行 `plaindrop --settings`。
- **X11**：支持新复制的单项文本。未知来源、剪贴板代理、密码管理器、无法辨认应用的 QEMU 包装进程、陌生格式、增量传输和超过 128 KiB 的数据会跳过。富文本需要同时提供 UTF-8 纯文本和支持的纯文本型 HTML。无剪贴板管理器缓存时，退出后 PlainDrop 所持有的选择会消失。
- **Wayland**：运行 `plaindrop --clean` 打开纯文本编辑区，主动把文本粘贴进去，再选中并复制。后台转换与一键重写不可用，XWayland 桥接剪贴板也不会被修改。

在设置中可切换语言，或搜索、多选需要排除的本机应用。若应用未出现在列表中，可手动选择程序。自动清理默认为开启，链接去追踪默认为关闭。遇到文件、图片、混合数据或已标记为敏感的内容，应用会跳过。未标记的敏感纯文本依赖来源识别。macOS 使用剪贴板代数检查并发变更，AppKit 未提供原子的比较并替换操作。

下载后可在交付目录运行 `shasum -a 256 -c SHA256SUMS` 校验归档和 macOS 应用内的文件。
