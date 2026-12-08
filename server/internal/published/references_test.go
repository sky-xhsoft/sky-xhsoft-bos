package published_test

import (
	"strings"
	"testing"

	"xh-sky/server/internal/published"
)

func TestReferenceConfigurationPublication(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	for _, tc := range []struct{ name, sql, reason string }{
		{"foreign label", "update sys_reference_label_field set sys_column_id=20 where sys_table_id=10010 and position=1", "标签字段必须是本表"},
		{"unregistered source", "update sys_column set reference_source_key='unknown' where id=67423", "旧引用标识需要相容的已登记候选来源"},
		{"foreign parent", "update sys_column set reference_parent_column_id=20 where id=67423", "需要本表中已启用的表引用父字段"},
		{"invalid source filter", "update sys_column set filter='AD_V_COLUMN.NONEXISTENT=1' where id=67423", "过滤条件不能编译"},
		{"wrong source target", "update sys_column set reference_target_table_id=10010 where id=67423", "候选来源与目标表不相容"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sp, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer sp.Rollback(ctx)
			if _, err := sp.Exec(ctx, tc.sql); err != nil {
				t.Fatal(err)
			}
			if _, err := published.Publish(ctx, sp, nil, "f503"); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want %q, got %v", tc.reason, err)
			}
		})
	}
}

func TestReferenceConfigurationHistoricalReplay(t *testing.T) {
	ctx, tx := formPublicationTx(t)
	old, err := published.Capture(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	delete(old, "sys_reference_label_field")
	for _, field := range old["sys_column"] {
		delete(field, "reference_source_key")
		delete(field, "reference_target_table_id")
		delete(field, "reference_parent_column_id")
	}
	for _, form := range old["sys_table"] {
		delete(form, "reference_label_configured")
	}
	// Replay reads its own fields even when the current draft has been customized.
	_, err = tx.Exec(ctx, "delete from public.sys_reference_label_field where sys_table_id=10085; update sys_column set reference_source_key=null where id=67423")
	if err != nil {
		t.Fatal(err)
	}
	if err = published.Install(ctx, tx, old); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err = tx.QueryRow(ctx, `select (select array_agg(lower(c.dbname) order by l.position)=array['truename','name']
		from xhsky_meta_runtime.sys_reference_label_field l join xhsky_meta_runtime.sys_column c on c.id=l.sys_column_id where l.sys_table_id=10085)
		and (select reference_source_key='grade.columns' and reference_target_table_id=10003 and reference_parent_column_id=67422
		    from xhsky_meta_runtime.sys_column where id=67423)
		and not exists(select from public.sys_reference_label_field where sys_table_id=10085)`).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("failed replay of legacy reference configuration", valid, err)
	}
}
