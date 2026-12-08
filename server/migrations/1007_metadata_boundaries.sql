-- Existing system field IDs in migrations through 1006 and all seeds end at 187800.
-- Reserve +1..+100 for A3. A2 owns 187901..187911.
-- Fresh installations get these definitions from the six forms' seeds.
-- store.Migrate publishes upgraded drafts after all migrations succeed.
DO $$
DECLARE
    spec record;
    form_id bigint;
    existing_id bigint;
    existing public.ad_column;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        (187901, 'AD_OPTION', 'AD_CLIENT_ID', '所属公司'),
        (187902, 'AD_OPTION', 'AD_ORG_ID', '所属组织'),
        (187903, 'AD_PROCESS', 'AD_CLIENT_ID', '所属公司'),
        (187904, 'AD_PROCESS', 'AD_ORG_ID', '所属组织'),
        (187905, 'AD_PROCESS_PARA', 'AD_CLIENT_ID', '所属公司'),
        (187906, 'AD_PROCESS_PARA', 'AD_ORG_ID', '所属组织'),
        (187907, 'AD_PROCESSQUEUE', 'AD_CLIENT_ID', '所属公司'),
        (187908, 'AD_PROCESSQUEUE', 'AD_ORG_ID', '所属组织'),
        (187909, 'AD_REFBYTABLE', 'AD_CLIENT_ID', '所属公司'),
        (187910, 'AD_TRIGGER', 'AD_CLIENT_ID', '所属公司'),
        (187911, 'AD_TRIGGER', 'AD_ORG_ID', '所属组织')
    ) AS f(id, form_name, dbname, label) LOOP
        form_id := (SELECT id FROM public.ad_table WHERE upper(name)=spec.form_name);
        IF form_id IS NULL THEN CONTINUE; END IF;
        SELECT * INTO existing FROM public.ad_column WHERE id=spec.id;
        IF FOUND AND (existing.ad_table_id, upper(existing.dbname)) IS DISTINCT FROM (form_id, spec.dbname) THEN
            RAISE EXCEPTION 'A2 reserved field ID % already in use', spec.id;
        END IF;
        existing_id := (SELECT id FROM public.ad_column WHERE ad_table_id=form_id AND upper(dbname)=spec.dbname);
        IF existing_id IS NOT NULL THEN
            -- Preserve existing IDs and references on customized installations.
            UPDATE public.ad_column SET isactive='Y' WHERE id=existing_id;
            IF existing_id <> spec.id THEN
                -- Suppress a second definition under the reserved seed ID on a later seed.
                INSERT INTO bos_legacy.seed_tombstone(relation_name,record_id)
                VALUES ('ad_column',spec.id) ON CONFLICT DO NOTHING;
            END IF;
        ELSE
            INSERT INTO public.ad_column(id,ad_table_id,dbname,description,coltype,nullable,mask,modifiable,
                isactive,orderno,obtainmanner,displaytype,bos_source)
            VALUES (spec.id,form_id,spec.dbname,spec.label,'NUMBER(10)','Y','0000000000','N','Y',
                CASE spec.dbname WHEN 'AD_CLIENT_ID' THEN 20 ELSE 30 END,'object','text',
                jsonb_build_object('physical',true,'key',lower(spec.dbname)));
        END IF;
    END LOOP;
END $$;
