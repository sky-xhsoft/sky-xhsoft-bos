-- Retire the teacher sample, including published history. No IDs are allocated.
-- The migration runner executes this file in one transaction under its policy lock.
-- Each catalog has its OWN ownership graph: a draft and an old version can use
-- the same numeric key for different records.
CREATE FUNCTION pg_temp.f4a_form(name text) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT lower(name) IN ('t_subject','t_title','t_teacher','t_teacher_profile','t_teacher_course',
        't_resource','t_course_apply','t_hour_settle','t_control_demo','t_control_pick','t_control_link',
        't_control_profile','t_control_inline_profile')
        OR lower(name) ~ '^t_control_[it]_(b|empty|n|np|ns|y)$'
$$;

-- Actual ownership links, including relations without a PostgreSQL FK.
CREATE TEMP TABLE f4a_edge(child text, field text, parent text) ON COMMIT DROP;
INSERT INTO f4a_edge VALUES
    ('sys_tablecategory','sys_subsystem_id','sys_subsystem'),
    ('sys_accordion','sys_tablecategory_id','sys_tablecategory'),
    ('sys_directory','sys_table_id','sys_table'), ('sys_directory','sys_tablecategory_id','sys_tablecategory'),
    ('bos_lookup','table_id','sys_table'), ('sys_syscommand','id','sys_directory'), ('sys_column','sys_table_id','sys_table'),
    ('sys_action','sys_table_id','sys_table'), ('sys_action','sys_subsystem_id','sys_subsystem'),
    ('sys_action','sys_tablecategory_id','sys_tablecategory'), ('sys_action','sys_accordion_id','sys_accordion'),
    ('sys_tablesql','sys_table_id','sys_table'), ('sys_columnsgrade','sys_table_id','sys_table'),
    ('sys_refbytable','sys_table_id','sys_table'), ('sys_refbytable','sys_refby_table_id','sys_table'),
    ('sys_limitvalue','sys_limitvalue_group_id','sys_limitvalue_group'),
    ('sys_listdataconf','sys_table_id','sys_table'), ('sys_portal','dataconf_id','sys_listdataconf'),
    ('sys_validation_rule','sys_table_id','sys_table'), ('sys_unique_rule','sys_table_id','sys_table'),
    ('au_process','sys_table_id','sys_table'), ('au_process_tpl','sys_table_id','sys_table'),
    ('au_phase','au_process_id','au_process'), ('au_phase_user','au_phase_id','au_phase'),
    ('au_definition_revision','process_id','au_process'),
    ('re_v_cxtab','sys_table_id','sys_table'), ('re_v_cxtab','ba_parent_id','re_v_cxtab'),
    ('re_v_cxtab','re_cxtab_category_id','re_v_cxtab_category'),
    ('re_v_cxtab_category','parent_id','re_v_cxtab_category'),
    ('re_report','sys_table_id','sys_table'), ('re_report','master_template_id','re_report'),
    ('re_print_template','sys_table_id','sys_table'), ('re_print_template','master_template_id','re_print_template'),
    ('re_query','re_cxtab_id','re_v_cxtab'), ('re_cxtab_fact','re_cxtab_id','re_v_cxtab'),
    ('re_cxtab_dimension','re_cxtab_id','re_v_cxtab'), ('re_cxtab_dexp','re_cxtab_id','re_v_cxtab'),
    ('re_cxtab_sql','re_cxtab_id','re_v_cxtab'), ('re_cxtab_jpara','re_cxtab_id','re_v_cxtab'),
    ('re_cxtab_reftable','re_cxtab_id','re_v_cxtab'), ('re_cxtab_reftable','sys_table_id','sys_table'),
    ('bc_ba_template_file','cxtab_id','re_v_cxtab'), ('bc_report_file','report_id','re_report');

CREATE FUNCTION pg_temp.f4a_key(rel text, r jsonb) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE rel WHEN 'bc_ba_template_file' THEN r->>'cxtab_id'
                    WHEN 'bc_report_file' THEN r->>'report_id'
                    WHEN 'bos_lookup' THEN (r->>'table_id')||'/'||(r->>'id')
                    WHEN 'b_display_binding' THEN r->>'table_name'
                    ELSE r->>'id' END
$$;

CREATE TEMP TABLE f4a_relation ON COMMIT DROP AS
    SELECT child AS rel FROM f4a_edge UNION SELECT parent FROM f4a_edge
    UNION SELECT unnest(ARRAY['sys_user_attr','sys_sequence','b_display_binding','sys_option']);
CREATE TEMP TABLE f4a_row(scope bigint, rel text, k text, r jsonb) ON COMMIT DROP;
-- Keep only names and foreign keys while walking the graph, never file contents.
CREATE FUNCTION pg_temp.f4a_identity(rel text, r jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT coalesce(jsonb_object_agg(key,value),'{}') FROM jsonb_each(r)
    WHERE key IN ('name','id','table_name','process_id','cxtab_id','report_id','dataconf_id',
                  'master_template_id','ba_parent_id','parent_id') OR right(key,3)='_id'
$$;
DO $$
DECLARE ns text; item record; cols text;
BEGIN
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        FOR item IN SELECT rel,to_regclass(format('%I.%I',ns,rel)) AS obj FROM f4a_relation LOOP
            CONTINUE WHEN item.obj IS NULL;
            SELECT string_agg(format('%I',attname),',') INTO cols FROM pg_attribute
            WHERE attrelid=item.obj AND attnum>0 AND NOT attisdropped AND
                (attname IN ('id','name','table_name') OR right(attname,3)='_id');
            EXECUTE format('INSERT INTO f4a_row SELECT $1,$2,pg_temp.f4a_key($2,to_jsonb(s)),to_jsonb(s)
                FROM (SELECT %s FROM %s) s',cols,item.obj)
                USING CASE ns WHEN 'public' THEN -1 ELSE -2 END,item.rel;
        END LOOP;
    END LOOP;
END $$;
INSERT INTO f4a_row
SELECT p.version,j.rel,pg_temp.f4a_key(j.rel,e.r),pg_temp.f4a_identity(j.rel,e.r)
FROM public.bos_meta_published p CROSS JOIN LATERAL jsonb_each(snapshot) j(rel,items)
JOIN f4a_relation catalog ON catalog.rel=j.rel CROSS JOIN LATERAL jsonb_array_elements(items) e(r);

CREATE TEMP TABLE f4a_owned(scope bigint,rel text,k text,PRIMARY KEY(scope,rel,k)) ON COMMIT DROP;
WITH RECURSIVE links AS MATERIALIZED (
    SELECT r.scope,e.parent,r.r->>e.field AS parent_key,r.rel,r.k
    FROM f4a_row r JOIN f4a_edge e ON e.child=r.rel WHERE r.r->>e.field IS NOT NULL
), owned(scope,rel,k) AS (
    SELECT scope,rel,k FROM f4a_row r WHERE CASE rel
        WHEN 'sys_table' THEN pg_temp.f4a_form(r.r->>'name')
        WHEN 'sys_subsystem' THEN k='181800' AND (r.r->>'name'='教师管理' OR EXISTS (
            SELECT FROM f4a_row c JOIN f4a_row t ON t.scope=c.scope AND t.rel='sys_table'
                AND t.r->>'sys_tablecategory_id'=c.k AND pg_temp.f4a_form(t.r->>'name')
            WHERE c.scope=r.scope AND c.rel='sys_tablecategory' AND c.r->>'sys_subsystem_id'=r.k))
        WHEN 're_v_cxtab_category' THEN k='179400' AND r.r->>'name'='教师报表'
        WHEN 'sys_sequence' THEN upper(r.r->>'name') IN ('T_TEACHER_NO','T_COURSE_APPLY_NO','T_CONTROL_DEMO_NO')
        WHEN 'sys_user_attr' THEN upper(r.r->>'name')='DEMO_TRUENAME' AND coalesce(r.r->>'sys_org_id','0')='0'
        WHEN 'b_display_binding' THEN pg_temp.f4a_form(k)
        WHEN 'sys_limitvalue_group' THEN k IN ('181980','181981','181982','181983','181984','181985')
            AND EXISTS (SELECT FROM f4a_row t WHERE t.scope=r.scope AND t.rel='sys_subsystem'
                        AND t.k='181800' AND t.r->>'name'='教师管理')
            AND NOT EXISTS (SELECT FROM f4a_row c LEFT JOIN f4a_row t ON t.scope=c.scope AND t.rel='sys_table'
                AND t.k=c.r->>'sys_table_id' WHERE c.scope=r.scope AND c.rel IN ('sys_column','sys_option')
                AND c.r->>'sys_limitvalue_group_id'=r.k AND pg_temp.f4a_form(t.r->>'name') IS NOT TRUE)
        END
    UNION
    SELECT l.scope,l.rel,l.k FROM owned o JOIN links l
        ON (l.scope,l.parent,l.parent_key)=(o.scope,o.rel,o.k)
)
INSERT INTO f4a_owned SELECT * FROM owned;

-- Execution records can outlive their draft and active definition.
CREATE TEMP TABLE f4a_id ON COMMIT DROP AS
SELECT DISTINCT o.rel,o.k FROM f4a_owned o WHERE NOT EXISTS (
    SELECT FROM f4a_row r WHERE r.scope IN (-1,-2) AND (r.rel,r.k)=(o.rel,o.k)
        AND NOT EXISTS (SELECT FROM f4a_owned live WHERE (live.scope,live.rel,live.k)=(r.scope,r.rel,r.k))
);
CREATE UNIQUE INDEX ON f4a_id(rel,k);
CREATE FUNCTION pg_temp.f4a_ids(relation text) RETURNS SETOF bigint LANGUAGE sql STABLE AS $$
    SELECT k::bigint FROM pg_temp.f4a_id WHERE rel=relation
$$;

-- Capture report/list jobs before deleting results, definitions or operations.
CREATE TEMP TABLE f4a_op ON COMMIT DROP AS
SELECT op.id FROM public.a_list_operation op WHERE pg_temp.f4a_form(op.table_name)
    OR EXISTS (SELECT FROM jsonb_path_query(op.payload,'$.**.table') t WHERE pg_temp.f4a_form(t#>>'{}'))
    OR EXISTS (SELECT FROM jsonb_array_elements(nullif(op.payload->'rows','null'::jsonb)) row
        JOIN f4a_id i ON i.rel=lower(op.table_name) AND i.k=row#>>'{record,id}');
CREATE TEMP TABLE f4a_job ON COMMIT DROP AS
SELECT id,instance_id FROM public.bos_c_job_run WHERE
    (handler_key='ba.report' AND params->>'template_id' IN (SELECT k FROM f4a_id WHERE rel='re_v_cxtab'))
    OR (handler_key LIKE 'list.%' AND params->>'operation_id' IN (SELECT id FROM f4a_op))
    OR id IN (SELECT run_id FROM public.bos_ba_report_result WHERE template_id IN (SELECT pg_temp.f4a_ids('re_v_cxtab')));
CREATE TEMP TABLE f4a_instance ON COMMIT DROP AS
SELECT id FROM public.sys_pinstance p WHERE (p.sys_table_id IN (SELECT pg_temp.f4a_ids('sys_table'))
    OR id IN (SELECT instance_id FROM f4a_job))
    AND NOT EXISTS (SELECT FROM public.bos_c_job_run r WHERE r.instance_id=p.id AND r.id NOT IN (SELECT id FROM f4a_job));

CREATE TEMP TABLE f4a_round ON COMMIT DROP AS SELECT id FROM public.d_workflow_round
WHERE pg_temp.f4a_form(document_table) OR process_id IN (SELECT pg_temp.f4a_ids('au_process'));
CREATE TEMP TABLE f4a_phase ON COMMIT DROP AS SELECT id FROM public.au_phaseinstance
WHERE round_id IN (SELECT id FROM f4a_round) OR au_process_id IN (SELECT pg_temp.f4a_ids('au_process'))
    OR au_phase_id IN (SELECT pg_temp.f4a_ids('au_phase'));
CREATE TEMP TABLE f4a_slot ON COMMIT DROP AS SELECT id FROM public.au_pi_user WHERE au_pi_id IN (SELECT id FROM f4a_phase);
CREATE TEMP TABLE f4a_notice ON COMMIT DROP AS SELECT id FROM public.bos_c_notification
WHERE pg_temp.f4a_form(document_table) OR phase_id IN (SELECT id FROM f4a_phase);

DELETE FROM public.bos_notification_read WHERE item_key IN (
    SELECT 'notice:'||id FROM f4a_notice UNION ALL SELECT 'phase:'||id FROM f4a_phase UNION ALL SELECT 'job:'||id FROM f4a_job);
DELETE FROM public.bos_c_notification WHERE id IN (SELECT id FROM f4a_notice);
DELETE FROM public.d_assignment_event WHERE slot_id IN (SELECT id FROM f4a_slot);
DELETE FROM public.au_comments WHERE pg_temp.f4a_form(tablename) OR opinion_id IN (SELECT id FROM f4a_slot);
DELETE FROM public.au_pi_user WHERE id IN (SELECT id FROM f4a_slot);
DELETE FROM public.au_template_operation WHERE template_id IN (SELECT pg_temp.f4a_ids('au_process_tpl'))
    OR result->>'processId' IN (SELECT k FROM f4a_id WHERE rel='au_process');
DELETE FROM public.d_workflow_operation WHERE pg_temp.f4a_form(result->>'table')
    OR result->>'roundId' IN (SELECT id::text FROM f4a_round);
-- Keep unrelated items of a mixed batch and preserve their original order.
WITH batches AS (
    SELECT b.actor_id,b.idempotency_key,jsonb_agg(e.item ORDER BY e.n) FILTER (WHERE NOT
        (coalesce(pg_temp.f4a_form(e.item#>>'{result,table}'),false)
         OR coalesce(e.item->>'phaseId','') IN (SELECT id::text FROM f4a_phase))) AS kept
    FROM public.d_workflow_batch_operation b CROSS JOIN LATERAL jsonb_array_elements(b.result) WITH ORDINALITY e(item,n)
    GROUP BY b.actor_id,b.idempotency_key
), removed AS (
    DELETE FROM public.d_workflow_batch_operation b USING batches d WHERE (b.actor_id,b.idempotency_key)=(d.actor_id,d.idempotency_key)
        AND d.kept IS NULL
)
UPDATE public.d_workflow_batch_operation b SET result=d.kept FROM batches d
WHERE (b.actor_id,b.idempotency_key)=(d.actor_id,d.idempotency_key) AND d.kept IS NOT NULL AND b.result<>d.kept;
DELETE FROM public.d_business_execution WHERE round_id IN (SELECT id FROM f4a_round);
DELETE FROM public.au_process_tpl WHERE id IN (SELECT k::bigint FROM f4a_owned WHERE scope=-1 AND rel='au_process_tpl');
DELETE FROM public.au_phaseinstance WHERE id IN (SELECT id FROM f4a_phase);
DELETE FROM public.d_workflow_round WHERE id IN (SELECT id FROM f4a_round);

DELETE FROM public.sys_pinstance_log WHERE run_id IN (SELECT id FROM f4a_job) OR sys_pinstance_id IN (SELECT id FROM f4a_instance);
DELETE FROM public.sys_pinstance_para WHERE sys_pinstance_id IN (SELECT id FROM f4a_instance);
DELETE FROM public.bos_c_job_log WHERE run_id IN (SELECT id FROM f4a_job);
DELETE FROM public.bos_c_job_attempt WHERE run_id IN (SELECT id FROM f4a_job);
DELETE FROM public.bos_c_job_run WHERE id IN (SELECT id FROM f4a_job); -- also cascades report results
DELETE FROM public.bos_c_request WHERE action='create-instance' AND response#>>'{}' IN (SELECT id::text FROM f4a_instance);
DELETE FROM public.sys_pinstance WHERE id IN (SELECT id FROM f4a_instance);
DELETE FROM public.bos_ba_report_statistics WHERE template_id IN (SELECT pg_temp.f4a_ids('re_v_cxtab'));
DELETE FROM public.ad_user_pref WHERE module='ba.report' AND split_part(name,':',2) IN (SELECT k FROM f4a_id WHERE rel='re_v_cxtab');
DELETE FROM public.a_list_operation WHERE id IN (SELECT id FROM f4a_op); -- cascades attempts
DELETE FROM public.a_list_artifact a WHERE pg_temp.f4a_form(table_name)
    OR EXISTS (SELECT FROM jsonb_array_elements_text(nullif(a.source_query->'ids','null'::jsonb)) record_id
        JOIN f4a_id i ON i.rel=lower(a.table_name) AND i.k=record_id);
DELETE FROM public.a_export_preset WHERE pg_temp.f4a_form(table_name);
DELETE FROM public.a_print_preference WHERE pg_temp.f4a_form(table_name);
DELETE FROM public.bos_default_view WHERE pg_temp.f4a_form(table_name);
DELETE FROM public.bos_user_view WHERE pg_temp.f4a_form(table_name);
DELETE FROM public.bos_favorite WHERE pg_temp.f4a_form(table_name)
    OR table_name IN (SELECT 'ba_report_'||k FROM f4a_id WHERE rel='re_v_cxtab');
DELETE FROM public.ad_user_pref WHERE module='t_menu_favorite' AND (pg_temp.f4a_form(name)
    OR name IN (SELECT 'ba_report_'||k FROM f4a_id WHERE rel='re_v_cxtab'));
DELETE FROM public.b_groupperm WHERE sys_directory_id IN (SELECT pg_temp.f4a_ids('sys_directory'));
DELETE FROM public.bos_group_permission WHERE pg_temp.f4a_form(table_name)
    OR table_name IN (SELECT 'ba_report_'||k FROM f4a_id WHERE rel='re_v_cxtab');
DELETE FROM public.w_reference_link WHERE target_table_id IN (SELECT pg_temp.f4a_ids('sys_table'));
DELETE FROM public.w_reference_set WHERE column_id IN (SELECT pg_temp.f4a_ids('sys_column'));
DELETE FROM public.b_sequence_request WHERE sequence_id IN (SELECT pg_temp.f4a_ids('sys_sequence'));
DELETE FROM public.bos_form_sharing_history WHERE sys_table_id IN (SELECT pg_temp.f4a_ids('sys_table'));
DELETE FROM public.bos_form_upgrade_property p USING f4a_id i WHERE (p.relation_name,p.record_id::text)=(i.rel,i.k);
DELETE FROM public.bos_form_upgrade p USING f4a_id i WHERE (p.relation_name,p.record_id::text)=(i.rel,i.k);
DELETE FROM bos_legacy.dispatch_state WHERE pg_temp.f4a_form(table_name);
DELETE FROM bos_legacy.dispatch_outbox WHERE pg_temp.f4a_form(table_name);
DELETE FROM bos_legacy.r_refby_imported WHERE sys_table_id IN (SELECT pg_temp.f4a_ids('sys_table'))
    OR sys_refby_table_id IN (SELECT pg_temp.f4a_ids('sys_table'));
DELETE FROM bos_legacy.seed_tombstone t USING f4a_id i WHERE (t.relation_name,t.record_id::text)=(i.rel,i.k);
DELETE FROM bos_legacy.r_metadata_applied WHERE name IN ('cx3-6-control-demo-all','cx2-6-legend-select','cx14-teacher-reports','cx3-5-one-to-one','cx3-8-inline-one-to-one');
DELETE FROM public.bos_migration WHERE name='sample_teacher_v1';

-- Empty means ALL subsystems. A nonempty list with no names keeps a formerly
-- teacher-only user restricted after their sole menu has gone away.
UPDATE public.bos_user u SET subsystems=coalesce((SELECT string_agg(x,',' ORDER BY ord)
    FROM unnest(string_to_array(u.subsystems,',')) WITH ORDINALITY s(x,ord)
    WHERE btrim(x) NOT IN ('教师管理','')),',')
WHERE EXISTS (SELECT FROM unnest(string_to_array(u.subsystems,',')) x WHERE btrim(x)='教师管理')
    AND EXISTS (SELECT FROM f4a_id WHERE rel='sys_subsystem');

-- Receipts have no action ID. On a running instance the audit and receipt
-- share a transaction. A dump loses that association. Authenticate ambiguous
-- restored responses by recomputing the producer's exact request digest
-- (catalog.ExecuteAction), including the old AD_ACTION invocation context.
CREATE TEMP TABLE f4a_receipt_balance ON COMMIT DROP AS
SELECT actor_id,count(*) FILTER (WHERE target_id NOT IN (SELECT pg_temp.f4a_ids('sys_action'))) AS other_actions
FROM public.b_audit a WHERE operation='action' GROUP BY actor_id
HAVING bool_or(target_id IN (SELECT pg_temp.f4a_ids('sys_action')))
    AND count(*)=(SELECT count(*) FROM public.b_action_request r WHERE r.user_id=a.actor_id);
CREATE TEMP TABLE f4a_invocation ON COMMIT DROP AS
SELECT DISTINCT a.actor_id,a.target_id AS action_id,a.details->>'count' AS selected,lower(t.r->>'name') AS form
FROM public.b_audit a JOIN f4a_owned o ON o.rel='sys_action' AND o.k=a.target_id::text
JOIN f4a_row c USING(scope,rel,k) JOIN f4a_row t ON t.scope=c.scope AND t.rel='sys_table' AND t.k=c.r->>'sys_table_id'
WHERE a.operation='action' AND EXISTS (SELECT FROM f4a_id i WHERE i.rel=o.rel AND i.k=o.k);
CREATE TEMP TABLE f4a_selection(form text, ids text, PRIMARY KEY(form,ids)) ON COMMIT DROP;
DO $$
DECLARE subject record;
BEGIN
    FOR subject IN SELECT DISTINCT form FROM f4a_invocation WHERE selected='1' AND pg_temp.f4a_form(form) LOOP
        IF to_regclass(format('public.%I',subject.form)) IS NOT NULL THEN
            EXECUTE format('INSERT INTO f4a_selection SELECT $1,json_build_array(id)::text FROM public.%I',
                subject.form) USING subject.form;
        END IF;
    END LOOP;
END $$;
INSERT INTO f4a_selection SELECT n.form,json_build_array(a.id)::text
FROM public.sys_action a CROSS JOIN (VALUES ('ad_action'),('sys_action')) n(form)
WHERE EXISTS (SELECT FROM f4a_invocation WHERE selected='1');
WITH inputs AS MATERIALIZED (
    SELECT DISTINCT a.actor_id,a.action_id,f.form,ids.v AS ids
    FROM f4a_invocation a CROSS JOIN LATERAL (VALUES(a.form),('ad_action'),('sys_action')) f(form)
    CROSS JOIN LATERAL (SELECT unnest(ARRAY['null','[]']) WHERE a.selected='0'
        UNION ALL SELECT s.ids FROM f4a_selection s WHERE a.selected='1' AND s.form=f.form) ids(v)
)
DELETE FROM public.b_action_request r WHERE
    EXISTS (SELECT FROM public.b_audit a WHERE a.operation='action' AND a.actor_id=r.user_id AND a.xmin=r.xmin
        AND a.target_id IN (SELECT pg_temp.f4a_ids('sys_action'))
        AND NOT EXISTS (SELECT FROM public.b_audit other WHERE other.operation='action' AND other.actor_id=r.user_id
            AND other.xmin=r.xmin AND other.target_id NOT IN (SELECT pg_temp.f4a_ids('sys_action'))))
    OR EXISTS (SELECT FROM inputs i CROSS JOIN unnest(ARRAY['true','false']) confirmed
        CROSS JOIN unnest(ARRAY['null','{}']) params WHERE i.actor_id=r.user_id
        AND r.payload_hash=encode(sha256(convert_to(format(
            '{"Table":%s,"Action":%s,"Input":{"ids":%s,"request_key":%s,"confirmed":%s,"parameters":%s}}',
            to_json(i.form),i.action_id,i.ids,to_json(r.request_key),confirmed,params),'UTF8')),'hex'))
    OR (EXISTS (SELECT FROM f4a_id WHERE rel='sys_action') AND
        (r.result::text ~* '\m(t_teacher(_course|_profile)?|t_subject|t_resource|t_title|t_course_apply|t_hour_settle|t_control_(demo|pick|link|profile|inline_profile|[it]_(b|n|np|ns|y|empty)))\M'
         OR r.result->>'target' LIKE 'https://example.com/teacher?%'
         OR r.result->>'target' ~ '您正在查看教师 [0-9]+'
         OR r.result->>'message' ~ '（T[0-9]+）：[0-9]+ 个班，周课时|^已重算.*周课时（返回码'));
-- For a complete ledger, refuse to commit if generic receipts cannot be
-- attributed (e.g. a historical multi-selection whose records are gone).
DO $$
BEGIN
    IF EXISTS (SELECT FROM f4a_receipt_balance b WHERE other_actions <
        (SELECT count(*) FROM public.b_action_request r WHERE r.user_id=b.actor_id)) THEN
        RAISE EXCEPTION '1027: unresolved teacher action receipts; review actor audit and request provenance';
    END IF;
END $$;
DELETE FROM public.b_audit a WHERE pg_temp.f4a_form(split_part(operation,':',2))
    OR (operation='action' AND target_id IN (SELECT pg_temp.f4a_ids('sys_action')))
    OR (split_part(operation,':',1) IN ('save','delete','active') AND EXISTS
        (SELECT FROM f4a_id i WHERE i.rel=split_part(a.operation,':',2) AND i.k=a.target_id::text));
DELETE FROM public.w_object_log l WHERE table_id IN (SELECT pg_temp.f4a_ids('sys_table'))
    OR EXISTS (SELECT FROM public.sys_table t JOIN f4a_id i ON i.rel=lower(t.name)
        WHERE t.id=l.table_id AND i.k=l.object_id::text);

-- Discover upload URLs while teacher data still exists. Use both draft and
-- published field definitions, including logical forms' underlying tables.
CREATE TEMP TABLE f4a_file_field(relation regclass,field name,teacher boolean,
    PRIMARY KEY(relation,field,teacher)) ON COMMIT DROP;
DO $$
DECLARE ns text;
BEGIN
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        CONTINUE WHEN to_regclass(format('%I.sys_column',ns)) IS NULL;
        EXECUTE format($s$
            INSERT INTO f4a_file_field SELECT DISTINCT p.oid,a.attname,pg_temp.f4a_form(p.relname)
            FROM %1$I.sys_column c JOIN %1$I.sys_table t ON t.id=c.sys_table_id
            LEFT JOIN %1$I.sys_table base ON base.id=t.realtable_id
            JOIN pg_class p ON p.relname IN (lower(t.name),lower(base.name)) AND p.relkind IN ('r','p','v')
                AND p.relnamespace IN ('public'::regnamespace,to_regnamespace('bos_meta_runtime'))
            JOIN pg_attribute a ON a.attrelid=p.oid AND a.attname=lower(c.dbname) AND a.attnum>0 AND NOT a.attisdropped
            WHERE lower(c.displaytype) IN ('image','obj_image','file','obj_file','richtext') ON CONFLICT DO NOTHING$s$,ns);
    END LOOP;
END $$;
CREATE TEMP TABLE f4a_upload(id text PRIMARY KEY) ON COMMIT DROP;
DO $$
DECLARE f record;
BEGIN
    FOR f IN SELECT * FROM f4a_file_field WHERE teacher LOOP
        EXECUTE format($s$INSERT INTO f4a_upload
            SELECT DISTINCT m[1] FROM %s CROSS JOIN LATERAL
                regexp_matches(%I::text,'/api/files/([0-9a-f]{32})(?![0-9a-f])','g') m
            ON CONFLICT DO NOTHING$s$,f.relation,f.field);
    END LOOP;
END $$;

-- Rewrite just the affected arrays in their own version; retain every version
-- and the order and JSON of each surviving row, including unpublished changes
-- that were never present in another version.
CREATE TEMP TABLE f4a_active ON COMMIT DROP AS
SELECT version FROM public.bos_meta_published ORDER BY version DESC LIMIT 1;
WITH changed AS (
    SELECT DISTINCT scope,rel FROM f4a_owned WHERE scope>=0
), arrays AS (
    SELECT c.scope,c.rel,coalesce((
        SELECT jsonb_agg(e.r ORDER BY e.ord) FROM jsonb_array_elements(p.snapshot->c.rel) WITH ORDINALITY e(r,ord)
        WHERE NOT EXISTS (SELECT FROM f4a_owned o WHERE (o.scope,o.rel,o.k)=(c.scope,c.rel,pg_temp.f4a_key(c.rel,e.r)))
    ),'[]'::jsonb) AS items FROM changed c JOIN public.bos_meta_published p ON p.version=c.scope
), patches AS (
    SELECT scope,jsonb_object_agg(rel,items) AS patch FROM arrays GROUP BY scope
)
UPDATE public.bos_meta_published p SET snapshot=p.snapshot||patch FROM patches WHERE version=scope;

-- Children before parents, with the existing deferrable table/column/directory
-- cycle checked again by the migration runner at the end of the file.
SET CONSTRAINTS ALL DEFERRED;
DO $$
DECLARE ns text; target_rel text; scope_id bigint; key_column text;
BEGIN
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        scope_id := CASE ns WHEN 'public' THEN -1 ELSE -2 END;
        FOREACH target_rel IN ARRAY ARRAY[
            'bc_report_file','bc_ba_template_file','re_cxtab_reftable','re_cxtab_sql','re_cxtab_dexp',
            're_cxtab_dimension','re_cxtab_fact','re_cxtab_jpara','re_query','re_v_cxtab','re_report',
            're_print_template','re_v_cxtab_category','au_definition_revision','au_process_tpl','au_phase_user',
            'au_phase','au_process','sys_portal','sys_listdataconf','sys_validation_rule','sys_unique_rule',
            'sys_refbytable','sys_action','sys_tablesql','sys_columnsgrade','sys_syscommand','sys_directory',
            'bos_lookup','sys_column','sys_table','sys_accordion','sys_tablecategory','sys_subsystem','sys_limitvalue',
            'sys_limitvalue_group','sys_sequence','sys_user_attr','b_display_binding'
        ] LOOP
            CONTINUE WHEN NOT EXISTS (SELECT FROM f4a_owned o WHERE o.scope=scope_id AND o.rel=target_rel);
            CONTINUE WHEN ns='public' AND target_rel='sys_syscommand'; -- view over sys_directory
            IF target_rel='bos_lookup' THEN
                EXECUTE format('DELETE FROM %I.bos_lookup t USING f4a_owned o
                    WHERE o.scope=$1 AND o.rel=$2 AND o.k=concat(t.table_id,''/'',t.id)',ns)
                    USING scope_id,target_rel;
                CONTINUE;
            END IF;
            key_column := CASE target_rel WHEN 'bc_report_file' THEN 'report_id' WHEN 'bc_ba_template_file' THEN 'cxtab_id'
                WHEN 'b_display_binding' THEN 'table_name' ELSE 'id' END;
            EXECUTE format('DELETE FROM %I.%I t USING f4a_owned o WHERE o.scope=$1 AND o.rel=$2 AND t.%I::text=o.k',
                ns,target_rel,key_column) USING scope_id,target_rel;
        END LOOP;
    END LOOP;
    IF to_regclass('bos_meta_state.sys_sequence') IS NOT NULL THEN
        DELETE FROM bos_meta_state.sys_sequence WHERE id IN (SELECT pg_temp.f4a_ids('sys_sequence'));
    END IF;
END $$;

DO $$
DECLARE f record; tables text; version_id bigint;
BEGIN
    FOR f IN SELECT * FROM f4a_file_field WHERE NOT teacher LOOP
        EXIT WHEN NOT EXISTS (SELECT FROM f4a_upload);
        EXECUTE format($s$DELETE FROM f4a_upload u WHERE EXISTS
            (SELECT FROM %s WHERE %I::text ~ ('/api/files/'||u.id||'([^0-9a-f]|$)'))$s$,f.relation,f.field);
    END LOOP;
    DELETE FROM public.bos_upload_file WHERE id IN (SELECT id FROM f4a_upload);

    FOR f IN SELECT p.oid::regprocedure AS routine,p.proname,n.nspname FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
        WHERE (n.nspname='public' AND p.proname ~ '^(t_teacher_|t_control_demo_|t_course_apply_|t_sp_|t_hour_settle_submit$|t_control_demounsubmit$)')
           OR (n.nspname='bos_legacy' AND p.proname IN ('cx14_teacher_reports','cx2_legend_select',
                'cx3_control_demo_all','cx3_control_inline_one_to_one','cx3_teacher_one_to_one',
                't_teacher_controls','t_teacher_demo') AND
                (p.proname<>'cx2_legend_select' OR EXISTS (SELECT FROM f4a_owned WHERE rel='sys_table')
                 OR to_regclass('public.t_control_demo') IS NOT NULL))
    LOOP
        DELETE FROM bos_legacy.callback WHERE lower(fn) IN (f.proname, f.nspname||'.'||f.proname);
        EXECUTE format('DROP FUNCTION %s',f.routine);
    END LOOP;
    SELECT string_agg(format('public.%I',relname),',') INTO tables FROM pg_class
    WHERE relnamespace='public'::regnamespace AND relkind IN ('r','p') AND pg_temp.f4a_form(relname);
    IF tables IS NOT NULL THEN
        EXECUTE 'DROP TABLE '||tables; -- RESTRICT. Internal FKs and owned identity sequences go together.
    END IF;
    -- A previously partially removed installation may contain detached sequences.
    FOR f IN SELECT oid::regclass AS seq FROM pg_class WHERE relnamespace='public'::regnamespace
        AND relkind='S' AND right(relname,7)='_id_seq' AND pg_temp.f4a_form(left(relname,-7))
    LOOP
        EXECUTE format('DROP SEQUENCE %s',f.seq);
    END LOOP;
    IF EXISTS (SELECT FROM f4a_owned WHERE scope=(SELECT version FROM f4a_active)) THEN
        INSERT INTO public.bos_meta_published(snapshot,publisher,change_summary)
        SELECT snapshot,'deployment',(SELECT jsonb_object_agg(rel,jsonb_build_object('added',0,'changed',0,'deleted',n))
            FROM (SELECT CASE WHEN rel IN ('sys_table','sys_column','sys_refbytable','sys_action') THEN rel ELSE 'other' END AS rel,
                  count(*) n FROM f4a_owned WHERE scope=p.version GROUP BY 1) counts)
        FROM public.bos_meta_published p JOIN f4a_active USING(version) RETURNING version INTO version_id;
        UPDATE public.b_policy_state SET policy_version=policy_version+1,schema_version=schema_version+1,
            context_version=context_version+1 WHERE id=1;
        PERFORM pg_notify('bos_meta_published',version_id::text);
    END IF;
END $$;
SET CONSTRAINTS ALL IMMEDIATE;

DROP TABLE f4a_active,f4a_upload,f4a_file_field,f4a_notice,f4a_slot,f4a_phase,f4a_round,
    f4a_receipt_balance,f4a_invocation,f4a_selection,f4a_instance,f4a_job,f4a_op,f4a_owned,f4a_row,f4a_relation,f4a_edge;
DROP FUNCTION pg_temp.f4a_ids(text),pg_temp.f4a_identity(text,jsonb),pg_temp.f4a_key(text,jsonb),pg_temp.f4a_form(text);
DROP TABLE f4a_id;
