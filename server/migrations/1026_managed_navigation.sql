-- G8n uses system field IDs 187928–187935 (1013 base forms end at 187927).
-- The reference controls edit drafts. Publication resolves references against the candidate snapshot.
DO $$
DECLARE
    owner record;
    field record;
BEGIN
    FOR owner IN SELECT * FROM (VALUES
        ('SYS_DIRECTORY',10054,187928), ('SYS_SUBSYSTEM',14443,187932)
    ) AS owners(name,table_id,first_id) LOOP
        FOR field IN SELECT * FROM (VALUES
            (0,'NAV_PORTAL_ID','受管门户',151019),
            (1,'NAV_REPORT_ID','受管报表',170101),
            (2,'NAV_VIEW_TABLE_ID','受管视图表单',119),
            (3,'NAV_LAYOUT_ID','已发布列表视图 ID',NULL)
        ) AS fields(offset_id,dbname,label,ref) LOOP
            EXECUTE format('ALTER TABLE public.%I ADD COLUMN IF NOT EXISTS %I bigint',
                lower(owner.name),lower(field.dbname));
            PERFORM public.bos_upgrade_system_form('1026_managed_navigation.sql','sys_column',
                owner.first_id+field.offset_id,NULL,
                jsonb_strip_nulls(jsonb_build_object('sys_table_id',owner.table_id,
                    'name',owner.name||'.'||field.dbname,'dbname',field.dbname,
                    'description',field.label,'orderno',200+field.offset_id,
                    'mask','1111111000','coltype','NUMBER(10)','nullable','Y','modifiable','Y',
                    'isactive','Y','displaytype','text','obtainmanner',
                    CASE WHEN field.ref IS NULL THEN 'byPage' ELSE 'object' END,
                    'ref_column_id',field.ref)),
                jsonb_build_object('table_name',owner.name));
        END LOOP;
    END LOOP;
END $$;

-- A standalone managed directory can be created without a legacy URL.
SELECT public.bos_upgrade_system_form(
    '1026_managed_navigation.sql','sys_column',868,
    '{"nullable":"N"}','{"nullable":"Y"}',
    '{"sys_table_id":10054,"table_name":"SYS_DIRECTORY","dbname":"URL"}'
);
