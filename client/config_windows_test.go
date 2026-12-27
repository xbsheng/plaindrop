package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestWinPolicyReadDuringReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	first := Policy{Auto: true, Excluded: []string{"first.exe"}}
	second := Policy{CleanURLs: true, Excluded: []string{"second.exe"}}
	if err := writePolicy(path, first); err != nil {
		t.Fatal(err)
	}

	ready := make(chan struct{})
	writes := make(chan error, 1)
	go func() {
		<-ready
		for i := 0; i < 20; i++ {
			p := first
			if i%2 == 0 {
				p = second
			}
			if err := writePolicy(path, p); err != nil {
				writes <- err
				return
			}
		}
		writes <- nil
	}()
	close(ready)
	for i := 0; i < 30; i++ {
		got, err := readPolicy(path)
		if err != nil || (!reflect.DeepEqual(got, first) && !reflect.DeepEqual(got, second)) {
			t.Errorf("read during replacement = %+v, %v", got, err)
			break
		}
	}
	if err := <-writes; err != nil {
		t.Fatal(err)
	}
}
