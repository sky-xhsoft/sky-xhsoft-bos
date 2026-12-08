-- I2. A managed action's content is a JS script in sys_action.scripts, run by
-- the server's embedded engine (managedaction/script.go) inside the action
-- transaction as the caller. The step tables sys_action_step and
-- sys_action_mapping (1029, 1049), their "执行步骤" ui binding (1037: 187975)
-- and the navigate option are removed; each action's steps become an
-- equivalent script, and a script's return value {open} replaces navigate.
-- SYS_ACTION.MANAGED_OPTIONS (parameters, permission, events) becomes a form
-- field so the action form can maintain it.
-- System IDs 190400–190499 are reserved; 190400 is used: the SYS_ACTION field
-- MANAGED_OPTIONS.

-- The converter is kept: restoring a publication made before 1065 writes its
-- steps as scripts (published.restoreButtonActions).
create or replace function public.xhsky_managed_step_value(kind text, value text) returns text
language sql immutable as $f$
select case kind
    when 'constant' then to_json(coalesce(value,''))::text
    when 'field' then format('api.get(api.record, %s)', to_json(coalesce(value,''))::text)
    when 'input' then format('api.param(%s)', to_json(coalesce(value,''))::text)
    when 'result' then format('api.get(result(r_%s), %s)',
        regexp_replace(split_part(coalesce(value,''),'.',1),'[^A-Za-z0-9_]','_','g'),
        to_json(case when position('.' in coalesce(value,''))>0 then substr(value,position('.' in value)+1) else 'id' end)::text)
    else 'api.fail("无效映射来源")'
end
$f$;

-- The object ID a step relation names: self, field.<fk>, input.<param>, result.<alias>.
create or replace function public.xhsky_managed_step_relation(relation text) returns text
language sql immutable as $f$
select case
    when relation='self' then 'api.record.id'
    when split_part(coalesce(relation,''),'.',1) in ('field','input','result') and position('.' in relation)>0
        then public.xhsky_managed_step_value(split_part(relation,'.',1), substr(relation,position('.' in relation)+1))
    else 'api.fail("请选择有效目标对象")'
end
$f$;

-- steps: the ordered step rows, each with its mappings (ordered by ID).
-- Semantics kept from the step executor: a condition compares the text form
-- (null is empty); mapping values are read before the target; a skipped
-- step's result is null and using it fails; select / update re-read the
-- target as the caller; query must match exactly one visible row; a batch
-- step works on the visible child rows of the parent, more rows than its
-- limit fail the action; navigation opens the alias for a single source row.
create or replace function public.xhsky_managed_steps_script(steps jsonb, navigate text) returns text
language plpgsql immutable as $f$
declare
    s jsonb;
    nl constant text := E'\n';
    aliases text[] := '{}';
    alias text;
    tbl text;
    rel text;
    values_js text;
    opts text;
    head text;
    body text;
    parent text;
    filters text;
    query text;
    limit_text text;
    src text;
    out text;
begin
    if steps is null or jsonb_typeof(steps)<>'array' or jsonb_array_length(steps)=0 then
        return null;
    end if;
    for s in select e.value from jsonb_array_elements(steps) e order by (e.value->>'seq')::int loop
        aliases := aliases || ('r_' || regexp_replace(coalesce(s->>'result_alias',''),'[^A-Za-z0-9_]','_','g'));
    end loop;
    out := '// 迁移 1065 由原执行步骤转写：顺序、条件、字段映射、结果别名与批量范围不变。' || nl
        || 'const result = (r) => r === null ? api.fail("引用的前步结果未生成") : r;' || nl
        || 'let ' || (select string_agg(a || ' = null', ', ') from unnest(aliases) a) || ';' || nl;
    for s in select e.value from jsonb_array_elements(steps) e order by (e.value->>'seq')::int loop
        alias := 'r_' || regexp_replace(coalesce(s->>'result_alias',''),'[^A-Za-z0-9_]','_','g');
        tbl := to_json(lower(coalesce(s->>'target_table','')))::text;
        rel := public.xhsky_managed_step_relation(s->>'target_relation');
        select '{' || coalesce(string_agg(to_json(lower(m->>'target_field'))::text || ': '
                   || public.xhsky_managed_step_value(m->>'source_kind', m->>'source_value'), ', ' order by o), '') || '}',
               coalesce(', {controlled: [' || string_agg(to_json(lower(m->>'target_field'))::text, ', ' order by o)
                   filter (where coalesce((m->>'controlled')::boolean,false)) || ']}', '')
          into values_js, opts
          from jsonb_array_elements(case when jsonb_typeof(s->'mappings')='array' then s->'mappings' else '[]'::jsonb end)
               with ordinality x(m,o);
        if s->>'operation' in ('batch_update','batch_delete') then
            parent := case when s->>'target_relation'='self' then 'api.record.id' else 'api.id(' || rel || ')' end;
            select coalesce(string_agg(', [' || to_json(lower(coalesce(w->>'field','')))::text || ', ' || case w->>'op'
                       when 'eq' then '"eq", ' || to_json(coalesce(w->>'value',''))::text
                       when 'ne' then '"ne", ' || to_json(coalesce(w->>'value',''))::text
                       when 'null' then '"eq", null'
                       when 'notnull' then '"ne", null'
                       else '"eq", api.fail("批量条件操作无效")' end || ']', '' order by o), '')
              into filters
              from jsonb_array_elements(case when jsonb_typeof(s->'batch'->'where')='array' then s->'batch'->'where' else '[]'::jsonb end)
                   with ordinality y(w,o);
            limit_text := coalesce(s->'batch'->>'limit','0');
            if limit_text !~ '^[0-9]{1,6}$' then
                limit_text := '0';
            end if;
            query := 'api.query(' || tbl || ', [[' || to_json(lower(coalesce(s->'batch'->>'field','')))::text
                || ', "eq", ' || parent || ']' || filters || '], {limit: ' || limit_text || '})';
        end if;
        body := case s->>'operation'
            when 'query' then '  const values = ' || values_js || ';' || nl || '  ' || alias || ' = api.find(' || tbl || ', values);'
            when 'create' then '  const values = ' || values_js || ';' || nl || '  ' || alias || ' = api.create(' || tbl || ', values' || opts || ');'
            when 'update' then '  const values = ' || values_js || ';' || nl || '  ' || alias || ' = api.update(api.select(' || tbl || ', ' || rel || '), values' || opts || ');'
            when 'select' then '  ' || alias || ' = api.select(' || tbl || ', ' || rel || ');'
            when 'batch_update' then '  const values = ' || values_js || ';' || nl || '  for (const row of ' || query || ') api.update(row, values' || opts || ');'
            when 'batch_delete' then '  for (const row of ' || query || ') api.remove(row);'
            else '  api.fail(' || to_json('未知步骤操作 ' || coalesce(s->>'operation',''))::text || ');'
        end;
        if jsonb_typeof(s->'condition')='object' then
            src := coalesce(s->'condition'->>'source','');
            head := 'if (api.text(' || public.xhsky_managed_step_value(split_part(src,'.',1),
                    case when position('.' in src)>0 then substr(src,position('.' in src)+1) else '' end)
                || ') === ' || to_json(coalesce(s->'condition'->>'equals',''))::text || ') {';
        else
            head := '{';
        end if;
        out := out || '// 步骤 ' || coalesce(s->>'seq','') || '：' || coalesce(s->>'operation','') || ' '
            || coalesce(s->>'target_table','') || nl || head || nl || body || nl || '}' || nl;
    end loop;
    if coalesce(navigate,'')<>'' then
        alias := 'r_' || regexp_replace(navigate,'[^A-Za-z0-9_]','_','g');
        if alias = any(aliases) then
            out := out || 'if (api.ids.length === 1) {' || nl
                || '  if (' || alias || ' === null) api.fail("导航结果步骤未执行");' || nl
                || '  return {open: ' || alias || '};' || nl || '}' || nl;
        else
            out := out || 'api.fail("导航结果步骤不存在");' || nl;
        end if;
    end if;
    return out;
end
$f$;

-- A publication snapshot made before 1065: managed actions gain the scripts
-- of their steps, the navigate option and the step relations are removed.
create or replace function public.xhsky_managed_script_compat(snapshot jsonb) returns jsonb
language sql immutable as $f$
select case when not (snapshot ? 'sys_action_step') then snapshot else
    (snapshot - 'sys_action_step' - 'sys_action_mapping') || jsonb_build_object('sys_action', coalesce((
        select jsonb_agg(case when a->>'actiontype'='managed' then
                a || jsonb_build_object('managed_options',
                        case when jsonb_typeof(a->'managed_options')='object' then (a->'managed_options') - 'navigate' else '{}'::jsonb end)
                  || coalesce((
                        select jsonb_build_object('scripts', public.xhsky_managed_steps_script(st.steps, a->'managed_options'->>'navigate'))
                        from (select jsonb_agg(s || jsonb_build_object('mappings', coalesce((
                                    select jsonb_agg(m order by (m->>'id')::bigint)
                                    from jsonb_array_elements(coalesce(snapshot->'sys_action_mapping','[]'::jsonb)) m
                                    where m->>'step_id' = s->>'id'), '[]'::jsonb))) steps
                              from jsonb_array_elements(coalesce(snapshot->'sys_action_step','[]'::jsonb)) s
                              where s->>'action_id' = a->>'id') st
                        where st.steps is not null), '{}'::jsonb)
            else a end order by ord)
        from jsonb_array_elements(coalesce(snapshot->'sys_action','[]'::jsonb)) with ordinality y(a,ord)), '[]'::jsonb))
end
$f$;

-- Draft (public) and runtime managed actions: steps become scripts. An action
-- without steps keeps its scripts text and is checked when published.
update public.sys_action a
set scripts=public.xhsky_managed_steps_script(st.steps, a.managed_options->>'navigate')
from (
    select s.action_id, jsonb_agg(to_jsonb(s) || jsonb_build_object('mappings', coalesce((
            select jsonb_agg(to_jsonb(m) order by m.id) from public.sys_action_mapping m where m.step_id=s.id
        ), '[]'::jsonb)) order by s.seq) steps
    from public.sys_action_step s group by s.action_id
) st
where st.action_id=a.id and a.actiontype='managed';
update public.sys_action set managed_options=managed_options - 'navigate' where managed_options ? 'navigate';

do $$ begin
    if to_regclass('xhsky_meta_runtime.sys_action') is not null and exists(select from information_schema.columns
        where table_schema='xhsky_meta_runtime' and table_name='sys_action' and column_name='managed_options') then
        if to_regclass('xhsky_meta_runtime.sys_action_step') is not null and to_regclass('xhsky_meta_runtime.sys_action_mapping') is not null then
            execute $q$
            update xhsky_meta_runtime.sys_action a
            set scripts=public.xhsky_managed_steps_script(st.steps, a.managed_options->>'navigate')
            from (
                select s.action_id, jsonb_agg(to_jsonb(s) || jsonb_build_object('mappings', coalesce((
                        select jsonb_agg(to_jsonb(m) order by m.id) from xhsky_meta_runtime.sys_action_mapping m where m.step_id=s.id
                    ), '[]'::jsonb)) order by s.seq) steps
                from xhsky_meta_runtime.sys_action_step s group by s.action_id
            ) st
            where st.action_id=a.id and a.actiontype='managed'
            $q$;
        end if;
        execute $q$ update xhsky_meta_runtime.sys_action set managed_options=managed_options - 'navigate' where managed_options ? 'navigate' $q$;
    end if;
end $$;

-- The "执行步骤" panel of the action form (1037).
with removed as (
    delete from public.sys_form_ui_binding where component_key='managed-action-steps' returning id
), ledger as (
    delete from public.xhsky_form_upgrade_property p using removed r
    where p.relation_name='sys_form_ui_binding' and p.record_id=r.id returning p.record_id
)
delete from public.xhsky_form_upgrade u using removed r
where u.relation_name='sys_form_ui_binding' and u.record_id=r.id;
do $$ begin
    if to_regclass('xhsky_meta_runtime.sys_form_ui_binding') is not null then
        delete from xhsky_meta_runtime.sys_form_ui_binding where component_key='managed-action-steps';
    end if;
end $$;

-- SYS_ACTION.MANAGED_OPTIONS, after SCRIPTS (33629).
select public.xhsky_upgrade_system_form('1065_managed_action_scripts.sql','sys_column',190400,null,
    jsonb_build_object('sys_table_id',15310,'name','SYS_ACTION.MANAGED_OPTIONS','dbname','MANAGED_OPTIONS',
        'description','受管选项','orderno',152,'mask','1111001000','coltype','CLOB','nullable','N',
        'modifiable','Y','isactive','Y','displaytype','json','displayrows',4,'displaycols',4,'displaywidth',60,
        'obtainmanner','byPage','defaultvalue','{}','show_comments','Y',
        'comments','受管动作的参数、来源行权限与事件，JSON：{"parameters":[{"key":"target","label":"目标","required":true,"table":"crm_account"}],"permission":"modify|assign|claim|delegate","events":["submit","unsubmit","complete","notify"]}。动作内容写在“脚本”中。'),
    '{"table_name":"SYS_ACTION"}');

drop table if exists xhsky_meta_runtime.sys_action_mapping;
drop table if exists xhsky_meta_runtime.sys_action_step;
drop table public.sys_action_mapping;
drop table public.sys_action_step;
