package published_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
)

func TestUIBindingHistoricalReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	s, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(s, "sys_form_ui_binding")
	delete(s, "sys_command_binding")
	// An old version had different source-field IDs and locally edited labels.
	for _, c := range s["sys_column"] {
		if c["name"] == "SYS_DW_TOOLS.SYS_DW_LINK" {
			c["id"] = 1980711
		}
	}
	// Before F5-08 (1045) the portal host form still carried its standalone page URL.
	for _, f := range s["sys_table"] {
		if strings.EqualFold(f["name"].(string), "sys_portal") {
			f["url"] = "page:portal"
		}
	}
	for _, d := range s["sys_directory"] {
		if d["name"] == "WIKI" {
			d["description"] = "旧版自定义"
			d["isactive"] = "N"
		}
	}
	s["sys_directory"] = append(s["sys_directory"], map[string]any{"id": 1980712, "name": "old-page", "url": "page:portal", "isactive": "Y", "sys_tablecategory_id": 100})
	if err = published.Install(ctx, tx, s); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = tx.QueryRow(ctx, `select (select props->>'link_id'='1980711' from xhsky_meta_runtime.sys_form_ui_binding where component_key='download-tools')
 and (select directory_id=1600 and label='旧版自定义' and isactive='N' from xhsky_meta_runtime.sys_command_binding where command_key='WIKI')
 and (select url='table:sys_portal' from xhsky_meta_runtime.sys_directory where id=1980712)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	data, err := os.ReadFile("../meta/presentation.json")
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]map[string]any
	if err = json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `select lower(t.name),b.slot,case when component_key='text' then b.props->>'text' else component_key end,b.priority
 from xhsky_meta_runtime.sys_form_ui_binding b join xhsky_meta_runtime.sys_table t on t.id=b.sys_table_id where b.slot<>'page'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, slot, v string
		var rank int
		if err = rows.Scan(&name, &slot, &v, &rank); err != nil {
			t.Fatal(err)
		}
		if rank != 100 || old[name][slot] != v {
			t.Fatalf("%s %s %s %d", name, slot, v, rank)
		}
		delete(old[name], slot)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	delete(old["sys_notice2"], "lock-status")
	for k, v := range old {
		if len(v) > 0 {
			t.Errorf("missing bindings %s: %v", k, v)
		}
	}
}

func TestUIBindingRejectsInvalidPublication(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	for _, tc := range []struct{ sql, reason string }{
		{"update sys_form_ui_binding set component_key='eval' where slot='list-after'", "未知组件"},
		{"update sys_form_ui_binding set props=props||'{\"url\":\"https://outside.invalid\"}' where slot='list-after'", "组件参数"},
		{"update sys_form_ui_binding set props=jsonb_set(props,'{title_id}','119') where slot='list-after'", "工具字段"},
		{"update sys_form_ui_binding set props='{\"relation_id\":99}' where slot='one-to-one'", "一对一关系"},
		{"update sys_directory set url='page:portal?style=x' where id=1175", "页面参数名无效"},
		{"update sys_command_binding set command_key='WEBSQL' where command_key='WIKI'", "未注册"},
	} {
		nested, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = nested.Exec(ctx, tc.sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, nested, nil, "f502"); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("expected %s: %v", tc.reason, err)
		}
		if err = nested.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUIBindingVersionRestore(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	previous, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `update sys_form_ui_binding set props='{"text":"修订说明"}' where component_key='text' and sys_table_id=150004;
 update sys_command_binding set isactive='N' where command_key='WIKI'`); err != nil {
		t.Fatal(err)
	}
	if _, err = published.Publish(ctx, tx, nil, "f502"); err != nil {
		t.Fatal(err)
	}
	check := func(changed bool) {
		t.Helper()
		var yes bool
		err = tx.QueryRow(ctx, `select ((select props->>'text' from xhsky_meta_runtime.sys_form_ui_binding where slot='notice' and sys_table_id=150004)='修订说明')=$1
   and ((select isactive='N' from xhsky_meta_runtime.sys_command_binding where command_key='WIKI')=$1)
   and (select isactive='N' from public.sys_command_binding where command_key='WIKI')`, changed).Scan(&yes)
		if err != nil || !yes {
			t.Fatal("incorrect draft or published revision", changed, err)
		}
	}
	check(true)
	if err = published.Install(ctx, tx, previous); err != nil {
		t.Fatal(err)
	}
	check(false)
}
