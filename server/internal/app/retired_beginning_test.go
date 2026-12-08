package app

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

func TestBeginningRetirement(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"c_begiinning", "c_begiinningitem", "c_begiinning_storyitem"} {
		c.json("GET", "/meta/"+name, nil, 404, nil)
		c.json("GET", "/data/"+name, nil, 404, nil)
		c.json("POST", "/data/"+name, map[string]any{}, 404, nil)
		c.json("GET", "/data/"+name+"/export?format=csv", nil, 404, nil)
	}
	c.json("POST", "/c/beginning/1/submit", map[string]any{"version": 1}, 404, nil)
	for _, q := range []string{
		`select count(*) from sys_table where id in(15275,15280,21741)`,
		`select count(*) from sys_column where sys_table_id in(15275,15280,21741)`,
		`select count(*) from sys_refbytable where id in(1119,3061)`,
		`select count(*) from sys_directory where id in(120413,120414,120415)`,
		`select count(*) from b_groupperm where sys_directory_id in(120413,120414,120415)`,
		`select count(*) from xhsky_group_permission where table_name in('c_begiinning','c_begiinningitem','c_begiinning_storyitem')`,
		`select count(*) from xhsky_lookup where (table_id,id) in((22061,120600),(12668,120601),(18488,120602))`,
		`select count(*) from xhsky_legacy.r_refby_imported where sys_table_id=15275`,
		`select count(*) from xhsky_meta_runtime.sys_table where id in(15275,15280,21741)`,
		`select count(*) from xhsky_meta_runtime.sys_column where sys_table_id in(15275,15280,21741)`,
		`select count(*) from pg_class where relname in('c_begiinning','c_begiinningitem','c_begiinning_storyitem',
    'c_begiinning_id_seq','c_begiinningitem_id_seq','c_begiinning_storyitem_id_seq')`,
	} {
		var count int
		if err := c.db.QueryRow(ctx, q).Scan(&count); err != nil || count != 0 {
			t.Fatal(q, count, err)
		}
	}
	for _, name := range []string{"sys_notice2", "sys_v_param", "sys_pinstance", "crm_contact", "sys_refbytable"} {
		c.json("GET", "/meta/"+name, nil, 200, nil)
	}
	var count int
	if err := c.db.QueryRow(ctx, `select count(*) from sys_limitvalue_group where id in(238,120002)`).Scan(&count); err != nil || count != 2 {
		t.Fatal("shared dictionaries lost", count, err)
	}
	for _, sql := range []string{
		`insert into sys_table(id,name,isactive) values(15275,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(15280,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(21741,'Q4_RENAMED','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'C_BEGIINNING','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'c_begiinningitem','N')`,
		`insert into sys_table(id,name,isactive) values(979990,'C_BEGIINNING_STORYITEM','N')`,
	} {
		tx, err := c.db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		before, err := published.Current(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, tx, nil, "test"); err == nil || !strings.Contains(err.Error(), "此表已退役") {
			t.Fatal("old identity published", sql, err)
		}
		after, err := published.Current(ctx, tx)
		if err != nil || before.Version != after.Version {
			t.Fatal("failed publish changed current version", err)
		}
		if err = tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
