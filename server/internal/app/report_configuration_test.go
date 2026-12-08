package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"xh-sky/server/internal/report"
)

func reportFixture(t *testing.T) (*apiTest, string, report.DefinitionView) {
	t.Helper()
	c := newAPITest(t)
	cat := c.create(reportCategory, map[string]any{"name": "BA类别"})
	var queue int64
	if err := c.db.QueryRow(context.Background(), "select id from sys_processqueue where isactive='Y' order by id limit 1").Scan(&queue); err != nil {
		t.Fatal(err)
	}
	id := c.create(reportTemplate, map[string]any{"name": "BA模板", "re_cxtab_category_id": cat, "sys_table_id": 10010, "sys_processqueue_id": queue})
	t.Cleanup(func() {
		for _, table := range []string{"re_cxtab_dimension", "re_cxtab_fact"} {
			_, _ = c.db.Exec(context.Background(), "delete from "+table+" where re_cxtab_id=$1", id)
		}
	})
	var view report.DefinitionView
	c.json("GET", "/e/config/templates/"+id+"/definition", nil, 200, &view)
	return c, id, view
}
func reportValidDefinition(v report.DefinitionView) report.Definition {
	d := report.Definition{Revision: v.Revision, Dimensions: []report.Dimension{}, Facts: []report.Fact{}}
	for _, f := range v.Fields {
		if f.Key == "name" {
			d.Dimensions = append(d.Dimensions, report.Dimension{ColumnLink: "SYS_TABLE.NAME", Description: "名称", Position: "V", HideHTML: "N", Active: "Y"})
		}
		if f.Key == "orderno" {
			d.Facts = append(d.Facts, report.Fact{ColumnID: f.ID, Description: "序号合计", Function: "SUM", ValueName: "TOTAL", Format: "#0", Active: "Y"})
		}
	}
	return d
}
func TestConfigurationAndAtomicDefinition(t *testing.T) {
	c, id, v := reportFixture(t)
	path := "/e/config/templates/" + id + "/definition"
	for _, name := range []string{reportCategory, reportTemplate, "re_cxtab_dimension", "re_cxtab_fact"} {
		c.json("GET", "/data/"+name, nil, 200, nil)
		var m Model
		c.json("GET", "/meta/"+name, nil, 200, &m)
		if m.ID < 170000 || m.ID > 170999 {
			t.Fatal(m.ID)
		}
		for _, f := range m.Fields {
			if f.ID != 0 && (f.ID < 170000 || f.ID > 170999) && (f.ID < 178910 || f.ID > 178980) {
				t.Fatal(f)
			}
		}
		if name == reportTemplate && len(m.Tabs) != 4 {
			t.Fatal("template tabs", m.Tabs)
		}
	}
	d := reportValidDefinition(v)
	if len(d.Dimensions) != 1 || len(d.Facts) != 1 {
		t.Fatal(v.Fields)
	}
	c.json("PUT", path, d, 200, nil)
	c.json("PUT", path, d, 409, nil)
	c.json("GET", path, nil, 200, &v)
	if v.Revision <= d.Revision || v.Dimensions[0].Order != 10 || v.Facts[0].Order != 10 {
		t.Fatal(v)
	}
	oldRevision := v.Revision
	d = reportValidDefinition(v)
	d.Facts[0].UserFact = "(select pg_sleep(10))"
	c.json("PUT", path, d, 422, nil)
	c.json("GET", path, nil, 200, &v)
	if v.Revision != oldRevision || len(v.Facts) != 1 || v.Facts[0].UserFact != "" {
		t.Fatal("invalid save changed definition", v)
	}
	// The original object MASK remains read-only for designer-managed fields.
	var dimID, factID int64
	_ = c.db.QueryRow(context.Background(), "select id from re_cxtab_dimension where re_cxtab_id=$1", id).Scan(&dimID)
	_ = c.db.QueryRow(context.Background(), "select id from re_cxtab_fact where re_cxtab_id=$1", id).Scan(&factID)
	c.json("PATCH", fmt.Sprintf("/data/re_cxtab_dimension/%d", dimID), map[string]any{"columnlink": "SYS_TABLE.MASK"}, 422, nil)
	c.json("PATCH", fmt.Sprintf("/data/re_cxtab_dimension/%d", dimID), map[string]any{"description": "修改维度描述"}, 200, nil)
	c.json("PATCH", fmt.Sprintf("/data/re_cxtab_fact/%d", factID), map[string]any{"function_": ""}, 422, nil)
	c.json("PATCH", fmt.Sprintf("/data/re_cxtab_fact/%d", factID), map[string]any{"description": "修改度量描述", "function_": "AVG"}, 200, nil)
	c.json("PATCH", "/data/"+reportTemplate+"/"+id, map[string]any{"sys_table_id": 14443}, 422, nil)
	c.json("DELETE", "/data/"+reportTemplate+"/"+id, nil, 409, nil)
	c.json("GET", path, nil, 200, &v)
	if v.Revision <= oldRevision || v.Dimensions[0].Description != "修改维度描述" {
		t.Fatal(v)
	}
	// Existing archived fields are readable, and new edits cannot supply legacy SQL or paths.
	c.json("PATCH",
		"/data/"+reportTemplate+"/"+id,
		map[string]any{"pre_procedure": "NO_SUCH_PROGRAM",
			"filter": "select 1",
			"attr2":  "/etc/passwd"},
		422,
		nil)
	if _, err := c.db.Exec(context.Background(), `update re_v_cxtab
 set pre_procedure='NO_SUCH_PROGRAM', filter='select 1', attr2='/etc/passwd' where id=$1`, id); err != nil {
		t.Fatal(err)
	}
	c.json("GET", path, nil, 200, &v)
	if v.RuntimeStatus != "unmigrated" || len(v.Warnings) < 3 {
		t.Fatal(v)
	}
}
func TestCategoryValidationAndOrder(t *testing.T) {
	c, id, v := reportFixture(t)
	root := c.create(reportCategory, map[string]any{"name": "父类别"})
	child := c.create(reportCategory, map[string]any{"name": "子类别", "parent_id": root})
	c.json("PATCH", "/data/"+reportCategory+"/"+root, map[string]any{"parent_id": child}, 422, nil)
	c.json("PATCH", "/data/"+reportCategory+"/"+root, map[string]any{"parent_id": root}, 422, nil)
	c.json("DELETE", "/data/"+reportCategory+"/"+root, nil, 409, nil)
	d := reportValidDefinition(v)
	d.Dimensions[0].Order = 16
	d.Dimensions = append(d.Dimensions, report.Dimension{ColumnLink: "SYS_TABLE.ORDERNO", Position: "P", HideHTML: "N", Active: "Y"})
	c.json("PUT", "/e/config/templates/"+id+"/definition", d, 200, nil)
	c.json("GET", "/e/config/templates/"+id+"/definition", nil, 200, &v)
	if v.Dimensions[1].Order != 30 {
		t.Fatal("Oracle rounded max order", v.Dimensions)
	}
}
func TestDefinitionPermissionScopeAndRollback(t *testing.T) {
	c, id, v := reportFixture(t)
	path := "/e/config/templates/" + id + "/definition"
	d := reportValidDefinition(v)
	c.json("PUT", path, d, 200, nil)
	c.json("GET", path, nil, 200, &v)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	preserveBAAdminGrants(t, c, 170911)
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,170911,0,'{"kind":"true"}')
  on conflict(group_id,sys_directory_id) do update set permission=0`)
	c.json("GET", path, nil, 403, nil)
	c.json("PUT", path, reportValidDefinition(v), 403, nil)
	c.json("GET", "/data/re_cxtab_dimension", nil, 403, nil)
	exec("delete from b_groupperm where group_id=1 and sys_directory_id=170911")
	// An explicit template scope also filters the independently-addressed child list.
	exec(`insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter) values(1,170911,3,'{"kind":"false"}')`)
	c.json("GET", path, nil, 403, nil)
	w := c.send("GET", "/data/re_cxtab_dimension", nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), "SYS_TABLE.NAME") {
		t.Fatal(w.Code, w.Body.String())
	}
	exec("delete from b_groupperm where group_id=1 and sys_directory_id=170911")
	// Failure after deletion/insertion is still atomic (real DB constraint, not only prevalidation).
	exec(`create function ba_test_reject() returns trigger language plpgsql as $$begin
  if new.description='BA_ROLLBACK' then raise exception 'BA test failure'; end if; return new; end$$`)
	exec(`create trigger ba_test_reject before insert on re_cxtab_fact for each row execute function ba_test_reject()`)
	t.Cleanup(func() {
		_, _ = c.db.Exec(context.Background(), "drop trigger if exists ba_test_reject on re_cxtab_fact; drop function if exists ba_test_reject()")
	})
	d = reportValidDefinition(v)
	d.Facts[0].Description = "BA_ROLLBACK"
	response := c.send("PUT", path, d)
	if response.Code < 400 {
		t.Fatal(response.Body.String())
	}
	var after report.DefinitionView
	c.json("GET", path, nil, 200, &after)
	if after.Revision != v.Revision || after.Facts[0].Description != v.Facts[0].Description {
		t.Fatal("partial write", after)
	}
}

func TestDefinitionFieldRevocationAndConcurrentSave(t *testing.T) {
	c, id, v := reportFixture(t)
	path := "/e/config/templates/" + id + "/definition"
	d := reportValidDefinition(v)
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- c.send("PUT", path, d).Code }()
	}
	first, second := <-results, <-results
	if !(first == 200 && second == 409 || first == 409 && second == 200) {
		t.Fatalf("concurrent saves: %d %d", first, second)
	}
	c.json("GET", path, nil, 200, &v)
	if len(v.Dimensions) != 1 || len(v.Facts) != 1 {
		t.Fatal(v)
	}
	var oldProps *string
	ctx := context.Background()
	field := d.Facts[0].ColumnID
	if err := c.db.QueryRow(ctx, "select props from sys_column where id=$1", field).Scan(&oldProps); err != nil {
		t.Fatal(err)
	}
	sourceField, sourceProps := field, oldProps
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_column set props=$2 where id=$1", sourceField, sourceProps) })
	if _, err := c.db.Exec(ctx, `update sys_column set props='{"sgrade":999}' where id=$1`, field); err != nil {
		t.Fatal(err)
	}
	c.json("GET", path, nil, 403, nil)
	c.json("PUT", path, reportValidDefinition(v), 403, nil)
	if _, err := c.db.Exec(ctx, "update sys_column set props=$2 where id=$1", field, oldProps); err != nil {
		t.Fatal(err)
	}
	c.json("GET", path, nil, 200, nil)
	// The configuration field itself is also protected, independently of source-field access.
	// Resolve the actual configuration field ID, without assuming metadata ordering.
	if err := c.db.QueryRow(ctx, "select id,props from sys_column where sys_table_id=170300 and dbname='USERFACT'").Scan(&field, &oldProps); err != nil {
		t.Fatal(err)
	}
	configField, configProps := field, oldProps
	t.Cleanup(func() { _, _ = c.db.Exec(ctx, "update sys_column set props=$2 where id=$1", configField, configProps) })
	if _, err := c.db.Exec(ctx, `update sys_column set props='{"sgrade":999}' where id=$1`, configField); err != nil {
		t.Fatal(err)
	}
	c.json("GET", path, nil, 403, nil)
	c.json("PUT", path, reportValidDefinition(v), 403, nil)
}
