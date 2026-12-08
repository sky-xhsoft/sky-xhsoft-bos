-- V2-04: Draft authorization matrix table (mirrored from b_groupperm).

create table if not exists public.sys_groupperm_draft (
    subsystem_id bigint not null references public.sys_subsystem(id) on delete cascade,
    group_id bigint not null,
    sys_directory_id bigint not null,
    permission integer not null
        check (permission = 0 or (permission between 1 and 31 and permission % 2 = 1)),
    sqlfilter jsonb not null default '{"kind":"true"}'::jsonb,
    fkfilters jsonb not null default '[]'::jsonb,
    filterdesc text not null default '',
    relation_policy jsonb,
    updated_at timestamptz not null default now(),
    primary key (group_id, sys_directory_id)
);

-- Initialize draft grants from live b_groupperm without losing existing permissions.
insert into public.sys_groupperm_draft (
    subsystem_id,
    group_id,
    sys_directory_id,
    permission,
    sqlfilter,
    fkfilters,
    filterdesc,
    relation_policy
)
select
    coalesce(
        t.subsystem_id,
        c.sys_subsystem_id,
        (select id from public.sys_subsystem where app_key = 'system' limit 1),
        (select id from public.sys_subsystem order by id limit 1)
    ) as subsystem_id,
    gp.group_id,
    gp.sys_directory_id,
    gp.permission,
    coalesce(gp.sqlfilter, '{"kind":"true"}'::jsonb),
    coalesce(gp.fkfilters, '[]'::jsonb),
    coalesce(gp.filterdesc, ''),
    gp.relation_policy
from public.b_groupperm gp
join public.sys_directory d on d.id = gp.sys_directory_id
left join public.sys_table t on t.id = d.sys_table_id
left join public.sys_tablecategory c on c.id = d.sys_tablecategory_id
where exists (select 1 from public.sys_subsystem)
on conflict (group_id, sys_directory_id) do nothing;
