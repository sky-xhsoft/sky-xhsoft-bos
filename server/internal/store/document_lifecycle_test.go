package store_test

import "testing"

func TestDocumentLifecycleUpgrade(t *testing.T) {
	tx := renameTestTx(t)
	renameExec(t, tx, `drop function xhsky_state.workflow_lock(text,jsonb,jsonb,text),xhsky_legacy.lifecycle_callback_registered(text,text),xhsky_state.record_locks(text,jsonb),
        public.xhsky_submit_capability(text),public.xhsky_lifecycle_compat(jsonb);
        drop table public.xhsky_submit_capability,public.xhsky_lifecycle_legacy;
        alter table public.sys_table drop column lifecycle_migrated;
        create table public.f504_order(id bigint primary key,status bigint,au_state text,au_pi_id bigint,round_no bigint,
            execution_id bigint,version bigint,isactive text);
        insert into f504_order values(23,3,'W',119,7,null,15,'Y');
        create function public.f504_check(bigint,text) returns table(code int,message text) language sql as 'select 0, ''ok''::text';
        create function public.f504_order_unsubmit(bigint) returns void language sql as 'select';
        create function public.f504_am(bigint) returns void language sql as 'select';
        insert into sys_table(id,name,description,sys_tablecategory_id,isactive,mask,props,has_trig_am,trig_am,has_trig_ac,trig_ac)
        values (1981039,'F504_ORDER','历史单据',100,'Y','QMSU','{"check_submit":"f504_check"}','Y','F504_AM','N','F504_DISABLED');
        insert into sys_column(id,sys_table_id,dbname,description,coltype,isactive)
        select 1981100+a.attnum,1981039,upper(a.attname),a.attname,case when a.atttypid='bigint'::regtype then 'NUMBER(10)' else 'VARCHAR2(10)' end,'Y'
        from pg_attribute a where a.attrelid='f504_order'::regclass and a.attnum>0;
        -- A fresh installation has no workflow definition; 1039 aggregates au_process into
        -- JSON null then, which jsonb_array_elements rejects. Keep one row, as upgrade sites have.
        insert into au_process(id,name,sys_table_id,tot_phases) values(1981039,'F504 anchor',1981039,0);
        insert into d_workflow_round(id,document_table,document_id,round_no,state,snapshot,tenant_id,initiator_id)
        values(1981039,'f504_order',23,7,'W','{}',1,1);
        create temporary table f504_before as select to_jsonb(d) doc,to_jsonb(r) round
        from f504_order d join d_workflow_round r on r.id=1981039;
        create view public.f504_external_state as select * from xhsky_legacy.d_document_state('f504_order',23);`)
	renameExec(t, tx, "set constraints all immediate")
	renameSQLFile(t, tx, "../../migrations/1035_state_guard_approval_lock.sql")
	renameSQLFile(t, tx, "../../migrations/1039_document_lifecycle.sql")
	renameCheck(t, tx, `select (select definition->'roles'->>'au_pi_id'='au_pi_id' from sys_workflow_binding where sys_table_id=1981039)
        and not exists(select doc,round from f504_before except select to_jsonb(d),to_jsonb(r) from f504_order d join d_workflow_round r on r.id=1981039)
        and (select count(*)=3 from xhsky_lifecycle_legacy where form_id=1981039)
        and exists(select from xhsky_lifecycle_legacy where form_id=1981039 and event='check_submit' and output like 'TABLE(code integer, message text)%')
        and exists(select from xhsky_lifecycle_legacy where form_id=1981039 and event='unsubmit' and program='F504_ORDER_UNSUBMIT')
        and exists(select from xhsky_lifecycle_legacy where form_id=1981039 and event='AM' and output='void')
        and exists(select from public.f504_external_state)
        and public.xhsky_submit_capability('sys_notice2')='notice.submit'
        and public.xhsky_submit_capability('au_process_tpl')='workflow.template.submit'`)
}
