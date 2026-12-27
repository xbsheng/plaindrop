//go:build linux && !cgo

package main

import (
	"fmt"
	"os"
)

func run() {
	fmt.Fprintln(os.Stderr, "PlainDrop needs a Linux build with cgo and the native desktop libraries.")
	os.Exit(1)
}
