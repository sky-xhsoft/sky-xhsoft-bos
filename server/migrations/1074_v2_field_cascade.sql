-- V2-11: Multi-variable cascade filter expressions and auto-fill mappings.

alter table public.sys_column
    add column if not exists cascade_filter_expr text not null default '',
    add column if not exists auto_fill_mapping jsonb not null default '{}'::jsonb;

alter table if exists xhsky_meta_runtime.sys_column
    add column if not exists cascade_filter_expr text,
    add column if not exists auto_fill_mapping jsonb;
