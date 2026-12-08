-- H11b. System IDs 190100–190199 are reserved; 190100 is used:
-- 190100 the SYS_PARAM field VALUE_REQUIRED.
-- A parameter definition can require a value (SYS_PARAM.VALUE_REQUIRED): the
-- value cannot be cleared and the parameter cannot be disabled. The business
-- time zone (1058) is required; a server that still finds no usable value
-- falls back to the G6 time-rule zone and tells the page.
alter table public.sys_param add column value_required char(1) not null default 'N'
    check (value_required in ('Y','N'));
update public.sys_param set value_required='Y' where name='business.timezone';

-- SYS_PARAM field, after IS_CHECK (110802) and with the same Y/N choices.
select public.xhsky_upgrade_system_form('1062_required_parameters_baselines.sql','sys_column',190100,null,
    jsonb_build_object('sys_table_id',12729,'name','SYS_PARAM.VALUE_REQUIRED','dbname','VALUE_REQUIRED',
        'description','值必填','orderno',145,'mask','1111011111','coltype','CHAR(1)','nullable','Y',
        'modifiable','Y','isactive','Y','displaytype','check','displaycols',2,'displayrows',10,'displaywidth',100,
        'obtainmanner','select','sys_limitvalue_group_id',238,'defaultvalue','N',
        'comments','是：参数值不能清空，参数不能停用','show_comments','Y'),
    '{"table_name":"SYS_PARAM"}');

-- Factory baselines of the system forms that 1052–1060 inserted directly,
-- recorded as 1044 does: every property's product value, not customized. An
-- existing property (for example 1061's SIDEBAR_STYLE default) is kept.
with records(relation_name,id,properties) as (
    select 'sys_table',id,to_jsonb(t) from public.sys_table t
    where id in (189100,189500,189700,189750,189800)
    union all select 'sys_directory',id,to_jsonb(d) from public.sys_directory d
    where id in (189114,189501,189770,189771,189826)
    union all select 'sys_column',id,to_jsonb(c) from public.sys_column c
    where id between 189101 and 189105 or id between 189120 and 189126 or id between 189502 and 189507
       or id between 189701 and 189740 or id between 189751 and 189761 or id=189775
       or id between 189801 and 189822 or id=189900
)
insert into public.xhsky_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
select r.relation_name,r.id,p.key,p.value,p.value,false
from records r cross join lateral jsonb_each(r.properties-'id') p
on conflict (relation_name,record_id,property) do nothing;
