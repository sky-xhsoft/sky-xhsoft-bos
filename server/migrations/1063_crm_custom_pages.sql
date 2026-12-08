-- H12 reserved 190200–190299; this migration allocates no IDs.
-- The CRM home page and the opportunity board are custom front-end pages again
-- (user decision 2026-11-28). The CRM sample package registers them in
-- sys_page as crm:home and crm:board; the kernel ships no CRM rows. Remove the
-- generic dashboard (1058) and kanban (1059) configuration: the forms
-- SYS_DASHBOARD_WIDGET 189700, SYS_DASHBOARD_SCOPE 189750 and SYS_VIEW_LAYOUT
-- 189800 with their fields and directories (189770, 189771, 189826), the
-- field SYS_PORTAL.DASHBOARD_PERIODS 189775, the pages page:dashboard 189790
-- and page:board 189830, and their factory baselines and upgrade receipts.
-- The business.timezone parameter (1058/1062) is kept. 1058 and 1059 are
-- deployed and stay unchanged; the G3 transition columns of 1059 stay.

create temp table h12_form(id bigint primary key) on commit drop;
insert into h12_form values (189700),(189750),(189800);
create temp table h12_column on commit drop as
select id from public.sys_column where sys_table_id in (select id from h12_form) or id=189775;
create temp table h12_directory on commit drop as
select id from public.sys_directory where sys_table_id in (select id from h12_form)
union select unnest(array[189770,189771,189826]::bigint[]);
create temp table h12_page on commit drop as
select id from public.sys_page where component_key in ('page:dashboard','page:board') or id in (189790,189830);

-- Navigation entries that open a removed page are disabled; a package that
-- installed them (crm-workspace version 1) records the change as its own
-- value, so its next version re-enables and retargets them.
update public.sys_directory set isactive='N'
where nav_page_id in (select id from h12_page) and isactive='Y';
update public.xhsky_package_item set applied=applied||'{"isactive":"N"}'
where kind='directory' and applied ? 'isactive' and local_id in (
    select id from public.sys_directory where nav_page_id in (select id from h12_page));
update public.xhsky_package_item set applied=applied-'nav_page_id'-'nav_props'
where kind='subsystem' and local_id in (
    select id from public.sys_subsystem where nav_page_id in (select id from h12_page));
update public.sys_subsystem set nav_page_id=null, nav_props=null
where nav_page_id in (select id from h12_page);

-- Stored manifests of installed versions may list the removed kinds; publish
-- validates every stored manifest, so drop those items from the history too.
update public.sys_package_manifest set manifest=jsonb_set(manifest,'{items}',coalesce((
    select jsonb_agg(it order by n) from jsonb_array_elements(manifest->'items') with ordinality as e(it,n)
    where it->>'type' not in ('dashboard-widget','dashboard-scope','view-layout')),'[]'::jsonb))
where manifest->'items' @> '[{"type":"dashboard-widget"}]' or manifest->'items' @> '[{"type":"dashboard-scope"}]'
   or manifest->'items' @> '[{"type":"view-layout"}]';
update xhsky_meta_runtime.sys_package_manifest set manifest=jsonb_set(manifest,'{items}',coalesce((
    select jsonb_agg(it order by n) from jsonb_array_elements(manifest->'items') with ordinality as e(it,n)
    where it->>'type' not in ('dashboard-widget','dashboard-scope','view-layout')),'[]'::jsonb))
where manifest->'items' @> '[{"type":"dashboard-widget"}]' or manifest->'items' @> '[{"type":"dashboard-scope"}]'
   or manifest->'items' @> '[{"type":"view-layout"}]';

-- Package ledger rows of the removed kinds and of the removed pages.
delete from public.xhsky_package_item
where kind in ('dashboard-widget','dashboard-scope','view-layout')
   or kind in ('page','base-page') and local_id in (select id from h12_page);

delete from public.sys_page where id in (select id from h12_page);

-- Only bundled front-end components can be mounted. Keep the current keys
-- except the removed generic pages and add the CRM custom pages.
do $$
declare
    c record;
    keys text[];
begin
    select con.conname, pg_get_constraintdef(con.oid) as def into c from pg_constraint con
    where con.conrelid='public.sys_page'::regclass and con.contype='c'
      and pg_get_constraintdef(con.oid) like '%component_key%';
    select array_agg(distinct m[1] order by m[1]) into keys
    from regexp_matches(coalesce(c.def,''), '''([^'']+)''', 'g') m;
    keys := array(select distinct k from unnest(coalesce(keys,'{}'::text[]) || array['crm:home','crm:board']) k
        where k not in ('page:dashboard','page:board') order by k);
    if c.conname is not null then
        execute format('alter table public.sys_page drop constraint %I', c.conname);
    end if;
    execute format('alter table public.sys_page add constraint sys_page_component_key_check check (component_key in (%s))',
        (select string_agg(quote_literal(k), ',') from unnest(keys) k));
end $$;

-- Rows of other tables that reference the removed forms, fields or
-- directories through a foreign key (grants, personal settings and the like).
do $$
declare
    fk record;
begin
    for fk in
        select con.conrelid::regclass as child, a.attname as col,
            case con.confrelid when 'public.sys_table'::regclass then 'h12_form'
                when 'public.sys_column'::regclass then 'h12_column' else 'h12_directory' end as ids
        from pg_constraint con
        join pg_attribute a on a.attrelid=con.conrelid and a.attnum=con.conkey[1]
        where con.contype='f' and array_length(con.conkey,1)=1
          and con.confrelid in ('public.sys_table'::regclass,'public.sys_column'::regclass,'public.sys_directory'::regclass)
          and con.conrelid not in ('public.sys_table'::regclass,'public.sys_column'::regclass,'public.sys_directory'::regclass)
    loop
        execute format('delete from %s where %I in (select id from pg_temp.%I)', fk.child, fk.col, fk.ids);
    end loop;
end $$;
delete from public.b_groupperm where sys_directory_id in (select id from h12_directory);

update public.sys_table set sys_directory_id=null where id in (select id from h12_form);
update public.sys_table set pk_column_id=null, ak_column_id=null, dk_column_id=null
where id in (select id from h12_form);
delete from public.sys_column where id in (select id from h12_column);
delete from public.sys_directory where id in (select id from h12_directory);
delete from public.sys_table where id in (select id from h12_form);

-- Factory baselines and upgrade receipts of the removed records.
delete from public.xhsky_form_upgrade_property
where relation_name='sys_table' and record_id in (select id from h12_form)
   or relation_name='sys_column' and record_id in (select id from h12_column)
   or relation_name='sys_directory' and record_id in (select id from h12_directory)
   or relation_name='sys_page' and record_id in (select id from h12_page);
delete from public.xhsky_form_upgrade
where relation_name='sys_table' and record_id in (select id from h12_form)
   or relation_name='sys_column' and record_id in (select id from h12_column)
   or relation_name='sys_directory' and record_id in (select id from h12_directory)
   or relation_name='sys_page' and record_id in (select id from h12_page);

-- Physical tables and the published projections.
drop table if exists xhsky_meta_runtime.sys_dashboard_widget;
drop table if exists xhsky_meta_runtime.sys_dashboard_scope;
drop table if exists xhsky_meta_runtime.sys_view_layout;
drop table public.sys_dashboard_widget;
drop table public.sys_dashboard_scope;
drop table public.sys_view_layout;
alter table if exists xhsky_meta_runtime.sys_portal drop column if exists dashboard_periods;
alter table public.sys_portal drop column dashboard_periods;
