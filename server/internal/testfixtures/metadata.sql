-- Test-only form definitions, installed after the fixture storage.
INSERT INTO sys_table (ak_column_id, xhsky_layouts, xhsky_tabs, description, dk_column_id, has_trig_ac, has_trig_am, id, isactive, isdropdown, ismenuobj, istree, mask, name, orderno, parent_column_id, pk_column_id, rowcnt, summary_column_id, sys_directory_id, sys_tablecategory_id, trig_ac, trig_am) VALUES
 (971002, '[{"id":971030,"name":"默认","conditions":[{"c":"Q4_TEST_TREE_NODE.NAME","d":"名称"}],"selections":[{"c":"Q4_TEST_TREE_NODE.NAME","d":"名称"},{"c":"Q4_TEST_TREE_NODE.PARENT_ID","d":"父节点"},{"c":"Q4_TEST_TREE_NODE.ISSUMMARY","d":"汇总标识"},{"c":"Q4_TEST_TREE_NODE.ORDERNO","d":"序号"},{"c":"Q4_TEST_TREE_NODE.ISACTIVE","d":"可用"},{"c":"Q4_TEST_TREE_NODE.REGION","d":"区域"},{"c":"Q4_TEST_TREE_NODE.CALLBACK_COUNT","d":"回调次数"}],"orders":[{"c":"Q4_TEST_TREE_NODE.ORDERNO","t":true}]}]', '[]', '树结构示例', 971002, 'Y', 'Y', 971000, 'Y', 'N', 'Y', 'Y', 'AMDQ', 'Q4_TEST_TREE_NODE', 990, 971003, 971001, 20, 971004, 971020, 100, 'Q4_TEST_TREE_SAVED', 'Q4_TEST_TREE_SAVED')
ON CONFLICT (id) DO NOTHING;
INSERT INTO sys_table (ak_column_id, xhsky_layouts, xhsky_tabs, description, dk_column_id, filter, has_trig_ac, has_trig_am, id, isactive, isdropdown, ismenuobj, istree, mask, name, orderno, parent_column_id, pk_column_id, realtable_id, rowcnt, summary_column_id, sys_directory_id, sys_tablecategory_id, trig_ac, trig_am) VALUES
 (971202, '[{"id":971230,"name":"默认","conditions":[{"c":"Q4_TEST_TREE_EAST.NAME","d":"东区名称"}],"selections":[{"c":"Q4_TEST_TREE_EAST.NAME","d":"东区名称"},{"c":"Q4_TEST_TREE_EAST.PARENT_ID","d":"父节点"},{"c":"Q4_TEST_TREE_EAST.ISSUMMARY","d":"汇总标识"},{"c":"Q4_TEST_TREE_EAST.ORDERNO","d":"序号"},{"c":"Q4_TEST_TREE_EAST.ISACTIVE","d":"可用"},{"c":"Q4_TEST_TREE_EAST.REGION","d":"区域"}],"orders":[{"c":"Q4_TEST_TREE_EAST.ORDERNO","t":true}]}]', '[]', '东区逻辑树', 971202, '{"kind":"predicate","field":"region","op":"eq","values":["EAST"]}', 'N', 'N', 971200, 'Y', 'N', 'Y', 'Y', 'AMDQ', 'Q4_TEST_TREE_EAST', 990, 971203, 971201, 971000, 20, 971204, 971220, 100, NULL, NULL)
ON CONFLICT (id) DO NOTHING;
INSERT INTO sys_table (ak_column_id, xhsky_layouts, xhsky_tabs, customizeno, description, has_trig_ac, has_trig_am, has_trig_bd, has_trig_bm, id, isactive, isbig, isdispatchable, isdropdown, ismenuobj, issms, istree, mask, name, orderno, pk_column_id, rowcnt, sys_directory_id, sys_tablecategory_id) VALUES
 (973101, '[{"id":0,"name":"默认","conditions":[{"c":"Q4_TEST_DOCUMENT.NAME","d":"单据编号"}],"selections":[{"c":"Q4_TEST_DOCUMENT.NAME","d":"单据编号"},{"c":"Q4_TEST_DOCUMENT.AMOUNT_CENTS","d":"金额（分）"},{"c":"Q4_TEST_DOCUMENT.STATUS","d":"单据状态"},{"c":"Q4_TEST_DOCUMENT.AU_STATE","d":"审核状态"},{"c":"Q4_TEST_DOCUMENT.ROUND_NO","d":"提交轮次"},{"c":"Q4_TEST_DOCUMENT.ISACTIVE","d":"可用"}],"orders":[]}]', '[]', 'BURGEON', '测试审批单据', 'N', 'N', 'N', 'N', 973000, 'Y', 'N', 'N', 'N', 'N', 'N', 'N', 'AMQSVU', 'Q4_TEST_DOCUMENT', 30, 973100, 0, 973020, 100)
ON CONFLICT (id) DO NOTHING;
INSERT INTO sys_column (xhsky_source, coltype, dbname, defaultvalue, description, displaytype, id, isactive, isak, isdk, mask, modifiable, nullable, obtainmanner, orderno, ref_column_id, sys_limitvalue_group_id, sys_table_id) VALUES
 ('{"key":"id","physical":true,"reference_table":null}', 'NUMBER(10)', 'ID', NULL, 'ID', 'text', 971001, 'Y', 'N', 'N', '0000000000', 'N', 'N', 'pk', 10, NULL, NULL, 971000),
 ('{"key":"name","physical":true,"reference_table":null}', 'VARCHAR2(128)', 'NAME', NULL, '名称', 'text', 971002, 'Y', 'Y', 'Y', '1111111111', 'Y', 'N', 'byPage', 20, NULL, NULL, 971000),
 ('{"key":"parent_id","physical":true,"reference_table":971000}', 'NUMBER(10)', 'PARENT_ID', NULL, '父节点', 'text', 971003, 'Y', 'N', 'N', '1111111111', 'Y', 'Y', 'byPage', 30, 971001, NULL, 971000),
 ('{"key":"issummary","physical":true,"reference_table":null}', 'CHAR(1)', 'ISSUMMARY', 'N', '汇总标识', 'select', 971004, 'Y', 'N', 'N', '1111111111', 'Y', 'N', 'byPage', 40, NULL, 238, 971000),
 ('{"key":"orderno","physical":true,"reference_table":null}', 'NUMBER(10)', 'ORDERNO', '0', '序号', 'text', 971005, 'Y', 'N', 'N', '1111111111', 'Y', 'N', 'byPage', 50, NULL, NULL, 971000),
 ('{"key":"isactive","physical":true,"reference_table":null}', 'CHAR(1)', 'ISACTIVE', 'Y', '可用', 'select', 971006, 'Y', 'N', 'N', '1111111111', 'Y', 'N', 'byPage', 60, NULL, 238, 971000),
 ('{"physical":true,"key":"region","reference_table":null}', 'VARCHAR2(32)', 'REGION', 'EAST', '区域', 'text', 971007, 'Y', 'N', 'N', '1111111111', 'Y', 'Y', 'byPage', 20, NULL, NULL, 971000),
 ('{"physical":true,"key":"private_note","reference_table":null}', 'VARCHAR2(128)', 'PRIVATE_NOTE', NULL, '内部备注', 'text', 971008, 'Y', 'N', 'N', '1111111111', 'Y', 'Y', 'byPage', 20, NULL, NULL, 971000),
 ('{"physical":true,"key":"sys_client_id","reference_table":null}', 'NUMBER(10)', 'SYS_CLIENT_ID', NULL, '租户', 'text', 971009, 'Y', 'N', 'N', '1010111111', 'N', 'Y', 'trigger', 20, NULL, NULL, 971000),
 ('{"physical":true,"key":"sys_org_id","reference_table":null}', 'NUMBER(10)', 'SYS_ORG_ID', NULL, '组织ID', 'text', 971010, 'Y', 'N', 'N', '1010111111', 'N', 'Y', 'trigger', 20, NULL, NULL, 971000),
 ('{"physical":true,"key":"modifieddate","reference_table":null}', 'DATE', 'MODIFIEDDATE', NULL, '修改时间', 'text', 971011, 'Y', 'N', 'N', '1010111111', 'N', 'Y', 'sysdate', 20, NULL, NULL, 971000),
 ('{"physical":true,"key":"callback_count","reference_table":null}', 'NUMBER(10)', 'CALLBACK_COUNT', NULL, '回调次数', 'text', 971012, 'Y', 'N', 'N', '1010111111', 'N', 'Y', 'trigger', 20, NULL, NULL, 971000),
 ('{"key":"id","physical":true,"reference_table":null}', 'NUMBER(10)', 'ID', NULL, 'ID', 'text', 971201, 'Y', 'N', 'N', '0000000000', 'N', 'N', 'pk', 10, NULL, NULL, 971200),
 ('{"key":"name","physical":true,"reference_table":null}', 'VARCHAR2(128)', 'NAME', NULL, '东区名称', 'text', 971202, 'Y', 'Y', 'Y', '1111111111', 'Y', 'N', 'byPage', 20, NULL, NULL, 971200),
 ('{"key":"parent_id","physical":true,"reference_table":971200}', 'NUMBER(10)', 'PARENT_ID', NULL, '父节点', 'text', 971203, 'Y', 'N', 'N', '1111111111', 'Y', 'Y', 'byPage', 30, 971201, NULL, 971200),
 ('{"key":"issummary","physical":true,"reference_table":null}', 'CHAR(1)', 'ISSUMMARY', 'N', '汇总标识', 'select', 971204, 'Y', 'N', 'N', '1111111111', 'Y', 'N', 'byPage', 40, NULL, 238, 971200),
 ('{"key":"orderno","physical":true,"reference_table":null}', 'NUMBER(10)', 'ORDERNO', '0', '序号', 'text', 971205, 'Y', 'N', 'N', '1111111111', 'Y', 'N', 'byPage', 50, NULL, NULL, 971200),
 ('{"key":"isactive","physical":true,"reference_table":null}', 'CHAR(1)', 'ISACTIVE', 'Y', '可用', 'select', 971206, 'Y', 'N', 'N', '1111111111', 'Y', 'N', 'byPage', 60, NULL, 238, 971200),
 ('{"physical":true,"key":"region","reference_table":null}', 'VARCHAR2(32)', 'REGION', 'EAST', '区域', 'text', 971207, 'Y', 'N', 'N', '1111111111', 'Y', 'Y', 'byPage', 20, NULL, NULL, 971200),
 ('{"physical":true,"key":"sys_client_id","reference_table":null}', 'NUMBER(10)', 'SYS_CLIENT_ID', NULL, '租户', 'text', 971209, 'Y', 'N', 'N', '0000000000', 'N', 'Y', 'trigger', 20, NULL, NULL, 971200),
 ('{"physical":true,"key":"sys_org_id","reference_table":null}', 'NUMBER(10)', 'SYS_ORG_ID', NULL, '组织ID', 'text', 971210, 'Y', 'N', 'N', '0000000000', 'N', 'Y', 'trigger', 20, NULL, NULL, 971200)
ON CONFLICT (id) DO NOTHING;
INSERT INTO sys_column (xhsky_source, coltype, dbname, defaultvalue, description, id, isactive, mask, modifiable, nullable, obtainmanner, orderno, sys_table_id) VALUES
 ('{"key":"id","physical":true,"synthetic":true}', 'NUMBER(10)', 'ID', NULL, 'ID', 973100, 'Y', '0000001000', 'N', 'Y', 'trigger', 10, 973000),
 ('{"key":"name","physical":true,"synthetic":true}', 'VARCHAR2(80)', 'NAME', NULL, '单据编号', 973101, 'Y', '1111111100', 'Y', 'N', 'byPage', 20, 973000),
 ('{"key":"amount_cents","physical":true,"synthetic":true}', 'NUMBER(18)', 'AMOUNT_CENTS', '0', '金额（分）', 973102, 'Y', '1111111100', 'Y', 'N', 'byPage', 30, 973000),
 ('{"key":"reviewer_id","physical":true,"synthetic":true,"reference_table":10085}', 'NUMBER(10)', 'REVIEWER_ID', NULL, '审核联系人', 973103, 'Y', '1111111100', 'Y', 'Y', 'byPage', 40, 973000),
 ('{"key":"alternate_id","physical":true,"synthetic":true,"reference_table":10085}', 'NUMBER(10)', 'ALTERNATE_ID', NULL, '备用联系人', 973104, 'Y', '1111111100', 'Y', 'Y', 'byPage', 50, 973000),
 ('{"key":"description","physical":true,"synthetic":true}', 'VARCHAR2(500)', 'DESCRIPTION', '测试夹具', '备注', 973105, 'Y', '1111111100', 'Y', 'Y', 'byPage', 60, 973000),
 ('{"key":"au_pi_id","physical":true,"synthetic":true}', 'NUMBER(10)', 'AU_PI_ID', NULL, '当前阶段', 973108, 'Y', '0000001000', 'N', 'Y', 'trigger', 90, 973000),
 ('{"key":"round_no","physical":true,"synthetic":true}', 'NUMBER(10)', 'ROUND_NO', '0', '提交轮次', 973109, 'Y', '0010101000', 'N', 'Y', 'trigger', 100, 973000),
 ('{"key":"execution_id","physical":true,"synthetic":true}', 'NUMBER(10)', 'EXECUTION_ID', NULL, '提交执行', 973110, 'Y', '0000001000', 'N', 'Y', 'trigger', 110, 973000),
 ('{"key":"ownerid","physical":true,"synthetic":true,"reference_table":10085}', 'NUMBER(10)', 'OWNERID', NULL, '创建人', 973112, 'Y', '0010101000', 'N', 'Y', 'operate', 130, 973000),
 ('{"key":"modifierid","physical":true,"synthetic":true,"reference_table":10085}', 'NUMBER(10)', 'MODIFIERID', NULL, '修改人', 973113, 'Y', '0010101000', 'N', 'Y', 'operate', 140, 973000),
 ('{"key":"creationdate","physical":true,"synthetic":true}', 'DATETIME', 'CREATIONDATE', NULL, '创建时间', 973114, 'Y', '0010101000', 'N', 'Y', 'sysdate', 150, 973000),
 ('{"key":"modifieddate","physical":true,"synthetic":true}', 'DATETIME', 'MODIFIEDDATE', NULL, '修改时间', 973115, 'Y', '0010101000', 'N', 'Y', 'sysdate', 160, 973000),
 ('{"key":"version","physical":true,"synthetic":true}', 'NUMBER(10)', 'VERSION', '1', '版本', 973116, 'Y', '0000001000', 'N', 'Y', 'trigger', 170, 973000),
 ('{"key":"sys_client_id","physical":true,"synthetic":true}', 'NUMBER(10)', 'SYS_CLIENT_ID', NULL, '租户', 973117, 'Y', '0000001000', 'N', 'Y', 'trigger', 180, 973000),
 ('{"key":"sys_org_id","physical":true,"synthetic":true}', 'NUMBER(10)', 'SYS_ORG_ID', NULL, '组织', 973118, 'Y', '0000001000', 'N', 'Y', 'trigger', 190, 973000)
ON CONFLICT (id) DO NOTHING;
INSERT INTO sys_column (xhsky_source, coltype, dbname, defaultvalue, description, id, isactive, mask, modifiable, nullable, obtainmanner, orderno, sys_limitvalue_group_id, sys_table_id) VALUES
 ('{"key":"status","physical":true,"synthetic":true}', 'NUMBER(10)', 'STATUS', '1', '单据状态', 973106, 'Y', '0010101000', 'N', 'Y', 'trigger', 70, 130102, 973000),
 ('{"key":"au_state","physical":true,"synthetic":true}', 'VARCHAR2(1)', 'AU_STATE', NULL, '审核状态', 973107, 'Y', '0010101000', 'N', 'Y', 'trigger', 80, 130100, 973000),
 ('{"key":"isactive","physical":true,"synthetic":true}', 'VARCHAR2(1)', 'ISACTIVE', 'Y', '可用', 973111, 'Y', '0010101000', 'N', 'Y', 'trigger', 120, 238, 973000)
ON CONFLICT (id) DO NOTHING;
INSERT INTO sys_directory(id,name,description,sys_tablecategory_id,sys_table_id,url,isactive)
SELECT sys_directory_id,'R0_'||sys_directory_id,description,sys_tablecategory_id,id,'table:'||lower(name),'Y'
FROM sys_table WHERE id IN (971000,971200,973000)
ON CONFLICT DO NOTHING;

INSERT INTO xhsky_group_permission(group_id,table_name,mask)
SELECT g.id,lower(t.name),CASE g.id WHEN 1 THEN t.mask ELSE 'Q' END
FROM sys_table t CROSS JOIN xhsky_group g WHERE t.id IN (971000,971200,973000) AND g.id IN (1,2)
ON CONFLICT DO NOTHING;

INSERT INTO b_groupperm(group_id,sys_directory_id,permission)
VALUES (1,973020,15) ON CONFLICT DO NOTHING;

-- The default reference label policy is description,name; the approval inbox and
-- audit buttons of the E2E specs expect the document number (NAME) as the label.
UPDATE sys_table SET dk_column_id=973101 WHERE id=973000 AND dk_column_id IS NULL;

-- Explicit approval mapping for the isolated posting fixture.
insert into sys_workflow_binding(sys_table_id,definition)
select 973000,jsonb_build_object('roles',jsonb_object_agg(k,k))
from unnest(array['status','au_state','au_pi_id','round_no','execution_id','version','isactive']) k
on conflict(sys_table_id) do nothing;

insert into public.xhsky_lifecycle_legacy(form_id,form_name,event,program,output)
values (971000,'q4_test_tree_node','AM','Q4_TEST_TREE_SAVED','void'),
       (971000,'q4_test_tree_node','AC','Q4_TEST_TREE_SAVED','void')
on conflict do nothing;
