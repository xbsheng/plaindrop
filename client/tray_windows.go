package main

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	winUser                = syscall.NewLazyDLL("user32.dll")
	winKernel              = syscall.NewLazyDLL("kernel32.dll")
	winShell               = syscall.NewLazyDLL("shell32.dll")
	winCloseHandle         = winKernel.NewProc("CloseHandle")
	winCreateMutex         = winKernel.NewProc("CreateMutexW")
	winGetModule           = winKernel.NewProc("GetModuleHandleW")
	winRegisterClass       = winUser.NewProc("RegisterClassExW")
	winUnregisterClass     = winUser.NewProc("UnregisterClassW")
	winCreateWindow        = winUser.NewProc("CreateWindowExW")
	winDestroyWindow       = winUser.NewProc("DestroyWindow")
	winDefaultProc         = winUser.NewProc("DefWindowProcW")
	winGetMessage          = winUser.NewProc("GetMessageW")
	winTranslateMessage    = winUser.NewProc("TranslateMessage")
	winDispatchMessage     = winUser.NewProc("DispatchMessageW")
	winQuitMessage         = winUser.NewProc("PostQuitMessage")
	winPostMessage         = winUser.NewProc("PostMessageW")
	winRegisterMessage     = winUser.NewProc("RegisterWindowMessageW")
	winAddListener         = winUser.NewProc("AddClipboardFormatListener")
	winRemoveListener      = winUser.NewProc("RemoveClipboardFormatListener")
	winRegisterHotkey      = winUser.NewProc("RegisterHotKey")
	winUnregisterHotkey    = winUser.NewProc("UnregisterHotKey")
	winCreateIcon          = winUser.NewProc("CreateIcon")
	winDestroyIcon         = winUser.NewProc("DestroyIcon")
	winNotifyIcon          = winShell.NewProc("Shell_NotifyIconW")
	winCreateMenu          = winUser.NewProc("CreatePopupMenu")
	winDestroyMenu         = winUser.NewProc("DestroyMenu")
	winAppendMenu          = winUser.NewProc("AppendMenuW")
	winTrackMenu           = winUser.NewProc("TrackPopupMenu")
	winCursor              = winUser.NewProc("GetCursorPos")
	winForeground          = winUser.NewProc("SetForegroundWindow")
	winMessageBox          = winUser.NewProc("MessageBoxW")
	winUIlanguage          = winKernel.NewProc("GetUserDefaultUILanguage")
	winSetTimer            = winUser.NewProc("SetTimer")
	winKillTimer           = winUser.NewProc("KillTimer")
	winShowWindow          = winUser.NewProc("ShowWindow")
	winSetFocus            = winUser.NewProc("SetFocus")
	winSetWindowText       = winUser.NewProc("SetWindowTextW")
	winGetWindowText       = winUser.NewProc("GetWindowTextW")
	winGetWindowTextLength = winUser.NewProc("GetWindowTextLengthW")
	winSendMessage         = winUser.NewProc("SendMessageW")
	winStockObject         = syscall.NewLazyDLL("gdi32.dll").NewProc("GetStockObject")
	winIsDialogMessage     = winUser.NewProc("IsDialogMessageW")
)

const (
	winWMClose     = 0x10
	winWMDestroy   = 2
	winWMCommand   = 0x111
	winWMTimer     = 0x113
	winWMHotkey    = 0x312
	winWMClipboard = 0x31d
	winWMTray      = 0x8001
	winRetryTimer  = 1
	winMaxRetries  = 6
	winAuto        = 100
	winSkip        = 101
	winManual      = 102
	winURLs        = 103
	winSettings    = 104
	winExit        = 105
	winIDOK        = 1
	winIDCancel    = 2
)

type winPoint struct{ x, y int32 }

type winMessage struct {
	window         uintptr
	message        uint32
	wparam, lparam uintptr
	time           uint32
	point          winPoint
	private        uint32
}

type winWindowClass struct {
	size, style                              uint32
	proc                                     uintptr
	classExtra, windowExtra                  int32
	instance, icon, cursor, background, menu uintptr
	name                                     *uint16
	smallIcon                                uintptr
}

type winGUID struct {
	data1        uint32
	data2, data3 uint16
	data4        [8]byte
}

type winNotifyData struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	version             uint32
	infoTitle           [64]uint16
	infoFlags           uint32
	guid                winGUID
	balloonIcon         uintptr
}

type winApp struct {
	hwnd, instance, icon, pausedIcon uintptr
	settings, edit                   uintptr
	taskbarMessage                   uintptr
	policy                           Policy
	zh, manualHotkey, skipHotkey     bool
	seen, pending                    uintptr
	retries                          int
	manualPending                    bool
}

var winCurrent *winApp

func winString(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func (a *winApp) t(en, zh string) string {
	if a.zh {
		return zh
	}
	return en
}

func (a *winApp) alert(message string) {
	winMessageBox.Call(a.hwnd, uintptr(unsafe.Pointer(winString(message))), uintptr(unsafe.Pointer(winString("PlainDrop"))), 0x30)
}

func (a *winApp) save(policy Policy) bool {
	saved := policy
	saved.SkipNext = false
	if err := SavePolicy(saved); err != nil {
		a.alert(a.t("Could not save settings.", "无法保存设置。"))
		return false
	}
	a.policy = policy
	a.updateTray(1)
	return true
}

func winMakeIcon(instance uintptr, paused bool) uintptr {
	// CreateIcon uses word-aligned monochrome masks. Draw a page with
	// punched-out strokes so the glyph remains readable at 16 pixels.
	var and, xor [32]byte
	for i := range and {
		and[i] = 0xff
	}
	for y := 1; y < 15; y++ {
		for x := 3; x < 13; x++ {
			if (y < 4 && x > y+8) || (paused && y > 8 && x > 7) {
				continue
			}
			index := y*2 + x/8
			bit := byte(0x80 >> (x % 8))
			and[index] &^= bit
			if (y == 6 || y == 9 || y == 12) && x >= 5 && x <= 10 {
				continue
			}
			xor[index] |= bit
		}
	}
	if paused {
		for y := 9; y < 15; y++ {
			const pause = 0x35
			and[y*2+1] &^= pause
			xor[y*2+1] |= pause
		}
	}
	icon, _, _ := winCreateIcon.Call(instance, 16, 16, 1, 1, uintptr(unsafe.Pointer(&and[0])), uintptr(unsafe.Pointer(&xor[0])))
	return icon
}

func (a *winApp) updateTray(op uintptr) bool {
	data := winNotifyData{window: a.hwnd, id: 1, flags: 7, callback: winWMTray, icon: a.icon}
	data.size = uint32(unsafe.Sizeof(data))
	status := a.t("Automatic cleaning on", "自动清理已开启")
	if !a.policy.Auto {
		status = a.t("Automatic cleaning off", "自动清理已关闭")
		data.icon = a.pausedIcon
	}
	if a.policy.SkipNext {
		status += a.t(" · Skip next armed", " · 已启用跳过下次")
	}
	tip, _ := syscall.UTF16FromString("PlainDrop — " + status)
	copy(data.tip[:], tip)
	result, _, _ := winNotifyIcon.Call(op, uintptr(unsafe.Pointer(&data)))
	return result != 0
}

func (a *winApp) menu() {
	menu, _, _ := winCreateMenu.Call()
	if menu == 0 {
		return
	}
	defer winDestroyMenu.Call(menu)
	add := func(id uintptr, label string, checked bool) {
		var flags uintptr
		if checked {
			flags = 8
		}
		winAppendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(winString(label))))
	}
	skip := a.t("Skip next", "仅跳过下次")
	manual := a.t("Clean now", "立即清理")
	if a.skipHotkey {
		skip += "\tCtrl+Alt+K"
	}
	if a.manualHotkey {
		manual += "\tCtrl+Alt+V"
	}
	add(winAuto, a.t("Automatic cleaning", "自动清理"), a.policy.Auto)
	add(winSkip, skip, a.policy.SkipNext)
	add(winManual, manual, false)
	add(winURLs, a.t("Remove link tracking", "移除链接追踪参数"), a.policy.CleanURLs)
	add(winSettings, a.t("Settings / Excluded apps…", "设置 / 排除应用…"), false)
	winAppendMenu.Call(menu, 0x800, 0, 0)
	add(winExit, a.t("Exit", "退出"), false)
	var point winPoint
	winCursor.Call(uintptr(unsafe.Pointer(&point)))
	winForeground.Call(a.hwnd)
	command, _, _ := winTrackMenu.Call(menu, 0x182, uintptr(point.x), uintptr(point.y), 0, a.hwnd, 0)
	winPostMessage.Call(a.hwnd, 0, 0, 0)
	a.command(command)
}

func (a *winApp) command(id uintptr) {
	p := a.policy
	switch id {
	case winAuto:
		p.Auto = !p.Auto
		a.save(p)
	case winSkip:
		a.policy.SkipNext = !p.SkipNext
		a.updateTray(1)
	case winManual:
		sequence, _, _ := winClipboardSequence.Call()
		if sequence != 0 {
			a.queue(sequence, true)
		}
	case winURLs:
		p.CleanURLs = !p.CleanURLs
		a.save(p)
	case winSettings:
		a.showSettings()
	case winExit:
		winQuitMessage.Call(0)
	}
}

func (a *winApp) showSettings() {
	if a.settings != 0 {
		winShowWindow.Call(a.settings, 5)
		winForeground.Call(a.settings)
		return
	}
	const defaultPosition = 0x80000000
	window, _, _ := winCreateWindow.Call(0x10001, uintptr(unsafe.Pointer(winString("PlainDropSettings"))), uintptr(unsafe.Pointer(winString(a.t("PlainDrop Settings", "PlainDrop 设置")))),
		0x00c80000, defaultPosition, defaultPosition, 480, 340, a.hwnd, 0, a.instance, 0)
	if window == 0 {
		a.alert(a.t("Could not open settings.", "无法打开设置。"))
		return
	}
	a.settings = window
	font, _, _ := winStockObject.Call(17) // DEFAULT_GUI_FONT
	child := func(class, label string, exStyle, style, x, y, width, height, id uintptr) uintptr {
		control, _, _ := winCreateWindow.Call(exStyle, uintptr(unsafe.Pointer(winString(class))), uintptr(unsafe.Pointer(winString(label))), 0x50000000|style,
			x, y, width, height, window, id, a.instance, 0)
		if control != 0 {
			winSendMessage.Call(control, 0x30, font, 1)
		}
		return control
	}
	child("STATIC", a.t("Excluded apps (one .exe name or full path per line)", "排除的应用（每行一个 .exe 文件名或完整路径）"), 0, 0, 15, 15, 430, 23, 0)
	a.edit = child("EDIT", "", 0x200, 0x210044, 15, 43, 430, 200, 10)
	child("BUTTON", a.t("Save", "保存"), 0, 0x10001, 259, 252, 90, 28, winIDOK)
	child("BUTTON", a.t("Cancel", "取消"), 0, 0x10000, 355, 252, 90, 28, winIDCancel)
	if a.edit == 0 {
		winDestroyWindow.Call(window)
		return
	}
	winSendMessage.Call(a.edit, 0xc5, 65535, 0) // EM_SETLIMITTEXT
	winSetWindowText.Call(a.edit, uintptr(unsafe.Pointer(winString(strings.Join(a.policy.Excluded, "\r\n")))))
	winShowWindow.Call(window, 5)
	winForeground.Call(window)
	winSetFocus.Call(a.edit)
}

func (a *winApp) saveSettings() {
	length, _, _ := winGetWindowTextLength.Call(a.edit)
	if length > 65535 {
		return
	}
	buf := make([]uint16, length+1)
	got, _, _ := winGetWindowText.Call(a.edit, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if got != length {
		return
	}
	p := a.policy
	p.Excluded = winExclusions(syscall.UTF16ToString(buf))
	if a.save(p) {
		winDestroyWindow.Call(a.settings)
	}
}

func (a *winApp) queue(sequence uintptr, manual bool) {
	a.seen = sequence
	a.pending = sequence
	a.manualPending = manual
	a.retries = winMaxRetries
	a.attempt()
}

func (a *winApp) attempt() {
	winKillTimer.Call(a.hwnd, winRetryTimer)
	if a.pending != 0 && a.cleanClipboard(a.manualPending, a.pending) && a.retries > 0 {
		a.retries--
		timer, _, _ := winSetTimer.Call(a.hwnd, winRetryTimer, 25, 0)
		if timer != 0 {
			return
		}
	}
	a.pending = 0
}

func (a *winApp) clipboardChanged() {
	sequence, _, _ := winClipboardSequence.Call()
	if sequence == 0 || sequence == a.seen {
		return
	}
	if !a.policy.Auto {
		a.seen = sequence
		return
	}
	a.queue(sequence, false)
}

func winSettingsProc(window, message, wparam, lparam uintptr) uintptr {
	a := winCurrent
	switch message {
	case winWMCommand:
		switch wparam & 0xffff {
		case winIDOK:
			a.saveSettings()
			return 0
		case winIDCancel:
			winDestroyWindow.Call(window)
			return 0
		}
	case winWMDestroy:
		a.settings, a.edit = 0, 0
		return 0
	}
	result, _, _ := winDefaultProc.Call(window, message, wparam, lparam)
	return result
}

func winWindowProc(window, message, wparam, lparam uintptr) uintptr {
	a := winCurrent
	switch message {
	case winWMTray:
		// Shell_NotifyIcon W legacy callbacks put the mouse message in lParam.
		if lparam == 0x202 || lparam == 0x205 || lparam == 0x7b {
			a.menu()
		}
		return 0
	case winWMClipboard:
		a.clipboardChanged()
		return 0
	case winWMHotkey:
		a.command(wparam)
		return 0
	case winWMTimer:
		if wparam == winRetryTimer {
			a.attempt()
		}
		return 0
	case winWMClose:
		winQuitMessage.Call(0)
		return 0
	default:
		if a.taskbarMessage != 0 && message == a.taskbarMessage && a.hwnd != 0 {
			a.updateTray(0)
			return 0
		}
	}
	result, _, _ := winDefaultProc.Call(window, message, wparam, lparam)
	return result
}

func winClass(instance uintptr, name string, proc uintptr, settings bool) bool {
	class := winWindowClass{instance: instance, name: winString(name), proc: proc}
	class.size = uint32(unsafe.Sizeof(class))
	if settings {
		class.background = 16 // COLOR_BTNFACE + 1
		loadCursor := winUser.NewProc("LoadCursorW")
		class.cursor, _, _ = loadCursor.Call(0, 32512)
	}
	result, _, _ := winRegisterClass.Call(uintptr(unsafe.Pointer(&class)))
	return result != 0
}

func run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mutex, _, err := winCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(winString(`Local\PlainDrop.Tray.916e4ed8-48c3-451d-84f2-d23929ff23ca`))))
	if mutex == 0 {
		return
	}
	defer winCloseHandle.Call(mutex)
	if err == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		return
	}
	a := &winApp{policy: LoadPolicy()}
	winCurrent = a
	defer func() { winCurrent = nil }()
	language, _, _ := winUIlanguage.Call()
	a.zh = language&0x3ff == 4 // LANG_CHINESE
	a.instance, _, _ = winGetModule.Call(0)
	a.taskbarMessage, _, _ = winRegisterMessage.Call(uintptr(unsafe.Pointer(winString("TaskbarCreated"))))
	if !winClass(a.instance, "PlainDropTray", syscall.NewCallback(winWindowProc), false) {
		a.alert(a.t("Could not register the tray window.", "无法注册托盘窗口。"))
		return
	}
	defer func() { winUnregisterClass.Call(uintptr(unsafe.Pointer(winString("PlainDropTray"))), a.instance) }()
	if !winClass(a.instance, "PlainDropSettings", syscall.NewCallback(winSettingsProc), true) {
		a.alert(a.t("Could not register the settings window.", "无法注册设置窗口。"))
		return
	}
	defer func() { winUnregisterClass.Call(uintptr(unsafe.Pointer(winString("PlainDropSettings"))), a.instance) }()
	a.hwnd, _, _ = winCreateWindow.Call(0x80, uintptr(unsafe.Pointer(winString("PlainDropTray"))), uintptr(unsafe.Pointer(winString("PlainDrop"))),
		0x80000000, 0, 0, 0, 0, 0, 0, a.instance, 0)
	if a.hwnd == 0 {
		a.alert(a.t("Could not create the tray window.", "无法创建托盘窗口。"))
		return
	}
	defer winDestroyWindow.Call(a.hwnd)
	a.icon = winMakeIcon(a.instance, false)
	a.pausedIcon = winMakeIcon(a.instance, true)
	defer winDestroyIcon.Call(a.icon)
	defer winDestroyIcon.Call(a.pausedIcon)
	if !a.updateTray(0) {
		a.alert(a.t("Could not add the notification area icon.", "无法添加通知区域图标。"))
		return
	}
	defer a.updateTray(2)
	result, _, _ := winAddListener.Call(a.hwnd)
	if result == 0 {
		a.alert(a.t("Could not subscribe to clipboard updates.", "无法订阅剪贴板更新。"))
		return
	}
	defer winRemoveListener.Call(a.hwnd)
	a.seen, _, _ = winClipboardSequence.Call()
	result, _, _ = winRegisterHotkey.Call(a.hwnd, winManual, 0x4003, 'V')
	a.manualHotkey = result != 0
	result, _, _ = winRegisterHotkey.Call(a.hwnd, winSkip, 0x4003, 'K')
	a.skipHotkey = result != 0
	defer winUnregisterHotkey.Call(a.hwnd, winManual)
	defer winUnregisterHotkey.Call(a.hwnd, winSkip)
	for {
		var message winMessage
		result, _, _ := winGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		if a.settings != 0 {
			handled, _, _ := winIsDialogMessage.Call(a.settings, uintptr(unsafe.Pointer(&message)))
			if handled != 0 {
				continue
			}
		}
		winTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		winDispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
	}
}
