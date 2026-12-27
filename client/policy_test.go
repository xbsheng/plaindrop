package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestProcess(t *testing.T) {
	const raw = "中文👩‍💻\r\ne\u0301\r\t\n"
	for _, tc := range []struct {
		name                     string
		p                        Policy
		source, input, want      string
		rich, unsafeData, manual bool
		write, consumed          bool
	}{
		{name: "default rich", p: Policy{Auto: true}, input: raw, want: raw, rich: true, write: true},
		{name: "default plain", p: Policy{Auto: true}, input: raw, want: raw},
		{name: "disabled", input: raw, want: raw, rich: true},
		{name: "excluded", p: Policy{Auto: true, SkipNext: true, Excluded: []string{" Example.App "}}, source: "example.app", input: raw, want: raw, rich: true},
		{name: "skip", p: Policy{Auto: true, SkipNext: true}, input: raw, want: raw, rich: true, consumed: true},
		{name: "skip plain", p: Policy{Auto: true, SkipNext: true}, input: raw, want: raw, consumed: true},
		{name: "skip disabled", p: Policy{SkipNext: true}, input: raw, want: raw, rich: true},
		{name: "manual overrides skip and exclusion", p: Policy{SkipNext: true, Excluded: []string{"example"}}, source: "example", input: raw, want: raw, rich: true, manual: true, write: true},
		{name: "unsafe auto", p: Policy{Auto: true, SkipNext: true}, input: raw, want: raw, rich: true, unsafeData: true},
		{name: "unsafe manual", input: raw, want: raw, rich: true, unsafeData: true, manual: true},
		{name: "no text", p: Policy{Auto: true}, rich: true},
		{name: "invalid text", p: Policy{Auto: true}, input: "\xff", want: "\xff", rich: true},
		{name: "embedded NUL", p: Policy{Auto: true}, input: "a\x00b", want: "a\x00b", rich: true},
		{name: "tracking opt in", p: Policy{Auto: true, CleanURLs: true}, input: "https://example.test?utm_source=x", want: "https://example.test", write: true},
		{name: "tracking opt out", p: Policy{Auto: true}, input: "https://example.test?utm_source=x", want: "https://example.test?utm_source=x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, write, consumed := Process(tc.p, tc.input, tc.source, tc.rich, tc.unsafeData, tc.manual)
			if out != tc.want || write != tc.write || consumed != tc.consumed {
				t.Fatalf("Process = (%q, %t, %t), want (%q, %t, %t)", out, write, consumed, tc.want, tc.write, tc.consumed)
			}
		})
	}
}

func TestCleanURLs(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"中文（https://例子.test/路径?utm_source=x）。\r\n", "中文（https://例子.test/路径）。\r\n"},
		{"(HTTPS://example.test/a(b)?q=x%20y&utm_source=x&q=x+y#frag).", "(HTTPS://example.test/a(b)?q=x%20y&q=x+y#frag)."},
		{"https://example.test/?%75tm_source=x https://example.org?fbclid=y", "https://example.test/ https://example.org"},
		{"https://example.test?X-Amz-Signature=abc&utm_source=x", ""},
		{"https://example.test?Policy=abc&Signature=def&utm_source=x", ""},
		{"https://example.test?sv=1&sig=abc&utm_source=x", ""},
		{"https://example.test?customKey=opaque&utm_source=x", ""},
		{"https://example.test?utm_source=%XX", ""},
		{"https://user:secret@example.test?utm_source=x", ""},
		{"file:///tmp/example?utm_source=x", ""},
		{"https://example.test?utm_source=x;q=y", ""},
		{"https://example.test#topic?utm_source=x", ""},
	} {
		want := tc.want
		if want == "" {
			want = tc.input
		}
		got := cleanURLs(tc.input)
		if got != want {
			t.Errorf("cleanURLs(%q) = %q, want %q", tc.input, got, want)
		}
		if cleanURLs(got) != got {
			t.Errorf("cleanURLs is not idempotent for %q", tc.input)
		}
	}
}

func TestPolicyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "config.json")
	if _, err := readPolicy(path); !os.IsNotExist(err) {
		t.Fatalf("read missing: %v", err)
	}
	input := Policy{SkipNext: true, CleanURLs: true, Excluded: []string{"Example.exe", "编辑器"}}
	if err := writePolicy(path, input); err != nil {
		t.Fatal(err)
	}
	want := input
	want.SkipNext = false
	got, err := readPolicy(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("read = %+v, %v, want %+v", got, err, want)
	}
	if err := os.WriteFile(path, []byte(`{"excluded":["legacy"],"skipNext":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = readPolicy(path)
	if err != nil || !got.Auto || got.SkipNext || !reflect.DeepEqual(got.Excluded, []string{"legacy"}) {
		t.Fatalf("legacy read = %+v, %v", got, err)
	}
	for _, invalid := range []string{`{"auto":`, `{} {}`, strings.Repeat(" ", 1<<20+1)} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readPolicy(path); err == nil {
			t.Error("invalid settings accepted")
		}
	}
}

func TestConcurrentPolicyWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "PlainDrop", "config.json")
	left := Policy{Auto: true, Excluded: []string{"one"}}
	right := Policy{CleanURLs: true, Excluded: []string{"two"}}
	var writes sync.WaitGroup
	for _, p := range []Policy{left, right} {
		writes.Add(1)
		go func() {
			defer writes.Done()
			for i := 0; i < 10; i++ {
				if err := writePolicy(path, p); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	writes.Wait()
	got, err := readPolicy(path)
	if err != nil || (!reflect.DeepEqual(got, left) && !reflect.DeepEqual(got, right)) {
		t.Fatalf("read after concurrent writes = %+v, %v", got, err)
	}
}

func TestOversizedSavePreservesSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Policy{Auto: true, Excluded: []string{"editor"}}
	if err := writePolicy(path, want); err != nil {
		t.Fatal(err)
	}
	if err := writePolicy(path, Policy{Excluded: []string{strings.Repeat("x", 1<<20)}}); err == nil {
		t.Fatal("oversized settings accepted")
	}
	if got, err := readPolicy(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("read after rejected save = %+v, %v", got, err)
	}
}

func BenchmarkProcess(b *testing.B) {
	for _, tc := range []struct {
		name, input string
		cleanURLs   bool
	}{
		{"default rich", strings.Repeat("中文 mixed text\r\n", 256), false},
		{"tracking no links", strings.Repeat("中文 mixed text\r\n", 256), true},
		{"tracking many links", strings.Repeat("https://example.test/?q=x&utm_source=y\n", 20), true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			p := Policy{Auto: true, CleanURLs: tc.cleanURLs}
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.input)))
			for i := 0; i < b.N; i++ {
				Process(p, tc.input, "", true, false, false)
			}
		})
	}
}
