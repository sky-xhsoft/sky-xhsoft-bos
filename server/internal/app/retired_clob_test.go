package app

import (
	"context"
	"testing"

	"xh-sky/server/internal/store"
)

func TestClobRetirement(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"/f/clobs", "/f/clobs/sources", "/f/clobs/binding", "/f/clobs/1", "/f/clobs/1/download", "/data/u_clob"} {
		c.json("GET", path, nil, 404, nil)
	}
	c.json("POST", "/f/clobs/binding", map[string]any{}, 404, nil)
	var entries []map[string]any
	c.json("GET", "/menu", nil, 200, &entries)
	for _, entry := range entries {
		if entry["table"] == "f_clobs" {
			t.Fatal("retired menu", entry)
		}
	}
	for _, sql := range []string{
		`select count(*) from sys_directory where id=160001`,
		`select count(*) from b_groupperm where sys_directory_id=160001`,
		`select count(*) from xhsky_meta_runtime.sys_directory where id=160001`,
		`select count(*) from pg_class where relnamespace='public'::regnamespace and relname in('u_clob','u_clob_id_seq')`,
	} {
		var n int
		if err := c.db.QueryRow(ctx, sql).Scan(&n); err != nil || n != 0 {
			t.Fatal(sql, n, err)
		}
	}
	c.json("GET", "/f/certificate", nil, 200, nil)
	c.json("GET", "/data/sys_dw_tools", nil, 200, nil)
	c.json("GET", "/meta/crm_account", nil, 200, nil)
}
