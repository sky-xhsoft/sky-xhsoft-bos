-- H7. System IDs 189400–189422 (H7 reserved 189400–189499):
-- actions 189400–189408; option groups 189410, 189414, 189419 with values
-- 189411–189413, 189415–189418 and 189420–189422. No form or field IDs.

-- SYS-01: the system-table buttons become registered UI actions. Each host keeps
-- the activation of its existing foundation-actions binding; the record filter
-- and the effect's permission bit replace the client-side status and mask checks.
with added as (
    insert into public.sys_action(id,sys_table_id,name,description,displaytype,actiontype,ui_effect,
        priority,saveobj,filter,managed_options,isactive)
    select s.id,t.id,s.name,s.label,'objbutton','ui',s.effect,100,'none',s.filter,'{}'::jsonb,b.isactive
    from (values
        (189400,'sys_trigger','ui.jobs.trigger.preview','jobs.trigger.preview','预览草稿表达式',null),
        (189401,'sys_processqueue','ui.jobs.queue.status','jobs.queue.status','刷新运行状态',null),
        (189402,'sys_pinstance','ui.jobs.instance.history','jobs.instance.history','运行历史与日志',null),
        (189403,'sys_notice2','ui.notice.submit','notice.submit','提交',
            '{"kind":"predicate","field":"status","op":"eq","values":[1]}'),
        (189404,'sys_notice2','ui.notice.unsubmit','notice.unsubmit','反提交',
            '{"kind":"and","terms":[{"kind":"predicate","field":"status","op":"eq","values":[2]},{"kind":"predicate","field":"handletime","op":"isNull"}]}'),
        (189405,'sys_message','ui.message.void','message.void','作废',
            '{"kind":"predicate","field":"isactive","op":"eq","values":["Y"]}'),
        (189406,'sys_message','ui.message.restore','message.void','取消作废',
            '{"kind":"predicate","field":"isactive","op":"ne","values":["Y"]}'),
        (189407,'sys_param','ui.param.effective','param.effective','查看生效规则',null),
        (189408,'sys_v_param','ui.param.effective','param.effective','查看生效规则',null)
    ) s(id,form,name,effect,label,filter)
    join public.sys_table t on lower(t.name)=s.form
    join public.sys_form_ui_binding b on b.sys_table_id=t.id and b.component_key='foundation-actions' and b.slot='object-actions'
    where not exists(select from public.sys_action a where a.id=s.id)
      and not exists(select from public.sys_action a where a.sys_table_id=t.id and a.name=s.name)
      and not xhsky_legacy.seed_identity_deleted('sys_action',s.id)
    returning *
)
insert into public.xhsky_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
select 'sys_action',a.id,p.key,p.value,p.value,false from added a
cross join lateral jsonb_each(to_jsonb(a)-'id') p;

-- CAT-09: annotate only the existing accordion action. Its handler, activation,
-- placement and authorization stay as they are (F5-11 remains cancelled).
with changed as (
    update public.sys_action set ui_effect='certificate.view'
    where id=160048 and sys_table_id=21967 and displaytype='accord'
      and coalesce(nullif(content,''),scripts)='go:f.certificate' and ui_effect is null
      and not exists(select from public.xhsky_form_upgrade_property p where p.relation_name='sys_action'
          and p.record_id=160048 and p.property='ui_effect' and p.customized)
    returning id
)
insert into public.xhsky_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
select 'sys_action',id,'ui_effect','"certificate.view"','"certificate.view"',false from changed
on conflict (relation_name,record_id,property) do update
set applied_value=excluded.applied_value,product_value=excluded.product_value;

-- PRN-01: the attachment field of the report and template file components.
update public.sys_form_ui_binding b set props=b.props||jsonb_build_object('file_field',s.field)
from (values ('bc-report-file','fileurl'),('ba-template-fields','attr2')) s(component,field)
where b.component_key=s.component and not b.props ? 'file_field' and exists(select from public.sys_column c
    where c.sys_table_id=b.sys_table_id and lower(c.dbname)=s.field and c.isactive='Y');

-- WF-05: factory labels for the workflow states. A document's status and
-- au_state fields use their own option group; these groups apply when the
-- field has none, and to approval history and the submit program result.
insert into public.sys_limitvalue_group(id,name,isactive)
select g.id,g.name,'Y' from (values (189410,'workflow.status'),(189414,'workflow.approval'),(189419,'workflow.execution')) g(id,name)
where not exists(select from public.sys_limitvalue_group o where o.id=g.id or o.name=g.name)
  and not xhsky_legacy.seed_identity_deleted('sys_limitvalue_group',g.id);
insert into public.sys_limitvalue(id,sys_limitvalue_group_id,orderno,value,description,isactive)
select v.id,v.grp,v.ord,v.val,v.label,'Y' from (values
    (189411,189410,10,'1','未提交'),(189412,189410,20,'2','已提交'),(189413,189410,30,'3','待审批'),
    (189415,189414,10,'W','待批'),(189416,189414,20,'A','批准'),(189417,189414,30,'R','驳回'),(189418,189414,40,'C','取消'),
    (189420,189419,10,'failed','失败'),(189421,189419,20,'reversed','已取消提交'),(189422,189419,30,'succeeded','完成')
) v(id,grp,ord,val,label)
where exists(select from public.sys_limitvalue_group g where g.id=v.grp)
  and not exists(select from public.sys_limitvalue o where o.id=v.id)
  and not xhsky_legacy.seed_identity_deleted('sys_limitvalue',v.id);

insert into public.xhsky_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
select rel,id,p.key,p.value,p.value,false from (
    select 'sys_limitvalue_group' rel,id,to_jsonb(g) attrs from public.sys_limitvalue_group g where id in (189410,189414,189419)
    union all select 'sys_limitvalue',id,to_jsonb(v) from public.sys_limitvalue v where id between 189411 and 189422
) added cross join lateral jsonb_each(attrs-'id') p
on conflict do nothing;
