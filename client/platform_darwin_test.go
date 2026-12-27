//go:build darwin && cgo

package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

func TestDarwinPrivatePasteboard(t *testing.T) {
	if step := testDarwinPasteboard(); step != 0 {
		t.Fatalf("private pasteboard test failed at step %d", step)
	}
}

func TestDarwinExclusions(t *testing.T) {
	got := parseDarwinExclusions(" COM.Editor \r\n\n net.Other \ncom.EDITOR\n")
	want := []string{"com.editor", "net.other"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDarwinInstanceLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "instance.lock")
	first, err := lockDarwinFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := lockDarwinFile(path)
	if second != nil {
		second.Close()
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("second lock returned %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err = lockDarwinFile(path)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}
