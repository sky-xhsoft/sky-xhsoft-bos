package store_test

import "testing"

func TestButtonActionUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	renameCheck(t, tx, `select count(*)=13 and bool_and(c.id=m.field) and bool_and(a.id=m.action)
	and bool_and(c.mask='0010001001') and bool_and(c.isactive='Y')
	and bool_and(a.isactive=case when m.field in (11831,12211) then 'N' else 'Y' end)
	from (values (5377,188003),(24408,188004),(11673,188005),(11770,188006),(12014,188007),(15815,188008),
	(11831,188009),(12211,188010),(178920,188011),(178921,188012),(178922,188013),(178923,188014),(178924,188015)) m(field,action)
	join sys_column c on c.id=m.field join sys_action a on a.id=c.action_id and a.sys_table_id=c.sys_table_id`)
	renameCheck(t, tx, `select (select isactive='N' from sys_action where id=212) and
	(select filter::jsonb='{"kind":"false"}'::jsonb from sys_action where id=749)`)
	// Simulate a site's remapped table/field IDs and an existing explicit binding.
	renameCheck(t, tx, `with s as(select xhsky_button_compat('{"sys_table":[{"id":88,"name":"SYS_USERS"}],
	"sys_column":[{"id":99,"sys_table_id":88,"dbname":"SYS_USERS.ID+0","displaytype":"button","description":"自定"}],"sys_action":[]}'::jsonb) j)
	select j->'sys_column'->0->>'action_id'='188003' and j->'sys_action'->0->>'sys_table_id'='88' and
	xhsky_button_compat(jsonb_set(j,'{sys_column,0,action_id}','567'))#>>'{sys_column,0,action_id}'='567' from s`)
}

func TestButtonActionExistingInstallation(t *testing.T) {
	tx := renameTestTx(t)
	// Restore the inputs to 1040 only in this rollback-only package transaction.
	renameExec(t, tx, `update public.sys_column set action_id=null where action_id between 188003 and 188015;
 delete from public.sys_action where id between 188003 and 188015;
 delete from public.sys_limitvalue where id in (188016,188017);
 delete from public.sys_column where id=188018;
 delete from public.xhsky_form_upgrade where migration='1040_button_actions.sql';
 delete from public.xhsky_form_upgrade_property where relation_name='sys_column' and
   (record_id=188018 or (record_id=187936 and property='filter'));
 update public.sys_column set description='按钮绑定动作', filter=null where id=187936;
 update public.xhsky_form_upgrade_property set applied_value=to_jsonb('按钮绑定动作'::text),product_value=to_jsonb('按钮绑定动作'::text),customized=false
   where relation_name='sys_column' and record_id=187936 and property='description';
 delete from public.xhsky_form_upgrade_property where relation_name='sys_action' and record_id between 188003 and 188015
   or relation_name='sys_column' and property='action_id';
 drop function public.xhsky_button_compat(jsonb);
 alter table public.sys_action drop column if exists ui_effect;
 insert into public.sys_action(id,sys_table_id,name,description,displaytype,actiontype,saveobj,scripts,isactive)
 values(9850551,170100,'site_copy','现场复制','objbutton','url','ask','/local','Y');
 update public.sys_column set action_id=9850551,description='现场文案',mask='0000000000' where id=178924;
 update public.sys_column set isactive='N' where id=11770;
 insert into xhsky_legacy.seed_tombstone(relation_name,record_id) values('sys_action',188005);
 delete from public.sys_column where id=11831;
 set constraints all immediate;`)
	renameSQLFile(t, tx, "../../migrations/1040_button_actions.sql")
	renameCheck(t, tx, `select
 (select action_id=9850551 and description='现场文案' and mask='0000000000' from sys_column where id=178924)
 and (select action_id=188006 and isactive='N' from sys_column where id=11770)
 and (select action_id is null from sys_column where id=11673)
 and not exists(select from sys_action where id in (188005,188009,188015))
 and not exists(select from sys_column where id=11831)
 and (select action_id=188012 from sys_column where id=178921)
 and (select product_value='188012'::jsonb from xhsky_form_upgrade_property where relation_name='sys_column' and record_id=178921 and property='action_id')`)
}

func TestTriggerCheckSavePolicyUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	const migration = "../../migrations/1050_trigger_check_save_policy.sql"
	const ledger = `where relation_name='sys_action' and record_id=188005 and property='saveobj'`
	const resetLedger = `update public.xhsky_form_upgrade_property
set applied_value='"force"'::jsonb,product_value='"force"'::jsonb ` + ledger
	// 1066 replaced the effect key with a script and dropped the column that 1050 reads.
	renameExec(t, tx, `alter table public.sys_action add column ui_effect text;
	update public.sys_action set ui_effect='jobs.trigger.check' where id=188005;
	update public.sys_action set saveobj='force' where id=188005;`+resetLedger)
	renameSQLFile(t, tx, migration)
	renameCheck(t, tx, `select (select saveobj='none' from public.sys_action where id=188005)
and (select saveobj='force' from public.sys_action where id=188006)
and (select applied_value='"none"'::jsonb and product_value='"none"'::jsonb
from public.xhsky_form_upgrade_property `+ledger+`)`)

	renameExec(t, tx, `update public.sys_action set saveobj='ask' where id=188005;`+resetLedger)
	renameSQLFile(t, tx, migration)
	renameCheck(t, tx, `select saveobj='ask' from public.sys_action where id=188005`)
}
