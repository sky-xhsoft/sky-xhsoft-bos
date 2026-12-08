package meta

import "testing"

func TestPublishedWhitelist(t *testing.T) {
	useRegistry(t, buildRegistry(1, SourceRuntime,
		[]registryTable{{id: 1, name: "SYS_TABLE"}, {id: 2, name: "SYS_COLUMN"}, {id: 3, name: "XHSKY_USER"}},
		[]registryColumn{{1, "ID"}, {1, "NAME"}, {2, "ID"}, {2, "DBNAME"}, {3, "ID"}, {3, "PASSWORD_HASH"}}))
	for _, pair := range [][2]string{{"sys_table", "name"}, {"sys_column", "dbname"}} {
		if Check(pair[0], pair[1]) != nil {
			t.Fatal(pair)
		}
	}
	for _, pair := range [][2]string{{"xhsky_user", "password_hash"}, {"sys_table", "name;drop"}, {"sys_table", "xhsky_layouts"}, {"SYS_TABLE", "name"}} {
		if Check(pair[0], pair[1]) == nil {
			t.Fatal("unpublished identifier accepted", pair)
		}
	}
}
