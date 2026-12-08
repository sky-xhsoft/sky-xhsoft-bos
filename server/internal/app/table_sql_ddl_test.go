package app

import (
	"context"
	"strings"
	"testing"
)

func TestTableSQLTypesAndEscaping(t *testing.T) {
	for raw, want := range map[string]string{
		"NUMBER(10)": "bigint", "NUMBER": "bigint", "NUMBER(12,2)": "numeric(12,2)", "NUMBER(30)": "numeric(30,0)",
		"VARCHAR2(80)": "character varying(80)", "CHAR(1)": "character(1)", "DATE": "date", "DATETIME": "timestamp with time zone",
		"CLOB": "text", "DATENUMBER": "bigint", "BLOB": "bytea",
	} {
		got, err := tableSQLType(raw)
		if err != nil || got != want {
			t.Fatal(raw, got, err)
		}
	}
	for _, raw := range []string{"NUMBER(2,3)", "NUMBER(9999)", "VARCHAR2(0)", "text); DROP TABLE sys_table;--"} {
		if _, err := tableSQLType(raw); err == nil {
			t.Fatal("accepted type", raw)
		}
	}
	if got := sqlIdentifier(`a";drop table x;--`); got != `"a"";drop table x;--"` {
		t.Fatal(got)
	}
	d := tableSQLDefinition{Name: `x";drop table y;--`, Columns: []string{sqlIdentifier(`c"`) + " text"}}
	create, drop := d.render()
	if !strings.Contains(create, `"public"."x"";drop table y;--"`) || drop != `DROP TABLE "public"."x"";drop table y;--";` {
		t.Fatal(create, drop)
	}
	for _, raw := range []string{"=today", "$userid"} {
		got, err := tableSQLDefault(raw, "text")
		if got != "" || err != nil {
			t.Fatal(got, err)
		}
	}
	if got, _ := tableSQLDefault("O'Reilly", "text"); got != "'O''Reilly'" {
		t.Fatal(got)
	}
	if got, err := tableSQLDefault("NULL", "text"); err != nil || got != "'NULL'" {
		t.Fatal(got, err)
	}
	if got, err := tableSQLDefault("NULL", "bigint"); err != nil || got != "" {
		t.Fatal(got, err)
	}
	if _, err := tableSQLDefault("0);drop table x;--", "bigint"); err == nil {
		t.Fatal("unsafe numeric default")
	}
}

func TestTableSQLCatalogDetails(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Fixture DDL stays in this rolled-back transaction. The generator only SELECTs.
	_, err = tx.Exec(ctx, `create table "cx3_sql_""catalog" (
 id bigint generated always as identity(start with 7 increment by 2 cache 3),
 "odd""name" varchar(20) not null default 'O''Reilly',qty bigint default 2,
 computed bigint generated always as (qty*2) stored,
 primary key(id),unique nulls not distinct("odd""name"),check(qty>0),
 foreign key(qty) references sys_table(id) on delete set null deferrable initially deferred);
 create unique index "cx3_idx_""quoted" on "cx3_sql_""catalog"(qty) where qty>0`)
	if err != nil {
		t.Fatal(err)
	}
	d, err := databaseTableSQL(ctx, tx, `cx3_sql_"catalog`)
	if err != nil {
		t.Fatal(err)
	}
	create, drop := d.render()
	for _, part := range []string{`CREATE TABLE "public"."cx3_sql_""catalog"`,
		`GENERATED ALWAYS AS IDENTITY (START WITH 7 INCREMENT BY 2 CACHE 3)`,
		`"odd""name" character varying(20) DEFAULT 'O''Reilly'::character varying NOT NULL`,
		`GENERATED ALWAYS AS`, `STORED`, `UNIQUE NULLS NOT DISTINCT`, `CHECK`,
		`ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED`, `CREATE UNIQUE INDEX "cx3_idx_""quoted"`,
	} {
		if !strings.Contains(create, part) {
			t.Fatalf("missing %s\n%s", part, create)
		}
	}
	if drop != `DROP TABLE "public"."cx3_sql_""catalog";` {
		t.Fatal(drop)
	}
	var untouched bool
	err = tx.QueryRow(ctx, `select last_value is null from pg_catalog.pg_sequences where schemaname='public'
 and sequencename=(select c.relname from pg_catalog.pg_class c where c.oid=pg_catalog.pg_get_serial_sequence($1,'id')::regclass)`,
		`"public"."cx3_sql_""catalog"`).Scan(&untouched)
	if err != nil || !untouched {
		t.Fatal("catalog read advanced identity", untouched, err)
	}
}

// R describes the missing work. S reads keys and indexes from the physical
// relation. Saving either preview must preserve both parent and child scopes.
func TestTableSQLGenerateDraftAndDatabase(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	parent := c.create("sys_table", map[string]any{"name": "cx3_sql_generate", "description": "SQL生成测试", "mask": "AMQ", "sys_tablecategory_id": 100})
	c.json("POST", "/data/sys_column?parent_table=sys_table&parent_id="+parent, map[string]any{"dbname": "code", "description": "编号",
		"coltype": "VARCHAR2(20)", "isak": "Y", "show_comments": "N"}, 201, nil)
	path := "/forms/" + parent + "/table-sql"
	var preview formSQLState
	gen := func(source string, code int) {
		c.json("POST", path+"/generate", map[string]string{"source": source}, code, &preview)
	}
	gen("R", 200)
	if !strings.Contains(preview.SQL, `UNIQUE ("code", "sys_client_id")`) {
		t.Fatal(preview)
	}
	c.json("POST", path+"/execute", map[string]string{"sql_create": preview.SQL}, 200, nil)
	t.Cleanup(func() { execSQL(t, c, "drop table cx3_sql_generate") })
	gen("S", 200)
	if preview.CanExecute || !strings.Contains(preview.SQL, `UNIQUE ("code", "sys_client_id")`) || !strings.Contains(preview.SQL, `PRIMARY KEY ("id")`) {
		t.Fatal(preview)
	}
	for _, id := range []int{10010, 10101} {
		var mask string
		if err := c.db.QueryRow(ctx, "select mask from sys_table where id=$1", id).Scan(&mask); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { execSQL(t, c, "update sys_table set mask=$2 where id=$1", id, mask) })
		execSQL(t, c, "update sys_table set mask='Q' where id=$1", id)
		publishMetadata(t, c)
		c.json("GET", path, nil, 200, &preview)
		if preview.CanGenerate || preview.CanInspect {
			t.Fatal("modify denied", id, preview)
		}
		gen("S", 403)
		execSQL(t, c, "update sys_table set mask=$2 where id=$1", id, mask)
	}
}

func TestTableSQLMissingPhysicalTable(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	// The maximum valid length must pass both NAME's published field length and the server rule.
	parent := c.create("sys_table", map[string]any{"name": strings.Repeat("x", 63), "description": "没有物理表", "mask": "Q", "sys_tablecategory_id": 100})
	path := "/forms/" + parent + "/table-sql"
	var s formSQLState
	c.json("POST", path+"/generate", map[string]string{"source": "S"}, 422, nil)
	c.json("GET", path, nil, 200, &s)
	if s.RowID != 0 || s.State != "table_missing" || s.CanInspect {
		t.Fatal(s)
	}
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &s)
	if s.CanInspect || s.State != "ready" || !s.CanExecute {
		t.Fatal(s)
	}
	execSQL(t, c, "update sys_column set defaultvalue='invalid timestamp' where sys_table_id=$1 and dbname='CREATIONDATE'", parent)
	c.json("GET", path, nil, 200, &s)
	if s.State != "stale" || s.Operation != "create_table" {
		t.Fatal(s)
	}
	c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &s)
	c.json("POST", path+"/execute", map[string]string{"sql_create": s.SQL}, 422, nil)
	c.json("GET", path, nil, 200, &s)
	if s.State != "failed" || s.Operation != "create_table" {
		t.Fatal(s)
	}
}

func TestTableSQLIsolationColumnTypes(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	parent := c.create("sys_table", map[string]any{"name": "f3_isolation", "description": "隔离列类型", "mask": "Q", "sys_tablecategory_id": 100})
	path := "/forms/" + parent + "/table-sql"
	for _, operation := range []string{"create_table", "add_columns"} {
		if operation == "add_columns" {
			execSQL(t, c, "create table f3_isolation(id bigint primary key)")
			t.Cleanup(func() { execSQL(t, c, "drop table f3_isolation") })
		}
		var preview formSQLState
		c.json("POST", path+"/generate", map[string]string{"source": "R"}, 200, &preview)
		if preview.Operation != operation || !strings.Contains(preview.SQL, `"sys_client_id" bigint`) || !strings.Contains(preview.SQL, `"sys_org_id" bigint`) {
			t.Fatal(preview)
		}
		for _, bad := range []struct{ key, typ, nullable string }{
			{"SYS_CLIENT_ID", "varchar2(20)", "Y"}, {"SYS_ORG_ID", "number(8)", "Y"}, {"SYS_ORG_ID", "number(10)", "N"},
		} {
			const update = "update sys_column set coltype=$3,nullable=$4 where sys_table_id=$1 and dbname=$2"
			execSQL(t, c, update, parent, bad.key, bad.typ, bad.nullable)
			for _, request := range []struct{ action, key, value string }{{"generate", "source", "R"}, {"execute", "sql_create", preview.SQL}} {
				res := c.send("POST", path+"/"+request.action, map[string]string{request.key: request.value})
				if res.Code != 422 || !strings.Contains(res.Body.String(), "可空的 number(10)："+strings.ToLower(bad.key)) {
					t.Fatalf("%s %s %s: %d %s", operation, request.action, bad.key, res.Code, res.Body)
				}
			}
			execSQL(t, c, update, parent, bad.key, "number(10)", "Y")
		}
	}
}
