# PlainDrop for macOS

Build on macOS with Go and the Xcode command-line tools. The build script creates a local, ad hoc signed app bundle at a new destination.

```sh
sh packaging/macos/build.sh /tmp/PlainDrop.app
```

PlainDrop appears in the menu bar. Use **Settings** to enter one excluded application bundle identifier per line. The global **Clean Now** shortcut is Command–Option–Shift–P when macOS grants the registration. Menu shortcuts remain available from the status menu. The menu uses the system's preferred language for English and Chinese.

The automatic action considers new pasteboard generations. It accepts single text selections with known textual representations and leaves opaque, mixed, or attachment-bearing selections alone. Source attribution uses a source bundle identifier when available and otherwise uses the foreground application as a best-effort approximation. Copies observed during an application switch can be skipped. Pasteboard generation checks detect changes around reads and writes. AppKit has no atomic compare-and-replace API, so a separate process can still race the final ownership change.

Run the automated checks with a named private pasteboard. The smoke test starts the built bundle in its private-board mode, checks that startup content, plain text, image-bearing text and concealed data stay intact, and samples idle resource usage. Run it from an active macOS GUI session.

```sh
go test ./...
swift packaging/macos/smoke.swift /tmp/PlainDrop.app
```
