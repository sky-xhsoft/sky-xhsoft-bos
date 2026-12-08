-- F5-04. No system form, field or directory IDs allocated.
-- The two native submitters are constrained by the protected form contract.
create table public.bos_submit_capability (
    form_name text primary key,
    role_key text not null,
    capability text not null unique
);
insert into public.bos_submit_capability values
    ('au_process_tpl','workflow.template','workflow.template.submit'),
    ('sys_notice2','system.runtime','notice.submit');

-- Distinguish pre-upgrade snapshots from an intentional removal of a binding.
alter table public.sys_table add column lifecycle_migrated boolean not null default true;
create function public.bos_lifecycle_compat(s jsonb) returns jsonb
language plpgsql stable as $$
declare
    f jsonb; keys text[]:=array['status','au_state','au_pi_id','round_no','execution_id','version','isactive'];
    binding jsonb:=coalesce(s->'sys_workflow_binding','[]'); roles jsonb; registered integer;
    form text; mapped_id bigint;
begin
    select jsonb_object_agg(k,k) into roles from unnest(keys) k;
    for f in select value from jsonb_array_elements(s->'sys_table') loop
        form:=lower(f->>'name');
        if f ? 'lifecycle_migrated' or f->>'isactive'<>'Y' or coalesce((f->>'realtable_id')::bigint,0)<>0
           or form ~ '^(sys_|ad_|au_|re_)' or exists(select from jsonb_array_elements(binding) b where b->>'sys_table_id'=f->>'id') then continue; end if;
        select count(distinct lower(c->>'dbname')) into registered from jsonb_array_elements(s->'sys_column') c
          join pg_attribute a on a.attrelid=to_regclass(format('public.%I',form)) and a.attname=lower(c->>'dbname')
           and a.attnum>0 and not a.attisdropped
          where c->>'sys_table_id'=f->>'id' and c->>'isactive'='Y' and lower(c->>'dbname')=any(keys);
        if registered=7 then
            -- Negative IDs are reserved here for in-memory historical projections.
            mapped_id:=-(f->>'id')::bigint;
            binding:=binding||jsonb_build_array(jsonb_build_object('id',mapped_id,'sys_table_id',(f->>'id')::bigint,
                'definition',jsonb_build_object('roles',roles)));
        elsif exists(select from jsonb_array_elements(s->'au_process') p where p->>'sys_table_id'=f->>'id' and p->>'isactive'='Y')
           or exists(select from public.d_workflow_round r where r.document_table=form) then
            raise exception 'F5-04: % 缺少完整的七个审批角色，已有流程或轮次，请核对映射',form;
        end if;
    end loop;
    return jsonb_build_object('sys_state_model','[]'::jsonb,'sys_transition','[]'::jsonb,'sys_state_lock','[]'::jsonb)
        ||s||jsonb_build_object('sys_workflow_binding',binding);
end $$;

insert into public.sys_workflow_binding(sys_table_id,definition)
select x.sys_table_id,x.definition from jsonb_populate_recordset(null::public.sys_workflow_binding,
    public.bos_lifecycle_compat(jsonb_build_object(
        'sys_table',(select jsonb_agg(to_jsonb(t)-'lifecycle_migrated') from public.sys_table t),
        'sys_column',(select jsonb_agg(to_jsonb(c)) from public.sys_column c),
        'au_process',(select jsonb_agg(to_jsonb(p)) from public.au_process p),
        'sys_workflow_binding',(select coalesce(jsonb_agg(to_jsonb(b)),'[]') from public.sys_workflow_binding b)
    ))->'sys_workflow_binding') x where x.id<0;

-- Inventory the actual upgrade-site programs. Never run a callback to discover its output.
create table public.bos_lifecycle_legacy (
    form_id bigint not null, form_name text not null, event text not null, program text not null,
    output text not null, primary key(form_id,event,program)
);
do $$
declare t record; entry record; props jsonb; routine text; signature text; result text;
begin
    for t in select * from public.sys_table where isactive='Y'
        union all select h.* from (select snapshot from public.bos_meta_published order by version desc limit 1) v
        cross join lateral jsonb_populate_recordset(null::public.sys_table,v.snapshot->'sys_table') h where h.isactive='Y' loop
        begin props:=t.props::jsonb; exception when invalid_text_representation then props:=null; end;
        for entry in select * from (values
            ('AC',t.has_trig_ac,coalesce(nullif(trim(t.trig_ac),''),t.name||'_AC')),
            ('AM',t.has_trig_am,coalesce(nullif(trim(t.trig_am),''),t.name||'_AM')),
            ('BD',t.has_trig_bd,coalesce(nullif(trim(t.trig_bd),''),t.name||'_BD')),
            ('before_submit','Y',props->>'before_submit'),('check_submit','Y',props->>'check_submit'),
            ('submit','Y',coalesce(nullif(trim(t.proc_submit),''),case when t.mask like '%S%' then t.name||'SUBMIT' end)),
            ('unsubmit','Y',t.name||'_UNSUBMIT'),('unsubmit','Y',t.name||'UNSUBMIT')
        ) e(event,enabled,program) where enabled='Y' and nullif(trim(program),'') is not null loop
            routine:=lower(regexp_replace(trim(entry.program),'[ ,;:]+[0-9]+$',''));
            select 'bos_legacy.'||quote_ident(fn) into signature from bos_legacy.callback where name=upper(routine) and entry.event not in ('before_submit','check_submit');
            if signature is null then
                if routine !~ '^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)?$' then
                    raise exception 'F5-04: % % 程序名无效 %',t.name,entry.event,entry.program;
                end if;
                signature:=case when strpos(routine,'.')=0 then 'public.' else '' end||routine;
            end if;
            signature:=signature||case when entry.event='check_submit' then '(bigint,text)' else '(bigint)' end;
            result:=pg_get_function_result(to_regprocedure(signature));
            if result is null and (entry.event='unsubmit' or entry.event='submit' and nullif(trim(t.proc_submit),'') is null) then continue; end if;
            insert into public.bos_lifecycle_legacy values(t.id,lower(t.name),entry.event,upper(routine),coalesce(result,'未安装')) on conflict do nothing;
        end loop;
    end loop;
end $$;

create function public.bos_submit_capability(form text) returns text
language sql stable as $$
    select coalesce((select capability from public.bos_submit_capability
        where form_name=form and role_key=public.bos_form_role(form)),'')
$$;

-- One read-only predicate for the editor, SQL writes and failed-execution locks.
create function bos_state.workflow_lock(form text,roles jsonb,doc jsonb,op text) returns text
language sql stable set search_path=pg_catalog as $$
    select case when roles is null then null
        when doc->>(roles->>'status') <> '1' then
            case when op='D' then '待审或已提交的单据不能删除' else '审批中的单据不能修改' end
        when exists(select from public.d_business_execution e join public.d_workflow_round r on r.id=e.round_id
            where e.id=(doc->>(roles->>'execution_id'))::bigint and e.state='failed'
            and r.document_table=form and r.document_id=(doc->>'id')::bigint and r.round_no=(doc->>(roles->>'round_no'))::bigint)
            then '审批已通过，提交失败请使用重试'
    end
$$;

-- Preserve the remaining checks in the deployed 1035 guard.
do $$
declare original text:=pg_get_functiondef('bos_state.guard_row()'::regprocedure);
    changed text; predicate text:='prior->>(b->>''status'') <> ''1''';
begin
    changed:=replace(original,'tg_op=''DELETE'' and '||predicate,
        'tg_op=''DELETE'' and bos_state.workflow_lock(tg_table_name,b,prior,''D'') is not null');
    changed:=replace(changed,'if '||predicate||' and permit is null then',
        'if bos_state.workflow_lock(tg_table_name,b,prior,''M'') is not null and permit is null then');
    changed:=replace(changed,'message=''审批中的单据不能修改''','message=bos_state.workflow_lock(tg_table_name,b,prior,''M'')');
    changed:=replace(changed,'message=''待审或已提交的单据不能删除''','message=bos_state.workflow_lock(tg_table_name,b,prior,''D'')');
    if changed=original or strpos(changed,predicate)>0 or strpos(changed,'and bos_state.workflow_lock')=0
        or strpos(changed,'if bos_state.workflow_lock')=0 then raise exception 'F5-04: bos_state.guard_row 与预期的审批守卫不一致'; end if;
    execute changed;
end $$;

-- Use exactly the published G3 lock selectors, including tenant-local dictionaries.
create function bos_state.record_locks(form text,doc jsonb) returns jsonb
language plpgsql stable set search_path=pg_catalog as $$
declare result jsonb:='{}'; rule record; roles jsonb; op text; parent_doc jsonb;
begin
    select b.roles into roles from bos_state.binding b where b.form_name=form;
    
    for rule in select l.* from bos_state.lock_rule l join bos_state.model m using(form_name)
        where l.form_name=form and bos_state.matches_lock(m,l.state,doc) loop
        op:=case rule.operation when 'insert' then 'A' when 'delete' then 'D' else 'M' end;
        if rule.child<>'' then
            result:=result||jsonb_build_object('child.'||rule.child||'.'||rule.field||'.'||op,'父记录当前状态已锁定明细操作');
            if op='D' then
                execute format('select to_jsonb(id) from public.%I where %I=$1 limit 1',rule.child,rule.field)
                    into parent_doc using (doc->>'id')::bigint;
                if parent_doc is not null then result:=result||jsonb_build_object('D','父记录包含不可删除的明细'); end if;
            end if;
        else
            result:=result||jsonb_build_object(case when rule.field='' then op else 'field.'||rule.field end,'当前状态已锁定此操作');
        end if;
    end loop;
    for rule in select distinct l.form_name,l.field from bos_state.lock_rule l where l.child=form loop
        execute format('select to_jsonb(p) from public.%I p where id=$1',rule.form_name) into parent_doc using (doc->>rule.field)::bigint;
        if parent_doc is null then continue; end if;
        for op in select distinct l.operation from bos_state.lock_rule l join bos_state.model m using(form_name)
            where l.child=form and l.field=rule.field and l.form_name=rule.form_name and bos_state.matches_lock(m,l.state,parent_doc) loop
            if op<>'insert' then result:=result||jsonb_build_object(case op when 'update' then 'M' else 'D' end,'父记录当前状态已锁定明细操作'); end if;
        end loop;
    end loop;
    return result||jsonb_strip_nulls(jsonb_build_object('M',bos_state.workflow_lock(form,roles,doc,'M'),
        'D',bos_state.workflow_lock(form,roles,doc,'D')));
end $$;

-- Enabled SQL callbacks are tied to their original host and event. An inherited
-- callback resolves at the same real-table boundary as callback_name.
create function bos_legacy.lifecycle_callback_registered(form text,operation text) returns boolean
language plpgsql stable as $$
begin
    return (
    with recursive chain as (
        select t.*,array[t.id] as path from bos_meta_runtime.sys_table t where lower(t.name)=form
        union all
        select p.*,c.path||p.id from chain c join bos_meta_runtime.sys_table p on p.id=c.realtable_id
        where not p.id=any(c.path) and (case operation when 'AC' then c.has_trig_ac when 'AM' then c.has_trig_am else c.has_trig_bd end) is distinct from 'Y'
    )
    select not exists(select from chain where case operation when 'AC' then has_trig_ac when 'AM' then has_trig_am else has_trig_bd end='Y')
        or exists(select from chain c join public.bos_lifecycle_legacy l on l.form_id=c.id and l.form_name=lower(c.name)
        where l.event=operation and l.output<>'未安装' and l.program=bos_legacy.callback_name(form,operation)));
end $$;
