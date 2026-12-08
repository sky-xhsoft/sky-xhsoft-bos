-- History without captured facts is retained for listing and deletion only.
ALTER TABLE public.bos_ba_report_result ADD COLUMN source_facts jsonb;

-- A removed witness can never satisfy its path. Keep the grant enabled
-- (an empty policy denies all operations) and preserve surviving alternatives.
WITH published_names AS MATERIALIZED (
    SELECT lower(t->>'name') AS name
    FROM (SELECT snapshot FROM public.bos_meta_published ORDER BY version DESC LIMIT 1) p
    CROSS JOIN LATERAL jsonb_array_elements(p.snapshot->'sys_table') t
), retired_paths AS (
    SELECT gp.group_id,gp.sys_directory_id,coalesce(jsonb_agg(rule ORDER BY ord) FILTER (WHERE NOT retired),'[]'::jsonb) AS rules
    FROM public.b_groupperm gp
    CROSS JOIN LATERAL jsonb_array_elements(coalesce(nullif(gp.relation_policy->'rules','null'),'[]')) WITH ORDINALITY AS r(rule,ord)
    CROSS JOIN LATERAL (
        SELECT EXISTS (
            SELECT FROM jsonb_array_elements(coalesce(nullif(rule->'path','null'),'[]')) AS steps(step)
            WHERE step->>'table' IS NOT NULL AND to_regclass('public.'||quote_ident(step->>'table')) IS NULL
              AND NOT EXISTS (SELECT FROM public.sys_table t WHERE lower(t.name)=step->>'table')
              AND NOT EXISTS (SELECT FROM published_names t WHERE t.name=step->>'table')
        ) AS retired
    ) AS paths
    WHERE gp.relation_policy->'enabled'='true'::jsonb
    GROUP BY gp.group_id,gp.sys_directory_id
    HAVING bool_or(retired)
)
UPDATE public.b_groupperm gp SET relation_policy=jsonb_set(gp.relation_policy,'{rules}',p.rules)
FROM retired_paths p WHERE (gp.group_id,gp.sys_directory_id)=(p.group_id,p.sys_directory_id);

-- Statement triggers enqueue one dependency scan per relation. Row writes
-- enqueue one check per record. Both see the final transaction state.
CREATE TABLE bos_validation.pending_save (
    xid xid8 NOT NULL,
    name text NOT NULL,
    row_id bigint NOT NULL,
    is_observer boolean NOT NULL,
    PRIMARY KEY (xid,name,row_id,is_observer)
);

CREATE OR REPLACE FUNCTION bos_validation.check_row(form text, row_id bigint, occurrence text) RETURNS void
LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE p bos_validation.plan; invalid boolean;
BEGIN
    -- The tuple update makes stale repeatable-read snapshots retry. At
    -- read committed the subsequent predicate sees the preceding winner.
    IF EXISTS(SELECT FROM bos_validation.plan WHERE form_name=form AND serialize AND event IN ('save',occurrence)) THEN
        UPDATE bos_validation.guard SET form_name=form WHERE form_name=form;
    END IF;
    FOR p IN SELECT * FROM bos_validation.plan WHERE form_name=form AND event IN ('save',occurrence)
             ORDER BY source,rule_id LOOP
        EXECUTE p.predicate INTO invalid USING row_id,p.arguments;
        IF invalid THEN
            RAISE EXCEPTION USING errcode='ZV422', column=p.error_field, message=p.message,
                schema='bos_validation', table=form, detail=row_id::text;
        END IF;
    END LOOP;
END $$;

CREATE FUNCTION bos_validation.queue_row(form text, row_id bigint) RETURNS boolean
LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE check_access boolean;
BEGIN
    SELECT bool_or(reference_checks<>'{}' OR arguments->>'assertion'='attachment_type')
    INTO check_access FROM bos_validation.plan WHERE form_name=form AND event='save' GROUP BY form_name;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    INSERT INTO bos_validation.pending_save VALUES(pg_current_xact_id(),form,row_id,false) ON CONFLICT DO NOTHING;
    IF check_access AND current_setting('bos_validation.track',true)='on' THEN
        INSERT INTO bos_validation.changed_reference VALUES(pg_current_xact_id(),form,row_id) ON CONFLICT DO NOTHING;
        RETURN false;
    END IF;
    -- A caller with its own transaction checks actor access before returning.
    RETURN coalesce(check_access,false);
END $$;

CREATE OR REPLACE FUNCTION bos_validation.after_write() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
    PERFORM bos_validation.queue_row(tg_argv[0],new.id);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION bos_validation.after_change() RETURNS trigger
LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
BEGIN
    INSERT INTO bos_validation.pending_save VALUES(pg_current_xact_id(),tg_table_name,0,true) ON CONFLICT DO NOTHING;
    RETURN NULL;
END $$;

CREATE FUNCTION bos_validation.validate_pending_save() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE p record; invalid boolean;
BEGIN
    IF new.is_observer THEN
        FOR p IN SELECT plan.*,o.scan_sql FROM bos_validation.observer o
                 JOIN bos_validation.plan plan USING(source,rule_id)
                 WHERE o.storage_name=new.name ORDER BY plan.form_name,plan.source,plan.rule_id LOOP
            UPDATE bos_validation.guard SET form_name=p.form_name WHERE form_name=p.form_name;
            EXECUTE p.scan_sql INTO invalid USING p.arguments;
            IF invalid THEN
                RAISE EXCEPTION USING errcode='ZV422', column=p.error_field, message=p.message,
                    schema='bos_validation', table=p.form_name;
            END IF;
        END LOOP;
    ELSE
        PERFORM bos_validation.check_row(new.name,new.row_id,'save');
    END IF;
    DELETE FROM bos_validation.pending_save
        WHERE (xid,name,row_id,is_observer)=(new.xid,new.name,new.row_id,new.is_observer);
    RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER bos_validate_pending_save AFTER INSERT ON bos_validation.pending_save
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION bos_validation.validate_pending_save();

-- Force reconciliation with the candidate even when 1027 already rewrote
-- the published snapshot. The migration and deployment share a transaction.
SELECT set_config('bos_validation.rebuild','on',true);
