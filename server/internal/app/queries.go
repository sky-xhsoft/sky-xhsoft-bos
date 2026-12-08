package app

import "xh-sky/server/internal/meta"

// Fixed SQL is kept separate from request handling. Values remain parameters.
const sessionIdentitySQL = `
SELECT u.id, u.username, u.display_name, s.csrf
FROM xhsky_session s
JOIN xhsky_user u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > now() AND u.isactive`

const createSessionSQL = `
INSERT INTO xhsky_session(token_hash, user_id, csrf, expires_at, last_active_at, source_ip, terminal)
VALUES ($1, $2, $3, now() + interval '8 hours', now(), $4, nullif($5,''))`

const menuSQL = `
SELECT s.id, s.name,
       c.id, c.name, lower(t.name), t.description, coalesce(t.sys_accordion_id,0)::bigint,
       coalesce(t.orderno,0)::bigint,
       coalesce(t.aliasname,''), coalesce(t.sys_accordion_img,''),
       coalesce((select legacy.name from xhsky_meta_runtime.sys_subsystem legacy where legacy.id=t.report_menu_subsystem_id
          and t.report_menu_category_id=c.id and legacy.isactive='Y'),''),
       coalesce(to_jsonb(t)->>'source_key',''),coalesce(t.url,'')
FROM xhsky_meta_runtime.sys_subsystem s
JOIN xhsky_meta_runtime.sys_tablecategory c ON c.sys_subsystem_id = s.id
JOIN xhsky_meta_runtime.sys_table t ON t.sys_tablecategory_id = c.id
WHERE s.isactive = 'Y' AND c.isactive = 'Y' AND t.isactive = 'Y'
  AND t.ismenuobj = 'Y' AND position('Q' IN t.mask) > 0

ORDER BY s.orderno NULLS LAST, s.id, c.orderno NULLS LAST, c.id, t.orderno NULLS LAST, t.id`

const validOptionSQL = `
SELECT EXISTS (
    SELECT 1 FROM xhsky_meta_runtime.sys_limitvalue
    WHERE sys_limitvalue_group_id = $1 AND value = $2 AND isactive = 'Y'
)`

// The authenticated actor is resolved in the same statement as the relation
// definitions. Calls without an actor see only global definitions.
const refByTenantSQL = `coalesce(r.sys_client_id,0) in (0,(select sys_client_id from public.xhsky_user where id=$2))`

const tableModelSQL = `
-- Object tabs come from xhsky_meta_runtime.SYS_REFBYTABLE (R5); a missing child key falls back to the column
-- referencing this table's PK, as DBSchemaLoader does.
SELECT id, description, mask, xhsky_layouts,
 coalesce((SELECT jsonb_agg(jsonb_build_object('relation_id',r.id,'component',(select u.component_key from xhsky_meta_runtime.sys_form_ui_binding u
      where u.sys_table_id=c.id and u.slot='one-to-one' and u.isactive='Y' and r.assoctype='1'
        and u.props->>'relation_id'=r.id::text),'table', lower(c.name), 'label', coalesce(nullif(r.description, ''), c.description),
   'foreign_key', fk.dbname, 'filter', coalesce(r.filter, ''), 'assoc', r.assoctype, 'inline', coalesce(r.inlinemode, ''),
   'display_mode', r.displaymode, 'is_menu_object', coalesce(c.ismenuobj, 'N') = 'Y',
   'is_bundled_when_copy', r.is_bundled_when_copy = 'Y')
   ORDER BY r.orderno NULLS LAST, r.id)
  FROM xhsky_meta_runtime.sys_refbytable r JOIN xhsky_meta_runtime.sys_table c ON c.id = r.sys_refby_table_id AND c.isactive = 'Y'
  CROSS JOIN LATERAL (SELECT lower(coalesce((SELECT dbname FROM xhsky_meta_runtime.sys_column WHERE id = r.sys_refby_column_id),
     (SELECT x.dbname FROM xhsky_meta_runtime.sys_column x WHERE x.sys_table_id = c.id AND x.ref_column_id = t.pk_column_id
       ORDER BY x.orderno, x.id LIMIT 1))) AS dbname) fk
  WHERE r.sys_table_id = t.id AND ` + refByTenantSQL + ` AND r.isactive = 'Y' AND r.displaymode <> 'H' AND fk.dbname IS NOT NULL), '[]'),
 coalesce(filter, ''),
 coalesce((select lower(dbname) from xhsky_meta_runtime.sys_column where id=t.ak_column_id),''),
 coalesce((select lower(dbname) from xhsky_meta_runtime.sys_column where id=t.dk_column_id),''),
 coalesce(url,''),
 coalesce((select max(u.component_key) from xhsky_meta_runtime.sys_form_ui_binding u
    where u.sys_table_id=t.id and u.slot='page' and u.isactive='Y' and u.component_key in ('page:portal','page:system-commands')),''),
 coalesce(props, ''), coalesce(show_legends, ''),
 (EXISTS (SELECT 1 FROM xhsky_meta_runtime.re_v_cxtab b WHERE b.sys_table_id=t.id AND b.isactive='Y' AND b.reporttype='L')
  OR EXISTS (SELECT 1 FROM xhsky_meta_runtime.re_report b WHERE b.sys_table_id=t.id AND b.isactive='Y' AND b.reporttype='L' AND b.ismaster<>'Y')),
 ` + meta.ReferenceLabelColumnsSQL + `, coalesce(to_jsonb(t)->>'source_key','')
FROM xhsky_meta_runtime.sys_table t
WHERE lower(name) = $1 AND isactive = 'Y'
  AND EXISTS (
      SELECT 1
      FROM xhsky_meta_runtime.sys_tablecategory c
      JOIN xhsky_meta_runtime.sys_subsystem s ON s.id = c.sys_subsystem_id
      WHERE c.id = t.sys_tablecategory_id AND c.isactive = 'Y' AND s.isactive = 'Y'
  )`

const columnModelSQL = `
SELECT id, dbname, description, coltype, coalesce(mask, ''), case when calc.target is not null then 'Y' else coalesce(nullable, 'Y') end,
       coalesce(modifiable, 'N'),
       case when calc.target is not null and not calc.allow_override
            then 'trigger' else coalesce(obtainmanner, 'byPage') end,
       case when calc.target is null then defaultvalue end,
       coalesce(sys_limitvalue_group_id, 0)::bigint, coalesce(regexpression, ''),
       xhsky_source, coalesce(ref_column_id, 0)::bigint, coalesce(filter,''), coalesce(displaytype,''),
       coalesce(isuppercase, 'N') = 'Y', coalesce(sequencename, ''), lower(coalesce(summethod, '')),
       coalesce(displayrows,0)::int, coalesce(displaycols,0)::int, coalesce(displaywidth,0)::int,
       coalesce(comments,''), coalesce(show_comments,'N') = 'Y', coalesce(isindexed,'N') = 'Y',
       coalesce(orderno, 0)::bigint, coalesce(errmsg, ''), coalesce(statsize, 0)::int, coalesce(props, ''), coalesce(action_id,0)::bigint,
       coalesce(reference_source_key,''), coalesce(reference_target_table_id,0)::bigint, coalesce(reference_parent_column_id,0)::bigint,
       coalesce(display_props,''), coalesce(visible_when,''), coalesce(clear_when_hidden,'N') = 'Y'
FROM xhsky_meta_runtime.sys_column c
LEFT JOIN xhsky_calc.plan calc on calc.target=lower(c.dbname) and calc.form_name=(
    select lower(coalesce(real.name,t.name)) from xhsky_meta_runtime.sys_table t
    left join xhsky_meta_runtime.sys_table real on real.id=t.realtable_id where t.id=$1)
WHERE sys_table_id = $1 AND isactive = 'Y'
ORDER BY orderno NULLS LAST, id`

const favoritesSQL = `
SELECT f.table_name FROM xhsky_favorite f
WHERE f.user_id = $1 ORDER BY f.created_at`

const defaultViewSQL = `
INSERT INTO xhsky_default_view(user_id, table_name, view_id)
VALUES ($1, $2, $3)
ON CONFLICT(user_id, table_name) DO UPDATE SET view_id = excluded.view_id`
