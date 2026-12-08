-- I1 reserved 190300–190399; this migration allocates no IDs.
-- Custom pages and menu targets are written in url (plan I, I1):
--   page    ns:name[?k=v&...]            (crm:home, crm:board?table=crm_opportunity)
--   report  report:<id>[?template=1]     (template=1: use the bound report template)
--   portal  portal:<id>
--   form    table:<name>[?layout=<id>]
-- The page registry sys_page (form 189100, fields 189101–189105, directory
-- 189114, factory pages) and the navigation fields nav_page_id, nav_props,
-- nav_report_id, nav_portal_id, nav_layout_id, nav_view_table_id and
-- nav_bound_template of sys_directory (187928–187931, 189120–189122) and
-- sys_subsystem (187932–187935, 189123–189125) are removed; nav_home (189900)
-- and sidebar_style (189126) stay. Existing targets are written to url first.
-- 1026, 1052 and later deployed migrations stay unchanged.

create function pg_temp.i1_q(v text) returns text language sql immutable as $$
    select coalesce(string_agg(case when chr(b) collate "C" ~ '^[a-zA-Z0-9._~-]$' then chr(b)
        else '%'||upper(lpad(to_hex(b),2,'0')) end,'' order by n),'')
    from generate_series(0,octet_length(convert_to(v,'UTF8'))-1) n
    cross join lateral (select get_byte(convert_to(v,'UTF8'),n) b) bytes
$$;
create function pg_temp.i1_props(p jsonb) returns text language sql immutable as $$
    select coalesce('?'||string_agg(pg_temp.i1_q(k)||'='||pg_temp.i1_q(case jsonb_typeof(v) when 'string' then v#>>'{}' else v::text end),'&' order by k),'')
    from jsonb_each(case jsonb_typeof(p) when 'object' then p else '{}'::jsonb end) e(k,v)
    where jsonb_typeof(v) in ('string','number','boolean')
$$;

-- Use the bundled component key when an old registration gave it a site alias.
create function pg_temp.i1_target(v jsonb) returns text language sql stable as $$
    select case
        when v->>'nav_page_id' is not null then
            (select component_key from public.sys_page where id=(v->>'nav_page_id')::bigint)
            ||pg_temp.i1_props((v->>'nav_props')::jsonb)
        when v->>'nav_report_id' is not null then
            'report:'||(v->>'nav_report_id')||case when coalesce((v->>'nav_bound_template')::boolean,true) then '?template=1' else '' end
        when v->>'nav_portal_id' is not null then 'portal:'||(v->>'nav_portal_id')
        when v->>'nav_view_table_id' is not null then
            (select 'table:'||lower(name) from public.sys_table where id=(v->>'nav_view_table_id')::bigint)
            ||coalesce('?layout='||(v->>'nav_layout_id'),'')
        end
$$;
update public.sys_directory d set url=pg_temp.i1_target(to_jsonb(d))
where pg_temp.i1_target(to_jsonb(d)) is not null;
-- A legacy directory carrying only a page URL opened its authorized host form.
update public.sys_directory d set url='table:'||lower(host.name)
from public.sys_page p cross join lateral (
    select t.name from public.sys_form_ui_binding b join public.sys_table t on t.id=b.sys_table_id
    where b.slot='page' and b.isactive='Y' and t.isactive='Y' and b.component_key=p.component_key
    order by t.id limit 1
) host
where trim(d.url)=p.page_key and d.nav_page_id is null and d.nav_report_id is null
  and d.nav_portal_id is null and d.nav_view_table_id is null;
update public.sys_subsystem s set url=pg_temp.i1_target(to_jsonb(s))
where pg_temp.i1_target(to_jsonb(s)) is not null;
update public.sys_table t set url=p.component_key from public.sys_page p
where trim(t.url)=p.page_key and p.component_key<>p.page_key;

-- Convert the last package-applied values separately from the local draft, so
-- the next package upgrade can still detect a local customization.
update public.xhsky_package_item i set applied=(applied-'nav_page_id'-'nav_props'-'nav_report_id'-'nav_portal_id'
        -'nav_layout_id'-'nav_view_table_id'-'nav_bound_template'-'nav_props.portalId')
    ||jsonb_strip_nulls(jsonb_build_object('url',pg_temp.i1_target(applied)))
where i.kind in ('directory','subsystem');
update public.xhsky_package_item i set applied=jsonb_set(applied,'{url}',to_jsonb(p.component_key))
from public.sys_page p where i.kind='form' and i.applied->>'url'=p.page_key and p.component_key<>p.page_key;

-- Stored G9 manifests may also contain stable base-page, report or portal
-- references. Resolve their original selectors in the manifest's tenant.
create function pg_temp.i1_item(it jsonb, items jsonb, client bigint) returns jsonb language plpgsql stable as $$
declare
    v jsonb := coalesce(it->'values','{}');
    r jsonb := coalesce(it->'refs','{}');
    selector jsonb;
    props jsonb;
    target text;
    ref_id bigint;
begin
    if it->>'type'='form' then
        select component_key into target from public.sys_page where page_key=v->>'url';
        if target is not null then return jsonb_set(it,'{values,url}',to_jsonb(target)); end if;
    end if;
    if it->>'type' not in ('directory','subsystem') then return it; end if;
    if r ? 'nav_page_id' then
        select i->'values' into selector from jsonb_array_elements(items) i where i->>'key'=r->>'nav_page_id';
        target := coalesce(selector->>'component_key',
            (select component_key from public.sys_page where page_key=selector->>'page_key'),selector->>'page_key');
        props := coalesce((v->>'nav_props')::jsonb,'{}');
        if r ? 'nav_props.portalId' then
            select i->'values' into selector from jsonb_array_elements(items) i where i->>'key'=r->>'nav_props.portalId';
            select id into strict ref_id from public.sys_portal where name=selector->>'name';
            props := props||jsonb_build_object('portalId',ref_id);
        end if;
        target := target||pg_temp.i1_props(props);
    elsif r ? 'nav_report_id' then
        select i->'values' into selector from jsonb_array_elements(items) i where i->>'key'=r->>'nav_report_id';
        select rpt.id into strict ref_id from public.re_v_cxtab rpt
        join public.re_v_cxtab_category c on c.id=rpt.re_cxtab_category_id
        join public.sys_table t on t.id=rpt.sys_table_id
        where rpt.name=selector->>'name' and c.name=selector->>'category' and lower(t.name)=selector->>'form'
          and rpt.reporttype='S' and coalesce(rpt.sys_client_id,0) in (0,client) and coalesce(c.sys_client_id,0) in (0,client);
        target := 'report:'||ref_id||case when coalesce((v->>'nav_bound_template')::boolean,true) then '?template=1' else '' end;
    end if;
    if target is not null then v := v||jsonb_build_object('url',target); end if;
    v := v-'nav_props'-'nav_bound_template';
    r := r-'nav_page_id'-'nav_report_id'-'nav_props.portalId';
    it := it-'values'-'refs';
    if v<>'{}' then it := it||jsonb_build_object('values',v); end if;
    if r<>'{}' then it := it||jsonb_build_object('refs',r); end if;
    return it;
end $$;
create function pg_temp.i1_manifest(m jsonb, client bigint) returns jsonb language sql stable as $$
    select jsonb_set(m,'{items}',coalesce((
        select jsonb_agg(pg_temp.i1_item(it,m->'items',client) order by n)
        from jsonb_array_elements(m->'items') with ordinality as e(it,n)
        where it->>'type' not in ('page','base-page')),'[]'::jsonb))
$$;
delete from public.xhsky_package_item where kind in ('page','base-page');
update public.sys_package_manifest set manifest=pg_temp.i1_manifest(manifest,sys_client_id)
where manifest is distinct from pg_temp.i1_manifest(manifest,sys_client_id);
do $$
begin
    if to_regclass('xhsky_meta_runtime.sys_package_manifest') is not null then
        update xhsky_meta_runtime.sys_package_manifest set manifest=pg_temp.i1_manifest(manifest,sys_client_id)
        where manifest is distinct from pg_temp.i1_manifest(manifest,sys_client_id);
    end if;
end $$;

-- System form metadata of the page registry and of the merged fields.
create temp table i1_form on commit drop as select 189100::bigint as id;
create temp table i1_column on commit drop as
select id from public.sys_column where sys_table_id=189100
   or id between 187928 and 187935 or id between 189120 and 189125;
create temp table i1_directory on commit drop as
select id from public.sys_directory where sys_table_id=189100 or id=189114;

do $$
declare
    fk record;
begin
    for fk in
        select con.conrelid::regclass as child, a.attname as col,
            case con.confrelid when 'public.sys_table'::regclass then 'i1_form'
                when 'public.sys_column'::regclass then 'i1_column' else 'i1_directory' end as ids
        from pg_constraint con
        join pg_attribute a on a.attrelid=con.conrelid and a.attnum=con.conkey[1]
        where con.contype='f' and array_length(con.conkey,1)=1
          and con.confrelid in ('public.sys_table'::regclass,'public.sys_column'::regclass,'public.sys_directory'::regclass)
          and con.conrelid not in ('public.sys_table'::regclass,'public.sys_column'::regclass,'public.sys_directory'::regclass)
    loop
        execute format('delete from %s where %I in (select id from pg_temp.%I)', fk.child, fk.col, fk.ids);
    end loop;
end $$;
delete from public.b_groupperm where sys_directory_id in (select id from i1_directory);

update public.sys_column set ref_column_id=null
where ref_column_id in (select id from i1_column) and id not in (select id from i1_column);
update public.sys_table set sys_directory_id=null, pk_column_id=null, ak_column_id=null, dk_column_id=null
where id in (select id from i1_form);
delete from public.sys_column where id in (select id from i1_column);
delete from public.sys_directory where id in (select id from i1_directory);
delete from public.sys_table where id in (select id from i1_form);

delete from public.xhsky_form_upgrade_property
where relation_name='sys_table' and record_id in (select id from i1_form)
   or relation_name='sys_column' and record_id in (select id from i1_column)
   or relation_name='sys_directory' and record_id in (select id from i1_directory)
   or relation_name='sys_page';
delete from public.xhsky_form_upgrade
where relation_name='sys_table' and record_id in (select id from i1_form)
   or relation_name='sys_column' and record_id in (select id from i1_column)
   or relation_name='sys_directory' and record_id in (select id from i1_directory)
   or relation_name='sys_page';

-- Physical table, columns and their published projections.
drop table if exists xhsky_meta_runtime.sys_page;
drop table public.sys_page;
do $$
declare
    rel text;
    col text;
begin
    foreach rel in array array['sys_directory','sys_subsystem'] loop
        foreach col in array array['nav_page_id','nav_props','nav_report_id','nav_portal_id','nav_layout_id','nav_view_table_id','nav_bound_template'] loop
            execute format('alter table public.%I drop column if exists %I', rel, col);
            if to_regclass('xhsky_meta_runtime.'||rel) is not null then
                execute format('alter table xhsky_meta_runtime.%I drop column if exists %I', rel, col);
            end if;
        end loop;
    end loop;
end $$;
