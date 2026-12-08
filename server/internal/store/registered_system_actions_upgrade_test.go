package store_test

import "testing"

const h7Migration = "../../migrations/1055_registered_system_actions.sql"

const h7Installed = `select
 (select count(*)=9 from public.sys_action a join public.sys_table t on t.id=a.sys_table_id
   where a.id between 189400 and 189408 and a.actiontype='ui' and a.displaytype='objbutton' and a.saveobj='none'
   and a.scripts='ui.effect("'||case a.id when 189406 then 'message.void' else substring(a.name from 4) end||'")') and
 (select string_agg(lower(t.name)||':'||a.scripts,',' order by a.id) from public.sys_action a join public.sys_table t on t.id=a.sys_table_id
   where a.id between 189400 and 189408)='sys_trigger:ui.effect("jobs.trigger.preview"),sys_processqueue:ui.effect("jobs.queue.status"),sys_pinstance:ui.effect("jobs.instance.history"),sys_notice2:ui.effect("notice.submit"),sys_notice2:ui.effect("notice.unsubmit"),sys_message:ui.effect("message.void"),sys_message:ui.effect("message.void"),sys_param:ui.effect("param.effective"),sys_v_param:ui.effect("param.effective")' and
 (select actiontype='js' and isactive='Y' and coalesce(nullif(content,''),scripts)='go:f.certificate' from public.sys_action where id=160048) and
 (select count(*)=2 from public.sys_form_ui_binding b where (b.component_key,b.props->>'file_field') in (('bc-report-file','fileurl'),('ba-template-fields','attr2'))) and
 (select string_agg(v.value||'='||v.description,',' order by v.orderno) from public.sys_limitvalue v where v.sys_limitvalue_group_id=189414)='W=待批,A=批准,R=驳回,C=取消' and
 (select count(*)=10 from public.sys_limitvalue where id between 189411 and 189422) and
 (select count(*)=9 from public.xhsky_form_upgrade_property p join public.sys_action a on a.id=p.record_id where p.relation_name='sys_action'
   and p.record_id between 189400 and 189408 and p.property='scripts' and p.product_value=to_jsonb(a.scripts)) and
 not exists(select from public.xhsky_form_upgrade_property where relation_name='sys_action' and property='ui_effect') and
 (select sys_limitvalue_group_id=130102 from public.sys_column where id=131068)`

func TestRegisteredSystemActionsInstall(t *testing.T) {
	tx := renameTestTx(t)
	renameCheck(t, tx, h7Installed)
	// The installer publishes the new actions, options and file slots.
	renameCheck(t, tx, `select (select count(*)=9 from xhsky_meta_runtime.sys_action where id between 189400 and 189408)
 and (select scripts='ui.effect("jobs.trigger.preview")' from xhsky_meta_runtime.sys_action where id=189400)
 and not exists(select from information_schema.columns where table_name='sys_action' and column_name='ui_effect')
 and (select count(*)=3 from xhsky_meta_runtime.sys_limitvalue_group where id in (189410,189414,189419))
 and (select count(*)=2 from xhsky_meta_runtime.sys_form_ui_binding where props ? 'file_field')`)
}

func TestRegisteredSystemActionsInstalledUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	// 1055 predates 1066: restore the effect column it writes.
	renameExec(t, tx, `alter table public.sys_action add column ui_effect text;
 delete from public.xhsky_form_upgrade_property where relation_name in ('sys_action','sys_limitvalue','sys_limitvalue_group')
   and record_id between 189400 and 189422;
 delete from public.sys_action where id between 189400 and 189408;
 delete from public.sys_limitvalue where id between 189411 and 189422;
 delete from public.sys_limitvalue_group where id in (189410,189414,189419);
 update public.sys_action set ui_effect=null where id=160048;
 delete from public.xhsky_form_upgrade_property where relation_name='sys_action' and record_id=160048 and property='ui_effect';
 update public.sys_form_ui_binding set props=props-'file_field' where component_key in ('bc-report-file','ba-template-fields');
 update public.sys_form_ui_binding set isactive='N' where component_key='foundation-actions'
   and sys_table_id=(select id from public.sys_table where lower(name)='sys_message');
 update public.sys_form_ui_binding set props='{"file_field":"attachment"}' where component_key='ba-template-fields';`)
	renameSQLFile(t, tx, h7Migration)
	// A disabled host keeps its actions disabled, and a site-chosen file field wins.
	renameCheck(t, tx, `select (select count(*)=9 from public.sys_action where id between 189400 and 189408)
 and (select bool_and(isactive='N') from public.sys_action where id in (189405,189406))
 and (select bool_and(isactive='Y') from public.sys_action where id between 189400 and 189408 and id not in (189405,189406))
 and (select ui_effect='certificate.view' from public.sys_action where id=160048)
 and (select applied_value='"certificate.view"' from public.xhsky_form_upgrade_property where relation_name='sys_action' and record_id=160048 and property='ui_effect')
 and (select props->>'file_field'='fileurl' from public.sys_form_ui_binding where component_key='bc-report-file')
 and (select props->>'file_field'='attachment' from public.sys_form_ui_binding where component_key='ba-template-fields')
 and (select count(*)=10 from public.sys_limitvalue where id between 189411 and 189422)`)
	// Rerunning the migration body changes nothing.
	renameSQLFile(t, tx, h7Migration)
	renameCheck(t, tx, `select count(*)=9 from public.sys_action where id between 189400 and 189408`)
	// 1066 then turns the effect keys into scripts; the accordion action keeps its handler.
	renameSQLFile(t, tx, uiScriptsMigration)
	// The site-chosen file field above stays, so only the action part of h7Installed applies.
	renameCheck(t, tx, `select (select string_agg(lower(t.name)||':'||a.scripts,',' order by a.id) from public.sys_action a
 join public.sys_table t on t.id=a.sys_table_id where a.id between 189400 and 189408)=`+
		`'sys_trigger:ui.effect("jobs.trigger.preview"),sys_processqueue:ui.effect("jobs.queue.status"),sys_pinstance:ui.effect("jobs.instance.history"),sys_notice2:ui.effect("notice.submit"),sys_notice2:ui.effect("notice.unsubmit"),sys_message:ui.effect("message.void"),sys_message:ui.effect("message.void"),sys_param:ui.effect("param.effective"),sys_v_param:ui.effect("param.effective")'
 and (select count(*)=9 from public.xhsky_form_upgrade_property p join public.sys_action a on a.id=p.record_id where p.relation_name='sys_action'
   and p.record_id between 189400 and 189408 and p.property='scripts' and p.product_value=to_jsonb(a.scripts))
 and not exists(select from public.xhsky_form_upgrade_property where relation_name='sys_action' and property='ui_effect')
 and not exists(select from information_schema.columns where table_name='sys_action' and column_name='ui_effect')`)
	renameCheck(t, tx, `select actiontype='js' and coalesce(nullif(content,''),scripts)='go:f.certificate' from public.sys_action where id=160048`)
}
