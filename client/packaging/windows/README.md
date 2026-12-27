# PlainDrop for Windows

From the repository root, run `./scripts/package.ps1` in PowerShell to create a portable ZIP for the current Windows architecture. Extract it and open `PlainDrop.exe`. The notification-area icon may appear in the taskbar overflow.

The menu and settings use English or Chinese based on the Windows display language. If Windows can register the shortcuts, **Ctrl+Alt+V** cleans the current clipboard and **Ctrl+Alt+K** toggles skipping the next eligible copy. Settings accepts one executable name or full path per line.

The clipboard backend handles Unicode text and supported text-only HTML and RTF. Extra clipboard formats, unknown source processes, and recognized sensitive applications and markers are skipped. Applications that supply extra clipboard metadata may therefore be skipped even when the selection looks like text. Like other clipboard tools, PlainDrop depends on the clipboard formats and owner information available from Windows. Unmarked sensitive text cannot be identified reliably.

Run `go test ./...` on Windows to test format classification, source rules, ABI structure sizes, and native memory handling with synthetic data. The tests leave the system clipboard alone. Use a separate Windows desktop or virtual machine for live testing of the tray and clipboard listener.

To cross-compile a portable GUI executable from the repository root:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui" -o PlainDrop.exe .
```
