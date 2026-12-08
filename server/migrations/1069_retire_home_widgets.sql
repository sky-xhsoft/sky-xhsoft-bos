-- X3. No new system IDs.
-- The work home is the portal page created by 1068 (门户区块, personal layout on
-- sys_portal_layout). The built-in home page widgets of 1045 (F5-08) retire:
-- the sys_home_widget table, the "表" toolbar binding 188103 of their editor
-- (component home-widget-settings), the home-widget package kind and the
-- superseded home layout table.

-- Stored manifests of installed versions may list the removed kind; publish
-- validates every stored manifest, so drop those items from the history too.
update public.sys_package_manifest set manifest=jsonb_set(manifest,'{items}',coalesce((
    select jsonb_agg(it order by n) from jsonb_array_elements(manifest->'items') with ordinality as e(it,n)
    where it->>'type'<>'home-widget'),'[]'::jsonb))
where manifest->'items' @> '[{"type":"home-widget"}]';

-- Package ledger rows of the removed kind.
delete from public.xhsky_package_item where kind='home-widget';

-- The editor of the retired widgets; site copies of the binding go with it.
delete from public.xhsky_form_upgrade_property
 where relation_name='sys_form_ui_binding' and record_id=188103;
delete from public.sys_form_ui_binding where id=188103 or component_key='home-widget-settings';
delete from public.xhsky_form_upgrade_property where relation_name='sys_home_widget';

do $$
begin
    if to_regclass('xhsky_meta_runtime.sys_form_ui_binding') is not null then
        delete from xhsky_meta_runtime.sys_form_ui_binding
         where id=188103 or component_key='home-widget-settings';
    end if;
end $$;

drop table if exists public.sys_home_widget;
-- Personal home layouts moved to the work home portal's layout in 1068.
drop table if exists public.a_home_layout;
drop function if exists public.xhsky_home_portal_compat(jsonb);
drop function if exists public.bos_home_portal_compat(jsonb);

-- A fresh installation has not published yet: its first publication installs
-- the current catalog. An upgraded installation keeps the retired projection
-- and manifest copy until they are dropped here.
do $$
begin
    if to_regclass('xhsky_meta_runtime.sys_package_manifest') is not null then
        update xhsky_meta_runtime.sys_package_manifest set manifest=jsonb_set(manifest,'{items}',coalesce((
            select jsonb_agg(it order by n) from jsonb_array_elements(manifest->'items') with ordinality as e(it,n)
            where it->>'type'<>'home-widget'),'[]'::jsonb))
        where manifest->'items' @> '[{"type":"home-widget"}]';
    end if;
    if to_regclass('xhsky_meta_runtime.sys_home_widget') is not null then
        drop table xhsky_meta_runtime.sys_home_widget;
    end if;
end $$;
