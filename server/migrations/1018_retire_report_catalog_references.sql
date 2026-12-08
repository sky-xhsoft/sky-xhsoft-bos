-- Finish the report catalog retirement from 1006 after the form rename in 1012.
-- S4 exception: correct the report field definitions in draft and runtime directly.
-- Publish the corrected active snapshot without rewriting history or action receipts.
CREATE FUNCTION pg_temp.retired_report_label(value text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT replace(replace(value, 'AD_CXTAB.ID', 'RE_V_CXTAB.ID'),
        '打印模板（AD_CXTAB）', '打印模板')
$$;

DO $$
DECLARE namespace text; routine text; definition text;
BEGIN
    FOREACH namespace IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        CONTINUE WHEN to_regclass(format('%I.sys_column', namespace)) IS NULL;
        EXECUTE format($sql$
            UPDATE %I.sys_column SET dbname=pg_temp.retired_report_label(dbname),
                name=pg_temp.retired_report_label(name), comments=pg_temp.retired_report_label(comments)
            WHERE sys_table_id=170100 AND (id=170120 OR id BETWEEN 178920 AND 178927)
                AND (dbname IS DISTINCT FROM pg_temp.retired_report_label(dbname)
                  OR name IS DISTINCT FROM pg_temp.retired_report_label(name)
                  OR comments IS DISTINCT FROM pg_temp.retired_report_label(comments))
        $sql$, namespace);
    END LOOP;

    FOREACH routine IN ARRAY ARRAY['cx13_report_analysis','cx14_report_fields'] LOOP
        SELECT pg_get_functiondef(to_regprocedure(format('bos_legacy.%I()', routine))) INTO definition;
        IF definition IS DISTINCT FROM pg_temp.retired_report_label(definition) THEN
            EXECUTE pg_temp.retired_report_label(definition);
        END IF;
    END LOOP;
END $$;

DELETE FROM public.bos_group_permission WHERE table_name='ad_cxtab';

CREATE FUNCTION pg_temp.retire_report_snapshot(document jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT coalesce(jsonb_object_agg(relation, CASE
        WHEN relation IN ('sys_table','sys_directory','sys_column') THEN (
            SELECT coalesce(jsonb_agg(CASE
                WHEN relation='sys_column' AND row->>'sys_table_id'='170100'
                    AND ((row->>'id')::bigint=170120 OR (row->>'id')::bigint BETWEEN 178920 AND 178927)
                THEN row || jsonb_build_object('dbname',pg_temp.retired_report_label(row->>'dbname'),
                    'name',pg_temp.retired_report_label(row->>'name'),
                    'comments',pg_temp.retired_report_label(row->>'comments'))
                ELSE row END ORDER BY ord), '[]'::jsonb)
            FROM jsonb_array_elements(entries) WITH ORDINALITY AS fields(row,ord)
            WHERE (CASE relation
                WHEN 'sys_table' THEN row->>'id'='172010' AND row->>'name'='AD_CXTAB'
                WHEN 'sys_directory' THEN row->>'id'='172011' AND row->>'sys_table_id'='172010'
                WHEN 'sys_column' THEN row->>'sys_table_id'='172010'
            END) IS NOT TRUE
        ) ELSE entries END), '{}'::jsonb)
    FROM jsonb_each(document) AS relations(relation,entries)
    WHERE relation NOT IN ('ad_cxtab','bc_cxtab_file');
$$;

DO $$
DECLARE version_id bigint;
BEGIN
    WITH prior AS MATERIALIZED (
        SELECT snapshot FROM public.bos_meta_published ORDER BY version DESC LIMIT 1
    ), active AS MATERIALIZED (
        SELECT pg_temp.retire_report_snapshot(snapshot) AS snapshot FROM prior
    )
    INSERT INTO public.bos_meta_published (snapshot,publisher,change_summary)
    SELECT active.snapshot,'deployment',coalesce((
        SELECT jsonb_object_agg(relation,jsonb_build_object('added',0,'deleted',removed,'changed',changed))
        FROM (
            SELECT CASE WHEN r.name IN ('sys_table','sys_column') THEN r.name ELSE 'other' END AS relation,
                sum(jsonb_array_length(r.rows)-jsonb_array_length(coalesce(active.snapshot->r.name,'[]'))) AS removed,
                sum((SELECT count(*) FROM jsonb_array_elements(r.rows) AS before(row)
                    JOIN jsonb_array_elements(coalesce(active.snapshot->r.name,'[]')) AS after(row)
                        ON before.row->>'id'=after.row->>'id'
                    WHERE before.row IS DISTINCT FROM after.row)) AS changed
            FROM jsonb_each(prior.snapshot) AS r(name,rows)
            WHERE r.rows IS DISTINCT FROM active.snapshot->r.name
            GROUP BY 1
        ) changes
    ), '{}'::jsonb)
    FROM prior CROSS JOIN active
    WHERE prior.snapshot IS DISTINCT FROM active.snapshot
    RETURNING version INTO version_id;

    IF FOUND THEN
        UPDATE public.b_policy_state SET policy_version=policy_version+1,schema_version=schema_version+1,
            context_version=context_version+1 WHERE id=1;
        PERFORM pg_notify('bos_meta_published', version_id::text);
    END IF;
END $$;

DROP FUNCTION pg_temp.retire_report_snapshot(jsonb), pg_temp.retired_report_label(text);
