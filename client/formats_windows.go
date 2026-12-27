package main

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf16"
)

const cfUnicodeText = 13

type winClipboardFormat struct {
	id   uintptr
	name string
}

func winClassifyFormats(formats []winClipboardFormat) (rich []uintptr, safe bool) {
	hasText := false
	for _, f := range formats {
		switch f.id {
		case cfUnicodeText:
			hasText = true
		case 1, 7, 16: // CF_TEXT, CF_OEMTEXT, CF_LOCALE
		default:
			if f.id < 0xc000 {
				return nil, false
			}
			switch strings.ToLower(f.name) {
			case "html format", "rich text format":
				rich = append(rich, f.id)
			default:
				// Includes file streams, application-specific mixed content and
				// sensitivity, roaming and clipboard history markers.
				return nil, false
			}
		}
	}
	return rich, hasText
}

// Only accept markup for conventional rich text. Content-bearing tags,
// external references and embedded objects are outside this subset.
var (
	winHTMLTag       = regexp.MustCompile(`(?is)<!--[^>]*-->|<!doctype\s+html\s*>|</?([a-z][a-z0-9]*)(?:\s+[^<>]*)?/?>`)
	winHTMLReference = regexp.MustCompile(`(?i)(\b(?:src|srcset|data|background|srcdoc)\s*=|\burl\s*\(|@import|\\)`)
	winRTFObject     = regexp.MustCompile(`(?i)\\(?:pict|object|obj[a-z]*|bin|field|shp[a-z]*|datafield|filetbl|html[a-z]*)(?:[^a-z]|$)`)
)

func winSafeRich(name, data string) bool {
	switch strings.ToLower(name) {
	case "html format":
		if winHTMLReference.MatchString(html.UnescapeString(data)) {
			return false
		}
		last := 0
		seen := false
		for _, match := range winHTMLTag.FindAllStringSubmatchIndex(data, -1) {
			if strings.Contains(data[last:match[0]], "<") {
				return false
			}
			last = match[1]
			if match[2] < 0 {
				continue
			}
			switch strings.ToLower(data[match[2]:match[3]]) {
			case "html", "head", "meta", "title", "body", "div", "span", "p", "br", "hr",
				"a", "b", "strong", "i", "em", "u", "s", "strike", "del", "ins", "mark",
				"small", "big", "font", "sub", "sup", "code", "pre", "blockquote",
				"ul", "ol", "li", "dl", "dt", "dd", "h1", "h2", "h3", "h4", "h5", "h6":
				seen = true
			default:
				return false
			}
		}
		return seen && !strings.Contains(data[last:], "<")
	case "rich text format":
		return strings.HasPrefix(data, "{\\rtf") && strings.HasSuffix(strings.TrimSpace(data), "}") &&
			!winRTFObject.MatchString(data)
	}
	return false
}

func winSourceBase(source string) string {
	last := strings.LastIndexAny(source, `/\`)
	return source[last+1:]
}

func winSourceExcluded(source string, exclusions []string, appID string) bool {
	base := winSourceBase(source)
	for _, excluded := range exclusions {
		entry := strings.TrimSpace(excluded)
		if appID != "" && strings.EqualFold(entry, winPackagedPrefix+appID) {
			return true
		}
		if strings.EqualFold(entry, base) || strings.EqualFold(strings.ReplaceAll(entry, "/", `\`), source) {
			return true
		}
	}
	return false
}

func winSensitiveSource(source string) bool {
	base := strings.ToLower(winSourceBase(source))
	for _, marker := range []string{"1password", "bitwarden", "keepass", "lastpass", "dashlane", "enpass", "protonpass", "proton pass", "nordpass", "roboform", "passwordsafe", "keeperpassword", "keeper password"} {
		if strings.Contains(base, marker) {
			return true
		}
	}
	return base == "keeper.exe" || base == "credentialuibroker.exe"
}

func winDecodeText(data []byte) (string, bool) {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		unit := uint16(data[i]) | uint16(data[i+1])<<8
		if unit == 0 {
			for j := 0; j < len(units); j++ {
				switch u := units[j]; {
				case 0xd800 <= u && u <= 0xdbff:
					j++
					if j == len(units) || units[j] < 0xdc00 || units[j] > 0xdfff {
						return "", false
					}
				case 0xdc00 <= u && u <= 0xdfff:
					return "", false
				}
			}
			return string(utf16.Decode(units)), true
		}
		units = append(units, unit)
	}
	return "", false
}

func winExclusions(value string) []string {
	var result []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(value, "\n") {
		entry := strings.TrimSpace(line)
		folded := strings.ToLower(entry)
		if entry != "" && !seen[folded] {
			seen[folded] = true
			result = append(result, entry)
		}
	}
	return result
}
