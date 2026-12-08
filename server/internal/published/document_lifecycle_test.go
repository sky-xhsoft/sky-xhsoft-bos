package published_test

import (
	"fmt"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
)

func TestLifecycleHistoricalReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	snapshot, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, f := range snapshot["sys_table"] {
		if f["name"] == "Q4_TEST_DOCUMENT" {
			delete(f, "lifecycle_migrated")
			id = "q4_test_document"
		}
	}
	if id == "" {
		t.Fatal("missing approval fixture")
	}
	bindings := snapshot["sys_workflow_binding"][:0]
	for _, binding := range snapshot["sys_workflow_binding"] {
		if fmt.Sprint(binding["sys_table_id"]) != "973000" {
			bindings = append(bindings, binding)
		}
	}
	snapshot["sys_workflow_binding"] = bindings
	_, err = tx.Exec(ctx, `insert into q4_test_document(id,name,ownerid,modifierid) values (9905039,'F504历史轮次',1,1);
        insert into d_workflow_round(id,document_table,document_id,round_no,snapshot,state,tenant_id,initiator_id)
        values(9905039,'q4_test_document',9905039,1,'{}','A',1,1);
        insert into d_business_execution(id,round_id,state,message) values(9905039,9905039,'failed','原回执');
        select set_config('xhsky_state.workflow','q4_test_document/9905039',true);
        update q4_test_document set au_state='A',round_no=1,version=13,execution_id=9905039 where id=9905039;
        select set_config('xhsky_state.workflow','',true);
        create temporary table f504_snapshots as select version,snapshot from xhsky_meta_published;`)
	if err != nil {
		t.Fatal(err)
	}
	if err = published.Install(ctx, tx, snapshot); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = tx.QueryRow(ctx, `select exists(select from xhsky_meta_runtime.sys_workflow_binding where sys_table_id=973000 and definition->'roles'->>'round_no'='round_no')
        and (select xhsky_state.record_locks('q4_test_document',to_jsonb(d))->>'M'='审批已通过，提交失败请使用重试' and version=13 from q4_test_document d where id=9905039)
        and (select message='原回执' from d_business_execution where round_id=9905039)
        and not exists(select version,snapshot from xhsky_meta_published except all table f504_snapshots)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("旧绑定、失败回执或历史版本不一致", err)
	}
	for _, sql := range []string{"update q4_test_document set description='不允许' where id=9905039", "delete from q4_test_document where id=9905039"} {
		sub, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = sub.Exec(ctx, sql)
		if err == nil || !strings.Contains(err.Error(), "提交失败请使用重试") {
			t.Fatal("historical guard", err)
		}
		if err = sub.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
