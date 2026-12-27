package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Windows can reject a replacement if another operation has the destination
// open. Keep reads and replacements separate while staging each write privately.
var policyFileMu sync.RWMutex

type savedPolicy struct {
	Language  string   `json:"language,omitempty"`
	Auto      bool     `json:"auto"`
	CleanURLs bool     `json:"cleanURLs"`
	Excluded  []string `json:"excluded"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "PlainDrop", "config.json"), nil
}

func LoadPolicy() Policy {
	path, err := configPath()
	if err != nil {
		return Policy{Auto: true}
	}
	p, err := readPolicy(path)
	if err != nil {
		return Policy{Auto: true}
	}
	return p
}

func readPolicy(path string) (Policy, error) {
	policyFileMu.RLock()
	defer policyFileMu.RUnlock()

	file, err := os.Open(path)
	if err != nil {
		return Policy{}, err
	}
	defer file.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return Policy{}, err
	}
	if len(data) > limit {
		return Policy{}, errors.New("PlainDrop configuration exceeds 1 MiB")
	}
	settings := savedPolicy{Auto: true}
	if err := json.Unmarshal(data, &settings); err != nil {
		return Policy{}, err
	}
	return Policy{
		Auto: settings.Auto, CleanURLs: settings.CleanURLs, Excluded: settings.Excluded, Language: settingsLanguage(settings.Language),
	}, nil
}

func SavePolicy(p Policy) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	return writePolicy(path, p)
}

func writePolicy(path string, p Policy) error {
	data, err := json.MarshalIndent(savedPolicy{
		Auto: p.Auto, CleanURLs: p.CleanURLs, Excluded: p.Excluded, Language: settingsLanguage(p.Language),
	}, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > 1<<20 {
		return errors.New("PlainDrop configuration exceeds 1 MiB")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(append(data, '\n'))
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	policyFileMu.Lock()
	defer policyFileMu.Unlock()
	return os.Rename(file.Name(), path)
}

func settingsLanguage(value string) string {
	switch value {
	case "zh-CN", "en":
		return value
	default:
		return ""
	}
}

func languageAt(index int) string {
	switch index {
	case 1:
		return "zh-CN"
	case 2:
		return "en"
	default:
		return ""
	}
}

func languageIndex(value string) int {
	switch value {
	case "zh-CN":
		return 1
	case "en":
		return 2
	default:
		return 0
	}
}

// Picker selections use newlines as separators, since executable paths can
// contain commas and leading or trailing spaces.
func parseSelectedSources(text string) []string {
	var sources []string
	seen := make(map[string]bool)
	for _, source := range strings.Split(text, "\n") {
		if source != "" && !seen[source] {
			seen[source] = true
			sources = append(sources, source)
		}
	}
	return sources
}
