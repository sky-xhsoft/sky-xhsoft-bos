package store_test

import "testing"

func TestSMSReportInstalledUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	renameExec(t, tx, `drop table public.xhsky_sms_report_receipt,public.xhsky_sms_report_legacy,public.sys_sms_report_binding,xhsky_meta_runtime.sys_sms_report_binding;
 drop function public.xhsky_sms_report_compat(jsonb);
 delete from public.xhsky_form_upgrade_property where relation_name='sys_sms_report_binding';
 update public.sys_table set issms='Y' where name='SYS_DW_TOOLS';
 update xhsky_meta_runtime.sys_table set issms='Y' where name='SYS_DW_TOOLS';
 with old_instance as (
 insert into sys_pinstance(sys_client_id,sys_org_id,sys_processqueue_id,sys_process_id,sys_user_id,orderno,state)
 values(1,1,120282,120282,1,2,'U') returning id)
 insert into xhsky_c_job_run(queue_id,instance_id,tenant_id,org_id,actor_id,handler_key,handler_version,params,status)
 select 120282,id,1,1,1,'sms.report','1','{"table":"sys_dw_tools","filter":"{}","lines":20,"reportname":"F510-old"}','queued' from old_instance;`)
	renameSQLFile(t, tx, "../../migrations/1046_sms_report_binding.sql")
	renameCheck(t, tx, `select exists(select from xhsky_sms_report_legacy l join xhsky_c_job_run r on r.id=l.run_id
 where r.params->>'reportname'='F510-old' and l.params=r.params and l.actor_id=r.actor_id and l.queue_id=r.queue_id and l.process_id=120282 and r.status='queued')
 and exists(select from sys_sms_report_binding b join xhsky_meta_runtime.sys_sms_report_binding p using(id)
 join public.sys_table t on t.id=b.sys_table_id where t.name='SYS_DW_TOOLS' and b.report_or_view_ref=t.id and
 b.queue_id=120282 and b.sys_process_id=120282 and b.recipient_policy='admin_group' and to_jsonb(b)=to_jsonb(p))
 and exists(select from xhsky_form_upgrade_property where relation_name='sys_sms_report_binding' and property='queue_id')`)
}
