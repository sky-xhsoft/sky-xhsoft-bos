package app

import (
	"context"
	"os"
	"testing"
	"xh-sky/server/internal/testfixtures"

	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/store"
)

// P2: the batched menu authorization must agree with Authorize table by table.
func TestQueryableTablesMatchesAuthorize(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Fatal("DATABASE_URL required; run make test against xhsky_test")
	}
	ctx := context.Background()
	db, e := store.Open(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var dbname string
	_ = db.QueryRow(ctx, "select current_database()").Scan(&dbname)
	if !store.IsTestDatabase(dbname) {
		t.Fatal("integration tests only run on xhsky_test or an isolated suffix")
	}
	cwd, _ := os.Getwd()
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	if e = store.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	if e = testfixtures.Install(ctx, db); e != nil {
		t.Fatal(e)
	}
	// A restricted user: member of a group granted read on one directory only.
	var userID, groupID, dir int64
	if e = db.QueryRow(ctx, `insert into xhsky_user(username,display_name,password_hash,isactive)
 values('p2_menu_user','P2','x',true) on conflict(username) do update set isactive=true returning id`).Scan(&userID); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, "delete from xhsky_user where id=$1", userID)
	if e = db.QueryRow(ctx, "insert into xhsky_group(name,isactive) values('P2菜单组',true) returning id").Scan(&groupID); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, "delete from xhsky_group where id=$1", groupID)
	defer db.Exec(ctx, "delete from b_groupperm where group_id=$1", groupID)
	defer db.Exec(ctx, "delete from xhsky_group_user where group_id=$1", groupID)
	if e = db.QueryRow(ctx, "select sys_directory_id from sys_table where name='SYS_TABLE'").Scan(&dir); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(ctx, "insert into xhsky_group_user(user_id,group_id) values($1,$2)", userID, groupID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(ctx, `insert into b_groupperm(group_id,sys_directory_id,permission,sqlfilter,fkfilters)
 values($1,$2,1,'{"kind":"true"}','[]')`, groupID, dir); e != nil {
		t.Fatal(e)
	}
	tables := meta.Tables()
	service := security.Service{DB: db}
	publishTestMetadata(t, db)
	rows, e := db.Query(ctx, "select id from xhsky_user where isactive")
	if e != nil {
		t.Fatal(e)
	}
	users := []int64{}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		users = append(users, id)
	}
	rows.Close()
	for _, user := range users {
		subject := security.Subject{UserID: user}
		bulk, err := service.QueryableTables(ctx, subject, tables)
		if err != nil {
			t.Fatal(err)
		}
		granted := 0
		for _, table := range tables {
			d, err := service.Authorize(ctx, subject, security.Resource{Table: table}, security.Query)
			single := err == nil && d.Allowed
			if single != bulk[table] {
				t.Errorf("user %d table %s: Authorize=%v (err %v) bulk=%v", user, table, single, err, bulk[table])
			}
			if single {
				granted++
			}
		}
		if user == userID && granted == 0 {
			t.Fatal("restricted user must see the granted directory")
		}
	}
}
