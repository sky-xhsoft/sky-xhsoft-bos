package imageurl

import (
	"net/url"
	"strings"
	"unicode"
)

// Safe permits HTTP(S) images and root-relative paths, never protocol-relative URLs.
func Safe(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "\\") || strings.ContainsFunc(raw, unicode.IsControl) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return raw
	}
	if (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && strings.Contains(raw, "://") {
		return raw
	}
	return ""
}
