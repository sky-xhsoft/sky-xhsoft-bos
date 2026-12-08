package app

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"testing"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/store"
)

func TestUserOrganizationAssignment(t *testing.T) {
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
	defer func() {
		if err := meta.Load(context.Background(), restore); err != nil {
			t.Error(err)
		}
	}()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = meta.Load(ctx, tx); err != nil {
		t.Fatal(err)
	}
	ctx = context.WithValue(ctx, transactionKey{}, tx)
	ctx = context.WithValue(ctx, userKey, identity{ID: 1})
	r := httptest.NewRequestWithContext(ctx, "POST", "/api/data/sys_users", nil)
	a := New(db)
	if _, err = tx.Exec(ctx, `insert into sys_org(id,sys_client_id,sys_org_id,name,issummary) values
		(21,1,1,'另一组织','N'),(22,1,1,'汇总','Y'),(23,2,null,'其他租户','N');
		insert into sys_org(id,sys_client_id,sys_org_id,name,parent_org_id) values (24,1,21,'下级',1),(25,1,21,'门店',24)`); err != nil {
		t.Fatal(err)
	}
	m, err := a.model(ctx, "sys_users")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.secureModel(r, m); err != nil {
		t.Fatal(err)
	}
	if err = a.resolveDefaults(r, m); err != nil {
		t.Fatal(err)
	}
	f := m.field("sys_org_id")
	if f == nil || !f.Required || !f.Modifiable || f.ReferenceName != "sys_org" || !bit(f.Mask, 1) || !bit(f.Mask, 3) || number(f.Default) != 1 {
		t.Fatalf("unexpected organization field %+v", f)
	}
	picker := func(want ...int64) {
		t.Helper()
		refs, err := a.refData(httptest.NewRequestWithContext(ctx, "GET", "/references/187912?source_table=sys_users&source_field=sys_org_id",
			nil), 187912, "", 50, nil)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, ref := range refs {
			ids = append(ids, ref.ID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, want) {
			t.Fatalf("candidate organizations %v, want %v", ids, want)
		}
	}
	save := func(name string, org map[string]any, want int64) int64 {
		t.Helper()
		body := map[string]any{"name": name, "truename": name, "email": name + "@example.test"}
		for k, v := range org {
			body[k] = v
		}
		id, err := a.saveWithinTx(r, tx, m, 0, body, nil, 0, mutationOptions{})
		if want == 0 {
			var denied *apiError
			if !errors.As(err, &denied) || denied.status != 422 {
				t.Fatalf("%s expected rejection, got %v", name, err)
			}
			return 0
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got int64
		if err = tx.QueryRow(ctx, "select sys_org_id from xhsky_user where id=$1", id).Scan(&got); err != nil || got != want {
			t.Fatalf("%s stored %d: %v", name, got, err)
		}
		return id
	}
	picker(1, 24, 25)
	save("o2_descendant", map[string]any{"sys_org_id": 25}, 25)
	id := save("o1_default", nil, 1)
	save("o1_own", map[string]any{"sys_org_id": 1}, 1)
	save("o1_other", map[string]any{"sys_org_id": 21}, 0)
	save("o1_empty", map[string]any{"sys_org_id": nil}, 0)
	if _, err = a.saveWithinTx(r, tx, m, id, map[string]any{"sys_org_id": 21}, nil, 0, mutationOptions{}); err == nil {
		t.Fatal("out-of-scope reassignment accepted")
	}
	if _, err = a.saveWithinTx(r, tx, m, id, map[string]any{"sys_org_id": 1}, nil, 0, mutationOptions{}); err != nil {
		t.Fatal("own organization update", err)
	}
	if _, err = a.saveWithinTx(r, tx, m, id, map[string]any{"sys_org_id": nil}, nil, 0, mutationOptions{}); err == nil {
		t.Fatal("empty update accepted")
	}
	orgModel, err := a.model(ctx, "sys_org")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.secureModel(r, orgModel); err != nil {
		t.Fatal(err)
	}
	if orgModel.Tree == nil || orgModel.Tree.Parent != "parent_org_id" || orgModel.Tree.Summary != "issummary" {
		t.Fatal("organization tree unavailable", orgModel.Tree)
	}
	if _, err = a.saveWithinTx(r, tx, orgModel, 0, map[string]any{"name": "组织维护", "issummary": "Y"}, nil, 0, mutationOptions{}); err != nil {
		t.Fatal("organization form save", err)
	}
	if _, err = tx.Exec(ctx, "update xhsky_user set sys_org_id=21 where id=1"); err != nil {
		t.Fatal(err)
	}
	picker(21)
	save("o1_creator_org", nil, 21)
	for _, global := range []any{0, nil} {
		if _, err = tx.Exec(ctx, "update xhsky_user set sys_org_id=$1 where id=1", global); err != nil {
			t.Fatal(err)
		}
		picker(1, 21, 24, 25)
		save("o1_missing", nil, 0)
		save("o1_summary", map[string]any{"sys_org_id": 22}, 0)
		save("o1_foreign", map[string]any{"sys_org_id": 23}, 0)
		save("o1_global_"+str(global), map[string]any{"sys_org_id": 21}, 21)
		_, err = a.prepareMutation(r, tx, &Model{Name: "sys_org"}, 0, nil, nil, 0, false)
		if err == nil || err.Error() != "请先为用户分配组织" {
			t.Fatalf("missing organization guard: %v", err)
		}
	}
}
