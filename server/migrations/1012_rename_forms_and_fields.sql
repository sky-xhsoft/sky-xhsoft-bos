-- R-4, including F1–F5. Source: docs/history/p/reports/B1-rename-map.json.
-- store.Migrate owns the transaction (including the deployment publication).
-- For manual application use psql --single-transaction, after taking a backup.
-- No system IDs allocated. Stable relation/attribute IDs, grants and references
-- survive RENAME. The runtime and state schemas may not exist before first seed.
CREATE TEMP TABLE b2_forms (old_name text PRIMARY KEY, new_name text UNIQUE NOT NULL)
ON COMMIT DROP;
INSERT INTO b2_forms VALUES
    ('a_announcement', 'sys_announcement'),
    ('a_portal', 'sys_portal'),
    ('a_print_template', 're_print_template'),
    ('ad_accordion', 'sys_accordion'),
    ('ad_action', 'sys_action'),
    ('ad_column', 'sys_column'),
    ('ad_columnsgrade', 'sys_columnsgrade'),
    ('ad_cxtab_dexp', 're_cxtab_dexp'),
    ('ad_cxtab_dimension', 're_cxtab_dimension'),
    ('ad_cxtab_fact', 're_cxtab_fact'),
    ('ad_cxtab_jpara', 're_cxtab_jpara'),
    ('ad_cxtab_reftable', 're_cxtab_reftable'),
    ('ad_cxtab_sql', 're_cxtab_sql'),
    ('ad_limitvalue', 'sys_limitvalue'),
    ('ad_limitvalue_group', 'sys_limitvalue_group'),
    ('ad_listdataconf', 'sys_listdataconf'),
    ('ad_listuiconf', 'sys_listuiconf'),
    ('ad_objuiconf', 'sys_objuiconf'),
    ('ad_option', 'sys_option'),
    ('ad_org', 'sys_org'),
    ('ad_param', 'sys_param'),
    ('ad_pinstance', 'sys_pinstance'),
    ('ad_pinstance_log', 'sys_pinstance_log'),
    ('ad_pinstance_para', 'sys_pinstance_para'),
    ('ad_process', 'sys_process'),
    ('ad_process_para', 'sys_process_para'),
    ('ad_processqueue', 'sys_processqueue'),
    ('ad_query', 're_query'),
    ('ad_refbytable', 'sys_refbytable'),
    ('ad_report', 're_report'),
    ('ad_sequence', 'sys_sequence'),
    ('ad_subsystem', 'sys_subsystem'),
    ('ad_syscommand', 'sys_syscommand'),
    ('ad_table', 'sys_table'),
    ('ad_tablecategory', 'sys_tablecategory'),
    ('ad_tablesql', 'sys_tablesql'),
    ('ad_trigger', 'sys_trigger'),
    ('ad_user_attr', 'sys_user_attr'),
    ('ad_v_cxtab', 're_v_cxtab'),
    ('ad_v_cxtab_category', 're_v_cxtab_category'),
    ('ad_v_param', 'sys_v_param'),
    ('directory', 'sys_directory'),
    ('dw_tools', 'sys_dw_tools'),
    ('groups', 'sys_groups'),
    ('u_comments', 'au_comments'),
    ('u_message', 'sys_message'),
    ('u_message_addr', 'sys_message_addr'),
    ('u_notice2', 'sys_notice2'),
    ('users', 'sys_users');

CREATE TEMP TABLE b2_fields (old_name text PRIMARY KEY, new_name text NOT NULL)
ON COMMIT DROP;
INSERT INTO b2_fields VALUES
    ('ad_accordion_id', 'sys_accordion_id'),
    ('ad_accordion_img', 'sys_accordion_img'),
    ('ad_client_id', 'sys_client_id'),
    ('ad_column1_id', 'sys_column1_id'),
    ('ad_column2_id', 'sys_column2_id'),
    ('ad_column3_id', 'sys_column3_id'),
    ('ad_column_cxtabinst_id', 'sys_column_cxtabinst_id'),
    ('ad_column_id', 'sys_column_id'),
    ('ad_cube_id', 're_cube_id'),
    ('ad_cxtab_category_id', 're_cxtab_category_id'),
    ('ad_cxtab_id', 're_cxtab_id'),
    ('ad_limitvalue_group_id', 'sys_limitvalue_group_id'),
    ('ad_monitor_id', 'sys_monitor_id'),
    ('ad_objuiconf_id', 'sys_objuiconf_id'),
    ('ad_org_id', 'sys_org_id'),
    ('ad_pi_column_id', 'sys_pi_column_id'),
    ('ad_pinstance_id', 'sys_pinstance_id'),
    ('ad_process_id', 'sys_process_id'),
    ('ad_processqueue_id', 'sys_processqueue_id'),
    ('ad_refby_column_id', 'sys_refby_column_id'),
    ('ad_refby_table_id', 'sys_refby_table_id'),
    ('ad_subsystem_id', 'sys_subsystem_id'),
    ('ad_table_id', 'sys_table_id'),
    ('ad_tablecategory_id', 'sys_tablecategory_id'),
    ('ad_trigger_id', 'sys_trigger_id'),
    ('ad_user_id', 'sys_user_id'),
    ('directory_id', 'sys_directory_id'),
    ('dw_img', 'sys_dw_img'),
    ('dw_link', 'sys_dw_link'),
    ('u_message_id', 'sys_message_id'),
    ('u_recipient_id', 'sys_recipient_id');

-- These spellings occur on the listed B1 relations, including storage behind
-- the user/group views and the legacy imported relation. Runtime copies inherit
-- the same names. A site's additional F1/F4 fields are resolved below.
CREATE TEMP TABLE b2_column_list (relation_name text PRIMARY KEY, columns_list text NOT NULL)
ON COMMIT DROP;
INSERT INTO b2_column_list VALUES
    ('a_announcement', 'ad_client_id'),
    ('a_print_template', 'ad_table_id'),
    ('ad_accordion', 'ad_client_id ad_org_id ad_tablecategory_id'),
    ('ad_action', 'ad_accordion_id ad_subsystem_id ad_table_id ad_tablecategory_id'),
    ('ad_column', 'ad_limitvalue_group_id ad_table_id'),
    ('ad_columnsgrade', 'ad_client_id ad_column_id ad_org_id ad_table_id'),
    ('ad_cxtab_dexp', 'ad_client_id ad_cxtab_id ad_org_id'),
    ('ad_cxtab_dimension', 'ad_client_id ad_cxtab_id ad_org_id'),
    ('ad_cxtab_fact', 'ad_client_id ad_column_id ad_cxtab_id ad_org_id'),
    ('ad_cxtab_jpara', 'ad_client_id ad_column_id ad_cxtab_id ad_org_id'),
    ('ad_cxtab_reftable', 'ad_client_id ad_cxtab_id ad_org_id ad_table_id'),
    ('ad_cxtab_sql', 'ad_client_id ad_cxtab_id ad_org_id'),
    ('ad_limitvalue', 'ad_limitvalue_group_id'),
    ('ad_listdataconf', 'ad_table_id'),
    ('ad_option', 'ad_client_id ad_column_id ad_limitvalue_group_id ad_org_id'),
    ('ad_org', 'ad_client_id ad_org_id'),
    ('ad_param', 'ad_client_id ad_org_id'),
    ('ad_pinstance', 'ad_client_id ad_org_id ad_process_id ad_processqueue_id ad_table_id ad_user_id'),
    ('ad_pinstance_log', 'ad_client_id ad_org_id ad_pinstance_id'),
    ('ad_pinstance_para', 'ad_client_id ad_org_id ad_pinstance_id'),
    ('ad_process', 'ad_client_id ad_org_id'),
    ('ad_process_para', 'ad_client_id ad_column_id ad_limitvalue_group_id ad_org_id ad_process_id'),
    ('ad_processqueue', 'ad_client_id ad_org_id ad_trigger_id'),
    ('ad_query', 'ad_client_id ad_cube_id ad_cxtab_id ad_org_id'),
    ('ad_refbytable', 'ad_client_id ad_refby_column_id ad_refby_table_id ad_table_id'),
    ('ad_report', 'ad_client_id ad_org_id ad_table_id'),
    ('ad_sequence', 'ad_client_id ad_org_id'),
    ('ad_syscommand', 'ad_tablecategory_id'),
    ('ad_table', 'ad_accordion_id ad_accordion_img ad_objuiconf_id ad_tablecategory_id directory_id'),
    ('ad_tablecategory', 'ad_subsystem_id'),
    ('ad_tablesql', 'ad_table_id'),
    ('ad_trigger', 'ad_client_id ad_org_id'),
    ('ad_user_attr', 'ad_org_id'),
    ('ad_user_pref', 'ad_user_id'),
    ('ad_v_cxtab', 'ad_client_id ad_column_cxtabinst_id ad_cxtab_category_id ad_org_id ad_pi_column_id ad_process_id ad_processqueue_id ad_table_id'),
    ('ad_v_cxtab_category', 'ad_client_id ad_org_id'),
    ('ad_v_param', 'ad_client_id ad_org_id'),
    ('au_phase', 'ad_client_id ad_column1_id ad_column2_id ad_column3_id ad_org_id'),
    ('au_phase_user', 'ad_client_id ad_org_id ad_user_id'),
    ('au_pi_user', 'ad_client_id ad_org_id ad_user_id'),
    ('au_process', 'ad_client_id ad_org_id ad_table_id'),
    ('au_process_tpl', 'ad_client_id ad_column1_id ad_column2_id ad_column3_id ad_org_id ad_table_id'),
    ('b_groupperm', 'directory_id'),
    ('bos_group', 'ad_client_id'),
    ('bos_meta_subject', 'ad_client_id ad_org_id'),
    ('bos_upload_file', 'ad_client_id'),
    ('bos_user', 'ad_client_id ad_org_id'),
    ('directory', 'ad_table_id ad_tablecategory_id'),
    ('dw_tools', 'ad_client_id ad_org_id dw_img dw_link'),
    ('groups', 'ad_client_id'),
    ('r_refby_imported', 'ad_refby_table_id ad_table_id'),
    ('u_comments', 'ad_client_id ad_org_id'),
    ('u_message', 'ad_client_id ad_monitor_id ad_org_id'),
    ('u_message_addr', 'ad_client_id ad_org_id u_message_id u_recipient_id'),
    ('u_notice2', 'ad_client_id ad_org_id'),
    ('users', 'ad_client_id ad_org_id');

-- Keep only the field/ref pairs which B1 actually found dangling. Include the
-- older deployment pair for 1305; its repaired reference to 187913 never matches.
CREATE TEMP TABLE b2_dangling (id bigint, old_ref bigint, PRIMARY KEY(id, old_ref))
ON COMMIT DROP;
INSERT INTO b2_dangling VALUES
    (101, 76),
    (188, 76),
    (1304, 14),
    (1305, 76),
    (1319, 490),
    (4448, 14),
    (4476, 14),
    (10408, 14060),
    (11707, 14),
    (11708, 76),
    (11727, 14),
    (11728, 76),
    (11758, 14),
    (11759, 76),
    (22243, 14),
    (22244, 76),
    (23113, 22167),
    (24009, 20533),
    (24730, 14546),
    (25290, 20473),
    (25305, 20473),
    (33010, 14546),
    (60177, 60162),
    (62176, 20448),
    (62691, 14),
    (62692, 76),
    (62695, 62696),
    (62718, 14),
    (62719, 76),
    (62730, 62734),
    (63267, 14),
    (63268, 76),
    (63283, 15697),
    (67414, 14),
    (67415, 76),
    (67422, 67953),
    (67423, 67628),
    (98157, 14),
    (98158, 76),
    (109666, 14),
    (109667, 76),
    (131018, 15697),
    (131040, 15632),
    (131102, 15632),
    (170002, 14),
    (170003, 76),
    (170102, 14),
    (170103, 76),
    (170202, 14),
    (170203, 76),
    (170302, 14),
    (170303, 76),
    (170402, 14),
    (170403, 76),
    (170502, 14),
    (170503, 76),
    (170602, 14),
    (170603, 76),
    (170652, 14),
    (170653, 76),
    (170702, 14),
    (170703, 76);

-- Named 1011 functions, including functions installed by the first publish and
-- the short-lived A3/O1 hooks that only exist before that seed.
CREATE TEMP TABLE b2_functions (signature text PRIMARY KEY) ON COMMIT DROP;
INSERT INTO b2_functions VALUES
    ('bos_legacy.a3_link_announcement_audit_users()'),
    ('bos_legacy.ad_column_acm(bigint, boolean)'),
    ('bos_legacy.ad_column_bd(bigint)'),
    ('bos_legacy.ad_column_check_ondelete(bigint)'),
    ('bos_legacy.ad_columnsgrade_ac(bigint)'),
    ('bos_legacy.ad_columnsgrade_sync(bigint, bigint)'),
    ('bos_legacy.ad_limitvalue_group_bd(bigint)'),
    ('bos_legacy.ad_sequence_bd(bigint)'),
    ('bos_legacy.ad_table_ac(bigint)'),
    ('bos_legacy.ad_table_am(bigint)'),
    ('bos_legacy.ad_table_bd(bigint)'),
    ('bos_legacy.b_seed_demo_actions()'),
    ('bos_legacy.bb_check_real_chain()'),
    ('bos_legacy.bc_metadata()'),
    ('bos_legacy.bu_users()'),
    ('bos_legacy.callback_name(text, text)'),
    ('bos_legacy.check_org_parent()'),
    ('bos_legacy.cx13_report_analysis()'),
    ('bos_legacy.cx14_report_fields()'),
    ('bos_legacy.cx14_report_navigation()'),
    ('bos_legacy.cx14_teacher_reports(bytea, bytea, bytea)'),
    ('bos_legacy.cx20_report_maintenance()'),
    ('bos_legacy.cx2_ad_table_relations()'),
    ('bos_legacy.cx2_legend_select()'),
    ('bos_legacy.cx3_control_demo_all()'),
    ('bos_legacy.cx3_control_inline_one_to_one()'),
    ('bos_legacy.cx3_refby_modes()'),
    ('bos_legacy.cx3_teacher_one_to_one()'),
    ('bos_legacy.d_document_state(text, bigint)'),
    ('bos_legacy.guard_seed_identity()'),
    ('bos_legacy.list_option_style_demo()'),
    ('bos_legacy.maintain_column_name()'),
    ('bos_legacy.o1_link_user_org()'),
    ('bos_legacy.r_apply_legacy_display()'),
    ('bos_legacy.r_apply_legacy_metadata()'),
    ('bos_legacy.r_apply_menu_structure()'),
    ('bos_legacy.r_move_report_directory()'),
    ('bos_legacy.r_refby_legacy_inlinemode()'),
    ('bos_legacy.r_seed_legacy_actions()'),
    ('bos_legacy.r_sync_refbytable()'),
    ('bos_legacy.rename_column_names()'),
    ('bos_legacy.t_teacher_controls()'),
    ('bos_legacy.t_teacher_demo()'),
    ('bos_legacy.users_ac(bigint)'),
    ('bos_legacy.z_apply_decisions()'),
    ('bos_legacy.z_backfill_ad_table()'),
    ('bos_legacy.z_enable_callbacks()'),
    ('bos_meta_state.sync_ad_processqueue()'),
    ('bos_meta_state.sync_ad_sequence()'),
    ('public.ba_definition_changed()'),
    ('public.ba_definition_guard()'),
    ('public.ba_secondary_guard()');

-- Freeze field ownership and ref_column_id while deriving site-specific names.
LOCK TABLE public.ad_table, public.ad_column IN SHARE ROW EXCLUSIVE MODE;
DO $$ BEGIN
    IF to_regclass('bos_meta_runtime.ad_column') IS NOT NULL THEN
        LOCK TABLE bos_meta_runtime.ad_table, bos_meta_runtime.ad_column IN SHARE ROW EXCLUSIVE MODE;
    END IF;
END $$;

-- Resolve the concrete relation OIDs before any name changes. The two state
-- relations contain live data and must keep their OIDs (and their sync triggers).
CREATE TEMP TABLE b2_relations ON COMMIT DROP AS
SELECT c.oid, n.nspname AS ns, c.relname AS old_name, f.new_name, c.relkind
FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
JOIN b2_forms f ON f.old_name=c.relname
WHERE n.nspname IN ('public','bos_meta_runtime')
   OR (n.nspname='bos_meta_state' AND c.relname IN ('ad_sequence','ad_processqueue'));

CREATE TEMP TABLE b2_columns (rel oid, old_name text, new_name text, PRIMARY KEY(rel,old_name))
ON COMMIT DROP;
INSERT INTO b2_columns
SELECT c.oid, a.attname, f.new_name
FROM b2_column_list l CROSS JOIN LATERAL string_to_table(l.columns_list,' ') k
JOIN b2_fields f ON f.old_name=k
JOIN pg_attribute a ON a.attname=k AND a.attnum>0 AND NOT a.attisdropped
JOIN pg_class c ON c.oid=a.attrelid
JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE c.relname=l.relation_name AND c.relkind IN ('r','v','p')
  AND CASE WHEN c.relname='r_refby_imported' THEN n.nspname='bos_legacy'
           ELSE n.nspname IN ('public','bos_meta_runtime') END;

-- Resolve both layers against the same physical storage before deciding F1.
-- Keep decisions are evidence too: a draft may have removed an active FK.
CREATE TEMP TABLE b2_form_storage (
    ns text, form_id bigint, form_name text, storage_name text, PRIMARY KEY(ns,form_id)
) ON COMMIT DROP;
CREATE TEMP TABLE b2_definitions (
    ns text, form_name text, storage_name text, field_id bigint, old_name text,
    ref_id bigint, ref_form text, new_name text
) ON COMMIT DROP;
DO $$
DECLARE ns text; conflicts text;
BEGIN
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        CONTINUE WHEN to_regclass(format('%I.ad_column', ns)) IS NULL;
        EXECUTE format($q$
            WITH RECURSIVE forms AS (
                SELECT id,lower(name) AS form_name,lower(name) AS storage_name
                FROM %1$I.ad_table WHERE realtable_id IS NULL
                UNION ALL
                SELECT child.id,lower(child.name),parent.storage_name
                FROM %1$I.ad_table child JOIN forms parent ON parent.id=child.realtable_id
            )
            INSERT INTO b2_form_storage SELECT $1,id,form_name,storage_name FROM forms$q$,ns) USING ns;

        EXECUTE format($q$
            INSERT INTO b2_definitions
            SELECT $1,t.form_name,t.storage_name,c.id,lower(c.dbname),c.ref_column_id,target.name,
                   CASE WHEN lower(c.dbname) IN ('ad_client_id','ad_org_id','ad_user_id')
                             OR lower(c.dbname)=ANY(string_to_array(l.columns_list,' '))
                        THEN k.new_name
                        WHEN f.old_name=lower(target.name) THEN f.new_name||'_id'
                        ELSE lower(c.dbname) END
            FROM %1$I.ad_column c JOIN b2_form_storage t ON t.ns=$1 AND t.form_id=c.ad_table_id
            LEFT JOIN %1$I.ad_column dest ON dest.id=c.ref_column_id
            LEFT JOIN %1$I.ad_table target ON target.id=dest.ad_table_id
            LEFT JOIN b2_fields k ON k.old_name=lower(c.dbname)
            LEFT JOIN b2_forms f ON f.old_name||'_id'=lower(c.dbname)
            LEFT JOIN b2_column_list l ON l.relation_name=t.storage_name
            WHERE k.old_name IS NOT NULL OR f.old_name IS NOT NULL$q$,ns) USING ns;
    END LOOP;

    SELECT string_agg(format('%I.%I: %s',storage_name,old_name,definitions),E'\n' ORDER BY storage_name,old_name)
    INTO conflicts FROM (
        SELECT storage_name,old_name,string_agg(format('%s.%s field_id=%s ref_column_id=%s target=%s => %s',
            d.ns,form_name,field_id,coalesce(ref_id::text,'NULL'),coalesce(ref_form,'NULL'),new_name),
            '; ' ORDER BY d.ns,form_name,field_id) AS definitions
        FROM b2_definitions d GROUP BY storage_name,old_name
        HAVING count(DISTINCT new_name)>1
    ) ambiguous;
    IF conflicts IS NOT NULL THEN
        RAISE EXCEPTION '1012: conflicting F1 definitions:%', E'\n'||conflicts;
    END IF;
END $$;

CREATE TEMP TABLE b2_decisions ON COMMIT DROP AS
SELECT DISTINCT storage_name,old_name,new_name FROM b2_definitions;
INSERT INTO b2_fields
SELECT DISTINCT old_name,new_name FROM b2_decisions WHERE old_name<>new_name
ON CONFLICT DO NOTHING;

-- Include unregistered F4 columns, both physical projections and logical views.
INSERT INTO b2_columns
SELECT DISTINCT r.oid,a.attname,coalesce(d.new_name,f.new_name)
FROM b2_form_storage t JOIN pg_class r ON r.relname IN (t.form_name,t.storage_name)
JOIN pg_namespace n ON n.oid=r.relnamespace AND n.nspname IN ('public','bos_meta_runtime')
JOIN pg_attribute a ON a.attrelid=r.oid AND a.attnum>0 AND NOT a.attisdropped
LEFT JOIN b2_decisions d ON d.storage_name=t.storage_name AND d.old_name=a.attname
LEFT JOIN b2_fields f ON f.old_name=a.attname AND f.old_name IN ('ad_client_id','ad_org_id','ad_user_id')
WHERE r.relkind IN ('r','p','v') AND coalesce(d.new_name,f.new_name)<>a.attname
ON CONFLICT DO NOTHING;

-- A view keeps its trigger bindings, but PG does not rebind NEW/OLD or dynamic
-- SQL inside customer trigger functions. Report every matching trigger before DDL.
DO $$
DECLARE hazards text;
BEGIN
    SELECT string_agg(format('%s trigger %I, function %s, columns %s',rel::regclass,tgname,
                             tgfoid::regprocedure,cols),E'\n' ORDER BY rel,tgname)
    INTO hazards FROM (
        SELECT v.oid AS rel,t.tgname,t.tgfoid,string_agg(b.old_name,', ' ORDER BY b.old_name) AS cols
        FROM pg_class v JOIN pg_trigger t ON t.tgrelid=v.oid AND NOT t.tgisinternal
        JOIN pg_proc p ON p.oid=t.tgfoid
        JOIN b2_fields b ON p.prosrc COLLATE "C" ~* ('\m'||b.old_name||'\M')
        WHERE v.relkind='v' AND (v.oid IN (SELECT oid FROM b2_relations) OR v.oid IN (SELECT rel FROM b2_columns))
          AND NOT EXISTS (SELECT FROM b2_functions f WHERE to_regprocedure(f.signature)=p.oid)
        GROUP BY v.oid,t.tgname,t.tgfoid
    ) affected;
    IF hazards IS NOT NULL THEN
        RAISE EXCEPTION '1012: review custom view triggers before renaming columns:%', E'\n'||hazards;
    END IF;
END $$;

-- Live grants use the published directory's master form, falling back to the
-- draft before first publication. Apply that form's field decisions to its AST.
CREATE TEMP TABLE b2_grant_forms ON COMMIT DROP AS
SELECT id,ad_table_id AS form_id,'public'::text AS ns FROM public.directory;
DO $$ BEGIN
    IF to_regclass('bos_meta_runtime.directory') IS NOT NULL THEN
        UPDATE b2_grant_forms g SET form_id=d.ad_table_id,ns='bos_meta_runtime'
        FROM bos_meta_runtime.directory d WHERE g.id=d.id;
        INSERT INTO b2_grant_forms
        SELECT d.id,d.ad_table_id,'bos_meta_runtime' FROM bos_meta_runtime.directory d
        WHERE NOT EXISTS (SELECT FROM b2_grant_forms g WHERE g.id=d.id);
    END IF;
END $$;

-- Substitution applies to complete identifiers. SQL names are lower-case and
-- metadata names are usually upper-case. The original JSP and security module
-- routes and workflow's "users" collection are independent contracts.
CREATE TEMP TABLE b2_dictionary ON COMMIT DROP AS
SELECT jsonb_object_agg(old_name,new_name) AS words,
       '\m(' || string_agg(old_name,'|' ORDER BY old_name) || ')\M' AS pattern
FROM (SELECT * FROM b2_forms UNION ALL SELECT * FROM b2_fields) m;

CREATE FUNCTION pg_temp.b2_text(src text, words jsonb, pattern text, identifiers_only boolean DEFAULT false)
RETURNS text LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE token text; dest text; expr text;
BEGIN
    FOR token IN SELECT DISTINCT hit[1] FROM regexp_matches(src COLLATE "C",pattern,'gi') hit LOOP
        IF identifiers_only AND token<>upper(token) AND strpos(token,'_')=0 THEN CONTINUE; END IF;
        dest := words->>lower(token);
        IF dest IS NULL THEN CONTINUE; END IF;
        IF token=upper(token) THEN dest:=upper(dest); END IF;
        expr := '\m'||token||'\M';
        IF lower(token) IN ('users','groups','directory') THEN
            expr := '(?<!/b/)(?<!/b/security/)'||expr||'(?!/permission_copy\.jsp|"[[:space:]]*:)';
        END IF;
        src := regexp_replace(src COLLATE "C",expr,dest,'g');
    END LOOP;
    RETURN src;
END $$;

DO $$
DECLARE r record; kind text; opts text;
BEGIN
    FOR r IN SELECT * FROM b2_relations ORDER BY relkind='v', ns, old_name LOOP
        kind:=CASE WHEN r.relkind='v' THEN 'VIEW' ELSE 'TABLE' END;
        EXECUTE format('ALTER %s %I.%I RENAME TO %I',kind,r.ns,r.old_name,r.new_name);
        IF r.ns='bos_meta_state' THEN
            EXECUTE format('ALTER INDEX IF EXISTS %I.%I RENAME TO %I',r.ns,
                           r.old_name||'_state_id',r.new_name||'_state_id');
        END IF;
    END LOOP;
    -- Match published.Install's index names to avoid indexing the same column twice.
    FOR r IN SELECT n.nspname,idx.relname AS idx_name,
                    coalesce(f.new_name,c.relname)||'_'||coalesce(k.new_name,a.attname)||'_published_idx' AS new_idx
             FROM pg_index i JOIN pg_class idx ON idx.oid=i.indexrelid
             JOIN pg_class c ON c.oid=i.indrelid JOIN pg_namespace n ON n.oid=c.relnamespace
             JOIN pg_attribute a ON a.attrelid=c.oid AND a.attnum=i.indkey[0]
             LEFT JOIN b2_relations f ON f.oid=c.oid
             LEFT JOIN b2_columns k ON k.rel=c.oid AND k.old_name=a.attname
             WHERE n.nspname='bos_meta_runtime' AND i.indnatts=1 AND a.attname IN ('id','ad_table_id')
               AND idx.relname=coalesce(f.old_name,c.relname)||'_'||a.attname||'_published_idx'
               AND (f.oid IS NOT NULL OR k.rel IS NOT NULL) LOOP
        EXECUTE format('ALTER INDEX %I.%I RENAME TO %I',r.nspname,r.idx_name,r.new_idx);
    END LOOP;
    FOR r IN SELECT b.*,c.relkind FROM b2_columns b JOIN pg_class c ON c.oid=b.rel
             ORDER BY c.relkind='v',b.rel,b.old_name LOOP
        kind:=CASE WHEN r.relkind='v' THEN 'VIEW' ELSE 'TABLE' END;
        EXECUTE format('ALTER %s %s RENAME COLUMN %I TO %I',kind,r.rel::regclass,r.old_name,r.new_name);
    END LOOP;
    -- Each B1 view reads a base table. Deparse after *all* base and output
    -- renames. OR REPLACE preserves ACLs, column grants, rules, INSTEAD OF
    -- triggers and downstream views; pass reloptions to preserve CHECK OPTION.
    FOR r IN SELECT c.oid,c.reloptions FROM pg_class c
             WHERE c.relkind='v' AND (c.oid IN (SELECT oid FROM b2_relations)
                                      OR c.oid IN (SELECT rel FROM b2_columns)) LOOP
        opts:=coalesce(' WITH ('||array_to_string(r.reloptions,', ')||')','');
        EXECUTE format('CREATE OR REPLACE VIEW %s%s AS %s',r.oid::regclass,opts,pg_get_viewdef(r.oid));
    END LOOP;
END $$;

-- Keep original callback implementation symbols and Oracle provenance. New
-- implicitly derived registration keys dispatch to the same vetted bigint fn.
INSERT INTO bos_legacy.callback(name,fn,source_lines,source_sha256,note)
SELECT upper(f.new_name)||'_'||ev,c.fn,c.source_lines,c.source_sha256,c.note
FROM b2_forms f CROSS JOIN unnest(ARRAY['AC','AM','BD']) ev
JOIN bos_legacy.callback c ON true
WHERE c.name=upper(f.old_name)||'_'||ev;

DO $$
DECLARE r record; dict record; body text; ddl text; dest text;
BEGIN
    SELECT * INTO STRICT dict FROM b2_dictionary;
    FOR r IN SELECT p.oid,p.proname,p.prosrc,n.nspname
             FROM b2_functions f JOIN pg_proc p ON p.oid=to_regprocedure(f.signature)
             JOIN pg_namespace n ON n.oid=p.pronamespace LOOP
        IF r.nspname='bos_meta_state' THEN
            SELECT 'sync_'||new_name INTO STRICT dest FROM b2_forms WHERE 'sync_'||old_name=r.proname;
            EXECUTE format('ALTER FUNCTION %s RENAME TO %I',r.oid::regprocedure,dest);
        END IF;
        body:=pg_temp.b2_text(r.prosrc,dict.words,dict.pattern);
        ddl:=pg_get_functiondef(r.oid);
        EXECUTE replace(ddl,r.prosrc,body);
    END LOOP;
END $$;

-- Only properties that represent configuration, SQL, keys or references. Do not
-- rewrite messages, credentials, workflow participants, record values or binary
-- downloads just because their contents happen to spell a form name.
CREATE TEMP TABLE b2_properties (relation_name text PRIMARY KEY, properties text NOT NULL)
ON COMMIT DROP;
INSERT INTO b2_properties VALUES
    ('sys_table', 'name filter url props bos_layouts bos_tabs'),
    ('sys_column', 'name dbname bos_source filter defaultvalue props comments interpreter'),
    ('sys_action', 'filter scripts'),
    ('sys_directory', 'url'),
    ('sys_syscommand', 'url'),
    ('sys_subsystem', 'url mlink'),
    ('sys_tablecategory', 'url'),
    ('sys_tablesql', 'sql_create sql_drop last_execution'),
    ('sys_user_attr', 'value'),
    ('ad_user_pref', 'module value'),
    ('sys_listdataconf', 'mainurl filter columnmasks'),
    ('sys_listuiconf', 'moreurl sampleurl columnlengths'),
    ('sys_objuiconf', 'tableparamname pkparamname'),
    ('sys_refbytable', 'filter'),
    ('re_v_cxtab', 'filter ba_options sampleurl'),
    ('re_cxtab_dimension', 'columnlink measure_order'),
    ('re_cxtab_fact', 'userfact valuename'),
    ('re_cxtab_jpara', 'defaultvalue'),
    ('re_cxtab_sql', 'insert_sql'),
    ('re_cxtab_dexp', 'e_sql'),
    ('re_query', 'query queryparam ba_definition'),
    ('re_print_template', 'columns previewurl fileurl'),
    ('re_report', 'fileurl'),
    ('bc_report_file', 'content'),
    ('bc_ba_template_file', 'content'),
    ('au_phase', 'filterobj userfilter succ_program fail_program timeout_program'),
    ('au_phase_user', 'userlink'),
    ('au_process', 'filterobj'),
    ('au_process_tpl', 'filterobj userfilter userlink'),
    ('au_definition_revision', 'snapshot'),
    ('au_phaseinstance', 'definition'),
    ('au_comments', 'tablename descriptionurl'),
    ('d_workflow_round', 'document_table snapshot'),
    ('bos_c_notification', 'document_table payload'),
    ('bos_c_job_run', 'spec_snapshot params'),
    ('bos_favorite', 'table_name'),
    ('bos_user_view', 'table_name config'),
    ('bos_meta_shared_view', 'table_name config'),
    ('bos_group_permission', 'table_name'),
    ('bos_default_view', 'table_name'),
    ('b_groupperm', 'sqlfilter fkfilters'),
    ('b_action_request', 'result'),
    ('b_audit', 'operation details'),
    ('b_display_binding', 'table_name'),
    ('a_print_preference', 'table_name'),
    ('a_export_preset', 'table_name columns'),
    ('a_list_artifact', 'table_name columns source_query'),
    ('a_list_operation', 'table_name payload'),
    ('a_home_layout', 'components'),
    ('dispatch_outbox', 'table_name'),
    ('dispatch_state', 'table_name'),
    ('r_refby_imported', 'foreign_key'),
    ('seed_tombstone', 'relation_name'),
    ('callback', 'note');

-- Lex the supported legacy condition syntax (security.conditionToken). A quoted
-- $variable$ is bound by the compiler too; other single-quoted tokens are data.
CREATE FUNCTION pg_temp.b2_scope_sql(src text, words jsonb, pattern text)
RETURNS text LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT coalesce(string_agg(CASE
        WHEN lower(token) IN ('$ad_client_id$','$ad_org_id$',
                              '''$ad_client_id$''','''$ad_org_id$''')
            THEN pg_temp.b2_text(token,words,pattern)
        WHEN left(token,1) IN ('''','$') THEN token
        WHEN left(token,1)='"' AND NOT words ? lower(trim(both '"' FROM token)) THEN token
        ELSE pg_temp.b2_text(token,words,pattern) END,'' ORDER BY ord),'')
    FROM regexp_matches(src COLLATE "C",
        $token$('(?:[^']|'')*'|"(?:[^"]|"")*"|\$[A-Za-z_][A-Za-z0-9_]*\$|[A-Za-z0-9_]+|.)$token$,'g')
        WITH ORDINALITY AS matches(parts,ord)
    CROSS JOIN LATERAL (SELECT parts[1] AS token) piece
$$;

-- security.Scope carries identifiers in field (the qualifier for kind=sql),
-- SQL and record contexts. Keep values, ops, context names and extension
-- properties intact; only terms and the fkfilters array contain child scopes.
CREATE FUNCTION pg_temp.b2_scope(doc jsonb, words jsonb, pattern text)
RETURNS jsonb LANGUAGE plpgsql STABLE STRICT AS $$
DECLARE children jsonb;
BEGIN
    IF jsonb_typeof(doc)='array' THEN
        SELECT coalesce(jsonb_agg(pg_temp.b2_scope(e,words,pattern) ORDER BY ord),'[]')
        INTO children FROM jsonb_array_elements(doc) WITH ORDINALITY a(e,ord);
        RETURN children;
    END IF;
    IF doc->>'kind' IN ('and','or','not') AND jsonb_typeof(doc->'terms')='array' THEN
        RETURN jsonb_set(doc,'{terms}',pg_temp.b2_scope(doc->'terms',words,pattern));
    END IF;
    IF (doc->>'kind'='predicate' AND EXISTS (SELECT FROM b2_fields WHERE old_name=lower(doc->>'field'))) OR
       (doc->>'kind'='sql' AND EXISTS (SELECT FROM b2_forms WHERE old_name=lower(doc->>'field'))) THEN
        doc:=jsonb_set(doc,'{field}',to_jsonb(pg_temp.b2_text(doc->>'field',words,pattern)));
    END IF;
    IF doc->>'kind'='predicate' AND EXISTS
        (SELECT FROM b2_fields WHERE 'record.'||old_name=lower(doc->>'context')) THEN
        doc:=jsonb_set(doc,'{context}',to_jsonb(pg_temp.b2_text(doc->>'context',words,pattern)));
    END IF;
    IF doc->>'kind'='sql' AND jsonb_typeof(doc->'sql')='string' THEN
        doc:=jsonb_set(doc,'{sql}',to_jsonb(pg_temp.b2_scope_sql(doc->>'sql',words,pattern)));
    END IF;
    RETURN doc;
END $$;

-- Values beneath these list-plan properties are frozen business inputs. Rename
-- their field keys, keeping cell values byte-for-byte. Workflow "users" is an
-- array of assignments. Neither it nor UI labels are relation identifiers.
CREATE FUNCTION pg_temp.b2_json(doc jsonb, words jsonb, pattern text, prop text,
    audit boolean DEFAULT false, identifiers_only boolean DEFAULT false)
RETURNS jsonb LANGUAGE plpgsql STABLE STRICT AS $$
DECLARE kv record; k text; v jsonb; result jsonb;
BEGIN
    IF prop IN ('sqlfilter','fkfilters','scope','scope_before','scope_after','fkfilters_before','fkfilters_after') THEN
        RETURN pg_temp.b2_scope(doc,words,pattern);
    END IF;
    IF lower(prop)='filter' THEN
        IF jsonb_typeof(doc)='object' AND doc ? 'kind' THEN
            RETURN pg_temp.b2_scope(doc,words,pattern);
        ELSIF jsonb_typeof(doc)='string' THEN
            IF ltrim(doc#>>'{}') LIKE '{%' AND pg_input_is_valid(doc#>>'{}','jsonb') THEN
                v:=(doc#>>'{}')::jsonb;
                IF v ? 'kind' THEN
                    result:=pg_temp.b2_scope(v,words,pattern);
                    IF result=v THEN RETURN doc; END IF;
                    RETURN to_jsonb(result::text);
                END IF;
            ELSE
                RETURN to_jsonb(pg_temp.b2_scope_sql(doc#>>'{}',words,pattern));
            END IF;
        END IF;
    END IF;
    IF jsonb_typeof(doc)='object' THEN
        result:='{}';
        FOR kv IN SELECT * FROM jsonb_each(doc) LOOP
            k:=kv.key;
            IF k NOT IN ('users','groups','directory') AND NOT (audit AND k='directory_id') THEN
                k:=pg_temp.b2_text(k,words,pattern);
            END IF;
            IF result ? k THEN RAISE EXCEPTION '1012: JSON field collision at %',k; END IF;
            IF prop IN ('draft','values','link_sources','exact','filter_values') OR
               kv.key IN ('label','description','title','value','d','error','message') THEN
                v:=kv.value;
            ELSE
                v:=pg_temp.b2_json(kv.value,words,pattern,
                    CASE WHEN kv.key='filter' AND prop IN ('query','source_query') THEN 'filter_values' ELSE kv.key END,
                    audit,identifiers_only);
            END IF;
            result:=result||jsonb_build_object(k,v);
        END LOOP;
        RETURN result;
    ELSIF jsonb_typeof(doc)='array' THEN
        SELECT coalesce(jsonb_agg(pg_temp.b2_json(e,words,pattern,prop,audit,identifiers_only) ORDER BY ord),'[]')
        INTO result FROM jsonb_array_elements(doc) WITH ORDINALITY a(e,ord);
        RETURN result;
    ELSIF jsonb_typeof(doc)='string' THEN
        RETURN to_jsonb(pg_temp.b2_text(doc#>>'{}',words,pattern,identifiers_only));
    END IF;
    RETURN doc;
END $$;

-- Apply the same property rules to stored publications and their live projections.
-- PostgreSQL encodes bytea in captured rows as hex; process only known text
-- templates and preserve the exact bytes of untouched and binary files.
CREATE FUNCTION pg_temp.b2_value(rel text, prop text, val jsonb, filename text, words jsonb, pattern text)
RETURNS jsonb LANGUAGE plpgsql STABLE AS $$
DECLARE raw text; rewritten text; identifiers_only boolean;
BEGIN
    IF val IS NULL OR val='null' THEN RETURN val; END IF;
    IF prop='content' THEN
        IF filename !~* '\.(jrxml|xml|sql|json|txt)$' OR filename IS NULL THEN RETURN val; END IF;
        BEGIN
            raw:=convert_from((val#>>'{}')::bytea,'UTF8');
        EXCEPTION WHEN character_not_in_repertoire OR untranslatable_character THEN
            RETURN val;
        END;
        rewritten:=pg_temp.b2_text(raw,words,pattern);
        IF rewritten=raw THEN RETURN val; END IF;
        RETURN to_jsonb(convert_to(rewritten,'UTF8'));
    END IF;
    IF val::text COLLATE "C" !~* pattern THEN RETURN val; END IF;
    -- Prose and property values can contain English words that also name forms.
    -- Structural keys, field names and executable SQL use the regular rules.
    identifiers_only:=(rel='sys_column' AND prop IN ('comments','name','defaultvalue','props'))
        OR (rel='sys_table' AND prop='props');
    IF lower(prop)='filter' OR jsonb_typeof(val) IN ('object','array') THEN
        RETURN pg_temp.b2_json(val,words,pattern,prop,rel='b_audit' AND prop='details',identifiers_only);
    END IF;
    IF jsonb_typeof(val)='string' THEN
        RETURN to_jsonb(pg_temp.b2_text(val#>>'{}',words,pattern,identifiers_only));
    END IF;
    RETURN val;
END $$;

-- A customer can have enabled an unregistered public callback under the old
-- default <FORM>_<EVENT>. Pin that specific implementation before changing NAME.
CREATE FUNCTION pg_temp.b2_pin_callbacks(row_data jsonb)
RETURNS jsonb LANGUAGE plpgsql STABLE AS $$
DECLARE ev text; old_key text;
BEGIN
    FOREACH ev IN ARRAY ARRAY['ac','am','bd'] LOOP
        IF row_data->>('has_trig_'||ev)='Y' AND nullif(btrim(row_data->>('trig_'||ev)),'') IS NULL THEN
            old_key:=upper(row_data->>'name')||'_'||upper(ev);
            IF bos_legacy.configured_callback(old_key) IS NOT NULL AND
               NOT EXISTS (SELECT FROM bos_legacy.callback WHERE name=old_key) THEN
                row_data:=jsonb_set(row_data,ARRAY['trig_'||ev],to_jsonb(old_key));
            END IF;
        END IF;
    END LOOP;
    RETURN row_data;
END $$;

-- Preserve site-defined fields which happen to use a B1 spelling on a different
-- form (e.g. DW_IMG). Their form-local keys are not F1/F4 or listed B1 columns.
CREATE TEMP TABLE b2_storage_words ON COMMIT DROP AS
SELECT c.storage_name,d.words-array_agg(c.old_name) AS words
FROM b2_decisions c CROSS JOIN b2_dictionary d
WHERE c.old_name=c.new_name AND d.words ? c.old_name GROUP BY c.storage_name,d.words;

CREATE TEMP TABLE b2_local_words ON COMMIT DROP AS
SELECT t.ns,t.form_id,t.form_name,w.words FROM b2_form_storage t JOIN b2_storage_words w USING(storage_name);

DO $$
DECLARE ns text; conflict text;
BEGIN
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        CONTINUE WHEN to_regclass(format('%I.sys_column',ns)) IS NULL;
        -- Logical/virtual names have no physical index to report a collision.
        EXECUTE format($q$
            SELECT upper(t.name) FROM %1$I.sys_table t JOIN b2_forms f ON lower(t.name)=f.new_name
            WHERE EXISTS (SELECT FROM %1$I.sys_table src WHERE lower(src.name)=f.old_name) LIMIT 1$q$,ns)
            INTO conflict;
        IF conflict IS NOT NULL THEN RAISE EXCEPTION '1012: form name already in use: %.%',ns,conflict; END IF;
        EXECUTE format($q$
            SELECT candidate FROM (
                SELECT c.sys_table_id,lower(c.dbname) AS original,
                       lower(pg_temp.b2_text(c.dbname,coalesce(l.words,d.words),d.pattern)) AS candidate
                FROM %1$I.sys_column c CROSS JOIN b2_dictionary d
                LEFT JOIN b2_local_words l ON l.ns=$1 AND l.form_id=c.sys_table_id
            ) names GROUP BY sys_table_id,candidate HAVING count(DISTINCT original)>1 LIMIT 1$q$,ns)
            INTO conflict USING ns;
        IF conflict IS NOT NULL THEN RAISE EXCEPTION '1012: field name already in use: %.%',ns,conflict; END IF;
    END LOOP;
END $$;

-- For a publication, transform relation keys and row keys structurally. Filter
-- dangling references against that version's own column IDs, including versions
-- where a now-deleted destination was still valid. Preserve row array order.
CREATE FUNCTION pg_temp.b2_snapshot(doc jsonb, words jsonb, pattern text)
RETURNS jsonb LANGUAGE plpgsql STABLE AS $$
DECLARE part record; kv record; row_data jsonb; rows_out jsonb[]; row_out jsonb;
        result jsonb:='{}'; new_relation text; props text[]; keys jsonb; dest text;
        val jsonb; local_words jsonb; field_ids jsonb; form_words jsonb;
BEGIN
    SELECT coalesce(jsonb_object_agg(e->>'id',true),'{}') INTO field_ids
    FROM jsonb_array_elements(doc->'ad_column') e;
    -- A historical logical form may have a different ID or only exist in this version.
    WITH RECURSIVE forms AS (
        SELECT (r->>'id')::bigint AS id,lower(r->>'name') AS name,(r->>'realtable_id')::bigint AS parent
        FROM jsonb_array_elements(doc->'ad_table') r
    ), storage AS (
        SELECT id,name FROM forms WHERE parent IS NULL
        UNION ALL SELECT f.id,s.name FROM forms f JOIN storage s ON s.id=f.parent
    )
    SELECT jsonb_object_agg(s.id,w.words) INTO form_words
    FROM storage s JOIN b2_storage_words w ON w.storage_name=s.name;
    FOR part IN SELECT * FROM jsonb_each(doc) LOOP
        new_relation:=coalesce(words->>part.key,part.key);
        IF result ? new_relation THEN RAISE EXCEPTION '1012: snapshot relation collision at %',new_relation; END IF;
        SELECT string_to_array(properties,' ') INTO props FROM b2_properties WHERE relation_name=new_relation;
        SELECT jsonb_object_agg(old_name,new_name) INTO keys FROM b2_columns
        WHERE b2_columns.rel=to_regclass(format('public.%I',new_relation));
        rows_out:='{}';
        FOR row_data IN SELECT * FROM jsonb_array_elements(part.value) LOOP
            local_words:=words;
            IF new_relation='sys_table' OR row_data ? 'ad_table_id' THEN
                local_words:=coalesce(form_words->(CASE WHEN new_relation='sys_table' THEN row_data->>'id'
                                                        ELSE row_data->>'ad_table_id' END),words);
            END IF;
            IF new_relation='sys_table' AND words ? lower(row_data->>'name') THEN row_data:=pg_temp.b2_pin_callbacks(row_data); END IF;
            IF new_relation='sys_column' AND NOT field_ids ? (row_data->>'ref_column_id') AND EXISTS
                (SELECT FROM b2_dangling WHERE id=(row_data->>'id')::bigint AND old_ref=(row_data->>'ref_column_id')::bigint) THEN
                row_data:=jsonb_set(row_data,'{ref_column_id}','null');
            END IF;
            row_out:=row_data;
            FOR kv IN SELECT * FROM jsonb_each(row_data) WHERE key=ANY(props) OR keys ? key LOOP
                dest:=coalesce(keys->>kv.key,kv.key);
                IF dest<>kv.key THEN
                    IF row_data ? dest THEN RAISE EXCEPTION '1012: snapshot field collision at %.%',new_relation,dest; END IF;
                    row_out:=row_out-kv.key;
                END IF;
                val:=kv.value;
                IF kv.key=ANY(props) THEN
                    val:=pg_temp.b2_value(new_relation,kv.key,val,row_data->>'filename',local_words,pattern);
                END IF;
                row_out:=jsonb_set(row_out,ARRAY[dest],val);
            END LOOP;
            rows_out:=array_append(rows_out,row_out);
        END LOOP;
        result:=result||jsonb_build_object(new_relation,rows_out);
    END LOOP;
    RETURN result;
END $$;

-- Keep user triggers (including custom replica/always modes) attached. A
-- spelling change must not fire callbacks, advance BA revisions or sync leases.
-- FK and constraint triggers remain active throughout.
CREATE TEMP TABLE b2_previous_publication ON COMMIT DROP AS
SELECT version,snapshot FROM public.bos_meta_published ORDER BY version DESC LIMIT 1;

CREATE TEMP TABLE b2_triggers ON COMMIT DROP AS
SELECT t.tgrelid AS rel,t.tgname,t.tgenabled
FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid
JOIN pg_namespace n ON n.oid=c.relnamespace
JOIN b2_properties p ON p.relation_name=c.relname
WHERE n.nspname IN ('public','bos_meta_runtime','bos_legacy') AND c.relkind IN ('r','p')
  AND NOT t.tgisinternal AND t.tgconstraint=0 AND t.tgenabled<>'D' AND (t.tgtype::int & 16)<>0;

DO $$
DECLARE t record; ns text; r record; dict record; expr text; join_local text;
        filename text; wordmap text; ev text;
BEGIN
    SELECT * INTO STRICT dict FROM b2_dictionary;
    FOR t IN SELECT * FROM b2_triggers ORDER BY rel,tgname LOOP
        EXECUTE format('ALTER TABLE %s DISABLE TRIGGER %I',t.rel::regclass,t.tgname);
    END LOOP;
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        CONTINUE WHEN to_regclass(format('%I.sys_column',ns)) IS NULL;
        EXECUTE format($q$
            UPDATE %1$I.sys_column c SET ref_column_id=NULL FROM b2_dangling d
            WHERE (c.id,c.ref_column_id)=(d.id,d.old_ref)
              AND NOT EXISTS (SELECT FROM %1$I.sys_column dst WHERE dst.id=c.ref_column_id)$q$,ns);
        FOREACH ev IN ARRAY ARRAY['ac','am','bd'] LOOP
            EXECUTE format($q$
                UPDATE %1$I.sys_table t SET %2$I=upper(t.name)||'_'||$1
                FROM b2_forms f WHERE f.old_name=lower(t.name) AND t.%3$I='Y'
                  AND nullif(btrim(t.%2$I),'') IS NULL
                  AND bos_legacy.configured_callback(upper(t.name)||'_'||$1) IS NOT NULL
                  AND NOT EXISTS (SELECT FROM bos_legacy.callback WHERE name=upper(t.name)||'_'||$1)$q$,
                ns,'trig_'||ev,'has_trig_'||ev) USING upper(ev);
        END LOOP;
    END LOOP;

    FOR r IN
        SELECT c.oid,c.relname,n.nspname,a.attname,format_type(a.atttypid,a.atttypmod) AS typ
        FROM b2_properties p JOIN pg_class c ON c.relname=p.relation_name AND c.relkind IN ('r','p')
        JOIN pg_namespace n ON n.oid=c.relnamespace
        CROSS JOIN LATERAL string_to_table(p.properties,' ') k
        JOIN pg_attribute a ON a.attname=k AND a.attnum>0 AND NOT a.attisdropped
        WHERE a.attrelid=c.oid AND CASE WHEN p.relation_name IN
            ('dispatch_outbox','dispatch_state','r_refby_imported','seed_tombstone','callback')
            THEN n.nspname='bos_legacy' ELSE n.nspname IN ('public','bos_meta_runtime') END
        ORDER BY n.nspname,c.relname,a.attnum
    LOOP
        join_local:=''; wordmap:='$1'; filename:='NULL';
        IF r.relname='b_groupperm' THEN
            join_local:=' LEFT JOIN b2_grant_forms g ON g.id=t.sys_directory_id
                LEFT JOIN b2_local_words l ON l.ns=g.ns AND l.form_id=g.form_id';
            wordmap:='coalesce(l.words,$1)';
        ELSIF r.relname='sys_table' OR EXISTS (SELECT FROM pg_attribute WHERE attrelid=r.oid AND attname='sys_table_id' AND NOT attisdropped) THEN
            join_local:=format(' LEFT JOIN b2_local_words l ON l.ns=%L AND l.form_id=t.%I',
                     r.nspname,CASE WHEN r.relname='sys_table' THEN 'id' ELSE 'sys_table_id' END);
            wordmap:='coalesce(l.words,$1)';
        ELSIF r.attname<>'table_name' AND EXISTS (
            SELECT FROM pg_attribute WHERE attrelid=r.oid AND attname='table_name' AND NOT attisdropped) THEN
            -- Preferences can belong to a site form with a deliberately unchanged field.
            join_local:=' LEFT JOIN b2_local_words l ON l.ns=''public'' AND
                lower(t.table_name) IN (l.form_name,$1->>l.form_name)';
            wordmap:='coalesce(l.words,$1)';
        END IF;
        IF r.attname='content' THEN filename:='t.filename'; END IF;
        expr:=format('pg_temp.b2_value(%L,%L,to_jsonb(t.%I),%s,%s,$2)',
                     r.relname,r.attname,r.attname,filename,wordmap);
        IF r.typ NOT IN ('json','jsonb') THEN expr:='('||expr||' #>> ''{}'')'; END IF;
        EXECUTE format('WITH changes AS MATERIALIZED
            (SELECT t.ctid,%s::%s AS value FROM %s t %s WHERE %s)
            UPDATE %s t SET %I=c.value FROM changes c
            WHERE t.ctid=c.ctid AND t.%I IS DISTINCT FROM c.value',
            expr,r.typ,r.oid::regclass,join_local,
            CASE WHEN r.attname='content' THEN 't.filename ~* ''\.(jrxml|xml|sql|json|txt)$'''
                 ELSE format('t.%I::text COLLATE "C" ~* $2',r.attname) END,
            r.oid::regclass,r.attname,r.attname) USING dict.words,dict.pattern;
    END LOOP;
    UPDATE public.bos_meta_published SET
        snapshot=pg_temp.b2_snapshot(snapshot,dict.words,dict.pattern),
        change_summary=pg_temp.b2_json(change_summary,dict.words,dict.pattern,'change_summary');

    SET CONSTRAINTS ALL IMMEDIATE;
    FOR t IN SELECT * FROM b2_triggers ORDER BY rel,tgname LOOP
        EXECUTE format('ALTER TABLE %s ENABLE %s TRIGGER %I',t.rel::regclass,
            CASE t.tgenabled WHEN 'R' THEN 'REPLICA' WHEN 'A' THEN 'ALWAYS' ELSE '' END,t.tgname);
    END LOOP;
END $$;

-- Logical forms continue to point to the same realtable_id, so their new target
-- resolves without an ID update. Fresh installs receive these rows from seed.
DO $$
DECLARE ns text; invalid boolean;
BEGIN
    FOREACH ns IN ARRAY ARRAY['public','bos_meta_runtime'] LOOP
        CONTINUE WHEN to_regclass(format('%I.sys_table',ns)) IS NULL;
        EXECUTE format($q$
            SELECT EXISTS (SELECT FROM %1$I.sys_table logical
                JOIN (VALUES ('SYS_SYSCOMMAND','SYS_DIRECTORY'),('SYS_V_PARAM','SYS_PARAM')) m(form,storage)
                ON upper(logical.name)=m.form
                LEFT JOIN %1$I.sys_table target ON target.id=logical.realtable_id
                WHERE upper(target.name) IS DISTINCT FROM m.storage)$q$,ns) INTO invalid;
        IF invalid THEN RAISE EXCEPTION '1012: invalid logical table mapping in %',ns; END IF;
    END LOOP;
END $$;

-- Changing identifiers invalidates registries even when there is no draft diff.
-- Publish the converted *active* snapshot; store.Migrate subsequently validates
-- and publishes any distinct draft in this same transaction. An empty install
-- has no previous publication and follows its normal first-publish path.
DO $$
DECLARE new_version bigint;
BEGIN
    INSERT INTO public.bos_meta_published(snapshot,publisher,change_summary)
    SELECT active.snapshot,'deployment',(
        SELECT jsonb_object_agg(category,jsonb_build_object('added',0,'deleted',0,'changed',changed))
        FROM (
            SELECT CASE WHEN target.name IN ('sys_table','sys_column','sys_refbytable','sys_action')
                        THEN target.name ELSE 'other' END AS category, count(*) AS changed
            FROM jsonb_each(previous.snapshot) rel
            LEFT JOIN b2_forms m ON m.old_name=rel.key
            CROSS JOIN LATERAL (SELECT coalesce(m.new_name,rel.key) AS name) target
            CROSS JOIN LATERAL jsonb_array_elements(rel.value) WITH ORDINALITY old_row(body,ord)
            WHERE old_row.body IS DISTINCT FROM active.snapshot->target.name->(old_row.ord-1)::int
            GROUP BY 1
        ) changes)
    FROM b2_previous_publication previous JOIN public.bos_meta_published active USING(version)
    RETURNING version INTO new_version;
    IF FOUND THEN
        UPDATE public.b_policy_state SET policy_version=policy_version+1,schema_version=schema_version+1,
            context_version=context_version+1 WHERE id=1;
        PERFORM pg_notify('bos_meta_published',new_version::text);
        DELETE FROM public.bos_meta_published WHERE version NOT IN
            (SELECT version FROM public.bos_meta_published ORDER BY version DESC LIMIT 10);
    END IF;
END $$;

DROP FUNCTION pg_temp.b2_snapshot(jsonb,jsonb,text), pg_temp.b2_pin_callbacks(jsonb),
    pg_temp.b2_value(text,text,jsonb,text,jsonb,text), pg_temp.b2_json(jsonb,jsonb,text,text,boolean,boolean),
    pg_temp.b2_scope(jsonb,jsonb,text), pg_temp.b2_scope_sql(text,jsonb,text), pg_temp.b2_text(text,jsonb,text,boolean);
