-- F6-Q2C: a managed action may write back its controlled (system-maintained) fields on the
-- acted-on document once that document is submitted (approval finished, status 2), e.g. the
-- quote remembering the contract it generated. Replaces the 1047 guard; 1035/1039/1047 stay unchanged.
-- Unchanged: a document in approval (status 3) or with a failed submit execution is still locked;
-- the exception needs the session setting bos_state.controlled = [table, id, [columns]] set by the
-- managed action executor, applies only to that exact row at status 2, and every changed column
-- (besides the audit columns) must be listed.
create or replace function bos_state.guard_row() returns trigger language plpgsql set search_path=pg_catalog as $$
declare
    prior jsonb:=to_jsonb(old); proposed jsonb:=to_jsonb(new);
    m bos_state.model; b jsonb; k text;
    permit jsonb:=nullif(current_setting('bos_state.edge',true),'')::jsonb;
    controlled jsonb:=nullif(current_setting('bos_state.controlled',true),'')::jsonb;
begin
    select roles into b from bos_state.binding where form_name=tg_table_name;
    if b is not null and tg_op='DELETE' and bos_state.workflow_lock(tg_table_name,b,prior,'D') is not null then
        raise exception using errcode='ZV422',column=b->>'status',message=bos_state.workflow_lock(tg_table_name,b,prior,'D');
    elsif b is not null and tg_op='INSERT' then
        new:=jsonb_populate_record(new,jsonb_build_object(b->>'status',1,b->>'au_state',null,b->>'au_pi_id',null,
            b->>'round_no',0,b->>'execution_id',null,b->>'version',1,b->>'isactive','Y'));
    elsif b is not null and tg_op='UPDATE' and coalesce(current_setting('bos_state.workflow',true),'') <> tg_table_name||'/'||(prior->>'id') then
        for k in select value from jsonb_each_text(b) loop
            if prior->k is distinct from proposed->k then
                raise exception using errcode='ZV422',column=k,message='审批运行字段由审批操作维护';
            end if;
        end loop;
        if bos_state.workflow_lock(tg_table_name,b,prior,'M') is not null and not exists(
            select from bos_state.model model
            where model.form_name=tg_table_name
              and prior->model.field is distinct from proposed->model.field
              and permit=jsonb_build_array(tg_table_name,prior->>'id',prior->>model.field,proposed->>model.field)
        ) and not (
            prior->>(b->>'status')='2'
            and controlled is not null and controlled->>0=tg_table_name and controlled->>1=prior->>'id'
            and jsonb_typeof(controlled->2)='array'
            and not exists(
                select from jsonb_each(proposed) e
                where prior->e.key is distinct from e.value
                  and e.key not in ('modifierid','modifieddate')
                  and not (controlled->2) ? e.key)
        ) then
            raise exception using errcode='ZV422',column=b->>'status',message=bos_state.workflow_lock(tg_table_name,b,prior,'M');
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
