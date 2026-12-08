package security

import "testing"

func TestDirectoryPath_MultiHopAmbiguityCycleMissing(t *testing.T) {
	graph := map[string][]DirectoryEdge{
		"sys_subsystem":     {{Table: "sys_tablecategory", Key: "sys_subsystem_id"}},
		"sys_tablecategory": {{Table: "sys_table", Key: "sys_tablecategory_id"}},
	}
	fields := map[string]map[string]bool{
		"sys_subsystem": {"id": true}, "sys_tablecategory": {"id": true, "sys_subsystem_id": true},
		"sys_table": {"id": true, "sys_tablecategory_id": true},
	}
	hasField := func(table, key string) bool { return fields[table][key] }
	path, err := ResolveDirectoryPathWithFields(hasField, graph, "sys_subsystem", "sys_table")
	if err != nil || len(path) != 2 {
		t.Fatal(path, err)
	}
	if _, err = ResolveDirectoryPathWithFields(hasField, graph, "sys_subsystem", "sys_users"); err == nil {
		t.Fatal("missing mapping accepted")
	}
	graph["sys_subsystem"] = append(graph["sys_subsystem"], graph["sys_subsystem"][0])
	if _, err = ResolveDirectoryPathWithFields(hasField, graph, "sys_subsystem", "sys_table"); err == nil {
		t.Fatal("ambiguous mapping accepted")
	}
	graph["sys_subsystem"] = graph["sys_subsystem"][:1]
	graph["sys_tablecategory"] = []DirectoryEdge{{Table: "sys_subsystem", Key: "id"}}
	if _, err = ResolveDirectoryPathWithFields(hasField, graph, "sys_subsystem", "sys_table"); err == nil {
		t.Fatal("cycle accepted")
	}
}
