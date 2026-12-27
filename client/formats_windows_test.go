package main

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func TestWinFormatSafety(t *testing.T) {
	plain := winClipboardFormat{id: cfUnicodeText}
	html := winClipboardFormat{id: 0xc101, name: "HTML Format"}
	rtf := winClipboardFormat{id: 0xc102, name: "Rich Text Format"}
	t.Run("plain and standard synthesized aliases", func(t *testing.T) {
		got, safe := winClassifyFormats([]winClipboardFormat{plain, {id: 1}, {id: 7}, {id: 16}})
		if !safe || len(got) != 0 {
			t.Fatalf("formats %v, safe %v", got, safe)
		}
	})
	t.Run("multiple rich formats", func(t *testing.T) {
		got, safe := winClassifyFormats([]winClipboardFormat{rtf, plain, html})
		if !safe || !reflect.DeepEqual(got, []uintptr{rtf.id, html.id}) {
			t.Fatalf("formats %v, safe %v", got, safe)
		}
	})
	for _, id := range []uintptr{0, 2, 3, 4, 5, 6, 8, 9, 10, 11, 12, 14, 15, 17, 0x80, 0x200, 0x300} {
		if _, safe := winClassifyFormats([]winClipboardFormat{plain, html, {id: id}}); safe {
			t.Errorf("unexpectedly accepts mixed clipboard with standard format %d", id)
		}
	}
	for _, name := range []string{
		"", "PNG", "FileContents", "Shell IDList Array", "FileGroupDescriptorW",
		"CanIncludeInClipboardHistory", "CanUploadToCloudClipboard",
		"ExcludeClipboardContentFromMonitorProcessing", "Clipboard Viewer Ignore",
		"Chromium Web Custom MIME Data Format", "Rich Text Format Without Objects", "HTML Format ",
	} {
		if _, safe := winClassifyFormats([]winClipboardFormat{plain, rtf, {id: 0xc200, name: name}}); safe {
			t.Errorf("unexpectedly accepts registered format %q", name)
		}
	}
	for _, formats := range [][]winClipboardFormat{nil, {{id: 1}}, {html}, {rtf, html, {id: 1}}} {
		if _, safe := winClassifyFormats(formats); safe {
			t.Errorf("unexpectedly accepts non-Unicode clipboard %+v", formats)
		}
	}
}

func TestWinRichContent(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		safe          bool
	}{
		{"HTML Format", "Version:0.9\r\n<html><body><!--StartFragment--><div style=\"font-weight: bold\">中文<br/>a &lt; b</div><!--EndFragment--></body></html>", true},
		{"html format", `<!DOCTYPE html><P><A href="https://example.test">Link</A></P>`, true},
		{"HTML Format", `<html><body><p>caption</p><img src="data:image/png;base64,abc"></body></html>`, false},
		{"HTML Format", `<span style="background: u&#114;l(file:///fixture.png)">x</span>`, false},
		{"HTML Format", `<span style="color: blue; background: u\72 l(fake)">x</span>`, false},
		{"HTML Format", `<div SRC="file:///fixture.png">x</div>`, false},
		{"HTML Format", `<style>p { background: red }</style><p>Text</p>`, false},
		{"HTML Format", `<div><svg><text>Text</text></svg></div>`, false},
		{"HTML Format", `<div><iframe>Text</iframe></div>`, false},
		{"HTML Format", `<div><table><tr><td>Formula</td></tr></table></div>`, false},
		{"HTML Format", `<div><object>Text</object></div>`, false},
		{"HTML Format", `<p><img src="unexpected">Text`, false},
		{"HTML Format", `<p><broken`, false},
		{"HTML Format", `only text`, false},
		{"HTML Format", "", false},
		{"Rich Text Format", `{\rtf1\ansi Hello \b world\b0}`, true},
		{"Rich Text Format", `{\rtf1{\fonttbl{\f0 Arial;}}\f0 Some text}`, true},
		{"Rich Text Format", `{\rtf1{\pict\pngblip 1234} caption}`, false},
		{"Rich Text Format", `{\rtf1{\object\objemb synthetic} caption}`, false},
		{"Rich Text Format", `{\rtf1{\bin4 1234}}`, false},
		{"Rich Text Format", `{\rtf1{\field fake}}`, false},
		{"Rich Text Format", `{\rtf1{\shppict fake}}`, false},
		{"Rich Text Format", `{\rtf1{\filetbl fake}}`, false},
		{"Rich Text Format", `{\rtf1 missing closing brace`, false},
		{"other", "<b>Text</b>", false},
	} {
		if got := winSafeRich(tc.name, tc.payload); got != tc.safe {
			t.Errorf("winSafeRich(%q, %q) = %v, want %v", tc.name, tc.payload, got, tc.safe)
		}
	}
}

func TestWinUTF16(t *testing.T) {
	for _, tc := range []struct {
		data []uint16
		want string
		ok   bool
	}{
		{nil, "", false},
		{[]uint16{0}, "", true},
		{[]uint16{'x'}, "", false},
		{[]uint16{'中', 0xd83d, 0xde03, 0}, "中😃", true},
		{[]uint16{0xd800, 0}, "", false},
		{[]uint16{0xd800, 'x', 0}, "", false},
		{[]uint16{0xdc00, 0}, "", false},
		{[]uint16{'x', 0, 0x9999}, "x", true},
		{[]uint16{'a', '\r', '\n', 'b', 0}, "a\r\nb", true},
	} {
		data := make([]byte, len(tc.data)*2)
		for i, u := range tc.data {
			binary.LittleEndian.PutUint16(data[i*2:], u)
		}
		actual, ok := winDecodeText(data)
		if actual != tc.want || ok != tc.ok {
			t.Errorf("decode %x: %q, %v; want %q, %v", data, actual, ok, tc.want, tc.ok)
		}
	}
	if _, ok := winDecodeText([]byte{'x', 0, 0}); ok {
		t.Fatal("accepted incomplete NUL terminator")
	}
}

func TestWinExclusionsAndSensitiveSources(t *testing.T) {
	exclusions := winExclusions(" \r\n Notepad.EXE  \r\nnotepad.exe\r\nC:/Program Files/Editor/Editor.exe\r\n")
	want := []string{"Notepad.EXE", "C:/Program Files/Editor/Editor.exe"}
	if !reflect.DeepEqual(exclusions, want) {
		t.Fatalf("got %q, want %q", exclusions, want)
	}
	for _, tc := range []struct {
		source   string
		excluded bool
	}{
		{`C:\Windows\Notepad.exe`, true},
		{`c:\PROGRAM FILES\Editor\editor.exe`, true},
		{`D:\Editor\editor.exe`, false},
	} {
		if got := winSourceExcluded(tc.source, exclusions, ""); got != tc.excluded {
			t.Errorf("source %q excluded: got %v, want %v", tc.source, got, tc.excluded)
		}
	}
	for _, source := range []string{`C:\Apps\1Password.exe`, `C:\Apps\KeePassXC.EXE`, "Bitwarden.exe", "CredentialUIBroker.exe", "Keeper.exe"} {
		if !winSensitiveSource(source) {
			t.Errorf("failed to detect sensitive owner %q", source)
		}
	}
	for _, source := range []string{`C:\Apps\KeePass\editor.exe`, "Chrome.exe", "notepad.exe", ""} {
		if winSensitiveSource(source) {
			t.Errorf("unexpected sensitive owner %q", source)
		}
	}
}
