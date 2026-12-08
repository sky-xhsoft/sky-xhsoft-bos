package app

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/testfixtures"
)

func TestTreeRetirement(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	for range 2 {
		if err := testfixtures.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"bb_tree_node", "bb_tree_east"} {
		c.json("GET", "/meta/"+table, nil, 404, nil)
		c.json("GET", "/data/"+table, nil, 404, nil)
	}
	var count int
	for _, query := range []string{
		`select count(*) from sys_table where id in(171000,171200)`,
		`select count(*) from sys_column where sys_table_id in(171000,171200)`,
		`select count(*) from sys_directory where id in(171020,171220)`,
		`select count(*) from xhsky_group_permission where table_name in('bb_tree_node','bb_tree_east')`,
		`select count(*) from xhsky_legacy.callback where name='BB_TREE_SAVED'`,
		`select count(*) from xhsky_meta_runtime.sys_table where id in(171000,171200)`,
		`select count(*) from xhsky_meta_runtime.sys_column where sys_table_id in(171000,171200)`,
		`select count(*) from xhsky_meta_runtime.sys_directory where id in(171020,171220)`,
		`select count(*) from pg_class where relname in('bb_tree_node','bb_tree_east','bb_tree_node_id_seq')`,
		`select count(*) from pg_proc p join pg_namespace n on n.oid=p.pronamespace where n.nspname='xhsky_legacy' and proname='bb_tree_saved'`,
	} {
		if err := c.db.QueryRow(ctx, query).Scan(&count); err != nil || count != 0 {
			t.Fatal(query, count, err)
		}
	}
	if err := c.db.QueryRow(ctx, `select count(*) from sys_limitvalue_group where id=238`).Scan(&count); err != nil || count != 1 {
		t.Fatal("shared option group removed", count, err)
	}
	c.json("GET", "/meta/crm_contact", nil, 200, nil)
	c.json("GET", "/data/q4_test_tree_east?tree=1", nil, 200, nil)
	// Both spelling and ID are reserved, even in inactive drafts. Publication stays atomic.
	for _, query := range []string{
		`insert into sys_table(id,name,isactive) values(171000,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(171200,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'BB_TREE_NODE','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'bb_tree_east','N')`,
	} {
		t.Run(query, func(t *testing.T) {
			tx, err := c.db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			before, err := published.Current(ctx, tx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec(ctx, query); err != nil {
				t.Fatal(err)
			}
			if _, err = published.Publish(ctx, tx, nil, "test"); err == nil || !strings.Contains(err.Error(), "此表已退役") {
				t.Fatal("retired definition was publishable", err)
			}
			after, err := published.Current(ctx, tx)
			if err != nil || before.Version != after.Version {
				t.Fatal("failed publication switched version", before, after, err)
			}
		})
	}
	tx, err := c.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `update sys_table set realtable_id=971200 where id=971000`); err == nil || !strings.Contains(err.Error(), "ZB002") {
		t.Fatal("generic real-table cycle guard no longer rejects cycles", err)
	}
}
