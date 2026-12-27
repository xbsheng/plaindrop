package main

import (
	"strings"
	"unicode/utf8"
)

type Policy struct {
	Auto, SkipNext, CleanURLs bool
	Excluded                  []string
	Language                  string
}

func Process(p Policy, text, source string, rich, unsafeData, manual bool) (out string, write, consumed bool) {
	if unsafeData || text == "" || strings.ContainsRune(text, 0) || !utf8.ValidString(text) {
		return text, false, false
	}
	if !manual {
		if !p.Auto || excludedSource(p.Excluded, source) {
			return text, false, false
		}
		if p.SkipNext {
			return text, false, true
		}
	}
	out = text
	if p.CleanURLs {
		out = cleanURLs(text)
	}
	return out, rich || out != text, false
}

func excludedSource(excluded []string, source string) bool {
	source = strings.TrimSpace(source)
	if source == "" {
		return false
	}
	for _, entry := range excluded {
		if strings.EqualFold(strings.TrimSpace(entry), source) {
			return true
		}
	}
	return false
}
