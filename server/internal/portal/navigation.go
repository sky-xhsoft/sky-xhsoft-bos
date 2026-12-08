package portal

import (
	"net/url"
	"path"
	"strings"
)

// MDISP is a string, not an inferred boolean. The old R0 marker is provenance only.
func ModuleCaption(name, display string) string {
	display = strings.TrimSpace(display)
	if display == "" || display == "R0框架映射" {
		return name
	}
	return display
}
func ModuleIcon(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || strings.Contains(u.Path, "\\") || !strings.HasPrefix(path.Clean(u.Path), "/assets/") {
		return ""
	}
	return raw
}
