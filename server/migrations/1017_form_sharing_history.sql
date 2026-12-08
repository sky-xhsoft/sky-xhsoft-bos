-- First-publication policy belongs to the form ID even after its draft and
-- the last ten snapshots have been removed. No system IDs are allocated.
CREATE TABLE public.bos_form_sharing_history (
    sys_table_id bigint PRIMARY KEY,
    cross_tenant_shared boolean NOT NULL
);

INSERT INTO public.bos_form_sharing_history (sys_table_id, cross_tenant_shared)
SELECT DISTINCT ON (t.id) t.id,
    CASE WHEN pg_input_is_valid(t.props, 'jsonb')
         THEN coalesce(t.props::jsonb->'cross_tenant_shared' = 'true'::jsonb, false)
         ELSE false END
FROM public.bos_meta_published p
CROSS JOIN LATERAL jsonb_to_recordset(p.snapshot->'sys_table') AS t(id bigint, props text)
WHERE t.id >= 1000000
ORDER BY t.id, p.version;
