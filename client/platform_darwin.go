//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework Carbon -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "clipboard_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var darwinPolicy Policy
var darwinPrivate bool

func run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	privateBoard, previewDirectory := "", ""
	if (len(os.Args) == 3 || (len(os.Args) == 5 && os.Args[3] == "--settings-preview")) && os.Args[1] == "--private-pasteboard" &&
		strings.HasPrefix(os.Args[2], "PlainDrop.Test.") {
		privateBoard = os.Args[2]
		darwinPrivate = true
		if len(os.Args) == 5 {
			previewDirectory = os.Args[4]
		}
	} else if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "PlainDrop: invalid arguments")
		return
	}
	if !darwinPrivate {
		lock, err := lockDarwinInstance()
		if err != nil {
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				fmt.Fprintln(os.Stderr, "PlainDrop: unable to acquire instance lock")
			}
			return
		}
		defer lock.Close()
		darwinPolicy = LoadPolicy()
	} else {
		darwinPolicy = Policy{Auto: true}
	}
	darwinPolicy.SkipNext = false
	name := C.CString(privateBoard)
	defer C.free(unsafe.Pointer(name))
	directory := C.CString(previewDirectory)
	defer C.free(unsafe.Pointer(directory))
	C.pd_run(name, directory)
}

func lockDarwinInstance() (*os.File, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	directory := filepath.Join(cache, "PlainDrop")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	return lockDarwinFile(filepath.Join(directory, "instance.lock"))
}

func lockDarwinFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func darwinFlag(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

//export pd_refresh
func pd_refresh() {
	C.pd_menu_state(darwinFlag(darwinPolicy.Auto), darwinFlag(darwinPolicy.SkipNext), darwinFlag(darwinPolicy.CleanURLs), C.int(languageIndex(darwinPolicy.Language)))
}

//export pd_change
func pd_change(action C.int, exclusions *C.char) C.int {
	next := darwinPolicy
	switch action {
	case 1:
		next.Auto = !next.Auto
	case 2:
		next.SkipNext = !next.SkipNext
	case 3:
		next.CleanURLs = !next.CleanURLs
	case 4:
		next.Excluded = parseDarwinExclusions(C.GoString(exclusions))
	case 5, 6, 7:
		next.Language = languageAt(int(action) - 5)
	default:
		return 0
	}
	if action != 2 && !darwinPrivate {
		persisted := next
		persisted.SkipNext = false
		if err := SavePolicy(persisted); err != nil {
			C.pd_save_error()
			return 0
		}
	}
	darwinPolicy = next
	pd_refresh()
	return 1
}

func parseDarwinExclusions(value string) []string {
	var result []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(value, "\n") {
		id := strings.ToLower(strings.TrimSpace(line))
		if id != "" && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

//export pd_exclusions
func pd_exclusions() *C.char {
	return C.CString(strings.Join(darwinPolicy.Excluded, "\n"))
}

//export pd_source_excluded
func pd_source_excluded(source *C.char) C.int {
	return darwinFlag(excludedSource(darwinPolicy.Excluded, C.GoString(source)))
}

//export pd_process
func pd_process(data *C.char, length C.int, source *C.char, rich, unsafeData, manual C.int, outputLength *C.int) unsafe.Pointer {
	var text string
	if data != nil {
		text = C.GoStringN(data, length)
	}
	out, write, consumed := Process(darwinPolicy, text, C.GoString(source), rich != 0, unsafeData != 0, manual != 0)
	if consumed {
		darwinPolicy.SkipNext = false
		pd_refresh()
	}
	if !write || unsafeData != 0 {
		return nil
	}
	*outputLength = C.int(len(out))
	return C.CBytes([]byte(out))
}

func testDarwinPasteboard() int {
	return int(C.pd_private_test())
}
