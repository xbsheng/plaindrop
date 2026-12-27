package main

import (
	"strings"
	"syscall"
	"unsafe"
)

const (
	winPayloadMax = 8 << 20
)

var (
	winOpenClipboard     = winUser.NewProc("OpenClipboard")
	winCloseClipboard    = winUser.NewProc("CloseClipboard")
	winClipboardSequence = winUser.NewProc("GetClipboardSequenceNumber")
	winClipboardOwner    = winUser.NewProc("GetClipboardOwner")
	winEnumFormats       = winUser.NewProc("EnumClipboardFormats")
	winFormatName        = winUser.NewProc("GetClipboardFormatNameW")
	winGetClipboardData  = winUser.NewProc("GetClipboardData")
	winEmptyClipboard    = winUser.NewProc("EmptyClipboard")
	winSetClipboardData  = winUser.NewProc("SetClipboardData")
	winSetLastError      = winKernel.NewProc("SetLastError")
	winGlobalSize        = winKernel.NewProc("GlobalSize")
	winGlobalLock        = winKernel.NewProc("GlobalLock")
	winGlobalUnlock      = winKernel.NewProc("GlobalUnlock")
	winGlobalAlloc       = winKernel.NewProc("GlobalAlloc")
	winGlobalFree        = winKernel.NewProc("GlobalFree")
	winMoveMemory        = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlMoveMemory")
	winWindowPID         = winUser.NewProc("GetWindowThreadProcessId")
	winOpenProcess       = winKernel.NewProc("OpenProcess")
	winProcessName       = winKernel.NewProc("QueryFullProcessImageNameW")
	winProcessAppID      = winKernel.NewProc("GetApplicationUserModelId")
)

func winSource(owner uintptr) (source, appID string) {
	var pid uint32
	winWindowPID.Call(owner, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return "", ""
	}
	process, _, _ := winOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if process == 0 {
		return "", ""
	}
	defer winCloseHandle.Call(process)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	ok, _, _ := winProcessName.Call(process, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 || size == 0 || size > uint32(len(buf)) {
		return "", ""
	}
	source = syscall.UTF16ToString(buf[:size])
	var identity [256]uint16
	length := uint32(len(identity))
	status, _, _ := winProcessAppID.Call(process, uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&identity[0])))
	if status == 0 && length > 0 && length <= uint32(len(identity)) {
		appID = syscall.UTF16ToString(identity[:length])
	}
	return source, appID
}

func winReadFormats() ([]winClipboardFormat, bool) {
	var formats []winClipboardFormat
	var id uintptr
	for {
		winSetLastError.Call(0)
		next, _, err := winEnumFormats.Call(id)
		if next == 0 {
			return formats, err == syscall.Errno(0)
		}
		id = next
		format := winClipboardFormat{id: id}
		if id >= 0xc000 {
			var buf [256]uint16
			length, _, _ := winFormatName.Call(id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			if length == 0 || length >= uintptr(len(buf)) {
				return nil, false
			}
			format.name = syscall.UTF16ToString(buf[:length])
		}
		formats = append(formats, format)
	}
}

func winReadPayload(format uintptr) ([]byte, bool) {
	handle, _, _ := winGetClipboardData.Call(format)
	return winReadGlobal(handle)
}

func winReadGlobal(handle uintptr) ([]byte, bool) {
	if handle == 0 {
		return nil, false
	}
	size, _, _ := winGlobalSize.Call(handle)
	if size == 0 || size > winPayloadMax {
		return nil, false
	}
	ptr, _, _ := winGlobalLock.Call(handle)
	if ptr == 0 {
		return nil, false
	}
	defer winGlobalUnlock.Call(handle)
	// GlobalLock's result is a native address. Keep it as a uintptr and
	// perform the copy in Windows while the allocation is locked.
	data := make([]byte, size)
	winMoveMemory.Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
	return data, true
}

func winAllocateText(text string) uintptr {
	data, err := syscall.UTF16FromString(text)
	if err != nil || len(data) > winPayloadMax/2 {
		return 0
	}
	handle, _, _ := winGlobalAlloc.Call(2, uintptr(len(data)*2)) // GMEM_MOVEABLE
	if handle == 0 {
		return 0
	}
	ptr, _, _ := winGlobalLock.Call(handle)
	if ptr == 0 {
		winGlobalFree.Call(handle)
		return 0
	}
	winMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	winGlobalUnlock.Call(handle)
	return handle
}

func winReplaceClipboard(text string) bool {
	handle := winAllocateText(text)
	if handle == 0 {
		return false
	}
	emptied, _, _ := winEmptyClipboard.Call()
	if emptied == 0 {
		winGlobalFree.Call(handle)
		return false
	}
	// SetClipboardData takes ownership of the prepared buffer on success.
	written, _, _ := winSetClipboardData.Call(cfUnicodeText, handle)
	if written == 0 {
		winGlobalFree.Call(handle)
		return false
	}
	return true
}

func (a *winApp) cleanClipboard(manual bool, expected uintptr) (busy bool) {
	if !manual && !a.policy.Auto {
		return false
	}
	opened, _, _ := winOpenClipboard.Call(a.hwnd)
	if opened == 0 {
		return true
	}
	skipWasArmed := a.policy.SkipNext
	defer func() {
		winCloseClipboard.Call()
		if skipWasArmed != a.policy.SkipNext {
			a.updateTray(1)
		}
	}()
	sequence, _, _ := winClipboardSequence.Call()
	if sequence == 0 || sequence != expected {
		return false
	}
	owner, _, _ := winClipboardOwner.Call()
	if owner == 0 || (owner == a.hwnd && !manual) {
		return false
	}
	source, appID := winSource(owner)
	if source == "" || winSensitiveSource(source) || winSensitiveSource(appID) ||
		(!manual && winSourceExcluded(source, a.policy.Excluded, appID)) {
		return false
	}
	formats, ok := winReadFormats()
	if !ok {
		return false
	}
	rich, safe := winClassifyFormats(formats)
	if !safe {
		return false
	}
	for _, format := range formats {
		if format.name == "" {
			continue
		}
		payload, ok := winReadPayload(format.id)
		if !ok {
			return false
		}
		cut := strings.IndexByte(string(payload), 0)
		if cut < 0 || !winSafeRich(format.name, string(payload[:cut])) {
			return false
		}
	}
	payload, ok := winReadPayload(cfUnicodeText)
	if !ok {
		return false
	}
	text, ok := winDecodeText(payload)
	if !ok || text == "" {
		return false
	}
	current, _, _ := winClipboardSequence.Call()
	if current != sequence {
		// Delayed rendering can advance the sequence. Ignore the rendering
		// notification generated by our own clipboard read.
		a.seen = current
		return false
	}
	out, write, consumed := Process(a.policy, text, source, len(rich) != 0, false, manual)
	if consumed {
		a.policy.SkipNext = false
	}
	if write {
		winReplaceClipboard(out)
		// Windows can synthesize text formats when the clipboard closes.
		// The owner check also suppresses those resulting notifications.
		a.seen, _, _ = winClipboardSequence.Call()
	}
	return false
}
