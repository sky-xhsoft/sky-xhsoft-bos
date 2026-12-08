package app

import (
	"context"
	"fmt"
	"testing"
)

// PROPS fast_save / fast_save_dv、reflable、embed_obj_hide（字段选项值 → 字段选项组）。
func TestReferenceProps(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := c.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	stamp := c.csrf[:6]
	t.Cleanup(func() {
		_, _ = c.db.Exec(ctx, "update sys_table set props=null where name='SYS_LIMITVALUE_GROUP'")
		_, _ = c.db.Exec(ctx, `update sys_column set props=null where sys_table_id=(select id from sys_table where name='SYS_LIMITVALUE')
 and dbname in ('SYS_LIMITVALUE_GROUP_ID','DESCRIPTION')`)
		_, _ = c.db.Exec(ctx, "delete from sys_limitvalue where value like 'R6P%'")
		_, _ = c.db.Exec(ctx, "delete from sys_limitvalue_group where name like 'R6快存%'")
	})
	exec(`update sys_table set props='{"fast_save":true,"embed_obj_hide":true}' where name='SYS_LIMITVALUE_GROUP'`)
	exec(`update sys_column set props='{"fast_save_dv":{"comments":"R6自动建"}}' where dbname='SYS_LIMITVALUE_GROUP_ID'
 and sys_table_id=(select id from sys_table where name='SYS_LIMITVALUE')`)
	// Typing a group name that does not exist creates the group (fast_save) with the defaults.
	name := "R6快存" + stamp
	c.json("POST", "/data/sys_limitvalue", map[string]any{"sys_limitvalue_group_id": map[string]any{"ak": name},
		"value": "R6P1", "description": "快存", "orderno": 1}, 201, nil)
	var group int64
	var comments *string
	if err := c.db.QueryRow(ctx, "select id,comments from sys_limitvalue_group where name=$1", name).Scan(&group, &comments); err != nil {
		t.Fatal("fast_save did not create the group", err)
	}
	if comments == nil || *comments != "R6自动建" {
		t.Fatal("fast_save_dv not applied", comments)
	}
	// reflable: the column title is the AK of another record; embed_obj_hide flags the reference.
	exec(fmt.Sprintf(`update sys_column set props='{"reflable":{"ref_id":%d,"tabid":%d}}' where dbname='DESCRIPTION'
 and sys_table_id=(select id from sys_table where name='SYS_LIMITVALUE')`, group, 10005))
	var model struct {
		Layouts []Layout `json:"layouts"`
		Fields  []struct {
			Key       string `json:"key"`
			Label     string `json:"label"`
			EmbedHide bool   `json:"embed_hide"`
		} `json:"fields"`
	}
	c.json("GET", "/meta/sys_limitvalue", nil, 200, &model)
	checked := 0
	for _, f := range model.Fields {
		switch f.Key {
		case "description":
			checked++
			if f.Label != name {
				t.Fatalf("reflable label %q", f.Label)
			}
		case "sys_limitvalue_group_id":
			checked++
			if !f.EmbedHide {
				t.Fatal("embed_obj_hide not applied")
			}
		}
	}
	layoutLabels := 0
	for _, layout := range model.Layouts {
		for _, items := range [][]Selection{layout.Selections, layout.Conditions} {
			for _, s := range items {
				if s.Key == "description" {
					layoutLabels++
					if s.D != name {
						t.Fatalf("layout %d reflable mismatch: %+v", layout.ID, s)
					}
				}
			}
		}
	}
	if layoutLabels < 3 {
		t.Fatalf("missing stored/generated condition/selection coverage: %d", layoutLabels)
	}
	if checked != 2 {
		t.Fatal("fields missing", model.Fields)
	}
}

func TestPersonalViewRefLabels(t *testing.T) {
	c := newAPITest(t)
	field := c.crmItem("crm_contact.job_title")
	var previous *string
	if err := c.db.QueryRow(t.Context(), "select props from sys_column where id=$1", field).Scan(&previous); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { execSQL(t, c, "update sys_column set props=$1 where id=$2", previous, field) })
	execSQL(t, c, `update sys_column set props='{"reflable":{"ref_id":974050,"tabid":10005}}' where id=$1`, field)
	selection := Selection{C: "CRM_CONTACT.JOB_TITLE", D: "旧职务", Key: "job_title"}
	custom := Selection{C: "CRM_CONTACT.NAME", D: "自定义姓名", Key: "name"}
	view := Layout{Name: "CX2标签" + c.csrf[:6], Conditions: []Selection{selection}, Selections: []Selection{selection, custom}}
	var created struct {
		ID int64 `json:"id"`
	}
	c.json("POST", "/views/crm_contact", map[string]any{"view": view}, 200, &created)
	t.Cleanup(func() { _, _ = c.db.Exec(context.Background(), "delete from xhsky_user_view where -id=$1", created.ID) })
	var model Model
	c.json("GET", "/meta/crm_contact", nil, 200, &model)
	found := false
	for _, layout := range model.Layouts {
		if layout.ID != created.ID {
			continue
		}
		found = true
		if layout.Selections[0].D != "Q4_FIELD_PRIORITY" || layout.Conditions[0].D != "Q4_FIELD_PRIORITY" || layout.Selections[1].D != "自定义姓名" {
			t.Fatalf("personal labels: %+v", layout)
		}
		layout.Name += "已更新"
		c.json("POST", "/views/crm_contact", map[string]any{"mode": "update", "view": layout, "expected": layout.Revision}, 200, nil)
	}
	if !found {
		t.Fatal("missing personal view")
	}
}
