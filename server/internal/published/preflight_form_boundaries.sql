-- Read-only before upgrading a database with user-range forms. Inactive forms
-- with an enabled physical ID are also registered storage.

WITH forms AS (
    SELECT t.id, t.name, t.isactive, rel.oid
    FROM public.sys_table t
    JOIN pg_class rel ON rel.relnamespace='public'::regnamespace
        AND rel.relname=lower(t.name) AND rel.relkind IN ('r','p','v','m','f')
    WHERE t.id >= 1000000
      AND NOT CASE WHEN pg_input_is_valid(t.props, 'jsonb')
                   THEN coalesce(t.props::jsonb->'cross_tenant_shared' = 'true'::jsonb, false)
                   ELSE false END
      AND EXISTS (SELECT FROM public.sys_column c WHERE c.sys_table_id=t.id
                  AND lower(c.dbname)='id' AND c.isactive='Y')
      AND EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid=rel.oid
                  AND a.attname='id' AND a.attnum>0 AND NOT a.attisdropped)
), boundaries AS (
    SELECT f.id, f.name, f.isactive, k.field,
           EXISTS (SELECT FROM public.sys_column c WHERE c.sys_table_id=f.id
                   AND lower(c.dbname)=k.field AND c.isactive='Y') AS declared,
           EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid=f.oid AND a.attname=k.field
                   AND a.attnum>0 AND NOT a.attisdropped) AS physical
    FROM forms f CROSS JOIN (VALUES ('sys_client_id'), ('sys_org_id')) k(field)
)
SELECT * FROM boundaries WHERE NOT (declared AND physical) ORDER BY id, field;
