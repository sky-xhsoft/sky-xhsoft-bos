package store_test

import (
	"os"
	"strings"
	"testing"

	"xh-sky/server/internal/testutil"
)

const h9Migration = "../../migrations/1057_environment_and_list_defaults.sql"

const h9Installed = `select
 (select count(*)=1 from public.sys_param where id=189600 and name='portal.environment_name' and sys_client_id=1 and value='开发环境' and isactive='Y') and
 (select count(*)=1 from public.sys_param where id=189601 and name='portal.environment_short' and sys_client_id=1 and value='R0' and isactive='Y') and
 (select count(*)=4 from public.sys_table t where lower(t.name) in ('sys_listdataconf','sys_listuiconf','sys_objuiconf','sys_dw_tools')
   and t.props::jsonb->'list_defaults'='{"isactive":"Y"}'::jsonb)`

func h9RetiredHomeSQL(t *testing.T) string {
	t.Helper()
	sql, err := os.ReadFile(h9Migration)
	if err != nil {
		t.Fatal(err)
	}
	return testutil.CurrentSchemaSQL(strings.SplitN(string(sql), "-- HOME-03", 2)[0])
}

func TestEnvironmentListDefaultsInstall(t *testing.T) {
	tx := renameTestTx(t)
	renameCheck(t, tx, h9Installed)
	// The published runtime carries the same table-level list default.
	renameCheck(t, tx, `select count(*)=4 from xhsky_meta_runtime.sys_table t
 where lower(t.name) in ('sys_listdataconf','sys_listuiconf','sys_objuiconf','sys_dw_tools')
   and t.props::jsonb->'list_defaults'='{"isactive":"Y"}'::jsonb`)
}

func TestEnvironmentListDefaultsInstalledUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	renameExec(t, tx, `delete from public.sys_param where id in (189600,189601);
 delete from public.xhsky_form_upgrade where migration='1057_environment_and_list_defaults.sql';
 delete from public.xhsky_form_upgrade_property p using public.sys_table t
 where p.relation_name='sys_table' and p.record_id=t.id and p.property='props'
   and lower(t.name) in ('sys_listdataconf','sys_listuiconf','sys_objuiconf','sys_dw_tools');
 update public.sys_table set props=null where lower(name) in ('sys_listdataconf','sys_listuiconf','sys_objuiconf');
 update public.sys_table set props='{"ak2":"NAME"}' where lower(name)='sys_dw_tools';
 insert into public.sys_param(sys_client_id,name,valuetype,value,isactive,is_show) values(1,'portal.environment_short','S','PROD','Y','Y');`)
	renameExec(t, tx, h9RetiredHomeSQL(t))
	renameCheck(t, tx, `select (select count(*)=1 from public.sys_param where name='portal.environment_name' and id=189600) and
 (select count(*)=1 and min(value)='PROD' from public.sys_param where name='portal.environment_short') and
 (select count(*)=3 from public.sys_table t where lower(t.name) in ('sys_listdataconf','sys_listuiconf','sys_objuiconf')
   and t.props::jsonb='{"list_defaults":{"isactive":"Y"}}'::jsonb) and
 (select props='{"ak2":"NAME"}' from public.sys_table where lower(name)='sys_dw_tools') and
 exists(select from public.xhsky_form_upgrade u join public.sys_table t on t.id=u.record_id
   where u.migration='1057_environment_and_list_defaults.sql' and u.relation_name='sys_table'
     and lower(t.name)='sys_dw_tools' and u.reason='customized' and u.skipped='{props}')`)
}
