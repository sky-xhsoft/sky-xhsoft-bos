package app

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestColumnNamesSaveAndReferences(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	table := c.create("sys_table", map[string]any{
		"name": "cx7_first", "description": "CX7首表", "mask": "Q", "sys_tablecategory_id": 100,
	})
	fixturePhysicalForm(t, c.db, "cx7_first", "first", "second")
	column := c.create("sys_column", map[string]any{
		"sys_table_id": table, "dbname": "FIRST", "description": "CX7字段", "coltype": "VARCHAR2(80)",
		"mask": "1111111111", "show_comments": "N",
	})
	assertName := func(want string) {
		t.Helper()
		var row map[string]any
		c.json("GET", "/data/sys_column/"+column, nil, 200, &row)
		if row["name"] != want {
			t.Fatalf("name = %v, want %s", row["name"], want)
		}
	}
	assertName("CX7_FIRST.FIRST")
	c.json("PATCH", "/data/sys_column/"+column, map[string]any{"name": "FORGED"}, 422, nil)
	assertName("CX7_FIRST.FIRST")
	c.json("PATCH", "/data/sys_column/"+column, map[string]any{"dbname": "SECOND"}, 200, nil)
	assertName("CX7_FIRST.SECOND")
	c.json("PATCH", "/data/sys_column/"+column, map[string]any{"sys_table_id": 10010}, 422, nil)
	// The legacy parent field is readonly on modify. Exercise a controlled metadata
	// permission grant without changing the shipped MASK, then restore it below.
	var parentMask, parentModifiable string
	if err := c.db.QueryRow(ctx, `select mask,modifiable from sys_column
 where sys_table_id=10003 and dbname='SYS_TABLE_ID'`).Scan(&parentMask, &parentModifiable); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		execSQL(t, c, `update sys_column set mask=$1,modifiable=$2
 where sys_table_id=10003 and dbname='SYS_TABLE_ID'`, parentMask, parentModifiable)
	})
	execSQL(t, c, `update sys_column set mask='1111111111',modifiable='Y'
 where sys_table_id=10003 and dbname='SYS_TABLE_ID'`)
	other := c.create("sys_table", map[string]any{
		"name": "cx7_second", "description": "CX7次表", "mask": "Q", "sys_tablecategory_id": 100,
	})
	c.manualPublication = true
	c.json("PATCH", "/data/sys_column/"+column, map[string]any{"sys_table_id": other}, 200, nil)
	assertName("CX7_SECOND.SECOND")
	// Rename the unpublished draft before creating its physical table.
	c.json("PATCH", "/data/sys_table/"+other, map[string]any{"name": "cx7_renamed"}, 422, nil)
	execSQL(t, c, "update sys_table set name='cx7_renamed' where id=$1", other)
	assertName("CX7_RENAMED.SECOND")
	var wrong int
	if err := c.db.QueryRow(ctx, `select count(*) from sys_column c join sys_table t on t.id=c.sys_table_id
 where c.sys_table_id=$1 and c.name is distinct from upper(t.name||'.'||c.dbname)`, other).Scan(&wrong); err != nil || wrong != 0 {
		t.Fatal("table rename must include system fields", wrong, err)
	}
	fixturePhysicalForm(t, c.db, "cx7_renamed", "second")
	publishMetadata(t, c)
	var refs []Ref
	c.json("GET", "/references/10003?q=CX7_RENAMED.SECOND", nil, 200, &refs)
	if len(refs) != 1 || str(refs[0].ID) != column || refs[0].AK != "CX7_RENAMED.SECOND" || refs[0].Label != "CX7字段" {
		t.Fatal("field AK/DK", refs)
	}
	query := url.QueryEscape(`{"sys_table_id":` + other + `}`)
	refs = nil
	c.json("GET", "/references/18033?source_table=sys_columnsgrade&source_field=sys_column_id&record="+
		query+"&q=CX7_RENAMED.SECOND", nil, 200, &refs)
	if len(refs) != 1 || str(refs[0].ID) != column {
		t.Fatal("filtered field picker", refs)
	}
	var gradeColumnName, gradeColumnDescription string
	var gradeColumnID int64
	var oldProps *string
	if err := c.db.QueryRow(ctx, `select c.id,c.name,c.description,c.props from sys_column c join sys_table t on t.id=c.sys_table_id
 where c.sys_table_id=10010 and c.isactive='Y' and c.id not in(t.pk_column_id,t.ak_column_id,t.dk_column_id)
 and not exists(select 1 from sys_columnsgrade g where g.sys_column_id=c.id) order by c.id limit 1`).
		Scan(&gradeColumnID, &gradeColumnName, &gradeColumnDescription, &oldProps); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set props=$1 where id=$2", oldProps, gradeColumnID) })
	grade := c.create("sys_columnsgrade", map[string]any{
		"sys_table_id": 10010, "sys_column_id": map[string]any{"ak": gradeColumnName}, "sgrade": 1,
	})
	var row map[string]any
	c.json("GET", "/data/sys_columnsgrade/"+grade, nil, 200, &row)
	if row["sys_column_id_label"] != gradeColumnDescription || row["sys_column_id_ak"] != gradeColumnName {
		t.Fatal("saved reference display", row)
	}
	var list struct{ Rows []map[string]any }
	c.json("GET", "/data/sys_column?filter="+url.QueryEscape(`{"name":"CX7_RENAMED.SECOND"}`), nil, 200, &list)
	if len(list.Rows) != 1 || list.Rows[0]["name"] != "CX7_RENAMED.SECOND" {
		t.Fatal("field list search", list)
	}

	// Even a matching physical rename cannot change the published name through a reload.
	execSQL(t, c, "alter table cx7_renamed rename to cx7_after_publish")
	t.Cleanup(func() { execSQL(t, c, "alter table cx7_after_publish rename to cx7_renamed") })
	execSQL(t, c, "update sys_table set name='cx7_after_publish' where id=$1", other)
	result := c.send("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true})
	if result.Code != 422 || !strings.Contains(result.Body.String(), "变更物理表名需要迁移") {
		t.Fatalf("reload after rename: %d %s", result.Code, result.Body)
	}
	var live string
	if err := c.db.QueryRow(ctx, "select lower(name) from xhsky_meta_runtime.sys_table where id=$1", other).Scan(&live); err != nil || live != "cx7_renamed" {
		t.Fatalf("published table name %q: %v", live, err)
	}
}

func TestColumnNamesDirectWrites(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	table := c.create("sys_table", map[string]any{
		"name": "cx7_rollback", "description": "CX7回滚", "mask": "Q", "sys_tablecategory_id": 100,
	})
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var before, after string
	snapshot := `select md5(string_agg(id::text||':'||name||':'||ctid::text,',' order by id)) from sys_column`
	if err = tx.QueryRow(ctx, snapshot).Scan(&before); err != nil {
		t.Fatal(err)
	}
	exec("update sys_table set name=name where id=$1", table)
	if err = tx.QueryRow(ctx, snapshot).Scan(&after); err != nil || before != after {
		t.Fatal("unchanged table name rewrote columns", err)
	}
	for i, dbname := range []string{"NAME", "CONTACT_ID;MOBILE", "T.ID+1", "${TABLE}.ID+2", "lowercase"} {
		want := []string{"SYS_COLUMN.NAME", "SYS_COLUMN.CONTACT_ID;MOBILE", "SYS_COLUMN.T.ID+1",
			"SYS_COLUMN.SYS_COLUMN.ID+2", "SYS_COLUMN.LOWERCASE"}[i]
		var id int64
		var got string
		err = tx.QueryRow(ctx, `insert into sys_column(sys_table_id,dbname,name,description,coltype,mask,displaytype)
 values(10003,$1,'FORGED','CX7直接发布','VARCHAR2(80)','1010001000','hr') returning id,name`, dbname).Scan(&id, &got)
		if err != nil || got != want {
			t.Fatal("direct seed/publication naming", dbname, got, err)
		}
		exec("update sys_column set name='OVERRIDE' where id=$1", id)
		if err = tx.QueryRow(ctx, "select name from sys_column where id=$1", id).Scan(&got); err != nil || got != want {
			t.Fatal("NAME is derived even on direct writes", got, err)
		}
	}
	exec("update sys_table set name='cx7_transaction' where id=$1", table)
	if err = tx.QueryRow(ctx, "select name from sys_column where sys_table_id=$1 and dbname='ID'", table).
		Scan(&after); err != nil || after != "CX7_TRANSACTION.ID" {
		t.Fatal("rename in same transaction", after, err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err = c.db.QueryRow(ctx, "select name from sys_column where sys_table_id=$1 and dbname='ID'", table).
		Scan(&after); err != nil || after != "CX7_ROLLBACK.ID" {
		t.Fatal("rename and field names must roll back together", after, err)
	}
}
