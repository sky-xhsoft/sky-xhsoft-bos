-- A10: new forms use the existing ad_column ID sequence. No system IDs are allocated.
CREATE OR REPLACE FUNCTION bos_legacy.ad_table_ac(p_id bigint) RETURNS void
    LANGUAGE plpgsql
    SET search_path TO 'pg_catalog', 'public'
    AS $$
DECLARE
  t record;
  v_name text;
  v_orderno numeric;
  v_directory_id bigint;
  v_col_id bigint;
  v_users_id_column bigint := (SELECT id FROM ad_column WHERE ad_table_id = 10085 AND upper(dbname) = 'ID' LIMIT 1);
  v_src jsonb := '{"z_callback": "AD_TABLE_AC", "physical": false}';
  i int;
BEGIN
  SELECT * INTO STRICT t FROM ad_table WHERE id = p_id;
  FOR i IN 1..8 LOOP
    -- Oracle substr past the end is NULL and instr(...,NULL) is NULL, so short masks pass.
    IF length(coalesce(t.mask, '')) >= i AND strpos('AMDSQPGUV', substr(t.mask, i, 1)) = 0 THEN
      RAISE EXCEPTION 'Table mask must be in "AMDQPSGU", input is:%', t.mask;
    END IF;
  END LOOP;
  IF t.orderno IS NULL THEN
    SELECT round(coalesce(max(orderno), 0), 10) + 10 INTO v_orderno
      FROM ad_table WHERE ad_tablecategory_id = t.ad_tablecategory_id;
    UPDATE ad_table SET orderno = v_orderno WHERE id = p_id;
  END IF;
  v_name := upper(t.name);
  v_directory_id := t.directory_id;
  -- Tables ending in ITEM/LINE and child tables get no directory of their own.
  IF NOT (right(v_name, 4) IN ('ITEM', 'LINE')) AND t.parent_table_id IS NULL AND v_directory_id IS NULL THEN
    INSERT INTO directory (name, description, ad_tablecategory_id, url, ad_table_id, isactive,
                           modifieddate, creationdate, ownerid, modifierid)
    VALUES (v_name || '_LIST', t.description, t.ad_tablecategory_id,
            '/html/nds/sheet/listframeset.jsp?table=' || v_name, p_id, 'Y',
            now(), now(), t.ownerid, t.ownerid)
    RETURNING id INTO v_directory_id;
    UPDATE ad_table SET directory_id = v_directory_id WHERE id = p_id;
  END IF;
  IF v_directory_id IS NULL AND t.parent_table_id IS NULL THEN
    RAISE EXCEPTION '必须设置父表或安全目录';
  END IF;

  INSERT INTO ad_column (isactive, name, description, orderno, coltype, nullable, mask, obtainmanner,
                         modifiable, creationdate, modifieddate, ownerid, modifierid, ad_table_id,
                         dbname, isak, isdk, bos_source)
  VALUES ('Y', v_name || '.ID', 'ID', 1, 'number(10)', 'N', '0000000000', 'pk',
          'N', now(), now(), t.modifierid, t.modifierid, p_id, 'ID', 'Y', 'Y', v_src)
  RETURNING id INTO v_col_id;
  UPDATE ad_table SET pk_column_id = v_col_id, ak_column_id = v_col_id, dk_column_id = v_col_id WHERE id = p_id;

  INSERT INTO ad_column (isactive, name, description, orderno, coltype, nullable, mask, obtainmanner,
                         modifiable, displaytype, creationdate, modifieddate, ownerid, modifierid,
                         ad_table_id, dbname, isak, isdk, bos_source)
  VALUES ('Y', v_name || '.(' || v_name || '.ID+100)', '日志', 1000, 'varchar2(30)', 'Y', '0010011001',
          'trigger', 'N', 'hr', now(), now(), t.modifierid, t.modifierid, p_id,
          '(' || v_name || '.ID+100)', 'N', 'N', v_src);

  INSERT INTO ad_column (isactive, name, description, orderno, coltype, nullable, mask, ref_column_id,
                         obtainmanner, modifiable, displaytype, displayrows, displaycols, displaywidth,
                         creationdate, modifieddate, ownerid, modifierid, ad_table_id, dbname, isak,
                         isdk, bos_source)
  VALUES ('Y', v_name || '.OWNERID', '创建人', 1001, 'number(10)', 'Y', '0010001001', v_users_id_column,
          'operate', 'N', 'text', 1, 1, 20, now(), now(), t.modifierid, t.modifierid, p_id,
          'OWNERID', 'N', 'N', v_src),
         ('Y', v_name || '.MODIFIERID', '修改人', 1002, 'number(10)', 'Y', '0010101101', v_users_id_column,
          'operate', 'N', 'text', 1, 1, 20, now(), now(), t.modifierid, t.modifierid, p_id,
          'MODIFIERID', 'N', 'N', v_src),
         ('Y', v_name || '.CREATIONDATE', '创建时间', 1003, 'datetime', 'Y', '0010001001', NULL,
          'sysdate', 'N', 'text', 1, 1, 20, now(), now(), t.modifierid, t.modifierid, p_id,
          'CREATIONDATE', 'N', 'N', v_src),
         ('Y', v_name || '.MODIFIEDDATE', '修改时间', 1004, 'datetime', 'Y', '0010101101', NULL,
          'sysdate', 'N', 'text', 1, 1, 20, now(), now(), t.modifierid, t.modifierid, p_id,
          'MODIFIEDDATE', 'N', 'N', v_src);

  -- Both values are assigned from the authenticated subject by the server.
  INSERT INTO ad_column (isactive, name, description, orderno, coltype, nullable, mask, ref_column_id,
                         obtainmanner, modifiable, displaytype, creationdate, modifieddate,
                         ownerid, modifierid, ad_table_id, dbname, isak, isdk, bos_source)
  VALUES ('Y', v_name || '.AD_CLIENT_ID', '所属公司', 1005, 'number(10)', 'Y', '0000000000', NULL,
          'byPage', 'N', 'text', now(), now(), t.modifierid, t.modifierid, p_id, 'AD_CLIENT_ID', 'N', 'N', v_src),
         ('Y', v_name || '.AD_ORG_ID', '所属组织', 1006, 'number(10)', 'Y', '0000000000',
          (SELECT pk_column_id FROM ad_table WHERE upper(name) = 'AD_ORG'),
          'object', 'N', 'text', now(), now(), t.modifierid, t.modifierid, p_id, 'AD_ORG_ID', 'N', 'N', v_src);

  INSERT INTO ad_column (isactive, name, description, orderno, coltype, nullable, mask, obtainmanner,
                         ad_limitvalue_group_id, defaultvalue, modifiable, displaytype, displayrows,
                         displaycols, displaywidth, creationdate, modifieddate, ownerid, modifierid,
                         ad_table_id, dbname, isak, isdk, bos_source)
  VALUES ('Y', v_name || '.ISACTIVE', '可用', 10000, 'char(1)', 'N', '0011101000', 'select',
          (SELECT id FROM ad_limitvalue_group WHERE name = 'YESNO' OR id = 238 ORDER BY (name = 'YESNO') DESC LIMIT 1),
          'Y', 'Y', 'check', 1, 1, 20, now(), now(), t.modifierid, t.modifierid, p_id,
          'ISACTIVE', 'N', 'N', v_src);
END
$$;
