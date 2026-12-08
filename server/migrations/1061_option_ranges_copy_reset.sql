-- H11. System IDs 190000–190099 are reserved; 190000–190002 are used:
-- 190000–190002 the SYS_OPTION fields VALUE_MIN / VALUE_MAX / LEGACY_VALUES.
-- Personal options declare their own integer range and the stored values of
-- older clients they replace, instead of the server naming REFTIME,
-- MESSAGES_RELOADTIME and ALERT_SOUND. SYS_COLUMN.PROPS copy_reset marks a field
-- that a copy resets to its default, like the status roles of approval forms.
-- SYS_SUBSYSTEM.SIDEBAR_STYLE (1052) is required: its form default is the
-- column default, so a new subsystem need not name it.
alter table public.sys_option
    add column value_min numeric,
    add column value_max numeric,
    add column legacy_values text;

-- Factory options only (id and name), and only while still unset.
update public.sys_option o set value_min=coalesce(o.value_min,v.lo),value_max=coalesce(o.value_max,v.hi),
    legacy_values=coalesce(o.legacy_values,v.legacy)
from (values
 (120202,'ALERT_SOUND',null::numeric,null::numeric,
  '{"/flash/sound/ringin.flv":"sound1","/flash/sound/sound1.flv":"sound2","/flash/sound/sound2.flv":"sound3","/flash/sound/sound3.flv":"sound4","/flash/sound/sound4.flv":"sound5","/flash/sound/sound5.flv":"sound6","/flash/sound/sound6.flv":"sound7"}'),
 (120206,'MESSAGES_RELOADTIME',0,86400,null),
 (120207,'REFTIME',1,86400,null)
) v(id,name,lo,hi,legacy)
where o.id=v.id and upper(o.name)=v.name;

-- SYS_OPTION fields.
select public.xhsky_upgrade_system_form('1061_option_ranges_copy_reset.sql','sys_column',f.id,null,
    jsonb_build_object('sys_table_id',14423,'name','SYS_OPTION.'||f.dbname,'dbname',f.dbname,'description',f.label,
        'orderno',f.orderno,'mask','1111111001','coltype',f.coltype,'nullable','Y','modifiable','Y','isactive','Y',
        'displaytype',f.display,'displaycols',1,'displayrows',f.rows,'displaywidth',20,'obtainmanner','byPage',
        'comments',f.comments,'show_comments','Y'),
    '{"table_name":"SYS_OPTION"}')
from (values
 (190000,'VALUE_MIN','最小值','NUMBER(18)',117,'text',1,'设置后，值必须是不小于它的整数'),
 (190001,'VALUE_MAX','最大值','NUMBER(18)',118,'text',1,'设置后，值必须是不大于它的整数'),
 (190002,'LEGACY_VALUES','旧值映射','VARCHAR2(4000)',119,'json',3,'JSON 对象：旧客户端保存的值 → 当前选项值，保存时换算')
) f(id,dbname,label,coltype,orderno,display,rows,comments);

-- LST-02: an announcement copy starts from the default status again.
select public.xhsky_upgrade_system_form('1061_option_ranges_copy_reset.sql','sys_column',187811,
    '{"props":null}','{"props":"{\"copy_reset\":true}"}',
    '{"sys_table_id":187801,"table_name":"SYS_ANNOUNCEMENT","dbname":"STATUS"}');

select public.xhsky_upgrade_system_form('1061_option_ranges_copy_reset.sql','sys_column',189126,
    '{"defaultvalue":null}','{"defaultvalue":"standard"}',
    '{"sys_table_id":14443,"table_name":"SYS_SUBSYSTEM","dbname":"SIDEBAR_STYLE"}');
