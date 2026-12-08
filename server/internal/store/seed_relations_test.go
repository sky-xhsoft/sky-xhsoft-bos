package store_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"xh-sky/server/internal/store"
)

func TestRelationsRepeatSeed(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err = db.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || !store.IsTestDatabase(name) {
		t.Fatal("isolated test database required", err)
	}
	cwd, _ := os.Getwd()
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = store.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var before string
	if err = db.QueryRow(ctx, `select jsonb_build_array(
 (select to_jsonb(t) from sys_table t where id=10101),
 (select to_jsonb(c) from sys_column c where id=109569),
 (select to_jsonb(r) from sys_refbytable r where id=3),
 (select to_jsonb(v) from sys_limitvalue v where id=588),
 (select to_jsonb(g) from sys_limitvalue_group g where id=207))::text`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, statement := range strings.Split(`
 update sys_table t set description=x.description from jsonb_populate_record(null::sys_table,$1::jsonb->0) x where t.id=x.id;
 update sys_column c set description=x.description from jsonb_populate_record(null::sys_column,$1::jsonb->1) x where c.id=x.id;
 update sys_refbytable r set description=x.description,inlinemode=x.inlinemode from jsonb_populate_record(null::sys_refbytable,$1::jsonb->2) x where r.id=x.id;
 update sys_limitvalue v set description=x.description from jsonb_populate_record(null::sys_limitvalue,$1::jsonb->3) x where v.id=x.id;
 update sys_limitvalue_group g set name=x.name from jsonb_populate_record(null::sys_limitvalue_group,$1::jsonb->4) x where g.id=x.id`, ";") {
			if _, err := db.Exec(ctx, statement, before); err != nil {
				t.Error(err)
			}
		}
	}()
	if _, err = db.Exec(ctx, `update sys_table set description='用户SQL说明' where id=10101;
 update sys_column set description='用户显示名称' where id=109569;
 update sys_refbytable set description='用户SQL页签',inlinemode='NS' where id=3;
 update sys_limitvalue set description='用户创建选项' where id=588;
 update sys_limitvalue_group set name='用户SQLACTION' where id=207`); err != nil {
		t.Fatal(err)
	}
	if err = store.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var kept bool
	if err = db.QueryRow(ctx, `select
 exists(select 1 from sys_table where id=10101 and description='用户SQL说明' and mask='MQ') and
 exists(select 1 from sys_column where id=109569 and description='用户显示名称') and
 exists(select 1 from sys_refbytable where id=3 and description='用户SQL页签' and inlinemode='NS') and
 exists(select 1 from sys_limitvalue where id=588 and description='用户创建选项') and
 exists(select 1 from sys_limitvalue_group where id=207 and name='用户SQLACTION') and
 (select count(*) from sys_column where sys_table_id=10101)=13 and
 (select count(*) from sys_refbytable where sys_table_id=10010 and sys_refby_table_id=10101)=1 and
 (select count(*) from sys_limitvalue where sys_limitvalue_group_id=207)=6`).Scan(&kept); err != nil || !kept {
		t.Fatal("repeat seed overwrote user data or duplicated configuration", kept, err)
	}
}
