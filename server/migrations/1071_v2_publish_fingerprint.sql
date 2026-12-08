-- V2-02: Per-application publication fingerprint, diff summary, and failure tracking.

alter table public.xhsky_meta_published
    add column if not exists app_key text not null default 'all',
    add column if not exists app_revision bigint not null default 0,
    add column if not exists candidate_fingerprint text not null default '',
    add column if not exists diff_summary_json jsonb not null default '{}'::jsonb,
    add column if not exists status text not null default 'succeeded'
        check (status in ('succeeded', 'failed')),
    add column if not exists failure_reason text not null default '';
