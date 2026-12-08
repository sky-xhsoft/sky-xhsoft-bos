package meta

import (
	"regexp"
	"strings"
)

var ident = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// ValidIdentifier accepts names that can be quoted by the runtime SQL builder.
func ValidIdentifier(name string) bool { return ident.MatchString(name) }

func Quote(name string) string {
	if !ident.MatchString(name) {
		panic("invalid trusted identifier")
	}
	return `"` + name + `"`
}

func Check(table, key string) error { return Current().Check(table, key) }

func Type(coltype string) string {
	s := strings.ToUpper(coltype)
	if strings.HasPrefix(s, "NUMBER") {
		return "number"
	}
	if strings.HasPrefix(s, "DATE") {
		return "date"
	}
	return "text"
}
