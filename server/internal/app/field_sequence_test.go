package app

import (
	"context"
	"testing"

	"xh-sky/server/internal/published"
)

// R4 C2: a sheetNo field left empty on create takes the next number of its SYS_SEQUENCE.
// The page cannot send one. Publication rejects an unmigrated legacy format.
func TestSheetNumberOnCreate(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var obtain, sequence string
	if err := c.db.QueryRow(ctx, `select coalesce(obtainmanner,''),coalesce(sequencename,'') from sys_column
 where sys_table_id=(select id from sys_table where name='SYS_DW_TOOLS') and dbname='SYS_DW_IMG'`).Scan(&obtain, &sequence); err != nil {
		t.Fatal(err)
	}
	exec(`insert into sys_sequence(name,description,vformat,incrementno,startno,currentnext,cycletype,isactive)
 values('R4_SEQ','R4','R4-{next:4}',1,1,0,'N','Y')`)
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, `update sys_column set obtainmanner=$1, sequencename=nullif($2,'')
 where sys_table_id=(select id from sys_table where name='SYS_DW_TOOLS') and dbname='SYS_DW_IMG'`, obtain, sequence)
		_, _ = c.db.Exec(ctx, "delete from sys_dw_tools where name like 'R4号%'")
		_, _ = c.db.Exec(ctx, "delete from b_sequence_request where sequence_id in (select id from sys_sequence where name like 'R4_%')")
		_, _ = c.db.Exec(ctx, "delete from sys_sequence where name in ('R4_SEQ','R4_OLD')")
	})
	exec(`update sys_column set obtainmanner='sheetNo', sequencename='R4_SEQ'
 where sys_table_id=(select id from sys_table where name='SYS_DW_TOOLS') and dbname='SYS_DW_IMG'`)
	number := func(name string, body map[string]any) string {
		t.Helper()
		body["name"], body["sys_dw_link"] = name, "https://example.com/r4"
		var out map[string]any
		c.json("POST", "/data/sys_dw_tools", body, 201, &out)
		var v string
		_ = c.db.QueryRow(ctx, "select coalesce(sys_dw_img,'') from sys_dw_tools where id=$1", out["id"]).Scan(&v)
		return v
	}
	if v := number("R4号1", map[string]any{}); v != "R4-0001" {
		t.Fatalf("first number %q", v)
	}
	if v := number("R4号2", map[string]any{}); v != "R4-0002" {
		t.Fatalf("second number %q", v)
	}
	// Unlike the original (which kept a number sent by the page), the field is server-filled.
	c.json("POST", "/data/sys_dw_tools", map[string]any{"name": "R4号3", "sys_dw_link": "x", "sys_dw_img": "手工号"}, 422, nil)

	c.manualPublication = true
	var legacyID int64
	if err := c.db.QueryRow(ctx, `insert into sys_sequence(name,description,vformat,incrementno,startno,currentnext,cycletype,isactive)
 values('R4_OLD','R4','$obj.nextval(4)',1,1,0,'N','Y') returning id`).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	exec(`update sys_column set sequencename='R4_OLD'
 where sys_table_id=(select id from sys_table where name='SYS_DW_TOOLS') and dbname='SYS_DW_IMG'`)
	var rejected struct {
		Errors []published.Issue `json:"errors"`
	}
	c.json("POST", "/b/commands/RELOAD_SCHEMA", map[string]bool{"confirmed": true}, 422, &rejected)
	if len(rejected.Errors) != 1 || rejected.Errors[0].RecordTable != "sys_sequence" || rejected.Errors[0].RecordID != legacyID ||
		rejected.Errors[0].Field != "vformat" || rejected.Errors[0].Reason != "序号格式含未知占位符或不支持的表达式" {
		t.Fatalf("expected a format error for the legacy sequence: %+v", rejected.Errors)
	}
	if v := number("R4号4", map[string]any{}); v != "R4-0003" {
		t.Fatalf("number after rejected publication %q", v)
	}
}
