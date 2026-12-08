package testutil

import "regexp"

var historicalName = regexp.MustCompile(`\b(BOS_|bos_|bos\.)`)

// CurrentSchemaSQL rewrites historical migration text (before 1051) to the
// current XH-SKY names, as migration 1051 does: BOS_ → XHSKY_, bos_ → xhsky_
// and bos. → xhsky. at word boundaries.
func CurrentSchemaSQL(sql string) string {
	return historicalName.ReplaceAllStringFunc(sql, func(s string) string {
		switch s {
		case "BOS_":
			return "XHSKY_"
		case "bos_":
			return "xhsky_"
		}
		return "xhsky."
	})
}
