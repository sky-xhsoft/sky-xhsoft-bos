-- E2EF1: checking a saved timer must leave the object's unsaved edits in place.
-- Keep site-defined actions and customized save policies. No system IDs are allocated.
with changed as (
    update public.sys_action a set saveobj='none'
    from public.sys_table t, public.bos_form_upgrade_property p
    where a.id=188005 and a.sys_table_id=t.id and lower(t.name)='sys_trigger'
      and a.name='ui.jobs.trigger.check' and a.ui_effect='jobs.trigger.check'
      and a.actiontype='ui' and a.displaytype='fieldbutton' and a.saveobj='force'
      and p.relation_name='sys_action' and p.record_id=a.id and p.property='saveobj'
      and not p.customized and p.applied_value='"force"'::jsonb and p.product_value='"force"'::jsonb
    returning a.id
)
update public.bos_form_upgrade_property p
set applied_value='"none"'::jsonb, product_value='"none"'::jsonb
from changed
where p.relation_name='sys_action' and p.record_id=changed.id and p.property='saveobj';
