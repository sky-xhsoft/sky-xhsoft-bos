-- 导出方案：每个用户为每张表保存的导出字段（含顺序）与文件设置，名称在同一用户同一表内唯一。
CREATE TABLE public.a_export_preset (
    id text PRIMARY KEY,
    actor_id bigint NOT NULL,
    table_name text NOT NULL,
    name text NOT NULL,
    columns jsonb NOT NULL,
    format text NOT NULL,
    separator text NOT NULL DEFAULT '',
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    UNIQUE (actor_id, table_name, name)
);
