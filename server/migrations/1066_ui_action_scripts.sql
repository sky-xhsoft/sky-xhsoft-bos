-- I3. A ui action's content is a JS script in sys_action.scripts, run by the
-- browser's worker sandbox; ui.effect(key) opens a registered UI effect. The
-- effect key moves from sys_action.ui_effect into the script, and the column
-- and its field (188018) are removed. Draft preview and read-only use stay in
-- the effect registry (managedaction/ui.go). The portal certificate action
-- (160048, js) now finds its dialog by its handler go:f.certificate.
-- No system IDs are allocated (I3 reserved 190500–190599).

-- The 22 registered UI actions (1040: 188003–188015, 1055: 189400–189408) and
-- any site-defined ui action with an effect key. A ui action's former scripts
-- text never ran, so the converted script replaces it.
update public.sys_action
set scripts=format('ui.effect(%s)', to_json(ui_effect)::text)
where actiontype='ui' and nullif(btrim(ui_effect),'') is not null;

do $$ begin
    if to_regclass('xhsky_meta_runtime.sys_action') is not null and exists(select from information_schema.columns
        where table_schema='xhsky_meta_runtime' and table_name='sys_action' and column_name='ui_effect') then
        update xhsky_meta_runtime.sys_action
        set scripts=format('ui.effect(%s)', to_json(ui_effect)::text)
        where actiontype='ui' and nullif(btrim(ui_effect),'') is not null;
    end if;
end $$;

-- Factory baselines: the effect key's baseline becomes the script's. A
-- customized effect key keeps the converted script customized.
with effect as (
    select p.record_id, p.customized,
        case when p.applied_value is null or p.applied_value='null'::jsonb then null
             else to_jsonb(format('ui.effect(%s)', p.applied_value::text)) end applied,
        case when p.product_value is null or p.product_value='null'::jsonb then null
             else to_jsonb(format('ui.effect(%s)', p.product_value::text)) end product
    from public.xhsky_form_upgrade_property p
    join public.sys_action a on a.id=p.record_id and a.actiontype='ui'
    where p.relation_name='sys_action' and p.property='ui_effect'
)
insert into public.xhsky_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
select 'sys_action',record_id,'scripts',applied,product,customized from effect
on conflict (relation_name,record_id,property) do update
set applied_value=excluded.applied_value,product_value=excluded.product_value,customized=excluded.customized;
delete from public.xhsky_form_upgrade_property where relation_name='sys_action' and property='ui_effect';

-- The SYS_ACTION.UI_EFFECT field, its dependants and its upgrade records.
do $$
declare
    fk record;
begin
    for fk in
        select con.conrelid::regclass as child, a.attname as col
        from pg_constraint con
        join pg_attribute a on a.attrelid=con.conrelid and a.attnum=con.conkey[1]
        where con.contype='f' and array_length(con.conkey,1)=1
          and con.confrelid='public.sys_column'::regclass and con.conrelid<>'public.sys_column'::regclass
    loop
        execute format('delete from %s where %I=188018', fk.child, fk.col);
    end loop;
end $$;
update public.sys_column set ref_column_id=null where ref_column_id=188018;
delete from public.sys_column where id=188018 and sys_table_id=15310 and upper(dbname)='UI_EFFECT';
delete from public.xhsky_form_upgrade_property where relation_name='sys_column' and record_id=188018;
delete from public.xhsky_form_upgrade where relation_name='sys_column' and record_id=188018;
do $$ begin
    if to_regclass('xhsky_meta_runtime.sys_column') is not null then
        delete from xhsky_meta_runtime.sys_column where id=188018;
    end if;
end $$;

-- Flush deferred row checks before changing the table descriptor on installed databases.
set constraints all immediate;
alter table if exists xhsky_meta_runtime.sys_action drop column if exists ui_effect;
alter table public.sys_action drop column ui_effect;
