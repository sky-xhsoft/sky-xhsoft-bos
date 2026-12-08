package meta

import (
	"embed"
	"encoding/json"
)

// Pre-1037 declarations are retained only as a migration test fixture.
//
//go:embed presentation.json
var presentationFiles embed.FS

var presentation = func() map[string]map[string]any {
	data, err := presentationFiles.ReadFile("presentation.json")
	if err != nil {
		panic(err)
	}
	var result map[string]map[string]any
	if err := json.Unmarshal(data, &result); err != nil {
		panic(err)
	}
	return result
}()

func Presentation(table string) map[string]any {
	result := map[string]any{}
	for key, value := range presentation[table] {
		result[key] = value
	}
	return result
}
