-- G2. Rename the product from BOS to XH-SKY in the database. The objects keep
-- their OIDs, grants, dependencies, sequence ownership and trigger enable modes:
-- every object is renamed in place with ALTER ... RENAME. Definitions held as
-- text (function bodies, trigger arguments, view text) are rewritten and
-- replaced. Migration 1000–1050 SQL is immutable and still uses the old names;
-- the migrator applies it against the historical ledger public.bos_migration,
-- which this migration renames in place to public.xhsky_migration.
--
-- Rewrite rule, at a word boundary: BOS_ → XHSKY_, bos_ → xhsky_, bos. → xhsky.
-- (so the settings bos.installing_seed, bos.interface_delete, bos_state.* and
-- bos_validation.* become xhsky.*, xhsky_state.* and xhsky_validation.*).
-- No system IDs and no roles are involved.

create function pg_temp.xhsky_rename(t text) returns text language sql immutable as $f$
    select regexp_replace(regexp_replace(regexp_replace(t, '\mBOS_', 'XHSKY_', 'g'), '\mbos_', 'xhsky_', 'g'), '\mbos\.', 'xhsky.', 'g')
$f$;

create function pg_temp.xhsky_user_schema(ns oid) returns boolean language sql stable as $f$
    select n.nspname !~ '^pg_' and n.nspname<>'information_schema' from pg_namespace n where n.oid=ns
$f$;

do $rename$
declare
    r record;
    def text;
begin
    -- 1. Schemas.
    for r in select nspname from pg_namespace where nspname ~ '^bos_' loop
        execute format('alter schema %I rename to %I', r.nspname, pg_temp.xhsky_rename(r.nspname));
    end loop;

    -- 2. Constraints, before indexes: a constraint's backing index is renamed with it.
    for r in select c.conname, c.conrelid, c.contypid from pg_constraint c
             where c.conname ~ '^bos_' and pg_temp.xhsky_user_schema(c.connamespace) loop
        if r.conrelid <> 0 then
            execute format('alter table %s rename constraint %I to %I', r.conrelid::regclass, r.conname, pg_temp.xhsky_rename(r.conname));
        else
            execute format('alter domain %s rename constraint %I to %I', r.contypid::regtype, r.conname, pg_temp.xhsky_rename(r.conname));
        end if;
    end loop;

    -- 3. Relations: tables, views, materialized views, sequences, indexes,
    -- foreign tables and standalone composite types.
    for r in select c.oid, c.relname, c.relkind from pg_class c
             where c.relname ~ '^bos_' and pg_temp.xhsky_user_schema(c.relnamespace) and c.relkind <> 't'
             order by c.relkind in ('i','I') loop
        execute format('alter %s %s rename to %I',
            case r.relkind when 'v' then 'view' when 'm' then 'materialized view' when 'S' then 'sequence'
                when 'i' then 'index' when 'I' then 'index' when 'f' then 'foreign table' when 'c' then 'type'
                else 'table' end,
            case when r.relkind = 'c' then (select t.oid::regtype::text from pg_type t where t.typrelid = r.oid) else r.oid::regclass::text end,
            pg_temp.xhsky_rename(r.relname));
    end loop;

    -- 4. Columns, including composite type attributes and index columns. Index
    -- column names are copied from the table when the index is built, so they
    -- keep the old name after the table column is renamed.
    for r in select c.oid, c.relkind, a.attname from pg_attribute a join pg_class c on c.oid = a.attrelid
             where a.attname ~ '^bos_' and a.attnum > 0 and not a.attisdropped
               and pg_temp.xhsky_user_schema(c.relnamespace) and c.relkind in ('r','p','v','m','f','c')
             order by c.relkind = 'c' loop
        -- A table's row type follows its table; only standalone types remain.
        continue when not exists(select from pg_attribute x where x.attrelid = r.oid and x.attname = r.attname);
        if r.relkind = 'c' then
            execute format('alter type %s rename attribute %I to %I',
                (select t.oid::regtype::text from pg_type t where t.typrelid = r.oid), r.attname, pg_temp.xhsky_rename(r.attname));
        else
            execute format('alter table %s rename column %I to %I', r.oid::regclass, r.attname, pg_temp.xhsky_rename(r.attname));
        end if;
    end loop;
    for r in select c.oid, a.attname from pg_attribute a join pg_class c on c.oid = a.attrelid
             where a.attname ~ '^bos_' and a.attnum > 0 and pg_temp.xhsky_user_schema(c.relnamespace) and c.relkind in ('i','I') loop
        execute format('alter table %s rename column %I to %I', r.oid::regclass, r.attname, pg_temp.xhsky_rename(r.attname));
    end loop;

    -- 5. Types: enums, domains, ranges and base types (row types follow their relation).
    for r in select t.oid, t.typname, t.typtype from pg_type t
             where t.typname ~ '^bos_' and pg_temp.xhsky_user_schema(t.typnamespace)
               and (t.typrelid = 0 or (select c.relkind from pg_class c where c.oid = t.typrelid) = 'c') loop
        execute format('alter %s %s rename to %I', case r.typtype when 'd' then 'domain' else 'type' end,
            r.oid::regtype, pg_temp.xhsky_rename(r.typname));
    end loop;

    -- 6. Functions, procedures and aggregates.
    for r in select p.oid, p.proname, p.prokind from pg_proc p
             where p.proname ~ '^bos_' and pg_temp.xhsky_user_schema(p.pronamespace)
               and not exists(select from pg_depend d where d.classid = 'pg_proc'::regclass and d.objid = p.oid and d.deptype = 'e') loop
        execute format('alter %s %s rename to %I', case r.prokind when 'p' then 'procedure' when 'a' then 'aggregate' else 'function' end,
            r.oid::regprocedure, pg_temp.xhsky_rename(r.proname));
    end loop;

    -- 7. Triggers.
    for r in select t.tgname, t.tgrelid from pg_trigger t where t.tgname ~ '^bos_' and not t.tgisinternal loop
        execute format('alter trigger %I on %s rename to %I', r.tgname, r.tgrelid::regclass, pg_temp.xhsky_rename(r.tgname));
    end loop;

    -- 8. Function text: bodies (strings and dynamic SQL), SET search_path and
    -- setting names. CREATE OR REPLACE keeps the OID and its dependents.
    for r in select p.oid from pg_proc p
             where p.prokind in ('f','p') and pg_temp.xhsky_user_schema(p.pronamespace)
               and not exists(select from pg_depend d where d.classid = 'pg_proc'::regclass and d.objid = p.oid and d.deptype = 'e')
               and (p.prosrc ~* '\mbos[_.]' or array_to_string(p.proconfig, ',') ~* '\mbos[_.]') loop
        def := pg_get_functiondef(r.oid);
        execute pg_temp.xhsky_rename(def);
    end loop;

    -- 9. Trigger text (arguments, WHEN clauses), recreated with its enable mode.
    for r in select t.oid, t.tgname, t.tgrelid, t.tgenabled, pg_get_triggerdef(t.oid) def from pg_trigger t
             where not t.tgisinternal and pg_get_triggerdef(t.oid) ~* '\mbos[_.]' loop
        execute format('drop trigger %I on %s', r.tgname, r.tgrelid::regclass);
        execute pg_temp.xhsky_rename(r.def);
        if r.tgenabled <> 'O' then
            execute format('alter table %s %s trigger %I', r.tgrelid::regclass,
                case r.tgenabled when 'D' then 'disable' when 'R' then 'enable replica' else 'enable always' end, r.tgname);
        end if;
    end loop;

    -- 10. View text. The options are restated so CREATE OR REPLACE keeps them.
    for r in select c.oid, c.reloptions, pg_get_viewdef(c.oid) def from pg_class c
             where c.relkind = 'v' and pg_temp.xhsky_user_schema(c.relnamespace) and pg_get_viewdef(c.oid) ~* '\mbos[_.]' loop
        execute format('create or replace view %s%s as %s', r.oid::regclass,
            case when r.reloptions is null then '' else ' with (' || array_to_string(r.reloptions, ',') || ')' end,
            pg_temp.xhsky_rename(r.def));
    end loop;

    -- 11. Column defaults and check constraints written as text.
    for r in select d.adrelid, a.attname, pg_get_expr(d.adbin, d.adrelid) expr from pg_attrdef d
             join pg_attribute a on a.attrelid = d.adrelid and a.attnum = d.adnum
             where pg_get_expr(d.adbin, d.adrelid) ~* '\mbos[_.]' and pg_temp.xhsky_user_schema((select relnamespace from pg_class where oid = d.adrelid)) loop
        execute format('alter table %s alter column %I set default %s', r.adrelid::regclass, r.attname, pg_temp.xhsky_rename(r.expr));
    end loop;
    for r in select c.conrelid, c.conname, pg_get_constraintdef(c.oid) def from pg_constraint c
             where c.contype = 'c' and c.conrelid <> 0 and pg_get_constraintdef(c.oid) ~* '\mbos[_.]' loop
        execute format('alter table %s drop constraint %I, add constraint %I %s', r.conrelid::regclass, r.conname, r.conname,
            pg_temp.xhsky_rename(r.def));
    end loop;
end
$rename$;

-- 12. Stored metadata and configuration. Identifiers are rewritten; quoted SQL
-- literals, frozen business input, request originals, audit and operation
-- records, job and message receipts, passwords and display text (label,
-- description, title, message, subject, body ...) are not.
-- Tables: draft and runtime metadata (sys_, ad_), permissions (b_), reports and
-- their text attachments (re_, ba_, bc_), workflow definitions and rounds (au_,
-- d_, wf_), list operations, the listed xhsky_ configuration tables and the
-- renamed internal schemas. Record tables (audit, log, message, history,
-- session, receipt, attempt, event, execution, operation results ...) are left
-- as written.
-- Columns: frozen results and payloads keep their values (keys only); filter
-- trees, saved views and frozen list queries keep their values and rewrite only
-- identifier members. JSON is walked by structure: array order is kept and a key
-- that collides after renaming aborts the migration. Hex text attachments in
-- publication snapshots and the bytea text attachments of reports and templates
-- are decoded as UTF-8, rewritten and encoded again; other bytes stay as they are.

-- Rewrite outside single-quoted literals.
create function pg_temp.xhsky_sql(t text) returns text language plpgsql immutable as $f$
declare
    m text[];
    out text := '';
begin
    if t is null or t !~* '\m(bos[_.]|bos_)' then
        return t;
    end if;
    for m in select regexp_matches(t, $r$('(?:[^']|'')*'?)|([^']+)$r$, 'g') loop
        out := out || coalesce(m[1], pg_temp.xhsky_rename(m[2]));
    end loop;
    return out;
end
$f$;

-- mode: all (keys and string values), keys (keys only: frozen business input),
-- filter (keys, and the identifier members of a filter tree; values are kept).
create function pg_temp.xhsky_json(j jsonb, mode text, member text default null) returns jsonb language plpgsql immutable as $f$
declare
    r record;
    out jsonb;
    k text;
    s text;
begin
    case jsonb_typeof(j)
    when 'object' then
        out := '{}'::jsonb;
        for r in select key, value from jsonb_each(j) loop
            k := pg_temp.xhsky_rename(r.key);
            if out ? k then
                raise exception '1051: JSON key % collides after renaming', k;
            end if;
            out := out || jsonb_build_object(k, pg_temp.xhsky_json(r.value, mode, r.key));
        end loop;
        return out;
    when 'array' then
        return coalesce((select jsonb_agg(pg_temp.xhsky_json(e, mode, member) order by n)
            from jsonb_array_elements(j) with ordinality x(e, n)), '[]'::jsonb);
    when 'string' then
        s := j #>> '{}';
        if mode = 'keys' or (mode = 'filter' and coalesce(member, '') not in ('field','fields','table','table_name','sql','form','column','columns','relation','target',
                'sort','order','order_by','group_by','key','keys'))
           or member in ('label','description','title','message','comments','password','password_hash','request','subject','body') then
            return j;
        end if;
        if s ~ '^\\x([0-9a-fA-F]{2})*$' then
            begin
                return to_jsonb('\x' || encode(convert_to(pg_temp.xhsky_sql(convert_from(decode(substr(s, 3), 'hex'), 'UTF8')), 'UTF8'), 'hex'));
            exception when others then
                return j;
            end;
        end if;
        return to_jsonb(pg_temp.xhsky_sql(s));
    else
        return j;
    end case;
end
$f$;

-- A text attachment: rewritten when it is valid UTF-8, otherwise kept.
create function pg_temp.xhsky_bytes(b bytea) returns bytea language plpgsql immutable as $f$
begin
    if b is null then
        return b;
    end if;
    return convert_to(pg_temp.xhsky_sql(convert_from(b, 'UTF8')), 'UTF8');
exception when others then
    return b;
end
$f$;

do $data$
declare
    r record;
    t record;
    changed boolean;
    sets text;
    preds text;
    expr text;
    n bigint;
begin
    for t in select c.oid, c.oid::regclass rel, s.nspname, c.relname from pg_class c join pg_namespace s on s.oid = c.relnamespace
             where c.relkind in ('r','p')
               and (s.nspname in ('xhsky_meta_runtime','xhsky_meta_state','xhsky_legacy','xhsky_state','xhsky_time','xhsky_calc','xhsky_validation','xhsky_merge')
                    or (s.nspname = 'public' and (c.relname ~ '^(sys_|ad_|b_|ba_|bc_|re_|wf_|au_|d_)'
                        or c.relname in ('a_list_operation','a_list_artifact','xhsky_meta_published','xhsky_form_upgrade',
                            'xhsky_form_upgrade_property','xhsky_default_view','xhsky_favorite','xhsky_user_view','xhsky_lookup',
                            'xhsky_reference_label_policy','xhsky_reference_source_legacy','xhsky_lifecycle_legacy',
                            'xhsky_submit_capability','xhsky_package_item','xhsky_package_install','xhsky_group_permission',
                            'xhsky_c_option_version'))))
               -- Request originals, audit and operation records, logs, messages,
               -- receipts, sessions and the ledger stay as written.
               and (c.relname in ('a_list_operation')
                    or c.relname !~ '(_log|_logs|_audit|_message|_messages|_history|_session|_sessions|_receipt|_receipts|_resolution|_delivery|_attempt|_event|_execution|_operation|_comments|_read|_sms.*|_notice2)$')
               and c.relname not in ('w_object_log','b_audit','xhsky_migration','xhsky_user','sys_message','sys_notice2')
             order by 1 loop
        sets := '';
        preds := '';
        for r in select a.attname, a.atttypid::regtype::text typ from pg_attribute a
                 where a.attrelid = t.oid and a.attnum > 0 and not a.attisdropped and a.attgenerated = ''
                   and (a.atttypid in ('text'::regtype, 'varchar'::regtype, 'json'::regtype, 'jsonb'::regtype)
                        or (a.atttypid = 'bytea'::regtype and a.attname = 'content'
                            and t.relname in ('bc_ba_template_file','bc_cxtab_file','bc_report_file')))
                   and a.attname !~ '(label|description|desc|title|message|comments|comment|password|password_hash|request|request_hash|remark|note|hint|help|subject|body|brief|reason|receipt|error_text|idempotency_key|payload_hash|filename|content_type|state)$'
                 order by a.attnum loop
            if r.typ = 'bytea' then
                expr := format('pg_temp.xhsky_bytes(%I)', r.attname);
            elsif r.typ in ('json', 'jsonb') then
                expr := format('pg_temp.xhsky_json(%I::jsonb, %L)', r.attname,
                    case when r.attname in ('payload','draft','values','arguments','params','parameters','results','result')
                              -- A round's snapshot is the submitted document: business values.
                              or (t.relname = 'd_workflow_round' and r.attname = 'snapshot') then 'keys'
                         when r.attname ~ 'filter' or r.attname in ('config','source_query') then 'filter' else 'all' end);
                if r.typ = 'json' then
                    expr := expr || '::json';
                end if;
            else
                expr := format('pg_temp.xhsky_sql(%I)', r.attname);
            end if;
            sets := sets || format('%s%I=%s', case when sets = '' then '' else ',' end, r.attname, expr);
            preds := preds || case when preds = '' then '' else ' or ' end || case when r.typ = 'bytea'
                then format('%I is distinct from pg_temp.xhsky_bytes(%I)', r.attname, r.attname)
                else format('%I::text ~* %L', r.attname, '\m(bos[_.]|bos_)') end;
        end loop;
        continue when sets = '';
        execute format('select exists(select from %s where %s)', t.rel, preds) into changed;
        continue when not changed;
        -- Disable user triggers while converting and restore their modes afterwards.
        create temporary table if not exists xhsky_trigger_mode(tgname name, mode "char");
        truncate xhsky_trigger_mode;
        insert into xhsky_trigger_mode select tgname, tgenabled from pg_trigger where tgrelid = t.oid and not tgisinternal;
        execute format('alter table %s disable trigger user', t.rel);
        execute format('update %s set %s where %s', t.rel, sets, preds);
        get diagnostics n = row_count;
        raise notice '1051: % rows of % converted', n, t.rel;
        for r in select tgname, mode from xhsky_trigger_mode where mode <> 'D' loop
            execute format('alter table %s %s trigger %I', t.rel,
                case r.mode when 'R' then 'enable replica' when 'A' then 'enable always' else 'enable' end, r.tgname);
        end loop;
    end loop;
    drop table if exists xhsky_trigger_mode;
end
$data$;

-- The helpers are session objects; drop them so a pooled connection keeps none.
drop function pg_temp.xhsky_json(jsonb, text, text);
drop function pg_temp.xhsky_bytes(bytea);
drop function pg_temp.xhsky_sql(text);
drop function pg_temp.xhsky_user_schema(oid);
drop function pg_temp.xhsky_rename(text);
