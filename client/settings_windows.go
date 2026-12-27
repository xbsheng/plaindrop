package main

import (
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

var (
	winShellFileInfo  = winShell.NewProc("SHGetFileInfoW")
	winCommonControls = syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	winLoadImage      = winUser.NewProc("LoadImageW")
	winSystemMetric   = winUser.NewProc("GetSystemMetrics")
	winDPI            = winUser.NewProc("GetDpiForSystem")
	winOpenFile       = syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW")
)

const (
	winLanguage  = 106
	winSearch    = 107
	winBrowse    = 108
	winAppsReady = 0x8002
	winListFirst = 0x1000
)

type winLocalizedControl struct {
	handle           uintptr
	english, chinese string
}

type winSettingsUI struct {
	icons                                    map[string]int32
	language, automatic, links, search, list uintptr
	labels                                   []winLocalizedControl
	available                                map[string]winInstalledApp
	selected                                 map[string]string
	visible                                  []winInstalledApp
	pending                                  chan []winInstalledApp
	systemIcons                              uintptr
	building                                 bool
}

type winListItem struct {
	mask              uint32
	row, column       int32
	state, stateMask  uint32
	text              *uint16
	textLength, image int32
	param             uintptr
	indent            int32
}

type winListColumn struct {
	mask                              uint32
	format, width                     int32
	text                              *uint16
	textLength, subitem, image, order int32
}

type winFileInfo struct {
	icon       uintptr
	index      int32
	attributes uint32
	name       [260]uint16
	kind       [80]uint16
}

func winResourceIcon(instance, width, height uintptr) uintptr {
	icon, _, _ := winLoadImage.Call(instance, 2, 1, width, height, 0)
	return icon
}

func winLocalizedKey(path string) string {
	return strings.ToLower(strings.ReplaceAll(path, "/", `\`))
}

func (a *winApp) showSettings() {
	if a.settings != 0 {
		winShowWindow.Call(a.settings, 5)
		winForeground.Call(a.settings)
		return
	}
	common := [2]uint32{8, 1}
	winCommonControls.Call(uintptr(unsafe.Pointer(&common[0])))
	dpi, _, _ := winDPI.Call()
	if dpi == 0 {
		dpi = 96
	}
	scale := func(n uintptr) uintptr { return (n*dpi + 48) / 96 }
	const defaultPosition = 0x80000000
	window, _, _ := winCreateWindow.Call(0x10001, uintptr(unsafe.Pointer(winString("PlainDropSettings"))), 0,
		0x00c80000, defaultPosition, defaultPosition, scale(655), scale(595), a.hwnd, 0, a.instance, 0)
	if window == 0 {
		a.alert(a.t("Could not open settings.", "无法打开设置。"))
		return
	}
	a.settings = window
	ui := &winSettingsUI{
		available: make(map[string]winInstalledApp), selected: make(map[string]string),
		icons:   make(map[string]int32),
		pending: make(chan []winInstalledApp, 1),
	}
	a.ui = ui
	for _, source := range a.policy.Excluded {
		key := winLocalizedKey(source)
		ui.available[key] = winInstalledApp{name: winSourceBase(source), source: source}
		ui.selected[key] = source
	}
	winSendMessage.Call(window, 0x80, 0, a.icon) // WM_SETICON, ICON_SMALL
	winSendMessage.Call(window, 0x80, 1, a.settingsIcon)
	font, _, _ := winStockObject.Call(17)
	child := func(class, en, zh string, exStyle, style, x, y, width, height, id uintptr) uintptr {
		control, _, _ := winCreateWindow.Call(exStyle, uintptr(unsafe.Pointer(winString(class))), 0, 0x50000000|style,
			scale(x), scale(y), scale(width), scale(height), window, id, a.instance, 0)
		if control != 0 {
			winSendMessage.Call(control, 0x30, font, 1)
			if en != "" {
				ui.labels = append(ui.labels, winLocalizedControl{control, en, zh})
			}
		}
		return control
	}
	logo := child("STATIC", "", "", 0, 3, 19, 18, 48, 48, 0)
	winSendMessage.Call(logo, 0x172, 1, a.settingsIcon) // STM_SETIMAGE
	child("STATIC", "PlainDrop", "PlainDrop", 0, 0, 75, 27, 200, 20, 0)
	child("STATIC", "General", "常规", 0, 0, 22, 79, 110, 20, 0)
	ui.language = child("COMBOBOX", "", "", 0, 0x210003, 131, 75, 197, 130, winLanguage)
	ui.automatic = child("BUTTON", "Clean automatically", "自动清理", 0, 0x10003, 22, 112, 224, 25, winAuto)
	ui.links = child("BUTTON", "Remove link tracking parameters", "移除链接追踪参数", 0, 0x10003, 260, 112, 338, 25, winURLs)
	child("STATIC", "Excluded applications", "排除应用", 0, 0, 22, 157, 192, 20, 0)
	ui.search = child("EDIT", "", "", 0x200, 0x10080, 22, 183, 593, 26, winSearch)
	ui.list = child("SysListView32", "", "", 0x200, 0x10001, 22, 219, 593, 277, 0)
	child("BUTTON", "Choose executable…", "选择可执行文件…", 0, 0x10000, 22, 510, 180, 30, winBrowse)
	child("BUTTON", "Cancel", "取消", 0, 0x10000, 427, 510, 88, 30, winIDCancel)
	child("BUTTON", "Save", "保存", 0, 0x10001, 527, 510, 88, 30, winIDOK)
	if ui.list == 0 || ui.search == 0 || ui.language == 0 {
		winDestroyWindow.Call(window)
		a.alert(a.t("Could not open settings.", "无法打开设置。"))
		return
	}
	const extended = 0x4 | 0x20 // checkboxes and full-row selection
	winSendMessage.Call(ui.list, winListFirst+54, extended, extended)
	for i, width := range []uintptr{215, 350} {
		column := winListColumn{mask: 3, width: int32(scale(width)), text: winString("")}
		winSendMessage.Call(ui.list, winListFirst+97, uintptr(i), uintptr(unsafe.Pointer(&column)))
	}
	var icon winFileInfo
	ui.systemIcons, _, _ = winShellFileInfo.Call(uintptr(unsafe.Pointer(winString("example.exe"))),
		0x80, uintptr(unsafe.Pointer(&icon)), unsafe.Sizeof(icon), 0x4011)
	winSendMessage.Call(ui.list, winListFirst+3, 1, ui.systemIcons)
	a.localizeSettings()
	a.populateSettings()
	winShowWindow.Call(window, 5)
	winForeground.Call(window)
	winSetFocus.Call(ui.search)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		ui.pending <- winDiscoverApps()
		winPostMessage.Call(window, winAppsReady, 0, 0)
	}()
}

func (a *winApp) localizeSettings() {
	ui := a.ui
	winSetWindowText.Call(a.settings, uintptr(unsafe.Pointer(winString(a.t("PlainDrop Settings", "PlainDrop 设置")))))
	for _, control := range ui.labels {
		winSetWindowText.Call(control.handle, uintptr(unsafe.Pointer(winString(a.t(control.english, control.chinese)))))
	}
	winSendMessage.Call(ui.language, 0x14b, 0, 0) // CB_RESETCONTENT
	for _, caption := range []string{a.t("Language · Follow System", "语言 · 跟随系统"), "简体中文", "English"} {
		winSendMessage.Call(ui.language, 0x143, 0, uintptr(unsafe.Pointer(winString(caption))))
	}
	winSendMessage.Call(ui.language, 0x14e, uintptr(languageIndex(a.policy.Language)), 0)
	winSendMessage.Call(ui.automatic, 0xf1, winCheck(a.policy.Auto), 0)
	winSendMessage.Call(ui.links, 0xf1, winCheck(a.policy.CleanURLs), 0)
	winSendMessage.Call(ui.search, 0x1501, 0, uintptr(unsafe.Pointer(winString(a.t("Search applications", "搜索应用")))))
	for i, name := range []string{a.t("Application", "应用"), a.t("Source", "来源")} {
		column := winListColumn{mask: 4, text: winString(name)}
		winSendMessage.Call(ui.list, winListFirst+96, uintptr(i), uintptr(unsafe.Pointer(&column)))
	}
}

func winCheck(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

func winText(handle uintptr) string {
	length, _, _ := winGetWindowTextLength.Call(handle)
	if length > 32767 {
		return ""
	}
	buf := make([]uint16, length+1)
	winGetWindowText.Call(handle, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

func (ui *winSettingsUI) captureSettings() {
	for row, item := range ui.visible {
		state, _, _ := winSendMessage.Call(ui.list, winListFirst+44, uintptr(row), 0xf000)
		key := winLocalizedKey(item.source)
		if state == 0x2000 {
			ui.selected[key] = item.source
		} else {
			delete(ui.selected, key)
		}
	}
}

func (a *winApp) populateSettings() {
	ui := a.ui
	ui.building = true
	defer func() { ui.building = false }()
	query := strings.ToLower(strings.TrimSpace(winText(ui.search)))
	ui.visible = nil
	for _, item := range ui.available {
		if strings.Contains(strings.ToLower(item.name), query) || strings.Contains(strings.ToLower(item.source), query) {
			ui.visible = append(ui.visible, item)
		}
	}
	sort.Slice(ui.visible, func(i, j int) bool {
		first, second := ui.visible[i], ui.visible[j]
		if !strings.EqualFold(first.name, second.name) {
			return strings.ToLower(first.name) < strings.ToLower(second.name)
		}
		return first.source < second.source
	})
	winSendMessage.Call(ui.list, 0xb, 0, 0) // WM_SETREDRAW
	winSendMessage.Call(ui.list, winListFirst+9, 0, 0)
	for i, item := range ui.visible {
		if i >= 2147483647 {
			break
		}
		icon := int32(-1)
		if item.shellIcon != nil {
			icon = *item.shellIcon
		} else {
			icon = ui.fileIcon(item.source)
		}
		state := uint32(0x1000)
		if _, selected := ui.selected[winLocalizedKey(item.source)]; selected {
			state = 0x2000
		}
		row := winListItem{mask: 0xb, row: int32(i), text: winString(item.name), image: icon, state: state, stateMask: 0xf000}
		winSendMessage.Call(ui.list, winListFirst+77, 0, uintptr(unsafe.Pointer(&row)))
		sub := winListItem{column: 1, text: winString(strings.TrimPrefix(item.source, winPackagedPrefix))}
		winSendMessage.Call(ui.list, winListFirst+116, uintptr(i), uintptr(unsafe.Pointer(&sub)))
	}
	winSendMessage.Call(ui.list, 0xb, 1, 0)
	winUser.NewProc("InvalidateRect").Call(ui.list, 0, 1)
}

func (ui *winSettingsUI) fileIcon(source string) int32 {
	if index, exists := ui.icons[source]; exists {
		return index
	}
	file := winFileInfo{index: -1}
	path := source
	flags := uintptr(0x4001)
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) {
		flags |= 0x10
		path = winSourceBase(path)
	}
	winShellFileInfo.Call(uintptr(unsafe.Pointer(winString(path))), 0x80,
		uintptr(unsafe.Pointer(&file)), unsafe.Sizeof(file), flags)
	ui.icons[source] = file.index
	return file.index
}

type winFileDialog struct {
	size                         uint32
	owner, instance              uintptr
	filter, custom               *uint16
	maxCustom, index             uint32
	file                         *uint16
	maxFile                      uint32
	fileTitle                    *uint16
	maxTitle                     uint32
	directory, title             *uint16
	flags                        uint32
	offset, extension            uint16
	defaultExtension             *uint16
	data, hook                   uintptr
	template                     *uint16
	reserved                     uintptr
	reservedFlags, extendedFlags uint32
}

func (a *winApp) chooseExecutable() {
	buf := make([]uint16, 32768)
	filter := append(syscall.StringToUTF16("Programs (*.exe)"), syscall.StringToUTF16("*.exe")...)
	filter = append(filter, 0)
	dialog := winFileDialog{owner: a.settings, filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)), flags: 0x81008,
		title: winString(a.t("Choose an executable", "选择可执行文件"))}
	dialog.size = uint32(unsafe.Sizeof(dialog))
	if ok, _, _ := winOpenFile.Call(uintptr(unsafe.Pointer(&dialog))); ok != 0 {
		a.ui.captureSettings()
		path := syscall.UTF16ToString(buf)
		key := winLocalizedKey(path)
		a.ui.selected[key] = path
		if _, exists := a.ui.available[key]; !exists {
			a.ui.available[key] = winInstalledApp{name: winSourceBase(path), source: path}
		}
		winSetWindowText.Call(a.ui.search, uintptr(unsafe.Pointer(winString(""))))
		a.populateSettings()
	}
}

func (a *winApp) saveExclusions() {
	a.ui.captureSettings()
	policy := a.policy
	policy.Excluded = nil
	for _, source := range a.ui.selected {
		policy.Excluded = append(policy.Excluded, source)
	}
	sort.Strings(policy.Excluded)
	if a.save(policy) {
		winDestroyWindow.Call(a.settings)
	}
}

func (a *winApp) applySettingsCommand(id, notification uintptr) bool {
	if a.ui == nil || a.ui.building {
		return false
	}
	switch id {
	case winIDOK:
		a.saveExclusions()
	case winIDCancel:
		winDestroyWindow.Call(a.settings)
	case winBrowse:
		a.chooseExecutable()
	case winSearch:
		if notification == 0x300 { // EN_CHANGE
			a.ui.captureSettings()
			a.populateSettings()
		}
	case winLanguage, winAuto, winURLs:
		policy := a.policy
		switch id {
		case winLanguage:
			if notification != 1 {
				return true
			} // CBN_SELCHANGE
			index, _, _ := winSendMessage.Call(a.ui.language, 0x147, 0, 0)
			policy.Language = languageAt(int(index))
		case winAuto:
			state, _, _ := winSendMessage.Call(a.ui.automatic, 0xf0, 0, 0)
			policy.Auto = state == 1
		case winURLs:
			state, _, _ := winSendMessage.Call(a.ui.links, 0xf0, 0, 0)
			policy.CleanURLs = state == 1
		}
		if !a.save(policy) {
			a.localizeSettings()
		}
	default:
		return false
	}
	return true
}

func (a *winApp) finishDiscovery() {
	ui := a.ui
	if ui == nil {
		return
	}
	select {
	case apps := <-ui.pending:
		ui.captureSettings()
		for _, item := range apps {
			ui.available[winLocalizedKey(item.source)] = item
			base := winLocalizedKey(winSourceBase(item.source))
			if previous, exists := ui.available[base]; exists {
				ui.available[base] = winInstalledApp{name: item.name, source: previous.source}
			}
		}
		a.populateSettings()
	default:
	}
}
