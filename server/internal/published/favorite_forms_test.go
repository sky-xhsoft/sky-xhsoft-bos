package published_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"xh-sky/server/internal/published"
	"xh-sky/server/internal/testutil"
)

func TestFavoriteFormPublication(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	testutil.PublishMetadata(t, tx)
	var ok bool
	err := tx.QueryRow(ctx, `select (select count(*)=2 from xhsky_meta_runtime.sys_table where
 source_key in ('favorites.menu','favorites.link') and source_props='{"version":1}' and isactive='Y')
 and (select count(*)=2 from xhsky_meta_runtime.sys_directory where id in (188101,188102) and url in ('table:mu_favorite','table:u_favorite'))
 and (select count(*)=4 from xhsky_meta_runtime.sys_form_ui_binding where sys_table_id in (188028,188029))
 and to_regclass('public.mu_favorite') is null and to_regclass('public.u_favorite') is null`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("missing virtual source, layout binding or directory: %v, %v", ok, err)
	}
	for _, tc := range []struct{ sql, reason string }{
		{"update sys_table set source_key='favorites.link' where id=188028", "来源未登记或与固定表单契约不相容"},
		{`update sys_table set source_props='{"version":1,"sql":"unsupported"}' where id=188028`, "来源契约须声明"},
		{"update sys_column set mask='1111111111' where sys_table_id=188028 and dbname='LINK'", "写入掩码"},
		{"update sys_column set coltype='VARCHAR2(30)' where sys_table_id=188029 and dbname='ACTIVE'", "字段或写入掩码"},
		{"update sys_column set isactive='N' where sys_table_id=188029 and dbname='NAME'", "缺少启用字段"},
	} {
		nested, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = nested.Exec(ctx, tc.sql); err != nil {
			t.Fatal(err)
		}
		if _, err = published.Publish(ctx, nested, nil, "f507"); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("expected %s: %v", tc.reason, err)
		}
		if err = nested.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFavoriteFormHistoricalReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	s, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(s, "favorite_forms_1044")
	for _, relation := range []string{"sys_table", "sys_column", "sys_directory", "sys_form_ui_binding", "sys_limitvalue", "sys_limitvalue_group"} {
		rows := s[relation][:0]
		for _, row := range s[relation] {
			// The product IDs are sequential within this migration.
			id, _ := strconv.ParseInt(fmt.Sprint(row["id"]), 10, 64)
			if id >= 188028 && id <= 188102 {
				continue
			}
			delete(row, "source_key")
			delete(row, "source_props")
			rows = append(rows, row)
		}
		s[relation] = rows
	}
	if err = published.Install(ctx, tx, s); err != nil {
		t.Fatal(err)
	}
	var count int
	err = tx.QueryRow(ctx, `select count(*) from xhsky_meta_runtime.sys_form_ui_binding where sys_table_id in (188028,188029)`).Scan(&count)
	if err != nil || count != 4 {
		t.Fatalf("historical favorite bindings = %d, %v", count, err)
	}
}
