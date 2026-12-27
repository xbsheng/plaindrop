//go:build linux && cgo

package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestLinuxHTMLSafety(t *testing.T) {
	tests := []struct {
		name, html string
		safe       bool
	}{
		{"paragraph", "<p>你好 <strong>world</strong></p>", true},
		{"style", "<span style=\"font-weight:bold;color:red\">text</span>", true},
		{"table", "<table><tr><td rowspan=\"2\">text</td></tr></table>", true},
		{"link", "<a href=\"https://example.test\">text</a>", true},
		{"fragment", "<!--StartFragment--><p>text</p><!--EndFragment-->", true},
		{"full document", "<!DOCTYPE html><html><head><meta charset=\"utf-8\"></head><body>text</body></html>", true},
		{"image", "<p>text<img src=\"file:///image\"></p>", false},
		{"embed", "<p>text<object>data</object></p>", false},
		{"inline svg", "<p>text<svg><path /></svg></p>", false},
		{"image in style", "<span style=\"background:url(data:image/png;base64,xyz)\">text</span>", false},
		{"escaped style", "<span style=\"color:red;\\75rl(x)\">text</span>", false},
		{"stylesheet", "<style>p{color:red}</style><p>text</p>", false},
		{"metadata redirect", "<meta http-equiv=\"refresh\" content=\"0;url=x\"><p>text</p>", false},
		{"unrecognized comment", "<p>text<!-- [if IE]>extra <![endif] --></p>", false},
		{"handler", "<span onclick=\"nothing()\">text</span>", false},
		{"embedded zero", "<p>text</p>\x00", false},
		{"bad utf8", "\xff", false},
		{"large", strings.Repeat("x", 131073), false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := linuxHTMLSafe(tt.html); got != tt.safe {
				t.Fatalf("safe = %t, want %t", got, tt.safe)
			}
		})
	}
}

func TestLinuxSourceSafety(t *testing.T) {
	for _, source := range []string{"", "KeePassXC", "bitwarden", "1Password", "proton-pass", "CopyQ", "Klipper", "Xwayland", "qemu-x86_64"} {
		if linuxSourceSafe(source) {
			t.Errorf("accepted protected or unknown source %q", source)
		}
	}
	for _, source := range []string{"firefox", "chromium", "soffice.bin", "gtk-demo"} {
		if !linuxSourceSafe(source) {
			t.Errorf("rejected source %q", source)
		}
	}
}

func TestLinuxExcludedSettings(t *testing.T) {
	got := linuxExcluded("  firefox\n  ;foo\nFirefox\r\n, , code, soffice.bin")
	want := []string{"firefox", ";foo", "code", "soffice.bin"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLinuxDesktopSourceKeepsLegacyAndPackageSpecificExclusions(t *testing.T) {
	source := "/app/bin/editor\nflatpak:org.example.Editor"
	for _, entry := range []string{"editor", "/app/bin/editor", "flatpak:org.example.Editor"} {
		if !linuxSourceExcluded([]string{entry}, source) {
			t.Errorf("source did not match %q", entry)
		}
	}
	for _, entry := range []string{"/app/bin/Editor", "flatpak:org.other.Editor"} {
		if linuxSourceExcluded([]string{entry}, source) {
			t.Errorf("source unexpectedly matched %q", entry)
		}
	}
}
