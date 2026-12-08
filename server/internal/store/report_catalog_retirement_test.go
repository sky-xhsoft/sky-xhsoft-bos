package store_test

import (
	"context"
	"testing"
)

func TestRetireReportCatalogReferences(t *testing.T) {
	tx := renameTestTx(t)
	renameExec(t, tx, `select set_config('xhsky.installing_seed','on',true);
		update public.sys_column set dbname=replace(dbname,'RE_V_CXTAB.ID','AD_CXTAB.ID'),
			name=replace(name,'RE_V_CXTAB.ID','AD_CXTAB.ID') where id between 178920 and 178927;
		update xhsky_meta_runtime.sys_column set dbname=replace(dbname,'RE_V_CXTAB.ID','AD_CXTAB.ID'),
			name=replace(name,'RE_V_CXTAB.ID','AD_CXTAB.ID') where id between 178920 and 178927;
		insert into xhsky_group_permission(group_id,table_name,mask) values(1,'ad_cxtab','Q');
		insert into b_action_request(user_id,request_key,payload_hash,result)
		values (1,'f5-action','hash',
			'{"message":"演示存储过程已执行（只读）：表 AD_ACTION，F5","other":"AD_ACTION"}');
		insert into xhsky_meta_published(snapshot,publisher,change_summary)
		values ('{"sys_table":[{"id":170100,"name":"RE_V_CXTAB"},{"id":172010,"name":"AD_CXTAB"}],
		 "sys_directory":[{"id":172011,"sys_table_id":172010}],
		 "sys_column":[{"id":178920,"sys_table_id":170100,"name":"RE_V_CXTAB.(AD_CXTAB.ID+30)",
		                "dbname":"(AD_CXTAB.ID+30)","comments":null},
		               {"id":172200,"sys_table_id":172010,"name":"AD_CXTAB.ID"}],
		 "ad_cxtab":[{"id":1}],"bc_cxtab_file":[],"sys_action":[{"id":100,"scripts":"preserve"}]}', 'f5 fixture', '{}');
		create temp table f5_history on commit drop as select version,to_jsonb(p) as row from xhsky_meta_published p`)

	const migration = "../../migrations/1018_retire_report_catalog_references.sql"
	renameSQLFile(t, tx, migration)
	renameCheck(t, tx, `select not exists(select 1 from xhsky_group_permission where table_name='ad_cxtab')
		and (select count(*) from public.sys_column where id between 178920 and 178927
			and dbname like '%RE_V_CXTAB.ID%' and name not like '%AD_CXTAB%')=8
		and (select result from b_action_request where user_id=1 and request_key='f5-action')
			='{"message":"演示存储过程已执行（只读）：表 AD_ACTION，F5","other":"AD_ACTION"}'::jsonb
		and not exists(select from f5_history h left join xhsky_meta_published p using(version)
			where h.row is distinct from to_jsonb(p))`)
	renameCheck(t, tx, `select publisher='deployment' and change_summary->'sys_column'->>'changed'='1'
		and change_summary->'sys_column'->>'deleted'='1'
		and not snapshot ?| array['ad_cxtab','bc_cxtab_file']
		and snapshot::text collate "C" !~ '\m(172010|172011)\M'
		and snapshot->'sys_table'='[{"id":170100,"name":"RE_V_CXTAB"}]'
		and snapshot->'sys_directory'='[]' and jsonb_array_length(snapshot->'sys_column')=1
		and snapshot->'sys_column'->0->>'dbname'='(RE_V_CXTAB.ID+30)'
		and snapshot->'sys_action'='[{"id":100,"scripts":"preserve"}]'
		from xhsky_meta_published order by version desc limit 1`)
	renameSQLFile(t, tx, migration)
	renameCheck(t, tx, `select (select count(*) from xhsky_meta_published)=(select count(*)+1 from f5_history)`)
}

func TestReadRetiredReportCatalogVirtualFields(t *testing.T) {
	tx := renameTestTx(t)
	ctx := context.Background()
	want := []struct {
		dbname, displayType string
		value               int
	}{
		{"(RE_V_CXTAB.ID+30)", "button", 130},
		{"RE_V_CXTAB.ID+23", "button", 123},
		{"(RE_V_CXTAB.ID+10)", "button", 110},
		{"(RE_V_CXTAB.ID+11)", "button", 111},
		{"(RE_V_CXTAB.ID+12)", "button", 112},
		{"RE_V_CXTAB.ID+1", "hr", 101},
		{"(RE_V_CXTAB.ID+111)", "blank", 211},
		{"(RE_V_CXTAB.ID+100)", "hr", 200},
	}
	for i, field := range want {
		id := 178920 + i
		var dbname, name, displayType string
		err := tx.QueryRow(ctx, `select dbname,name,displaytype from xhsky_meta_runtime.sys_column
			where sys_table_id=170100 and id=$1`, id).Scan(&dbname, &name, &displayType)
		if err != nil || dbname != field.dbname || name != "RE_V_CXTAB."+field.dbname || displayType != field.displayType {
			t.Fatalf("field %d: got (%q, %q, %q): %v", id, dbname, name, displayType, err)
		}
		var value int
		err = tx.QueryRow(ctx, "select "+dbname+" from (values (100::bigint)) re_v_cxtab(id)").Scan(&value)
		if err != nil || value != field.value {
			t.Fatalf("evaluate field %d: got %d, want %d: %v", id, value, field.value, err)
		}
	}
}
