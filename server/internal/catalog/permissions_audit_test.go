package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

func TestPermissionAudit(t *testing.T) {
	ctx := context.Background()
	pool, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err = pool.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("requires an isolated test database", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	const admin = int64(1)
	newGroup := func(client int64) int64 {
		var id int64
		if err := tx.QueryRow(ctx, `insert into xhsky_group(id,name,sys_client_id) values((select coalesce(max(id),0)+1 from xhsky_group),$1,$2) returning id`,
			fmt.Sprintf("audit_test_group_%d", time.Now().UnixNano()), client).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	group, sameTenant, otherTenant := newGroup(1), newGroup(1), newGroup(987654)
	version := func() int64 {
		v, err := security.Version(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		return v.Policy
	}
	auditCount := func() (n int) {
		tx.QueryRow(ctx, "select count(*) from b_audit where operation='permissions' and target_id=$1", group).Scan(&n)
		return
	}
	const directory = int64(110202)
	matrix, err := catalog.PermissionMatrix(ctx, tx, admin, group)
	if err != nil || matrix.LastModified != nil {
		t.Fatal("no audit must give null last_modified", err, matrix.LastModified)
	}
	raw, _ := json.Marshal(matrix)
	var decoded map[string]json.RawMessage
	json.Unmarshal(raw, &decoded)
	if string(decoded["last_modified"]) != "null" {
		t.Fatal("last_modified must serialize as null", string(decoded["last_modified"]))
	}
	// Old-format record (only directories) must not break reading.
	if _, err = tx.Exec(ctx, `insert into b_audit(actor_id,operation,target_id,details,created_at) values($1,'permissions',$2`+
		`,'{"directories":2}', now()-interval '1 hour')`, admin, group); err != nil {
		t.Fatal(err)
	}
	if matrix, err = catalog.PermissionMatrix(ctx, tx, admin, group); err != nil || matrix.LastModified == nil {
		t.Fatal("old-format record must be readable", err)
	}

	scope := security.Scope{Kind: "predicate", Field: "id", Op: "eq", Values: []any{1}}
	first := []catalog.Grant{{DirectoryID: directory, Permission: 3, Scope: &scope, Description: "id=1"}}
	if err = catalog.SavePermissions(ctx, tx, admin, group, version(), first, nil); err != nil {
		t.Fatal(err)
	}
	// Scope omitted: permission changes, scope is preserved.
	second := []catalog.Grant{{DirectoryID: directory, Permission: 1}}
	if err = catalog.SavePermissions(ctx, tx, admin, group, version(), second, &sameTenant); err != nil {
		t.Fatal(err)
	}
	type change struct {
		DirectoryID      int64           `json:"directory_id"`
		Directory        string          `json:"directory"`
		Table            string          `json:"table"`
		PermissionBefore int             `json:"permission_before"`
		PermissionAfter  int             `json:"permission_after"`
		ScopeBefore      json.RawMessage `json:"scope_before"`
		ScopeAfter       json.RawMessage `json:"scope_after"`
		FKBefore         json.RawMessage `json:"fkfilters_before"`
		FilterDescBefore string          `json:"filterdesc_before"`
		FilterDescAfter  string          `json:"filterdesc_after"`
	}
	type details struct {
		Directories int      `json:"directories"`
		Changes     []change `json:"changes"`
		CopiedFrom  *int64   `json:"copied_from"`
	}
	read := func(offset int) (d details) {
		var b []byte
		if err := tx.QueryRow(ctx, `select details from b_audit where operation='permissions' and target_id=$1 order by id desc offset $2 limit 1`,
			group, offset).Scan(&b); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		return
	}
	d1, d2 := read(1), read(0)
	if d1.Directories != 1 || len(d1.Changes) != 1 || d1.CopiedFrom != nil {
		t.Fatalf("first audit: %+v", d1)
	}
	c := d1.Changes[0]
	if c.DirectoryID != directory || c.Directory == "" || c.Table == "" || c.PermissionBefore != 0 || c.PermissionAfter != 3 ||
		string(c.ScopeBefore) != `{"kind": "true"}` || c.FilterDescBefore != "" || c.FilterDescAfter != "id=1" {
		t.Fatalf("first change: %+v", c)
	}
	var after security.Scope
	if json.Unmarshal(c.ScopeAfter, &after) != nil || after.Kind != "predicate" || after.Field != "id" || after.Op != "eq" {
		t.Fatalf("scope_after: %s", c.ScopeAfter)
	}
	c = d2.Changes[0]
	if c.PermissionBefore != 3 || c.PermissionAfter != 1 || string(c.ScopeBefore) != string(c.ScopeAfter) || c.FilterDescAfter != "id=1" ||
		d2.CopiedFrom == nil || *d2.CopiedFrom != sameTenant {
		t.Fatalf("second change: %+v", d2)
	}

	// Version conflict and rejected cross-tenant source write no audit.
	count := auditCount()
	if err = catalog.SavePermissions(ctx, tx, admin, group, version()-1, second, nil); err == nil {
		t.Fatal("stale version must conflict")
	} else if se, ok := err.(*security.Error); !ok || se.Status != 409 {
		t.Fatal("want 409", err)
	}
	if err = catalog.SavePermissions(ctx, tx, admin, group, version(), second, &otherTenant); err == nil {
		t.Fatal("cross-tenant source must be rejected")
	} else if se, ok := err.(*security.Error); !ok || se.Status != 403 {
		t.Fatal("want 403", err)
	}
	if auditCount() != count {
		t.Fatal("rejected saves must not write audit")
	}

	if matrix, err = catalog.PermissionMatrix(ctx, tx, admin, group); err != nil || matrix.LastModified == nil {
		t.Fatal(err)
	}
	var display string
	tx.QueryRow(ctx, "select display_name from xhsky_user where id=$1", admin).Scan(&display)
	at, perr := time.Parse(time.RFC3339, matrix.LastModified.At)
	if perr != nil || matrix.LastModified.Actor != display || time.Since(at) > time.Hour {
		t.Fatalf("last_modified: %+v (%v)", matrix.LastModified, perr)
	}
}
