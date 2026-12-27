package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

type winInstalledApp struct {
	name, source string
	shellIcon    *int32
}

var (
	winOle                  = syscall.NewLazyDLL("ole32.dll")
	winCoInitialize         = winOle.NewProc("CoInitializeEx")
	winCoUninitialize       = winOle.NewProc("CoUninitialize")
	winCoCreate             = winOle.NewProc("CoCreateInstance")
	winExpandEnvironment    = winKernel.NewProc("ExpandEnvironmentStringsW")
	winShellLinkClass       = winGUID{0x00021401, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	winShellLinkInterface   = winGUID{0x000214f9, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	winPersistFileInterface = winGUID{0x0000010b, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const winPackagedPrefix = "app:"

var (
	winShellFromName   = winShell.NewProc("SHCreateItemFromParsingName")
	winShellItemIDList = winShell.NewProc("SHGetIDListFromObject")
	winTaskMemFree     = winOle.NewProc("CoTaskMemFree")
	winShellItem       = winGUID{0x43826d1e, 0xe718, 0x42ee, [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	winEnumItems       = winGUID{0x94f60519, 0x2850, 0x4924, [8]byte{0xaa, 0x5a, 0xd1, 0x5e, 0x84, 0x86, 0x80, 0x39}}
	winEnumShellItems  = winGUID{0x70629033, 0xe363, 0x4a28, [8]byte{0xa5, 0x67, 0x0d, 0xb7, 0x80, 0x06, 0xe6, 0xd7}}
	winShellItem2      = winGUID{0x7e9fb0d3, 0x919f, 0x4307, [8]byte{0xab, 0x2e, 0x9b, 0x18, 0x60, 0x31, 0x0c, 0x93}}
	winAUMIDProperty   = struct {
		format winGUID
		id     uint32
	}{winGUID{0x9f4c2855, 0x9f79, 0x4b39, [8]byte{0xa8, 0xd0, 0xe1, 0xd4, 0x2d, 0xe1, 0xd5, 0xf3}}, 5}
)

type winCOMObject struct{ methods *[20]uintptr }

func winShortcutTarget(path string) string {
	var shortcut *winCOMObject
	hr, _, _ := winCoCreate.Call(uintptr(unsafe.Pointer(&winShellLinkClass)), 0, 1,
		uintptr(unsafe.Pointer(&winShellLinkInterface)), uintptr(unsafe.Pointer(&shortcut)))
	if int32(hr) < 0 || shortcut == nil {
		return ""
	}
	defer syscall.SyscallN(shortcut.methods[2], uintptr(unsafe.Pointer(shortcut)))
	var file *winCOMObject
	hr, _, _ = syscall.SyscallN(shortcut.methods[0], uintptr(unsafe.Pointer(shortcut)),
		uintptr(unsafe.Pointer(&winPersistFileInterface)), uintptr(unsafe.Pointer(&file)))
	if int32(hr) < 0 || file == nil {
		return ""
	}
	defer syscall.SyscallN(file.methods[2], uintptr(unsafe.Pointer(file)))
	hr, _, _ = syscall.SyscallN(file.methods[5], uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(winString(path))), 0)
	if int32(hr) < 0 {
		return ""
	}
	// GetPath reads the local shortcut target without resolving it or executing it.
	buf := make([]uint16, 32768)
	hr, _, _ = syscall.SyscallN(shortcut.methods[3], uintptr(unsafe.Pointer(shortcut)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 4)
	if int32(hr) < 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func winExpandedPath(path string) string {
	if !strings.Contains(path, "%") {
		return path
	}
	buf := make([]uint16, 32768)
	count, _, _ := winExpandEnvironment.Call(uintptr(unsafe.Pointer(winString(path))),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if count == 0 || count > uintptr(len(buf)) {
		return path
	}
	return syscall.UTF16ToString(buf[:count])
}

func winDiscoverApps() []winInstalledApp {
	var apps []winInstalledApp
	seen := make(map[string]bool)
	add := func(name, path string) {
		path = winExpandedPath(strings.Trim(strings.TrimSpace(path), `"`))
		if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || !strings.EqualFold(filepath.Ext(path), ".exe") {
			return
		}
		path = filepath.Clean(path)
		key := strings.ToLower(path)
		if seen[key] {
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return
		}
		seen[key] = true
		apps = append(apps, winInstalledApp{name: name, source: path})
	}
	hr, _, _ := winCoInitialize.Call(0, 2)
	if int32(hr) >= 0 {
		defer winCoUninitialize.Call()
		apps = append(apps, winPackagedApps()...)
		for _, root := range []string{os.Getenv("APPDATA"), os.Getenv("ProgramData")} {
			if root == "" {
				continue
			}
			dir := filepath.Join(root, "Microsoft", "Windows", "Start Menu", "Programs")
			_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".lnk") {
					add(strings.TrimSuffix(entry.Name(), filepath.Ext(path)), winShortcutTarget(path))
				}
				return nil
			})
		}
	}
	for _, hive := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		for _, view := range []uint32{0x100, 0x200} {
			winAppPaths(hive, view, add)
		}
	}
	return apps
}

func winAppPaths(hive syscall.Handle, view uint32, add func(string, string)) {
	const appPaths = `Software\Microsoft\Windows\CurrentVersion\App Paths`
	var key syscall.Handle
	if syscall.RegOpenKeyEx(hive, winString(appPaths), 0, 0x20019|view, &key) != nil {
		return
	}
	defer syscall.RegCloseKey(key)
	var name [256]uint16
	for index := uint32(0); ; index++ {
		length := uint32(len(name))
		if err := syscall.RegEnumKeyEx(key, index, &name[0], &length, nil, nil, nil, nil); err != nil {
			break
		}
		entry := syscall.UTF16ToString(name[:length])
		var app syscall.Handle
		if syscall.RegOpenKeyEx(key, winString(entry), 0, 1|view, &app) != nil {
			continue
		}
		buf := make([]uint16, 32768)
		size, kind := uint32(len(buf)*2), uint32(0)
		err := syscall.RegQueryValueEx(app, nil, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &size)
		syscall.RegCloseKey(app)
		if err == nil && (kind == 1 || kind == 2) {
			add(strings.TrimSuffix(entry, filepath.Ext(entry)), syscall.UTF16ToString(buf[:size/2]))
		}
	}
}

func winPackagedApps() []winInstalledApp {
	var folder *winCOMObject
	const appsFolder = "shell:::{4234d49b-0245-4df3-b780-3893943456e1}"
	hr, _, _ := winShellFromName.Call(uintptr(unsafe.Pointer(winString(appsFolder))), 0,
		uintptr(unsafe.Pointer(&winShellItem)), uintptr(unsafe.Pointer(&folder)))
	if int32(hr) < 0 || folder == nil {
		return nil
	}
	defer syscall.SyscallN(folder.methods[2], uintptr(unsafe.Pointer(folder)))
	var children *winCOMObject
	hr, _, _ = syscall.SyscallN(folder.methods[3], uintptr(unsafe.Pointer(folder)), 0,
		uintptr(unsafe.Pointer(&winEnumItems)), uintptr(unsafe.Pointer(&winEnumShellItems)), uintptr(unsafe.Pointer(&children)))
	if int32(hr) < 0 || children == nil {
		return nil
	}
	defer syscall.SyscallN(children.methods[2], uintptr(unsafe.Pointer(children)))
	var apps []winInstalledApp
	for {
		var child *winCOMObject
		var fetched uint32
		hr, _, _ := syscall.SyscallN(children.methods[3], uintptr(unsafe.Pointer(children)), 1,
			uintptr(unsafe.Pointer(&child)), uintptr(unsafe.Pointer(&fetched)))
		if hr != 0 || fetched == 0 || child == nil {
			break
		}
		if app, ok := winPackagedItem(child); ok {
			apps = append(apps, app)
		}
		syscall.SyscallN(child.methods[2], uintptr(unsafe.Pointer(child)))
	}
	return apps
}

func winPackagedItem(child *winCOMObject) (winInstalledApp, bool) {
	var extended *winCOMObject
	hr, _, _ := syscall.SyscallN(child.methods[0], uintptr(unsafe.Pointer(child)), uintptr(unsafe.Pointer(&winShellItem2)),
		uintptr(unsafe.Pointer(&extended)))
	if int32(hr) < 0 || extended == nil {
		return winInstalledApp{}, false
	}
	defer syscall.SyscallN(extended.methods[2], uintptr(unsafe.Pointer(extended)))
	var value *uint16
	hr, _, _ = syscall.SyscallN(extended.methods[17], uintptr(unsafe.Pointer(extended)),
		uintptr(unsafe.Pointer(&winAUMIDProperty)), uintptr(unsafe.Pointer(&value)))
	if int32(hr) < 0 || value == nil {
		return winInstalledApp{}, false
	}
	id := winShellString(value)
	if !strings.Contains(id, "!") {
		return winInstalledApp{}, false
	}
	value = nil
	hr, _, _ = syscall.SyscallN(child.methods[5], uintptr(unsafe.Pointer(child)), 0, uintptr(unsafe.Pointer(&value)))
	if int32(hr) < 0 || value == nil {
		return winInstalledApp{}, false
	}
	app := winInstalledApp{name: winShellString(value), source: winPackagedPrefix + id}
	var pidl uintptr
	hr, _, _ = winShellItemIDList.Call(uintptr(unsafe.Pointer(child)), uintptr(unsafe.Pointer(&pidl)))
	if int32(hr) >= 0 && pidl != 0 {
		defer winTaskMemFree.Call(pidl)
		var icon winFileInfo
		imageList, _, _ := winShellFileInfo.Call(pidl, 0, uintptr(unsafe.Pointer(&icon)), unsafe.Sizeof(icon), 0x4009)
		if imageList != 0 {
			app.shellIcon = &icon.index
		}
	}
	return app, true
}

func winShellString(value *uint16) string {
	defer winTaskMemFree.Call(uintptr(unsafe.Pointer(value)))
	var length int
	for length < 32768 && *(*uint16)(unsafe.Add(unsafe.Pointer(value), length*2)) != 0 {
		length++
	}
	return syscall.UTF16ToString(unsafe.Slice(value, length))
}
