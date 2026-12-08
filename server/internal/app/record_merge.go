package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/managedaction"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/recordmerge"
	"xh-sky/server/internal/security"
)

type mergeInput struct {
	Source  int64             `json:"source"`
	Target  int64             `json:"target"`
	Choices map[string]string `json:"choices"`
	Version string            `json:"version"`
}
type mergeField struct {
	Source *string `json:"source"`
	Target *string `json:"target"`
	Policy string  `json:"policy"`
	Choice string  `json:"choice"`
}
type mergeLink struct {
	Table   string `json:"table"`
	Field   string `json:"field"`
	ID      int64  `json:"id"`
	Version string `json:"version"`
}
type mergePreview struct {
	Source  int64                 `json:"source"`
	Target  int64                 `json:"target"`
	Fields  map[string]mergeField `json:"fields"`
	Links   []mergeLink           `json:"links"`
	Version string                `json:"version"`
}
type mergeJob struct {
	a          *App
	r          *http.Request
	tx         pgx.Tx
	m          *Model
	rule       recordmerge.Merge
	in         mergeInput
	p          mergePreview
	patch      map[string]any
	models     map[string]*Model
	parameters map[int64]map[string]string
}

func (j *mergeJob) editable(table string, id int64) error {
	for _, op := range []string{"Q", "M"} {
		if err := j.a.authorizeRecord(j.r.WithContext(managedaction.RowContext(j.r.Context(), table)), table, op, id); err != nil {
			return err
		}
	}
	return nil
}
func (j *mergeJob) model(table string) (*Model, error) {
	if m := j.models[table]; m != nil {
		return m, nil
	}
	r := j.r.Clone(managedaction.RowContext(j.r.Context(), table))
	r.SetPathValue("table", table)
	m, err := j.a.load(r, "M")
	if err == nil {
		j.models[table] = m
	}
	return m, err
}
func (j *mergeJob) prepare() error {
	ctx := j.r.Context()
	p := &j.p
	versions := []string{}
	var tenants []string
	for _, id := range []int64{p.Source, p.Target} {
		var v, tenant string
		if err := j.tx.QueryRow(ctx, "select "+recordVersion(j.m)+", coalesce(to_jsonb("+meta.Quote(j.m.Name)+")->>'sys_client_id','') from "+meta.Quote(j.m.Name)+" where id=$1 for update", id).Scan(&v, &tenant); err != nil {
			return err
		}
		tenants = append(tenants, tenant)
		versions = append(versions, v)
	}
	if tenants[0] != tenants[1] {
		return fail(403, "不能跨租户合并记录")
	}
	for k, c := range j.in.Choices {
		if j.rule.Fields[k] != "choose" || (c != "source" && c != "target") {
			return fail(422, "无效的字段选择")
		}
	}
	for _, k := range slices.Sorted(maps.Keys(j.rule.Fields)) {
		f := j.m.field(k)
		if !managedReadable(f) {
			return fail(403, "缺少合并字段读取权限")
		}
		var v mergeField
		v.Policy = j.rule.Fields[k]
		v.Choice = j.in.Choices[k]
		if v.Policy == "choose" && v.Choice == "" {
			v.Choice = "target"
		}
		col := meta.Quote(k)
		table := meta.Quote(j.m.Name)
		err := j.tx.QueryRow(ctx, "select s."+col+"::text,t."+col+"::text from "+table+" s,"+table+" t where s.id=$1 and t.id=$2", p.Source, p.Target).Scan(&v.Source, &v.Target)
		if err != nil {
			return err
		}
		use, err := recordmerge.Pick(v.Policy, v.Choice, v.Source, v.Target)
		if err != nil {
			return fail(409, k+"："+err.Error())
		}
		if use {
			if !f.Modifiable || !bit(f.Mask, 3) {
				return fail(403, "合并字段不可修改")
			}
			if v.Source == nil {
				j.patch[k] = nil
			} else {
				j.patch[k] = *v.Source
			}
		}
		p.Fields[k] = v
	}
	for _, rel := range j.rule.Relations {
		if rel.Policy == "history" {
			continue
		}
		var affected bool
		if err := j.tx.QueryRow(ctx, "select exists(select from "+meta.Quote(rel.Table)+" where "+meta.Quote(rel.Field)+"=$1)", p.Source).Scan(&affected); err != nil {
			return err
		}
		if !affected {
			continue
		}
		m, err := j.model(rel.Table)
		if err != nil {
			return err
		}
		f := m.field(rel.Field)
		if !managedReadable(f) || rel.Policy == "move" && (!f.Modifiable || !bit(f.Mask, 3)) {
			return fail(403, "缺少关系字段处理权限")
		}
		rows, err := j.tx.Query(ctx, "select id::bigint,"+recordVersion(m)+" from "+meta.Quote(m.Name)+" where "+meta.Quote(rel.Field)+"=$1 order by id limit 5001", p.Source)
		if err != nil {
			return err
		}
		links, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mergeLink, error) {
			link := mergeLink{Table: m.Name, Field: rel.Field}
			err := row.Scan(&link.ID, &link.Version)
			return link, err
		})
		if err != nil {
			return err
		}
		for _, l := range links {
			if err = j.editable(l.Table, l.ID); err != nil {
				return fail(403, "缺少受影响记录处理权限")
			}
			if rel.Policy == "reject" {
				return fail(409, "来源仍有禁止迁移的引用")
			}
		}
		if len(p.Links)+len(links) > 5000 {
			return fail(422, "本次合并超过 5000 条关系")
		}
		p.Links = append(p.Links, links...)
	}
	policy, err := security.Version(ctx, j.tx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal([]any{current(j.r).ID, j.m.Name, j.rule, policy, versions, p})
	if err != nil {
		return err
	}
	p.Version = fmt.Sprintf("%x", sha256.Sum256(raw))
	return nil
}
func (j *mergeJob) save(table string, id int64, patch map[string]any) error {
	if len(patch) == 0 {
		return nil
	}
	m, err := j.model(table)
	if err != nil {
		return err
	}
	r := j.r.Clone(managedaction.RowContext(j.r.Context(), table))
	r.SetPathValue("table", table)
	var version string
	if err = j.tx.QueryRow(r.Context(), "select "+recordVersion(m)+" from "+meta.Quote(table)+" where id=$1 for update", id).Scan(&version); err != nil {
		return err
	}
	_, err = j.a.saveWithinTx(r, j.tx, m, id, patch, nil, 0, mutationOptions{Version: version})
	return err
}
func (j *mergeJob) execute() error {
	ctx := j.r.Context()
	p := j.p
	actor := current(j.r).ID
	table := j.m.Name
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	// Reserve the source and exclude it from candidate searches while both actions run.
	_, err = j.tx.Exec(ctx, "insert into xhsky_merge.history(form_name,source_id,target_id,actor_id,preview,details) values($1,$2,$3,$4,$5,$6)", table, p.Source, p.Target, actor, p.Version, raw)
	if err != nil {
		return err
	}
	var xid string
	if err = j.tx.QueryRow(ctx, "select pg_current_xact_id()::text").Scan(&xid); err != nil {
		return err
	}
	run := func(action, id int64, kind string) error {
		_, err := j.a.ExecuteManagedAction(ctx, j.tx, actor, table, action, catalog.ActionInput{IDs: []int64{id}, Confirmed: true, Parameters: j.parameters[action], RequestKey: "merge-" + xid + "-" + kind + "-" + p.Version})
		return err
	}
	// Apply all FK and field changes to the same row together. A relation may
	// have multiple keys pointing to the source (including on the retained row).
	type row struct {
		table string
		id    int64
	}
	target := row{table, p.Target}
	order := []row{target}
	changes := map[row]map[string]any{target: j.patch}
	for _, l := range p.Links {
		key := row{l.Table, l.ID}
		if changes[key] == nil {
			changes[key] = map[string]any{}
			order = append(order, key)
		}
		if prior, exists := changes[key][l.Field]; exists && str(prior) != str(p.Target) {
			return fail(409, "字段取舍与关系迁移冲突："+l.Field)
		}
		changes[key][l.Field] = p.Target
	}
	for _, key := range order {
		if err = j.save(key.table, key.id, changes[key]); err != nil {
			return err
		}
	}
	if err = run(j.rule.MergeAction, p.Target, "target"); err != nil {
		return err
	}
	if err = run(j.rule.ArchiveAction, p.Source, "source"); err != nil {
		return err
	}
	var active bool
	if err = j.tx.QueryRow(ctx, "select coalesce(lower(to_jsonb(s)->>'isactive') in ('y','true','1'),false) from "+meta.Quote(table)+" s where id=$1", p.Source).Scan(&active); err != nil {
		return err
	}
	if active {
		return fail(409, "归档动作执行后来源仍然启用")
	}
	for _, rel := range j.rule.Relations {
		if rel.Policy == "history" {
			continue
		}
		var remains bool
		if err = j.tx.QueryRow(ctx, "select exists(select from "+meta.Quote(rel.Table)+" where "+meta.Quote(rel.Field)+"=$1)", p.Source).Scan(&remains); err != nil {
			return err
		}
		if remains {
			return fail(409, "动作执行后来源仍有待处理关系")
		}
	}
	for _, l := range p.Links {
		if err = j.editable(l.Table, l.ID); err != nil {
			return err
		}
		var moved bool
		if err = j.tx.QueryRow(ctx, "select "+meta.Quote(l.Field)+" is not distinct from $2 from "+meta.Quote(l.Table)+" where id=$1", l.ID, p.Target).Scan(&moved); err != nil {
			return err
		}
		if !moved {
			return fail(409, "动作改变了已迁移的关系")
		}
	}
	if err = j.a.authorizeWritten(j.r, table, "M", p.Source); err != nil {
		return err
	}
	if err = j.editable(table, p.Target); err != nil {
		return err
	}
	return security.AuditEvent(ctx, j.tx, actor, "record.merge", p.Target, map[string]any{"table": table, "source": p.Source, "preview": p.Version, "moves": p.Links, "choices": j.in.Choices})
}
func (a *App) mergeRecords(w http.ResponseWriter, r *http.Request) error {
	ctx := managedaction.RowContext(r.Context(), r.PathValue("table"))
	r = r.WithContext(ctx)
	m, err := a.load(r, "M")
	if err != nil {
		return err
	}
	if !m.MergeEnabled {
		return fail(404, "尚未发布合并规则")
	}
	tx := a.db(ctx).(pgx.Tx)
	j := mergeJob{a: a, r: r, tx: tx, m: m, patch: map[string]any{}, models: map[string]*Model{m.Name: m}, parameters: map[int64]map[string]string{}}
	if err = decode(w, r, &j.in); err != nil {
		return err
	}
	in := j.in
	if in.Source <= 0 || in.Target <= 0 || in.Source == in.Target {
		return fail(422, "请选择两条不同的记录")
	}
	if err = tx.QueryRow(ctx, "select definition from xhsky_meta_runtime.sys_merge_rule where sys_table_id=$1", m.ID).Scan(&j.rule); err != nil {
		return err
	}
	j.p = mergePreview{Source: in.Source, Target: in.Target, Fields: map[string]mergeField{}, Links: []mergeLink{}}
	if j.rule.Keep == "lowest_id" && in.Source < in.Target {
		j.p.Source, j.p.Target = in.Target, in.Source
	}
	execute := strings.HasSuffix(r.Pattern, "/execute")
	tables := map[string]bool{m.Name: true}
	for _, rel := range j.rule.Relations {
		if rel.Policy != "history" {
			tables[rel.Table] = true
		}
	}
	// Keep membership stable, including FK-like metadata relations without physical FK locks.
	if execute {
		for _, table := range slices.Sorted(maps.Keys(tables)) {
			if _, err = tx.Exec(ctx, "lock table "+meta.Quote(table)+" in share row exclusive mode"); err != nil {
				return err
			}
		}
	}
	for _, id := range []int64{j.p.Source, j.p.Target} {
		if err = j.editable(m.Name, id); err != nil {
			return err
		}
	}
	for _, binding := range []struct{ record, action int64 }{{j.p.Target, j.rule.MergeAction}, {j.p.Source, j.rule.ArchiveAction}} {
		available, err := catalog.RecordActions(ctx, tx, current(r).ID, m.Name, binding.record)
		if err != nil {
			return err
		}
		ix := slices.IndexFunc(available, func(a catalog.Action) bool { return a.ID == binding.action && a.Enabled })
		if ix < 0 {
			return fail(403, "缺少合并或归档动作权限")
		}
		params := map[string]string{}
		for _, param := range available[ix].Managed.Parameters {
			switch param.Key {
			case "source":
				params[param.Key] = str(j.p.Source)
			case "target":
				params[param.Key] = str(j.p.Target)
			}
		}
		j.parameters[binding.action] = params
	}
	var used bool
	if err = tx.QueryRow(ctx, "select exists(select from xhsky_merge.history where form_name=$1 and source_id in ($2,$3))", m.Name, in.Source, in.Target).Scan(&used); err != nil {
		return err
	}
	if used {
		// A lost response can be retried without exposing historical field values.
		if execute && in.Version != "" {
			var previous map[string]mergeField
			err = tx.QueryRow(ctx, "select details->'fields' from xhsky_merge.history where form_name=$1 and source_id=$2 and target_id=$3 and actor_id=$4 and preview=$5", m.Name, j.p.Source, j.p.Target, current(r).ID, in.Version).Scan(&previous)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if err == nil {
				for k, c := range in.Choices {
					if previous[k].Policy != "choose" || previous[k].Choice != c {
						return fail(409, "重试与已执行的字段选择不一致")
					}
				}
				for k, f := range previous {
					if f.Choice == "source" && in.Choices[k] != "source" {
						return fail(409, "重试与已执行的字段选择不一致")
					}
				}

				write(w, 200, map[string]any{"source": j.p.Source, "target": j.p.Target, "version": in.Version, "applied": true})
				return nil
			}
		}
		return fail(409, "所选记录已归档，请刷新")
	}
	if err = j.prepare(); err != nil {
		return err
	}
	if execute {
		if in.Version == "" || in.Version != j.p.Version {
			return fail(409, "合并预览已变化，请重新预览")
		}
		if err = j.execute(); err != nil {
			return err
		}
	}
	write(w, 200, j.p)
	return nil
}
