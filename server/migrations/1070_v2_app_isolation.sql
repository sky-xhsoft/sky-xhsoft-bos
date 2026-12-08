-- V2-01: Per-application draft isolation and ownership metadata.

alter table public.sys_subsystem
    add column if not exists app_key text,
    add column if not exists app_type text not null default 'business'
        check (app_type in ('system', 'business')),
    add column if not exists owner_id bigint,
    add column if not exists table_prefix text not null default '',
    add column if not exists draft_revision bigint not null default 1,
    add column if not exists is_published char(1) not null default 'N'
        check (is_published in ('Y', 'N'));

update public.sys_subsystem
set app_key = case
        when id = 1 or name = '系统管理' then 'system'
        when id = 3 or name = '报表分析' then 'report'
        when id = 1000001 or name = '客户关系' then 'crm'
        else 'app_' || id::text
    end,
    app_type = case
        when id in (1, 3) or name in ('系统管理', '报表分析') then 'system'
        else 'business'
    end,
    table_prefix = case
        when id = 1000001 or name = '客户关系' then 'crm_'
        else coalesce(table_prefix, '')
    end,
    is_published = 'Y'
where app_key is null;

do $$
begin
    if not exists (
        select 1 from pg_constraint
        where conrelid = 'public.sys_subsystem'::regclass
          and conname = 'sys_subsystem_app_key_key'
    ) then
        alter table public.sys_subsystem
            alter column app_key set not null,
            add constraint sys_subsystem_app_key_key unique (app_key);
    end if;
end $$;

alter table public.sys_table
    add column if not exists subsystem_id bigint references public.sys_subsystem(id),
    add column if not exists is_virtual char(1) not null default 'N'
        check (is_virtual in ('Y', 'N'));

-- Deterministic backfill for existing tables:
-- 1. sys_tablecategory -> sys_subsystem_id
update public.sys_table t
set subsystem_id = c.sys_subsystem_id
from public.sys_tablecategory c
where t.subsystem_id is null
  and t.sys_tablecategory_id = c.id
  and c.sys_subsystem_id is not null;

-- 2. sys_directory -> sys_tablecategory -> sys_subsystem_id
update public.sys_table t
set subsystem_id = c.sys_subsystem_id
from public.sys_directory d
join public.sys_tablecategory c on c.id = d.sys_tablecategory_id
where t.subsystem_id is null
  and t.sys_directory_id = d.id
  and c.sys_subsystem_id is not null;

-- 3. Inherit from parent_table_id (two passes for nested detail tables)
update public.sys_table t
set subsystem_id = p.subsystem_id
from public.sys_table p
where t.subsystem_id is null
  and t.parent_table_id = p.id
  and p.subsystem_id is not null;

update public.sys_table t
set subsystem_id = p.subsystem_id
from public.sys_table p
where t.subsystem_id is null
  and t.parent_table_id = p.id
  and p.subsystem_id is not null;

-- 4. Prefix & report fallback
update public.sys_table t
set subsystem_id = s.id
from public.sys_subsystem s
where t.subsystem_id is null
  and lower(coalesce(t.name, '')) like 'crm_%'
  and s.app_key = 'crm';

update public.sys_table t
set subsystem_id = coalesce(t.report_menu_subsystem_id, s.id)
from public.sys_subsystem s
where t.subsystem_id is null
  and (t.report_menu_subsystem_id is not null or lower(coalesce(t.name, '')) like 're_%')
  and s.app_key = 'report';

-- 5. Default remaining platform tables to 'system' (or lowest active subsystem id)
update public.sys_table t
set subsystem_id = coalesce(
    (select id from public.sys_subsystem where app_key = 'system' limit 1),
    (select id from public.sys_subsystem order by id limit 1)
)
where t.subsystem_id is null
  and exists (select 1 from public.sys_subsystem);

do $$
begin
    if exists (select 1 from public.sys_subsystem) and not exists (select 1 from public.sys_table where subsystem_id is null) then
        alter table public.sys_table alter column subsystem_id set not null;
    end if;
end $$;

-- Optional private/shared ownership on dictionaries, portals, sequences, print & report categories
alter table public.sys_limitvalue_group
    add column if not exists subsystem_id bigint references public.sys_subsystem(id);
alter table public.sys_portal
    add column if not exists subsystem_id bigint references public.sys_subsystem(id);
alter table public.sys_sequence
    add column if not exists subsystem_id bigint references public.sys_subsystem(id);
alter table public.re_print_template
    add column if not exists subsystem_id bigint references public.sys_subsystem(id);
alter table public.re_v_cxtab_category
    add column if not exists subsystem_id bigint references public.sys_subsystem(id);

-- Keep runtime projection columns in sync if already published
alter table if exists xhsky_meta_runtime.sys_subsystem
    add column if not exists app_key text,
    add column if not exists app_type text,
    add column if not exists owner_id bigint,
    add column if not exists table_prefix text,
    add column if not exists draft_revision bigint,
    add column if not exists is_published char(1);

alter table if exists xhsky_meta_runtime.sys_table
    add column if not exists subsystem_id bigint,
    add column if not exists is_virtual char(1);

alter table if exists xhsky_meta_runtime.sys_limitvalue_group
    add column if not exists subsystem_id bigint;
alter table if exists xhsky_meta_runtime.sys_portal
    add column if not exists subsystem_id bigint;
alter table if exists xhsky_meta_runtime.sys_sequence
    add column if not exists subsystem_id bigint;
alter table if exists xhsky_meta_runtime.re_print_template
    add column if not exists subsystem_id bigint;
alter table if exists xhsky_meta_runtime.re_v_cxtab_category
    add column if not exists subsystem_id bigint;
