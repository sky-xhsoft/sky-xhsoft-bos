package published_test

import (
	"strings"
	"testing"
	"xh-sky/server/internal/published"
)

func TestReportPrintHistoricalReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	old, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(old, "sys_report_navigation")
	delete(old, "sys_form_print_binding")
	if _, err = tx.Exec(ctx, "update sys_report_navigation set isactive='N'"); err != nil {
		t.Fatal(err)
	}
	if err = published.Install(ctx, tx, old); err != nil {
		t.Fatal(err)
	}
	var restored bool
	err = tx.QueryRow(ctx, `select (select isactive='Y' from xhsky_meta_runtime.sys_report_navigation)
      and (select isactive='N' from public.sys_report_navigation)
      and (select count(*)=7 from xhsky_meta_runtime.sys_form_print_binding where sys_table_id is null and isactive='Y' and inherited)
      and exists(select from xhsky_meta_runtime.sys_form_print_binding b join xhsky_meta_runtime.sys_refbytable r on r.id=b.relation_id
        join xhsky_meta_runtime.re_report t on t.id=b.template_id where b.use_kind='child' and r.sys_table_id=b.sys_table_id and r.sys_refby_table_id=t.sys_table_id)`).Scan(&restored)
	if err != nil || !restored {
		t.Fatal("historical print bindings", restored, err)
	}
	current, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	current["sys_form_print_binding"] = []map[string]any{}
	if err = published.Install(ctx, tx, current); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, `select not exists(select from xhsky_meta_runtime.sys_form_print_binding) and (select isactive='N' from xhsky_meta_runtime.sys_report_navigation)`).Scan(&restored)
	if err != nil || !restored {
		t.Fatal("modern empty snapshot", restored, err)
	}
}

func TestReportPrintRejectsInvalidTargets(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	for _, tc := range []struct{ sql, reason string }{
		{"update sys_report_navigation set report_form_id=10010", "报表来源"},
		{`insert into sys_form_print_binding(sys_table_id,use_kind,template_kind,template_id,isactive) values(10010,'object','report',-17,'Y')`, "模板不存在"},
		{`insert into sys_form_print_binding(sys_table_id,use_kind,template_kind,template_id,relation_id,isactive) values(10010,'child','report',1,-12,'Y')`, "子关系"},
	} {
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = sp.Exec(ctx, tc.sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, sp, nil, "f506"); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("expected %s, got %v", tc.reason, err)
		}
		if err = sp.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
