# PlainDrop

PlainDrop is a menu bar and tray utility that strips formatting from eligible copied text. Copy and paste as usual to keep the source text and line breaks. Clipboard processing stays on your device.

PlainDrop 是一款菜单栏和系统托盘工具，可自动去除符合条件的剪贴板文本格式，保留文字和换行。剪贴板内容在设备本地处理。

- [Download · 下载](https://github.com/xbsheng/plaindrop/releases/tag/v0.2.0)
- [中文官网](https://xbsheng.github.io/plaindrop/) · [English website](https://xbsheng.github.io/plaindrop/en.html)
- [Client source, build, and usage · 客户端源码、构建与使用](client/README.md)

## Build and test

Enter the `client/` directory with Go 1.23 or later and the native prerequisites in the [client guide](client/README.md).

```sh
cd client
go test ./...
go vet ./...
```

The client guide covers packaging on macOS, Windows, and Linux. Automatic cleaning on Linux uses X11. Wayland offers a manual plain-text pad.

The website is served by GitHub Pages from the root of `main`.

## Source and dependencies

The client uses the Go standard library and links to platform libraries. Linux dynamically links to system libraries. Those components retain their respective licenses.
