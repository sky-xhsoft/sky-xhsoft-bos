package published_test

import (
	"strings"
	"testing"
	"xh-sky/server/internal/published"
)

func TestProtectedRolePublication(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	cases := []struct{ name, sql, reason string }{
		{"wrong program", "update sys_table set has_trig_am='Y',trig_am='AD_COLUMN_AM' where lower(name)='sys_dw_tools'", "平台回调与系统角色或事件不匹配"},
		{"missing", "delete from sys_form_role where sys_table_id=10054", "必需的系统能力"},
		{"wrong table", "update sys_form_role set sys_table_id=(select id from sys_table where lower(name)='sys_dw_tools') where sys_table_id=10054", "角色与登记表单不匹配"},
		{"relation", "update sys_form_role set relation_id=40 where sys_table_id=10101", "能力需要已启用的共享主从关系"},
		{"logical storage", "update sys_table set realtable_id=null where id=21967", "系统能力不能绑定到其他物理表"},
		{"security input", `update sys_form_profile set display_defaults='{"ownerid":{"nullable":"Y"}}'`, "模板不允许设置"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sp, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer sp.Rollback(ctx)
			if _, err = sp.Exec(ctx, tc.sql); err != nil {
				t.Fatal(err)
			}
			if _, err = published.Publish(ctx, sp, nil, "f501"); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("expected %s, got %v", tc.reason, err)
			}
		})
	}
	var adapters int
	if err := tx.QueryRow(ctx, "select count(*) from xhsky_meta_runtime.sys_form_role where role_key in ('system.runtime','system.parameter') and enabled").Scan(&adapters); err != nil || adapters != 13 {
		t.Fatal(adapters, err)
	}
}

func TestFormRoleHistoricalReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	old, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(old, "sys_form_role")
	delete(old, "sys_form_profile")
	for _, f := range old["sys_table"] {
		delete(f, "form_profile_id")
	}
	for _, f := range old["sys_column"] {
		switch f["name"] {
		case "SYS_TABLE.COMMENTS":
			f["coltype"] = "VARCHAR2(120)"
		case "SYS_COLUMN.COMMENTS":
			f["coltype"] = "VARCHAR2(725)"
		case "SYS_NOTICE2.RECIPIENTS":
			f["displaytype"] = "xml"
		}
	}
	if err = published.Install(ctx, tx, old); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = tx.QueryRow(ctx, `select public.xhsky_form_role('sys_tablesql')='catalog.table_sql'
  and (select count(*)=1 from xhsky_meta_runtime.sys_form_profile where profile_key='standard')
  and (select coltype='VARCHAR2(1000)' from xhsky_meta_runtime.sys_column where id=1470)
  and (select coltype='VARCHAR2(725)' from xhsky_meta_runtime.sys_column where id=1471)
  and (select displaytype='textarea' from xhsky_meta_runtime.sys_column where id=63275)
  and not exists(select from pg_trigger where tgrelid='public.sys_column'::regclass and tgname in
    ('xhsky_attachment_comment','notice_recipients_display_on_insert','cx4_comment_length_on_insert'))`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("historical projection", ok, err)
	}
}
