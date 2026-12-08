-- V2-09: Inline option styling (color dot, row tint) and terminal lock.

alter table public.sys_limitvalue
    add column if not exists color_token text not null default '',
    add column if not exists row_tint text not null default '',
    add column if not exists is_terminal_lock char(1) not null default 'N'
        check (is_terminal_lock in ('Y', 'N'));

alter table if exists xhsky_meta_runtime.sys_limitvalue
    add column if not exists color_token text,
    add column if not exists row_tint text,
    add column if not exists is_terminal_lock char(1);
