-- 2026-11-23. Preserve the B3b seed's setval(..., floor, true) convention.
-- Reserve IDs through 1,000,000 (through 1,000,002 for SYS_TABLE/J13).
-- Scope is the 1012 factory physical tables, including existing teacher samples.
-- Logical forms and the SYS_USERS/SYS_GROUPS views use their underlying storage.
DO $sequences$
DECLARE
    rel regclass;
    seq regclass;
    floor_id bigint;
    max_id bigint;
    last_id bigint;
    called boolean;
    seq_owner name;
BEGIN
    FOR rel IN
        SELECT c.oid::regclass FROM pg_class c
        WHERE c.relnamespace='public'::regnamespace AND c.relkind='r'
          AND c.relname = ANY (ARRAY[
            'bos_user','bos_group','sys_column','sys_limitvalue','sys_limitvalue_group',
            'sys_sequence','sys_table','sys_tablecategory','sys_user_attr','sys_directory',
            'sys_tablesql','sys_trigger','sys_processqueue','sys_process','sys_pinstance',
            'sys_pinstance_para','sys_pinstance_log','sys_process_para','sys_param','sys_option',
            'sys_subsystem','sys_action','sys_message','sys_message_addr','sys_notice2',
            'sys_columnsgrade','sys_accordion','au_comments','au_pi_user','au_process',
            'au_process_tpl','au_phase_user','au_phase','sys_listdataconf','sys_listuiconf',
            'sys_objuiconf','sys_dw_tools','re_print_template','sys_portal','sys_refbytable',
            're_v_cxtab_category','re_v_cxtab','re_cxtab_dimension','re_cxtab_fact','re_query',
            're_cxtab_jpara','re_cxtab_reftable','re_cxtab_dexp','re_cxtab_sql','re_report',
            'sys_announcement','sys_org','t_subject','t_title','t_teacher','t_teacher_course',
            't_resource','t_course_apply','t_hour_settle','t_control_demo','t_teacher_profile',
            't_control_i_y','t_control_i_n','t_control_i_b','t_control_i_np','t_control_i_ns',
            't_control_i_empty','t_control_t_y','t_control_t_n','t_control_t_b','t_control_t_np',
            't_control_t_ns','t_control_t_empty','t_control_profile','t_control_pick',
            't_control_link','t_control_inline_profile'])
        ORDER BY c.relname
    LOOP
        seq := pg_get_serial_sequence(rel::text, 'id')::regclass;
        IF seq IS NULL THEN CONTINUE; END IF;
        EXECUTE format('LOCK TABLE %s IN SHARE ROW EXCLUSIVE MODE', rel);
        EXECUTE format('SELECT max(id) FROM %s', rel) INTO max_id;
        floor_id := greatest(max_id, CASE WHEN rel='public.sys_table'::regclass
                                          THEN 1000002 ELSE 1000000 END);
        -- Direct nextval/setval take RowExclusiveLock on the sequence, not
        -- the owning table. A same-owner ALTER takes AccessExclusiveLock
        -- without changing its parameters, cache, identity dependency or value.
        SELECT pg_get_userbyid(relowner) INTO STRICT seq_owner FROM pg_class WHERE oid=seq;
        EXECUTE format('ALTER SEQUENCE %s OWNER TO %I', seq, seq_owner);
        EXECUTE format('SELECT last_value, is_called FROM %s', seq) INTO last_id, called;
        IF last_id < floor_id OR (last_id = floor_id AND NOT called) THEN
            -- RESTART is transactional, including when the final publication fails.
            EXECUTE format('ALTER SEQUENCE %s RESTART WITH %s', seq, floor_id + 1);
        END IF;
    END LOOP;
END
$sequences$;
