-- B7. Infrastructure only; no new form/column IDs or changes to the 1013 defaults.
-- One final delta per record in a numbered migration. A receipt distinguishes a
-- replay from a user who independently chose the new product value.
CREATE TABLE public.bos_form_upgrade (
    migration text NOT NULL,
    relation_name text NOT NULL,
    record_id bigint NOT NULL,
    delta_hash text NOT NULL,
    skipped text[] NOT NULL DEFAULT '{}',
    reason text,
    -- Keep the receipt even when the normal ten-version history is pruned.
    publication_version bigint,
    PRIMARY KEY (migration, relation_name, record_id)
);
CREATE INDEX bos_form_upgrade_version ON public.bos_form_upgrade(publication_version) WHERE reason IS NOT NULL;

-- SQL NULL applied_value means no product write has been observed for this
-- property. A JSON null is an actual product value.
CREATE TABLE public.bos_form_upgrade_property (
    relation_name text NOT NULL,
    record_id bigint NOT NULL,
    property text NOT NULL,
    applied_value jsonb,
    product_value jsonb NOT NULL,
    customized boolean NOT NULL,
    PRIMARY KEY (relation_name, record_id, property)
);

-- Resolve the parent independently of the product assertion. A historical
-- installation can have both a reused form ID and a field with the same name.
CREATE FUNCTION public.bos_upgrade_record_identity(target_relation text, current_row jsonb)
RETURNS jsonb LANGUAGE sql STABLE STRICT AS $$
    SELECT CASE target_relation
        WHEN 'sys_table' THEN jsonb_build_object('name',current_row->'name')
        WHEN 'sys_column' THEN (
            SELECT jsonb_build_object('sys_table_id',t.id,'table_name',t.name,'dbname',current_row->'dbname')
            FROM public.sys_table t WHERE t.id=(current_row->>'sys_table_id')::bigint
              AND t.name IS NOT NULL AND current_row->>'dbname' IS NOT NULL
        )
    END
$$;

-- NULL before = newly introduced record, otherwise both JSON objects must have
-- identical keys. JSON null is a property value. Retire via {"isactive":"Y"}
-- -> {"isactive":"N"}. Only draft metadata is touched; deployment validates
-- and publishes the candidate in this transaction. For example, in a future migration:
-- SELECT public.bos_upgrade_system_form('NNNN_column_display.sql', 'sys_column', 24,
--     '{"displaywidth":20}', '{"displaywidth":30}', '{"sys_table_id":10003,"table_name":"SYS_COLUMN","dbname":"DBNAME"}');
CREATE FUNCTION public.bos_upgrade_system_form(
    migration_name text, target_relation text, target_id bigint,
    previous_values jsonb, next_values jsonb, expected_identity jsonb DEFAULT NULL
) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    current_row jsonb;
    saved public.bos_form_upgrade_property%ROWTYPE;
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
        IF target_relation = 'sys_column' AND NOT EXISTS (
            SELECT FROM public.sys_table t WHERE id = (next_values->>'sys_table_id')::bigint AND id BETWEEN 1 AND 999999
                AND NOT EXISTS (SELECT FROM public.bos_form_upgrade u WHERE u.relation_name = 'sys_table'
                                AND u.record_id = t.id AND u.reason = 'occupied_id')
        ) THEN
            conflict_reason := 'missing_system_parent';
        ELSIF target_relation = 'sys_table' AND EXISTS (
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
    ELSIF current_row IS NULL THEN
        conflict_reason := 'missing_record';
    ELSIF target_relation = 'sys_column' AND (
        expected_identity IS NULL OR expected_identity IS DISTINCT FROM public.bos_upgrade_record_identity(target_relation,current_row)
    ) THEN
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

-- Explicit opt-in after an administrator has saved the current product default
-- in the draft. This only acknowledges an already verified value.
CREATE FUNCTION public.bos_resume_product_property(target_relation text, target_id bigint, property_name text, expected_identity jsonb)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    current_row jsonb;
BEGIN
    IF target_relation IS NULL OR target_relation NOT IN ('sys_table', 'sys_column') THEN
        RAISE EXCEPTION 'invalid system form relation';
    END IF;
    PERFORM id FROM public.b_policy_state WHERE id=1 FOR UPDATE;
    EXECUTE format('SELECT to_jsonb(t) FROM public.%I t WHERE id=$1 FOR UPDATE', target_relation)
        INTO current_row USING target_id;
    IF current_row IS NULL OR expected_identity IS NULL OR
       expected_identity IS DISTINCT FROM public.bos_upgrade_record_identity(target_relation,current_row) THEN
        RAISE EXCEPTION 'system form identity mismatch';
    END IF;
    UPDATE public.bos_form_upgrade_property
    SET customized=false, applied_value=product_value
    WHERE relation_name=target_relation AND record_id=target_id AND property=property_name
        AND product_value=current_row->property_name;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'save the current product default before resuming this property';
    END IF;
END
$$;
