package security

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
	"xh-sky/server/internal/meta"
)

// Where never treats a missing/denied decision as an unrestricted query.
func (p Service) Where(ctx context.Context, s Subject, table string, d Decision, offset int) (string, []any, error) {
	return p.where(ctx, s, table, d, offset, false, false)
}

// WhereAfterUserAssignment retains directory and tenant restrictions on the written user.
// A global operator may assign any eligible organization in their own tenant.
func (p Service) WhereAfterUserAssignment(ctx context.Context, s Subject, d Decision, offset int) (string, []any, error) {
	return p.where(ctx, s, "sys_users", d, offset, true, false)
}

func (p Service) WhereForConfigurationPicker(ctx context.Context, s Subject, d Decision, offset int) (string, []any, error) {
	return p.where(ctx, s, "sys_org", d, offset, false, true)
}

// OrganizationScope is the non-global membership term shared by row boundaries
// (organization foreign key) and the SYS_USERS assignment picker (organization PK).
func OrganizationScope(field string) Scope {
	return Scope{Kind: "predicate", Field: field, Op: "in", Context: "orgAndDescendants"}
}

// Both the requested row and each inherited directory ancestor use these terms.
func (s Subject) configurationScope(field string, read bool) Scope {
	scope := OrganizationScope(field)
	scope.ancestors = read || s.securityAdmin
	return scope
}

// ConfigurationAssignmentScope is shared by the picker and locked write check.
func (s Subject) ConfigurationAssignmentScope() Scope {
	return Scope{Kind: "and", Terms: []Scope{
		{Kind: "predicate", Field: "sys_client_id", Op: "eq", Context: "clientId"},
		s.configurationScope("id", false),
	}}
}

func rowBoundaries(table string, s Subject, read bool) []Scope {
	org := OrganizationScope("sys_org_id")
	registry := s.registry
	if registry == nil {
		registry = meta.Current()
	}
	if meta.IsOrganizationConfiguration(registry.Storage(table)) {
		org = s.configurationScope("sys_org_id", read)
	}
	return []Scope{
		{Kind: "predicate", Field: "sys_client_id", Op: "eq", Context: "clientId"},
		org,
	}
}

func includingGlobal(member Scope) Scope {
	return Scope{Kind: "or", Terms: []Scope{
		{Kind: "predicate", Field: member.Field, Op: "isNull"},
		{Kind: "predicate", Field: member.Field, Op: "eq", Values: []any{0}},
		member,
	}}
}

// Workflow history is private even when the underlying document is shared.
// Legacy slots without an attributable tenant must not become public opinions.
func readBoundary(table string, s Subject, member Scope) Scope {
	if member.Field == "sys_client_id" && (table == "au_pi_user" || table == "au_comments") {
		if s.ClientID <= 0 {
			return Scope{Kind: "false"}
		}
		return member
	}
	return includingGlobal(member)
}

// Writing a global configuration requires permission.manage even when the row
// has a tenant. Ancestor administration also requires the row's own tenant.
func writeBoundary(registry *meta.Registry, table string, s Subject, member Scope, read bool) Scope {
	if read || member.Field != "sys_org_id" || !meta.IsOrganizationConfiguration(registry.Storage(table)) {
		return readBoundary(table, s, member)
	}
	if !s.securityAdmin {
		if s.OrgID == 0 {
			return Scope{Kind: "false"}
		}
		return OrganizationScope(member.Field)
	}
	if !registry.HasColumn(table, "sys_client_id") {
		return includingGlobal(member)
	}
	scope := includingGlobal(OrganizationScope(member.Field))
	scope.Terms = append(scope.Terms, Scope{Kind: "and", Terms: []Scope{
		{Kind: "predicate", Field: "sys_client_id", Op: "eq", Context: "clientId"}, member,
	}})
	return scope
}

func (p Service) where(ctx context.Context, s Subject, table string, d Decision, offset int, userAssignment, configPicker bool) (string, []any, error) {
	if !d.Allowed || d.RowScope == nil {
		return "FALSE", nil, nil
	}
	registry, e := meta.TransactionRegistry(ctx, p.DB)
	if e != nil {
		return "", nil, e
	}
	if !registry.HasTable(table) {
		return "", nil, Missing("未发布的逻辑表")
	}
	s.registry = registry
	s.bindOrganizations(ctx, p.DB)
	s.relationBoundary = func(target, alias string, offset int) (string, []any, error) {
		own, args, err := p.directoryBoundary(ctx, registry, target, alias, s, d.RequiredPermission, offset)
		real := registry.RealTable(target)
		if err != nil || real == "" {
			return own, args, err
		}
		const base = "b_access_real"
		other, more, err := p.directoryBoundary(ctx, registry, real, base, s, d.RequiredPermission, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		return "(" + own + ") AND EXISTS (SELECT 1 FROM " + meta.RuntimeRelation(real) + " " + base + " WHERE " + base + ".id=" + meta.Quote(alias) + ".id AND (" + other + "))", append(args, more...), nil
	}
	compile := func(scope Scope, table, alias string, s Subject, offset int) (string, []any, error) {
		return CompileScopeWithFields(scope, table, alias, s, offset, registry.HasColumn)
	}
	root := d.ScopeTable
	if root == "" {
		root = table
	}
	// These two published logical views have the same ID space and physical directory store.
	same := root == table
	sibling := root == "sys_directory" && table == "sys_syscommand" || root == "sys_param" && table == "sys_v_param"
	sibling = sibling || registry.Storage(root) == registry.Storage(table)
	alias := table
	if !same {
		alias = directoryAlias("b_scope", table)
	}
	sql, args, e := compile(*d.RowScope, root, alias, s, offset)
	if e != nil {
		return "", nil, e
	}
	// The directory master is also a witness when a relation rule is applied
	// to a sibling logical view. Its own isolation and filter still apply.
	if !same && (!sibling || d.RowScope.hasAccessRelation()) {
		boundary, values, err := s.relationBoundary(root, alias, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		args = append(args, values...)
		sql = "(" + sql + ") AND (" + boundary + ")"
	}
	if !same && sibling {
		sql = "EXISTS(select 1 from " + meta.DataRelation(ctx, root) + " " + alias + " where " + alias + ".id=" + meta.Quote(table) + ".id AND " + sql + ")"
	} else if !same {
		path, err := p.DirectoryPath(ctx, s.ClientID, root, table)
		if err != nil {
			return "", nil, err
		}
		previous := alias
		from := meta.DataRelation(ctx, root) + " " + alias
		for i, edge := range path {
			if i == len(path)-1 {
				sql = "EXISTS(select 1 from " + from + " where " + meta.Quote(previous) + ".id=" +
					meta.Quote(table) + "." + meta.Quote(edge.Key) + " AND " + sql + ")"
				break
			}
			next := directoryAlias(fmt.Sprintf("b_scope_%d", i), table)
			boundary, values, err := p.directoryBoundary(ctx, registry, edge.Table, next, s, d.RequiredPermission, offset+len(args))
			if err != nil {
				return "", nil, err
			}
			args = append(args, values...)
			sql += " AND (" + boundary + ")"
			from += " join " + meta.DataRelation(ctx, edge.Table) + " " + meta.Quote(next) + " on " + meta.Quote(next) + "." +
				meta.Quote(edge.Key) + "=" + meta.Quote(previous) + ".id"
			previous = next
		}

	}
	logical, more, e := compile(d.LogicalScope, table, table, s, offset+len(args))
	if e != nil {
		return "", nil, e
	}
	args = append(args, more...)
	parts := []string{sql, logical}
	if d.Real != nil {
		real := registry.RealTable(table)
		part, values, err := p.Where(ctx, s, real, *d.Real, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, "EXISTS(select 1 from "+meta.DataRelation(ctx, real)+" where "+meta.Quote(real)+".id="+
			meta.Quote(table)+".id AND ("+part+"))")
		args = append(args, values...)
	}
	// A zero context means the framework's global tenant, not an administrator bypass.
	read := d.RequiredPermission == Read || d.RequiredPermission == Export
	for _, member := range rowBoundaries(table, s, read) {
		if !registry.HasColumn(table, member.Field) {
			continue
		}
		predicate := writeBoundary(registry, table, s, member, read)
		if member.Field == "sys_org_id" {
			readOrg := table == "sys_org" && d.RequiredPermission == Read
			if s.OrgID == 0 && (readOrg || userAssignment) {
				continue
			}
			// An organization may have been created from a different organization.
			if readOrg {
				idScope := OrganizationScope("id")
				if configPicker {
					idScope = s.configurationScope("id", false)
				}
				predicate.Terms = append(predicate.Terms, idScope)
			}
		}
		part, values, e := compile(predicate, table, table, s, offset+len(args))
		if e != nil {
			return "", nil, e
		}
		parts = append(parts, part)
		args = append(args, values...)
	}
	return "(" + strings.Join(parts, ") AND (") + ")", args, nil
}

// Keep a correlated outer table name visible even for user-named forms.
func directoryAlias(name, outer string) string {
	if name == outer {
		return name + "_inner"
	}
	return name
}

func (p Service) directoryBoundary(ctx context.Context, registry *meta.Registry, table, alias string, s Subject, perm Permission,
	offset int) (string, []any, error) {
	var raw string
	if snap := readSnapshot(ctx); snap != nil {
		facts, ok := snap.tables[table]
		if !ok || !facts.tableActive {
			return "", nil, pgx.ErrNoRows
		}
		raw = facts.filter
	} else {
		if err := p.DB.QueryRow(ctx, "select coalesce(filter,'') from xhsky_meta_runtime.sys_table where lower(name)=$1 and isactive='Y'", table).
			Scan(&raw); err != nil {
			return "", nil, err
		}
	}
	logical, err := ParseTableScope(table, raw)
	if err != nil {
		return "", nil, err
	}
	terms := []Scope{logical}
	read := perm == Read || perm == Export
	for _, member := range rowBoundaries(table, s, read) {
		if registry.HasColumn(table, member.Field) {
			terms = append(terms, writeBoundary(registry, table, s, member, read))
		}
	}
	return CompileScopeWithFields(Scope{Kind: "and", Terms: terms}, table, alias, s, offset, registry.HasColumn)
}
