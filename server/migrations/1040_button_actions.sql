-- F5-05. System IDs 188003–188015 are the thirteen default actions.
-- 188016/188017 register the action type/placement, 188018 the effect key.
alter table public.sys_action add column ui_effect text;

insert into public.sys_limitvalue(id,sys_limitvalue_group_id,orderno,value,description,isactive)
values (188016,110101,80,'ui','受管界面','Y'),(188017,110100,80,'fieldbutton','按钮字段','Y');
select public.bos_upgrade_system_form('1040_button_actions.sql','sys_column',188018,null,
    '{"sys_table_id":15310,"name":"SYS_ACTION.UI_EFFECT","dbname":"UI_EFFECT","description":"受管界面效果","orderno":345,"mask":"1111001000","coltype":"VARCHAR2(80)","nullable":"Y","modifiable":"Y","isactive":"Y","displaytype":"text","obtainmanner":"byPage"}',
    '{"table_name":"SYS_ACTION"}');
select public.bos_upgrade_system_form('1040_button_actions.sql','sys_column',187936,
    '{"description":"按钮绑定动作","filter":null}',
    '{"description":"按钮动作","filter":"{\"kind\":\"and\",\"terms\":[{\"kind\":\"predicate\",\"field\":\"sys_table_id\",\"op\":\"eq\",\"context\":\"record.sys_table_id\"},{\"kind\":\"predicate\",\"field\":\"isactive\",\"op\":\"eq\",\"values\":[\"Y\"]}]}"}',
    '{"sys_table_id":10003,"table_name":"SYS_COLUMN","dbname":"ACTION_ID"}');

-- This conversion reads only the supplied catalog. A missing field stays
-- deleted, and any existing explicit action binding wins. A reused action
-- name or numeric slot must be resolved by the installer before retrying.
create function public.bos_button_compat(s jsonb) returns jsonb language plpgsql as $$
declare
    m record;
    c jsonb;
    a jsonb;
    actions jsonb := coalesce(nullif(s->'sys_action','null'::jsonb),'[]'::jsonb);
    bindings jsonb := '{}';
    aid bigint;
    action_name text;
begin
    for m in select * from (values
        (188003,'sys_users','SYS_USERS.ID+0','identity.password','修改密码',true),
        (188004,'sys_groups','(SYS_GROUPS.ID+2)','identity.permissions','配置权限',true),
        (188005,'sys_trigger','(SYS_TRIGGER.ID+10)','jobs.trigger.check','检查表达式',true),
        (188006,'sys_processqueue','(SYS_PROCESSQUEUE.ID+11)','jobs.queue.control','启动/停止',true),
        (188007,'sys_process','SYS_PROCESS.ID+23','jobs.instance.create','创建实例',true),
        (188008,'sys_pinstance','(SYS_PINSTANCE.ID+11)','jobs.instance.run','立刻运行',true),
        (188009,'sys_table','(SYS_TABLE.ID+11)','catalog.analysis','创建分析表',false),
        (188010,'sys_table','(SYS_TABLE.ID+13)','catalog.copy','复制表...',false),
        (188011,'re_v_cxtab','(AD_CXTAB.ID+30)','report.assign','指派创建人',true),
        (188012,'re_v_cxtab','AD_CXTAB.ID+23','report.define','定义维度和度量',true),
        (188013,'re_v_cxtab','(AD_CXTAB.ID+10)','report.recognize','识别参数',true),
        (188014,'re_v_cxtab','(AD_CXTAB.ID+11)','report.plan','查看报表SQL',true),
        (188015,'re_v_cxtab','(AD_CXTAB.ID+12)','report.copy','快速复制',true)
    ) spec(id,form,dbname,effect,label,enabled) loop
        begin
            select col into strict c from jsonb_array_elements(s->'sys_column') col
            join jsonb_array_elements(s->'sys_table') t on t->>'id'=col->>'sys_table_id'
            where lower(t->>'name')=m.form and upper(col->>'dbname') in (m.dbname,replace(m.dbname,'AD_CXTAB.','RE_V_CXTAB.'));
        exception when no_data_found then continue;
            when too_many_rows then raise exception '1040: ambiguous button %.%',m.form,m.dbname;
        end;
        if c->>'action_id' is not null or coalesce(lower(c->>'displaytype'),'') not in ('button','obj_button') then continue; end if;
        action_name := 'ui.'||m.effect;
        select x into a from jsonb_array_elements(actions) x
            where x->>'sys_table_id'=c->>'sys_table_id' and x->>'name'=action_name;
        if found then
            if a->>'actiontype' is distinct from 'ui' or a->>'ui_effect' is distinct from m.effect
               or (select count(*) from jsonb_array_elements(actions) x where x->>'sys_table_id'=c->>'sys_table_id' and x->>'name'=action_name)>1
            then raise exception '1040: ambiguous action % on %',action_name,m.form; end if;
            aid := (a->>'id')::bigint;
        else
            aid := m.id;
            if exists(select from jsonb_array_elements(actions) x where (x->>'id')::bigint=aid)
                then raise exception '1040: action ID % already occupied (% / %)',aid,m.form,m.effect; end if;
            a := jsonb_build_object('id',aid,'sys_table_id',c->'sys_table_id','name',action_name,'description',m.label,
                'displaytype','fieldbutton','actiontype','ui','ui_effect',m.effect,'priority',100,'saveobj','force',
                'managed_options','{}'::jsonb,'isactive',case when m.enabled then 'Y' else 'N' end);
            actions := actions || jsonb_build_array(a);
        end if;
        bindings := bindings || jsonb_build_object(c->>'id',aid);
    end loop;
    return s || jsonb_build_object('sys_action',actions,'sys_column',(select coalesce(jsonb_agg(
        case when bindings ? (c0->>'id') then c0 || jsonb_build_object('action_id',bindings->(c0->>'id')) else c0 end order by ord),'[]')
        from jsonb_array_elements(s->'sys_column') with ordinality as fields(c0,ord)));
end $$;

do $$
declare s jsonb;
begin
    select public.bos_button_compat(jsonb_build_object(
        'sys_table',(select coalesce(jsonb_agg(to_jsonb(t)),'[]') from public.sys_table t),
        'sys_column',(select coalesce(jsonb_agg(to_jsonb(c)),'[]') from public.sys_column c),
        'sys_action',(select coalesce(jsonb_agg(to_jsonb(a)),'[]') from public.sys_action a))) into s;
    with added as (
        insert into public.sys_action select a.* from jsonb_populate_recordset(null::public.sys_action,s->'sys_action') a
            where not exists(select from public.sys_action old where old.id=a.id)
              and not bos_legacy.seed_identity_deleted('sys_action',a.id)
            returning *
    )
    insert into public.bos_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
        select 'sys_action',a.id,p.key,p.value,p.value,false from added a
        cross join lateral jsonb_each(to_jsonb(a)-'id') p;
    with bound as (
        update public.sys_column c set action_id=x.action_id
            from jsonb_to_recordset(s->'sys_column') as x(id bigint,action_id bigint)
            where c.id=x.id and c.action_id is null and exists(select from public.sys_action a where a.id=x.action_id)
            returning c.id,c.action_id
    )
    insert into public.bos_form_upgrade_property(relation_name,record_id,property,applied_value,product_value,customized)
        select 'sys_column',c.id,'action_id',to_jsonb(c.action_id),to_jsonb(c.action_id),false from bound c;
end $$;
