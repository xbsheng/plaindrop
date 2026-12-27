package main

import (
	"testing"
	"unsafe"
)

func TestWinABISizes(t *testing.T) {
	check := func(name string, got, narrow, wide uintptr) {
		t.Helper()
		want := wide
		if unsafe.Sizeof(uintptr(0)) == 4 {
			want = narrow
		}
		if got != want {
			t.Errorf("%s size %d, want %d", name, got, want)
		}
	}
	check("WNDCLASSEXW", unsafe.Sizeof(winWindowClass{}), 48, 80)
	check("NOTIFYICONDATAW", unsafe.Sizeof(winNotifyData{}), 956, 976)
	check("MSG", unsafe.Sizeof(winMessage{}), 32, 48)
	check("POINT", unsafe.Sizeof(winPoint{}), 8, 8)
}
