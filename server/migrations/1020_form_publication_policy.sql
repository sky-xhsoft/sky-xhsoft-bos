-- No new system metadata IDs. Existing deltas and their receipts retain their hashes.
-- For table updates pass {"name":"PRODUCT_FORM"}. For field inserts pass the
-- product table_name in expected_identity. Existing field updates still require
-- the complete (sys_table_id, table_name, dbname) identity.
CREATE OR REPLACE FUNCTION public.bos_upgrade_system_form(
    migration_name text, target_relation text, target_id bigint,
    previous_values jsonb, next_values jsonb, expected_identity jsonb DEFAULT NULL
) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    current_row jsonb;
    saved public.bos_form_upgrade_property%ROWTYPE;
    parent_name text;
    written bigint;
    before_row jsonb;
    changes jsonb := '{}'::jsonb;
    item record;
    conflict_reason text;
    skipped_properties text[] := '{}';
    request_hash text := md5(jsonb_build_array(previous_values, next_values, expected_identity)::text);
    columns_sql text;
    values_sql text;
BEGIN
    IF migration_name IS NULL OR btrim(migration_name) = ''
       OR target_relation IS NULL OR target_relation NOT IN ('sys_table', 'sys_column')
       OR target_id IS NULL OR target_id NOT BETWEEN 1 AND 999999 THEN
        RAISE EXCEPTION 'system form upgrade requires a migration name, sys_table/sys_column and a system ID';
    END IF;
    IF jsonb_typeof(next_values) IS DISTINCT FROM 'object' OR next_values = '{}'::jsonb
       OR (previous_values IS NOT NULL AND jsonb_typeof(previous_values) <> 'object') THEN
        RAISE EXCEPTION 'system form upgrade requires nonempty property objects';
    END IF;
    IF previous_values IS NOT NULL AND (
        NOT (previous_values ?& ARRAY(SELECT jsonb_object_keys(next_values)))
        OR NOT (next_values ?& ARRAY(SELECT jsonb_object_keys(previous_values)))
    ) THEN
        RAISE EXCEPTION 'system form upgrade requires matching previous and next property names';
    END IF;
    IF EXISTS (
        SELECT FROM jsonb_object_keys(next_values) AS k(name)
        WHERE k.name = 'id' OR NOT EXISTS (
            SELECT FROM pg_attribute WHERE attrelid = format('public.%I', target_relation)::regclass
                AND attname::text = k.name AND attnum > 0 AND NOT attisdropped
        )
    ) THEN
        RAISE EXCEPTION 'unknown or immutable property for %', target_relation;
    END IF;

    -- Require the JSON representation of each actual PostgreSQL type (e.g.
    -- displaywidth is a number). Otherwise a cast could change a delta's meaning.
    FOR item IN SELECT previous_values AS properties UNION ALL SELECT next_values LOOP
        EXECUTE format('SELECT to_jsonb(v) FROM jsonb_populate_record(NULL::public.%I, $1) v', target_relation)
            INTO current_row USING item.properties;
        IF EXISTS (SELECT FROM jsonb_each(item.properties) p WHERE current_row->p.key IS DISTINCT FROM p.value) THEN
            RAISE EXCEPTION 'property value does not match the column type in %', target_relation;
        END IF;
    END LOOP;

    INSERT INTO public.bos_form_upgrade(migration, relation_name, record_id, delta_hash)
    VALUES (migration_name, target_relation, target_id, request_hash) ON CONFLICT DO NOTHING;
    IF NOT FOUND THEN
        IF EXISTS (SELECT FROM public.bos_form_upgrade WHERE migration = migration_name AND relation_name = target_relation
                   AND record_id = target_id AND delta_hash <> request_hash) THEN
            RAISE EXCEPTION 'combine all changes to %.% in one delta per migration', target_relation, target_id;
        END IF;
        RETURN;
    END IF;

    EXECUTE format('SELECT to_jsonb(t) FROM public.%I t WHERE id = $1 FOR UPDATE', target_relation)
        INTO current_row USING target_id;

    IF EXISTS (SELECT FROM public.bos_form_upgrade WHERE relation_name = target_relation
               AND record_id = target_id AND reason = 'occupied_id') THEN
        -- A pre-existing occupant never becomes a product record on a later delta.
        conflict_reason := 'occupied_id';
    ELSIF previous_values IS NULL AND current_row IS NOT NULL THEN
        conflict_reason := 'occupied_id';
    ELSIF previous_values IS NULL THEN
        IF target_relation = 'sys_column' THEN
            SELECT t.name INTO parent_name FROM public.sys_table t
            WHERE t.id = (next_values->>'sys_table_id')::bigint AND t.id BETWEEN 1 AND 999999
              AND NOT EXISTS (SELECT FROM public.bos_form_upgrade u WHERE u.relation_name = 'sys_table'
                              AND u.record_id = t.id AND u.reason = 'occupied_id')
            FOR SHARE OF t;
            IF NOT FOUND THEN
                conflict_reason := 'missing_system_parent';
            ELSIF parent_name IS NULL OR expected_identity->'table_name' IS DISTINCT FROM to_jsonb(parent_name) THEN
                conflict_reason := 'identity_mismatch';
            END IF;
        END IF;
        IF conflict_reason IS NULL THEN
            IF target_relation = 'sys_table' AND EXISTS (
                SELECT FROM public.sys_table WHERE lower(name) = lower(next_values->>'name')
            ) THEN
                conflict_reason := 'occupied_name';
            ELSIF target_relation = 'sys_column' AND EXISTS (
                SELECT FROM public.sys_column WHERE sys_table_id = (next_values->>'sys_table_id')::bigint
                    AND lower(dbname) = lower(next_values->>'dbname')
            ) THEN
                conflict_reason := 'occupied_name';
            ELSE
                changes := next_values;
            END IF;
        END IF;
    ELSIF current_row IS NULL THEN
        conflict_reason := 'missing_record';
    ELSIF expected_identity IS NULL OR expected_identity IS DISTINCT FROM public.bos_upgrade_record_identity(target_relation,current_row)
          OR (target_relation = 'sys_table' AND current_row->>'name' IS NULL) THEN
        conflict_reason := 'identity_mismatch';
    ELSE
        FOR item IN SELECT key, value FROM jsonb_each(next_values) ORDER BY key LOOP
            SELECT * INTO saved FROM public.bos_form_upgrade_property
            WHERE relation_name = target_relation AND record_id = target_id AND property = item.key;
            IF saved.customized OR current_row->item.key IS DISTINCT FROM previous_values->item.key OR
               (FOUND AND current_row->item.key IS DISTINCT FROM saved.applied_value) THEN
                skipped_properties := array_append(skipped_properties, item.key);
                conflict_reason := 'customized';
            ELSIF current_row->item.key IS DISTINCT FROM item.value THEN
                changes := changes || jsonb_build_object(item.key, item.value);
            END IF;
        END LOOP;
    END IF;
    IF conflict_reason IS NOT NULL THEN
        IF conflict_reason <> 'customized' THEN
            skipped_properties := ARRAY(SELECT jsonb_object_keys(next_values) ORDER BY 1);
        END IF;
        UPDATE public.bos_form_upgrade SET reason = conflict_reason, skipped = skipped_properties
        WHERE migration = migration_name AND relation_name = target_relation AND record_id = target_id;
    END IF;
    IF conflict_reason IS NOT NULL AND conflict_reason <> 'customized' THEN
        RETURN;
    END IF;

    IF changes <> '{}'::jsonb THEN
        before_row := current_row;
        -- Omit unspecified columns on insert so database defaults still apply.
        SELECT string_agg(format('%I', key), ', ' ORDER BY key),
               string_agg(format('v.%I', key), ', ' ORDER BY key)
        INTO columns_sql, values_sql FROM jsonb_object_keys(changes) AS keys(key);
        IF current_row IS NULL THEN
            EXECUTE format('INSERT INTO public.%1$I (id, %2$s) SELECT $2, %3$s
                            FROM jsonb_populate_record(NULL::public.%1$I, $1) v', target_relation, columns_sql, values_sql)
                USING changes, target_id;
        ELSE
            EXECUTE format('UPDATE public.%1$I SET (%2$s) = (SELECT %3$s
                            FROM jsonb_populate_record(NULL::public.%1$I, $1) v) WHERE id = $2', target_relation, columns_sql, values_sql)
                USING changes, target_id;
        END IF;
        GET DIAGNOSTICS written = ROW_COUNT;
        EXECUTE format('SELECT to_jsonb(t) FROM public.%I t WHERE id = $1', target_relation)
            INTO current_row USING target_id;
        IF written <> 1 OR current_row IS NULL OR EXISTS (
            SELECT FROM jsonb_each(next_values) p WHERE current_row->p.key IS DISTINCT FROM
                CASE WHEN p.key = ANY(skipped_properties) THEN before_row->p.key ELSE p.value END
        ) OR EXISTS (
            SELECT FROM public.bos_form_upgrade_property s
            WHERE s.relation_name=target_relation AND s.record_id=target_id AND s.customized
              AND current_row->s.property IS DISTINCT FROM before_row->s.property
        ) THEN
            RAISE EXCEPTION 'system form upgrade %: %.% write intercepted or rewritten (properties: %)',
                migration_name, target_relation, target_id, columns_sql;
        END IF;
    END IF;

    INSERT INTO public.bos_form_upgrade_property AS state
        (relation_name, record_id, property, applied_value, product_value, customized)
    SELECT target_relation, target_id, p.key,
           CASE WHEN NOT (p.key = ANY(skipped_properties)) THEN p.value END,
           p.value, p.key = ANY(skipped_properties)
    FROM jsonb_each(next_values) p
    ON CONFLICT (relation_name, record_id, property) DO UPDATE SET
        applied_value = CASE WHEN excluded.customized THEN state.applied_value ELSE excluded.applied_value END,
        product_value = excluded.product_value, customized = excluded.customized;
END
$$;

-- Old snapshots contain declarations, but no historical pg_attribute catalog.
-- An enabled ID in any past snapshot may have belonged to physical storage
-- that has since been dropped. Missing versions may conceal such an ID too.
WITH physical AS MATERIALIZED (
    SELECT c.relname AS name, EXISTS (
        SELECT FROM pg_attribute a WHERE a.attrelid=c.oid AND a.attname='id'
          AND a.attnum>0 AND NOT a.attisdropped
    ) AS has_id
    FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
    WHERE n.nspname='public' AND c.relkind IN ('r','p','v','m','f')
), snapshot_ids AS MATERIALIZED (
    SELECT p.version,c.sys_table_id,bool_or(c.bos_physical) AS observed_id
    FROM public.bos_meta_published p
    CROSS JOIN LATERAL jsonb_to_recordset(p.snapshot->'sys_column')
        AS c(sys_table_id bigint,dbname text,isactive text,bos_physical boolean)
    WHERE c.sys_table_id>=1000000 AND lower(c.dbname)='id' AND c.isactive='Y'
    GROUP BY p.version,c.sys_table_id
), snapshots AS MATERIALIZED (
    SELECT p.version,p.published_at,t.id,lower(t.name) AS name,t.isactive,phys.name IS NOT NULL AS has_storage,phys.has_id,
           CASE WHEN pg_input_is_valid(t.props,'jsonb')
                THEN coalesce(t.props::jsonb->'cross_tenant_shared'='true'::jsonb,false) ELSE false END AS shared,
           i.sys_table_id IS NOT NULL AND i.observed_id IS DISTINCT FROM false AS possibly_registered,
           i.sys_table_id IS NOT NULL AND coalesce(i.observed_id,t.isactive='Y' AND phys.has_id) AS registered
    FROM public.bos_meta_published p
    CROSS JOIN LATERAL jsonb_to_recordset(p.snapshot->'sys_table') AS t(id bigint, name text, props text, isactive text)
    LEFT JOIN physical phys ON phys.name=lower(t.name)
    LEFT JOIN snapshot_ids i ON i.version=p.version AND i.sys_table_id=t.id
    WHERE t.id>=1000000
), complete AS (
    -- Gaps from rolled-back publications also make this conservative.
    SELECT min(version)=1 AND count(*)=max(version)
        AND bool_and(snapshot ?& ARRAY['sys_table','sys_column']) AS history
    FROM public.bos_meta_published
), first_registered AS (
    -- A validated active snapshot checked its enabled ID against storage.
    -- Without an explicit observation, an inactive snapshot and a table built
    -- today do not establish that the ID was physical at publication time.
    SELECT DISTINCT ON (id) id,version,shared FROM snapshots WHERE registered ORDER BY id,version
), current_storage AS (
    SELECT t.id FROM public.sys_table t JOIN physical ON physical.name=lower(t.name)
    WHERE t.id>=1000000
), backfill_1017 AS (
    -- A snapshot still retained today that predates 1017 was an input to its
    -- unconditional INSERT. Match the policy so a later correction is kept.
    SELECT DISTINCT ON (s.id) s.id,s.shared
    FROM snapshots s JOIN public.bos_migration m
      ON m.name='1017_form_sharing_history.sql' AND s.published_at<=m.applied_at
    ORDER BY s.id,s.version
), draft_history AS (
    SELECT s.id,min(s.version) AS first_seen,count(*) AS publications,max(s.published_at) AS last_publication,
           min(s.name) AS name,bool_or(s.possibly_registered AND coalesce(s.has_id,false)) AS needs_ddl_evidence
    FROM snapshots s GROUP BY s.id
    HAVING bool_and(s.isactive IS NOT DISTINCT FROM 'N') AND NOT bool_or(s.registered IS TRUE)
      AND min(s.name)=max(s.name)
), draft_backfills AS (
    SELECT d.id FROM draft_history d JOIN backfill_1017 b USING(id)
    JOIN public.bos_form_sharing_history h ON h.sys_table_id=d.id AND h.cross_tenant_shared=b.shared
    JOIN public.sys_table t ON t.id=d.id AND lower(t.name)=d.name
    -- Require a continuous draft through the current publication. An absent
    -- or restored ID must retain its policy even after older snapshots expire.
    WHERE d.publications=(SELECT count(*) FROM public.bos_meta_published p WHERE p.version>=d.first_seen)
      AND ((SELECT history FROM complete) OR d.first_seen>(SELECT min(version) FROM public.bos_meta_published)
           OR (SELECT count(*) FROM public.bos_meta_published p JOIN public.bos_migration m
               ON m.name='1017_form_sharing_history.sql' AND p.published_at<=m.applied_at)>=10)
      AND NOT EXISTS (
          -- Snapshots retain Table SQL execution receipts even when a physical
          -- table and its live audit rows have since been removed.
          SELECT FROM snapshots s JOIN public.bos_meta_published p USING(version)
          CROSS JOIN LATERAL jsonb_to_recordset(p.snapshot->'sys_tablesql') q(sys_table_id bigint,last_execution jsonb)
          WHERE s.id=d.id AND s.possibly_registered AND q.sys_table_id=d.id
            AND q.last_execution->'success'='true'::jsonb)
      AND NOT EXISTS (
          SELECT FROM public.b_audit a WHERE a.operation='table_sql.execute' AND a.target_id=d.id
          AND a.details->>'result'='执行成功' AND a.created_at<=d.last_publication)
      AND (NOT d.needs_ddl_evidence OR EXISTS (
          -- An enabled ID declaration on an old inactive form is ambiguous.
          -- The successful CREATE after its last snapshot dates the first
          -- physical registration opportunity; an ALTER/preview cannot do so.
          SELECT FROM public.b_audit a WHERE a.operation='table_sql.execute' AND a.target_id=d.id
          AND a.details->>'result'='执行成功' AND lower(a.details->>'table')=d.name
          AND starts_with(a.details->>'sql','CREATE TABLE "public"."'||d.name||'" (')
          AND a.created_at>d.last_publication))
), removed AS (
    DELETE FROM public.bos_form_sharing_history h USING public.sys_table t
    WHERE t.id=h.sys_table_id AND t.id>=1000000 AND (
        EXISTS (SELECT FROM draft_backfills d WHERE d.id=t.id) OR (
            (SELECT history FROM complete)
            AND EXISTS (SELECT FROM snapshots s WHERE s.id=t.id)
            AND NOT EXISTS (SELECT FROM current_storage c WHERE c.id=t.id)
            AND NOT EXISTS (SELECT FROM snapshots s WHERE s.id=t.id AND (s.possibly_registered OR s.has_storage))
        )
    )
), corrected AS (
    -- Replace a draft's early value only when all preceding versions are
    -- accounted for and none could have had a registered ID.
    UPDATE public.bos_form_sharing_history h SET cross_tenant_shared=f.shared
    FROM first_registered f WHERE f.id=h.sys_table_id AND (SELECT history FROM complete)
      AND h.cross_tenant_shared IS DISTINCT FROM f.shared
      AND EXISTS (SELECT FROM snapshots s WHERE s.id=f.id AND s.version<f.version)
      AND NOT EXISTS (SELECT FROM snapshots s WHERE s.id=f.id AND s.version<f.version AND s.possibly_registered)
)
INSERT INTO public.bos_form_sharing_history(sys_table_id,cross_tenant_shared)
SELECT id,shared FROM first_registered
ON CONFLICT(sys_table_id) DO NOTHING;
