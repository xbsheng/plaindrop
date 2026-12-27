package main

import "testing"

func TestWinGlobalMemoryRoundTrip(t *testing.T) {
	// This exercises native allocation and copying on Windows without opening
	// the clipboard or accessing the user's desktop.
	for _, text := range []string{"", "ASCII", "中文😃\r\nSecond line"} {
		handle := winAllocateText(text)
		if handle == 0 {
			t.Fatal("GlobalAlloc failed")
		}
		data, ok := winReadGlobal(handle)
		winGlobalFree.Call(handle)
		if !ok {
			t.Fatal("reading GlobalAlloc memory failed")
		}
		got, ok := winDecodeText(data)
		if !ok || got != text {
			t.Errorf("got %q, %v; want %q, true", got, ok, text)
		}
	}
	if handle := winAllocateText("embedded\x00NUL"); handle != 0 {
		winGlobalFree.Call(handle)
		t.Error("allocated text containing embedded NUL")
	}
	if _, ok := winReadGlobal(0); ok {
		t.Error("accepted null memory handle")
	}
}
