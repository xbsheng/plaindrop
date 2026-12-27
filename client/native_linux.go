//go:build linux && cgo

package main

/*
#cgo pkg-config: gtk+-3.0 ayatana-appindicator3-0.1 x11 xfixes xres libxml-2.0
#cgo CFLAGS: -Wall -Wextra -Wno-deprecated-declarations -Wno-unused-parameter
#include "native_linux.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"
)

// All callbacks and UI updates run on the GTK main thread.
var linuxPolicy Policy

func run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "Usage: plaindrop [--clean|--settings]")
		return
	}
	argument := ""
	if len(os.Args) == 2 {
		argument = os.Args[1]
		if argument != "--clean" && argument != "--settings" {
			fmt.Fprintln(os.Stderr, "Usage: plaindrop [--clean|--settings]")
			return
		}
	}
	linuxPolicy = LoadPolicy()
	arg := C.CString(argument)
	defer C.free(unsafe.Pointer(arg))
	if code := C.pd_run(arg); code != 0 {
		os.Exit(int(code))
	}
}

func linuxSync() {
	excluded := C.CString(strings.Join(linuxPolicy.Excluded, "\n"))
	defer C.free(unsafe.Pointer(excluded))
	C.pd_sync(linuxBool(linuxPolicy.Auto), linuxBool(linuxPolicy.SkipNext), linuxBool(linuxPolicy.CleanURLs), C.int(languageIndex(linuxPolicy.Language)), excluded)
}

func linuxBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func linuxExcluded(text string) []string {
	var entries []string
	seen := make(map[string]bool)
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' }) {
		entry := strings.TrimSpace(line)
		key := strings.ToLower(entry)
		if entry != "" && !seen[key] {
			seen[key] = true
			entries = append(entries, entry)
		}
	}
	return entries
}

//export pdGoReady
func pdGoReady() {
	linuxSync()
}

//export pdGoAction
func pdGoAction(action, enabled C.int, text *C.char) C.int {
	next := linuxPolicy
	switch action {
	case C.PD_AUTO:
		next.Auto = enabled != 0
	case C.PD_SKIP:
		linuxPolicy.SkipNext = enabled != 0
		linuxSync()
		return 1
	case C.PD_URLS:
		next.CleanURLs = enabled != 0
	case C.PD_EXCLUDED:
		next.Excluded = parseSelectedSources(C.GoString(text))
	case C.PD_LANGUAGE:
		next.Language = languageAt(int(enabled))
	default:
		return 0
	}
	persisted := next
	persisted.SkipNext = false
	if err := SavePolicy(persisted); err != nil {
		linuxSync()
		C.pd_settings_error()
		return 0
	}
	linuxPolicy = next
	linuxSync()
	return 1
}

//export pdGoInterested
func pdGoInterested(manual C.int) C.int {
	return linuxBool(linuxPolicy.Auto || manual != 0)
}

//export pdGoReadText
func pdGoReadText(source *C.char, rich, manual C.int) C.int {
	if manual != 0 {
		return linuxBool(rich != 0 || linuxPolicy.CleanURLs)
	}
	if !linuxPolicy.Auto || (rich == 0 && !linuxPolicy.CleanURLs && !linuxPolicy.SkipNext) {
		return 0
	}
	if linuxSourceExcluded(linuxPolicy.Excluded, C.GoString(source)) {
		return 0
	}
	return 1
}

//export pdGoProcess
func pdGoProcess(data *C.char, size C.int, source *C.char, rich, manual C.int, outSize *C.int) *C.char {
	name := C.GoString(source)
	if manual == 0 && linuxSourceExcluded(linuxPolicy.Excluded, name) {
		return nil
	}
	text := C.GoStringN(data, size)
	policy := linuxPolicy
	policy.Excluded = nil
	out, write, consumed := Process(policy, text, name, rich != 0, false, manual != 0)
	if consumed {
		linuxPolicy.SkipNext = false
		linuxSync()
	}
	if !write || out == "" {
		return nil
	}
	*outSize = C.int(len(out))
	return C.CString(out)
}

func linuxHTMLSafe(html string) bool {
	data := C.CString(html)
	defer C.free(unsafe.Pointer(data))
	return C.pd_html_safe(data, C.size_t(len(html))) != 0
}

func linuxSourceSafe(source string) bool {
	data := C.CString(source)
	defer C.free(unsafe.Pointer(data))
	return C.pd_source_safe(data) != 0
}

func linuxSourceExcluded(excluded []string, source string) bool {
	executable, desktopID, _ := strings.Cut(source, "\n")
	for _, entry := range excluded {
		if filepath.IsAbs(entry) {
			if entry == executable {
				return true
			}
		} else if (desktopID != "" && entry == desktopID) || strings.EqualFold(strings.TrimSpace(entry), filepath.Base(executable)) {
			return true
		}
	}
	return false
}
