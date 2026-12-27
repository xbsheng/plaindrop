package main

import (
	"net/url"
	"regexp"
	"strings"
)

var webLink = regexp.MustCompile("(?i)https?://[^\\s\\p{Z}\\p{C}\"<>`“”‘’]+")

func cleanURLs(text string) string {
	if !strings.Contains(text, "?") {
		return text
	}
	return webLink.ReplaceAllStringFunc(text, cleanLink)
}

func cleanLink(candidate string) string {
	original := candidate
	candidate = strings.TrimRight(candidate, ".,!?;:。，、；！？")
	for _, brackets := range [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}, {"（", "）"}, {"【", "】"}, {"《", "》"}} {
		extra := strings.Count(candidate, brackets[1]) - strings.Count(candidate, brackets[0])
		for extra > 0 && strings.HasSuffix(candidate, brackets[1]) {
			candidate = strings.TrimSuffix(candidate, brackets[1])
			extra--
		}
	}
	beforeFragment, fragment, hasFragment := strings.Cut(candidate, "#")
	base, query, hasQuery := strings.Cut(beforeFragment, "?")
	if !hasQuery || query == "" || strings.ContainsAny(query, ";?") {
		return original
	}
	parsed, err := url.Parse(candidate)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil {
		return original
	}

	parts := strings.Split(query, "&")
	kept := parts[:0]
	for _, part := range parts {
		key, value, hasValue := strings.Cut(part, "=")
		if !hasValue {
			return original
		}
		key, err := url.QueryUnescape(key)
		if err != nil {
			return original
		}
		if _, err := url.QueryUnescape(value); err != nil {
			return original
		}
		switch strings.ToLower(key) {
		case "utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content",
			"utm_id", "utm_source_platform", "utm_creative_format", "utm_marketing_tactic",
			"gclid", "dclid", "fbclid", "msclkid", "mc_cid", "mc_eid", "igshid":
			// Drop only recognized trackers.
		default:
			if !ordinaryQueryKey(key) {
				return original
			}
			kept = append(kept, part)
		}
	}
	if len(kept) == len(parts) {
		return original
	}
	result := base
	if len(kept) > 0 {
		result += "?" + strings.Join(kept, "&")
	}
	if hasFragment {
		result += "#" + fragment
	}
	return result + original[len(candidate):]
}

func ordinaryQueryKey(key string) bool {
	switch strings.ToLower(key) {
	case "q", "query", "page", "lang", "sort":
		return true
	default:
		return false
	}
}
