package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
)

type tableSQLField struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

type formSQLMenu struct {
	MenuItem         bool `json:"menu_item"`
	Active           bool `json:"active"`
	CategoryActive   bool `json:"category_active"`
	SubsystemActive  bool `json:"subsystem_active"`
	QueryMask        bool `json:"query_mask"`
	CreatorGroupRead bool `json:"creator_group_read"`
	PhysicalReady    bool `json:"physical_ready"`
	Published        bool `json:"published"`
}

type formSQLExecution struct {
	At             time.Time `json:"at"`
	ActorID        int64     `json:"actor_id"`
	Success        bool      `json:"success"`
	Operation      string    `json:"operation"`
	StatementCount int       `json:"statement_count"`
}

type formSharingState struct {
	Shared  bool `json:"cross_tenant_shared"`
	CanEdit bool `json:"can_edit"`
}

type formSQLState struct {
	Sharing         *formSharingState `json:"sharing,omitempty"`
	LastExecution   *formSQLExecution `json:"last_execution"`
	Table           string            `json:"table"`
	State           string            `json:"state"`
	Operation       string            `json:"operation,omitempty"`
	RowID           int64             `json:"row_id"`
	SQL             string            `json:"sql_create"`
	Source          string            `json:"source"`
	Error           string            `json:"execution_error"`
	Fields          []tableSQLField   `json:"missing_columns"`
	StatementCount  int               `json:"statement_count"`
	SecurityAdmin   bool              `json:"security_admin"`
	CanExecute      bool              `json:"can_execute"`
	CanGenerate     bool              `json:"can_generate"`
	DefinitionError string            `json:"definition_error"`
	CanInspect      bool              `json:"can_inspect"`
	Menu            formSQLMenu       `json:"menu_conditions"`
}

type formSQLPlan struct {
	inspection string
	invalid    string
	target     catalog.FormTarget
	sharing    *catalog.FormSharing
	statements []string
	fields     []tableSQLField
}

func planFormSQL(ctx context.Context, tx pgx.Tx, id int64) (formSQLPlan, error) {
	target, err := catalog.DraftFormTarget(ctx, tx, id)
	p := formSQLPlan{target: target}
	if err != nil || target.Restriction != "" {
		return p, err
	}
	if id >= meta.FirstUserTableID {
		sharing, err := catalog.DraftFormSharing(ctx, tx, id)
		if err != nil {
			return p, err
		}
		p.sharing = &sharing
		if sharing.Published != nil && sharing.Shared != *sharing.Published {
			p.invalid = "表单已发布，变更跨租户共享标记需要迁移"
			return p, nil
		}
		var missing []string
		// A disabled draft may be published before its isolation fields exist in storage.
		err = tx.QueryRow(ctx, `select array(select k from unnest(array['sys_client_id','sys_org_id']) k
			where (not $2 or exists(select from pg_catalog.pg_attribute where attrelid=to_regclass(format('public.%I',$3::text))
			    and attname=k and attnum>0 and not attisdropped)
			    or exists(select from (select snapshot from xhsky_meta_published order by version desc limit 1) p
			    cross join lateral jsonb_array_elements(p.snapshot->'sys_column') c
			    join lateral jsonb_array_elements(p.snapshot->'sys_table') f on f->>'id'=c->>'sys_table_id'
			    where c->>'sys_table_id'=$1::bigint::text and lower(c->>'dbname')=k and c->>'isactive'='Y'
			    and coalesce((c->>'xhsky_physical')::boolean,
			        c->'xhsky_unbuilt_boundary' is distinct from 'true'::jsonb and f->>'isactive'='Y')))
			and not exists(select 1 from public.sys_column where sys_table_id=$1 and lower(dbname)=k and isactive='Y'))`, id, sharing.Shared, target.Name).Scan(&missing)
		if err != nil {
			return p, err
		}
		if len(missing) > 0 {
			p.invalid = "自助表单缺少启用的隔离字段：" + strings.Join(missing, "、")
			return p, nil
		}
	}
	var existing map[string]bool
	if target.Kind != "" {
		p.inspection = target.Name
		rows, err := tx.Query(ctx, `select attname from pg_catalog.pg_attribute where attrelid=to_regclass(format('public.%I',$1::text)) and`+
			` attnum>0 and not attisdropped`, target.Name)
		if err != nil {
			return p, err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return p, err
		}
		existing = make(map[string]bool, len(names))
		for _, name := range names {
			existing[name] = true
		}
	}
	d, err := draftTableSQL(ctx, tx, id, target.Name, existing)
	var invalid *apiError
	if errors.As(err, &invalid) && invalid.status == 422 {
		p.invalid = invalid.message
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.fields = d.Fields
	if existing == nil {
		create, _ := d.render()
		p.statements = []string{create}
	} else {
		for _, column := range d.Columns {
			p.statements = append(p.statements, "ALTER TABLE "+sqlTableName(target.Name)+"\n  ADD COLUMN "+column+";")
		}
	}
	return p, nil
}

func (p formSQLPlan) sql() string { return strings.Join(p.statements, "\n") }

func (p formSQLPlan) operation() string {
	if p.target.Restriction != "" {
		return ""
	}
	if p.target.Kind == "" {
		return "create_table"
	}
	return "add_columns"
}

func (a *App) formSQLState(r *http.Request, tx pgx.Tx, id int64, p formSQLPlan) (formSQLState, error) {
	ctx := r.Context()
	s := formSQLState{Table: p.target.Name, Operation: p.operation(), Fields: []tableSQLField{}, StatementCount: len(p.statements)}
	err := tx.QueryRow(ctx, `with recursive ancestors as (
		select id,parent_table_id,sys_directory_id from public.sys_table where id=$1
		union select p.id,p.parent_table_id,p.sys_directory_id from public.sys_table p
		  join ancestors a on a.parent_table_id=p.id where coalesce(a.sys_directory_id,0)=0
	)
	select coalesce(q.id,0),coalesce(q.sql_create,''),coalesce(q.preview_source,''),coalesce(q.execution_error,''),q.last_execution,
		exists(select 1 from public.b_security_admin where user_id=$2),
		coalesce(t.ismenuobj='Y',false),coalesce(t.isactive='Y',false),coalesce(c.isactive='Y',false),
		coalesce(sub.isactive='Y',false),coalesce(position('Q' in t.mask)>0,false),
		exists(select 1 from public.xhsky_user u join public.xhsky_group_user gu on gu.user_id=u.id
		  join public.xhsky_group g on g.id=gu.group_id and g.isactive and coalesce(g.sys_client_id,0)=coalesce(u.sys_client_id,0)
		  join public.sys_directory d on d.id in(select sys_directory_id from ancestors) and d.isactive='Y'
		  left join public.b_groupperm perm on perm.group_id=g.id and perm.sys_directory_id=d.id
		  left join public.xhsky_group_permission legacy on legacy.group_id=g.id and legacy.table_name=lower(t.name)
		  where u.id=t.ownerid and coalesce((perm.permission&1)=1,position('Q' in legacy.mask)>0,false))
		from public.sys_table t left join public.sys_tablesql q on q.sys_table_id=t.id
		left join public.sys_tablecategory c on c.id=t.sys_tablecategory_id
		left join public.sys_subsystem sub on sub.id=c.sys_subsystem_id where t.id=$1`, id, current(r).ID).
		Scan(&s.RowID, &s.SQL, &s.Source, &s.Error, &s.LastExecution, &s.SecurityAdmin, &s.Menu.MenuItem, &s.Menu.Active, &s.Menu.CategoryActive,
			&s.Menu.SubsystemActive, &s.Menu.QueryMask, &s.Menu.CreatorGroupRead)
	if err != nil {
		return s, err
	}
	var child *int64
	if s.RowID != 0 {
		child = &s.RowID
	}
	decision, err := a.decision(r, "sys_tablesql", "Q", child)
	if err != nil {
		return s, err
	}
	if !decision.Allowed || !decision.Fields["sql_create"].Visible {
		return s, fail(403, "无权查看表SQL")
	}
	s.Menu.Published, err = published.FormPublished(ctx, tx, id)
	if err != nil {
		return s, err
	}
	parentWrite, err := a.decision(r, "sys_table", "M", &id)
	if err != nil {
		return s, err
	}
	childWrite, err := a.decision(r, "sys_tablesql", "M", child)
	if err != nil {
		return s, err
	}
	if p.sharing != nil {
		s.Sharing = &formSharingState{Shared: p.sharing.Shared, CanEdit: s.SecurityAdmin && p.sharing.Published == nil && parentWrite.Allowed &&
			parentWrite.Fields["props"].EditWritable}
	}
	writable := parentWrite.Allowed && childWrite.Allowed
	s.CanGenerate = writable && p.target.Restriction == "" && p.invalid == ""
	s.CanInspect = writable && p.inspection != ""
	s.DefinitionError = p.invalid
	if p.target.Kind != "" {
		s.Fields = append(s.Fields, p.fields...)
	}
	s.Menu.PhysicalReady = p.invalid == "" && p.target.Restriction == "" && p.target.Kind != "" && len(p.statements) == 0
	switch {
	case p.target.Restriction != "":
		s.State = p.target.Restriction
	case p.invalid != "":
		s.State = "stale"
	case s.Error != "":
		s.State = "failed"
	case s.Menu.PhysicalReady:
		s.State = "in_sync"
	case s.Source == "R" && s.SQL != p.sql():
		s.State = "stale"
	case p.target.Kind != "":
		s.State = "missing_columns"
	case s.Source == "R":
		s.State = "ready"
	default:
		s.State = "table_missing"
	}
	s.CanExecute = s.SecurityAdmin && s.CanGenerate && s.Source == "R" && s.Error == "" && len(p.statements) > 0 && s.SQL == p.sql()
	return s, nil
}

// Table SQL operations share the route's policy transaction, including checks
// against draft records and the final write of the execution audit.
func (a *App) formSQL(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return fail(400, "表定义ID无效")
	}
	ctx := meta.WithDraftData(r.Context())
	r = r.WithContext(ctx)
	tx := a.db(ctx).(pgx.Tx)
	if err = a.authorizeRecord(r, "sys_table", "Q", id); err != nil {
		return err
	}
	if err = a.allow(r, "sys_tablesql", "Q"); err != nil {
		return err
	}
	if _, err = tableSQLRelation(ctx, tx); err != nil {
		return err
	}
	p, err := planFormSQL(ctx, tx, id)
	if err != nil {
		return err
	}
	s, err := a.formSQLState(r, tx, id, p)
	if err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		write(w, 200, s)
		return nil
	}

	if err = a.authorizeRecord(r, "sys_table", "M", id); err != nil {
		return err
	}
	if r.PathValue("operation") == "sharing" {
		if !s.SecurityAdmin {
			return fail(403, "仅安全管理员可更改跨租户共享标记")
		}
		if p.sharing == nil {
			return fail(422, "仅自助物理表单支持跨租户共享标记")
		}
		if p.sharing.Published != nil {
			return fail(409, "表单已发布，变更跨租户共享标记需要迁移")
		}
		if !s.Sharing.CanEdit {
			return fail(403, "无权修改表单扩展属性")
		}
		var req struct {
			Shared *bool `json:"cross_tenant_shared"`
		}
		if err = decode(w, r, &req); err != nil {
			return err
		}
		if req.Shared == nil {
			return fail(400, "须提供布尔值 cross_tenant_shared")
		}
		explicit := r.WithContext(catalog.WithFormSharingOperation(ctx, id, *req.Shared))
		model, err := a.model(ctx, "sys_table")
		if err != nil {
			return err
		}
		if _, err = a.saveWithinTx(explicit, tx, model, id, map[string]any{"props": p.sharing.Props}, nil, 0, mutationOptions{}); err != nil {
			return err
		}
		if p.sharing.Shared && !*req.Shared {
			if err = catalog.RestoreFormBoundaries(ctx, tx, id, current(r).ID); err != nil {
				return err
			}
		}
		p, err = planFormSQL(ctx, tx, id)
		if err != nil {
			return err
		}
		s, err = a.formSQLState(r, tx, id, p)
		if err != nil {
			return err
		}
		write(w, 200, s)
		return nil
	}
	if s.RowID == 0 {
		err = a.allow(r, "sys_tablesql", "M")
	} else {
		err = a.authorizeRecord(r, "sys_tablesql", "M", s.RowID)
	}
	if err != nil {
		return err
	}
	switch r.PathValue("operation") {
	case "generate":
		var req struct {
			Source string `json:"source"`
		}
		if err = decode(w, r, &req); err != nil {
			return err
		}
		if req.Source != "R" && req.Source != "S" {
			return fail(400, "生成来源须为 R 或 S")
		}
		if err := p.allowPreview(req.Source); err != nil {
			return err
		}
		if s.RowID == 0 {
			child, err := a.model(ctx, "sys_tablesql")
			if err != nil {
				return err
			}
			s.RowID, _, err = a.ensureTableSQL(r, tx, child, id)
			if err != nil {
				return err
			}
		}
		if err = saveFormSQLPreview(ctx, tx, s.RowID, current(r).ID, req.Source, p); err != nil {
			return err
		}
	case "execute":
		if !s.SecurityAdmin {
			return fail(403, "仅安全管理员可执行表SQL")
		}
		if err = p.target.AllowDefinitionDDL(); err != nil {
			return err
		}
		var req struct {
			SQL string `json:"sql_create"`
		}
		if err = decode(w, r, &req); err != nil {
			return err
		}
		if p.invalid != "" {
			return fail(422, p.invalid)
		}
		if !s.CanExecute || req.SQL != p.sql() {
			return fail(409, "定义已变化，请重新生成")
		}
		message, err := executeFormSQL(ctx, tx, id, s.RowID, current(r).ID, p)
		if err != nil {
			return err
		}
		if message != "" {
			// The DDL savepoint has rolled back. Return an HTTP error after committing
			// only the failure log and audit through the outer policy transaction.
			write(w, 422, map[string]string{"error": message, "state": "failed"})
			return nil
		}
		p, err = planFormSQL(ctx, tx, id)
		if err != nil {
			return err
		}
	default:
		return fail(404, "未知的表SQL操作")
	}
	s, err = a.formSQLState(r, tx, id, p)
	if err != nil {
		return err
	}
	write(w, 200, s)
	return nil
}

func (p formSQLPlan) allowPreview(source string) error {
	if err := p.target.AllowDefinitionDDL(); err != nil {
		return err
	}
	if p.invalid != "" && (source == "R" || p.inspection == "") {
		return fail(422, p.invalid)
	}
	if source == "S" && p.inspection == "" {
		return fail(422, "数据库中不存在该物理表")
	}
	return nil
}

func saveFormSQLPreview(ctx context.Context, tx pgx.Tx, row, actor int64, source string, p formSQLPlan) error {
	sql := p.sql()
	drop := ""
	if source == "S" {
		d, err := databaseTableSQL(ctx, tx, p.inspection)
		if err != nil {
			return err
		}
		sql, drop = d.render()
	}
	_, err := tx.Exec(ctx, `update public.sys_tablesql set sql_create=$2,sql_drop=nullif($3,''),sqlaction=null, preview_source=$4,
		execution_error=null,modifierid=$5,modifieddate=now(),
		sql_log=concat_ws(E'\n',nullif(sql_log,''),format('%s / 人 %s / 来源 %s',now(),$5::bigint,$4::text)) where id=$1`, row, sql, drop, source, actor)
	return err
}

func executeFormSQL(ctx context.Context, tx pgx.Tx, parent, row, actor int64, p formSQLPlan) (string, error) {
	sub, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer sub.Rollback(ctx)
	// Force PostgreSQL to parse each generated statement individually. Defaults
	// are ordinary string literals even if a session has nonstandard settings.
	if _, err = sub.Exec(ctx, "set local standard_conforming_strings=on"); err != nil {
		return "", err
	}
	for _, stmt := range p.statements {
		if _, err = sub.Conn().PgConn().ExecParams(ctx, stmt, nil, nil, nil, nil).Close(); err != nil {
			break
		}
	}
	message := ""
	result := "执行成功"
	if err != nil {
		var pe *pgconn.PgError
		if !errors.As(err, &pe) {
			return "", err
		}
		if err = sub.Rollback(ctx); err != nil {
			return "", err
		}
		message = fmt.Sprintf("执行失败，已整体回滚：%s (%s)", pe.Message, pe.Code)
		result = message
	} else if err = sub.Commit(ctx); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `update public.sys_tablesql set execution_error=nullif($2,''),preview_source=case when $2='' then null else`+
		` preview_source end,modifierid=$3,modifieddate=now(),
		last_execution=jsonb_build_object('at',now(),'actor_id',$3::bigint,'success',$2='','operation',$6::text,'statement_count',$7::int),
		sql_log=concat_ws(E'\n',nullif(sql_log,''),format('%s / 人 %s / %s',now(),$3::bigint,$4::text),$5::text) where id=$1`, row, message, actor,
		result, p.sql(), p.operation(), len(p.statements)); err != nil {
		return "", err
	}
	err = security.AuditEvent(ctx, tx, actor, "table_sql.execute", parent, map[string]any{"table": p.target.Name, "sql": p.sql(), "result": result})
	return message, err
}

// Existing clients may still save the R/S action if their published field configuration permits it.
func (a *App) generateSavedTableSQL(r *http.Request, tx pgx.Tx, row int64) error {
	ctx := r.Context()
	var parent int64
	var source string
	if err := tx.QueryRow(ctx, `select sys_table_id,coalesce(sqlaction,'') from public.sys_tablesql where id=$1`, row).Scan(&parent, &source); err != nil {
		return err
	}
	if err := a.authorizeRecord(r, "sys_table", "M", parent); err != nil {
		return err
	}
	if source != "R" && source != "S" {
		return nil
	}
	p, err := planFormSQL(ctx, tx, parent)
	if err != nil {
		return err
	}
	if err := p.allowPreview(source); err != nil {
		return err
	}
	return saveFormSQLPreview(ctx, tx, row, current(r).ID, source, p)
}
