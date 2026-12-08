package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	b "xh-sky/server/internal/packagebundle"
	"xh-sky/server/internal/published"
	"xh-sky/server/internal/security"
	"xh-sky/server/migrations"
)

type packageRecord struct {
	id       int64
	previous map[string]string
}
type packageInstall struct {
	ctx      context.Context
	tx       pgx.Tx
	subject  security.Subject
	manifest b.Manifest
	records  map[string]packageRecord
	bindings map[string]int64
}

func (p *packageInstall) scope(it b.Item) int64 {
	if b.Kinds[it.Type].Tenant {
		return p.subject.ClientID
	}
	return 0
}
func (p *packageInstall) install() (bool, error) {
	plan, err := p.manifest.Plan()
	if err != nil {
		return false, fail(422, err.Error())
	}
	if p.subject.ClientID <= 0 {
		return false, fail(422, "请指定目标租户")
	}
	digest := p.manifest.Digest()
	// The request holds the exclusive policy barrier. The global receipt prevents
	// two tenants installing incompatible versions of the same shared definitions.
	for _, scope := range []int64{0, p.subject.ClientID} {
		var version int
		var prev string
		err = p.tx.QueryRow(p.ctx, `select version,digest from xhsky_package_install where client_id=$1 and package_key=$2`, scope, p.manifest.Key).Scan(&version, &prev)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		if version > p.manifest.Version || version == p.manifest.Version && prev != digest {
			return false, fail(409, "包版本回退或同版内容冲突")
		}
		if version == p.manifest.Version && scope != 0 {
			return false, nil
		}
	}
	status, err := published.Inspect(p.ctx, p.tx)
	if err != nil {
		return false, err
	}
	if status.Count != 0 {
		return false, fail(409, "请先处理未发布的配置草稿")
	}
	var newForms []int64
	p.records = map[string]packageRecord{}
	for _, it := range plan {
		var r packageRecord
		var kind string
		err = p.tx.QueryRow(p.ctx, `select kind,local_id,applied from xhsky_package_item where scope_id=$1 and package_key=$2 and stable_key=$3`, p.scope(it), p.manifest.Key, it.Key).Scan(&kind, &r.id, &r.previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		if kind != "" && kind != it.Type {
			return false, fail(409, it.Key+"：稳定键已绑定其他类型")
		}
		if strings.HasPrefix(it.Type, "base-") {
			found, err := baseRecord(p.ctx, p.tx, it.Type, p.subject.ClientID, 0, it.Values)
			if err != nil {
				return false, err
			}
			if it.Type == "base-stat-report" {
				decision, err := (security.Service{DB: p.tx}).Authorize(p.ctx, p.subject, security.Resource{Table: reportTemplate, ObjectID: &found.id}, security.Query)
				if err != nil {
					return false, err
				}
				if !decision.Allowed {
					return false, security.Deny("没有导航目标查询权限")
				}
			}
			if r.id != 0 && r.id != found.id {
				return false, fail(409, it.Key+"：基础定义已改指")
			}
			p.records[it.Key] = found
			continue
		}
		if table := b.Kinds[it.Type].Table; table != "" && r.id == 0 && it.Type != "button-binding" {
			err = p.tx.QueryRow(p.ctx, `select nextval(pg_get_serial_sequence($1,'id'))`, "public."+table).Scan(&r.id)
			if err != nil {
				return false, err
			}
		}
		p.records[it.Key] = r
		if it.Type == "form" && r.previous == nil {
			newForms = append(newForms, r.id)
		}
	}
	for _, it := range plan {
		if it.Phase == "define" && !strings.HasPrefix(it.Type, "base-") {
			if err = p.definition(it); err != nil {
				return false, fmt.Errorf("%s: %w", it.Key, err)
			}
		}
	}
	for _, id := range newForms {
		if err = catalog.RestoreFormBoundaries(p.ctx, p.tx, id, p.subject.UserID); err != nil {
			return false, err
		}
	}
	if err = p.physical(plan); err != nil {
		return false, err
	}
	_, err = p.tx.Exec(p.ctx, `insert into sys_package_manifest(sys_client_id,package_key,version,manifest) values($1,$2,$3,$4) on conflict do nothing`, p.subject.ClientID, p.manifest.Key, p.manifest.Version, p.manifest)
	if err != nil {
		return false, err
	}
	var same bool
	if err = p.tx.QueryRow(p.ctx, `select manifest=$4::jsonb from sys_package_manifest where sys_client_id=$1 and package_key=$2 and version=$3`, p.subject.ClientID, p.manifest.Key, p.manifest.Version, p.manifest).Scan(&same); err != nil {
		return false, err
	}
	if !same {
		return false, fail(409, "目标租户已有不同内容的同版清单")
	}
	if _, err = published.Publish(p.ctx, p.tx, &p.subject.UserID, "package/"+p.manifest.Key); err != nil {
		return false, err
	}
	for _, it := range plan {
		if it.Phase != "define" {
			if err = p.initialize(it); err != nil {
				return false, fmt.Errorf("%s: %w", it.Key, err)
			}
		}
	}
	for _, scope := range []int64{0, p.subject.ClientID} {
		_, err = p.tx.Exec(p.ctx, `insert into xhsky_package_install values($1,$2,$3,$4) on conflict(client_id,package_key) do update set version=excluded.version,digest=excluded.digest`, scope, p.manifest.Key, p.manifest.Version, digest)
		if err != nil {
			return false, err
		}
	}
	return true, security.AuditEvent(p.ctx, p.tx, p.subject.UserID, "package.install", 0, map[string]any{"key": p.manifest.Key, "version": p.manifest.Version, "client": p.subject.ClientID})
}
func (p *packageInstall) remember(it b.Item, id int64, applied map[string]string) error {
	_, err := p.tx.Exec(p.ctx, `insert into xhsky_package_item values($1,$2,$3,$4,$5,$6) on conflict(scope_id,package_key,stable_key) do update set applied=excluded.applied`, p.scope(it), p.manifest.Key, it.Key, it.Type, id, applied)
	if err == nil {
		p.records[it.Key] = packageRecord{id, applied}
	}
	return err
}
func (p *packageInstall) values(it b.Item) map[string]string {
	values := maps.Clone(it.Values)
	if values == nil {
		values = map[string]string{}
	}
	for col, key := range it.Refs {
		values[col] = strconv.FormatInt(p.records[key].id, 10)
	}
	return values
}

// Use the relation's declared PG types for values. Omitted columns retain their defaults.
func writePackageRecord(ctx context.Context, tx pgx.Tx, table string, id int64, values map[string]string, create bool) error {
	cols := slices.Sorted(maps.Keys(values))
	quoted := make([]string, 0, len(cols))
	for _, col := range cols {
		quoted = append(quoted, meta.Quote(col))
	}
	fields := strings.Join(quoted, ",")
	rel := "public." + meta.Quote(table)
	source := " from jsonb_populate_record(null::" + rel + ",$2::jsonb) v"
	q := "update " + rel + " t set (" + fields + ")=(select " + fields + source + ") where t.id=$1"
	if create {
		q = "insert into " + rel + "(id," + fields + ") select $1," + fields + source
	}
	payload := map[string]any{}
	for col, value := range values {
		if value == "" && table == "sys_sms_report_binding" && col == "template_ref" {
			payload[col] = nil
		} else if b.JSONColumn(table, col) {
			payload[col] = json.RawMessage(value)
		} else {
			payload[col] = value
		}
	}
	_, err := tx.Exec(ctx, q, id, payload)
	return err
}
func (p *packageInstall) definition(it b.Item) error {
	if it.Type == "button-binding" {
		return p.buttonBinding(it)
	}
	k := b.Kinds[it.Type]
	r := p.records[it.Key]
	values := p.values(it)
	if strings.HasSuffix(it.Type, "-print-binding") {
		values["inherited"] = "false"
	}
	if it.Type == "time-rule" || it.Type == "notification-source" || it.Type == "notification-template" || b.ReportBindingKind(it.Type) || it.Type == "command-binding" || it.Type == "ui-binding" || it.Type == "workflow-binding" || b.StateKind(it.Type) {
		var err error
		r, err = p.bindingRecord(it, r, values)
		if err != nil {
			return err
		}
	}
	if it.Type == "sms-report-binding" && it.Refs["template_ref"] == "" {
		values["template_ref"] = ""
	}
	if it.Type == "workflow-binding" {
		var d meta.BindingDefinition
		if err := json.Unmarshal([]byte(values["definition"]), &d); err != nil {
			return err
		}
		for i, program := range d.Programs {
			col := "program." + program.Key
			d.Programs[i].ActionID = p.records[it.Refs[col]].id
			delete(values, col)
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return err
		}
		values["definition"] = string(raw)
	}
	if it.Type == "ui-binding" || it.Type == "time-rule" || b.StateKind(it.Type) {
		column := "props"
		if it.Type != "ui-binding" {
			column = "definition"
		}
		var props map[string]any
		if err := json.Unmarshal([]byte(values[column]), &props); err != nil {
			return err
		}
		for col, key := range it.Refs {
			if col != "sys_table_id" {
				props[col] = p.records[key].id
				delete(values, col)
			}
		}
		raw, err := json.Marshal(props)
		if err != nil {
			return err
		}
		values[column] = string(raw)
	}
	for col, value := range values {
		if b.JSONColumn(k.Table, col) {
			values[col] = canonicalPackageJSON([]byte(value))
		}
	}
	if k.Tenant {
		values["sys_client_id"] = strconv.FormatInt(p.subject.ClientID, 10)
	}
	rel := "public." + meta.Quote(k.Table)
	if it.Type == "form" && migrations.ForbiddenTable(values["name"]) {
		return fail(422, "禁止登记内部表")
	}
	// Never adopt an unrelated local record just because its natural key matches.
	conditions := []string{}
	args := []any{r.id}
	identity := strings.Fields(k.Identity)
	if k.Tenant {
		identity = append(identity, "sys_client_id")
	}
	for _, col := range identity {
		args = append(args, values[col])
		conditions = append(conditions, fmt.Sprintf("lower(%s::text)=lower($%d)", meta.Quote(col), len(args)))
	}
	var conflict bool
	if err := p.tx.QueryRow(p.ctx, "select exists(select from "+rel+" where id<>$1 and "+strings.Join(conditions, " and ")+")", args...).Scan(&conflict); err != nil {
		return err
	}
	if conflict {
		return fail(409, "本地已有同键配置")
	}
	if it.Type == "form" && r.previous == nil {
		var taken bool
		if err := p.tx.QueryRow(p.ctx, "select to_regclass(format('public.%I',lower($1))) is not null", values["name"]).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fail(409, "物理表已存在")
		}
	}
	source := packagePrintSource(it.Type)
	if it.File != nil {
		values[source.field] = fmt.Sprintf("/api/bc/%s/%d/file", source.route, r.id)
	}
	applied := maps.Clone(r.previous)
	if applied == nil {
		applied = map[string]string{}
	}
	maps.Copy(applied, values)
	if it.Type == "form" {
		if old := r.previous["$enum"]; old != "" && old != it.EnumKey {
			return fail(409, "枚举编码字段不可变更")
		}
		applied["$enum"] = it.EnumKey
	}
	if r.previous != nil {
		var raw map[string]json.RawMessage
		if err := p.tx.QueryRow(p.ctx, "select to_jsonb(t) from "+rel+" t where id=$1 for update", r.id).Scan(&raw); err != nil {
			if err == pgx.ErrNoRows {
				return fail(409, "原配置记录缺失")
			}
			return err
		}
		for _, col := range identity {
			if packageText(raw[col]) != r.previous[col] || values[col] != r.previous[col] {
				return fail(409, "配置身份发生变化："+col)
			}
		}
		for col, want := range values {
			old, managed := r.previous[col]
			actual := packageText(raw[col])
			if b.JSONColumn(k.Table, col) {
				actual = canonicalPackageJSON(raw[col])
			}
			if actual == want {
				delete(values, col)
				continue
			}
			if managed && actual != old || !managed && actual != "" {
				if it.Policy == "fail" {
					return fail(409, "本地已修改："+col)
				}
				applied[col] = old
				delete(values, col)
				continue
			}
			fieldDDL := it.Type == "field" && slices.Contains([]string{"coltype", "nullable", "isak", "obtainmanner", "ref_column_id"}, col)
			formDDL := it.Type == "form" && (col == "pk_column_id" || col == "ak_column_id")
			if fieldDDL || formDDL {
				return fail(409, "已建表的物理属性变更需要迁移："+col)
			}
		}
	}
	if len(values) > 0 {
		if err := writePackageRecord(p.ctx, p.tx, k.Table, r.id, values, r.previous == nil); err != nil {
			return err
		}
	}
	if f := it.File; f != nil {
		localFile, err := b.MapSubreports(f.Content, func(ref string) (string, error) {
			return fmt.Sprintf("t%d", p.records[strings.TrimPrefix(ref, "key:")].id), nil
		})
		if err != nil {
			return err
		}
		var existing []byte
		var filename string
		err = p.tx.QueryRow(p.ctx, "select content,filename from "+source.files+" where "+source.key+"=$1", r.id).Scan(&existing, &filename)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		prior := r.previous["$file"]
		current := ""
		if err == nil {
			current = filename + "/" + b.Digest(existing)
		}
		wanted := f.Name + "/" + b.Digest(localFile)
		switch {
		case current == wanted:
			applied["$file"] = wanted
		case current == prior:
			q := "insert into " + source.files + "(" + source.key + ",filename,content) values($1,$2,$3) on conflict(" + source.key + ") do update set filename=excluded.filename,content=excluded.content,modified_at=now()"
			if it.Type == "report" {
				q += ",generated=false"
			}
			_, err = p.tx.Exec(p.ctx, q, r.id, f.Name, localFile)
			if err != nil {
				return err
			}
			applied["$file"] = wanted
		case it.Policy == "fail":
			return fail(409, "模板文件已被本地修改")
		default:
			applied["$file"] = prior
		}
	}
	return p.remember(it, r.id, applied)
}
func canonicalPackageJSON(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&value) != nil {
		return string(raw)
	}
	result, _ := json.Marshal(value)
	return string(result)
}
func packageText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}
func (p *packageInstall) physical(plan []b.Item) error {
	// Defer generated foreign keys until all referenced tables exist.
	var foreign []string
	if _, err := p.tx.Exec(p.ctx, "set local standard_conforming_strings=on"); err != nil {
		return err
	}
	for _, it := range plan {
		if it.Type != "form" {
			continue
		}
		id := p.records[it.Key].id
		ddl, err := planFormSQL(p.ctx, p.tx, id)
		if err != nil {
			return err
		}
		if err = ddl.target.AllowDefinitionDDL(); err != nil {
			return err
		}
		if ddl.invalid != "" {
			return fail(422, ddl.invalid)
		}
		statements := ddl.statements
		if ddl.target.Kind == "" {
			d, err := draftTableSQL(p.ctx, p.tx, id, ddl.target.Name, nil)
			if err != nil {
				return err
			}
			var constraints []string
			for _, c := range d.Constraints {
				if strings.HasPrefix(c, "FOREIGN KEY ") {
					foreign = append(foreign, "ALTER TABLE "+sqlTableName(d.Name)+" ADD "+c)
				} else {
					constraints = append(constraints, c)
				}
			}
			d.Constraints = constraints
			create, _ := d.render()
			statements = []string{create}
		}
		for _, stmt := range statements {
			if _, err = p.tx.Exec(p.ctx, stmt, pgx.QueryExecModeExec); err != nil {
				return err
			}
		}
	}
	for _, stmt := range foreign {
		if _, err := p.tx.Exec(p.ctx, stmt, pgx.QueryExecModeExec); err != nil {
			return err
		}
	}
	return nil
}
