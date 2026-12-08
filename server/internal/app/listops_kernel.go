package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"xh-sky/server/internal/formrules"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/listops"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/system"
)

type listopsKernel struct {
	app     *App
	request *http.Request
}

func (k listopsKernel) WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return system.WithTx(context.WithValue(ctx, transactionKey{}, tx), tx)
}
func (k listopsKernel) req(ctx context.Context, table, action string, parent *listops.Parent) *http.Request {
	ctx = context.WithValue(ctx, userKey, current(k.request))
	r := k.request.Clone(ctx)
	r.SetPathValue("table", table)
	r.Method = "POST"
	if action == "M" {
		r.Method = "PATCH"
	}
	q := url.Values{}
	if parent != nil {
		q.Set("parent_table", parent.Table)
		q.Set("parent_id", parent.ID)
		if parent.RelationID != 0 {
			r = r.WithContext(context.WithValue(r.Context(), printRelationKey{}, parent.RelationID))
		}
	}
	r.URL.RawQuery = q.Encode()
	return r
}
func (k listopsKernel) Describe(ctx context.Context, table, action string) (listops.Schema, error) {
	r := k.req(ctx, table, action, nil)
	loadAction := action
	if action == "X" || action == "print" {
		loadAction = "Q"
		if err := k.app.allow(r, table, "X"); err != nil {
			return listops.Schema{}, err
		}
	}
	m, err := k.app.load(r, loadAction)
	if err != nil {
		return listops.Schema{}, err
	}
	scene := 4
	if action == "print" {
		scene = 7
	}
	s := listops.Schema{Table: table, Label: m.Label, Fields: []listops.FieldSpec{}, UniqueKeys: [][]string{}, Revision: listops.Digest(m)}
	reset := copyResetFields(m)
	for _, f := range m.Fields {
		if !f.Physical && f.Expr == "" {
			continue
		}
		systemValue := f.Obtain == "pk" || f.Obtain == "trigger" || f.Obtain == "operate" || f.Obtain == "sysdate" || f.Obtain == "sheetNo"
		input := f.Physical && !reset[f.Key] && !systemValue
		visible := k.visibleField(r, m, f)
		read := (f.Key == "id" || bit(f.Mask, scene)) && visible
		exportBlocked := ""
		switch {
		case f.Key == "id":
			exportBlocked = "主键不导出"
		case !bit(f.Mask, 4):
			exportBlocked = "列表未显示（字段 MASK 第 5 位未开启）"
		case !read:
			exportBlocked = "无读取权限"
		}
		s.Fields = append(s.Fields,
			listops.FieldSpec{ChildRead: (f.Key == "id" || bit(f.Mask, 5)) && visible, Mask: f.Mask, Linked: strings.Contains(f.Original, ";"),
				Key:   f.Key,
				Label: f.Label,
				Type:  f.Type,
				Create: input && bit(f.Mask,
					1),
				Modify: input && bit(f.Mask,
					3) && f.Modifiable,

				Read:          read,
				Export:        exportBlocked == "",
				ExportBlocked: exportBlocked,
				Required:      f.Required,
				Default:       f.Default,
				Reference:     f.Reference,
				OptionGroup:   f.OptionGroup,
				Obtain:        f.Obtain,
				DateTime:      f.DateTime,
				CopyReset:     reset[f.Key]})
	}
	rows, err := k.app.db(ctx).Query(ctx, `select array_agg(a.attname::text order by x.ordinality)
 from pg_index i join lateral unnest(i.indkey) with ordinality x(attnum,ordinality) on true
 join pg_attribute a on a.attrelid=i.indrelid and a.attnum=x.attnum
 where i.indrelid=to_regclass($1) and i.indisunique and i.indpred is null and i.indexprs is null
 group by i.indexrelid`, table)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var keys []string
		if err = rows.Scan(&keys); err != nil {
			return s, err
		}
		valid := true
		for _, key := range keys {
			if s.Field(key) == nil {
				valid = false
			}
		}
		if valid {
			s.UniqueKeys = append(s.UniqueKeys, keys)
		}
	}
	if err = rows.Err(); err != nil {
		return s, err
	}
	rows.Close()
	var alternate *string
	err = k.app.db(ctx).QueryRow(ctx, `select c.dbname from xhsky_meta_runtime.sys_table t left join xhsky_meta_runtime.sys_column c on c.id=t.ak_column_id
 where lower(t.name)=$1`, table).Scan(&alternate)
	if err != nil {
		return s, err
	}
	if alternate != nil {
		key := strings.ToLower(*alternate)
		if field := s.Field(key); field != nil && field.Read {
			exists := false
			for _, candidate := range s.UniqueKeys {
				if len(candidate) == 1 && candidate[0] == key {
					exists = true
				}
			}
			if !exists {
				s.UniqueKeys = append(s.UniqueKeys, []string{key})
			}
		}
	}
	sort.Slice(s.UniqueKeys, func(i, j int) bool { return strings.Join(s.UniqueKeys[i], ",") < strings.Join(s.UniqueKeys[j], ",") })
	m.PolicyVersion = 0
	s.Revision = listops.Digest(struct {
		Model  *Model
		Fields []listops.FieldSpec
		Keys   [][]string
	}{m, s.Fields, s.UniqueKeys})
	return s, nil
}
func readJSON(raw []byte) (map[string]any, error) {
	values := map[string]any{}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	err := d.Decode(&values)
	return values, err
}
func (k listopsKernel) Query(ctx context.Context, table string, input listops.Query) ([]listops.Record, error) {
	if meta.IsConfiguration(table) && !input.PublishedConfig {
		ctx = meta.WithDraftData(ctx)
	}
	if input.Scope == "accessible" && len(input.IDs) == 0 {
		return []listops.Record{}, nil
	}
	r := k.req(ctx, table, "Q", input.Parent)
	q := r.URL.Query()
	q.Set("filter", string(encodeJSON(input.Filter)))
	q.Set("sort", input.Sort)
	q.Set("direction", input.Direction)
	r.URL.RawQuery = q.Encode()
	m, err := k.app.load(r, "Q")
	if err != nil {
		return nil, err
	}
	for i := range m.Fields {
		if !k.visibleField(r, m, m.Fields[i]) {
			m.Fields[i].Expr = ""
			m.Fields[i].Mask = "0000000000"
		}
	}
	prepared, err := k.app.prepareListQuery(r, m)
	if err != nil {
		return nil, err
	}
	args := prepared.args
	where := prepared.where
	if input.Operation != "" && input.Operation != "Q" {
		scope, more, err := k.app.scope(r, table, input.Operation, len(args))
		if err != nil {
			return nil, err
		}
		where += " AND " + scope
		args = append(args, more...)
	}
	if input.ClientID != nil {
		if err = meta.Check(table, "sys_client_id"); err != nil {
			return nil, err
		}
		args = append(args, *input.ClientID)
		where += fmt.Sprintf(" AND sys_client_id=$%d", len(args))
	}
	for key, value := range input.Exact {
		f := m.field(key)
		if f == nil || f.Expr == "" {
			return nil, fail(422, "匹配字段未发布")
		}
		args = append(args, value)
		where += " AND " + f.Expr + fmt.Sprintf("=$%d", len(args))
	}
	if (input.Scope == "selected" || input.Scope == "page" || input.Scope == "accessible") && len(input.IDs) > 0 {
		marks := []string{}
		for _, id := range input.IDs {
			if _, err := rowID(id); err != nil {
				return nil, err
			}
			args = append(args, id)
			marks = append(marks, fmt.Sprintf("$%d", len(args)))
		}
		where += " AND id IN (" + strings.Join(marks, ",") + ")"
	}
	limit := listops.MaxScopeRows
	// Export (X) takes the whole result up to the file type's row limit, as the original did.
	if input.Limit > 0 && (input.Limit < limit || input.Operation == "X") {
		limit = input.Limit
	}
	scene := 4
	if input.Parent != nil {
		scene = 5
	}
	if input.Scene != 0 {
		scene = input.Scene
	}
	relation := meta.Quote(table)
	if input.PublishedConfig {
		relation = meta.RuntimeRelation(table)
	}
	// Freeze the identity of every hop, even when an intermediate FK is hidden
	// from the list. A later relink to an equally named target must not validate
	// the original target's frozen value.
	projection := project(m)
	var linkedKeys []string
	alias := "__xhsky_listops_paths"
	for m.field(alias) != nil {
		alias += "_"
	}
	if input.CaptureLinks {
		var paths []string
		for _, f := range m.Fields {
			parts := strings.Split(f.Original, ";")
			if len(parts) < 2 || f.Expr == "" || !bit(f.Mask, scene) {
				continue
			}
			base := m.field(strings.ToLower(parts[0]))
			if base == nil || !base.Physical {
				continue
			}
			hops := []string{meta.Quote(m.Name) + "." + meta.Quote(base.Key)}
			for length := 2; length < len(parts); length++ {
				expr, err := k.app.referenceChain(r, m, parts[:length], &args, &Field{})
				if err != nil {
					return nil, err
				}
				if expr == "" {
					return nil, fail(403, "关联字段已变化，请重新生成预览文件")
				}
				hops = append(hops, expr)
			}
			paths = append(paths, "jsonb_build_array("+strings.Join(hops, ",")+")")
			linkedKeys = append(linkedKeys, f.Key)
		}
		if len(paths) > 0 {
			projection += ",array[" + strings.Join(paths, ",") + "] as " + meta.Quote(alias)
		}
	}
	fetch := limit + 1
	sampleKey := ""
	if input.Sample != nil {
		fetch = limit
		// Count the authorized result before ORDER BY / LIMIT, while returning
		// exactly the same ordered prefix as the normal export query.
		sampleKey = "__xhsky_export_total"
		for m.field(sampleKey) != nil {
			sampleKey += "_"
		}
		projection += ",count(*) over() as " + meta.Quote(sampleKey)
		input.Sample.Total = 0
		input.Sample.Sort, input.Sample.Direction = effectiveListSort(m, input.Sort, input.Direction)
	}
	args = append(args, fetch)
	statement := "select row_to_json(t),v from (select " + projection + "," + recordVersion(m) + " as v from " +
		relation + " where " + where +
		" order by " + prepared.order + " limit $" + strconv.Itoa(len(args)) + ") t"
	rows, err := k.app.db(ctx).Query(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	records := []listops.Record{}
	data := []map[string]any{}
	for rows.Next() {
		var raw []byte
		var version string
		if err = rows.Scan(&raw, &version); err != nil {
			rows.Close()
			return nil, err
		}
		values, err := readJSON(raw)
		if err != nil {
			rows.Close()
			return nil, err
		}
		delete(values, "v")
		if input.Sample != nil {
			input.Sample.Total = int(number(values[sampleKey]))
			delete(values, sampleKey)
		}
		var sources map[string]string
		if len(linkedKeys) > 0 {
			paths, ok := values[alias].([]any)
			if !ok || len(paths) != len(linkedKeys) {
				rows.Close()
				return nil, fail(500, "读取关联字段来源失败")
			}
			delete(values, alias)
			sources = make(map[string]string, len(paths))
			for i, key := range linkedKeys {
				if values[key] != nil {
					sources[key] = listops.Digest(paths[i])
				}
			}
		}
		projectRow(m, values, scene)
		records = append(records, listops.Record{LinkSources: sources, ID: str(values["id"]), Version: version, Values: values})
		data = append(data, values)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(records) > limit {
		return nil, fail(422, fmt.Sprintf("结果超过%d条，请收窄查询", limit))
	}
	if err = k.app.decorate(r, m, data); err != nil {
		return nil, err
	}
	for _, row := range data {
		for key, value := range row {
			if strings.HasSuffix(key, "_label") && !strings.HasSuffix(key, "__label") {
				row[strings.TrimSuffix(key, "_label")+"__label"] = value
			}
		}
	}
	if input.Scope == "" || input.Scope == "result" || input.Scope == "accessible" {
		return records, nil
	}
	ids := []string{}
	byID := map[string]listops.Record{}
	for _, record := range records {
		ids = append(ids, record.ID)
		byID[record.ID] = record
	}
	resolved, err := listops.ResolveScope(listops.ScopeRequest{Scope: input.Scope, IDs: input.IDs}, ids)
	if err != nil {
		if input.ReportMissingCopySources {
			var missing []string
			for _, id := range input.IDs {
				if _, found := byID[id]; !found {
					missing = append(missing, "#"+id)
				}
			}
			if len(missing) > 0 {
				return nil, fail(422, "未能准备来源："+strings.Join(missing, "、")+"。请检查读取权限、父记录或重新选择来源。")
			}
		}
		return nil, fail(422, err.Error())
	}
	selected := []listops.Record{}
	for _, id := range resolved.IDs {
		selected = append(selected, byID[id])
	}
	return selected, nil
}
func encodeJSON(v any) []byte {
	if v == nil {
		return []byte("{}")
	}
	b, _ := json.Marshal(v)
	return b
}
func (k listopsKernel) Match(ctx context.Context, table string, values map[string]any, keys [][]string) (*listops.Record, error) {
	matches := map[string]listops.Record{}
	for _, key := range keys {
		exact := map[string]any{}
		for _, field := range key {
			v, ok := values[field]
			if !ok || v == nil || v == "" {
				exact = nil
				break
			}
			exact[field] = v
		}
		if exact == nil {
			continue
		}
		records, err := k.Query(ctx, table, listops.Query{Scope: "result", Exact: exact})
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			matches[record.ID] = record
		}
	}
	if len(matches) > 1 {
		return nil, fail(422, "唯一键匹配了不同记录，请修正输入")
	}
	for _, record := range matches {
		return &record, nil
	}
	return nil, nil
}
func (k listopsKernel) Resolve(ctx context.Context, table, key string, value any) (any, error) {
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	if value == nil || value == "" {
		return value, nil
	}
	r := k.req(ctx, table, "Q", nil)
	m, err := k.app.load(r, "Q")
	if err != nil {
		return nil, err
	}
	f := m.field(key)
	if f == nil {
		return nil, fail(422, "字段未发布")
	}
	if f.OptionGroup > 0 {
		var values []string
		rows,
			err := k.app.db(ctx).Query(ctx,
			"select value from xhsky_meta_runtime.sys_limitvalue where sys_limitvalue_group_id=$1 and isactive='Y' and (value=$2 or description=$2)",
			f.OptionGroup,
			str(value))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var item string
			if err = rows.Scan(&item); err != nil {
				rows.Close()
				return nil, err
			}
			values = append(values, item)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if len(values) != 1 {
			return nil, fail(422, f.Label+"选项无效或有歧义")
		}
		return values[0], nil
	}
	if f.Type == "date" {
		if serial, err := strconv.Atoi(str(value)); err == nil && serial > 0 && serial < 2958466 {
			return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, serial).Format("2006-01-02"), nil
		}
	}
	if f.Reference == 0 {
		return value, nil
	}
	if _, err := strconv.ParseInt(str(value), 10, 64); err == nil {
		return value, nil
	}
	target := meta.TableName(f.targetID())
	if target == "" {
		var id int64
		var count int
		err = k.app.db(ctx).QueryRow(ctx,
			"select count(*),coalesce(min(id),0) from xhsky_meta_runtime.xhsky_lookup where table_id=$1 and label=$2",
			f.Reference,
			str(value)).Scan(&count,
			&id)
		if err != nil {
			return nil, err
		}
		if count != 1 {
			return nil, fail(422, f.Label+"引用不存在或有歧义")
		}
		return id, nil
	}
	// Resolve the AK through the common target projection. The complete candidate
	// row is validated together (including dynamic dependencies) by Validate/Write.
	var source *Field
	if f.configurationOrg {
		source = f // Use the same assignment range for imported organization names.
	}
	refs, err := k.app.publishedReferences(r, target, "", str(value), 2, source, nil, nil)
	if err != nil {
		return nil, err
	}
	if len(refs) != 1 {
		return nil, fail(422, f.Label+"引用不存在、不唯一或不在允许范围内")
	}
	return str(refs[0].ID), nil
}
func (k listopsKernel) Validate(ctx context.Context, tx pgx.Tx, table string, mutation listops.Mutation) error {
	ctx = k.WithTx(ctx, tx)
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	action := "A"
	var id int64
	if mutation.ID != "" {
		action = "M"
		id, _ = strconv.ParseInt(mutation.ID, 10, 64)
	}
	r := k.req(ctx, table, action, mutation.Parent)
	m, err := k.app.load(r, action)
	if err != nil {
		return err
	}
	parent, pid, err := k.app.parentUsing(r, m, tx)
	if err != nil {
		return err
	}
	input, _, err := k.app.prepareReferenceSets(r, tx, m, id, mutation.Values)
	if err != nil {
		return err
	}
	values, err := k.app.checkMutation(r, tx, m, id, input, parent, pid, mutationOptions{Version: mutation.Version, PreserveEmpty: true})
	if err != nil {
		return err
	}
	storage := table
	if m.RealTable != "" {
		storage = m.RealTable
	}
	var locked, message *string
	if err = tx.QueryRow(ctx, "select field,message from xhsky_state.preview($1,$2,$3)", storage, id, values).Scan(&locked, &message); err != nil {
		return err
	}
	if locked != nil {
		return &formrules.Violation{Form: table, Field: *locked, Message: *message, RowID: id}
	}
	return formrules.Preview(ctx, tx, table, id, values)
}
func (k listopsKernel) Write(ctx context.Context, tx pgx.Tx, table string, mutation listops.Mutation) (string, error) {
	return k.writeCopy(k.WithTx(ctx, tx), tx, table, mutation, 0)
}
func (k listopsKernel) writeCopy(ctx context.Context, tx pgx.Tx, table string, mutation listops.Mutation, depth int) (string, error) {
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	if depth > 8 {
		return "", fail(422, "复制联动超过8层，请检查关联定义")
	}
	action := "A"
	var id int64
	if mutation.ID != "" {
		action = "M"
		id, _ = strconv.ParseInt(mutation.ID, 10, 64)
	}
	r := k.req(ctx, table, action, mutation.Parent)
	m, err := k.app.load(r, action)
	if err != nil {
		return "", err
	}
	parent, pid, err := k.app.parentUsing(r, m, tx)
	if err != nil {
		return "", err
	}
	if mutation.CopyFrom != "" {
		if err = k.app.allow(r, table, "Q"); err != nil {
			return "", err
		}
		sourceID, err := rowID(mutation.CopyFrom)
		if err != nil {
			return "", err
		}
		if err = k.app.authorizeRecord(r, table, "Q", sourceID); err != nil {
			return "", err
		}
		var sourceVersion string
		err = tx.QueryRow(ctx, "select "+recordVersion(m)+" from "+meta.Quote(table)+" where id=$1 for share", mutation.CopyFrom).Scan(&sourceVersion)
		if err == pgx.ErrNoRows {
			return "", fail(404, "复制来源不存在或无权访问")
		}
		if err != nil {
			return "", err
		}
		if mutation.Version != "" && mutation.Version != sourceVersion {
			return "", fail(409, "复制来源已变化，请重新复制")
		}
	}
	id,
		err = k.app.saveWithinTx(r,
		tx,
		m,
		id,
		mutation.Values,
		parent,
		pid,
		mutationOptions{Version: mutation.Version,
			PreserveEmpty: true,
			DeferParent:   mutation.CopyFrom != ""})
	if err != nil {
		return "", err
	}
	if mutation.CopyFrom != "" {
		if err = k.app.mutationEvent(r, tx, "BeforeCopyChildren", table, id); err != nil {
			return "", err
		}
		if mutation.IncludeDetails {
			err = k.copyChildren(ctx, table, mutation.CopyFrom, depth, true, func(tab Tab, cm *Model, child map[string]any) error {
				values := map[string]any{}
				reset := copyResetFields(cm)
				for _, f := range cm.Fields {
					if f.Key == tab.ForeignKey {
						continue // The verified parent context supplies the fixed foreign key.
					}
					if f.Physical && bit(f.Mask, 1) && f.Obtain != "pk" && f.Obtain != "operate" &&
						f.Obtain != "sysdate" && f.Obtain != "trigger" && f.Obtain != "sheetNo" && !reset[f.Key] {
						if value, readable := child[f.Key]; readable {
							values[f.Key] = value
						}
					}
				}
				_, err := k.writeCopy(ctx, tx, tab.Table, listops.Mutation{
					Values: values, CopyFrom: str(child["id"]), IncludeDetails: true,
					Parent: &listops.Parent{Table: table, ID: strconv.FormatInt(id, 10)},
				}, depth+1)
				return err
			})
			if err != nil {
				return "", err
			}
		}
		if parent != nil {
			if err = k.app.mutationEvent(r, tx, "ParentAM", mutation.Parent.Table, pid); err != nil {
				return "", err
			}
		}
	}
	return strconv.FormatInt(id, 10), nil
}

// The preview, preflight and writer use the same relationship selection.
type copyTab struct {
	tab    Tab
	detail listops.Detail
}

func (k listopsKernel) detailTabs(ctx context.Context, table, id string, depth int, check bool) ([]copyTab, error) {
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	sourceID, err := rowID(id)
	if err != nil {
		return nil, err
	}
	r := k.req(ctx, table, "Q", nil)
	if err = k.app.authorizeRecord(r, table, "Q", sourceID); err != nil {
		return nil, err
	}
	m, err := k.app.load(r, "Q")
	if err != nil {
		return nil, err
	}
	counts, err := k.app.countTabs(r, m, sourceID)
	if err != nil {
		return nil, err
	}
	// Match the tabs shown on this source and the first relationship used by parentUsing.
	shown := map[string]bool{}
	for _, table := range counts.Tabs {
		shown[table] = true
	}
	details := []copyTab{}
	firstFK := map[string]string{}
	for _, tab := range m.Tabs {
		if fk, seen := firstFK[tab.Table]; seen {
			tab.ForeignKey = fk
		} else {
			firstFK[tab.Table] = tab.ForeignKey
		}
		if !shown[tab.Table] || (!tab.IsBundledWhenCopy && (depth > 0 || tab.Assoc == "1")) {
			continue
		}
		delete(shown, tab.Table)
		count, readable := counts.Counts[tab.Table]
		d := listops.Detail{Table: tab.Table, Label: tab.Label, Bundled: tab.IsBundledWhenCopy, Count: int(count), Readable: readable}
		decision, err := k.app.decision(r, tab.Table, "A", nil)
		if err != nil {
			return nil, err
		}
		d.Creatable = decision.Allowed && catalogOperation(tab.Table, "A") == nil
		switch {
		case !readable:
			d.Reason = "没有查看权限，不复制"
		case !d.Creatable:
			if check && d.Count > 0 {
				return nil, fail(403, fmt.Sprintf("没有明细「%s」的新增权限，不能同时复制明细", d.Label))
			}
			d.Reason = "没有新增权限"
		}
		details = append(details, copyTab{tab, d})
	}
	return details, nil
}

func (k listopsKernel) Details(ctx context.Context, table, id string, requireCreate bool) ([]listops.Detail, error) {
	if requireCreate {
		return nil, k.preflightChildren(ctx, table, id, 0)
	}
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	tabs, err := k.detailTabs(ctx, table, id, 0, false)
	if err != nil {
		return nil, err
	}
	details := make([]listops.Detail, 0, len(tabs))
	for _, selected := range tabs {
		detail := selected.detail
		if detail.Readable && detail.Creatable && detail.Count > 0 {
			err := k.visitCopyTab(ctx, table, id, selected.tab, false, true, func(tab Tab, _ *Model, child map[string]any) error {
				return k.preflightChildren(ctx, tab.Table, str(child["id"]), 1)
			})
			if err != nil {
				if reason, ok := err.(interface{ StatusCode() int }); !ok || reason.StatusCode() >= 500 {
					return nil, err
				}
				detail.CopyBlocked = listops.PublicError(err)
			}
		}
		details = append(details, detail)
	}
	return details, nil
}

func (k listopsKernel) preflightChildren(ctx context.Context, table, id string, depth int) error {
	return k.copyChildren(ctx, table, id, depth, false, func(tab Tab, _ *Model, child map[string]any) error {
		return k.preflightChildren(ctx, tab.Table, str(child["id"]), depth+1)
	})
}

func (k listopsKernel) copyChildren(ctx context.Context, table, id string, depth int, lock bool, visit func(Tab, *Model, map[string]any) error) error {
	if depth > 8 {
		return fail(422, "复制联动超过8层，请检查关联定义")
	}
	if meta.IsConfiguration(table) {
		ctx = meta.WithDraftData(ctx)
	}
	tabs, err := k.detailTabs(ctx, table, id, depth, true)
	if err != nil {
		return err
	}
	for _, selected := range tabs {
		if !selected.detail.Readable || selected.detail.Count == 0 {
			continue
		}
		if err := k.visitCopyTab(ctx, table, id, selected.tab, lock, false, visit); err != nil {
			return err
		}
	}
	return nil
}

func (k listopsKernel) visitCopyTab(ctx context.Context, table, id string, tab Tab, lock, descendantsOnly bool,
	visit func(Tab, *Model, map[string]any) error) error {
	r := k.req(ctx, tab.Table, "Q", &listops.Parent{Table: table, ID: id})
	cm, err := k.app.load(r, "Q")
	if err != nil {
		return err
	}
	if descendantsOnly {
		bundled := false
		for _, child := range cm.Tabs {
			if child.IsBundledWhenCopy {
				bundled = true
				break
			}
		}
		if !bundled {
			return nil
		}
	}
	if fk := cm.field(tab.ForeignKey); fk == nil || !fk.Physical {
		return fail(422, "复制联动外键未发布")
	}
	for i := range cm.Fields {
		if !k.visibleField(r, cm, cm.Fields[i]) {
			cm.Fields[i].Expr = ""
		}
	}
	query, err := k.app.prepareListQuery(r, cm)
	if err != nil {
		return err
	}
	// The model projection binds the parameters of secured linked fields.
	// Preflight returns only IDs to the traversal.
	sql := "select " + project(cm) + " from " + meta.Quote(tab.Table) + " where " + query.where + " order by id limit " + strconv.Itoa(listops.MaxScopeRows+1)
	if lock {
		sql += " for update"
	} else {
		sql = "select id from (" + sql + ") child"
	}
	rows, err := k.app.db(ctx).Query(ctx, "select row_to_json(t) from ("+sql+") t", query.args...)
	if err != nil {
		return err
	}
	children, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (map[string]any, error) {
		var raw []byte
		if err := row.Scan(&raw); err != nil {
			return nil, err
		}
		return readJSON(raw)
	})
	if err != nil {
		return err
	}
	if len(children) > listops.MaxScopeRows {
		return fail(422, "复制联动子行超过上限")
	}
	for _, child := range children {
		if lock {
			projectRow(cm, child, 5)
		}
		if err := visit(tab, cm, child); err != nil {
			return err
		}
	}
	return nil
}

func (k listopsKernel) visibleField(r *http.Request, m *Model, f Field) bool {
	reference := f.Reference
	if !f.Physical && strings.Contains(f.Original, ";") {
		base := m.field(strings.ToLower(strings.Split(f.Original, ";")[0]))
		if base != nil {
			reference = base.Reference
		}
	}
	if table := meta.TableName(referenceTargetID(reference)); table != "" {
		return k.app.allow(r, table, "Q") == nil
	}
	return true
}

// PreviewReferenceLabels reprojects exact frozen IDs under the current reader.
func (k listopsKernel) PreviewReferenceLabels(ctx context.Context, table string, published bool, target int64, ids []int64) (map[int64]string, error) {
	if meta.IsConfiguration(table) && !published {
		ctx = meta.WithDraftData(ctx)
	}
	r := k.req(ctx, table, "Q", nil)
	var refs []Ref
	var err error
	if name := meta.TableName(referenceTargetID(target)); name != "" {
		refs, err = k.app.publishedReferences(r, name, "", "", len(ids), nil, nil, ids)
	} else {
		refs, err = k.app.refData(r, target, "", len(ids), ids)
	}
	if err != nil {
		return nil, err
	}
	labels := make(map[int64]string, len(refs))
	for _, ref := range refs {
		labels[ref.ID] = ref.Label
	}
	return labels, nil
}

// ProjectReferenceRules validates the rule expression for a historical assignment;
// current row scope and the field's fixed conditions are reapplied on execution.
func (k listopsKernel) ProjectReferenceRules(ctx context.Context, table string, published bool, key string, rules []any) ([]any, error) {
	if meta.IsConfiguration(table) && !published {
		ctx = meta.WithDraftData(ctx)
	}
	r := k.req(ctx, table, "Q", nil)
	m, err := k.app.load(r, "Q")
	if err != nil {
		return nil, err
	}
	f := m.field(key)
	if f == nil || !f.Multiple || len(rules) == 0 || len(rules) > 64 {
		return nil, fail(422, "多选规则无法恢复")
	}
	field := *f
	field.Expr = "id"

	target := meta.TableName(referenceTargetID(field.Reference))
	targetSchema, err := k.Describe(ctx, target, "Q")
	if err != nil {
		return nil, err
	}
	projected := make([]any, 0, len(rules))
	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok {
			return nil, fail(422, "多选规则无效")
		}
		next := map[string]any{"exclude": false}
		for key, v := range rule {
			if key != "label" && key != "count" {
				next[key] = v
			}
		}
		projected = append(projected, next)
		if ids, explicit := rule["ids"].([]any); explicit {
			next["ids"] = ids
			if err := k.checkRuleIDs(ctx, table, published, field.Reference, ids); err != nil {
				return nil, err
			}
			continue
		}
		filter, ok := rule["filter"].(map[string]any)
		if !ok {
			return nil, fail(422, "多选筛选条件无效")
		}
		clean := make(map[string]any, len(filter))
		for name, value := range filter {
			input := targetSchema.Field(name)
			if input == nil || !input.Read {
				return nil, fail(403, "多选条件字段不可读")
			}
			clean[name], err = k.projectRuleFilter(ctx, table, published, *input, value)
			if err != nil {
				return nil, err
			}
		}
		next["filter"] = clean
	}
	// Compile precisely the conditions that resume will submit.
	if _, _, err = k.app.referenceRules(r, field, projected, 0, nil); err != nil {
		return nil, err
	}
	return projected, nil
}

func (k listopsKernel) projectRuleFilter(ctx context.Context, table string, published bool, field listops.FieldSpec, value any) (any, error) {
	obj, isObject := value.(map[string]any)
	if text, quick, typed := typedInput(obj); typed {
		_, ids := obj["ids"]
		_, excluded := obj["excluded_ids"]
		if ids || excluded {
			return nil, fail(422, "多选筛选混用了文本输入与 ID，无法恢复")
		}
		if field.Reference != 0 {
			return nil, fail(422, "多选条件中的引用无法安全恢复")
		}
		if quick {
			return map[string]any{"quick": text}, nil
		}
		return map[string]any{"input": text}, nil
	}
	if field.Reference == 0 || value == nil {
		return value, nil
	}
	if !isObject {
		return value, k.checkRuleIDs(ctx, table, published, field.Reference, []any{value})
	}
	included, ok := obj["ids"].([]any)
	if !ok {
		return nil, fail(422, "多选条件中的引用无法安全恢复")
	}
	clean := map[string]any{"ids": included, "exclude": obj["exclude"] == true}
	ids := append([]any{}, included...)
	if raw, has := obj["excluded_ids"]; has {
		excluded, ok := raw.([]any)
		if !ok {
			return nil, fail(422, "多选条件中的排除引用无效")
		}
		clean["excluded_ids"] = excluded
		ids = append(ids, excluded...)
	}
	return clean, k.checkRuleIDs(ctx, table, published, field.Reference, ids)
}

// Returning IDs, including exclusions, requires current read access to each target.
func (k listopsKernel) checkRuleIDs(ctx context.Context, table string, published bool, reference int64, ids []any) error {
	for start := 0; start < len(ids); start += 100 {
		batch := ids[start:min(start+100, len(ids))]
		parsed := make([]int64, 0, len(batch))
		for _, v := range batch {
			n, err := rowID(str(v))
			if err != nil {
				return err
			}
			parsed = append(parsed, n)
		}
		labels, err := k.PreviewReferenceLabels(ctx, table, published, reference, parsed)
		if err != nil {
			return err
		}
		for _, n := range parsed {
			if _, ok := labels[n]; !ok {
				return fail(403, "多选目标不可读")
			}
		}
	}

	return nil
}

// copyResetFields are the state columns a copy starts from their defaults: the
// columns bound to the G3 workflow roles status and au_state, the G3 state
// model field, and fields whose SYS_COLUMN.PROPS declare copy_reset. A form
// without these declarations resets nothing by column name.
func copyResetFields(m *Model) map[string]bool {
	reset := map[string]bool{}
	for _, role := range []string{"status", "au_state"} {
		if key := m.WorkflowRoles[role]; key != "" {
			reset[key] = true
		}
	}
	if m.StateField != "" {
		reset[m.StateField] = true
	}
	for _, f := range m.Fields {
		if f.copyReset {
			reset[f.Key] = true
		}
	}
	return reset
}
