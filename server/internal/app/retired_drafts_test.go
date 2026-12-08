package app

import (
	"context"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/store"
)

func TestDraftRetirementAndPublication(t *testing.T) {
	c := newAPITest(t)
	c.manualPublication = true
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"t_bosqa1114ad98", "v_bosqa1114ad98"} {
		c.json("GET", "/meta/"+name, nil, 404, nil)
	}
	c.json("GET", "/meta/crm_contact", nil, 200, nil)
	for _, sql := range []string{
		`insert into sys_table(id,name,isactive) values(1000001,'RENAMED_USER_DRAFT','N')`,
		`insert into sys_table(id,name,isactive) values(1000002,'RENAMED_USER_VIEW','N')`,
		`insert into sys_table(id,name,isactive) values(979999,'t_bosqa1114ad98','N')`,
		`insert into sys_table(id,name,isactive) values(979999,'V_BOSQA1114AD98','N')`,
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
			t.Fatal("retired draft published", err)
		}
		after, err := published.Current(ctx, tx)
		if err != nil || before.Version != after.Version {
			t.Fatal("publication changed", err)
		}
		if err = tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
