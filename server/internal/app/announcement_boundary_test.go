package app

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/store"
)

// A process that started with the compiled registry must return to its
// pre-publication state so later fixture registration remains effective.
type beforeAnnouncementPublication struct{ meta.Querier }

func (db beforeAnnouncementPublication) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	return db.Querier.QueryRow(ctx, "select 0::bigint")
}

func TestAnnouncementTenantBoundary(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var database string
	if err := db.QueryRow(ctx, "select current_database()").Scan(&database); err != nil || !store.IsTestDatabase(database) {
		t.Fatal("isolated test database required", err)
	}
	var restore meta.Querier = db
	if meta.Current().Source() == meta.SourceEmpty {
		restore = beforeAnnouncementPublication{db}
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := meta.Load(context.Background(), restore); err != nil {
			t.Error(err)
		}
	}()
	defer tx.Rollback(ctx)
	if err := meta.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	const table = "sys_announcement"
	if !meta.HasColumn(table, "sys_client_id") || meta.HasColumn(table, "sys_org_id") {
		t.Fatal("expected a runtime-only announcement table with a tenant boundary")
	}
	// Other app fixtures may have published non-compiled tables as inactive.
	if _, err := tx.Exec(ctx, "update xhsky_meta_runtime.sys_table set isactive='Y' where lower(name)=$1", table); err != nil {
		t.Fatal(err)
	}
	ctx = context.WithValue(ctx, transactionKey{}, tx)
	ctx = context.WithValue(ctx, userKey, identity{ID: 1})
	r := httptest.NewRequestWithContext(ctx, "POST", "/api/data/sys_announcement", nil)
	a := New(db)
	m, err := a.model(ctx, table)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"sys_client_id": 992, "title": "租户边界", "status": "draft"}
	id, err := a.saveWithinTx(r, tx, m, 0, body, nil, 0, mutationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var own, stored int64
	if err := tx.QueryRow(ctx, "select u.sys_client_id,a.sys_client_id from xhsky_user u,sys_announcement a where u.id=1 and a.id=$1",
		id).Scan(&own, &stored); err != nil || stored != own || own == 992 {
		t.Fatalf("server tenant %d, stored %d: %v", own, stored, err)
	}
	// A model filtered by field visibility must still get the server value.
	values, err := a.prepareMutation(r, tx, &Model{Name: table}, 0, nil, nil, 0, false)
	if err != nil || str(values["sys_client_id"]) != str(own) {
		t.Fatalf("hidden tenant field: %v, %v", values, err)
	}
	var foreign int64
	if err := tx.QueryRow(ctx, "insert into sys_announcement(sys_client_id,title) values(992,'另一租户') returning id").Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"Q", "M"} {
		if err := a.authorizeRecord(r, table, op, id); err != nil {
			t.Fatalf("own tenant %s: %v", op, err)
		}
		var denied *apiError
		if err := a.authorizeRecord(r, table, op, foreign); !errors.As(err, &denied) || denied.status != 403 {
			t.Fatalf("foreign tenant %s: %v", op, err)
		}
	}
	var denied *apiError
	if _, err := a.saveWithinTx(r, tx, m, foreign, map[string]any{"title": "修改"}, nil, 0, mutationOptions{}); !errors.As(err, &denied) || denied.status != 403 {
		t.Fatalf("foreign tenant update: %v", err)
	}
	// Simulate publishing an organization column on this runtime-only table.
	// The actual 1004/1005 announcement schema has only a tenant column.
	_, err = tx.Exec(ctx, `alter table public.sys_announcement add column sys_org_id bigint;
		insert into xhsky_meta_runtime.sys_column(id,sys_table_id,dbname,isactive,xhsky_source)
		values (987655,187801,'SYS_ORG_ID','Y','{"physical":true,"key":"sys_org_id"}');
		insert into sys_org(id,sys_client_id,name,parent_org_id) values
		(70,1,'上级',null),(71,1,'本级',70),(72,1,'平级',70),(73,1,'下级',71),(74,1,'门店',73);
		update xhsky_user set sys_org_id=71 where id=1;`)
	if err != nil {
		t.Fatal(err)
	}

	if err := meta.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	values, err = a.prepareMutation(r, tx, &Model{Name: table}, 0, nil, nil, 0, false)
	if err != nil || str(values["sys_org_id"]) != "71" {
		t.Fatalf("hidden organization field: %v, %v", values, err)
	}
	newID, err := a.saveWithinTx(r, tx, m, 0, map[string]any{"title": "本组织新增", "status": "draft"}, nil, 0, mutationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, "select sys_org_id from sys_announcement where id=$1", newID).Scan(&stored); err != nil || stored != 71 {
		t.Fatalf("server organization %d: %v", stored, err)
	}
	for _, tc := range []struct {
		org     any
		allowed bool
	}{{nil, true}, {0, true}, {71, true}, {73, true}, {74, true}, {70, false}, {72, false}} {
		if _, err := tx.Exec(ctx, "update sys_announcement set sys_org_id=$2 where id=$1", id, tc.org); err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"Q", "M"} {
			err := a.authorizeRecord(r, table, op, id)
			if tc.allowed && err != nil || !tc.allowed && (!errors.As(err, &denied) || denied.status != 403) {
				t.Fatalf("org %v %s: %v", tc.org, op, err)
			}
		}
	}
}
