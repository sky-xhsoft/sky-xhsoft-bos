-- A3 系统号段：表单 187801，字段 187802–187814，权限目录 187815。
-- 截至 1006 的迁移及种子最大字段 ID 为 187800。1007 为 A3 预留 187801–187900，
-- A2 占用 187901–187911；O1 按合并后的最大 ID 可从 187912 起分配。
-- 仅编辑草稿及目录授权。store.Migrate 在同一事务末尾调用 published.Publish。
CREATE TEMP TABLE a3_id_map (
    kind text NOT NULL, old_id bigint NOT NULL, new_id bigint NOT NULL,
    PRIMARY KEY (kind, old_id), UNIQUE (kind, new_id)
) ON COMMIT DROP;

-- Fresh installs run migrations before Seed installs the YESNO option group.
INSERT INTO public.ad_limitvalue_group(id,name,comments,isactive)
VALUES (238,'YESNO','Y 表示是，N 表示否','Y') ON CONFLICT (id) DO NOTHING;

DO $$
DECLARE
    form public.ad_table;
    field public.ad_column;
    catalog public.directory;
    spec record;
    old_form bigint;
    old_directory bigint;
BEGIN
    -- Scalar subqueries deliberately reject ambiguous names.
    old_form := (SELECT id FROM public.ad_table WHERE upper(name)='A_ANNOUNCEMENT');
    IF old_form IS NULL THEN
        INSERT INTO public.ad_table(id,name,description,orderno,mask,ad_tablecategory_id,
            ismenuobj,isdropdown,has_trig_ac,has_trig_am,has_trig_bm,has_trig_bd,
            isdispatchable,istree,issms,rowcnt,isbig,ownerid,modifierid,creationdate,modifieddate,isactive)
        VALUES (187801,'A_ANNOUNCEMENT','系统公告',570,'AMDQ',120001,
            'Y','N','N','N','N','N','N','N','N',0,'N',1,1,now(),now(),'Y');
    ELSIF old_form <> 187801 THEN
        SELECT * INTO STRICT form FROM public.ad_table WHERE id=old_form;
        form.id := 187801;
        INSERT INTO public.ad_table SELECT form.*;
        INSERT INTO a3_id_map VALUES ('form',old_form,187801);
    END IF;

    FOR spec IN SELECT * FROM (VALUES
        (187802,'ID','ID',1,'number(10)','N','0000000000','pk',null),
        (187803,'(A_ANNOUNCEMENT.ID+100)','日志',1000,'varchar2(30)','Y','0010011001','trigger','hr'),
        (187804,'OWNERID','创建人',1001,'number(10)','Y','0010001001','operate','text'),
        (187805,'MODIFIERID','修改人',1002,'number(10)','Y','0010101101','operate','text'),
        (187806,'CREATIONDATE','创建时间',1003,'datetime','Y','0010001001','sysdate','text'),
        (187807,'MODIFIEDDATE','修改时间',1004,'datetime','Y','0010101101','sysdate','text'),
        (187808,'ISACTIVE','可用',10000,'char(1)','N','0011101000','select','check'),
        (187809,'TITLE','标题',10,'VARCHAR2(255)','N','1111111111','byPage','text'),
        (187810,'BODY','正文',20,'VARCHAR2(4000)','Y','1111111111','byPage','text'),
        (187811,'STATUS','状态',30,'VARCHAR2(20)','N','1111111111','byPage','text'),
        (187812,'PUBLISH_AT','发布时间',40,'DATETIME','Y','1111111111','byPage','text'),
        (187813,'EXPIRE_AT','失效时间',50,'DATETIME','Y','1111111111','byPage','text'),
        (187814,'AD_CLIENT_ID','租户',60,'NUMBER(10)','N','1111111111','byPage','text')
    ) AS defs(id,dbname,label,orderno,coltype,nullable,mask,obtain,display) LOOP
        SELECT * INTO field FROM public.ad_column WHERE id=(
            SELECT id FROM public.ad_column WHERE ad_table_id=old_form AND upper(dbname)=spec.dbname);
        IF FOUND THEN
            IF field.id = spec.id THEN
                CONTINUE;
            END IF;
            INSERT INTO a3_id_map VALUES ('field',field.id,spec.id);
            field.id := spec.id;
            field.ad_table_id := 187801;
            INSERT INTO public.ad_column SELECT field.*;
        ELSE
            INSERT INTO public.ad_column(id,ad_table_id,dbname,description,orderno,coltype,nullable,mask,
                obtainmanner,displaytype,isak,isdk,modifiable,displaycols,displayrows,displaywidth,
                defaultvalue,ad_limitvalue_group_id,isindexed,isuppercase,show_comments,
                ownerid,modifierid,creationdate,modifieddate,isactive,bos_source)
            VALUES (spec.id,187801,spec.dbname,spec.label,spec.orderno,spec.coltype,spec.nullable,spec.mask,
                spec.obtain,spec.display,case when spec.obtain='pk' then 'Y' else 'N' end,
                case when spec.obtain='pk' then 'Y' else 'N' end,
                case when spec.obtain in ('byPage','select') then 'Y' else 'N' end,
                case when spec.id>=187804 then 1 end,case when spec.id>=187804 then 1 end,
                case when spec.id>=187804 then 20 end,
                case when spec.obtain='select' then 'Y' end,case when spec.obtain='select' then 238 end,
                case when spec.obtain='byPage' then 'N' end,case when spec.obtain='byPage' then 'N' end,
                case when spec.obtain='byPage' then 'N' end,1,1,now(),now(),'Y',
                case when spec.obtain='byPage' then '{}'::jsonb
                     else '{"physical":false,"z_callback":"AD_TABLE_AC"}'::jsonb end);
        END IF;
    END LOOP;

    -- Migrate publishes before Seed installs USERS.ID (1303) on a fresh DB.
    -- Keep the first snapshot free of dangling references. Complete both links
    -- in the seed transaction, before it captures and publishes its snapshot.
    IF EXISTS (SELECT FROM public.ad_column WHERE id=1303) THEN
        IF NOT EXISTS (SELECT FROM public.ad_column c JOIN public.ad_table t ON t.id=c.ad_table_id
                       WHERE c.id=1303 AND t.id=10085 AND upper(t.name)='USERS' AND upper(c.dbname)='ID') THEN
            RAISE EXCEPTION 'Announcement audit reference 1303 does not identify USERS.ID';
        END IF;
        UPDATE public.ad_column SET ref_column_id=1303
        WHERE ad_table_id=187801 AND id IN (187804,187805) AND ref_column_id IS NULL;
    ELSE
        UPDATE public.ad_column SET ref_column_id=NULL
        WHERE ad_table_id=187801 AND id IN (187804,187805) AND ref_column_id=1303;

        CREATE FUNCTION bos_legacy.a3_link_announcement_audit_users() RETURNS trigger
        LANGUAGE plpgsql AS $link$
        BEGIN
            UPDATE public.ad_column SET ref_column_id=NEW.id
            WHERE ad_table_id=187801 AND id IN (187804,187805) AND ref_column_id IS NULL;
            RETURN NULL;
        END
        $link$;
        CREATE TRIGGER a3_link_announcement_audit_users AFTER INSERT ON public.ad_column
        FOR EACH ROW WHEN (NEW.id=1303 AND NEW.ad_table_id=10085 AND upper(NEW.dbname)='ID')
        EXECUTE FUNCTION bos_legacy.a3_link_announcement_audit_users();
    END IF;

    -- The twelve columns created by 1004/1005 are physical under both registry
    -- formats. Keep callback provenance and leave the log expression virtual.
    UPDATE public.ad_column SET bos_source=bos_source || jsonb_build_object('physical',true,'key',lower(dbname))
    WHERE ad_table_id=187801 AND id BETWEEN 187802 AND 187814 AND id<>187803;

    old_directory := coalesce(
        (SELECT d.id FROM public.ad_table t JOIN public.directory d ON d.id=t.directory_id
         WHERE t.id=old_form AND d.ad_table_id=t.id),
        (SELECT id FROM public.directory WHERE upper(name)='A_ANNOUNCEMENT_LIST'));
    IF old_directory IS NULL THEN
        INSERT INTO public.directory(id,name,description,ad_tablecategory_id,url,ad_table_id,
            ownerid,modifierid,creationdate,modifieddate,isactive)
        VALUES (187815,'A_ANNOUNCEMENT_LIST','系统公告',120001,
            '/html/nds/sheet/listframeset.jsp?table=A_ANNOUNCEMENT',187801,1,1,now(),now(),'Y');
    ELSIF old_directory <> 187815 THEN
        SELECT * INTO STRICT catalog FROM public.directory WHERE id=old_directory;
        IF catalog.ad_table_id IS DISTINCT FROM old_form THEN
            RAISE EXCEPTION 'Announcement directory belongs to another form';
        END IF;
        -- Release the unique directory name while its old ID still satisfies FKs.
        UPDATE public.directory SET name=NULL WHERE id=old_directory;
        catalog.id := 187815;
        catalog.ad_table_id := 187801;
        INSERT INTO public.directory SELECT catalog.*;
        INSERT INTO a3_id_map VALUES ('directory',old_directory,187815);
    END IF;
END $$;

-- All destination rows exist before moving references (including immediate FKs).
-- Include AD references without declared constraints and workflow reference indexes.
DO $$
DECLARE
    ref record;
    col text;
BEGIN
    FOR ref IN SELECT * FROM (VALUES
        ('form','ad_table','parent_table_id realtable_id'),
        ('form','ad_column','ad_table_id'), ('form','directory','ad_table_id'),
        ('form','ad_refbytable','ad_table_id ad_refby_table_id'),
        ('form','ad_action','ad_table_id'), ('form','ad_columnsgrade','ad_table_id'),
        ('form','ad_tablesql','ad_table_id'), ('form','a_print_template','ad_table_id'),
        ('form','ad_cxtab_reftable','ad_table_id'),
        ('form','ad_v_cxtab','ad_table_id'), ('form','ad_pinstance','ad_table_id'),
        ('form','ad_listdataconf','ad_table_id'), ('form','ad_report','ad_table_id'),
        ('form','au_process','ad_table_id'), ('form','au_process_tpl','ad_table_id'),
        ('form','bos_lookup','table_id'), ('form','w_object_log','table_id'),
        ('form','w_reference_link','target_table_id'),
        ('field','ad_table','pk_column_id ak_column_id dk_column_id disp_column_id parent_column_id summary_column_id'),
        ('field','ad_column','ref_column_id'), ('field','ad_refbytable','ad_refby_column_id'),
        ('field','ad_columnsgrade','ad_column_id'), ('field','ad_cxtab_fact','ad_column_id'),
        ('field','ad_cxtab_jpara','ad_column_id'), ('field','ad_option','ad_column_id'),
        ('field','ad_process_para','ad_column_id'), ('field','ad_listdataconf','orderbycolumn_id'),
        ('field','ad_v_cxtab','ad_pi_column_id ad_column_cxtabinst_id'),
        ('field','au_process_tpl','ad_column1_id ad_column2_id ad_column3_id'),
        ('field','au_phase','ad_column1_id ad_column2_id ad_column3_id'),
        ('field','w_reference_link','column_id'), ('field','w_reference_set','column_id'),
        ('directory','ad_table','directory_id'), ('directory','b_groupperm','directory_id')
    ) AS refs(kind,rel,cols)
    WHERE EXISTS (SELECT FROM a3_id_map m WHERE m.kind=refs.kind)
    LOOP
        FOREACH col IN ARRAY string_to_array(ref.cols,' ') LOOP
            EXECUTE format('UPDATE public.%I t SET %I=m.new_id FROM a3_id_map m
                            WHERE m.kind=$1 AND t.%I=m.old_id',ref.rel,col,col) USING ref.kind;
        END LOOP;
    END LOOP;
END $$;

UPDATE public.ad_column c SET bos_source=jsonb_set(c.bos_source,'{reference_table}',to_jsonb(m.new_id))
FROM a3_id_map m WHERE m.kind='form' AND c.bos_source->>'reference_table'=m.old_id::text;

UPDATE public.ad_table SET pk_column_id=coalesce(pk_column_id,187802),ak_column_id=coalesce(ak_column_id,187802),
    dk_column_id=coalesce(dk_column_id,187802),directory_id=187815
WHERE id=187801;

DELETE FROM public.ad_column t USING a3_id_map m WHERE m.kind='field' AND t.id=m.old_id;
DELETE FROM public.directory t USING a3_id_map m WHERE m.kind='directory' AND t.id=m.old_id;
DELETE FROM public.ad_table t USING a3_id_map m WHERE m.kind='form' AND t.id=m.old_id;

-- Legacy AMDQSUPV granted read/write (directory permission 3). An explicit
-- directory rule, including a deny or row filter, already takes precedence.
INSERT INTO public.b_groupperm(group_id,directory_id,permission) VALUES (1,187815,3)
ON CONFLICT (group_id,directory_id) DO NOTHING;
DELETE FROM public.bos_group_permission WHERE group_id=1 AND table_name='a_announcement' AND mask='AMDQSUPV';
