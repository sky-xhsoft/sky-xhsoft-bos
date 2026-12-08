package app

import (
	"context"
	"net/url"
	"testing"
)

// F uses the existing SYS_DW_TOOLS identity and generic endpoint. These regressions
// verify the panel's actual read path, including policy changes between refreshes.
func TestToolsUseCurrentRowFieldAndDirectoryPermissions(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	id := c.create("sys_dw_tools", map[string]any{
		"name": "F030-boundary", "sys_dw_link": "/assets/f030.zip", "sys_dw_img": "/assets/f-download.svg",
	})
	disabled := c.create("sys_dw_tools", map[string]any{"name": "F030-disabled", "sys_dw_link": "/assets/disabled.zip"})
	c.json("PATCH", "/data/sys_dw_tools/"+disabled, map[string]any{"isactive": "N"}, 200, nil)
	path := "/data/sys_dw_tools?sort=id&direction=asc&filter=" + url.QueryEscape(`{"name":"F030-","isactive":"Y"}`)
	var result struct {
		Rows  []map[string]any `json:"rows"`
		Total int              `json:"total"`
	}
	c.json("GET", path, nil, 200, &result)
	if result.Total != 1 || len(result.Rows) != 1 || str(result.Rows[0]["id"]) != id || result.Rows[0]["sys_dw_img"] != "/assets/f-download.svg" {
		t.Fatalf("active list projection: %+v", result)
	}
	anonymous := *c
	anonymous.cookie = nil
	anonymous.json("GET", path, nil, 401, nil)
	noCSRF := *c
	noCSRF.csrf = ""
	noCSRF.json("PATCH", "/data/sys_dw_tools/"+id, map[string]any{"name": "forged"}, 403, nil)

	var dir, permission int64
	var originalScope []byte
	if err := c.db.QueryRow(ctx, `select t.sys_directory_id,g.permission,g.sqlfilter from sys_table t
 join b_groupperm g on g.sys_directory_id=t.sys_directory_id and g.group_id=1 where lower(t.name)='sys_dw_tools'`).
		Scan(&dir, &permission, &originalScope); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, "update b_groupperm set permission=$1,sqlfilter=$2 where group_id=1 and sys_directory_id=$3", permission, originalScope, dir)
	})
	execSQL(t, c, "update b_groupperm set permission=1 where group_id=1 and sys_directory_id=$1", dir)
	c.json("GET", path, nil, 200, &result)
	c.json("PATCH", "/data/sys_dw_tools/"+id, map[string]any{"name": "read-only"}, 403, nil)
	execSQL(t, c, `update b_groupperm set sqlfilter='{"kind":"false"}' where group_id=1 and sys_directory_id=$1`, dir)
	c.json("GET", path, nil, 200, &result)
	if result.Total != 0 || len(result.Rows) != 0 {
		t.Fatal("row scope leaked links", result)
	}
	execSQL(t, c, "update b_groupperm set permission=0 where group_id=1 and sys_directory_id=$1", dir)
	c.json("GET", path, nil, 403, nil)
	execSQL(t, c, "update b_groupperm set permission=$1,sqlfilter=$2 where group_id=1 and sys_directory_id=$3", permission, originalScope, dir)

	var masks []struct {
		id   int64
		mask string
	}
	rows, err := c.db.Query(ctx, `select c.id,c.mask from sys_column c join sys_table t on t.id=c.sys_table_id
 where lower(t.name)='sys_dw_tools' and c.dbname in ('SYS_DW_LINK','SYS_DW_IMG')`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var mask string
		if err = rows.Scan(&id, &mask); err != nil {
			t.Fatal(err)
		}
		masks = append(masks, struct {
			id   int64
			mask string
		}{id, mask})
	}
	rows.Close()
	if err = rows.Err(); err != nil || len(masks) != 2 {
		t.Fatal("missing tool fields", err)
	}
	t.Cleanup(func() {
		for _, field := range masks {
			execSQL(t, c, "update sys_column set mask=$1 where id=$2", field.mask, field.id)
		}
	})
	for _, field := range masks {
		execSQL(t, c, "update sys_column set mask='0000000000' where id=$1", field.id)
	}
	c.json("GET", path, nil, 200, &result)
	if result.Total != 1 || result.Rows[0]["sys_dw_link"] != nil || result.Rows[0]["sys_dw_img"] != nil {
		t.Fatal("field projection leaked tool link or icon", result)
	}
}
