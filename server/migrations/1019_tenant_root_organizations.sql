-- 1009 只预置租户 1 的总部；1013 使用的表单、字段、目录系统号段最高到 187927。
-- 现场先取这些表、sys_org 及历史组织引用在系统号段内的最大值，再按租户 ID
-- 顺序逐一分配 max+1 至 max+租户数（均 < 1000000）。不消耗 1014 的用户序列。
DO $$
DECLARE
    rel record;
    tenant_queries text[] := ARRAY[
        'SELECT DISTINCT sys_client_id AS client FROM public.bos_user WHERE sys_client_id NOT IN (0,1)',
        'SELECT DISTINCT tenant_id AS client FROM public.bos_c_job_run WHERE tenant_id NOT IN (0,1)'
    ];
    org_queries text[] := ARRAY[
        'SELECT max(sys_org_id) AS id FROM public.bos_user WHERE sys_org_id BETWEEN 1 AND 999999',
        'SELECT max(org_id) AS id FROM public.bos_c_job_run WHERE org_id BETWEEN 1 AND 999999'
    ];
    business_tables text[] := ARRAY['bos_user'];
    tbl text;
    tenants bigint[];
    tenant bigint;
    last_id bigint;
    root_name text;
    suffix integer;
    bad_users text;
    invalid_tenant numeric;
BEGIN
    SELECT string_agg(id::text, ', ' ORDER BY id) INTO bad_users
    FROM public.bos_user WHERE sys_client_id IS NULL OR sys_client_id = 0;
    IF bad_users IS NOT NULL THEN
        RAISE EXCEPTION '租户为 0 或空的用户 ID：%', bad_users;
    END IF;

    -- bos_user 与 bos_c_job_run 是已知的身份/运行存储。其他表只信任已发布的
    -- 隔离字段，并核实物理类型；全新安装首次发布前只有上述固定存储参与。
    IF to_regclass('bos_meta_runtime.sys_table') IS NOT NULL AND to_regclass('bos_meta_runtime.sys_column') IS NOT NULL THEN
        FOR rel IN
            SELECT c.relname, bool_or(a.attname='sys_client_id') AS has_client,
                   bool_or(a.attname='sys_org_id') AS has_org
            FROM bos_meta_runtime.sys_table t JOIN bos_meta_runtime.sys_column f ON f.sys_table_id=t.id
            JOIN pg_class c ON c.relnamespace='public'::regnamespace AND c.relname=lower(t.name)
            JOIN pg_attribute a ON a.attrelid=c.oid AND a.attname=lower(f.dbname)
            WHERE c.relkind IN ('r','p') AND NOT c.relispartition AND f.isactive='Y'
              AND (t.isactive='Y' OR EXISTS (
                  SELECT FROM bos_meta_runtime.sys_column k JOIN pg_attribute pk
                    ON pk.attrelid=c.oid AND pk.attname='id' AND pk.attnum>0 AND NOT pk.attisdropped
                  WHERE k.sys_table_id=t.id AND k.isactive='Y' AND lower(k.dbname)='id'
                    AND (k.bos_source->>'physical') IS DISTINCT FROM 'false'))
              AND a.attname IN ('sys_client_id','sys_org_id') AND NOT a.attisdropped
              AND a.atttypid IN ('int2'::regtype,'int4'::regtype,'int8'::regtype,'numeric'::regtype)
              AND lower(f.coltype) ~ '^(number|numeric|decimal|smallint|integer|bigint)([(]|$)'
              AND (f.bos_source->>'physical') IS DISTINCT FROM 'false'
            GROUP BY c.relname ORDER BY c.relname
        LOOP
            IF rel.has_client THEN
                tenant_queries := array_append(tenant_queries, format(
                    'SELECT DISTINCT sys_client_id AS client FROM public.%I WHERE sys_client_id NOT IN (0,1)', rel.relname));
            END IF;
            IF rel.has_org THEN
                org_queries := array_append(org_queries, format(
                    'SELECT max(sys_org_id) AS id FROM public.%I WHERE sys_org_id BETWEEN 1 AND 999999', rel.relname));
            END IF;
            -- 固定 1019 时 meta.IsOrganizationConfiguration 的清单，即便现场给配置表增添了隔离列也跳过。
            IF rel.has_client AND rel.has_org AND rel.relname NOT IN (
                'sys_subsystem','sys_tablecategory','sys_table','sys_column','sys_tablesql','ad_aliastable',
                'sys_refbytable','sys_limitvalue_group','sys_limitvalue','sys_directory','sys_action','sys_syscommand',
                'ad_v_column','b_display_binding','sys_listdataconf','sys_listuiconf','sys_objuiconf','sys_portal',
                're_print_template','au_definition_revision','bos_lookup','bc_report_file','bc_ba_template_file',
                'au_process','au_phase','au_phase_user','au_process_tpl',
                're_report','re_v_cxtab','re_v_cxtab_category','re_cxtab_dimension','re_cxtab_fact',
                're_cxtab_jpara','re_cxtab_reftable','re_cxtab_dexp','re_cxtab_sql','re_query',
                'sys_process','sys_process_para','sys_trigger','sys_processqueue','sys_accordion',
                'sys_option','sys_sequence','sys_param','sys_user_attr','sys_columnsgrade','sys_dw_tools'
            ) THEN
                business_tables := array_append(business_tables, rel.relname::text);
            END IF;
        END LOOP;
    END IF;
    EXECUTE 'SELECT array_agg(DISTINCT client::bigint ORDER BY client::bigint) FILTER (WHERE valid),
                    min(client) FILTER (WHERE NOT valid)
             FROM (SELECT client,client BETWEEN 1 AND 9223372036854775807 AND client=trunc(client) AS valid FROM (' ||
        array_to_string(tenant_queries, ' UNION ALL ') || ') t) checked' INTO tenants,invalid_tenant;
    IF invalid_tenant IS NOT NULL THEN
        RAISE EXCEPTION '已登记的租户 ID 不是有效正整数：%', invalid_tenant;
    END IF;
    IF tenants IS NULL THEN
        RETURN;
    END IF;

    SELECT greatest(187927, max(id)) INTO last_id FROM (
        SELECT max(id) AS id FROM public.sys_table WHERE id < 1000000
        UNION ALL SELECT max(id) FROM public.sys_column WHERE id < 1000000
        UNION ALL SELECT max(id) FROM public.sys_directory WHERE id < 1000000
        UNION ALL SELECT max(id) FROM public.sys_org WHERE id < 1000000
    ) used;
    EXECUTE 'SELECT greatest($1,max(id)) FROM (' || array_to_string(org_queries, ' UNION ALL ') ||
        ') referenced' INTO last_id USING last_id;
    -- 放在内部 schema，避免作为表单登记；复合外键保证根属于记录中的租户。
    CREATE TABLE IF NOT EXISTS bos_legacy.tenant_root_1019 (
        client bigint PRIMARY KEY, org bigint NOT NULL UNIQUE,
        FOREIGN KEY (client,org) REFERENCES public.sys_org(sys_client_id,id) ON DELETE CASCADE
    );
    FOREACH tenant IN ARRAY tenants LOOP
        CONTINUE WHEN EXISTS (SELECT FROM bos_legacy.tenant_root_1019 WHERE client=tenant);
        IF last_id >= 999999 THEN
            RAISE EXCEPTION '根组织系统号段不足：已用最大 ID %', last_id;
        END IF;
        last_id := last_id + 1;
        root_name := '总部';
        suffix := 0;
        WHILE EXISTS (SELECT FROM public.sys_org WHERE sys_client_id=tenant
                      AND coalesce(parent_org_id,0)=0 AND upper(name)=upper(root_name)) LOOP
            suffix := suffix + 1;
            root_name := format('总部（%s）', suffix);
        END LOOP;
        INSERT INTO public.sys_org(id,sys_client_id,sys_org_id,name) VALUES(last_id,tenant,last_id,root_name);
        INSERT INTO bos_legacy.tenant_root_1019 VALUES(tenant,last_id);
    END LOOP;
    FOREACH tbl IN ARRAY business_tables LOOP
        EXECUTE format($q$UPDATE public.%I b SET sys_org_id=r.org FROM bos_legacy.tenant_root_1019 r
            WHERE b.sys_client_id=r.client AND (b.sys_org_id IS NULL OR b.sys_org_id IN (0,1))$q$, tbl);
    END LOOP;
    UPDATE public.bos_c_job_run j SET org_id=r.org FROM bos_legacy.tenant_root_1019 r
    WHERE j.tenant_id=r.client AND (j.org_id IS NULL OR j.org_id IN (0,1));
END $$;

-- 旧轮次只从当时持久化的通知确定租户。无记录或归属矛盾时保留 NULL，
-- 不按发起人今天的租户补猜。重放不覆盖已写入的轮次归属。
ALTER TABLE public.d_workflow_round ADD COLUMN IF NOT EXISTS tenant_id bigint CHECK (tenant_id>0);
WITH recorded AS (
    SELECT n.document_table,n.document_id,split_part(n.event_key,':',1) AS round_key,min(n.tenant_id) AS tenant
    FROM public.bos_c_notification n
    GROUP BY n.document_table,n.document_id,split_part(n.event_key,':',1)
    HAVING min(n.tenant_id)>0 AND min(n.tenant_id)=max(n.tenant_id)
)
UPDATE public.d_workflow_round r SET tenant_id=n.tenant FROM recorded n
WHERE r.tenant_id IS NULL AND r.id::text=n.round_key
  AND r.document_table=n.document_table AND r.document_id=n.document_id;
