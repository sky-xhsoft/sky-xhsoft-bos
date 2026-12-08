-- FIX-G3：审批中/已提交的单据，除审批运行字段外默认拒绝修改。
-- 1031 的 guard_row 在表存在状态模型时放行该拦截；这里只替换函数，不改 1031 文件。
-- 状态模型的锁规则（bos_state.check_locks）仍按原方式叠加，状态流转（bos_state.edge 许可）仍可修改。
create or replace function bos_state.guard_row() returns trigger language plpgsql set search_path=pg_catalog as $$
declare
    prior jsonb:=to_jsonb(old); proposed jsonb:=to_jsonb(new);
    m bos_state.model; b jsonb; k text;
    permit jsonb:=nullif(current_setting('bos_state.edge',true),'')::jsonb;
begin
    select roles into b from bos_state.binding where form_name=tg_table_name;
    if b is not null and tg_op='DELETE' and prior->>(b->>'status') <> '1' then
        raise exception using errcode='ZV422',column=b->>'status',message='待审或已提交的单据不能删除';
    elsif b is not null and tg_op='INSERT' then
        new:=jsonb_populate_record(new,jsonb_build_object(b->>'status',1,b->>'au_state',null,b->>'au_pi_id',null,
            b->>'round_no',0,b->>'execution_id',null,b->>'version',1,b->>'isactive','Y'));
    elsif b is not null and tg_op='UPDATE' and coalesce(current_setting('bos_state.workflow',true),'') <> tg_table_name||'/'||(prior->>'id') then
        for k in select value from jsonb_each_text(b) loop
            if prior->k is distinct from proposed->k then
                raise exception using errcode='ZV422',column=k,message='审批运行字段由审批操作维护';
            end if;
        end loop;
        if prior->>(b->>'status') <> '1' and permit is null then
            raise exception using errcode='ZV422',column=b->>'status',message='审批中的单据不能修改';
        end if;
        new:=jsonb_populate_record(new,jsonb_build_object(b->>'version',(prior->>(b->>'version'))::bigint+1));
    end if;
    select * into m from bos_state.model where form_name=tg_table_name;
    if found then
        if tg_op='INSERT' then
            if m.dictionary is not null then
                select v.value into m.initial_value from bos_state.dictionary_values(m.dictionary,proposed->>'sys_client_id') v
                    where v.active and not v.terminal order by v.sort_no,v.value limit 1;
                if m.initial_value is null then raise exception using errcode='ZV422',column=m.field,message='本租户缺少启用的初始状态'; end if;
            end if;
            if proposed->>m.field is null then
                new:=jsonb_populate_record(new,jsonb_build_object(m.field,m.initial_value));
            elsif proposed->>m.field <> m.initial_value then
                raise exception using errcode='ZV422',column=m.field,message='新建记录必须使用初始状态';
            end if;
        elsif tg_op='UPDATE' and prior->m.field is distinct from proposed->m.field and
            permit is distinct from jsonb_build_array(tg_table_name,prior->>'id',prior->>m.field,proposed->>m.field) then
            raise exception using errcode='ZV422',column=m.field,message='请执行已发布的状态流转';
        end if;
    end if;
    if tg_op='DELETE' then
        perform bos_state.check_locks(tg_table_name,prior,proposed,tg_op);
        return old;
    end if;
    return new;
end $$;
