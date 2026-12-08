-- I5. System IDs 190600–190699 are reserved; 190600–190601 register the
-- generic display types json-form and scope-condition in option group 144.
-- Existing SYS_ACTION fields 33625 (FILTER) and 190400 (MANAGED_OPTIONS) are
-- upgraded through the normal system-form ledger; site-customized values win.
insert into public.sys_limitvalue(id,sys_limitvalue_group_id,orderno,value,description,isactive) values
    (190600,144,127,'json-form','结构化 JSON 表单','Y'),
    (190601,144,128,'scope-condition','可视化范围条件','Y');

-- 1065 registered "json". Some installations already use the reported
-- textarea presentation. Normalize only this exact legacy configuration
-- before applying the same product delta on both installation paths.
update public.sys_column set displaytype='json'
where id=190400 and name='SYS_ACTION.MANAGED_OPTIONS' and sys_table_id=15310
  and dbname='MANAGED_OPTIONS' and displaytype='textarea' and display_props is null
  and exists (select from public.xhsky_form_upgrade_property
              where relation_name='sys_column' and record_id=190400 and property='displaytype'
                and applied_value='"json"'::jsonb and not customized);

-- The schema is display metadata, not an action-specific frontend contract.
-- parameters contains object rows; events contains scalar select items.
select public.xhsky_upgrade_system_form('1067_action_display_controls.sql','sys_column',190400,
    '{"displaytype":"json","display_props":null}',
    jsonb_build_object(
        'displaytype','json-form',
        'display_props','{"schema":{"parameters":{"label":"参数","type":"list","fields":{"key":{"label":"参数键","type":"text","required":true,"placeholder":"小写字母、数字和下划线"},"label":{"label":"显示名称","type":"text","required":true},"required":{"label":"必填","type":"boolean"},"table":{"label":"引用目标表（留空为文本参数）","type":"text","placeholder":"例如 crm_account"}}},"permission":{"label":"来源行权限","type":"select","options":[{"value":"modify","label":"修改（默认）"},{"value":"assign","label":"分配"},{"value":"claim","label":"领取"},{"value":"delegate","label":"转授"}]},"events":{"label":"订阅事件","type":"list","item":{"label":"事件","type":"select","options":[{"value":"submit","label":"提交"},{"value":"unsubmit","label":"反提交"},{"value":"complete","label":"完成"},{"value":"notify","label":"通知"}]}}}}'
    ),
    '{"sys_table_id":15310,"table_name":"SYS_ACTION","dbname":"MANAGED_OPTIONS"}');

-- target_table_path points from this row's sys_table_id to SYS_TABLE. The
-- server resolves target_path_tables in the model; the editor then reads the
-- published target model and stores field keys in the existing G2 filter JSON.
select public.xhsky_upgrade_system_form('1067_action_display_controls.sql','sys_column',33625,
    '{"displaytype":"textarea","display_props":null}',
    jsonb_build_object(
        'displaytype','scope-condition',
        'display_props','{"target_table_path":["sys_table_id"]}'
    ),
    '{"sys_table_id":15310,"table_name":"SYS_ACTION","dbname":"FILTER"}');

-- Both filters also accept historical text conditions through ParseTableScope.
-- Keep their original raw editing path alongside the visual scope editor.
select public.xhsky_upgrade_system_form('1067_action_display_controls.sql','sys_column',id,
    jsonb_build_object('displaytype',prior,'display_props',null),
    jsonb_build_object('displaytype','scope-condition','display_props',
        jsonb_build_object('target_table_path',jsonb_build_array(step),'legacy_filter',true)::text),
    jsonb_build_object('sys_table_id',owner_id,'table_name',owner_name,'dbname','FILTER'))
from (values (125,'textarea','id',10010,'SYS_TABLE'),
             (160108,'text','sys_table_id',160100,'SYS_REFBYTABLE')) f(id,prior,step,owner_id,owner_name);
