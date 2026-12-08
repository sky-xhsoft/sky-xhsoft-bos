package security

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
)

// Keep an existing identity's own organization when upgrading old data with
// no organization definition. A definition belonging to another tenant never matches.
// Nonzero roots allow the recursion to use the existing tenant/coalesce(parent,0) index.
func organizationTreeSQL(client, org string) string {
	// UNION keeps the visited IDs, including when restored data contains a cycle.
	return fmt.Sprintf(`with recursive subtree(id) as (
		select %s::bigint where not exists (select from public.sys_org where id=%s and sys_client_id<>%s)
		union
		select o.id from public.sys_org o join subtree p on coalesce(o.parent_org_id,0)=p.id where p.id<>0 and o.sys_client_id=%s
	) select id from subtree`, org, org, client, client)
}

// Joining the parent in the same tenant before emitting its ID also handles damaged edges.
func organizationAncestorsSQL(client, org string) string {
	return fmt.Sprintf(`with recursive parents(id,parent_org_id) as (
		select id,parent_org_id from public.sys_org where sys_client_id=%s and id=%s
		union select o.id,o.parent_org_id from public.sys_org o join parents p on o.id=p.parent_org_id where o.sys_client_id=%s
		) select id from parents`, client, org, client)
}

func configurationOrganizationsSQL(client, org string) string {
	return "select id from (" + organizationTreeSQL(client, org) + ") descendants union select id from (" + organizationAncestorsSQL(client, org) + ") ancestors"
}

// BusinessOrganizationPredicate uses the same descendants as OrganizationScope for
// domain queries with fixed numeric columns. NULL and zero denote global rows.
func BusinessOrganizationPredicate(field, client, org string) string {
	return "(" + field + " is null or " + field + "=0 or " + field + " in (" + organizationTreeSQL(client, org) + "))"
}

// ConfigurationReadPredicate is used by configuration consumers that do not
// require editor privileges. Arguments are trusted column names or bind markers.
func ConfigurationReadPredicate(field, client, org string) string {
	return "(" + field + " is null or " + field + "=0 or " + field + " in (" + configurationOrganizationsSQL(client, org) + "))"
}

type organizationSet struct {
	client, org       int64
	version           []byte
	values, inherited string
}

// Retain at most the last read transaction's immutable set across requests.
// The version is checked against the new transaction before any reuse.
var lastOrganizationSet atomic.Pointer[organizationSet]

func (t *policyTx) organizationIDs(ctx context.Context, client, org int64, ancestors bool) (string, error) {
	old := t.organizations
	if old != nil && old.client == client && old.org == org && t.readPolicy {
		return old.ids(ancestors), nil
	}
	if old == nil {
		old = lastOrganizationSet.Load()
	}
	var version []byte
	if old != nil && old.client == client && old.org == org {
		version = old.version
	}
	// Hash the visible hierarchy, including deletes and multiple moves in one
	// transaction. The version and the miss path share one statement snapshot.
	const generation = `select sha256(convert_to(coalesce(string_agg(
		id::text || ':' || xmin::text || ':' || sys_client_id::text || ':' || coalesce(parent_org_id,0)::text,
		',' order by id),''),'UTF8')) as version from public.sys_org where sys_client_id=$1 or id=$2`
	next := &organizationSet{client: client, org: org}
	query := "with org_set as materialized (select version,case when version=$3 then null else array(" +
		organizationTreeSQL("$1", "$2") + ") end as descendants from (" + generation + ") g) " +
		"select version,descendants::text,case when descendants is not null then (descendants || array(" +
		organizationAncestorsSQL("$1", "$2") + "))::text end from org_set"
	var values, inherited *string
	if err := t.QueryRow(ctx, query, client, org, version).Scan(&next.version, &values, &inherited); err != nil {
		return "", err
	}
	if values == nil {
		next = old
	} else {
		next.values, next.inherited = *values, *inherited
	}
	t.organizations = next
	if t.readPolicy {
		lastOrganizationSet.Store(next)
	}
	return next.ids(ancestors), nil
}

func (set *organizationSet) ids(ancestors bool) string {
	if ancestors {
		return set.inherited
	}
	return set.values
}

// PostgreSQL infers the bound array type from the field (bigint or legacy text). Standalone
// compilers (including candidate validation) embed an uncorrelated subquery.
func organizationPredicate(key, op string, ancestors bool, s Subject, args *[]any, offset int) (string, error) {
	if op != "in" && op != "notIn" {
		return "", Invalid("当前组织及下级只支持包含在或不包含在")
	}
	bind := func(v any) string {
		*args = append(*args, v)
		return fmt.Sprintf("$%d", offset+len(*args))
	}
	if s.organizations != nil || s.OrgID == 0 {
		ids := "{0}"
		if s.OrgID != 0 {
			var err error
			ids, err = s.organizations(s.ClientID, s.OrgID, ancestors)
			if err != nil {
				return "", err
			}
		}
		if op == "notIn" {
			return key + " <> ALL(" + bind(ids) + ")", nil
		}
		return key + " = ANY(" + bind(ids) + ")", nil
	}
	operator := " IN "
	if op == "notIn" {
		operator = " NOT IN "
	}
	tree := organizationTreeSQL
	if ancestors {
		tree = configurationOrganizationsSQL
	}
	return key + "::text" + operator + "(select id::text from (" + tree(bind(s.ClientID), bind(s.OrgID)) + ") org_ids)", nil
}

// ConfigurationOrganization validates a resolved organization ID in the same
// transaction as the save. Zero (including an explicit clear) means global.
func ConfigurationOrganization(ctx context.Context, db DB, subject Subject, value any) (int64, error) {
	if value == nil || fmt.Sprint(value) == "" {
		value = 0
	}
	id, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
	if err != nil || id < 0 {
		return 0, Invalid("所属组织无效")
	}
	if id == 0 {
		return 0, Capability(ctx, db, subject, "permission.manage")
	}
	where, args, err := CompileScope(subject.ConfigurationAssignmentScope(), "sys_org", "sys_org", subject, 1)
	if err != nil {
		return 0, err
	}
	err = db.QueryRow(ctx, "select id from public.sys_org where id=$1 and isactive='Y' and "+where+" for share", append([]any{id}, args...)...).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, Invalid("所属组织不存在或不在允许范围内")
	}
	return id, err
}

// Lock the actor's organization against promotion until the business insert
// commits. O2 preserves positive legacy IDs that have no organization row.
func CheckBusinessOrganization(ctx context.Context, db DB, client, org int64) error {
	summary, err := BusinessOrganizationIsSummary(ctx, db, client, org)
	if err == nil && summary {
		return Invalid("业务数据必须归属本租户的非汇总组织")
	}
	return err
}

// BusinessOrganizationIsSummary locks the organization and verifies its tenant
// before a workflow template can redirect a slot to the submitter's organization.
func BusinessOrganizationIsSummary(ctx context.Context, db DB, client, org int64) (bool, error) {
	if org <= 0 {
		return false, Invalid("请先为用户分配组织")
	}
	var tenant int64
	var summary bool
	err := db.QueryRow(ctx, "select sys_client_id,issummary='Y' from public.sys_org where id=$1 for share", org).Scan(&tenant, &summary)
	if err == pgx.ErrNoRows {
		return false, nil // Existing identities can have a positive legacy organization ID.
	}
	if err == nil && tenant != client {
		return false, Invalid("业务数据必须归属本租户的非汇总组织")
	}
	return summary, err
}
