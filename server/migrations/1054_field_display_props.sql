-- H6. System IDs 189300–189399 are reserved; 189300–189309 are used:
-- 189300–189302 the SYS_COLUMN fields DISPLAY_PROPS / VISIBLE_WHEN / CLEAR_WHEN_HIDDEN,
-- 189303–189309 the registered display types of option group 144.
-- DISPLAY_PROPS: JSON object of display parameters (target_table_path, type_field,
-- number format, ...). VISIBLE_WHEN: G2 condition list (all must hold; adds "in").
-- CLEAR_WHEN_HIDDEN=Y: the server stores NULL while the condition hides the field.
alter table public.sys_column
    add column display_props text,
    add column visible_when text,
    add column clear_when_hidden text;

select public.xhsky_upgrade_system_form('1054_field_display_props.sql','sys_column',189300,null,
    '{"sys_table_id":10003,"name":"SYS_COLUMN.DISPLAY_PROPS","dbname":"DISPLAY_PROPS","description":"显示属性","orderno":362,"mask":"1111001000","coltype":"VARCHAR2(4000)","nullable":"Y","modifiable":"Y","isactive":"Y","displaytype":"json","displayrows":4,"displaycols":2,"displaywidth":60,"obtainmanner":"byPage","show_comments":"Y","comments":"JSON 对象：target_table_path、type_field、types、item_key、reference_table、field_filter、value、placeholder、multiple、group_key、format（symbol、decimals、min_decimals、thousands）"}',
    '{"table_name":"SYS_COLUMN"}');
select public.xhsky_upgrade_system_form('1054_field_display_props.sql','sys_column',189301,null,
    '{"sys_table_id":10003,"name":"SYS_COLUMN.VISIBLE_WHEN","dbname":"VISIBLE_WHEN","description":"显示条件","orderno":364,"mask":"1111001000","coltype":"VARCHAR2(4000)","nullable":"Y","modifiable":"Y","isactive":"Y","displaytype":"json","displayrows":3,"displaycols":2,"displaywidth":60,"obtainmanner":"byPage","show_comments":"Y","comments":"条件数组，全部满足时显示：[{\"field\":\"displaytype\",\"op\":\"in\",\"values\":[\"button\"]}]；运算符 eq、ne、empty、present、in"}',
    '{"table_name":"SYS_COLUMN"}');
select public.xhsky_upgrade_system_form('1054_field_display_props.sql','sys_column',189302,null,
    '{"sys_table_id":10003,"name":"SYS_COLUMN.CLEAR_WHEN_HIDDEN","dbname":"CLEAR_WHEN_HIDDEN","description":"隐藏时清空","orderno":366,"mask":"1111001000","coltype":"CHAR(1)","nullable":"Y","modifiable":"Y","isactive":"Y","displaytype":"check","defaultvalue":"N","obtainmanner":"byPage"}',
    '{"table_name":"SYS_COLUMN"}');

insert into public.sys_limitvalue(id,sys_limitvalue_group_id,orderno,value,description,isactive) values
    (189303,144,120,'legend-select','图例选择','Y'),
    (189304,144,121,'condition','条件编辑','Y'),
    (189305,144,122,'multi-ref-json','多选引用（JSON）','Y'),
    (189306,144,123,'target-field','目标表字段','Y'),
    (189307,144,124,'typed-value','按类型取值','Y'),
    (189308,144,125,'line-list','逐行列表','Y'),
    (189309,144,126,'sound','提示音','Y');

-- Factory fields: one delta per record. Customized or missing records are
-- skipped and reported by the upgrade ledger.
create function pg_temp.h6_field(field_id bigint, form_id bigint, field_name text, previous jsonb, next jsonb)
returns void language sql as $$
    select public.xhsky_upgrade_system_form('1054_field_display_props.sql','sys_column',field_id,previous,next,
        jsonb_build_object('sys_table_id',form_id,'table_name',(select name from public.sys_table where id=form_id),'dbname',field_name))
$$;

-- CAT-06: legend choices of the edited table.
select pg_temp.h6_field(187800,10010,'SHOW_LEGENDS','{"displaytype":"multiselect","display_props":null}',
    '{"displaytype":"legend-select","display_props":"{\"multiple\":true}"}');
-- CAT-07: the bound action only applies to button fields.
select pg_temp.h6_field(187936,10003,'ACTION_ID','{"visible_when":null,"clear_when_hidden":null}',
    '{"visible_when":"[{\"field\":\"displaytype\",\"op\":\"in\",\"values\":[\"button\",\"obj_button\"]}]","clear_when_hidden":"Y"}');
-- WF-02 / WF-04: workflow conditions, approvers and target-table fields.
select pg_temp.h6_field(v.id,v.tid,v.dbname,jsonb_build_object('displaytype',v.old_display,'display_props',null),
    jsonb_build_object('displaytype',v.display,'display_props',v.props))
from (values
    (131041,130012,'FILTEROBJ','workflow-rule','condition','{"target_table_path":["sys_table_id"]}'),
    (131065,130013,'FILTEROBJ','workflow-rule','condition','{"target_table_path":["sys_table_id"]}'),
    (131066,130013,'USERFILTER','workflow-rule','multi-ref-json','{"reference_table":"sys_users","item_key":"ids"}'),
    (131067,130013,'USERLINK','workflow-rule','target-field','{"target_table_path":["sys_table_id"],"reference_table":"sys_users","value":"key","placeholder":"选择关联用户字段"}'),
    (131070,130013,'SYS_COLUMN1_ID','text','target-field','{"target_table_path":["sys_table_id"],"field_filter":"physical","value":"id","placeholder":"选择流程表的字段"}'),
    (131071,130013,'SYS_COLUMN2_ID','text','target-field','{"target_table_path":["sys_table_id"],"field_filter":"physical","value":"id","placeholder":"选择流程表的字段"}'),
    (131072,130013,'SYS_COLUMN3_ID','text','target-field','{"target_table_path":["sys_table_id"],"field_filter":"physical","value":"id","placeholder":"选择流程表的字段"}'),
    (131087,130014,'USERLINK','workflow-rule','target-field','{"target_table_path":["au_phase_id","au_process_id","sys_table_id"],"reference_table":"sys_users","value":"key","placeholder":"选择关联用户字段"}'),
    (131110,130015,'FILTEROBJ','workflow-rule','condition','{"target_table_path":["au_process_id","sys_table_id"]}'),
    (131111,130015,'USERFILTER','workflow-rule','multi-ref-json','{"reference_table":"sys_users","item_key":"ids"}'),
    (131122,130015,'SYS_COLUMN1_ID','text','target-field','{"target_table_path":["au_process_id","sys_table_id"],"field_filter":"physical","value":"id","placeholder":"选择流程表的字段"}'),
    (131123,130015,'SYS_COLUMN2_ID','text','target-field','{"target_table_path":["au_process_id","sys_table_id"],"field_filter":"physical","value":"id","placeholder":"选择流程表的字段"}'),
    (131124,130015,'SYS_COLUMN3_ID','text','target-field','{"target_table_path":["au_process_id","sys_table_id"],"field_filter":"physical","value":"id","placeholder":"选择流程表的字段"}')
) v(id,tid,dbname,old_display,display,props);
-- SYS-03: the parameter value follows its value type; the editor hint becomes the field comment.
select pg_temp.h6_field(v.id,v.tid,'VALUE',
    '{"displaytype":"textarea","display_props":null,"comments":null,"show_comments":"N"}',
    '{"displaytype":"typed-value","display_props":"{\"type_field\":\"valuetype\",\"types\":{\"B\":\"boolean\",\"D\":\"date\"}}","comments":"数字按精确十进制校验；布尔与长文本是不同类型。未登记的消费者显示“生效方式待确认”。","show_comments":"Y"}')
from (values (18947,12729),(109674,21967)) v(id,tid);
-- SYS-04: local recipient addresses, one per line.
select pg_temp.h6_field(63275,17655,'RECIPIENTS','{"displaytype":"textarea","display_props":null}',
    '{"displaytype":"line-list","display_props":"{\"item_key\":\"addresses\",\"placeholder\":\"每行一个地址，例如 local:alice；默认只记录，不外发\"}"}');

-- CAT-08: legacy "分隔" placeholders without a display type are blank cells;
-- the report "日志" sections carry their group key in the configuration.
select pg_temp.h6_field(c.id,c.sys_table_id,c.dbname,'{"displaytype":"text"}','{"displaytype":"blank"}')
from public.sys_column c
where c.id in (131008,131025,131047,131089,131113,150110,150131,150152) and c.description='分隔';
select pg_temp.h6_field(c.id,c.sys_table_id,c.dbname,'{"display_props":null}','{"display_props":"{\"group_key\":\"logs\"}"}')
from public.sys_column c
where c.id between 1 and 999999 and lower(c.displaytype) in ('hr','obj_hr') and c.xhsky_source->>'key'='ba_logs';
-- Site forms (outside the system ID range) get the same configuration directly.
-- Each rewritten field leaves a receipt in the upgrade ledger (reason null:
-- applied, not a conflict) so the change can be traced to this migration.
with changed as (
    update public.sys_column set displaytype='blank'
    where id>=1000000 and description='分隔' and coalesce(displaytype,'') in ('','text')
      and dbname like '(%' and dbname not like '%;%'
      and ref_column_id is null and coalesce(xhsky_source->>'reference_table','0') in ('0','')
    returning id
)
insert into public.xhsky_form_upgrade(migration,relation_name,record_id,delta_hash)
select '1054_field_display_props.sql','sys_column',id,md5('{"displaytype":"blank"}') from changed
on conflict do nothing;
with changed as (
    update public.sys_column set display_props='{"group_key":"logs"}'
    where id>=1000000 and lower(displaytype) in ('hr','obj_hr') and xhsky_source->>'key'='ba_logs' and display_props is null
    returning id
)
insert into public.xhsky_form_upgrade(migration,relation_name,record_id,delta_hash)
select '1054_field_display_props.sql','sys_column',id,md5('{"display_props":{"group_key":"logs"}}') from changed
on conflict do nothing;
