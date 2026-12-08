package meta

import (
	"encoding/json"
	"strings"
)

const (
	MenuFavoriteSource = "favorites.menu"
	LinkFavoriteSource = "favorites.link"
)

func FavoriteSource(form string) string {
	switch strings.ToLower(form) {
	case "mu_favorite":
		return MenuFavoriteSource
	case "u_favorite":
		return LinkFavoriteSource
	default:
		return ""
	}
}

// FavoriteFields describes the fixed service projection. Presentation and
// editable defaults come from sys_column. Only the listed inputs are writable.
func FavoriteFields(source string) (types map[string]string, create, update string) {
	types = map[string]string{
		"id": "number", "name": "text", "order": "number", "link": "text",
		"active": "boolean", "type": "text", "version": "number", "ownerid": "number",
		"modifierid": "number", "creationdate": "date", "modifieddate": "date", "search": "text",
	}
	if source == MenuFavoriteSource {
		types["table"] = "text"
		types["public"] = "boolean"
		return types, "table name order active", "name order active"
	}
	types["target"], types["public"] = "text", "boolean"
	return types, "name order link target public active", "name order link target public active"
}

func FavoriteFieldType(coltype string) string {
	if strings.EqualFold(coltype, "BOOLEAN") {
		return "boolean"
	}
	return Type(coltype)
}

// ValidSourceProps admits only the declared protocol for a registered source.
func ValidSourceProps(key string, raw []byte) bool {
	if key == "" {
		return len(raw) == 0 || string(raw) == "null"
	}
	var props map[string]json.RawMessage
	return (key == MenuFavoriteSource || key == LinkFavoriteSource) &&
		json.Unmarshal(raw, &props) == nil && len(props) == 1 && string(props["version"]) == "1"
}
