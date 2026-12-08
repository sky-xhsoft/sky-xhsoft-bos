-- 删除六张无读取的表：ad_cxtab、bc_cxtab_file、b_user_preference、bos_c_job_resolution、
-- bos_c_message_delivery、bos_c_parameter_applied；public 与 bos_meta_runtime 中的同名表一并删除。
-- 同时去掉 bos_legacy 函数中对“打印模板（AD_CXTAB）”表单元数据的处理（该表单已不存在）。
DROP TABLE IF EXISTS bos_meta_runtime.bc_cxtab_file;
DROP TABLE IF EXISTS public.bc_cxtab_file;
DROP TABLE IF EXISTS bos_meta_runtime.ad_cxtab;
DROP TABLE IF EXISTS public.ad_cxtab;
DROP TABLE IF EXISTS public.b_user_preference;
DROP TABLE IF EXISTS public.bos_c_job_resolution;
DROP TABLE IF EXISTS public.bos_c_message_delivery;
DROP TABLE IF EXISTS public.bos_c_parameter_applied;

CREATE OR REPLACE FUNCTION bos_legacy.cx13_report_analysis()
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'pg_catalog', 'public'
AS $function$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM ad_table WHERE id=170100 AND name='AD_V_CXTAB') THEN
    RETURN; -- Fresh installs call this after seed populates the dictionary.
  END IF;
  INSERT INTO bos_legacy.r_metadata_applied(name) VALUES ('cx13-report-analysis')
  ON CONFLICT DO NOTHING;
  IF NOT FOUND THEN
    RETURN;
  END IF;

  UPDATE ad_table AS t SET ad_tablecategory_id=159
  FROM (VALUES
    (170000,'AD_V_CXTAB_CATEGORY'), (170100,'AD_V_CXTAB'),
    (170200,'AD_CXTAB_DIMENSION'), (170300,'AD_CXTAB_FACT'),
    (170500,'AD_CXTAB_JPARA'), (170600,'AD_CXTAB_REFTABLE'),
    (170650,'AD_CXTAB_DEXP'), (170700,'AD_CXTAB_SQL')
  ) AS source(id,name)
  WHERE (t.id,t.name,t.ad_tablecategory_id)=(source.id,source.name,170900)
    AND EXISTS (SELECT 1 FROM ad_tablecategory WHERE id=159 AND ad_subsystem_id=3 AND name='报表分析')
    AND EXISTS (SELECT 1 FROM ad_tablecategory WHERE id=170900 AND ad_subsystem_id=1 AND name='报表配置');

  -- The captured default view includes exactly these query conditions and list columns.
  -- Update its original arrays independently so edited layouts are retained.

  UPDATE ad_table AS t SET bos_layouts=(
    SELECT jsonb_agg(
      CASE WHEN item->>'id'='170880' AND item->>'name'='DEFAULT#2' THEN
        item || coalesce((SELECT jsonb_object_agg(key, replacement)
          FROM (VALUES
            ('orders',
              $j$[{"d":"序号","t":true,"c":"AD_V_CXTAB.ORDERNO"}]$j$::jsonb,
              $j$[{"c":"AD_V_CXTAB.AD_CXTAB_CATEGORY_ID","t":true},{"d":"序号","t":true,"c":"AD_V_CXTAB.ORDERNO"}]$j$::jsonb),
            ('conditions',
              $j$[{"d":"名称","c":"AD_V_CXTAB.NAME"},{"d":"类型","c":"AD_V_CXTAB.REPORTTYPE"},{"d":"公用","c":"AD_V_CXTAB.ISPUBLIC"},{"d":"类别","c":"AD_V_CXTAB.AD_CXTAB_CATEGORY_ID"},{"d":"事实表","c":"AD_V_CXTAB.AD_TABLE_ID"},{"d":"后台运行","c":"AD_V_CXTAB.ISBACKGROUND"},{"d":"定制报表模板","c":"AD_V_CXTAB.ATTR2"},{"d":"透视维度限制","c":"AD_V_CXTAB.USER_DIMS"},{"d":"定制编号","c":"AD_V_CXTAB.CUSTOMIZENO"},{"d":"可用","c":"AD_V_CXTAB.ISACTIVE"}]$j$::jsonb,
              $j$[{"d":"名称","c":"AD_V_CXTAB.NAME"},{"d":"类型","c":"AD_V_CXTAB.REPORTTYPE"},{"d":"公用","c":"AD_V_CXTAB.ISPUBLIC"},{"d":"类别","c":"AD_V_CXTAB.AD_CXTAB_CATEGORY_ID"},{"d":"事实表","c":"AD_V_CXTAB.AD_TABLE_ID"},{"d":"后台运行","c":"AD_V_CXTAB.ISBACKGROUND"},{"d":"定制报表模板","c":"AD_V_CXTAB.ATTR2"},{"d":"透视维度限制","c":"AD_V_CXTAB.USER_DIMS"},{"d":"可用","c":"AD_V_CXTAB.ISACTIVE"}]$j$::jsonb),
            ('selections',
              $j$[{"d":"名称","c":"AD_V_CXTAB.NAME"},{"d":"序号","c":"AD_V_CXTAB.ORDERNO"},{"d":"类型","c":"AD_V_CXTAB.REPORTTYPE"},{"d":"公用","c":"AD_V_CXTAB.ISPUBLIC"},{"d":"类别","c":"AD_V_CXTAB.AD_CXTAB_CATEGORY_ID"},{"d":"类别.序号","c":"AD_V_CXTAB.AD_CXTAB_CATEGORY_ID;ORDERNO"},{"d":"事实表","c":"AD_V_CXTAB.AD_TABLE_ID"},{"d":"事实表描述","c":"AD_V_CXTAB.AD_TABLE_ID;DESCRIPTION"},{"d":"过滤条件","c":"AD_V_CXTAB.FILTER"},{"d":"预计算程序","c":"AD_V_CXTAB.PRE_PROCEDURE"},{"d":"任务队列","c":"AD_V_CXTAB.AD_PROCESSQUEUE_ID"},{"d":"预计算标识","c":"AD_V_CXTAB.AD_PI_COLUMN_ID"},{"d":"后台运行","c":"AD_V_CXTAB.ISBACKGROUND"},{"d":"Excel模板","c":"AD_V_CXTAB.ATTR1"},{"d":"最大数据行","c":"AD_V_CXTAB.MAXROWS"},{"d":"定制编号","c":"AD_V_CXTAB.CUSTOMIZENO"},{"d":"修改人","c":"AD_V_CXTAB.MODIFIERID"},{"d":"修改时间","c":"AD_V_CXTAB.MODIFIEDDATE"},{"d":"可用","c":"AD_V_CXTAB.ISACTIVE"}]$j$::jsonb,
              $j$[{"d":"名称","c":"AD_V_CXTAB.NAME"},{"d":"序号","c":"AD_V_CXTAB.ORDERNO"},{"d":"类型","c":"AD_V_CXTAB.REPORTTYPE"},{"d":"公用","c":"AD_V_CXTAB.ISPUBLIC"},{"d":"类别","c":"AD_V_CXTAB.AD_CXTAB_CATEGORY_ID"},{"d":"事实表","c":"AD_V_CXTAB.AD_TABLE_ID"},{"d":"事实表描述","c":"AD_V_CXTAB.AD_TABLE_ID;DESCRIPTION"},{"d":"过滤条件","c":"AD_V_CXTAB.FILTER"},{"d":"任务队列","c":"AD_V_CXTAB.AD_PROCESSQUEUE_ID"},{"d":"预计算程序","c":"AD_V_CXTAB.PRE_PROCEDURE"},{"d":"预计算标识","c":"AD_V_CXTAB.AD_PI_COLUMN_ID"},{"d":"后台运行","c":"AD_V_CXTAB.ISBACKGROUND"},{"d":"Excel模板","c":"AD_V_CXTAB.ATTR1"},{"d":"最大数据行","c":"AD_V_CXTAB.MAXROWS"},{"d":"修改人","c":"AD_V_CXTAB.MODIFIERID"},{"d":"修改时间","c":"AD_V_CXTAB.MODIFIEDDATE"},{"d":"可用","c":"AD_V_CXTAB.ISACTIVE"}]$j$::jsonb)
          ) AS arrays(key, original, replacement) WHERE item->key=original), '{}'::jsonb)
      ELSE item END ORDER BY position)
    FROM jsonb_array_elements(t.bos_layouts) WITH ORDINALITY AS layout(item,position)
  )
  WHERE t.id=170100 AND t.name='AD_V_CXTAB' AND jsonb_typeof(t.bos_layouts)='array'
    AND jsonb_array_length(t.bos_layouts)>0;
  UPDATE ad_table
  SET props='{"orderby":[{"column":"AD_CXTAB_CATEGORY_ID","asc":true},{"column":"ORDERNO","asc":true}]}'
  WHERE id=170100 AND name='AD_V_CXTAB' AND coalesce(props,'')='';

  -- All four captured lists initially query available rows. A saved default
  -- object (including an explicitly empty one) takes precedence.
  UPDATE ad_table AS t SET bos_layouts=(
    SELECT jsonb_agg(
      CASE WHEN (item->>'id',item->>'name')=(source.view_id,source.view_name)
            AND NOT item ? 'defaults'
            AND item->'conditions' @> jsonb_build_array(jsonb_build_object('c',t.name||'.ISACTIVE','d','可用'))
           THEN item||'{"defaults":{"isactive":"Y"}}'::jsonb ELSE item END ORDER BY position)
    FROM jsonb_array_elements(t.bos_layouts) WITH ORDINALITY AS layout(item,position)
  )
  FROM (VALUES
    (170000,'AD_V_CXTAB_CATEGORY','0','默认'), (170100,'AD_V_CXTAB','170880','DEFAULT#2'),
    (170200,'AD_CXTAB_DIMENSION','0','默认'), (170300,'AD_CXTAB_FACT','0','默认')
  ) AS source(table_id,table_name,view_id,view_name)
  WHERE (t.id,t.name)=(source.table_id,source.table_name)
    AND jsonb_typeof(t.bos_layouts)='array' AND jsonb_array_length(t.bos_layouts)>0;

  -- The original uses the same column in the administration and analysis menus.
  -- Preserve modify bits, enable the inputs needed for standalone creation.
  UPDATE ad_column c SET mask='11'||substring(c.mask from 3)
  FROM (VALUES
    (170204,170200,'AD_CXTAB_ID','1010111101'), (170205,170200,'COLUMNLINK','1010111111'),
    (170206,170200,'DESCRIPTION','1011111111'), (170207,170200,'HIDEHTML','1010111111'),
    (170208,170200,'POSITION_','1010111111'), (170209,170200,'ORDERNO','1010111111'),
    (170210,170200,'MEASURE_ORDER','1010111111'),
    (170304,170300,'AD_CXTAB_ID','1010111101'), (170305,170300,'DESCRIPTION','1011111111'),
    (170306,170300,'AD_COLUMN_ID','1010111111'), (170307,170300,'FUNCTION_','1011111111'),
    (170308,170300,'VALUENAME','1010111111'), (170309,170300,'USERFACT','1010111111'),
    (170310,170300,'VALUEFORMAT','1011111111'), (170311,170300,'SGRADE','1011111111'),
    (170312,170300,'ORDERNO','1010111111'),
    (170218,170200,'ISACTIVE','0011101001'), (170320,170300,'ISACTIVE','0011101001')
  ) AS source(id,table_id,dbname,mask)
  WHERE (c.id,c.ad_table_id,c.dbname,c.mask)=(source.id,source.table_id,source.dbname,source.mask);

  -- Restore form order and note the difference between configuration and execution.
  UPDATE ad_column SET orderno=81
  WHERE id=170114 AND ad_table_id=170100 AND dbname='AD_PROCESSQUEUE_ID' AND orderno=82;
  UPDATE ad_column c SET mask=overlay(overlay(c.mask placing '0' from 2 for 1) placing '0' from 4 for 1),
    modifiable='N'
  FROM (VALUES
    (170112,'FILTER','1111101101'), (170113,'PRE_PROCEDURE','1111111111'),
    (170115,'AD_PI_COLUMN_ID','1111111111'), (170116,'ISBACKGROUND','1111111111'),
    (170119,'ATTR1','1111101101'), (170120,'ATTR2','1111001001')
  ) AS source(id,dbname,mask)
  WHERE (c.id,c.ad_table_id,c.dbname,c.mask,c.modifiable)=(source.id,170100,source.dbname,source.mask,'Y');
  UPDATE ad_column c SET comments=source.note,show_comments='Y'
  FROM (VALUES
    (170112,'FILTER','Y','未迁移：原SQL、预计算程序、计算表达式或版式路径仅保存为配置证据，不执行。',
      '原 SQL 过滤条件只读。可在“定义维度和度量”中设置受控过滤。'),
    (170113,'PRE_PROCEDURE','Y','未迁移：原SQL、预计算程序、计算表达式或版式路径仅保存为配置证据，不执行。',
      'Oracle 预计算程序只读，本系统不执行。'),
    (170114,'AD_PROCESSQUEUE_ID','N','所有的报表都是以任务的方式运行，这里决定任务所在的队列',
      '保留任务队列关联。报表由本系统同步生成，旧队列不执行本报表。'),
    (170115,'AD_PI_COLUMN_ID','N','当定义了预计算程序，预计算程序将结果写入事实表，并将结果记录都以AD_PI_ID值做标记，标记写入本字段指明的字段中',
      '原预计算标识只读。事实表的 NUMBER(10) 字段供旧程序写入实例号。'),
    (170116,'ISBACKGROUND','N','当前报表在设置好条件后是否立刻查询，还是通过文件方式让客户下载',
      '原后台运行设置只读。运行报表时同步生成。'),
    (170117,'OWNERID_ASSIGN','Y','指派动作尚未迁移；此字段只保存配置，不改变创建人。',
      '选择指派人后先保存，再点击“指派创建人”。'),
    (170119,'ATTR1','Y','未迁移：原SQL、预计算程序、计算表达式或版式路径仅保存为配置证据，不执行。',
      '旧 Excel 模板路径只读。导出使用本系统的 CSV/XLSX 格式。'),
    (170120,'ATTR2','Y','未迁移：原SQL、预计算程序、计算表达式或版式路径仅保存为配置证据，不执行。',
      '旧 JRXML 路径只读。识别参数可粘贴 JRXML 声明。单对象打印附件在“打印模板（AD_CXTAB）”维护。')
  ) AS source(id,dbname,old_show,old_note,note)
  WHERE (c.id,c.ad_table_id,c.dbname)=(source.id,170100,source.dbname)
    AND (c.show_comments,c.comments)=(source.old_show,source.old_note);

  -- Original relation order/modes. Leave administrator edits and deleted relations alone.
  UPDATE ad_refbytable r
  SET orderno=source.new_order,description=source.new_label,
      assoctype=source.new_assoc,inlinemode=source.new_inline,displaymode=source.new_mode
  FROM (VALUES
    (170200,170204,10,'维度定义',50,'维度定义','n','Y','T'),
    (170300,170304,20,'度量定义',60,'度量定义','n','Y','T'),
    (170500,170504,30,'参数定义',10,'参数定义','n','Y','T'),
    (170600,170609,40,'引用表',20,'关联表','n','Y','T'),
    (170650,170659,50,'报表模板下载',40,'报表模板下载','1','N','T'),
    (170700,170710,60,'报表模板语句',30,'报表模板语句','1','N','T')
  ) AS source(child_id,child_fk,old_order,old_label,new_order,new_label,new_assoc,new_inline,new_mode)
  WHERE (r.ad_table_id,r.ad_refby_table_id,r.ad_refby_column_id,r.orderno,r.description)=
    (170100,source.child_id,source.child_fk,source.old_order,source.old_label)
    AND r.assoctype='n' AND r.inlinemode='Y' AND r.displaymode='T'
    AND r.isactive='Y' AND r.modifierid IS NULL AND coalesce(r.filter,'')='';

  -- Keep option identities, references, labels and custom options. Correct stock order.
  UPDATE ad_limitvalue AS v SET orderno=source.new_order
  FROM (VALUES
    (170801001,170801,'H','行',0,20),
    (170801002,170801,'V','列',10,10),
    (170802001,170802,'A','从小到大',0,10),
    (170802002,170802,'D','从大到小',10,20),
    (170803001,170803,'AVG','平均',0,20),
    (170803002,170803,'COUNT','计数',10,50),
    (170803003,170803,'MAX','最大',20,30),
    (170803004,170803,'MEDIAN','中间值',30,80),
    (170803005,170803,'MIN','最小',40,40),
    (170803006,170803,'STDEV','均方差',50,70),
    (170803007,170803,'SUM','累计',60,10),
    (170803008,170803,'VAR','平均差',70,60),
    (170804001,170804,'###,###,###','千位分隔(1,200)',0,30),
    (170804002,170804,'###,###,##0.00','千位分隔和百分(1,200.00)',10,40),
    (170804003,170804,'#0','整数(12)',20,10),
    (170804004,170804,'#0.00','含百分位(0.12)',30,20),
    (170804005,170804,'#0.0000','含万分位(0.1212)',40,22),
    (170804006,170804,'0%','整百分比(12%)',50,50),
    (170804007,170804,'0.00%','2位小数百分比(12.00%)',60,60),
    (170805001,170805,'L','列表打印',0,20),
    (170805002,170805,'P','单对象打印',10,30),
    (170805003,170805,'S','统计报表',20,5)
  ) AS source(id,group_id,value,label,old_order,new_order)
  WHERE (v.id,v.ad_limitvalue_group_id,v.value,v.description,v.orderno)=
    (source.id,source.group_id,source.value,source.label,source.old_order);

  -- Trusted presentation-only fields. DBNAME is source evidence, never an executable expression.
  INSERT INTO ad_column(id,ad_table_id,name,dbname,description,coltype,nullable,mask,modifiable,
    obtainmanner,displaytype,orderno,displayrows,displaycols,displaywidth,bos_source,isactive)
  SELECT f.id,t.id,t.name||'.'||f.dbname,f.dbname,f.label,f.coltype,'Y',f.mask,'N',
    'trigger',f.control,f.orderno,f.rows,f.cols,f.width,
    jsonb_build_object('physical',false,'key',f.key,'legacy_id',f.legacy_id::text),'Y'
  FROM (VALUES
    (178910,170000,'AD_V_CXTAB_CATEGORY','(AD_CXTAB_CATEGORY.ID+111)','分隔','VARCHAR2(30)','1010001001','blank',999,1,2,20,'ba_separator',23385),
    (178920,170100,'AD_V_CXTAB','(AD_CXTAB.ID+30)','指派创建人','NUMBER(10)','0010001001','button',87,1,2,20,'ba_assign_owner',62689),
    (178921,170100,'AD_V_CXTAB','AD_CXTAB.ID+23','定义维度和度量','NUMBER(10)','0010001001','button',90,1,1,20,'ba_define',20040),
    (178922,170100,'AD_V_CXTAB','(AD_CXTAB.ID+10)','识别参数','NUMBER(10)','0010001001','button',92,1,1,20,'ba_recognize',24487),
    (178923,170100,'AD_V_CXTAB','(AD_CXTAB.ID+11)','查看报表SQL','NUMBER(10)','0010001001','button',94,1,1,20,'ba_plan',24488),
    (178924,170100,'AD_V_CXTAB','(AD_CXTAB.ID+12)','快速复制','NUMBER(10)','0010001001','button',95,1,1,20,'ba_copy',24959),
    (178925,170100,'AD_V_CXTAB','AD_CXTAB.ID+1','前置处理','VARCHAR2(30)','0000000000','hr',100,1,2,20,'ba_preprocess',19959),
    (178926,170100,'AD_V_CXTAB','(AD_CXTAB.ID+111)','分隔','VARCHAR2(30)','1010001001','blank',125,1,2,20,'ba_separator',22957),
    (178927,170100,'AD_V_CXTAB','(AD_CXTAB.ID+100)','日志','VARCHAR2(30)','0010001001','hr',1000,1,1,20,'ba_logs',19967),
    (178930,170200,'AD_CXTAB_DIMENSION','(AD_CXTAB_V_DIMENSION.ID+111)','分隔','VARCHAR2(30)','1010001001','blank',999,1,2,20,'ba_separator',139081),
    (178931,170200,'AD_CXTAB_DIMENSION','(AD_CXTAB_V_DIMENSION.ID+100)','日志','varchar2(30)','0010011001','hr',1000,1,1,20,'ba_logs',139082),
    (178940,170300,'AD_CXTAB_FACT','(AD_CXTAB_V_FACT.ID+111)','分隔','VARCHAR2(30)','1010001001','blank',999,1,2,20,'ba_separator',139063),
    (178941,170300,'AD_CXTAB_FACT','(AD_CXTAB_V_FACT.ID+100)','日志','varchar2(30)','0010011001','hr',1000,1,1,20,'ba_logs',139064),
    (178950,170500,'AD_CXTAB_JPARA','(AD_CXTAB_JPARA.ID+100)','日志','varchar2(30)','0010011001','hr',1000,1,1,20,'ba_logs',24499),
    (178960,170600,'AD_CXTAB_REFTABLE','(AD_CXTAB_REFTABLE.ID+100)','日志','varchar2(30)','0010011001','hr',1000,1,1,20,'ba_logs',33729),
    (178970,170650,'AD_CXTAB_DEXP','(AD_CXTAB_DEXP.ID+100)','日志','varchar2(30)','0010011001','hr',1000,1,1,20,'ba_logs',56819),
    (178980,170700,'AD_CXTAB_SQL','(AD_CXTAB_SQL.ID+100)','日志','varchar2(30)','0010011001','hr',1000,1,1,20,'ba_logs',59734)
  ) AS f(id,table_id,table_name,dbname,label,coltype,mask,control,orderno,rows,cols,width,key,legacy_id)
  JOIN ad_table t ON (t.id,t.name)=(f.table_id,f.table_name)
  WHERE NOT EXISTS (SELECT 1 FROM ad_column c WHERE c.ad_table_id=t.id AND upper(c.dbname)=upper(f.dbname))
  ON CONFLICT DO NOTHING;
END
$function$;


CREATE OR REPLACE FUNCTION bos_legacy.r_apply_menu_structure()
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'pg_catalog', 'public'
AS $function$
BEGIN
  IF to_regclass('public.ad_tablecategory') IS NULL OR NOT EXISTS (SELECT 1 FROM ad_tablecategory WHERE id = 100) THEN
    RETURN; -- before the first seed; the seed calls this again
  END IF;
  IF EXISTS (SELECT 1 FROM bos_legacy.r_metadata_applied WHERE name = 'menu-2026-11-14') THEN
    RETURN;
  END IF;
  -- 1. 系统管理的类别顺序与合并
  UPDATE ad_tablecategory SET orderno = v.orderno, modifieddate = now()
    FROM (VALUES (100, 10), (170900, 20), (150099, 30), (110000, 520), (120001, 530)) AS v(id, orderno)
   WHERE ad_tablecategory.id = v.id;
  UPDATE ad_table SET ad_tablecategory_id = 150099, modifieddate = now() WHERE ad_tablecategory_id IN (120002, 170901);
  UPDATE ad_tablecategory SET isactive = 'N', modifieddate = now()
   WHERE id IN (120002, 170901) AND NOT EXISTS (SELECT 1 FROM ad_table t WHERE t.ad_tablecategory_id = ad_tablecategory.id);
  UPDATE ad_table t SET orderno = v.orderno, modifieddate = now()
    FROM (VALUES
    ('AD_SYSCOMMAND',5),
    ('AD_V_CXTAB_CATEGORY',60),
    ('AD_V_CXTAB',70),
    ('AD_CXTAB_DIMENSION',120),
    ('AD_LISTDATACONF',30),
    ('AD_LISTUICONF',40),
    ('AD_OBJUICONF',50),
    ('DW_TOOLS',60),
    ('T_MONTH',80),
    ('T_DAY',250),
    ('AD_CXTAB_FACT',130),
    ('DIRECTORY',35),
    ('AD_ACTION',40),
    ('AD_QUERY',100),
    ('AD_CXTAB_JPARA',115),
    ('AD_CXTAB_REFTABLE',116),
    ('AD_CXTAB_DEXP',118),
    ('AD_CXTAB_SQL',117),
    ('AD_REPORT',140),
    ('GROUPS',30),
    ('AU_PHASE_USER',35),
    ('AU_PHASE',40),
    ('U_COMMENTS',10),
    ('AU_PI_USER',15),
    ('AU_PROCESS',20),
    ('AU_PROCESS_TPL',30),
    ('AD_LIMITVALUE',50),
    ('AD_OPTION',20),
    ('AD_ACCORDION',160),
    ('AD_TABLECATEGORY',10),
    ('AD_SEQUENCE',120),
    ('C_BEGIINNINGITEM',351),
    ('U_MESSAGE_ADDR',41),
    ('AD_USER_ATTR',41),
    ('AD_TRIGGER',500),
    ('AD_PROCESSQUEUE',510),
    ('AD_PARAM',80),
    ('AD_SUBSYSTEM',8),
    ('U_NOTICE2',30),
    ('AD_V_PARAM',80),
    ('AD_COLUMNSGRADE',100),
    ('USERS',10),
    ('AD_COLUMN',30),
    ('AD_TABLE',20),
    ('AD_LIMITVALUE_GROUP',45),
    ('AD_SYSMODEL',6),
    ('AD_PINSTANCE_PARA',540),
    ('AD_PINSTANCE_LOG',550),
    ('AD_PROCESS_PARA',560),
    ('C_BEGIINNING_STORYITEM',352),
    ('AD_PROCESS',520),
    ('AD_PINSTANCE',530),
    ('C_BEGIINNING',350),
    ('U_MESSAGE',40),
    ('AD_REFBYTABLE',70)
    ) AS v(name, orderno)
   WHERE upper(t.name) = v.name;
  -- 3. 工作流到系统管理
  UPDATE ad_tablecategory SET ad_subsystem_id = 1, orderno = 540, modifieddate = now() WHERE id = 130001;
  INSERT INTO ad_tablecategory(id, name, ad_subsystem_id, orderno, isactive)
  VALUES (159, '报表分析', 3, 500, 'Y') ON CONFLICT (id) DO NOTHING;
  -- 2. 取消报表中心

  UPDATE ad_subsystem SET isactive = 'N', modifieddate = now() WHERE id IN (4, 140009);
  UPDATE ad_tablecategory SET isactive = 'N', modifieddate = now() WHERE id = 140008;
  INSERT INTO bos_legacy.r_metadata_applied(name) VALUES ('menu-2026-11-14');
END
$function$;

