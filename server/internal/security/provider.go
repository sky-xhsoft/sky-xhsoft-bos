package security

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"xh-sky/server/internal/meta"
	"xh-sky/server/migrations"
)

type Service struct {
	DB DB
	// RelatedRead supplies a domain-owned task relationship, never a table grant.
	// It is used only for an exact object with no directory grant. Explicit matrix
	// configuration (including zero) wins; field, logical and tenant checks remain.
	RelatedRead func(context.Context, DB, Subject, Resource) (bool, error)
	// RelatedRows supplies only domain-verified IDs for a bounded batch query.
	RelatedRows func(context.Context, DB, Subject, string) ([]int64, error)
}

func (p Service) ResolveDirectory(ctx context.Context, table string) (int64, error) {
	if snap := readSnapshot(ctx); snap != nil {
		return snap.resolveDirectory(table)
	}
	registry, err := meta.TransactionRegistry(ctx, p.DB)
	if err != nil {
		return 0, err
	}
	seen := map[string]bool{}
	for table != "" {
		if seen[table] {
			return 0, Invalid("表安全目录继承存在循环")
		}
		seen[table] = true
		var dir, parent int64
		e := p.DB.QueryRow(ctx, `select coalesce(sys_directory_id,0),coalesce(parent_table_id,0) from xhsky_meta_runtime.sys_table where lower(name)=$1`, table).
			Scan(&dir, &parent)
		if e != nil {
			return 0, Invalid("表安全目录定义不存在")
		}
		if dir > 0 {
			return dir, nil
		}
		table = registry.TableName(parent)
	}
	return 0, Invalid("表未设置安全目录或父表")
}
func (p Service) authorizeOwn(ctx context.Context, subject Subject, resource Resource, op Operation) (Decision, error) {
	d := Decision{RowScope: &Scope{Kind: "false"}, Fields: map[string]FieldCapability{}}
	s, e := LoadSubject(ctx, p.DB, subject.UserID)
	if e != nil {
		return d, e
	}
	if !s.registry.HasTable(resource.Table) {
		return d, Missing("未发布的逻辑表")
	}
	required, letters, e := Required(op)
	if e != nil {
		return d, e
	}
	d.RequiredPermission = required
	var mask, logical string
	if snap := readSnapshot(ctx); snap != nil {
		facts, ok := snap.tables[resource.Table]
		if !ok || !facts.active {
			e = pgx.ErrNoRows
		} else {
			mask, logical = facts.mask, facts.filter
		}
	} else {
		e = p.DB.QueryRow(ctx, `select t.mask,coalesce(t.filter,'') from xhsky_meta_runtime.sys_table t
 join xhsky_meta_runtime.sys_tablecategory c on c.id=t.sys_tablecategory_id join xhsky_meta_runtime.sys_subsystem s on s.id=c.sys_subsystem_id
 where lower(t.name)=$1 and t.isactive='Y' and c.isactive='Y' and s.isactive='Y'`, resource.Table).Scan(&mask, &logical)
	}
	if e == pgx.ErrNoRows {
		return d, Missing("表未启用或上级已停用")
	}
	if e != nil {
		return d, e
	}
	if !strings.ContainsAny(mask, letters) {
		d.Reason = "表读写规则不允许此操作"
		return d, nil
	}
	dir, e := p.ResolveDirectory(ctx, resource.Table)
	if e != nil {
		return d, e
	}
	d.DirectoryID = dir
	var master int64
	if snap := readSnapshot(ctx); snap != nil {
		var ok bool
		master, ok = snap.directories[dir]
		if !ok {
			e = pgx.ErrNoRows
		}
	} else {
		e = p.DB.QueryRow(ctx, "select coalesce(sys_table_id,0) from xhsky_meta_runtime.sys_directory where id=$1 and isactive='Y'", dir).Scan(&master)
	}
	if e == pgx.ErrNoRows {
		return d, Invalid("安全目录不存在或已停用")
	}
	if e != nil {
		return d, e
	}
	d.ScopeTable = s.registry.TableName(master)
	if d.ScopeTable == "" {
		d.ScopeTable = resource.Table
	}
	grants, e := p.directoryGrants(ctx, s, dir, resource.Table, required, op)
	if e != nil {
		return d, e
	}
	version, e := Version(ctx, p.DB)
	if e != nil {
		return d, e
	}
	d.PolicyVersion = version.Policy
	exactRelated := resource.ObjectID != nil && p.RelatedRead != nil
	batchRelated := resource.ObjectID == nil && p.RelatedRows != nil
	if len(grants) == 0 && op == Query && (exactRelated || batchRelated) {
		var configured bool
		e = p.DB.QueryRow(ctx, `select exists(select 1 from public.xhsky_group_user gu
 join public.xhsky_group g on g.id=gu.group_id join public.b_groupperm gp on gp.group_id=g.id
 where gu.user_id=$1 and gp.sys_directory_id=$2 and g.isactive and coalesce(g.sys_client_id,0)=$3)`,
			s.UserID, dir, s.ClientID).Scan(&configured)
		if e != nil {
			return d, e
		}
		if !configured {
			var values []any
			if batchRelated {
				ids, err := p.RelatedRows(ctx, p.DB, s, resource.Table)
				if err != nil {
					return d, err
				}
				for _, id := range ids {
					values = append(values, id)
				}
			} else {
				allowed, err := p.RelatedRead(ctx, p.DB, s, resource)
				if err != nil {
					return d, err
				}
				if allowed {
					values = []any{*resource.ObjectID}
				}
			}
			for chunk := range slices.Chunk(values, maxScopeValues) {
				grants = append(grants, Scope{Kind: "predicate", Field: "id", Op: "in", Values: chunk})
				d.ScopeTable = resource.Table
			}
		}
	}
	if len(grants) == 0 {
		d.Reason = "没有此表的操作权限"
		return d, nil
	}
	d.RowScope = &Scope{Kind: "or", Terms: grants}
	d.LogicalScope, e = ParseTableScope(resource.Table, logical)
	if e != nil {
		return d, e
	}
	d.Fields, e = p.Fields(ctx, s, resource.Table)
	if e != nil {
		return d, e
	}
	d.Allowed = true
	return d, nil
}
func legacyLetter(op Operation) string {
	switch op {
	case Query:
		return "Q"
	case Create:
		return "A"
	case Modify, Void:
		return "M"
	case Delete:
		return "D"
	}
	return "!" // Legacy WRITE must never imply submit, unsubmit, export or void.
}
func (p Service) ownFields(ctx context.Context, s Subject, table string) (map[string]FieldCapability, error) {
	if snap := readSnapshot(ctx); snap != nil && snap.subject.UserID == s.UserID {
		fields := map[string]FieldCapability{}
		for _, raw := range snap.fields[table] {
			key, cap, err := fieldCapability(s, table, raw.name, raw.mask, raw.props, raw.obtain, raw.mod)
			if err != nil {
				return nil, err
			}
			fields[key] = cap
		}
		return fields, nil
	}
	// Only SGRADE is interpreted from live props. A missing live policy fails closed
	// (user grades are capped at 999), including deletion of a still-published field.
	rows, e := p.DB.Query(ctx, `select c.dbname,coalesce(c.mask,''),case when live.id is null then '{"sgrade":1000}' else coalesce(live.props,'') end,
 coalesce(c.obtainmanner,'byPage'),
 coalesce(c.modifiable,'N') from xhsky_meta_runtime.sys_column c left join public.sys_column live on live.id=c.id
 join xhsky_meta_runtime.sys_table t on t.id=c.sys_table_id
 where lower(t.name)=$1 and c.isactive='Y'`, table)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	result := map[string]FieldCapability{}
	for rows.Next() {
		var name, mask, props, obtain, mod string
		if e = rows.Scan(&name, &mask, &props, &obtain, &mod); e != nil {
			return nil, e
		}
		key, cap, err := fieldCapability(s, table, name, mask, props, obtain, mod)
		if err != nil {
			return nil, err
		}
		result[key] = cap
	}
	return result, rows.Err()
}

func fieldCapability(s Subject, table, name, mask, props, obtain, mod string) (string, FieldCapability, error) {
	var prop struct {
		Grade int `json:"sgrade"`
	}
	if props != "" && json.Unmarshal([]byte(props), &prop) != nil {
		return "", FieldCapability{}, Invalid("字段属性 JSON 无效")
	}
	key := strings.ToLower(name)
	rule := FieldRule{Key: key, Mask: mask, Grade: prop.Grade, Obtain: obtain, Published: true, Modifiable: mod == "Y"}
	configOrg := key == "sys_org_id" && meta.IsOrganizationConfiguration(s.registry.Storage(table))
	if configOrg {
		rule.Mask, rule.Obtain, rule.Modifiable = meta.OrganizationInput(mask, obtain, rule.Modifiable)
	}
	rule.Credential = migrations.SensitiveColumn(key)
	rule.ServerOwned = key == "id" || key == "sys_client_id" || (key == "sys_org_id" && table != "sys_users" && !configOrg) || key == "ownerid" ||
		key == "modifierid" || key == "creationdate" || key == "modifieddate"
	cap := FieldAccess(s, rule, 6)
	// A field can be published for creation only; grade filtering must not discard it.
	for _, scene := range []int{0, 2, 4, 5, 7, 8, 9} {
		cap.Visible = cap.Visible || FieldAccess(s, rule, scene).Visible
	}
	return key, cap, nil
}
