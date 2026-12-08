package app

import (
	"context"
	"testing"

	"xh-sky/server/internal/store"
)

const retiredSalesFixture = `CREATE TABLE public.demo_sale(
 id bigint PRIMARY KEY,sale_date date NOT NULL,region text NOT NULL,
 store text NOT NULL,category text NOT NULL,qty integer NOT NULL,amount_cents bigint NOT NULL);
INSERT INTO demo_sale VALUES
 (1,'2026-01-01','华东','上海一店','服饰',2,20000),
 (2,'2026-01-01','华东','杭州一店','配饰',1,5000),
 (3,'2026-01-02','华东','上海一店','服饰',3,30000),
 (4,'2026-01-01','华北','北京一店','服饰',1,10000),
 (5,'2026-01-02','华北','北京一店','配饰',2,8000),
 (6,'2026-01-02','华北','天津一店','服饰',2,10000);`

// Historical import storage for migration tests that run after CX-10 removed it.
const schemaPreviewFixture = `CREATE TABLE public.b_schema_preview (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor_id bigint NOT NULL REFERENCES public.xhsky_user(id),
 schema_version bigint NOT NULL,
 payload jsonb NOT NULL,
 applied boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now()
);`

func TestSalesRetirementSeedAndScope(t *testing.T) {
	c := newAPITest(t)
	ctx := context.Background()
	t.Chdir("../..")
	for range 2 {
		if err := store.Install(ctx, c.db); err != nil {
			t.Fatal(err)
		}
	}
	var absent bool
	if err := c.db.QueryRow(ctx, "select to_regclass('public.demo_sale') is null").Scan(&absent); err != nil || !absent {
		t.Fatal(absent, err)
	}
	for _, path := range []string{"/reports/demo", "/e/reports/catalog", "/e/reports/2541/manifest"} {
		c.json("GET", path, nil, 404, nil)
	}
	var present bool
	for _, sql := range []string{
		"select exists(select 1 from sys_directory where id=140007)",
		`select exists(select 1 from xhsky_group_permission
 where group_id=1 and table_name='e_report_catalog' and mask='QX')`,
		"select exists(select 1 from sys_table where lower(name)='crm_contact')",
	} {
		if err := c.db.QueryRow(ctx, sql).Scan(&present); err != nil || !present {
			t.Fatal(sql, present, err)
		}
	}
}
