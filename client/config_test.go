package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSettingsKeepLegacyExclusionsWhenAddingLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"cleanURLs":true,"excluded":["legacy","missing.exe"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := readPolicy(path)
	if err != nil || !policy.Auto || !policy.CleanURLs || policy.Language != "" {
		t.Fatalf("legacy configuration: %+v, %v", policy, err)
	}
	policy.Language = "zh-CN"
	if err := writePolicy(path, policy); err != nil {
		t.Fatal(err)
	}
	updated, err := readPolicy(path)
	if err != nil || !reflect.DeepEqual(updated, policy) {
		t.Fatalf("reloaded configuration: %+v, %v", updated, err)
	}
}

func TestSelectionPreservesExecutablePathsWithCommas(t *testing.T) {
	want := []string{"/opt/Editor, Inc/editor", "/opt/Other/editor"}
	got := parseSelectedSources(want[0] + "\n" + want[1] + "\n" + want[0] + "\n")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("selection = %q, want %q", got, want)
	}
}
